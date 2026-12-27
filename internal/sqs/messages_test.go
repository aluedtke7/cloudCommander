package sqs

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

func (f *fakeAWS) ReceiveMessage(_ context.Context, in *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	f.received = append(f.received, in)
	return &sqs.ReceiveMessageOutput{Messages: f.messages}, f.denied["ReceiveMessage"]
}

func (f *fakeAWS) ChangeMessageVisibilityBatch(_ context.Context, in *sqs.ChangeMessageVisibilityBatchInput, _ ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityBatchOutput, error) {
	out := &sqs.ChangeMessageVisibilityBatchOutput{}
	for _, e := range in.Entries {
		if f.rejected[*e.ReceiptHandle] {
			out.Failed = append(out.Failed, types.BatchResultErrorEntry{Id: e.Id, Code: aws.String("ReceiptHandleIsInvalid"), Message: aws.String("expired")})
			continue
		}
		f.changed = append(f.changed, "release "+*e.ReceiptHandle+" "+strconv.Itoa(int(e.VisibilityTimeout)))
	}
	return out, f.denied["change"]
}

func (f *fakeAWS) DeleteMessageBatch(_ context.Context, in *sqs.DeleteMessageBatchInput, _ ...func(*sqs.Options)) (*sqs.DeleteMessageBatchOutput, error) {
	if len(in.Entries) > batchSize {
		return nil, &types.TooManyEntriesInBatchRequest{}
	}
	out := &sqs.DeleteMessageBatchOutput{}
	for _, e := range in.Entries {
		if f.rejected[*e.ReceiptHandle] {
			out.Failed = append(out.Failed, types.BatchResultErrorEntry{Id: e.Id, Code: aws.String("ReceiptHandleIsInvalid"), Message: aws.String("expired")})
			continue
		}
		f.changed = append(f.changed, "delete "+*e.ReceiptHandle)
		out.Successful = append(out.Successful, types.DeleteMessageBatchResultEntry{Id: e.Id})
	}
	return out, f.denied["change"]
}

func TestReceive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		sentAt := time.UnixMilli(1700000000123)
		f.messages = []types.Message{
			{
				MessageId: aws.String("m1"), ReceiptHandle: aws.String("r1"), Body: aws.String("{}"),
				Attributes: map[string]string{"SentTimestamp": "1700000000123", "ApproximateReceiveCount": "6", "MessageGroupId": "g"},
				MessageAttributes: map[string]types.MessageAttributeValue{
					"source": {StringValue: aws.String("shop")}, "image": {BinaryValue: []byte("abc")},
				},
			},
			{MessageId: aws.String("m2")},
		}
		now := time.Now()
		got, err := s.Receive(t.Context(), "dev", base+"orders", false)
		want := Batch{Until: now.Add(time.Minute), Messages: []Message{
			{ID: "m1", Receipt: "r1", Body: "{}", Sent: &sentAt, Receives: 6, Group: "g", Attributes: []Attribute{{"image", "YWJj"}, {"source", "shop"}}},
			{ID: "m2", Attributes: []Attribute{}},
		}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Receive =\n%+v, %v, want\n%+v", got, err, want)
		}
		if got, err := s.Receive(t.Context(), "dev", base+"orders-dlq", true); err != nil || !got.Until.Equal(now.Add(5*time.Minute)) {
			t.Errorf("dead-letter queue: Receive = %+v, %v", got, err)
		}
		for i, seconds := range []int32{60, 300} {
			if in := f.received[i]; in.VisibilityTimeout != seconds || in.WaitTimeSeconds == 0 || in.MaxNumberOfMessages != 10 {
				t.Errorf("asked with %+v", in)
			}
		}
		f.denied["ReceiveMessage"] = errors.New("denied")
		if _, err := s.Receive(t.Context(), "dev", base+"orders", false); !errors.Is(err, f.denied["ReceiveMessage"]) {
			t.Errorf("error %v", err)
		}
	})
}

func TestReadOnlyStageReceivesNothing(t *testing.T) {
	s, f := newFixture(t)
	if _, err := s.Receive(t.Context(), "locked", base+"orders", false); !errors.Is(err, errReadOnly) {
		t.Errorf("Receive: error %v, want %v", err, errReadOnly)
	}
	if err := s.Release(t.Context(), "locked", base+"orders", []string{"r"}); !errors.Is(err, errReadOnly) {
		t.Errorf("Release: error %v, want %v", err, errReadOnly)
	}
	if len(f.received)+len(f.changed) != 0 {
		t.Errorf("received %v, changed %v", f.received, f.changed)
	}
}

func TestRelease(t *testing.T) {
	s, f := newFixture(t)
	if err := s.Release(t.Context(), "dev", base+"orders", []string{"r1", "r2"}); err != nil || !slices.Equal(f.changed, []string{"release r1 0", "release r2 0"}) {
		t.Errorf("changed %v, %v", f.changed, err)
	}
	f.rejected["r3"], f.changed = true, nil
	receipts := append([]string{"r3"}, slices.Repeat([]string{"r"}, 11)...)
	if err := s.Release(t.Context(), "dev", base+"orders", receipts); err == nil || err.Error() != "ReceiptHandleIsInvalid: expired" || len(f.changed) != 11 {
		t.Errorf("released %d, error %v", len(f.changed), err)
	}
	f.denied["change"] = errors.New("denied")
	if err := s.Release(t.Context(), "dev", base+"orders", []string{"r1"}); !errors.Is(err, f.denied["change"]) {
		t.Errorf("error %v", err)
	}
}

func TestDelete(t *testing.T) {
	s, f := newFixture(t)
	var messages []Handle
	for i := range 12 {
		messages = append(messages, Handle{"m" + strconv.Itoa(i), "r" + strconv.Itoa(i)})
	}
	f.rejected["r1"] = true
	got, err := s.Delete(t.Context(), "dev", base+"orders", "orders", messages)
	if err != nil || len(got.Deleted) != 11 || slices.Contains(got.Deleted, "m1") || got.Deleted[10] != "m11" || got.Error != "ReceiptHandleIsInvalid: expired" {
		t.Errorf("Delete = %+v, %v", got, err)
	}
	f.denied["change"] = errors.New("denied")
	if got, err := s.Delete(t.Context(), "dev", base+"orders", "orders", messages); err != nil || got.Error != "denied" {
		t.Errorf("Delete = %+v, %v", got, err)
	}
}
