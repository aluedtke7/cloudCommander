package lambda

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
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

const arnPrefix = "arn:aws:lambda:eu-central-1:111122223333:function:"

var errNotAllowed = errors.New("not allowed")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	functions []types.FunctionConfiguration
	aliases   []types.AliasConfiguration
	mappings  map[string][]types.EventSourceMappingConfiguration // by qualifier
	policies  map[string]string                                  // by qualifier
	points    map[string]metrictypes.MetricDataResult            // by function, metric and statistic
	queries   []int                                              // how many each request had
	logs      []logtypes.FilteredLogEvent                        // oldest first
	denied    map[string]error                                   // by call
	invoked   []*lambda.InvokeInput
	attempts  int                  // the SDK may make to invoke a function
	output    *lambda.InvokeOutput // of a function
	block     chan struct{}        // until it is closed, functions are running
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) ListFunctions(_ context.Context, in *lambda.ListFunctionsInput, _ ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error) {
	functions, next := page(f.functions, in.Marker)
	return &lambda.ListFunctionsOutput{Functions: functions, NextMarker: next}, f.denied["ListFunctions"]
}

func (f *fakeAWS) GetFunctionConfiguration(_ context.Context, in *lambda.GetFunctionConfigurationInput, _ ...func(*lambda.Options)) (*lambda.GetFunctionConfigurationOutput, error) {
	for _, c := range f.functions {
		if *c.FunctionName == *in.FunctionName {
			return &lambda.GetFunctionConfigurationOutput{
				FunctionArn: c.FunctionArn, FunctionName: c.FunctionName, Runtime: c.Runtime, MemorySize: c.MemorySize,
				State: types.StateActive, LastUpdateStatus: types.LastUpdateStatusSuccessful,
				DeadLetterConfig: &types.DeadLetterConfig{TargetArn: aws.String("arn:aws:sqs:eu-central-1:111122223333:failed")},
			}, f.denied["GetFunctionConfiguration"]
		}
	}
	return nil, &types.ResourceNotFoundException{}
}

func (f *fakeAWS) ListAliases(_ context.Context, in *lambda.ListAliasesInput, _ ...func(*lambda.Options)) (*lambda.ListAliasesOutput, error) {
	aliases, next := page(f.aliases, in.Marker)
	return &lambda.ListAliasesOutput{Aliases: aliases, NextMarker: next}, f.denied["ListAliases"]
}

func (f *fakeAWS) ListEventSourceMappings(_ context.Context, in *lambda.ListEventSourceMappingsInput, _ ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error) {
	mappings, next := page(f.mappings[*in.FunctionName], in.Marker)
	return &lambda.ListEventSourceMappingsOutput{EventSourceMappings: mappings, NextMarker: next}, f.denied["ListEventSourceMappings"]
}

func (f *fakeAWS) GetPolicy(_ context.Context, in *lambda.GetPolicyInput, _ ...func(*lambda.Options)) (*lambda.GetPolicyOutput, error) {
	if err := f.denied["GetPolicy"]; err != nil {
		return nil, err
	}
	policy, ok := f.policies[aws.ToString(in.Qualifier)]
	if !ok {
		return nil, &types.ResourceNotFoundException{}
	}
	return &lambda.GetPolicyOutput{Policy: &policy}, nil
}

// GetMetricData spreads the results over two pages, each with one value.
func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	if len(in.MetricDataQueries) > 500 {
		return nil, errors.New("too many queries")
	}
	out := &cloudwatch.GetMetricDataOutput{}
	if in.NextToken == nil {
		f.queries = append(f.queries, len(in.MetricDataQueries))
		out.NextToken = aws.String("1")
	}
	for _, q := range in.MetricDataQueries {
		metric := q.MetricStat.Metric
		all := f.points[*metric.Dimensions[0].Value+" "+*metric.MetricName+" "+*q.MetricStat.Stat]
		i, _ := strconv.Atoi(aws.ToString(in.NextToken))
		if i < len(all.Values) {
			out.MetricDataResults = append(out.MetricDataResults, metrictypes.MetricDataResult{Id: q.Id, Values: all.Values[i : i+1], Timestamps: all.Timestamps[i : i+1], StatusCode: all.StatusCode})
		}
	}
	return out, f.denied["GetMetricData"]
}

