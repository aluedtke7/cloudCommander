package lambda

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	lambdatypes "github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

var start = time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)

// entry is a line some milliseconds after start.
func entry(ms int64, stream, message string) logtypes.FilteredLogEvent {
	at := start.UnixMilli() + ms
	return logtypes.FilteredLogEvent{Timestamp: &at, LogStreamName: &stream, Message: &message}
}

func report(id, rest string) string {
	return "REPORT RequestId: " + id + "\tDuration: 200.50 ms\tBilled Duration: 201 ms\tMemory Size: 512 MB\tMax Memory Used: 304 MB\t" + rest + "\n"
}

func ids(invocations []Invocation) (all []string) {
	for _, i := range invocations {
		all = append(all, i.RequestID)
	}
	return all
}

func TestReports(t *testing.T) {
	json := func(status string) string {
		return `{"time":"2026-12-27T14:00:01.000Z","type":"platform.report","record":{"requestId":"r","metrics":{"durationMs":200.5,"billedDurationMs":201,"memorySizeMB":512,"maxMemoryUsedMB":304,"initDurationMs":612.3}` + status + `}}`
	}
	tests := map[string]struct {
		message string
		outcome Outcome
		init    float64
	}{
		"text":          {report("r", ""), OutcomeEnded, 0},
		"cold start":    {report("r", "Init Duration: 612.30 ms\t"), OutcomeEnded, 612.3},
		"restored":      {report("r", "Restore Duration: 300.00 ms\tBilled Restore Duration: 301 ms\t"), OutcomeEnded, 300},
		"text timeout":  {report("r", "Status: timeout"), OutcomeTimeout, 0},
		"text error":    {report("r", "Status: error\tError Type: Runtime.ExitError"), OutcomeFailed, 0},
		"JSON":          {json(`,"status":"success"`), OutcomeEnded, 612.3},
		"JSON no state": {json(""), OutcomeEnded, 612.3},
		"JSON failure":  {json(`,"status":"failure"`), OutcomeFailed, 612.3},
		"JSON timeout":  {json(`,"status":"timeout"`), OutcomeTimeout, 612.3},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := parseReport(tt.message)
			want := Invocation{RequestID: "r", Outcome: tt.outcome, Duration: 200.5, Init: tt.init, MemoryUsed: 304}
			if !ok || got != want {
				t.Errorf("parseReport = %+v, %v, want %+v", got, ok, want)
			}
		})
	}
	for _, other := range []string{"", "REPORT of the day", "START RequestId: r Version: 1", `{"type":"platform.start","record":{"requestId":"r"}}`, `{"type":"platform.report"`} {
		if got, ok := parseReport(other); ok {
			t.Errorf("parseReport(%q) = %+v", other, got)
		}
	}
}

func TestInvocations(t *testing.T) {
	s, f := newFixture(t)
	f.logs = []logtypes.FilteredLogEvent{
		entry(1000, "a", report("ok", "")),
		entry(5000, "a", "[ERROR] ValueError: no address\nTraceback (most recent call last):\n"),
		entry(5001, "b", report("other", "")),
		entry(5002, "a", report("python", "")),
		entry(8000, "a", "2026-12-27T14:00:08.000Z\tnode\tERROR\tInvoke Error \t{\"errorType\":\"Error\"}"),
		entry(8001, "a", report("node", "")),
		entry(12000, "a", "2026-12-27T14:00:12.000Z slow Task timed out after 3.00 seconds\n"),
		entry(12001, "a", report("slow", "")),
		entry(15000, "a", "[ERROR]\t2026-12-27T14:00:15.000Z\tlogged\tcaught, not a failure"),
		entry(15001, "a", report("logged", "")),
	}
	got, err := s.Invocations(t.Context(), "dev", "orders", "group", start, start.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"logged", "slow", "node", "python", "other", "ok"}; !slices.Equal(ids(got.Invocations), want) {
		t.Fatalf("invocations %v, want %v", ids(got.Invocations), want)
	}
	if got.Before != nil {
		t.Errorf("there is more before %v", got.Before)
	}
	var outcomes []Outcome
	for _, i := range got.Invocations {
		outcomes = append(outcomes, i.Outcome)
	}
	if want := []Outcome{OutcomeEnded, OutcomeTimeout, OutcomeFailed, OutcomeFailed, OutcomeEnded, OutcomeEnded}; !slices.Equal(outcomes, want) {
		t.Errorf("outcomes %v, want %v", outcomes, want)
	}
	first := got.Invocations[5]
	if first.Stream != "a" || !first.Ended.Equal(start.Add(time.Second)) || !first.Started.Equal(start.Add(799500*time.Microsecond)) {
		t.Errorf("first invocation %+v", first)
	}
}

