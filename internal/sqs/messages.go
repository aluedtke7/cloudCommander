package sqs

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

const (
	// batchSize is the most messages that SQS handles at once.
	batchSize = 10
	// patience is how many seconds SQS looks for messages. Without any, it only
	// asks some of its servers and often finds nothing in a small queue.
	patience = 2
	// reserved is how many seconds messages stay hidden from their consumers. In a
	// dead-letter queue nobody waits for them.
	reserved           = 60
	reservedDeadLetter = 300
)

// Message is a message that was received.
type Message struct {
	ID string `json:"id"`
	// Receipt is needed to delete or release the message.
	Receipt string `json:"receipt"`
	Body    string `json:"body"`
	// Sent is when it got into a queue first.
	Sent *time.Time `json:"sent"`
	// Receives counts this time as well.
	Receives   int         `json:"receives"`
	Group      string      `json:"group"`
	Attributes []Attribute `json:"attributes"`
}

// Attribute is a remark on a message.
type Attribute struct {
	Name  string `json:"name"`
	Value string `json:"value"` // binary data in Base64
}

// Batch is messages that were received together.
type Batch struct {
	Messages []Message `json:"messages"`
	// Until is when others can receive them again.
	Until time.Time `json:"until"`
}

// Receive gets some messages and hides them from the consumers for a while. SQS
// counts that as an attempt to process them, so a stage that is read-only does
// not allow it. The user has asked for it with a button, there is nothing to type.
func (s *Service) Receive(ctx context.Context, stageID, url string, deadLetter bool) (Batch, error) {
	client, err := s.reading(stageID, url)
	if err != nil {
		return Batch{}, err
	}
	seconds := reserved
	if deadLetter {
		seconds = reservedDeadLetter
	}
	batch := Batch{Messages: []Message{}, Until: time.Now().Add(time.Duration(seconds) * time.Second)}
	out, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl: &url, MaxNumberOfMessages: batchSize, WaitTimeSeconds: patience, VisibilityTimeout: int32(seconds),
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{
			types.MessageSystemAttributeNameSentTimestamp, types.MessageSystemAttributeNameApproximateReceiveCount, types.MessageSystemAttributeNameMessageGroupId,
		},
		MessageAttributeNames: []string{"All"},
	})
	if err != nil {
		return Batch{}, err
	}
	for _, m := range out.Messages {
		batch.Messages = append(batch.Messages, newMessage(m))
	}
	return batch, nil
}

func newMessage(m types.Message) Message {
	message := Message{
		ID: aws.ToString(m.MessageId), Receipt: aws.ToString(m.ReceiptHandle), Body: aws.ToString(m.Body),
		Group: m.Attributes[string(types.MessageSystemAttributeNameMessageGroupId)], Attributes: []Attribute{},
	}
	message.Receives, _ = strconv.Atoi(m.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)])
	if sent, err := strconv.ParseInt(m.Attributes[string(types.MessageSystemAttributeNameSentTimestamp)], 10, 64); err == nil {
		at := time.UnixMilli(sent)
		message.Sent = &at
	}
	for name, a := range m.MessageAttributes {
		value := aws.ToString(a.StringValue)
		if a.StringValue == nil {
			value = base64.StdEncoding.EncodeToString(a.BinaryValue)
		}
		message.Attributes = append(message.Attributes, Attribute{name, value})
	}
	slices.SortFunc(message.Attributes, func(a, b Attribute) int { return strings.Compare(a.Name, b.Name) })
	return message
}

// Release lets others receive messages again at once. If some cannot be released,
// it still tries the others.
func (s *Service) Release(ctx context.Context, stageID, url string, receipts []string) error {
	client, err := s.reading(stageID, url)
	if err != nil {
		return err
	}
	var failed error
	for batch := range slices.Chunk(receipts, batchSize) {
		in := &sqs.ChangeMessageVisibilityBatchInput{QueueUrl: &url}
		for i, receipt := range batch {
			in.Entries = append(in.Entries, types.ChangeMessageVisibilityBatchRequestEntry{Id: aws.String(strconv.Itoa(i)), ReceiptHandle: &receipt})
		}
		out, err := client.ChangeMessageVisibilityBatch(ctx, in)
		if err == nil && len(out.Failed) > 0 {
			err = problem(out.Failed[0])
		}
		failed = cmp.Or(failed, err)
	}
	return failed
}

func problem(failed types.BatchResultErrorEntry) error {
	return errors.New(aws.ToString(failed.Code) + ": " + aws.ToString(failed.Message))
}

// reading returns the client to look at messages, unless the stage is read-only.
func (s *Service) reading(stageID, url string) (sqsAPI, error) {
	name := newQueueName(url).Name
	return s.changing(stageID, url, name)
}
