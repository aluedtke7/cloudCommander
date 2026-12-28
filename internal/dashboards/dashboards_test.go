package dashboards

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/smithy-go"

	"github.com/aluedtke7/cloudCommander/internal/catalog"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

// fakeAWS returns two entries per page.
type fakeAWS struct {
	region    string
	bodies    map[string]string // by name
	alarms    []types.MetricAlarm
	composite []types.CompositeAlarm
	// results answer GetMetricData. Their IDs are the names of the metrics or the
	// expressions.
	results map[string][]types.MetricDataResult
	asked   *[]asked
	query   *cloudwatchlogs.StartQueryInput
	answers []*cloudwatchlogs.GetQueryResultsOutput
	stopped int
	denied  map[string]error
}

type asked struct {
	region  string
	queries []types.MetricDataQuery
	in      *cloudwatch.GetMetricDataInput
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last >= len(all) {
		return all[min(first, len(all)):], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) ListDashboards(_ context.Context, in *cloudwatch.ListDashboardsInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.ListDashboardsOutput, error) {
	var all []types.DashboardEntry
	for _, name := range []string{"orders", "Costs", "api"} {
		all = append(all, types.DashboardEntry{DashboardName: &name})
	}
	found, next := page(all, in.NextToken)
	return &cloudwatch.ListDashboardsOutput{DashboardEntries: found, NextToken: next}, f.denied["ListDashboards"]
}

func (f *fakeAWS) GetDashboard(_ context.Context, in *cloudwatch.GetDashboardInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetDashboardOutput, error) {
	return &cloudwatch.GetDashboardOutput{DashboardBody: aws.String(f.bodies[*in.DashboardName])}, f.denied["GetDashboard"]
}

func (f *fakeAWS) DescribeAlarms(_ context.Context, in *cloudwatch.DescribeAlarmsInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.DescribeAlarmsOutput, error) {
	if len(in.AlarmTypes) != 3 {
		return nil, errors.New("AWS would leave out some alarms")
	}
	var all []types.MetricAlarm
	for _, a := range f.alarms {
		if in.AlarmNames == nil || slices.Contains(in.AlarmNames, *a.AlarmName) {
			all = append(all, a)
		}
	}
	found, next := page(all, in.NextToken)
	out := &cloudwatch.DescribeAlarmsOutput{MetricAlarms: found, NextToken: next}
	if next == nil {
		for _, a := range f.composite {
			if in.AlarmNames == nil || slices.Contains(in.AlarmNames, *a.AlarmName) {
				out.CompositeAlarms = append(out.CompositeAlarms, a)
			}
		}
	}
	return out, f.denied["DescribeAlarms"]
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	if in.NextToken == nil {
		*f.asked = append(*f.asked, asked{f.region, in.MetricDataQueries, in})
	}
	var all []types.MetricDataResult
	for _, q := range in.MetricDataQueries {
		if !*q.ReturnData {
			continue
		}
		name := aws.ToString(q.Expression)
		if q.MetricStat != nil {
			name = *q.MetricStat.Metric.MetricName
		}
		for _, r := range f.results[name] {
			r.Id = q.Id
			all = append(all, r)
		}
	}
	found, next := page(all, in.NextToken)
	return &cloudwatch.GetMetricDataOutput{MetricDataResults: found, NextToken: next}, f.denied["GetMetricData"]
}

func (f *fakeAWS) StartQuery(_ context.Context, in *cloudwatchlogs.StartQueryInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.StartQueryOutput, error) {
	f.query = in
	return &cloudwatchlogs.StartQueryOutput{QueryId: aws.String("q")}, f.denied["StartQuery"]
}

func (f *fakeAWS) GetQueryResults(context.Context, *cloudwatchlogs.GetQueryResultsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetQueryResultsOutput, error) {
	out := f.answers[0]
	if len(f.answers) > 1 {
		f.answers = f.answers[1:]
	}
	return out, f.denied["GetQueryResults"]
}

func (f *fakeAWS) StopQuery(ctx context.Context, _ *cloudwatchlogs.StopQueryInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.StopQueryOutput, error) {
	f.stopped++
	return &cloudwatchlogs.StopQueryOutput{}, ctx.Err()
}

func newFixture(t *testing.T) (*Service, *fakeAWS, *[][]Own) {
	t.Helper()
	f := &fakeAWS{bodies: map[string]string{}, results: map[string][]types.MetricDataResult{}, asked: &[]asked{}, denied: map[string]error{}}
	var told [][]Own
	dir := t.TempDir()
	s, err := newService(func(stageID, region string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		f.region = region
		return clients{f, f}, nil
	}, Paths{Ranges: filepath.Join(dir, "ranges.json"), Own: filepath.Join(dir, "own.json")}, func(all []Own) { told = append(told, all) })
	if err != nil {
		t.Fatal(err)
	}
	return s, f, &told
}

func TestList(t *testing.T) {
	s, f, _ := newFixture(t)
	got, err := s.List(t.Context(), "dev")
	if err != nil || len(got) != 3 || got[0].Name != "api" || got[1].Name != "Costs" || got[2].Name != "orders" {
		t.Errorf("List = %+v, %v", got, err)
	}
	expired := &smithy.GenericAPIError{Code: "ExpiredToken"}
	f.denied["ListDashboards"] = expired
	if _, err := s.List(t.Context(), "dev"); !errors.Is(err, expired) {
		t.Errorf("error %v, want %v", err, expired)
	}
	if _, err := s.List(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

const body = `{"variables":[{"id":"v"}],"widgets":[
{"type":"metric","x":0,"y":0,"width":12,"height":6,"properties":{"title":"Queue","region":"eu-west-1","view":"timeSeries","stacked":true,"stat":"Sum","period":60,
 "yAxis":{"left":{"min":0,"max":10,"label":"count"}},
 "annotations":{"horizontal":[{"value":5,"label":"limit"},[{"value":1,"label":"from"},{"value":2,"yAxis":"right"}],{"value":9,"visible":false},"odd"]},
 "metrics":[["AWS/SQS","Sent","QueueName","orders",{"id":"m1","visible":false}],["...","returns",{"stat":"p99","period":300,"yAxis":"right","color":"#123456","label":"back"}],[".","Deleted",".","."],[{"expression":"m1*2","label":"double","region":"us-east-1"}]]}},
{"type":"text","properties":{"markdown":"# Hi"}},
{"type":"alarm","x":20,"y":30,"width":12,"height":2,"properties":{"title":"Alarms","alarms":["b","a","b"]}},
{"type":"log","x":0,"y":1,"width":24,"height":6,"properties":{"query":"SOURCE '/a' | fields @message","queryLanguage":"CWLI"}},
{"type":"custom","x":0,"y":2,"width":6,"height":6,"properties":{"title":"Costs","endpoint":"arn"}},
{"type":"metric","x":0,"y":3,"width":6,"height":6,"properties":{"title":"Broken","metrics":[[".","Sent"]]}},
{"type":"metric","x":0,"y":3,"width":6,"height":6,"properties":{"title":7}}
]}`

func TestDashboard(t *testing.T) {
	s, f, _ := newFixture(t)
	f.bodies["orders"], f.bodies["odd"] = body, "no JSON"
	d, err := s.Dashboard(t.Context(), "dev", "orders")
	if err != nil || d.Name != "orders" || !d.Variables || len(d.Widgets) != 7 {
		t.Fatalf("Dashboard = %+v, %v", d, err)
	}
	w := d.Widgets[0]
	dimension := func(value string) []Dimension { return []Dimension{{"QueueName", value}} }
	wantMetrics := []Metric{
		{ID: "m1", Namespace: "AWS/SQS", Name: "Sent", Dimensions: dimension("orders"), Stat: "Sum", Period: 60, Hidden: true},
		{Namespace: "AWS/SQS", Name: "Sent", Dimensions: dimension("returns"), Stat: "p99", Period: 300, Right: true, Color: "#123456", Label: "back"},
		{Namespace: "AWS/SQS", Name: "Deleted", Dimensions: dimension("returns"), Stat: "Sum", Period: 60},
		{Expression: "m1*2", Label: "double", Region: "us-east-1", Period: 60, Dimensions: []Dimension{}},
	}
	if !reflect.DeepEqual(w.Metrics, wantMetrics) {
		t.Errorf("metrics =\n%+v, want\n%+v", w.Metrics, wantMetrics)
	}
	if want := []Line{{5, "limit", false}, {1, "from", false}, {2, "", true}}; !reflect.DeepEqual(w.Lines, want) {
		t.Errorf("lines = %+v, want %+v", w.Lines, want)
	}
	if w.Title != "Queue" || w.Region != "eu-west-1" || !w.Stacked || *w.Axes.Left.Max != 10 || w.Axes.Left.Label != "count" || w.Axes.Right.Max != nil {
		t.Errorf("widget = %+v", w)
	}
	// Without a place, a widget goes below the others.
	if w := d.Widgets[1]; w.Markdown != "# Hi" || w.X != 0 || w.Y != 6 || w.Width != 6 || w.Height != 6 {
		t.Errorf("text = %+v", w)
	}
	if w := d.Widgets[2]; !slices.Equal(w.Alarms, []string{"b", "a"}) || w.X != 12 {
		t.Errorf("alarms = %+v", w)
	}
	if w := d.Widgets[3]; w.Query == "" || w.Language != "CWLI" {
		t.Errorf("log = %+v", w)
	}
	if w := d.Widgets[4]; w.Kind != "custom" || w.Title != "Costs" || w.Problem != "" {
		t.Errorf("custom = %+v", w)
	}
	for _, w := range d.Widgets[5:] {
		if w.Problem == "" {
			t.Errorf("no problem in %+v", w)
		}
	}
	if _, err := s.Dashboard(t.Context(), "dev", "odd"); err == nil {
		t.Error("no error although the body is no JSON")
	}
	f.denied["GetDashboard"] = errors.New("denied")
	if _, err := s.Dashboard(t.Context(), "dev", "orders"); !errors.Is(err, f.denied["GetDashboard"]) {
		t.Errorf("error %v", err)
	}
}

func result(label string, values ...float64) types.MetricDataResult {
	r := types.MetricDataResult{Label: &label}
	for i, v := range values {
		r.Timestamps, r.Values = append(r.Timestamps, time.UnixMilli(int64(i))), append(r.Values, v)
	}
	return r
}

func TestNumbers(t *testing.T) {
	s, f, _ := newFixture(t)
	later := result("a", 7)
	later.Timestamps[0] = time.UnixMilli(9)
	f.results["Sent"] = []types.MetricDataResult{result("a", 1, 2), result("b", 3), later} // on two pages
	f.results["m1*2"] = []types.MetricDataResult{result("double", 2)}
	widget := Widget{Region: "eu-west-1", Lines: []Line{{Value: 5}}, Metrics: []Metric{
		{ID: "m1", Namespace: "AWS/SQS", Name: "Hidden", Stat: "Sum", Hidden: true},
		{ID: "auto1", Expression: "m1*2", Color: "#123456"},
		{Namespace: "AWS/SQS", Name: "Sent", Stat: "Sum", Right: true, Account: "444455556666", Dimensions: []Dimension{{"QueueName", "orders"}}},
		{Namespace: "AWS/Billing", Name: "Costs", Stat: "Maximum", Region: "us-east-1"},
	}}
	chart, err := s.Numbers(t.Context(), "dev", widget, period.Range{Hours: 3})
	if err != nil {
		t.Fatal(err)
	}
	want := []Series{
		{Label: "double", Color: "#123456", Step: 300, Points: []Point{{0, 2}}, metric: 1},
		{Label: "a", Right: true, Step: 300, Points: []Point{{0, 1}, {1, 2}, {9, 7}}, metric: 2},
		{Label: "b", Right: true, Step: 300, Points: []Point{{0, 3}}, metric: 2},
	}
	if !reflect.DeepEqual(chart.Series, want) || len(chart.Lines) != 1 || chart.End-chart.Start != 3*3600*1000 {
		t.Errorf("Numbers =\n%+v, want\n%+v", chart, want)
	}
	calls := *f.asked
	if len(calls) != 2 || calls[0].region != "eu-west-1" || calls[1].region != "us-east-1" || len(calls[0].queries) != 3 {
		t.Fatalf("asked %+v", calls)
	}
	if q := calls[0].queries[2]; *q.Id != "auto2" || *q.AccountId != "444455556666" || *q.MetricStat.Period != 300 || *q.MetricStat.Metric.Dimensions[0].Value != "orders" {
		t.Errorf("asked %+v", q)
	}

	widget.Metrics = widget.Metrics[:1]
	if chart, err := s.Numbers(t.Context(), "dev", widget, period.Range{}); err != nil || len(chart.Series) != 0 || len(*f.asked) != 2 {
		t.Errorf("only hidden metrics: %+v, %v", chart, err)
	}
	widget.Metrics = make([]Metric, maxQueries+1)
	if _, err := s.Numbers(t.Context(), "dev", widget, period.Range{}); !errors.Is(err, errTooMany) {
		t.Errorf("error %v, want %v", err, errTooMany)
	}
}

func TestSearchWithSameLabels(t *testing.T) {
	s, f, _ := newFixture(t)
	f.results["SEARCH"] = []types.MetricDataResult{result("x", 1), result("x", 2)}
	chart, err := s.Numbers(t.Context(), "dev", Widget{Metrics: []Metric{{Expression: "SEARCH", Label: "x"}}}, period.Range{})
	if err != nil || len(chart.Series) != 2 || len(chart.Series[0].Points) != 1 {
		t.Errorf("Numbers = %+v, %v", chart, err)
	}
}

func TestWholePeriodOfSeveralDays(t *testing.T) {
	s, f, _ := newFixture(t)
	f.results["Sent"], f.results["e"] = []types.MetricDataResult{result("Sent", 1, 5, 3)}, []types.MetricDataResult{result("e", 1, 5, 3)}
	for stat, want := range map[string][]Point{"Sum": {{2, 9}}, "Maximum": {{2, 5}}, "Minimum": {{2, 1}}, "p95": {{0, 1}, {1, 5}, {2, 3}}} {
		chart, err := s.Numbers(t.Context(), "dev", Widget{Whole: true, Metrics: []Metric{{Namespace: "n", Name: "Sent", Stat: stat}}}, period.Range{Hours: 7 * 24})
		if err != nil || !reflect.DeepEqual(chart.Series[0].Points, want) {
			t.Errorf("%s: %+v, %v, want %+v", stat, chart.Series, err, want)
		}
	}
	chart, err := s.Numbers(t.Context(), "dev", Widget{Whole: true, Metrics: []Metric{{Expression: "e"}}}, period.Range{Hours: 7 * 24})
	if err != nil || len(chart.Series[0].Points) != 3 {
		t.Errorf("expression: %+v, %v", chart.Series, err)
	}
}

func TestNumbersFail(t *testing.T) {
	s, f, _ := newFixture(t)
	widget := Widget{Metrics: []Metric{{Namespace: "n", Name: "Sent"}}}
	forbidden := result("Sent")
	forbidden.StatusCode = types.StatusCodeForbidden
	f.results["Sent"] = []types.MetricDataResult{forbidden}
	if _, err := s.Numbers(t.Context(), "dev", widget, period.Range{}); err == nil || !strings.Contains(err.Error(), "Forbidden") {
		t.Errorf("error %v", err)
	}
	throttled := &smithy.GenericAPIError{Code: "Throttling"}
	f.denied["GetMetricData"] = throttled
	if _, err := s.Numbers(t.Context(), "dev", widget, period.Range{}); err == nil {
		t.Error("no error")
	}
}

func TestNumberForWholePeriod(t *testing.T) {
	s, f, _ := newFixture(t)
	widget := Widget{Whole: true, Metrics: []Metric{{Namespace: "n", Name: "Sent", Period: 60}}}
	for hours, want := range map[int]int32{1: 3600, 7 * 24: 86400} {
		if _, err := s.Numbers(t.Context(), "dev", widget, period.Range{Hours: hours}); err != nil {
			t.Fatal(err)
		}
		if got := *(*f.asked)[len(*f.asked)-1].queries[0].MetricStat.Period; got != want {
			t.Errorf("%d hours: period %d, want %d", hours, got, want)
		}
	}
}

func TestWholeEndsWithThePeriod(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct{ ago, length, want time.Duration }{
		{5 * time.Hour, time.Hour + 59*time.Second, 61 * time.Minute},
		{3 * day, 36 * time.Hour, 18 * time.Hour},
		{80*day - 30*time.Minute, time.Hour, 2 * time.Hour}, // begins at half past
	} {
		start := now.Add(-tt.ago)
		if got := whole(start, start.Add(tt.length), now); got != tt.want {
			t.Errorf("whole(%s ago, %s) = %s, want %s", tt.ago, tt.length, got, tt.want)
		}
	}
}

func TestStepFor(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		wanted, length, ago, want time.Duration
	}{
		{0, time.Hour, 0, 5 * time.Minute},
		{time.Minute, 3 * time.Hour, 0, time.Minute},
		{10 * time.Second, time.Hour, 0, 10 * time.Second},
		{10 * time.Second, time.Hour, 5 * time.Hour, time.Minute},
		{time.Minute, day, 0, 5 * time.Minute},
		{5 * time.Minute, 7 * day, 0, time.Hour},
		{time.Hour, 7 * day, 0, time.Hour},
		{time.Minute, time.Hour, 20 * day, 5 * time.Minute},
		{time.Minute, time.Hour, 90 * day, time.Hour},
		{time.Minute, 2000 * day, 0, day},
	} {
		end := now.Add(-tt.ago)
		if got := stepFor(tt.wanted, end.Add(-tt.length), end, now); got != tt.want {
			t.Errorf("stepFor(%s, %s, %s ago) = %s, want %s", tt.wanted, tt.length, tt.ago, got, tt.want)
		}
	}
}

func TestRange(t *testing.T) {
	s, _, _ := newFixture(t)
	if got := s.Range("dev"); got.Hours != 3 || got.From != nil {
		t.Errorf("Range = %+v", got)
	}
	from, to := time.Unix(100, 0).UTC(), time.Unix(200, 0).UTC()
	if err := errors.Join(s.SaveRange("dev", period.Range{Hours: 5, From: &from, To: &to}), s.SaveRange("prod", period.Range{Hours: 24, From: &to, To: &from})); err != nil {
		t.Fatal(err)
	}
	if got := s.Range("dev"); got.Hours != 5 || !got.From.Equal(from) || !got.To.Equal(to) {
		t.Errorf("Range = %+v", got)
	}
	if got := s.Range("prod"); got.Hours != 24 || got.From != nil || got.To != nil {
		t.Errorf("Range = %+v", got)
	}
}

func alarm(name string, state types.StateValue, since int64) types.MetricAlarm {
	at := time.Unix(since, 0)
	return types.MetricAlarm{
		AlarmArn: aws.String("arn:aws:cloudwatch:eu-west-1:111122223333:alarm:" + name), AlarmName: &name, StateValue: state, StateTransitionedTimestamp: &at,
		Namespace: aws.String("AWS/SQS"), MetricName: aws.String("Sent"), Threshold: aws.Float64(9), Statistic: types.StatisticSum, Period: aws.Int32(60),
		Dimensions: []types.Dimension{{Name: aws.String("QueueName"), Value: aws.String("orders")}},
	}
}

func names(alarms []Alarm) (found []string) {
	for _, a := range alarms {
		found = append(found, a.Name)
	}
	return found
}

func TestAlarms(t *testing.T) {
	s, f, _ := newFixture(t)
	f.alarms = []types.MetricAlarm{alarm("quiet", types.StateValueOk, 9), alarm("early", types.StateValueAlarm, 1), alarm("late:colon", types.StateValueAlarm, 2), alarm("Blind", types.StateValueInsufficientData, 3)}
	f.composite = []types.CompositeAlarm{{AlarmName: aws.String("all"), AlarmArn: aws.String("arn:aws:cloudwatch:eu-west-1:111122223333:alarm:all"), StateValue: types.StateValueOk}}
	all, err := s.AllAlarms(t.Context(), "dev")
	if want := []string{"late:colon", "early", "all", "Blind", "quiet"}; err != nil || !slices.Equal(names(all), want) {
		t.Errorf("AllAlarms = %v, %v, want %v", names(all), err, want)
	}
	arn := func(name string) string { return "arn:aws:cloudwatch:eu-west-1:111122223333:alarm:" + name }
	some, err := s.Alarms(t.Context(), "dev", []string{arn("all"), arn("gone"), arn("late:colon")})
	if err != nil || !slices.Equal(names(some), []string{"all", "gone", "late:colon"}) || some[1].State != "" || some[2].State != types.StateValueAlarm || f.region != "eu-west-1" {
		t.Errorf("Alarms = %+v, %v in %q", some, err, f.region)
	}
	f.denied["DescribeAlarms"] = errors.New("denied")
	if _, err := s.Alarms(t.Context(), "dev", []string{arn("all")}); err == nil {
		t.Error("Alarms: no error")
	}
	if _, err := s.AllAlarms(t.Context(), "dev"); err == nil {
		t.Error("AllAlarms: no error")
	}
}

func TestChartOfAlarm(t *testing.T) {
	s, f, _ := newFixture(t)
	single, math := alarm("single", types.StateValueOk, 1), alarm("math", types.StateValueOk, 1)
	math.MetricName, math.Threshold = nil, nil
	math.Metrics = []types.MetricDataQuery{
		{Id: aws.String("e1"), Expression: aws.String("m1/2")},
		{Id: aws.String("m1"), ReturnData: aws.Bool(false), MetricStat: &types.MetricStat{Metric: &types.Metric{Namespace: aws.String("n"), MetricName: aws.String("Half")}, Period: aws.Int32(60), Stat: aws.String("p90")}},
	}
	f.alarms = []types.MetricAlarm{single, math}
	f.results["Sent"], f.results["m1/2"] = []types.MetricDataResult{result("Sent", 4)}, []types.MetricDataResult{result("e1", 2)}
	widget := Widget{Alarms: []string{*single.AlarmArn, *math.AlarmArn}}
	chart, err := s.Numbers(t.Context(), "dev", widget, period.Range{Hours: 1})
	if err != nil || len(chart.Series) != 2 || !reflect.DeepEqual(chart.Lines, []Line{{9, "single", false}}) {
		t.Errorf("Numbers = %+v, %v", chart, err)
	}
	if q := (*f.asked)[0].queries; len(q) != 3 || *q[0].MetricStat.Stat != "Sum" || *q[2].ReturnData || (*f.asked)[0].region != "eu-west-1" {
		t.Errorf("asked %+v", q)
	}
}

func TestSplit(t *testing.T) {
	for query, want := range map[string]struct {
		groups []string
		rest   string
	}{
		"SOURCE '/a' | source \"/b\"|\nfields @message | limit 5": {[]string{"/a", "/b"}, "fields @message | limit 5"},
		"fields @message": {nil, "fields @message"},
		"SOURCE logGroups(namePrefix: ['/a']) | fields x": {nil, "SOURCE logGroups(namePrefix: ['/a']) | fields x"},
	} {
		if groups, rest := split(query); !slices.Equal(groups, want.groups) || rest != want.rest {
			t.Errorf("split(%q) = %q, %q", query, groups, rest)
		}
	}
}

func row(pairs ...string) (fields []logtypes.ResultField) {
	for pair := range slices.Chunk(pairs, 2) {
		fields = append(fields, logtypes.ResultField{Field: &pair[0], Value: &pair[1]})
	}
	return fields
}

func TestQuery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f, _ := newFixture(t)
		running := &cloudwatchlogs.GetQueryResultsOutput{Status: logtypes.QueryStatusRunning}
		f.answers = []*cloudwatchlogs.GetQueryResultsOutput{running, running, {
			Status: logtypes.QueryStatusComplete, Statistics: &logtypes.QueryStatistics{BytesScanned: 1200},
			Results: [][]logtypes.ResultField{row("type", "A", "@ptr", "x"), row("count", "2", "type", "B")},
		}}
		widget := Widget{Region: "eu-west-1", Query: "SOURCE '/a' | stats count(*)"}
		got, err := s.Query(t.Context(), "dev", widget, period.Range{Hours: 1})
		want := Answer{Fields: []string{"type", "count"}, Rows: [][]string{{"A", ""}, {"B", "2"}}, Scanned: 1200}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Query = %+v, %v, want %+v", got, err, want)
		}
		if *f.query.QueryString != "stats count(*)" || !slices.Equal(f.query.LogGroupNames, []string{"/a"}) || *f.query.EndTime-*f.query.StartTime != 3600 || f.region != "eu-west-1" || f.stopped != 0 {
			t.Errorf("asked %+v in %q", f.query, f.region)
		}

		f.answers = []*cloudwatchlogs.GetQueryResultsOutput{{Status: logtypes.QueryStatusFailed}}
		if _, err := s.Query(t.Context(), "dev", widget, period.Range{}); err == nil {
			t.Error("no error although the query failed")
		}

		f.answers = []*cloudwatchlogs.GetQueryResultsOutput{running}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if _, err := s.Query(ctx, "dev", widget, period.Range{}); !errors.Is(err, context.DeadlineExceeded) || f.stopped != 1 {
			t.Errorf("error %v, stopped %d times", err, f.stopped)
		}
	})
}

