package sqs

import (
	"context"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// Details is a queue with those it belongs to.
type Details struct {
	Queue Queue `json:"queue"`
	// DeadLetter is its dead-letter queue, if it has one that can be read.
	DeadLetter *Queue `json:"deadLetter"`
	// Sources are the queues whose dead-letter queue this is.
	Sources []Queue `json:"sources"`
	// Move is the latest attempt to move the messages back to the sources.
	Move *Move `json:"move"`
	// The errors say why parts are missing. Each needs a permission of its own.
	DeadLetterError string `json:"deadLetterError"`
	SourcesError    string `json:"sourcesError"`
	ConsumersError  string `json:"consumersError"`
	MoveError       string `json:"moveError"`
}

// MoveStatus says how a move of messages is doing.
type MoveStatus string

const (
	MoveRunning    MoveStatus = "RUNNING"
	MoveCompleted  MoveStatus = "COMPLETED"
	MoveCancelling MoveStatus = "CANCELLING"
	MoveCancelled  MoveStatus = "CANCELLED"
	MoveFailed     MoveStatus = "FAILED"
)

// Move brings messages from a dead-letter queue back to where they came from.
type Move struct {
	Status  MoveStatus `json:"status"`
	Started time.Time  `json:"started"`
	Moved   int        `json:"moved"`
	// Total is nil until AWS knows how many there are.
	Total  *int64 `json:"total"`
	Reason string `json:"reason"` // why it has failed
	handle *string
}

// Details returns a queue with its dead-letter queue and its sources.
func (s *Service) Details(ctx context.Context, stageID, url string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	d := Details{Sources: []Queue{}}
	if d.Queue, err = read(ctx, c.sqs, newQueueName(url)); err != nil {
		return Details{}, err
	}
	if d.Queue.DeadLetter != nil {
		if other, err := read(ctx, c.sqs, d.Queue.DeadLetter.QueueName); err != nil {
			d.DeadLetterError = err.Error()
		} else {
			d.DeadLetter = &other
		}
	}
	sources, err := sourcesOf(ctx, c.sqs, url)
	if err == nil {
		d.Queue.Sources = sources
		d.Sources, err = describe(ctx, c.sqs, sources)
	}
	if err != nil {
		d.SourcesError = err.Error()
	}
	all := slices.Concat([]Queue{d.Queue}, d.Sources)
	d.ConsumersError = addConsumers(ctx, c.lambda, all)
	d.Queue, d.Sources = all[0], all[1:]
	// AWS refuses to answer for a queue that is no dead-letter queue.
	if len(d.Queue.Sources) > 0 {
		if d.Move, err = latestMove(ctx, c.sqs, d.Queue.ARN); err != nil {
			d.MoveError = err.Error()
		}
	}
	return d, ctx.Err()
}

func sourcesOf(ctx context.Context, client sqsAPI, url string) ([]QueueName, error) {
	found := []QueueName{}
	pages := sqs.NewListDeadLetterSourceQueuesPaginator(client, &sqs.ListDeadLetterSourceQueuesInput{QueueUrl: &url, MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, url := range page.QueueUrls {
			found = append(found, newQueueName(url))
		}
	}
	return found, nil
}

// latestMove returns nil if there was none.
func latestMove(ctx context.Context, client sqsAPI, arn string) (*Move, error) {
	out, err := client.ListMessageMoveTasks(ctx, &sqs.ListMessageMoveTasksInput{SourceArn: &arn, MaxResults: aws.Int32(1)})
	if err != nil || len(out.Results) == 0 {
		return nil, err
	}
	r := out.Results[0]
	return &Move{
		Status: MoveStatus(aws.ToString(r.Status)), Started: time.UnixMilli(r.StartedTimestamp), Moved: int(r.ApproximateNumberOfMessagesMoved),
		Total: r.ApproximateNumberOfMessagesToMove, Reason: aws.ToString(r.FailureReason), handle: r.TaskHandle,
	}, nil
}
