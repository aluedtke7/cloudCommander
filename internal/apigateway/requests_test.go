package apigateway

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// FilterLogEvents ignores the pattern, as the app must not rely on it.
func (f *fakeCloudWatch) FilterLogEvents(_ context.Context, in *cloudwatchlogs.FilterLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	if in.StartFromHead == nil || *in.StartFromHead {
		return nil, errors.New("the newest must come first")
	}
	f.patterns = append(f.patterns, aws.ToString(in.FilterPattern))
	var found []logtypes.FilteredLogEvent
	for _, e := range slices.Backward(f.entries) {
		if *e.Timestamp >= *in.StartTime && *e.Timestamp <= *in.EndTime {
			found = append(found, e)
		}
	}
	events, next := page(found, in.NextToken)
	return &cloudwatchlogs.FilterLogEventsOutput{Events: events, NextToken: next}, f.denied.of("FilterLogEvents", nil)
}

var (
	noon    = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	shop    = StageName{API{"r1", "shop", REST}, "live"}
	restLog = AccessLog{Group: "/api/shop", Format: `{"id":"$context.requestId","at":$context.requestTimeEpoch,"ip":"$context.identity.sourceIp","http":{"method":"$context.httpMethod","route":"$context.resourcePath"},` +
		`"path":"$context.path","status":$context.status,"took":$context.responseLatency,"target":{"took":"$context.integrationLatency","id":"$context.integration.requestId","error":"$context.integration.error"},"stage":"$context.stage"}`}
)

func logged(after time.Duration, id, message string) logtypes.FilteredLogEvent {
	return logtypes.FilteredLogEvent{EventId: &id, Timestamp: aws.Int64(noon.Add(after).UnixMilli()), Message: &message}
}

func restEntry(after time.Duration, id, status, took string) logtypes.FilteredLogEvent {
	return logged(after, id, `{"id":"`+id+`","at":`+strconv.FormatInt(noon.Add(after).UnixMilli()-3000, 10)+`,"ip":"203.0.113.24","http":{"method":"POST","route":"/orders"},"path":"/live/orders","status":`+status+
		`,"took":`+took+`,"target":{"took":"3000","id":"f-`+id+`","error":"-"},"stage":"live"}`)
}

func ids(p RequestPage) (all []string) {
	for _, r := range p.Requests {
		all = append(all, r.ID)
	}
	return all
}