func resource(kind catalog.Kind, name string) *catalog.Resource {
	return &catalog.Resource{Kind: kind, Name: name}
}

func TestOwn(t *testing.T) {
	s, _, told := newFixture(t)
	saved, err := s.SaveOwn(Own{Name: " Orders ", Range: period.Range{Hours: 5}, Tiles: []Tile{
		{Kind: TileQueue, Resource: resource(catalog.Queue, "orders"), Stages: []string{"dev", "prod", "dev"}, Metric: "unknown", View: ViewList, Width: 9},
		{Kind: TileService, Resource: resource(catalog.ECSService, "api"), Metric: tasksMetric, View: ViewChart},
		{Kind: TileFunction, Resource: resource(catalog.Queue, "wrong")},
		{Kind: TileLogs}, {Kind: TileWidget}, {Kind: "unknown"},
		{Kind: TileAlarms, View: ViewNumber, Width: 2},
	}})
	if err != nil || saved.ID == "" || saved.Name != "Orders" || saved.Hours != 5 || len(saved.Tiles) != 3 {
		t.Fatalf("SaveOwn = %+v, %v", saved, err)
	}
	if q := saved.Tiles[0]; q.ID == "" || !slices.Equal(q.Stages, []string{"dev", "prod"}) || q.Metric != "ready" || q.View != ViewNumber || q.Width != 4 {
		t.Errorf("queue = %+v", q)
	}
	if tile := saved.Tiles[1]; tile.View != ViewNumber || tile.Width != 1 {
		t.Errorf("service = %+v", tile)
	}
	if tile := saved.Tiles[2]; tile.View != ViewList {
		t.Errorf("alarms = %+v", tile)
	}
	other, err := s.SaveOwn(Own{Name: "billing"})
	if err != nil || other.ID == saved.ID {
		t.Fatalf("SaveOwn = %+v, %v", other, err)
	}
	saved.Tiles = saved.Tiles[:1]
	if _, err := s.SaveOwn(saved); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTile(saved.ID, Tile{Kind: TileWidget, Stages: []string{"dev"}, Widget: &Widget{Title: "Sent"}}); err != nil {
		t.Fatal(err)
	}
	all := s.Own()
	if len(all) != 2 || all[0].Name != "billing" || len(all[1].Tiles) != 2 || all[1].Tiles[1].Widget.Title != "Sent" || all[1].Tiles[1].ID == "" {
		t.Errorf("Own = %+v", all)
	}
	if len(*told) != 4 || !reflect.DeepEqual((*told)[3], all) {
		t.Errorf("told %d times", len(*told))
	}
	for name, err := range map[string]error{
		"without a name": func() error { _, err := s.SaveOwn(Own{Name: " "}); return err }(),
		"deleted":        func() error { _, err := s.SaveOwn(Own{ID: "gone", Name: "x"}); return err }(),
		"no dashboard":   s.AddTile("gone", Tile{Kind: TileAlarms}),
		"no tile":        s.AddTile(saved.ID, Tile{Kind: TileQueue}),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if err := s.DeleteOwn(other.ID); err != nil || len(s.Own()) != 1 {
		t.Errorf("Own = %+v, %v", s.Own(), err)
	}
}

func TestTrend(t *testing.T) {
	s, f, _ := newFixture(t)
	for _, name := range []string{"ApproximateNumberOfMessagesVisible", "Errors", "Duration", "CPUUtilization"} {
		f.results[name] = []types.MetricDataResult{result(name, 1, 5, 3)}
	}
	service := catalog.Resource{Name: "api", Parent: "arn:aws:ecs:eu-central-1:111122223333:cluster/orders-dev"}
	for _, tt := range []struct {
		kind   TileKind
		metric string
		want   float64
	}{{TileQueue, "ready", 3}, {TileFunction, "errors", 9}, {TileFunction, "p95", 5}, {TileService, "cpu", 3}} {
		got, err := s.Trend(t.Context(), "dev", tt.kind, service, tt.metric, period.Range{Hours: 24})
		if err != nil || got.Value == nil || *got.Value != tt.want || len(got.Points) != 3 || got.Step != 300 {
			t.Errorf("%s %s: %+v, %v", tt.kind, tt.metric, got, err)
		}
	}
	metric := (*f.asked)[3].queries[0].MetricStat.Metric
	if *metric.Dimensions[0].Value != "orders-dev" || *metric.Dimensions[1].Value != "api" {
		t.Errorf("dimensions %+v", metric.Dimensions)
	}
	if got, err := s.Trend(t.Context(), "dev", TileQueue, service, "sent", period.Range{Hours: 3}); err != nil || got.Value != nil || got.Points == nil {
		t.Errorf("without numbers: %+v, %v", got, err)
	}
	for _, metric := range []string{tasksMetric, "unknown"} {
		if _, err := s.Trend(t.Context(), "dev", TileService, service, metric, period.Range{Hours: 3}); err == nil {
			t.Errorf("%s: no error", metric)
		}
	}
}
