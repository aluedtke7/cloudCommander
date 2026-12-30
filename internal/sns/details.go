package sns

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// Details is a topic with how it is set up.
type Details struct {
	Topic TopicName `json:"topic"`
	// DisplayName is the sender of its emails.
	DisplayName string `json:"displayName"`
	Owner       string `json:"owner"` // the ID of an account
	// KMSKey is empty if the topic is not encrypted.
	KMSKey string `json:"kmsKey"`
	// ContentDeduplication is true if a FIFO topic needs no deduplication ID.
	ContentDeduplication bool `json:"contentDeduplication"`
	// Subscriptions are all of them, also those of other accounts.
	Subscriptions []SubscriptionDetails `json:"subscriptions"`
	// More is true if there are more subscriptions than the app reads.
	More bool `json:"more"`
	// Alarms are those that report to the topic.
	Alarms []Alarm `json:"alarms"`
	// The errors say why parts are missing. Each needs a permission of its own.
	SubscriptionsError string `json:"subscriptionsError"`
	AlarmsError        string `json:"alarmsError"`
}

// Scope says what a filter looks at.
type Scope string

const (
	ScopeAttributes Scope = "MessageAttributes"
	ScopeBody       Scope = "MessageBody"
)

// SubscriptionDetails is a subscription with how it is set up.
type SubscriptionDetails struct {
	Subscription
	// FilterPolicy is JSON, or empty if the target gets all messages.
	FilterPolicy string `json:"filterPolicy"`
	FilterScope  Scope  `json:"filterScope"`
	// Raw is true if the target gets the message without what SNS puts around it.
	Raw bool `json:"raw"`
	// DeadLetter is where messages go that could not be delivered, if anywhere.
	DeadLetter *DeadLetter `json:"deadLetter"`
	// Error says why nothing more is known than in a list.
	Error string `json:"error"`
}

// DeadLetter is the queue for the messages that a target did not take.
type DeadLetter struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// Messages is about how many there are, or nil if that cannot be read.
	Messages *int   `json:"messages"`
	Error    string `json:"error"`
}

// Alarm is an alarm that reports to a topic.
type Alarm struct {
	Name string `json:"name"`
	// State is OK, ALARM or INSUFFICIENT_DATA.
	State string `json:"state"`
}

// maxSubscriptions is how many the app reads. A topic may have millions, and each
// takes a call of its own.
const maxSubscriptions = 100

// Details returns a topic with its subscriptions and alarms.
func (s *Service) Details(ctx context.Context, stageID, arn string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	out, err := c.sns.GetTopicAttributes(ctx, &sns.GetTopicAttributesInput{TopicArn: &arn})
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Topic: newTopicName(arn), DisplayName: out.Attributes["DisplayName"], Owner: out.Attributes["Owner"], KMSKey: out.Attributes["KmsMasterKeyId"],
		ContentDeduplication: out.Attributes["ContentBasedDeduplication"] == "true",
	}
	subscriptions, more, err := subscriptionsOf(ctx, c.sns, arn)
	if err != nil {
		d.SubscriptionsError = err.Error()
	}
	d.More = more
	d.Subscriptions = make([]SubscriptionDetails, len(subscriptions))
	paced(ctx, len(subscriptions), func(i int) { d.Subscriptions[i] = describe(ctx, c, subscriptions[i]) })
	if d.Alarms, err = alarmsFor(ctx, c.cloudWatch, arn); err != nil {
		d.AlarmsError = err.Error()
	}
	return d, ctx.Err()
}

func subscriptionsOf(ctx context.Context, client snsAPI, topic string) (found []Subscription, more bool, err error) {
	pages := sns.NewListSubscriptionsByTopicPaginator(client, &sns.ListSubscriptionsByTopicInput{TopicArn: &topic})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, false, err
		}
		for _, s := range page.Subscriptions {
			if aws.ToString(s.SubscriptionArn) != deleted {
				found = append(found, newSubscription(s))
			}
		}
		if len(found) >= maxSubscriptions {
			more = len(found) > maxSubscriptions || pages.HasMorePages()
			found = found[:maxSubscriptions]
			break
		}
	}
	slices.SortFunc(found, compareSubscriptions)
	return found, more, nil
}

