package sns

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	arns   = "arn:aws:sns:eu-central-1:111122223333:"
	queues = "arn:aws:sqs:eu-central-1:111122223333:"
	orders = arns + "orders"
)

var (
	errNotAllowed = errors.New("not allowed")
	errReadOnly   = errors.New("read-only")
	errDenied     = errors.New("denied")
)

// fakeAWS returns two entries per page.
type fakeAWS struct {
	topics        []string // names
	subscriptions []types.Subscription
	foreign       []types.Subscription         // of other accounts, only listed for a topic
	attributes    map[string]map[string]string // by ARN of a topic or a subscription
	messages      map[string]string            // in queues, by name
	alarms        []cloudwatchtypes.MetricAlarm
	composites    []cloudwatchtypes.CompositeAlarm
	points        map[string][]metrics.Point // by topic and metric
	sent          []*sns.PublishInput
	denied        map[string]error // by call, or by call and ARN

	mu    sync.Mutex
	asked []string // topics whose attributes were read
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) ListTopics(_ context.Context, in *sns.ListTopicsInput, _ ...func(*sns.Options)) (*sns.ListTopicsOutput, error) {
	names, next := page(f.topics, in.NextToken)
	out := &sns.ListTopicsOutput{NextToken: next}
	for _, name := range names {
		out.Topics = append(out.Topics, types.Topic{TopicArn: aws.String(arns + name)})
	}
	return out, f.denied["ListTopics"]
}

func (f *fakeAWS) ListSubscriptions(_ context.Context, in *sns.ListSubscriptionsInput, _ ...func(*sns.Options)) (*sns.ListSubscriptionsOutput, error) {
	if in.NextToken != nil && f.denied["ListSubscriptions, second page"] != nil {
		return nil, f.denied["ListSubscriptions, second page"]
	}
	found, next := page(f.subscriptions, in.NextToken)
	return &sns.ListSubscriptionsOutput{Subscriptions: found, NextToken: next}, f.denied["ListSubscriptions"]
}

func (f *fakeAWS) ListSubscriptionsByTopic(_ context.Context, in *sns.ListSubscriptionsByTopicInput, _ ...func(*sns.Options)) (*sns.ListSubscriptionsByTopicOutput, error) {
	all := slices.DeleteFunc(slices.Concat(f.subscriptions, f.foreign), func(s types.Subscription) bool { return *s.TopicArn != *in.TopicArn })
	found, next := page(all, in.NextToken)
	return &sns.ListSubscriptionsByTopicOutput{Subscriptions: found, NextToken: next}, f.denied["ListSubscriptionsByTopic"]
}

func (f *fakeAWS) GetTopicAttributes(_ context.Context, in *sns.GetTopicAttributesInput, _ ...func(*sns.Options)) (*sns.GetTopicAttributesOutput, error) {
	f.mu.Lock()
	f.asked = append(f.asked, lastPart(*in.TopicArn))
	f.mu.Unlock()
	return &sns.GetTopicAttributesOutput{Attributes: f.attributes[*in.TopicArn]}, f.denied["GetTopicAttributes"]
}

func (f *fakeAWS) GetSubscriptionAttributes(_ context.Context, in *sns.GetSubscriptionAttributesInput, _ ...func(*sns.Options)) (*sns.GetSubscriptionAttributesOutput, error) {
	return &sns.GetSubscriptionAttributesOutput{Attributes: f.attributes[*in.SubscriptionArn]}, f.denied["GetSubscriptionAttributes "+*in.SubscriptionArn]
}

func (f *fakeAWS) Publish(_ context.Context, in *sns.PublishInput, options ...func(*sns.Options)) (*sns.PublishOutput, error) {
	var o sns.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return nil, errors.New("the message may be sent twice")
	}
	if err := f.denied["Publish"]; err != nil {
		return nil, err
	}
	f.sent = append(f.sent, in)
	return &sns.PublishOutput{MessageId: aws.String("id-1")}, nil
}