func TestInvocationsPageByPage(t *testing.T) {
	s, f := newFixture(t)
	s.pageSize = 3
	var want []string
	for i := range int64(10) {
		id := string(rune('a' + i))
		f.logs = append(f.logs, entry(i*2000, "s", "[ERROR] Failure: "+id), entry(i*2000+1, "s", report(id, "")))
		want = append([]string{id}, want...)
	}
	var got []string
	before := start.Add(time.Minute)
	for range 20 {
		page, err := s.Invocations(t.Context(), "dev", "orders", "group", start, before)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ids(page.Invocations)...)
		for _, i := range page.Invocations {
			if i.Outcome != OutcomeFailed {
				t.Errorf("%s lost its error between two pages", i.RequestID)
			}
		}
		if page.Before == nil {
			break
		}
		if len(page.Invocations) < s.pageSize {
			t.Errorf("page %v is too short", ids(page.Invocations))
		}
		before = *page.Before
	}
	if !slices.Equal(got, want) {
		t.Errorf("all pages have %v, want %v", got, want)
	}
}

func TestInvocationsWithoutLogGroup(t *testing.T) {
	s, f := newFixture(t)
	f.denied["FilterLogEvents"] = &logtypes.ResourceNotFoundException{}
	got, err := s.Invocations(t.Context(), "dev", "orders", "group", start, start.Add(time.Minute))
	if err != nil || !got.Missing || got.Invocations == nil {
		t.Errorf("Invocations = %+v, %v", got, err)
	}
}

func TestInvocationLog(t *testing.T) {
	s, f := newFixture(t)
	s.logPages = 10
	f.logs = []logtypes.FilteredLogEvent{
		entry(0, "a", "INIT_START Runtime Version: python:3.13"),
		entry(400, "a", "loading"),
		entry(700, "a", "START RequestId: cold Version: 42"),
		entry(750, "b", "somewhere else"),
		entry(800, "a", "working"),
		entry(900, "a", "END RequestId: cold"),
		entry(900, "a", report("cold", "Init Duration: 612.30 ms\t")),
		entry(950, "a", "START RequestId: warm Version: 42"),
		entry(1000, "a", "working again"),
		entry(1150, "a", report("warm", "")),
		entry(1160, "a", "START RequestId: next Version: 42"),
	}
	page, err := s.Invocations(t.Context(), "dev", "orders", "group", start, start.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]string{
		{f.message(7), f.message(8), f.message(9)},
		{f.message(0), f.message(1), f.message(2), f.message(4), f.message(5), f.message(6)},
	} {
		lines, err := s.InvocationLog(t.Context(), "dev", "group", page.Invocations[i])
		var got []string
		for _, line := range lines.Lines {
			got = append(got, line.Message)
		}
		if err != nil || lines.Trimmed || !slices.Equal(got, want) {
			t.Errorf("log of %s: %q, %v, want %q", page.Invocations[i].RequestID, got, err, want)
		}
	}
}

func (f *fakeAWS) message(i int) string { return *f.logs[i].Message }

