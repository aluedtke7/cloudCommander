package sqs

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	metrictypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/aws/smithy-go"

	"github.com/aluedtke7/cloudCommander/internal/consumers"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	base = "https://sqs.eu-central-1.amazonaws.com/111122223333/"
	arns = "arn:aws:sqs:eu-central-1:111122223333:"
)

var (
	errNotAllowed = errors.New("not allowed")
	errReadOnly   = errors.New("read-only")
)

// fakeAWS returns two entries per page.
type fakeAWS struct {
	queues     []string // names
	attributes map[string]map[string]string
	sources    map[string][]string // names, by dead-letter queue
	mappings   []lambdatypes.EventSourceMappingConfiguration
	points     map[string][]metrics.Point // by queue and metric
	messages   []types.Message
	received   []*sqs.ReceiveMessageInput
	moves      []types.ListMessageMoveTasksResultEntry
	changed    []string // what has been done
	drafts     []*sqs.SendMessageInput
	rejected   map[string]bool  // receipts that cannot be used
	denied     map[string]error // by call, or by call and name of the queue
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func urls(names []string) []string {
	found := make([]string, len(names))
	for i, name := range names {
		found[i] = base + name
	}
	return found
}

func (f *fakeAWS) ListQueues(_ context.Context, in *sqs.ListQueuesInput, _ ...func(*sqs.Options)) (*sqs.ListQueuesOutput, error) {
	if in.MaxResults == nil {
		return nil, errors.New("SQS would leave out the rest")
	}
	found, next := page(f.queues, in.NextToken)
	return &sqs.ListQueuesOutput{QueueUrls: urls(found), NextToken: next}, f.denied["ListQueues"]
}

func (f *fakeAWS) GetQueueAttributes(_ context.Context, in *sqs.GetQueueAttributesInput, _ ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error) {
	name := newQueueName(*in.QueueUrl).Name
	attributes := map[string]string{"QueueArn": arns + name}
	for key, value := range f.attributes[name] {
		attributes[key] = value
	}
	if err := f.denied["GetQueueAttributes "+name]; err != nil {
		return nil, err
	}
	return &sqs.GetQueueAttributesOutput{Attributes: attributes}, f.denied["GetQueueAttributes"]
}

func (f *fakeAWS) ListDeadLetterSourceQueues(_ context.Context, in *sqs.ListDeadLetterSourceQueuesInput, _ ...func(*sqs.Options)) (*sqs.ListDeadLetterSourceQueuesOutput, error) {
	if in.MaxResults == nil {
		return nil, errors.New("SQS would leave out the rest")
	}
	found, next := page(f.sources[newQueueName(*in.QueueUrl).Name], in.NextToken)
	return &sqs.ListDeadLetterSourceQueuesOutput{QueueUrls: urls(found), NextToken: next}, f.denied["ListDeadLetterSourceQueues"]
}

func (f *fakeAWS) ListEventSourceMappings(_ context.Context, in *lambda.ListEventSourceMappingsInput, _ ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error) {
	found, next := page(f.mappings, in.Marker)
	return &lambda.ListEventSourceMappingsOutput{EventSourceMappings: found, NextMarker: next}, f.denied["ListEventSourceMappings"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		r := metrictypes.MetricDataResult{Id: q.Id}
		for _, p := range f.points[*m.Dimensions[0].Value+" "+*m.MetricName] {
			if !p.At.Before(*in.StartTime) && p.At.Before(*in.EndTime) {
				r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
			}
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied["GetMetricData"]
}

// newFixture returns a service for the stage "dev", which asks for the name of a
// queue, and for "locked", which is read-only.
func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}, attributes: map[string]map[string]string{}, sources: map[string][]string{}, points: map[string][]metrics.Point{}, rejected: map[string]bool{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID == "prod" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f, f}, nil
	}, func(stageID, resource, typed string) error {
		switch {
		case stageID == "locked":
			return errReadOnly
		case typed != resource:
			return errNotAllowed
		}
		return nil
	}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func mapping(queue, function, state string) lambdatypes.EventSourceMappingConfiguration {
	return lambdatypes.EventSourceMappingConfiguration{
		EventSourceArn: aws.String(arns + queue), FunctionArn: aws.String("arn:aws:lambda:eu-central-1:111122223333:function:" + function),
		State: &state, BatchSize: aws.Int32(10),
	}
}

func redrivePolicy(deadLetter, most string) string {
	return `{"deadLetterTargetArn":"` + arns + deadLetter + `","maxReceiveCount":` + most + `}`
}

func TestQueues(t *testing.T) {
	s, f := newFixture(t)
	f.queues = []string{"orders", "Audit", "orders-dlq", "invoices.fifo", "gone"}
	f.attributes["orders"] = map[string]string{
		"ApproximateNumberOfMessages": "14", "ApproximateNumberOfMessagesNotVisible": "3", "ApproximateNumberOfMessagesDelayed": "2",
		"VisibilityTimeout": "30", "MessageRetentionPeriod": "345600", "DelaySeconds": "5", "SqsManagedSseEnabled": "true",
		"CreatedTimestamp": "1700000000", "RedrivePolicy": redrivePolicy("orders-dlq", `"5"`),
	}
	f.attributes["invoices.fifo"] = map[string]string{
		"FifoQueue": "true", "ContentBasedDeduplication": "true", "KmsMasterKeyId": "alias/queues", "RedrivePolicy": redrivePolicy("elsewhere.fifo", "3"),
	}
	f.denied["GetQueueAttributes gone"] = &types.QueueDoesNotExist{}
	f.mappings = []lambdatypes.EventSourceMappingConfiguration{
		mapping("orders", "validate:live", "Enabled"), mapping("other", "worker", "Enabled"), mapping("orders", "archive", "Disabled"), mapping("orders", "validate:old", "Disabled"), {},
	}
	got, err := s.Queues(t.Context(), "dev")
	created := time.Unix(1700000000, 0)
	name := func(name string) QueueName { return QueueName{base + name, name} }
	plain := func(n string) Queue {
		return Queue{QueueName: name(n), ARN: arns + n, Sources: []QueueName{}, Consumers: []consumers.Consumer{}}
	}
	orders := plain("orders")
	orders.Ready, orders.InFlight, orders.Delayed, orders.Hidden, orders.Retention, orders.Delay = 14, 3, 2, 30, 345600, 5
	orders.Encrypted, orders.Created, orders.DeadLetter = true, &created, &DeadLetter{name("orders-dlq"), 5}
	orders.Consumers = []consumers.Consumer{
		{ARN: "arn:aws:lambda:eu-central-1:111122223333:function:archive", Name: "archive", BatchSize: 10, Disabled: true},
		{ARN: "arn:aws:lambda:eu-central-1:111122223333:function:validate", Name: "validate", BatchSize: 10},
	}
	invoices := plain("invoices.fifo")
	invoices.FIFO, invoices.ContentDeduplication, invoices.KMSKey, invoices.Encrypted = true, true, "alias/queues", true
	invoices.DeadLetter = &DeadLetter{name("elsewhere.fifo"), 3}
	letters := plain("orders-dlq")
	letters.Sources = []QueueName{name("orders")}
	if want := (QueueList{Queues: []Queue{plain("Audit"), invoices, orders, letters}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Queues =\n%+v, %v, want\n%+v", got, err, want)
	}
}

func TestQueuesWithoutPermissions(t *testing.T) {
	s, f := newFixture(t)
	f.queues = []string{"a", "b", "c"}
	f.denied["GetQueueAttributes b"] = errors.New("denied b")
	f.denied["ListEventSourceMappings"] = errors.New("denied mappings")
	got, err := s.Queues(t.Context(), "dev")
	if err != nil || len(got.Queues) != 3 || got.Queues[1].Error != "denied b" || got.Queues[1].Name != "b" || got.Queues[0].Error != "" || got.ConsumersError != "denied mappings" {
		t.Errorf("Queues = %+v, %v", got, err)
	}
	throttled := &smithy.GenericAPIError{Code: "RequestThrottled"}
	f.denied["GetQueueAttributes"] = throttled
	if _, err := s.Queues(t.Context(), "dev"); err == nil {
		t.Error("no error although no queue can be read")
	}
	expired := &smithy.GenericAPIError{Code: "ExpiredToken"}
	f.denied["ListQueues"] = expired
	if _, err := s.Queues(t.Context(), "dev"); !errors.Is(err, expired) {
		t.Errorf("error %v, want %v", err, expired)
	}
	if _, err := s.Names(t.Context(), "dev"); !errors.Is(err, expired) {
		t.Errorf("Names: error %v, want %v", err, expired)
	}
	if _, err := s.Queues(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestNoQueues(t *testing.T) {
	s, _ := newFixture(t)
	if got, err := s.Queues(t.Context(), "dev"); err != nil || got.Queues == nil || len(got.Queues) != 0 {
		t.Errorf("Queues = %+v, %v", got, err)
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	f.attributes["orders"] = map[string]string{"RedrivePolicy": redrivePolicy("orders-dlq", "5")}
	f.attributes["orders-dlq"] = map[string]string{"ApproximateNumberOfMessages": "14"}
	f.sources["orders-dlq"] = []string{"orders", "returns", "refunds"}
	f.mappings = []lambdatypes.EventSourceMappingConfiguration{mapping("orders", "validate", "Enabled")}
	f.moves = []types.ListMessageMoveTasksResultEntry{{Status: aws.String("RUNNING"), StartedTimestamp: 1700000000000, ApproximateNumberOfMessagesMoved: 5, ApproximateNumberOfMessagesToMove: aws.Int64(14)}}

	d, err := s.Details(t.Context(), "dev", base+"orders")
	if err != nil || d.DeadLetter == nil || d.DeadLetter.Ready != 14 || len(d.Sources) != 0 || d.Move != nil || len(d.Queue.Consumers) != 1 {
		t.Errorf("orders: Details = %+v, %v", d, err)
	}
	d, err = s.Details(t.Context(), "dev", base+"orders-dlq")
	if err != nil || d.DeadLetter != nil || len(d.Sources) != 3 || len(d.Queue.Sources) != 3 || d.Sources[0].DeadLetter.MaxReceives != 5 || d.Sources[0].Consumers[0].Name != "validate" {
		t.Errorf("orders-dlq: Details = %+v, %v", d, err)
	}
	if m := d.Move; m == nil || m.Status != MoveRunning || m.Moved != 5 || *m.Total != 14 || !m.Started.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("Move = %+v", d.Move)
	}

	for _, call := range []string{"GetQueueAttributes orders-dlq", "ListDeadLetterSourceQueues", "ListEventSourceMappings", "ListMessageMoveTasks"} {
		f.denied[call] = errors.New(call)
	}
	d, err = s.Details(t.Context(), "dev", base+"orders")
	if err != nil || d.DeadLetterError != "GetQueueAttributes orders-dlq" || d.SourcesError != "ListDeadLetterSourceQueues" || d.ConsumersError != "ListEventSourceMappings" {
		t.Errorf("without permissions: Details = %+v, %v", d, err)
	}
	delete(f.denied, "GetQueueAttributes orders-dlq")
	delete(f.denied, "ListDeadLetterSourceQueues")
	if d, err = s.Details(t.Context(), "dev", base+"orders-dlq"); err != nil || d.MoveError != "ListMessageMoveTasks" {
		t.Errorf("without permission for moves: Details = %+v, %v", d, err)
	}
	f.denied["GetQueueAttributes"] = errors.New("no")
	if _, err := s.Details(t.Context(), "dev", base+"orders"); !errors.Is(err, f.denied["GetQueueAttributes"]) {
		t.Errorf("error %v", err)
	}
}

func values(history []*float64) map[int]float64 {
	found := map[int]float64{}
	for i, v := range history {
		if v != nil {
			found[i] = *v
		}
	}
	return found
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		time.Sleep(2 * time.Minute) // not at the begin of a step
		end := time.Now().Truncate(step)
		f.points["orders "+ready] = []metrics.Point{{At: end.Add(-step), Value: 14}, {At: end.Add(-history), Value: 3}}
		f.points["orders "+age] = []metrics.Point{{At: end.Add(-4 * step), Value: 90}}
		f.points["orders "+sent] = []metrics.Point{{At: end.Add(-2 * step), Value: 41}}
		f.points["orders "+deleted] = []metrics.Point{{At: end.Add(-2 * step), Value: 40}}
		f.points["idle "+age] = []metrics.Point{{At: end.Add(-5 * step), Value: 90}}
		f.points["orders-dlq "+ready] = []metrics.Point{{At: end.Add(-step), Value: 2}}

		numbers, err := s.Numbers(t.Context(), "dev", []string{"orders", "idle"})
		if err != nil || !reflect.DeepEqual(values(numbers["orders"].Ready), map[int]float64{0: 3, 35: 14}) || aws.ToFloat64(numbers["orders"].Age) != 90 {
			t.Errorf("Numbers = %+v, %v", numbers, err)
		}
		if numbers["idle"].Age != nil {
			t.Errorf("age %v of an idle queue, want none", *numbers["idle"].Age)
		}
		a, err := s.Activity(t.Context(), "dev", "orders", "orders-dlq")
		if err != nil || !reflect.DeepEqual(values(a.Sent), map[int]float64{34: 41}) || !reflect.DeepEqual(values(a.Deleted), map[int]float64{34: 40}) ||
			!reflect.DeepEqual(values(a.DeadLetters), map[int]float64{35: 2}) || !a.Start.Equal(end.Add(-history)) || a.Step != 300 || aws.ToFloat64(a.Age) != 90 {
			t.Errorf("Activity = %+v, %v", a, err)
		}
		if a, err := s.Activity(t.Context(), "dev", "orders", ""); err != nil || a.DeadLetters != nil {
			t.Errorf("Activity = %+v, %v", a, err)
		}
		f.denied["GetMetricData"] = errors.New("denied")
		if _, err := s.Numbers(t.Context(), "dev", []string{"orders"}); err == nil {
			t.Error("Numbers: no error")
		}
		if _, err := s.Activity(t.Context(), "dev", "orders", ""); err == nil {
			t.Error("Activity: no error")
		}
	})
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 {
		t.Errorf("Filter = %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindFIFO, "unknown", KindBacklog}, Search: "ord"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Kind{KindBacklog, KindFIFO}) || got.Search != "ord" {
		t.Errorf("Filter = %+v", got)
	}
	if got := s.Filter("prod"); got.Search != "" {
		t.Errorf("the filter of another stage is %+v", got)
	}
}
