// Package sns shows SNS topics with their subscriptions and numbers, and sends
// messages to them.
package sns

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

type snsAPI interface {
	ListTopics(context.Context, *sns.ListTopicsInput, ...func(*sns.Options)) (*sns.ListTopicsOutput, error)
	ListSubscriptions(context.Context, *sns.ListSubscriptionsInput, ...func(*sns.Options)) (*sns.ListSubscriptionsOutput, error)
	ListSubscriptionsByTopic(context.Context, *sns.ListSubscriptionsByTopicInput, ...func(*sns.Options)) (*sns.ListSubscriptionsByTopicOutput, error)
	GetTopicAttributes(context.Context, *sns.GetTopicAttributesInput, ...func(*sns.Options)) (*sns.GetTopicAttributesOutput, error)
	GetSubscriptionAttributes(context.Context, *sns.GetSubscriptionAttributesInput, ...func(*sns.Options)) (*sns.GetSubscriptionAttributesOutput, error)
	Publish(context.Context, *sns.PublishInput, ...func(*sns.Options)) (*sns.PublishOutput, error)
}

// sqsAPI tells what is in the dead-letter queues of subscriptions.
type sqsAPI interface {
	GetQueueUrl(context.Context, *sqs.GetQueueUrlInput, ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error)
	GetQueueAttributes(context.Context, *sqs.GetQueueAttributesInput, ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error)
}

type cloudWatchAPI interface {
	metrics.API
	DescribeAlarms(context.Context, *cloudwatch.DescribeAlarmsInput, ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	sns        snsAPI
	sqs        sqsAPI
	cloudWatch cloudWatchAPI
}

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// Service gives the frontend access to SNS. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
}

// New returns a service that gets its credentials from config. It asks allow
// before it sends anything. It remembers the filters in the file at filterPath
// and returns an error if it cannot read them, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{sns: awsclient.NewSNS(cfg), sqs: awsclient.NewSQS(cfg), cloudWatch: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters}, err
}

// TopicName is what is known about a topic without asking for its attributes.
type TopicName struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	FIFO bool   `json:"fifo"`
}

func newTopicName(arn string) TopicName {
	name := lastPart(arn)
	return TopicName{ARN: arn, Name: name, FIFO: strings.HasSuffix(name, ".fifo")}
}

func lastPart(arn string) string { return arn[strings.LastIndex(arn, ":")+1:] }

// Topic is a topic with those who receive its messages.
type Topic struct {
	TopicName
	// Subscriptions are those of the account. AWS lists those of other accounts
	// only for a single topic.
	Subscriptions []Subscription `json:"subscriptions"`
	// Others is how many subscriptions there are if none could be listed. It is nil
	// if some are, or if AWS does not tell.
	Others *int `json:"others"`
}

// Subscription is a target that gets the messages of a topic.
type Subscription struct {
	// ARN is empty until the subscription is confirmed.
	ARN string `json:"arn"`
	// Protocol is sqs, lambda, http, https, email, email-json, sms, application or
	// firehose.
	Protocol string `json:"protocol"`
	Endpoint string `json:"endpoint"`
	// Name is a short form of the endpoint, such as the name of a queue or the host
	// of a URL, whose path may be confidential.
	Name string `json:"name"`
	// Pending is true if nobody has confirmed the subscription. It gets no messages.
	Pending bool   `json:"pending"`
	Owner   string `json:"owner"` // the ID of an account
}

const (
	// pending is what AWS returns in place of an ARN.
	pending = "PendingConfirmation"
	// deleted remains for some days after a subscription is gone.
	deleted = "Deleted"
)

func newSubscription(s types.Subscription) Subscription {
	found := Subscription{
		ARN: aws.ToString(s.SubscriptionArn), Protocol: aws.ToString(s.Protocol), Endpoint: withoutPassword(aws.ToString(s.Endpoint)),
		Owner: aws.ToString(s.Owner),
	}
	if !strings.HasPrefix(found.ARN, "arn:") {
		found.ARN, found.Pending = "", true
	}
	found.Name = endpointName(found.Endpoint)
	return found
}

func withoutPassword(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && u.User != nil {
		return u.Redacted()
	}
	return endpoint
}