// FilterLogEvents ignores the pattern, so that other lines must do no harm.
func (f *fakeAWS) FilterLogEvents(_ context.Context, in *cloudwatchlogs.FilterLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	if in.StartFromHead == nil {
		return nil, errors.New("the order is not clear")
	}
	all := slices.Clone(f.logs)
	if !*in.StartFromHead {
		slices.Reverse(all)
	}
	var found []logtypes.FilteredLogEvent
	for _, e := range all {
		if *e.Timestamp >= *in.StartTime && *e.Timestamp <= *in.EndTime {
			found = append(found, e)
		}
	}
	events, next := page(found, in.NextToken)
	return &cloudwatchlogs.FilterLogEventsOutput{Events: events, NextToken: next}, f.denied["FilterLogEvents"]
}

func (f *fakeAWS) GetLogEvents(_ context.Context, in *cloudwatchlogs.GetLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error) {
	var found []logtypes.OutputLogEvent
	for _, e := range f.logs {
		if *e.LogStreamName == *in.LogStreamName && *e.Timestamp >= *in.StartTime && *e.Timestamp < *in.EndTime {
			found = append(found, logtypes.OutputLogEvent{Timestamp: e.Timestamp, Message: e.Message})
		}
	}
	last := len(found) // the end of the page
	if in.NextToken != nil {
		last, _ = strconv.Atoi(*in.NextToken)
	}
	first := max(0, last-2)
	return &cloudwatchlogs.GetLogEventsOutput{Events: found[first:last], NextBackwardToken: aws.String(strconv.Itoa(first))}, f.denied["GetLogEvents"]
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{denied: map[string]error{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f, f}, nil
	}, func(_, resource, typed string) error {
		if typed != resource {
			return errNotAllowed
		}
		return nil
	}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func function(name string, change func(*types.FunctionConfiguration)) types.FunctionConfiguration {
	c := types.FunctionConfiguration{
		FunctionName: &name, FunctionArn: aws.String(arnPrefix + name), Runtime: types.RuntimePython313, PackageType: types.PackageTypeZip,
		Architectures: []types.Architecture{types.ArchitectureArm64}, MemorySize: aws.Int32(512), Timeout: aws.Int32(30),
		LastModified: aws.String("2026-12-19T09:22:00.000+0000"),
	}
	if change != nil {
		change(&c)
	}
	return c
}

func TestFunctions(t *testing.T) {
	s, f := newFixture(t)
	f.functions = []types.FunctionConfiguration{
		function("stock", func(c *types.FunctionConfiguration) { c.Runtime = types.RuntimePython39 }),
		function("Orders", nil),
		function("pdf", func(c *types.FunctionConfiguration) {
			c.Runtime, c.PackageType = "", types.PackageTypeImage
			c.LoggingConfig = &types.LoggingConfig{LogGroup: aws.String("/shared")}
		}),
	}
	got, err := s.Functions(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2026, 12, 19, 9, 22, 0, 0, time.UTC)
	for i := range got {
		if got[i].Modified == nil || !got[i].Modified.Equal(modified) {
			t.Errorf("%s was modified at %v", got[i].Name, got[i].Modified)
		}
		got[i].Modified = nil
	}
	want := []Function{
		{ARN: arnPrefix + "Orders", Name: "Orders", Runtime: "python3.13", Architecture: "arm64", Memory: 512, Timeout: 30, LogGroup: "/aws/lambda/Orders"},
		{ARN: arnPrefix + "pdf", Name: "pdf", Container: true, Architecture: "arm64", Memory: 512, Timeout: 30, LogGroup: "/shared"},
		{ARN: arnPrefix + "stock", Name: "stock", Runtime: "python3.9", Outdated: true, Architecture: "arm64", Memory: 512, Timeout: 30, LogGroup: "/aws/lambda/stock"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Functions =\n%+v, want\n%+v", got, want)
	}
}

func TestErrorsReachTheCaller(t *testing.T) {
	denied := errors.New("denied")
	calls := map[string]func(*Service, context.Context, string) error{
		"ListFunctions": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Functions(ctx, stage)
			return err
		},
		"GetFunctionConfiguration": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Details(ctx, stage, "a")
			return err
		},
		"GetMetricData": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Numbers(ctx, stage, []string{"a"}, period.Range{Hours: 1})
			return err
		},
		"FilterLogEvents": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Invocations(ctx, stage, "a", "g", start, start)
			return err
		},
		"GetLogEvents": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.InvocationLog(ctx, stage, "g", Invocation{})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			s, f := newFixture(t)
			f.functions = []types.FunctionConfiguration{function("a", nil)}
			f.denied[name] = denied
			if err := call(s, t.Context(), "dev"); !errors.Is(err, denied) {
				t.Errorf("error %v, want %v", err, denied)
			}
			if err := call(s, t.Context(), "prod"); err == nil {
				t.Error("works without a sign-in")
			}
		})
	}
}

