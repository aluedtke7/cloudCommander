package sqs

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

var errNoMove = errors.New("no messages are being moved any more")

// changing returns the client for a change, if the stage allows it. As with all
// changes, typed is what the user has typed to confirm it: the name of the queue.
func (s *Service) changing(stageID, url, typed string) (sqsAPI, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	if err := s.allow(stageID, newQueueName(url).Name, typed); err != nil {
		return nil, err
	}
	return c.sqs, nil
}

// once stops the SDK from repeating a request whose answer got lost. It would
// send a message twice, or report that what has just begun is running already.
func once(o *sqs.Options) { o.Retryer = aws.NopRetryer{} }

// Draft is a message to send.
type Draft struct {
	Body string `json:"body"`
	// Group and Deduplication are only for a FIFO queue. The latter may be empty
	// if the queue takes it from the content.
	Group         string      `json:"group"`
	Deduplication string      `json:"deduplication"`
	Attributes    []Attribute `json:"attributes"`
}

// Send puts a message into a queue and returns its ID.
func (s *Service) Send(ctx context.Context, stageID, url, typed string, draft Draft) (string, error) {
	client, err := s.changing(stageID, url, typed)
	if err != nil {
		return "", err
	}
	in := &sqs.SendMessageInput{QueueUrl: &url, MessageBody: &draft.Body}
	if draft.Group != "" {
		in.MessageGroupId = &draft.Group
	}
	if draft.Deduplication != "" {
		in.MessageDeduplicationId = &draft.Deduplication
	}
	if len(draft.Attributes) > 0 {
		in.MessageAttributes = map[string]types.MessageAttributeValue{}
	}
	for _, a := range draft.Attributes {
		in.MessageAttributes[a.Name] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: &a.Value}
	}
	out, err := client.SendMessage(ctx, in, once)
	if err != nil {
		return "", err
	}
	return aws.ToString(out.MessageId), nil
}

// Handle identifies a message that was received.
type Handle struct {
	ID      string `json:"id"`
	Receipt string `json:"receipt"`
}

// Deletion says which messages are gone.
type Deletion struct {
	Deleted []string `json:"deleted"` // IDs
	// Error says why others are not.
	Error string `json:"error"`
}

// Delete deletes messages that were received and are still hidden.
func (s *Service) Delete(ctx context.Context, stageID, url, typed string, messages []Handle) (Deletion, error) {
	client, err := s.changing(stageID, url, typed)
	if err != nil {
		return Deletion{}, err
	}
	d := Deletion{Deleted: []string{}}
	for batch := range slices.Chunk(messages, batchSize) {
		in := &sqs.DeleteMessageBatchInput{QueueUrl: &url}
		for i, m := range batch {
			in.Entries = append(in.Entries, types.DeleteMessageBatchRequestEntry{Id: aws.String(strconv.Itoa(i)), ReceiptHandle: &m.Receipt})
		}
		out, err := client.DeleteMessageBatch(ctx, in)
		if err != nil {
			// Some may be gone already, which the page has to know.
			d.Error = err.Error()
			return d, nil
		}
		for _, done := range out.Successful {
			i, err := strconv.Atoi(aws.ToString(done.Id))
			if err != nil || i < 0 || i >= len(batch) {
				continue
			}
			d.Deleted = append(d.Deleted, batch[i].ID)
		}
		if len(out.Failed) > 0 {
			d.Error = problem(out.Failed[0]).Error()
		}
	}
	return d, nil
}

// Purge deletes all messages of a queue. That takes AWS up to a minute.
func (s *Service) Purge(ctx context.Context, stageID, url, typed string) error {
	client, err := s.changing(stageID, url, typed)
	if err != nil {
		return err
	}
	_, err = client.PurgeQueue(ctx, &sqs.PurgeQueueInput{QueueUrl: &url}, once)
	return err
}

// Redrive moves all messages of a dead-letter queue back to the queues they came
// from, at most perSecond of them, or as fast as possible if that is 0.
func (s *Service) Redrive(ctx context.Context, stageID, url, typed string, perSecond int) error {
	client, err := s.changing(stageID, url, typed)
	if err != nil {
		return err
	}
	q, err := read(ctx, client, newQueueName(url))
	if err != nil {
		return err
	}
	in := &sqs.StartMessageMoveTaskInput{SourceArn: &q.ARN}
	if perSecond > 0 {
		in.MaxNumberOfMessagesPerSecond = aws.Int32(int32(perSecond))
	}
	_, err = client.StartMessageMoveTask(ctx, in, once)
	return err
}

// StopRedrive ends a move. Messages that have been moved stay where they are.
func (s *Service) StopRedrive(ctx context.Context, stageID, url, typed string) error {
	client, err := s.changing(stageID, url, typed)
	if err != nil {
		return err
	}
	q, err := read(ctx, client, newQueueName(url))
	if err != nil {
		return err
	}
	move, err := latestMove(ctx, client, q.ARN)
	if err != nil {
		return err
	}
	if move == nil || move.Status != MoveRunning {
		return errNoMove
	}
	_, err = client.CancelMessageMoveTask(ctx, &sqs.CancelMessageMoveTaskInput{TaskHandle: move.handle})
	return err
}