func TestRequests(t *testing.T) {
	s, _, _, f := newFixture(t)
	other := restEntry(3*time.Second, "other", "500", "1")
	*other.Message = `{"status":500,"stage":"test"}`
	f.entries = []logtypes.FilteredLogEvent{
		restEntry(-time.Hour, "old", "200", "1"), restEntry(0, "a", "502", "3012"), restEntry(time.Second, "b", "404", "-"), logged(2*time.Second, "text", "no JSON"), other, restEntry(4*time.Second, "c", "200", "12"),
	}
	ask := func(kind RequestKind, search string) RequestPage {
		t.Helper()
		got, err := s.Requests(t.Context(), "dev", shop, restLog, RequestQuery{kind, search}, noon, noon.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := ask(RequestsAll, "")
	want := Request{
		ID: "a", Started: time.UnixMilli(noon.UnixMilli() - 3000), Logged: time.UnixMilli(noon.UnixMilli()), Status: 502, Method: "POST", Path: "/orders", Called: "/live/orders",
		Latency: aws.Float64(3012), TargetLatency: aws.Float64(3000), IP: "203.0.113.24", RequestID: "a", TargetID: "f-a", Entry: *f.entries[1].Message,
	}
	if !slices.Equal(ids(got), []string{"c", "b", "a"}) || got.Unreadable != 1 || got.Before != nil || !reflect.DeepEqual(got.Requests[2], want) {
		t.Errorf("Requests = %+v, want\n%+v", got, want)
	}
	if b := got.Requests[1]; b.Status != 404 || b.Latency != nil {
		t.Errorf("an entry without a latency: %+v", b)
	}
	for _, test := range []struct {
		kind   RequestKind
		search string
		want   []string
	}{
		{RequestsFailed, "", []string{"a"}}, {RequestsRejected, "", []string{"b"}}, {RequestsSlow, "", []string{"b", "a"}},
		{RequestsAll, " post /ORD", []string{"c", "b", "a"}}, {RequestsAll, "f-b", []string{"b"}}, {RequestsAll, "nothing", nil},
	} {
		if got := ids(ask(test.kind, test.search)); !slices.Equal(got, test.want) {
			t.Errorf("%s %q = %v, want %v", test.kind, test.search, got, test.want)
		}
	}

	f.denied["FilterLogEvents"] = errDenied
	if _, err := s.Requests(t.Context(), "dev", shop, restLog, RequestQuery{}, noon, noon); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	f.denied["FilterLogEvents"] = &logtypes.ResourceNotFoundException{}
	if got, err := s.Requests(t.Context(), "dev", shop, restLog, RequestQuery{}, noon, noon); err != nil || !got.Missing || got.Requests == nil {
		t.Errorf("without the log group: %+v, %v", got, err)
	}
	if _, err := s.Requests(t.Context(), "dev", shop, AccessLog{Group: "g", Format: "$context.status"}, RequestQuery{}, noon, noon); !errors.Is(err, errUnreadable) {
		t.Errorf("a log that is no JSON: %v", err)
	}
	if _, err := s.Requests(t.Context(), "prod", shop, restLog, RequestQuery{}, noon, noon); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestRequestsPageByPage(t *testing.T) {
	s, _, _, f := newFixture(t)
	s.enoughRequests = 2
	for i := range 7 {
		f.entries = append(f.entries, restEntry(time.Duration(i)*time.Second, strconv.Itoa(i), "200", "1"))
	}
	var all []string
	before := noon.Add(time.Minute)
	for range 10 {
		got, err := s.Requests(t.Context(), "dev", shop, restLog, RequestQuery{}, noon, before)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, ids(got)...)
		if got.Before == nil {
			break
		}
		before = *got.Before
	}
	// The last one of a page comes again, in case others have the same time.
	if !slices.Equal(slices.Compact(all), []string{"6", "5", "4", "3", "2", "1", "0"}) {
		t.Errorf("all = %v", all)
	}
}

func TestRequestsOfAnHTTPAPI(t *testing.T) {
	s, _, _, f := newFixture(t)
	admin := StageName{API{"h1", "admin", HTTP}, "$default"}
	log := AccessLog{Group: "g", Format: `{"requestTime":"$context.requestTime","routeKey":"$context.routeKey","status":"$context.status","responseLatency":"$context.responseLatency","why":"$context.integrationErrorMessage","function":"$context.awsEndpointRequestId"}`}
	f.entries = []logtypes.FilteredLogEvent{
		logged(0, "a", `{"requestTime":"31/Dec/2026:11:59:58 +0000","routeKey":"GET /users/{id}","status":"500","responseLatency":"40","why":"timeout","function":"f"}`),
		logged(time.Second, "b", `{"requestTime":"-","routeKey":"$default","status":"200","responseLatency":"40","why":"-","function":"-"}`),
	}
	got, err := s.Requests(t.Context(), "dev", admin, log, RequestQuery{}, noon, noon.Add(time.Minute))
	if err != nil || len(got.Requests) != 2 {
		t.Fatalf("Requests = %+v, %v", got, err)
	}
	b, a := got.Requests[0], got.Requests[1]
	if a.Method != "GET" || a.Path != "/users/{id}" || a.Status != 500 || *a.Latency != 40 || a.Error != "timeout" || a.TargetID != "f" || !a.Started.Equal(noon.Add(-2*time.Second)) {
		t.Errorf("a = %+v", a)
	}
	if b.Method != "" || b.Path != "$default" || b.Error != "" || b.TargetID != "" || !b.Started.Equal(noon.Add(960*time.Millisecond)) {
		t.Errorf("b = %+v", b)
	}
}

func TestSlowRequestsOfAWebSocketAPI(t *testing.T) {
	s, _, _, f := newFixture(t)
	log := newAccessLog(aws.String("arn:aws:logs:eu-central-1:111122223333:log-group:g"), aws.String(`{"status":$context.status,"took":$context.integrationLatency}`))
	f.entries = []logtypes.FilteredLogEvent{logged(0, "slow", `{"status":200,"took":5000}`), logged(time.Second, "fast", `{"status":200,"took":5}`), logged(2*time.Second, "unknown", `{"status":403,"took":-}`)}
	got, err := s.Requests(t.Context(), "dev", StageName{API{"w1", "tracking", WebSocket}, "live"}, *log, RequestQuery{Kind: RequestsSlow}, noon, noon.Add(time.Minute))
	if err != nil || !slices.Equal(ids(got), []string{"slow"}) || !log.HasLatency {
		t.Errorf("Requests = %v, %v, log %+v", ids(got), err, log)
	}
}

func TestPatterns(t *testing.T) {
	quoted := parseFormat(`{"api":"$context.apiId","stage":"$context.stage","r":{"status":"$context.status"},"responseLatency":"$context.responseLatency"}`)
	plain := parseFormat(`{"status":$context.status,"a.b":"$context.stage","responseLatency":$context.responseLatency}`)
	for _, test := range []struct {
		format logFormat
		kind   RequestKind
		want   string
	}{
		{quoted, RequestsAll, `{ ($.api = "r1") && ($.stage = "live") }`},
		{quoted, RequestsFailed, `{ ($.api = "r1") && ($.stage = "live") && ($.r.status = %^5%) }`},
		{quoted, RequestsSlow, `{ ($.api = "r1") && ($.stage = "live") }`},
		{plain, RequestsAll, ""},
		{plain, RequestsRejected, `{ ($.status >= 400 && $.status < 500) }`},
		{plain, RequestsSlow, `{ ($.responseLatency >= 1000) }`},
	} {
		if got := aws.ToString(test.format.pattern(shop, test.kind)); got != test.want {
			t.Errorf("%s = %s, want %s", test.kind, got, test.want)
		}
	}
}

func TestFormats(t *testing.T) {
	for format, want := range map[string]bool{
		restLog.Format:                         true,
		`{"text":"a \"$context.status\" b"}`:   false,
		`{"status":"$context.status"`:          false,
		`$context.requestId $context.status`:   false,
		`<log status="$context.status"></log>`: false,
		``:                                     false,
		`{"all":["$context.status"]}`:          false,
		`{"s":$context.status}`:                true,
	} {
		if got := parseFormat(format).isReadable(); got != want {
			t.Errorf("%s is readable: %t, want %t", format, got, want)
		}
	}
}