// Lambda writes the timeout before or after the report.
func TestErrorsOfTheRightInvocation(t *testing.T) {
	timeout := func(id string) string { return "2026-12-27T14:00:01.000Z " + id + " Task timed out after 3.00 seconds" }
	f := []logtypes.FilteredLogEvent{ // newest first, as AWS returns them
		entry(9000, "a", report("fine", "")),
		entry(5000, "a", "[ERROR] ValueError: in the same millisecond"),
		entry(5000, "a", report("python", "")),
		entry(3000, "a", report("before", "")),
		entry(2999, "a", timeout("before")),
		entry(1001, "a", timeout("after")),
		entry(1000, "a", report("after", "")),
	}
	want := map[string]Outcome{"fine": OutcomeEnded, "python": OutcomeFailed, "before": OutcomeTimeout, "after": OutcomeTimeout}
	got := invocations(f, start, start.Add(time.Minute))
	if len(got) != len(want) {
		t.Errorf("%d invocations, want %d", len(got), len(want))
	}
	for _, i := range got {
		if i.Outcome != want[i.RequestID] {
			t.Errorf("%s: %s, want %s", i.RequestID, i.Outcome, want[i.RequestID])
		}
	}
}

func TestTimeoutAfterTheEndOfAPage(t *testing.T) {
	s, f := newFixture(t)
	f.logs = []logtypes.FilteredLogEvent{
		entry(1000, "a", report("slow", "")),
		entry(1001, "a", "2026-12-27T14:00:01.001Z slow Task timed out after 3.00 seconds"),
		entry(1002, "b", report("later", "")),
	}
	got, err := s.Invocations(t.Context(), "dev", "orders", "group", start, start.Add(1001*time.Millisecond))
	if err != nil || len(got.Invocations) != 1 || got.Invocations[0].Outcome != OutcomeTimeout {
		t.Fatalf("Invocations = %+v, %v", got, err)
	}
	lines, err := s.InvocationLog(t.Context(), "dev", "group", got.Invocations[0])
	if err != nil || len(lines.Lines) != 2 {
		t.Errorf("log %+v, %v, want the report and the timeout", lines, err)
	}
}

func TestLongInvocationLog(t *testing.T) {
	s, f := newFixture(t)
	f.logs = []logtypes.FilteredLogEvent{entry(0, "a", "START RequestId: r Version: 1")}
	for i := range int64(2 * maxLogPages) { // a page of the fake has two lines
		f.logs = append(f.logs, entry(i+1, "a", "working"))
	}
	f.logs = append(f.logs, entry(150, "a", report("r", "")))
	got, err := s.InvocationLog(t.Context(), "dev", "group", Invocation{RequestID: "r", Stream: "a", Started: start, Ended: start.Add(150 * time.Millisecond)})
	if err != nil || !got.Trimmed || len(got.Lines) != 2*maxLogPages || got.Lines[len(got.Lines)-1].Message != report("r", "") {
		t.Errorf("InvocationLog = %+v, %v", got, err)
	}
}

func TestSharedLogGroup(t *testing.T) {
	s, f := newFixture(t)
	f.logs = []logtypes.FilteredLogEvent{
		entry(1000, "2026/12/27/orders[$LATEST]0a", report("own", "")),
		entry(2000, "2026/12/27/stock[$LATEST]0b", report("other", "")),
		entry(3000, "2026/12/27/[42]0c", report("single", "")),
		entry(4000, "custom", report("custom", "")),
	}
	got, err := s.Invocations(t.Context(), "dev", "orders", "group", start, start.Add(time.Minute))
	if want := []string{"custom", "single", "own"}; err != nil || !slices.Equal(ids(got.Invocations), want) {
		t.Errorf("invocations %v, %v, want %v", ids(got.Invocations), err, want)
	}
}

func TestUsage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		orders := newFunction(function("orders", nil))
		f.mappings = map[string][]lambdatypes.EventSourceMappingConfiguration{"orders": {{EventSourceArn: aws.String("arn:aws:sqs:eu-central-1:111122223333:jobs")}}}
		at := time.Now().Add(-time.Hour).UnixMilli()
		stream, message := "a", report("r", "")
		f.logs = []logtypes.FilteredLogEvent{{Timestamp: &at, LogStreamName: &stream, Message: &message}}
		got, err := s.Usage(t.Context(), "dev", orders)
		if err != nil || got.Memory != 304 || len(got.Triggers) != 1 || got.Triggers[0].Name != "jobs" {
			t.Errorf("Usage = %+v, %v", got, err)
		}
		f.denied["ListAliases"], f.denied["FilterLogEvents"] = errors.New("no aliases"), errors.New("no logs")
		if got, err = s.Usage(t.Context(), "dev", orders); err != nil || got.Memory != 304 {
			t.Errorf("Usage is read again at once: %+v, %v", got, err)
		}
		time.Sleep(usageLifetime)
		if got, err = s.Usage(t.Context(), "dev", orders); err != nil || got.TriggersError != "no aliases" || got.MemoryError != "no logs" {
			t.Errorf("Usage = %+v, %v, want the errors", got, err)
		}
	})
}