func endpointName(endpoint string) string {
	if strings.HasPrefix(endpoint, "arn:") {
		parts := strings.SplitN(endpoint, ":", 6)
		resource := parts[len(parts)-1]
		if name, ok := strings.CutPrefix(resource, "function:"); ok {
			name, _, _ = strings.Cut(name, ":") // without the alias
			return name
		}
		// Such as deliverystream/name or endpoint/platform/app/id.
		_, name, found := strings.Cut(resource, "/")
		if !found {
			return resource
		}
		return name
	}
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		return u.Host
	}
	return endpoint
}

func compareSubscriptions(a, b Subscription) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Protocol, b.Protocol),
		strings.Compare(a.Endpoint, b.Endpoint), strings.Compare(a.ARN, b.ARN))
}

// Names lists the topics of a stage by name.
func (s *Service) Names(ctx context.Context, stageID string) ([]TopicName, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	return names(ctx, c.sns)
}

func names(ctx context.Context, client snsAPI) ([]TopicName, error) {
	found := []TopicName{}
	pages := sns.NewListTopicsPaginator(client, &sns.ListTopicsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range page.Topics {
			found = append(found, newTopicName(aws.ToString(t.TopicArn)))
		}
	}
	slices.SortFunc(found, func(a, b TopicName) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ARN, b.ARN))
	})
	return found, nil
}

// TopicList is the topics of a stage.
type TopicList struct {
	Topics []Topic `json:"topics"`
	// SubscriptionsError says why the subscriptions are missing.
	SubscriptionsError string `json:"subscriptionsError"`
}

// Topics lists the topics of a stage by name.
func (s *Service) Topics(ctx context.Context, stageID string) (TopicList, error) {
	c, err := s.client(stageID)
	if err != nil {
		return TopicList{}, err
	}
	all, err := names(ctx, c.sns)
	if err != nil {
		return TopicList{}, err
	}
	list := TopicList{Topics: make([]Topic, len(all))}
	subscriptions, err := subscriptionsByTopic(ctx, c.sns)
	if err != nil {
		list.SubscriptionsError = err.Error()
	}
	var unknown []int
	for i, name := range all {
		list.Topics[i] = Topic{TopicName: name, Subscriptions: subscriptions[name.ARN]}
		if list.Topics[i].Subscriptions == nil {
			list.Topics[i].Subscriptions = []Subscription{}
			unknown = append(unknown, i)
		}
	}
	// Before the app says that nobody receives the messages, it looks closer.
	paced(ctx, len(unknown), func(i int) {
		t := &list.Topics[unknown[i]]
		t.Others = countSubscriptions(ctx, c.sns, t.ARN)
	})
	return list, ctx.Err()
}

// subscriptionsByTopic returns those of the account by the ARN of their topic.
func subscriptionsByTopic(ctx context.Context, client snsAPI) (map[string][]Subscription, error) {
	found := map[string][]Subscription{}
	pages := sns.NewListSubscriptionsPaginator(client, &sns.ListSubscriptionsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			// A part of them would look like all.
			return nil, err
		}
		for _, s := range page.Subscriptions {
			if aws.ToString(s.SubscriptionArn) != deleted {
				topic := aws.ToString(s.TopicArn)
				found[topic] = append(found[topic], newSubscription(s))
			}
		}
	}
	for _, subscriptions := range found {
		slices.SortFunc(subscriptions, compareSubscriptions)
	}
	return found, nil
}

// countSubscriptions returns nil if AWS does not tell.
func countSubscriptions(ctx context.Context, client snsAPI, topic string) *int {
	out, err := client.GetTopicAttributes(ctx, &sns.GetTopicAttributesInput{TopicArn: &topic})
	if err != nil {
		return nil
	}
	count := 0
	for _, name := range []string{"SubscriptionsConfirmed", "SubscriptionsPending"} {
		n, err := strconv.Atoi(out.Attributes[name])
		if err != nil {
			return nil
		}
		count += n
	}
	return &count
}

// AWS allows 30 calls a second for the whole account and refuses the others. The
// app starts a few at once, and then leaves room for other tools.
const (
	firstCalls = 10
	callPause  = 60 * time.Millisecond
)

// paced calls do for every number below n, each on its own. It begins no more of
// them once ctx has ended.
func paced(ctx context.Context, n int, do func(i int)) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for i := range n {
		if i >= firstCalls {
			select {
			case <-time.After(callPause):
			case <-ctx.Done():
				return
			}
		}
		wg.Go(func() { do(i) })
	}
}