func TestOutdated(t *testing.T) {
	day := time.Date(2027, 5, 30, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		runtime types.Runtime
		now     time.Time
		want    bool
	}{
		{types.RuntimeNodejs22x, day.Add(-time.Second), false},
		{types.RuntimeNodejs22x, day, true},
		{types.RuntimeGo1x, day, true},
		{"", day, false},
		{"python9.9", day, false},
	}
	for _, tt := range tests {
		if got := outdated(tt.runtime, tt.now); got != tt.want {
			t.Errorf("outdated(%q, %v) = %v", tt.runtime, tt.now, got)
		}
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	f.functions = []types.FunctionConfiguration{function("orders", nil)}
	f.aliases = []types.AliasConfiguration{{Name: aws.String("live"), FunctionVersion: aws.String("42")}}
	f.mappings = map[string][]types.EventSourceMappingConfiguration{
		"orders": {
			{EventSourceArn: aws.String("arn:aws:sqs:eu-central-1:111122223333:jobs"), State: aws.String("Enabled")},
			{EventSourceArn: aws.String("arn:aws:dynamodb:eu-central-1:111122223333:table/orders/stream/2026-01-01T00:00:00.000"), State: aws.String("Disabled")},
			{State: aws.String("Enabled")}, // a Kafka cluster outside of AWS has no ARN
		},
		"orders:live": {{EventSourceArn: aws.String("arn:aws:sqs:eu-central-1:111122223333:jobs"), State: aws.String("Enabled")}},
	}
	f.policies = map[string]string{
		"": `{"Statement":[
			{"Effect":"Allow","Principal":{"Service":"events.amazonaws.com"},"Condition":{"ArnLike":{"AWS:SourceArn":"arn:aws:events:eu-central-1:111122223333:rule/nightly"}}},
			{"Effect":"Allow","Principal":{"Service":["s3.amazonaws.com"]},"Condition":{"StringEquals":{"AWS:SourceAccount":"111122223333"},"ArnLike":{"aws:SourceArn":["arn:aws:s3:::images"]}}},
			{"Effect":"Deny","Principal":{"Service":"sns.amazonaws.com"}},
			{"Effect":"Allow","Principal":"*"},
			{"Effect":"Allow","Principal":{"AWS":"arn:aws:iam::444455556666:root"}}]}`,
		"live": `{"Statement":{"Effect":"Allow","Principal":{"Service":"apigateway.amazonaws.com"},"Condition":{"ArnLike":{"AWS:SourceArn":"arn:aws:execute-api:eu-central-1:111122223333:abc123/*/GET/orders"}}}}`,
	}
	got, err := s.Details(t.Context(), "dev", "orders")
	if err != nil {
		t.Fatal(err)
	}
	if got.Function.Name != "orders" || got.State != "Active" || got.DeadLetter != "arn:aws:sqs:eu-central-1:111122223333:failed" || got.AliasesError+got.TriggersError != "" {
		t.Errorf("Details = %+v", got)
	}
	if want := []Alias{{Name: "live", Version: "42"}}; !slices.Equal(got.Aliases, want) {
		t.Errorf("aliases %+v, want %+v", got.Aliases, want)
	}
	want := []Trigger{
		{Service: "apigateway", Name: "abc123", ARN: "arn:aws:execute-api:eu-central-1:111122223333:abc123/*/GET/orders"},
		{Service: "dynamodb", Name: "orders", ARN: "arn:aws:dynamodb:eu-central-1:111122223333:table/orders/stream/2026-01-01T00:00:00.000", Disabled: true},
		{Service: "events", Name: "nightly", ARN: "arn:aws:events:eu-central-1:111122223333:rule/nightly"},
		{Service: "kafka"},
		{Service: "s3", Name: "images", ARN: "arn:aws:s3:::images"},
		{Service: "sqs", Name: "jobs", ARN: "arn:aws:sqs:eu-central-1:111122223333:jobs"},
	}
	if !slices.Equal(got.Triggers, want) {
		t.Errorf("triggers\n%+v, want\n%+v", got.Triggers, want)
	}
}

func TestDetailsWithoutPermissions(t *testing.T) {
	s, f := newFixture(t)
	f.functions = []types.FunctionConfiguration{function("orders", nil)}
	f.denied["ListAliases"], f.denied["GetPolicy"] = errors.New("no aliases"), errors.New("no policy")
	got, err := s.Details(t.Context(), "dev", "orders")
	if err != nil || got.AliasesError != "no aliases" || got.TriggersError != "no policy" || got.Function.Name != "orders" {
		t.Errorf("Details = %+v, %v", got, err)
	}
}

func TestSourceName(t *testing.T) {
	for arn, want := range map[string]string{
		"arn:aws:sqs:eu-central-1:111122223333:jobs":                         "jobs",
		"arn:aws:sns:eu-central-1:111122223333:events":                       "events",
		"arn:aws:kinesis:eu-central-1:111122223333:stream/clicks":            "clicks",
		"arn:aws:events:eu-central-1:111122223333:rule/shop/ordered":         "shop/ordered",
		"arn:aws:logs:eu-central-1:111122223333:log-group:/aws/lambda/api:*": "/aws/lambda/api",
		"arn:aws:kafka:eu-central-1:111122223333:cluster/main/0a1b-2":        "main",
		"arn:aws:s3:::images": "images",
		"no ARN":              "no ARN",
	} {
		if got := sourceName(arn); got != want {
			t.Errorf("sourceName(%q) = %q, want %q", arn, got, want)
		}
	}
}

func series(points map[time.Time]float64) metrictypes.MetricDataResult {
	var r metrictypes.MetricDataResult
	for at, value := range points {
		r.Timestamps, r.Values = append(r.Timestamps, at), append(r.Values, value)
	}
	return r
}

func TestNumbers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		now := time.Now()
		f.points = map[string]metrictypes.MetricDataResult{
			"orders Invocations Sum": series(map[time.Time]float64{now: 3, now.Add(-22*time.Hour - 5*time.Minute): 4}),
			"orders Errors Sum":      series(map[time.Time]float64{now: 1}),
			"orders Throttles Sum":   series(map[time.Time]float64{now: 2}),
			"orders Duration p95":    series(map[time.Time]float64{now: 200, now.Add(-20 * time.Hour): 840}),
		}
		got, err := s.Numbers(t.Context(), "dev", []string{"orders", "idle"}, period.Range{Hours: 24})
		if err != nil {
			t.Fatal(err)
		}
		orders := got["orders"]
		if orders.Calls != 7 || orders.Errors != 1 || orders.Throttled != 2 || orders.P95 == nil || *orders.P95 != 840 {
			t.Errorf("orders: %+v", orders)
		}
		if h := orders.CallHistory; len(h) != 24 || h[1] != 4 || h[23] != 3 {
			t.Errorf("history %v", h)
		}
		if idle := got["idle"]; idle.Calls != 0 || idle.P95 != nil || len(idle.CallHistory) != 24 {
			t.Errorf("idle: %+v", idle)
		}
	})
}

