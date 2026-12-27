// Package sqs shows SQS queues, their numbers and their messages.
package sqs

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

type sqsAPI interface {
	ListQueues(context.Context, *sqs.ListQueuesInput, ...func(*sqs.Options)) (*sqs.ListQueuesOutput, error)
	GetQueueAttributes(context.Context, *sqs.GetQueueAttributesInput, ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error)
	ListDeadLetterSourceQueues(context.Context, *sqs.ListDeadLetterSourceQueuesInput, ...func(*sqs.Options)) (*sqs.ListDeadLetterSourceQueuesOutput, error)
	ReceiveMessage(context.Context, *sqs.ReceiveMessageInput, ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	ChangeMessageVisibilityBatch(context.Context, *sqs.ChangeMessageVisibilityBatchInput, ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityBatchOutput, error)
	DeleteMessageBatch(context.Context, *sqs.DeleteMessageBatchInput, ...func(*sqs.Options)) (*sqs.DeleteMessageBatchOutput, error)
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
	PurgeQueue(context.Context, *sqs.PurgeQueueInput, ...func(*sqs.Options)) (*sqs.PurgeQueueOutput, error)
	StartMessageMoveTask(context.Context, *sqs.StartMessageMoveTaskInput, ...func(*sqs.Options)) (*sqs.StartMessageMoveTaskOutput, error)
	ListMessageMoveTasks(context.Context, *sqs.ListMessageMoveTasksInput, ...func(*sqs.Options)) (*sqs.ListMessageMoveTasksOutput, error)
	CancelMessageMoveTask(context.Context, *sqs.CancelMessageMoveTaskInput, ...func(*sqs.Options)) (*sqs.CancelMessageMoveTaskOutput, error)
}

type lambdaAPI interface {
	ListEventSourceMappings(context.Context, *lambda.ListEventSourceMappingsInput, ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	sqs     sqsAPI
	lambda  lambdaAPI
	metrics metrics.API
}

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// Service gives the frontend access to SQS. Every method names the stage it
// works with.
type Service struct {
	client  func(stageID string) (clients, error)
	allow   Allow
	filters *jsonfile.Store[Filter]
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It remembers the filters in the file at filterPath
// and returns an error if it cannot read them, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{sqs: awsclient.NewSQS(cfg), lambda: awsclient.NewLambda(cfg), metrics: awsclient.NewCloudWatch(cfg)}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters}, err
}

// QueueName is what is known about a queue without asking for its attributes.
type QueueName struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

// Queue is a queue and how it is set up. The numbers of messages are
// approximate, AWS knows no exact ones.
type Queue struct {
	QueueName
	ARN  string `json:"arn"`
	FIFO bool   `json:"fifo"`
	// Ready messages can be received, those in flight have been and are hidden.
	Ready    int `json:"ready"`
	InFlight int `json:"inFlight"`
	Delayed  int `json:"delayed"`
	// DeadLetter is where messages go that nobody could process, if anywhere.
	DeadLetter *DeadLetter `json:"deadLetter"`
	// Sources are the queues whose dead-letter queue this is.
	Sources []QueueName `json:"sources"`
	// Consumers are the Lambda functions that read from it. Others are not known
	// to AWS.
	Consumers []Consumer `json:"consumers"`
	Hidden    int        `json:"hidden"`    // seconds a message is hidden once received
	Retention int        `json:"retention"` // seconds
	Delay     int        `json:"delay"`     // seconds
	// ContentDeduplication is true if a FIFO queue needs no deduplication ID.
	ContentDeduplication bool `json:"contentDeduplication"`
	// KMSKey is empty if SQS manages the key.
	KMSKey    string     `json:"kmsKey"`
	Encrypted bool       `json:"encrypted"`
	Created   *time.Time `json:"created"`
	// Error says why nothing but the name is known.
	Error string `json:"error"`
}

// DeadLetter is where a queue moves messages to that were received too often.
type DeadLetter struct {
	QueueName
	MaxReceives int `json:"maxReceives"`
}

// Consumer is a Lambda function that reads from a queue.
type Consumer struct {
	ARN       string `json:"arn"`
	Name      string `json:"name"`
	BatchSize int    `json:"batchSize"`
	Disabled  bool   `json:"disabled"`
}

func newQueueName(url string) QueueName { return QueueName{URL: url, Name: path.Base(url)} }

// sibling returns the name of another queue in the same account and region.
// Queues and their dead-letter queues always are.
func (n QueueName) sibling(arn string) QueueName {
	return newQueueName(strings.TrimSuffix(n.URL, n.Name) + arn[strings.LastIndex(arn, ":")+1:])
}

func newQueue(name QueueName, attributes map[string]string) Queue {
	value := func(name types.QueueAttributeName) string { return attributes[string(name)] }
	number := func(name types.QueueAttributeName) int {
		n, _ := strconv.Atoi(value(name))
		return n
	}
	q := Queue{
		QueueName: name, ARN: value(types.QueueAttributeNameQueueArn), FIFO: value(types.QueueAttributeNameFifoQueue) == "true",
		Ready:    number(types.QueueAttributeNameApproximateNumberOfMessages),
		InFlight: number(types.QueueAttributeNameApproximateNumberOfMessagesNotVisible),
		Delayed:  number(types.QueueAttributeNameApproximateNumberOfMessagesDelayed),
		Hidden:   number(types.QueueAttributeNameVisibilityTimeout), Retention: number(types.QueueAttributeNameMessageRetentionPeriod),
		Delay:                number(types.QueueAttributeNameDelaySeconds),
		ContentDeduplication: value(types.QueueAttributeNameContentBasedDeduplication) == "true",
		KMSKey:               value(types.QueueAttributeNameKmsMasterKeyId),
		Sources:              []QueueName{}, Consumers: []Consumer{},
	}
	q.Encrypted = q.KMSKey != "" || value(types.QueueAttributeNameSqsManagedSseEnabled) == "true"
	if created := number(types.QueueAttributeNameCreatedTimestamp); created > 0 {
		at := time.Unix(int64(created), 0)
		q.Created = &at
	}
	var policy struct {
		DeadLetterTargetArn string
		MaxReceiveCount     json.Number // AWS returns what was set, which may be a string
	}
	if json.Unmarshal([]byte(value(types.QueueAttributeNameRedrivePolicy)), &policy) == nil && policy.DeadLetterTargetArn != "" {
		most, _ := policy.MaxReceiveCount.Int64()
		q.DeadLetter = &DeadLetter{name.sibling(policy.DeadLetterTargetArn), int(most)}
	}
	return q
}

// pageSize is the most that SQS returns at once. Without it, SQS leaves out the
// rest and does not say so.
const pageSize = 1000

// Names lists the queues of a stage by name.
func (s *Service) Names(ctx context.Context, stageID string) ([]QueueName, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	return names(ctx, c.sqs)
}

func names(ctx context.Context, client sqsAPI) ([]QueueName, error) {
	found := []QueueName{}
	pages := sqs.NewListQueuesPaginator(client, &sqs.ListQueuesInput{MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, url := range page.QueueUrls {
			found = append(found, newQueueName(url))
		}
	}
	slices.SortFunc(found, compareNames)
	return found, nil
}

func compareNames(a, b QueueName) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.URL, b.URL))
}