func (f *fakeAWS) GetQueueUrl(_ context.Context, in *sqs.GetQueueUrlInput, _ ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error) {
	return &sqs.GetQueueUrlOutput{QueueUrl: aws.String("https://sqs/" + *in.QueueOwnerAWSAccountId + "/" + *in.QueueName)}, f.denied["GetQueueUrl"]
}

func (f *fakeAWS) GetQueueAttributes(_ context.Context, in *sqs.GetQueueAttributesInput, _ ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error) {
	ready := string(sqstypes.QueueAttributeNameApproximateNumberOfMessages)
	return &sqs.GetQueueAttributesOutput{Attributes: map[string]string{ready: f.messages[*in.QueueUrl]}}, f.denied["GetQueueAttributes"]
}

func (f *fakeAWS) DescribeAlarms(_ context.Context, in *cloudwatch.DescribeAlarmsInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
	if aws.ToString(in.ActionPrefix) == "" || len(in.AlarmTypes) != 2 {
		return nil, errors.New("this asks for too much, or leaves out composite alarms")
	}
	found, next := page(f.alarms, in.NextToken)
	out := &cloudwatch.DescribeAlarmsOutput{MetricAlarms: found, NextToken: next}
	if in.NextToken == nil {
		out.CompositeAlarms = f.composites
	}
	return out, f.denied["DescribeAlarms"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		r := cloudwatchtypes.MetricDataResult{Id: q.Id}
		if *m.Namespace == "AWS/SNS" && *m.Dimensions[0].Name == "TopicName" && *q.MetricStat.Stat == "Sum" {
			for _, p := range f.points[*m.Dimensions[0].Value+" "+*m.MetricName] {
				r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
			}
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied["GetMetricData"]
}

// newFixture returns a service for the stage "dev", which asks for the name of a
// topic, and for "locked", which is read-only.
func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{attributes: map[string]map[string]string{}, messages: map[string]string{}, points: map[string][]metrics.Point{}, denied: map[string]error{}}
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

func subscription(topic, id, protocol, endpoint string) types.Subscription {
	if id != pending && id != deleted {
		id = arns + topic + ":" + id
	}
	return types.Subscription{TopicArn: aws.String(arns + topic), SubscriptionArn: &id, Protocol: &protocol, Endpoint: &endpoint, Owner: aws.String("111122223333")}
}

func TestTopics(t *testing.T) {
	s, f := newFixture(t)
	f.topics = []string{"orders", "Alerts", "stock.fifo", "foreign"}
	f.subscriptions = []types.Subscription{
		subscription("orders", "1", "sqs", queues+"metrics"), subscription("orders", "2", "lambda", "arn:aws:lambda:eu-central-1:111122223333:function:check:live"),
		subscription("orders", deleted, "sqs", queues+"gone"), subscription("Alerts", pending, "email", "ops@example.com"), subscription("elsewhere", "3", "sqs", queues+"x"),
	}
	f.attributes[arns+"foreign"] = map[string]string{"SubscriptionsConfirmed": "2", "SubscriptionsPending": "1"}
	f.attributes[arns+"stock.fifo"] = map[string]string{"SubscriptionsConfirmed": "0", "SubscriptionsPending": "0"}

	got, err := s.Topics(t.Context(), "dev")
	const owner = "111122223333"
	want := TopicList{Topics: []Topic{
		{TopicName{arns + "Alerts", "Alerts", false}, []Subscription{{"", "email", "ops@example.com", "ops@example.com", true, owner}}, nil},
		{TopicName{arns + "foreign", "foreign", false}, []Subscription{}, aws.Int(3)},
		{TopicName{orders, "orders", false}, []Subscription{
			{orders + ":2", "lambda", "arn:aws:lambda:eu-central-1:111122223333:function:check:live", "check", false, owner},
			{orders + ":1", "sqs", queues + "metrics", "metrics", false, owner},
		}, nil},
		{TopicName{arns + "stock.fifo", "stock.fifo", true}, []Subscription{}, aws.Int(0)},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Topics =\n%+v, %v, want\n%+v", got, err, want)
	}
	slices.Sort(f.asked)
	if !slices.Equal(f.asked, []string{"foreign", "stock.fifo"}) {
		t.Errorf("asked for the attributes of %v", f.asked)
	}

	f.denied["GetTopicAttributes"] = errDenied
	if got, err := s.Topics(t.Context(), "dev"); err != nil || got.Topics[1].Others != nil {
		t.Errorf("without permission for the attributes: %+v, %v", got, err)
	}
	f.denied["ListSubscriptions, second page"] = errDenied
	if got, err := s.Topics(t.Context(), "dev"); err != nil || got.SubscriptionsError != "denied" || len(got.Topics) != 4 || len(got.Topics[2].Subscriptions) != 0 {
		t.Errorf("without all subscriptions: %+v, %v", got, err)
	}
	f.denied["ListTopics"] = errDenied
	if _, err := s.Topics(t.Context(), "dev"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	if _, err := s.Topics(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestNames(t *testing.T) {
	s, f := newFixture(t)
	if got, err := s.Names(t.Context(), "dev"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without topics: %v, %v", got, err)
	}
	f.topics = []string{"b", "C", "a"}
	got, err := s.Names(t.Context(), "dev")
	if err != nil || len(got) != 3 || got[0].Name != "a" || got[1].Name != "b" || got[2].Name != "C" {
		t.Errorf("Names = %+v, %v", got, err)
	}
}

func TestEndpoints(t *testing.T) {
	for endpoint, want := range map[string][2]string{
		"https://hooks.example.com/services/token":                       {"https://hooks.example.com/services/token", "hooks.example.com"},
		"https://user:secret@example.com/x":                              {"https://user:xxxxx@example.com/x", "example.com"},
		"+4915112345678":                                                 {"+4915112345678", "+4915112345678"},
		"arn:aws:firehose:eu-central-1:111122223333:deliverystream/logs": {"arn:aws:firehose:eu-central-1:111122223333:deliverystream/logs", "logs"},
	} {
		if got := newSubscription(subscription("orders", "1", "https", endpoint)); got.Endpoint != want[0] || got.Name != want[1] {
			t.Errorf("%s = %q, %q, want %q", endpoint, got.Endpoint, got.Name, want)
		}
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	f.subscriptions = []types.Subscription{
		subscription("orders", "1", "sqs", queues+"incoming"), subscription("orders", "2", "https", "https://partner.example.com/in"), subscription("orders", pending, "email", "ops@example.com"),
	}
	f.foreign = []types.Subscription{subscription("orders", "3", "sqs", "arn:aws:sqs:eu-central-1:444455556666:theirs")}
	f.attributes[orders] = map[string]string{"DisplayName": "Orders", "Owner": "111122223333", "KmsMasterKeyId": "alias/aws/sns", "ContentBasedDeduplication": "true"}
	f.attributes[orders+":1"] = map[string]string{"FilterPolicy": "{}", "RawMessageDelivery": "true"}
	f.attributes[orders+":2"] = map[string]string{"FilterPolicy": `{"partner":[true]}`, "FilterPolicyScope": "MessageBody", "RedrivePolicy": `{"deadLetterTargetArn":"` + queues + `partner-dlq"}`}
	f.denied["GetSubscriptionAttributes "+orders+":3"] = errDenied
	f.messages["https://sqs/111122223333/partner-dlq"] = "38"
	alarm := func(name string, actions ...string) cloudwatchtypes.MetricAlarm {
		return cloudwatchtypes.MetricAlarm{AlarmName: &name, StateValue: cloudwatchtypes.StateValueOk, AlarmActions: actions}
	}
	f.alarms = []cloudwatchtypes.MetricAlarm{alarm("z", "other", orders), alarm("longer", orders+"-archive"), {AlarmName: aws.String("ok"), StateValue: cloudwatchtypes.StateValueAlarm, OKActions: []string{orders}}}
	f.composites = []cloudwatchtypes.CompositeAlarm{{AlarmName: aws.String("all"), StateValue: cloudwatchtypes.StateValueOk, AlarmActions: []string{orders}}}

	got, err := s.Details(t.Context(), "dev", orders)
	listed := func(s types.Subscription) Subscription { return newSubscription(s) }
	want := Details{
		Topic: TopicName{orders, "orders", false}, DisplayName: "Orders", Owner: "111122223333", KMSKey: "alias/aws/sns", ContentDeduplication: true,
		Subscriptions: []SubscriptionDetails{
			{Subscription: listed(f.subscriptions[0]), FilterScope: ScopeAttributes, Raw: true},
			{Subscription: listed(f.subscriptions[2]), FilterScope: ScopeAttributes},
			{Subscription: listed(f.subscriptions[1]), FilterPolicy: `{"partner":[true]}`, FilterScope: ScopeBody, DeadLetter: &DeadLetter{ARN: queues + "partner-dlq", Name: "partner-dlq", URL: "https://sqs/111122223333/partner-dlq", Messages: aws.Int(38)}},
			{Subscription: listed(f.foreign[0]), FilterScope: ScopeAttributes, Error: "denied"},
		},
		Alarms: []Alarm{{"all", "OK"}, {"ok", "ALARM"}, {"z", "OK"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}

	for _, call := range []string{"GetQueueAttributes", "GetQueueUrl"} {
		f.denied[call] = errDenied
		if got, err := s.Details(t.Context(), "dev", orders); err != nil || got.Subscriptions[2].DeadLetter.Error != "denied" || got.Subscriptions[2].DeadLetter.Messages != nil {
			t.Errorf("without %s: %+v, %v", call, got.Subscriptions, err)
		}
	}
	f.denied["ListSubscriptionsByTopic"], f.denied["DescribeAlarms"] = errDenied, errDenied
	if got, err := s.Details(t.Context(), "dev", orders); err != nil || got.SubscriptionsError != "denied" || got.AlarmsError != "denied" || got.Subscriptions == nil || got.Alarms == nil {
		t.Errorf("without the parts: %+v, %v", got, err)
	}
	f.denied["GetTopicAttributes"] = errDenied
	if _, err := s.Details(t.Context(), "dev", orders); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestDetailsOfATopicWithManySubscriptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		for i := range maxSubscriptions {
			f.subscriptions = append(f.subscriptions, subscription("orders", strconv.Itoa(i), "email", fmt.Sprintf("%d@example.com", i)))
		}
		if got, err := s.Details(t.Context(), "dev", orders); err != nil || len(got.Subscriptions) != maxSubscriptions || got.More {
			t.Errorf("%d subscriptions, more = %t, %v", len(got.Subscriptions), got.More, err)
		}
		f.subscriptions = append(f.subscriptions, subscription("orders", "last", "email", "last@example.com"))
		if got, err := s.Details(t.Context(), "dev", orders); err != nil || len(got.Subscriptions) != maxSubscriptions || !got.More {
			t.Errorf("%d subscriptions, more = %t, %v", len(got.Subscriptions), got.More, err)
		}
	})
}

func TestCallsStayBelowTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var begun []time.Time
		paced(t.Context(), 100, func(int) {
			mu.Lock()
			defer mu.Unlock()
			begun = append(begun, time.Now())
		})
		if len(begun) != 100 {
			t.Fatalf("%d calls, want 100", len(begun))
		}
		for i := range len(begun) - 30 {
			if begun[i+30].Sub(begun[i]) < time.Second {
				t.Fatalf("more than 30 calls in the second after call %d", i)
			}
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		calls := 0
		paced(ctx, firstCalls+5, func(int) { mu.Lock(); calls++; mu.Unlock() })
		if calls != firstCalls {
			t.Errorf("%d calls after the end, want %d", calls, firstCalls)
		}
	})
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		start := latestStart()
		f.points["orders "+published] = []metrics.Point{{At: start, Value: 7}}
		f.points["orders "+failed] = []metrics.Point{{At: start.Add(history - step), Value: 2}}
		f.points["orders "+delivered] = []metrics.Point{{At: start.Add(step), Value: 5}}
		f.points["orders "+filtered] = []metrics.Point{{At: start.Add(step), Value: 1}}
		at := func(i int, value float64) []*float64 {
			numbers := make([]*float64, history/step)
			numbers[i] = &value
			return numbers
		}
		last := int(history/step) - 1
		numbers := Numbers{Published: at(0, 7), Failed: at(last, 2)}
		got, err := s.Numbers(t.Context(), "dev", []string{"idle", "orders"})
		if err != nil || !reflect.DeepEqual(got["orders"], numbers) || len(got["idle"].Published) != last+1 {
			t.Errorf("Numbers = %+v, %v", got, err)
		}
		activity, err := s.Activity(t.Context(), "dev", "orders")
		if want := (Activity{numbers, at(1, 5), at(1, 1), start, 300}); err != nil || !reflect.DeepEqual(activity, want) {
			t.Errorf("Activity = %+v, %v, want %+v", activity, err, want)
		}
		f.denied["GetMetricData"] = errDenied
		if _, err := s.Numbers(t.Context(), "dev", []string{"orders"}); !errors.Is(err, errDenied) {
			t.Errorf("Numbers without permission: %v", err)
		}
		if _, err := s.Activity(t.Context(), "dev", "orders"); !errors.Is(err, errDenied) {
			t.Errorf("Activity without permission: %v", err)
		}
	})
}

func TestSend(t *testing.T) {
	s, f := newFixture(t)
	draft := Draft{Body: `{"id":1}`, Attributes: []Attribute{text("type", "created"), number("amount", "5"), array("tags", `["a"]`)}}
	for stageID, want := range map[string]error{"locked": errReadOnly, "dev": errNotAllowed} {
		if _, err := s.Send(t.Context(), stageID, orders, "order", draft); !errors.Is(err, want) {
			t.Errorf("Send in %s: %v, want %v", stageID, err, want)
		}
	}
	if _, err := s.Send(t.Context(), "prod", orders, "orders", draft); err == nil || len(f.sent) != 0 {
		t.Errorf("in a stage that is not signed in: %v, sent %v", err, f.sent)
	}
	if id, err := s.Send(t.Context(), "dev", orders, "orders", draft); err != nil || id != "id-1" {
		t.Fatalf("Send = %q, %v", id, err)
	}
	value := func(kind, text string) types.MessageAttributeValue {
		return types.MessageAttributeValue{DataType: &kind, StringValue: &text}
	}
	want := &sns.PublishInput{TopicArn: aws.String(orders), Message: aws.String(`{"id":1}`), MessageAttributes: map[string]types.MessageAttributeValue{
		"type": value("String", "created"), "amount": value("Number", "5"), "tags": value("String.Array", `["a"]`),
	}}
	if !reflect.DeepEqual(f.sent[0], want) {
		t.Errorf("sent %+v, want %+v", f.sent[0], want)
	}
	if _, err := s.Send(t.Context(), "dev", arns+"stock.fifo", "stock.fifo", Draft{Body: "x", Group: "g", Deduplication: "d"}); err != nil {
		t.Fatal(err)
	}
	if in := f.sent[1]; *in.MessageGroupId != "g" || *in.MessageDeduplicationId != "d" || in.MessageAttributes != nil {
		t.Errorf("to a FIFO topic: %+v", in)
	}
	f.denied["Publish"] = errDenied
	if _, err := s.Send(t.Context(), "dev", orders, "orders", draft); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 {
		t.Errorf("Filter = %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Kind{KindFIFO, "unknown", KindFailed}, Search: "order"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Kind{KindFailed, KindFIFO}) || got.Search != "order" {
		t.Errorf("Filter = %+v", got)
	}
}