func TestNumbersOfManyFunctions(t *testing.T) {
	s, f := newFixture(t)
	names := make([]string, 200)
	for i := range names {
		names[i] = strconv.Itoa(i)
	}
	got, err := s.Numbers(t.Context(), "dev", names, period.Range{Hours: 24})
	if err != nil || len(got) != 200 || !slices.Equal(f.queries, []int{500, 300}) {
		t.Errorf("%d functions with requests of %v, %v", len(got), f.queries, err)
	}
}

func TestActivity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		now := time.Now()
		f.points = map[string]metrictypes.MetricDataResult{
			"orders Invocations Sum":              series(map[time.Time]float64{now: 3}),
			"orders Duration p50":                 series(map[time.Time]float64{now: 212}),
			"orders Duration p95":                 series(map[time.Time]float64{now: 840}),
			"orders ConcurrentExecutions Maximum": series(map[time.Time]float64{now: 12}),
		}
		got, err := s.Activity(t.Context(), "dev", "orders", period.Range{Hours: 24})
		if err != nil {
			t.Fatal(err)
		}
		if got.Calls != 3 || got.Median == nil || *got.Median != 212 || got.Concurrent != 12 {
			t.Errorf("Activity = %+v", got)
		}
		if h := got.P95History; len(h) != 24 || h[0] != nil || h[23] == nil || *h[23] != 840 {
			t.Errorf("history %v", h)
		}
	})
}