// QueueList is the queues of a stage.
type QueueList struct {
	Queues []Queue `json:"queues"`
	// ConsumersError says why the consumers are missing.
	ConsumersError string `json:"consumersError"`
}

// Queues lists the queues of a stage by name.
func (s *Service) Queues(ctx context.Context, stageID string) (QueueList, error) {
	c, err := s.client(stageID)
	if err != nil {
		return QueueList{}, err
	}
	all, err := names(ctx, c.sqs)
	if err != nil {
		return QueueList{}, err
	}
	var list QueueList
	if list.Queues, err = describe(ctx, c.sqs, all); err != nil {
		return QueueList{}, err
	}
	sources := map[string][]QueueName{}
	for _, q := range list.Queues {
		if q.DeadLetter != nil {
			sources[q.DeadLetter.Name] = append(sources[q.DeadLetter.Name], q.QueueName)
		}
	}
	for i, q := range list.Queues {
		if found := sources[q.Name]; found != nil {
			list.Queues[i].Sources = found
		}
	}
	list.ConsumersError = addConsumers(ctx, c.lambda, list.Queues)
	return list, ctx.Err()
}

// parallelCalls keeps the list fast without flooding AWS.
const parallelCalls = 10

// describe reads the attributes of queues. One that cannot be read keeps its
// name and the error, one that is gone is left out. If none can be read, it
// returns the error.
func describe(ctx context.Context, client sqsAPI, names []QueueName) ([]Queue, error) {
	queues := make([]Queue, len(names))
	failed := make([]error, len(names))
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallelCalls)
	for i, name := range names {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			queues[i], failed[i] = read(ctx, client, name)
		})
	}
	wg.Wait()
	found := []Queue{}
	var first error
	readable := false
	for i, q := range queues {
		var gone *types.QueueDoesNotExist
		if errors.As(failed[i], &gone) {
			continue
		}
		if failed[i] != nil {
			first = cmp.Or(first, failed[i])
			q.Error = failed[i].Error()
		}
		readable = readable || failed[i] == nil
		found = append(found, q)
	}
	if first != nil && !readable {
		return nil, first
	}
	return found, ctx.Err()
}

func read(ctx context.Context, client sqsAPI, name QueueName) (Queue, error) {
	out, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{QueueUrl: &name.URL, AttributeNames: []types.QueueAttributeName{types.QueueAttributeNameAll}})
	if err != nil {
		return newQueue(name, nil), err
	}
	return newQueue(name, out.Attributes), nil
}

// addConsumers asks Lambda which functions read from the queues. It returns why
// that did not work, if so.
func addConsumers(ctx context.Context, client lambdaAPI, queues []Queue) string {
	consumers := map[string][]Consumer{}
	pages := lambda.NewListEventSourceMappingsPaginator(client, &lambda.ListEventSourceMappingsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return err.Error()
		}
		for _, m := range page.EventSourceMappings {
			// The ARN of a function has seven parts, a version or an alias may follow.
			parts := strings.Split(aws.ToString(m.FunctionArn), ":")
			if len(parts) < 7 {
				continue
			}
			state := aws.ToString(m.State)
			source := aws.ToString(m.EventSourceArn)
			consumers[source] = append(consumers[source], Consumer{
				ARN: strings.Join(parts[:7], ":"), Name: parts[6], BatchSize: int(aws.ToInt32(m.BatchSize)),
				Disabled: state == "Disabled" || state == "Disabling",
			})
		}
	}
	for i, q := range queues {
		found := consumers[q.ARN]
		if found == nil {
			continue
		}
		slices.SortFunc(found, func(a, b Consumer) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ARN, b.ARN), enabledFirst(a, b))
		})
		// Several aliases of a function may read from the same queue.
		queues[i].Consumers = slices.CompactFunc(found, func(a, b Consumer) bool { return a.ARN == b.ARN })
	}
	return ""
}

func enabledFirst(a, b Consumer) int {
	switch {
	case a.Disabled == b.Disabled:
		return 0
	case b.Disabled:
		return -1
	default:
		return 1
	}
}