func TestRetryWithTheSameID(t *testing.T) {
	got := invocations([]logtypes.FilteredLogEvent{
		entry(60_000, "a", report("r", "")),
		entry(1001, "a", "2026-12-27T14:00:01.001Z r Task timed out after 3.00 seconds"),
		entry(1000, "a", report("r", "")),
	}, start, start.Add(2*time.Minute))
	if len(got) != 2 || got[0].Outcome != OutcomeEnded || got[1].Outcome != OutcomeTimeout {
		t.Errorf("invocations %+v, want only the first try as a timeout", got)
	}
}

func TestBusySharedLogGroup(t *testing.T) {
	s, f := newFixture(t)
	s.eventPages = 2
	f.logs = []logtypes.FilteredLogEvent{entry(0, "2026/12/27/orders[1]a", report("own", ""))}
	for i := range int64(10) {
		f.logs = append(f.logs, entry(2000*(i+1), "2026/12/27/stock[1]b", report("other", "")))
	}
	var got []string
	before, calls := start.Add(time.Minute), 0
	for ; calls < 20; calls++ {
		page, err := s.Invocations(t.Context(), "dev", "orders", "group", start, before)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ids(page.Invocations)...)
		if page.Before == nil {
			break
		}
		before = *page.Before
	}
	if !slices.Equal(got, []string{"own"}) || calls < 2 {
		t.Errorf("%v after %d calls, want the only one after several", got, calls)
	}
}

func TestFindInvocation(t *testing.T) {
	ended := func(ms int64) *time.Time { at := start.Add(time.Duration(ms) * time.Millisecond); return &at }
	logged := []logtypes.FilteredLogEvent{
		entry(1000, "a", report("first", "")),
		entry(10_000, "a", report("alone", "")),
		entry(20_000, "a", report("ok", "")),
		entry(20_000, "b", "[ERROR] ValueError: no address"),
		entry(20_001, "b", report("bad", "")),
		entry(30_000, "a", report("x", "")),
		entry(30_001, "b", report("y", "")),
	}
	tests := map[string]struct {
		call       Call
		want       string
		candidates int
		outcome    Outcome
	}{
		"by its ID":                        {Call{RequestID: "x", Started: *ended(29_700), Stopped: ended(30_050)}, "x", 1, OutcomeEnded},
		"failed, by its ID":                {Call{RequestID: "x", Started: *ended(29_700), Stopped: ended(30_050), Failed: true}, "x", 1, OutcomeFailed},
		"by its time":                      {Call{Started: *ended(9700), Stopped: ended(10_050)}, "alone", 1, OutcomeEnded},
		"with an ID that is not there yet": {Call{RequestID: "other", Started: *ended(9700), Stopped: ended(10_050)}, "", 0, ""},
		"the one that failed":              {Call{Started: *ended(19_700), Stopped: ended(20_050), Failed: true}, "bad", 1, OutcomeFailed},
		"one of two":                       {Call{Started: *ended(29_700), Stopped: ended(30_050)}, "", 2, ""},
		"none":                             {Call{Started: *ended(50_000), Stopped: ended(50_100)}, "", 0, ""},
		"still runs":                       {Call{Started: *ended(50_000)}, "", 0, ""},
		"asynchronous, its ID":             {Call{RequestID: "alone", Started: *ended(500)}, "alone", 1, OutcomeEnded},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s, f := newFixture(t)
			f.functions = []lambdatypes.FunctionConfiguration{function("orders", nil)}
			f.logs = logged
			tt.call.Function = "orders"
			got, err := s.FindInvocation(t.Context(), "dev", tt.call)
			if err != nil || got.Function.LogGroup != "/aws/lambda/orders" || got.Candidates != tt.candidates {
				t.Fatalf("FindInvocation = %+v, %v", got, err)
			}
			if tt.want == "" {
				if got.Invocation != nil {
					t.Errorf("found %+v, want none", got.Invocation)
				}
				return
			}
			if got.Invocation == nil || got.Invocation.RequestID != tt.want || got.Invocation.Outcome != tt.outcome {
				t.Errorf("found %+v, want %s, %s", got.Invocation, tt.want, tt.outcome)
			}
		})
	}
}