func describe(ctx context.Context, c clients, s Subscription) SubscriptionDetails {
	d := SubscriptionDetails{Subscription: s, FilterScope: ScopeAttributes}
	if s.Pending {
		return d // AWS knows it by no ARN yet
	}
	out, err := c.sns.GetSubscriptionAttributes(ctx, &sns.GetSubscriptionAttributesInput{SubscriptionArn: &s.ARN})
	if err != nil {
		d.Error = err.Error()
		return d
	}
	d.Raw = out.Attributes["RawMessageDelivery"] == "true"
	// An empty one lets everything through.
	if policy := out.Attributes["FilterPolicy"]; policy != "{}" {
		d.FilterPolicy = policy
	}
	d.FilterScope = Scope(cmp.Or(out.Attributes["FilterPolicyScope"], string(ScopeAttributes)))
	var redrive struct{ DeadLetterTargetArn string }
	if json.Unmarshal([]byte(out.Attributes["RedrivePolicy"]), &redrive) == nil && redrive.DeadLetterTargetArn != "" {
		d.DeadLetter = deadLetterAt(ctx, c.sqs, redrive.DeadLetterTargetArn)
	}
	return d
}

func deadLetterAt(ctx context.Context, client sqsAPI, arn string) *DeadLetter {
	d := &DeadLetter{ARN: arn, Name: lastPart(arn)}
	if err := d.read(ctx, client); err != nil {
		d.Error = err.Error()
	}
	return d
}

var errNoCount = errors.New("SQS did not return the number of messages")

func (d *DeadLetter) read(ctx context.Context, client sqsAPI) error {
	in := &sqs.GetQueueUrlInput{QueueName: &d.Name}
	if parts := strings.Split(d.ARN, ":"); len(parts) == 6 {
		in.QueueOwnerAWSAccountId = &parts[4]
	}
	queue, err := client.GetQueueUrl(ctx, in)
	if err != nil {
		return err
	}
	d.URL = aws.ToString(queue.QueueUrl)
	ready := sqstypes.QueueAttributeNameApproximateNumberOfMessages
	out, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{QueueUrl: queue.QueueUrl, AttributeNames: []sqstypes.QueueAttributeName{ready}})
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(out.Attributes[string(ready)])
	if err != nil {
		return errNoCount
	}
	d.Messages = &count
	return nil
}

func alarmsFor(ctx context.Context, client cloudWatchAPI, topic string) ([]Alarm, error) {
	found := []Alarm{}
	pages := cloudwatch.NewDescribeAlarmsPaginator(client, &cloudwatch.DescribeAlarmsInput{
		ActionPrefix: &topic, AlarmTypes: []cloudwatchtypes.AlarmType{cloudwatchtypes.AlarmTypeMetricAlarm, cloudwatchtypes.AlarmTypeCompositeAlarm},
	})
	add := func(name *string, state cloudwatchtypes.StateValue, actions ...[]string) {
		// The prefix also fits topics whose names are longer.
		if slices.Contains(slices.Concat(actions...), topic) {
			found = append(found, Alarm{Name: aws.ToString(name), State: string(state)})
		}
	}
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return []Alarm{}, err
		}
		for _, a := range page.MetricAlarms {
			add(a.AlarmName, a.StateValue, a.AlarmActions, a.OKActions, a.InsufficientDataActions)
		}
		for _, a := range page.CompositeAlarms {
			add(a.AlarmName, a.StateValue, a.AlarmActions, a.OKActions, a.InsufficientDataActions)
		}
	}
	slices.SortFunc(found, func(a, b Alarm) int { return strings.Compare(a.Name, b.Name) })
	return found, nil
}