func TestWindow(t *testing.T) {
	now := time.Date(2026, 12, 27, 14, 32, 8, 0, time.UTC)
	full := time.Date(2026, 12, 27, 14, 30, 0, 0, time.UTC)
	at := func(day, hour, minute int) *time.Time {
		at := time.Date(2026, 12, day, hour, minute, 0, 0, time.UTC)
		return &at
	}
	day := window{start: full.Add(-24 * time.Hour), end: now, step: time.Hour, count: 24, detail: 5 * time.Minute, whole: 24 * time.Hour}
	for name, tt := range map[string]struct {
		given period.Range
		want  window
	}{
		"hour":    {period.Range{Hours: 1}, window{start: full.Add(-time.Hour), end: now, step: 5 * time.Minute, count: 12, detail: 5 * time.Minute, whole: time.Hour}},
		"day":     {period.Range{Hours: 24}, day},
		"default": {period.Range{}, day},
		"week": {period.Range{Hours: 168}, window{
			start: now.Add(-168 * time.Hour).Truncate(35 * time.Minute), end: now, step: 7 * time.Hour, count: 24, detail: 35 * time.Minute, whole: 24 * time.Hour,
		}},
		// AWS only has numbers per hour of the first weeks.
		"90 days": {period.Range{Hours: 90 * 24}, window{
			start: now.Add(-90 * 24 * time.Hour).Truncate(7 * time.Hour), end: now, step: 90 * time.Hour, count: 24, detail: 7 * time.Hour, whole: 24 * time.Hour,
		}},
		"custom": {period.Range{From: at(20, 10, 2), To: at(20, 12, 1)}, window{
			start: *at(20, 10, 0), end: *at(20, 12, 1), step: 5 * time.Minute, count: 24, detail: 5 * time.Minute, whole: 125 * time.Minute,
		}},
		"custom days": {period.Range{From: at(20, 0, 0), To: at(21, 12, 0)}, window{
			start: *at(20, 0, 0), end: *at(21, 12, 0), step: 90 * time.Minute, count: 24, detail: 5 * time.Minute, whole: 18 * time.Hour,
		}},
		"moment": {period.Range{From: at(20, 10, 0), To: at(20, 10, 0)}, window{
			start: *at(20, 10, 0), end: *at(20, 10, 0), step: 5 * time.Minute, count: 1, detail: 5 * time.Minute, whole: 5 * time.Minute,
		}},
	} {
		if got := newWindow(now, tt.given); got != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
	for at, want := range map[time.Time]int{day.start: 0, day.start.Add(time.Hour): 1, now: 23} {
		if got, ok := day.index(at); got != want || !ok {
			t.Errorf("index(%v) = %d, %v, want %d", at, got, ok, want)
		}
	}
	if _, ok := day.index(day.start.Add(-time.Second)); ok {
		t.Error("a time before the window has a step")
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got, want := s.Filter("dev"), (Filter{Traits: []Trait{}, Range: period.Range{Hours: 24}, Invocations: InvocationsAll}); !reflect.DeepEqual(got, want) {
		t.Errorf("default %+v, want %+v", got, want)
	}
	if err := s.SaveFilter("dev", Filter{Traits: []Trait{TraitOutdated, "unknown", TraitErrors}, Range: period.Range{Hours: 3}, Runtime: "java21", Search: "order", Invocations: InvocationsCold}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev"), (Filter{Traits: []Trait{TraitErrors, TraitOutdated}, Range: period.Range{Hours: 3}, Runtime: "java21", Search: "order", Invocations: InvocationsCold}); !reflect.DeepEqual(got, want) {
		t.Errorf("saved %+v, want %+v", got, want)
	}
	if got := s.Filter("prod"); got.Search != "" {
		t.Errorf("another stage has %+v", got)
	}
}

func TestNumbersWithFailedQuery(t *testing.T) {
	s, f := newFixture(t)
	for _, status := range []metrictypes.StatusCode{metrictypes.StatusCodeInternalError, metrictypes.StatusCodeForbidden} {
		failed := series(map[time.Time]float64{time.Now(): 0})
		failed.StatusCode = status
		f.points = map[string]metrictypes.MetricDataResult{"orders Errors Sum": failed}
		if got, err := s.Numbers(t.Context(), "dev", []string{"orders"}, period.Range{Hours: 24}); err == nil {
			t.Errorf("%s: Numbers = %+v, want an error", status, got)
		}
	}
}
