package sqs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// mustBeOnce makes sure that the SDK does not repeat a request.
func mustBeOnce(options []func(*sqs.Options)) error {
	var o sqs.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return errors.New("the request may be repeated")
	}
	return nil
}

func (f *fakeAWS) SendMessage(_ context.Context, in *sqs.SendMessageInput, options ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	f.changed, f.drafts = append(f.changed, "send"), append(f.drafts, in)
	return &sqs.SendMessageOutput{MessageId: aws.String("new")}, errors.Join(mustBeOnce(options), f.denied["change"])
}

func (f *fakeAWS) PurgeQueue(_ context.Context, in *sqs.PurgeQueueInput, options ...func(*sqs.Options)) (*sqs.PurgeQueueOutput, error) {
	f.changed = append(f.changed, "purge "+*in.QueueUrl)
	return &sqs.PurgeQueueOutput{}, errors.Join(mustBeOnce(options), f.denied["change"])
}

func (f *fakeAWS) StartMessageMoveTask(_ context.Context, in *sqs.StartMessageMoveTaskInput, options ...func(*sqs.Options)) (*sqs.StartMessageMoveTaskOutput, error) {
	f.changed = append(f.changed, fmt.Sprint("move ", *in.SourceArn, " ", aws.ToInt32(in.MaxNumberOfMessagesPerSecond), " ", in.DestinationArn == nil))
	return &sqs.StartMessageMoveTaskOutput{}, errors.Join(mustBeOnce(options), f.denied["change"])
}

func (f *fakeAWS) ListMessageMoveTasks(context.Context, *sqs.ListMessageMoveTasksInput, ...func(*sqs.Options)) (*sqs.ListMessageMoveTasksOutput, error) {
	return &sqs.ListMessageMoveTasksOutput{Results: f.moves}, f.denied["ListMessageMoveTasks"]
}

func (f *fakeAWS) CancelMessageMoveTask(_ context.Context, in *sqs.CancelMessageMoveTaskInput, _ ...func(*sqs.Options)) (*sqs.CancelMessageMoveTaskOutput, error) {
	f.changed = append(f.changed, "cancel "+*in.TaskHandle)
	return &sqs.CancelMessageMoveTaskOutput{}, f.denied["change"]
}

func TestActions(t *testing.T) {
	for want, act := range map[string]func(s *Service, stageID, typed string) error{
		"send": func(s *Service, stageID, typed string) error {
			_, err := s.Send(t.Context(), stageID, base+"orders", typed, Draft{Body: "{}"})
			return err
		},
		"delete r": func(s *Service, stageID, typed string) error {
			d, err := s.Delete(t.Context(), stageID, base+"orders", typed, []Handle{{"m", "r"}})
			if d.Error != "" {
				return errors.New(d.Error)
			}
			return err
		},
		"purge " + base + "orders": func(s *Service, stageID, typed string) error {
			return s.Purge(t.Context(), stageID, base+"orders", typed)
		},
		"move " + arns + "orders 0 true": func(s *Service, stageID, typed string) error {
			return s.Redrive(t.Context(), stageID, base+"orders", typed, 0)
		},
		"move " + arns + "orders 10 true": func(s *Service, stageID, typed string) error {
			return s.Redrive(t.Context(), stageID, base+"orders", typed, 10)
		},
		"cancel handle": func(s *Service, stageID, typed string) error {
			return s.StopRedrive(t.Context(), stageID, base+"orders", typed)
		},
	} {
		s, f := newFixture(t)
		f.moves = []types.ListMessageMoveTasksResultEntry{{Status: aws.String("RUNNING"), TaskHandle: aws.String("handle")}}
		for _, typed := range []string{"", "order", base + "orders"} {
			if err := act(s, "dev", typed); !errors.Is(err, errNotAllowed) {
				t.Errorf("%s, typed %q: error %v, want %v", want, typed, err, errNotAllowed)
			}
		}
		if err := act(s, "locked", "orders"); !errors.Is(err, errReadOnly) {
			t.Errorf("%s: error %v, want %v", want, err, errReadOnly)
		}
		if err := act(s, "prod", "orders"); err == nil {
			t.Errorf("%s: no error in a stage that is not signed in", want)
		}
		if len(f.changed) != 0 {
			t.Errorf("%s: changed %v without a confirmation", want, f.changed)
		}
		if err := act(s, "dev", "orders"); err != nil || !slices.Equal(f.changed, []string{want}) {
			t.Errorf("changed %v, %v, want %s", f.changed, err, want)
		}
		f.denied["change"] = errors.New("denied")
		if err := act(s, "dev", "orders"); err == nil {
			t.Errorf("%s: no error", want)
		}
	}
}

func TestSend(t *testing.T) {
	s, f := newFixture(t)
	draft := Draft{Body: "hello", Group: "g", Deduplication: "d", Attributes: []Attribute{{"source", "manual"}, {"trace", "1"}}}
	if id, err := s.Send(t.Context(), "dev", base+"orders.fifo", "orders.fifo", draft); err != nil || id != "new" {
		t.Errorf("Send = %q, %v", id, err)
	}
	in := f.drafts[0]
	if *in.MessageBody != "hello" || *in.MessageGroupId != "g" || *in.MessageDeduplicationId != "d" || len(in.MessageAttributes) != 2 || *in.MessageAttributes["source"].StringValue != "manual" || *in.MessageAttributes["trace"].DataType != "String" {
		t.Errorf("sent %+v", in)
	}
	if _, err := s.Send(t.Context(), "dev", base+"orders", "orders", Draft{Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if in := f.drafts[1]; in.MessageGroupId != nil || in.MessageDeduplicationId != nil || in.MessageAttributes != nil {
		t.Errorf("sent %+v", in)
	}
}

func TestStopRedriveWithoutMove(t *testing.T) {
	s, f := newFixture(t)
	for _, moves := range [][]types.ListMessageMoveTasksResultEntry{nil, {{Status: aws.String("COMPLETED")}}} {
		f.moves = moves
		if err := s.StopRedrive(t.Context(), "dev", base+"orders", "orders"); !errors.Is(err, errNoMove) {
			t.Errorf("error %v, want %v", err, errNoMove)
		}
	}
}