func TestFindInvocationWithoutLogGroup(t *testing.T) {
	s, f := newFixture(t)
	f.functions = []lambdatypes.FunctionConfiguration{function("orders", nil)}
	f.denied["FilterLogEvents"] = &logtypes.ResourceNotFoundException{}
	got, err := s.FindInvocation(t.Context(), "dev", Call{Function: "orders", RequestID: "x", Started: start})
	if err != nil || !got.Missing || got.Invocation != nil {
		t.Errorf("FindInvocation = %+v, %v", got, err)
	}
}

func TestFindInvocationWaitsForLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newFixture(t)
		f.functions = []lambdatypes.FunctionConfiguration{function("orders", nil)}
		stopped := time.Now()
		at, stream, message := stopped.UnixMilli(), "a", report("r", "")
		f.logs = []logtypes.FilteredLogEvent{{Timestamp: &at, LogStreamName: &stream, Message: &message}}
		call := Call{Function: "orders", Started: stopped.Add(-300 * time.Millisecond), Stopped: &stopped}
		if got, err := s.FindInvocation(t.Context(), "dev", call); err != nil || got.Invocation != nil || got.Candidates != 0 {
			t.Errorf("FindInvocation = %+v, %v, want to wait", got, err)
		}
		time.Sleep(logDelay + time.Second)
		if got, err := s.FindInvocation(t.Context(), "dev", call); err != nil || got.Invocation == nil {
			t.Errorf("FindInvocation = %+v, %v", got, err)
		}
	})
}

func TestErrorsOfGoFunctions(t *testing.T) {
	tests := map[string]struct {
		message string
		want    Outcome
	}{
		"returned":        {`2026/12/27 14:00:01 {"errorMessage":"no such user","errorType":"errorString"}`, OutcomeFailed},
		"without a time":  {`{"errorMessage":"no such user","errorType":"errorString"}`, OutcomeFailed},
		"panic":           {`2026/12/27 14:00:01 {"errorMessage":"nil","errorType":"Error","stackTrace":[{"path":"main.go","line":1,"label":"main"}]}`, OutcomeFailed},
		"through slog":    {`{"time":"2026-12-27T14:00:01Z","level":"INFO","msg":"{\"errorMessage\":\"no such user\",\"errorType\":\"errorString\"}"}`, OutcomeFailed},
		"through logrus":  {`{"level":"info","message":"2026/12/27 14:00:01 {\"errorMessage\":\"no such user\",\"errorType\":\"errorString\"}"}`, OutcomeFailed},
		"long, cut off":   {`2026/12/27 14:00:01 {"errorMessage":"` + strings.Repeat("x", 300_000), OutcomeFailed},
		"an answer":       {`2026/12/27 14:00:01 got {"errorMessage":"not found"} from the API`, OutcomeEnded},
		"part of a value": {`{"level":"info","response":{"errorMessage":"not found","errorType":"X"}}`, OutcomeEnded},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := invocations([]logtypes.FilteredLogEvent{
				entry(5000, "a", report("next", "")), entry(1001, "a", report("r", "")), entry(1000, "a", tt.message),
			}, start, start.Add(time.Minute))
			if len(got) != 2 || got[1].Outcome != tt.want || got[0].Outcome != OutcomeEnded {
				t.Errorf("invocations %+v, want %s", got, tt.want)
			}
		})
	}
}
