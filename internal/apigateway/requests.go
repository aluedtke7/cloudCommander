package apigateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// RequestKind selects requests.
type RequestKind string

const (
	RequestsAll RequestKind = "all"
	// RequestsFailed were answered with 5xx, and RequestsRejected with 4xx.
	RequestsFailed   RequestKind = "failed"
	RequestsRejected RequestKind = "rejected"
	// RequestsSlow took a second or longer.
	RequestsSlow RequestKind = "slow"
)

// slow is where RequestsSlow begins, in milliseconds.
const slow = 1000

// Request is a call from the access log. What the format of the log leaves out is
// empty.
type Request struct {
	// ID is that of the entry in the log.
	ID      string    `json:"id"`
	Started time.Time `json:"started"`
	// Logged is when API Gateway wrote the entry, after it had answered.
	Logged time.Time `json:"logged"`
	Status int       `json:"status"`
	// Method and Path name the route, such as GET and /orders/{id}. Method is empty
	// for those without one.
	Method string `json:"method"`
	Path   string `json:"path"`
	// Called is the path the caller has used.
	Called string `json:"called"`
	// Latency and TargetLatency are in milliseconds.
	Latency       *float64 `json:"latency"`
	TargetLatency *float64 `json:"targetLatency"`
	// Error is what API Gateway or the target says about a failure.
	Error     string `json:"error"`
	IP        string `json:"ip"`
	RequestID string `json:"requestId"`
	// TargetID is the ID the target has given the request. For a Lambda function,
	// it is that of the invocation.
	TargetID string `json:"targetId"`
	// Entry is the whole line.
	Entry string `json:"entry"`
}

// RequestPage is a part of the requests, newest first.
type RequestPage struct {
	Requests []Request `json:"requests"`
	// Before continues with older ones. It is nil if there are none. Those of the
	// same millisecond come again.
	Before *time.Time `json:"before"`
	// Unreadable is how many entries are not in the format of the log. It may have
	// changed.
	Unreadable int `json:"unreadable"`
	// Missing is true if the log group does not exist.
	Missing bool `json:"missing"`
}

// RequestQuery says which requests to look for.
type RequestQuery struct {
	Kind RequestKind `json:"kind"`
	// Search is a part of the route, the path, the address of the caller or an ID.
	Search string `json:"search"`
}

const (
	// entryPage is small enough for a quick answer.
	entryPage = 1000
	// maxEntryPages limits how long a call takes.
	maxEntryPages = 20
	// enoughRequests ends a page of requests.
	enoughRequests = 200
)

var errUnreadable = errors.New("API Gateway: the access log is not in a format the app can read")

// Requests returns the calls of a stage from since until before. The access log is
// the one that Details has returned.
func (s *Service) Requests(ctx context.Context, stageID string, stage StageName, log AccessLog, query RequestQuery, since, before time.Time) (RequestPage, error) {
	c, err := s.client(stageID)
	if err != nil {
		return RequestPage{}, err
	}
	format := parseFormat(log.Format)
	if log.Group == "" || !format.isReadable() {
		return RequestPage{}, errUnreadable
	}
	result := RequestPage{Requests: []Request{}}
	in := &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: &log.Group, FilterPattern: format.pattern(stage, query.Kind), StartFromHead: aws.Bool(false),
		StartTime: aws.Int64(since.UnixMilli()), EndTime: aws.Int64(before.UnixMilli()), Limit: aws.Int32(s.entryPage),
	}
	for read := 1; ; read++ {
		out, err := c.logs.FilterLogEvents(ctx, in)
		var missing *logtypes.ResourceNotFoundException
		if errors.As(err, &missing) {
			return RequestPage{Requests: []Request{}, Missing: true}, nil
		}
		if err != nil {
			return RequestPage{}, err
		}
		for _, event := range out.Events {
			e, ok := format.parse(aws.ToString(event.Message))
			if !ok || e.get("status") == "" {
				result.Unreadable++
				continue
			}
			if r := newRequest(e, event); e.isOf(stage) && query.matches(r) {
				result.Requests = append(result.Requests, r)
			}
		}
		if aws.ToString(out.NextToken) == "" {
			return result, nil
		}
		in.NextToken = out.NextToken
		if len(out.Events) == 0 || len(result.Requests) < s.enoughRequests && read < maxEntryPages {
			continue
		}
		oldest := time.UnixMilli(aws.ToInt64(out.Events[len(out.Events)-1].Timestamp))
		if oldest.Before(before.Truncate(time.Millisecond)) { // or the next call would begin at the same place
			result.Before = &oldest
			return result, nil
		}
	}
}

// The variables that mean the same in one kind of API or another.
var (
	targetIDs       = []string{"integration.requestId", "awsEndpointRequestId"}
	targetLatencies = []string{"integrationLatency", "integration.latency"}
	errorTexts      = []string{"integration.error", "integrationErrorMessage", "authorizer.error", "error.message", "error.messageString"}
)

func (f logFormat) isReadable() bool { return f.has("status") }

// isOf reports whether an entry is about a stage. Several may share a log group,
// which only shows if the format has these variables.
func (e entry) isOf(stage StageName) bool {
	return cmp.Or(e.get("apiId"), stage.ID) == stage.ID && cmp.Or(e.get("stage"), stage.Stage) == stage.Stage
}

func newRequest(e entry, event logtypes.FilteredLogEvent) Request {
	r := Request{
		ID: aws.ToString(event.EventId), Logged: time.UnixMilli(aws.ToInt64(event.Timestamp)),
		Method: e.get("httpMethod"), Path: e.get("resourcePath"), Called: e.get("path"),
		Latency: e.number("responseLatency"), TargetLatency: e.number(targetLatencies...), Error: e.get(errorTexts...),
		IP: e.get("identity.sourceIp"), RequestID: e.get("requestId", "extendedRequestId"), TargetID: e.get(targetIDs...), Entry: aws.ToString(event.Message),
	}
	r.Status, _ = strconv.Atoi(e.get("status"))
	if key := e.get("routeKey"); key != "" {
		var ok bool
		if r.Method, r.Path, ok = strings.Cut(key, " "); !ok {
			r.Method, r.Path = "", key
		}
	}
	r.Started = e.started(r)
	return r
}

func (e entry) number(names ...string) *float64 {
	n, err := strconv.ParseFloat(e.get(names...), 64)
	if err != nil {
		return nil
	}
	return &n
}

// clf is the format of $context.requestTime.
const clf = "02/Jan/2006:15:04:05 -0700"

// started returns when a request came in. Without that, it follows from when the
// entry was written.
func (e entry) started(r Request) time.Time {
	if n := e.number("requestTimeEpoch"); n != nil {
		if *n < 1e11 { // seconds. AWS does not say which unit an HTTP API uses
			*n *= 1000
		}
		return time.UnixMilli(int64(*n))
	}
	if at, err := time.Parse(clf, e.get("requestTime")); err == nil {
		return at
	}
	latency := cmp.Or(r.Latency, r.TargetLatency, new(float64))
	return r.Logged.Add(-time.Duration(*latency * float64(time.Millisecond)))
}

func (q RequestQuery) matches(r Request) bool {
	switch q.Kind {
	case RequestsFailed:
		if r.Status < 500 {
			return false
		}
	case RequestsRejected:
		if r.Status < 400 || r.Status >= 500 {
			return false
		}
	case RequestsSlow:
		// An entry of a WebSocket API only has that of the target.
		if latency := cmp.Or(r.Latency, r.TargetLatency); latency == nil || *latency < slow {
			return false
		}
	}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	for _, text := range []string{strings.TrimSpace(r.Method + " " + r.Path), r.Called, r.IP, r.RequestID, r.TargetID} {
		if strings.Contains(strings.ToLower(text), search) {
			return true
		}
	}
	return false
}

// plainKeys are those that a pattern can name without quotes.
var plainKeys = regexp.MustCompile(`^[\w-]+(\.[\w-]+)*$`)

// pattern lets CloudWatch leave out what nobody asks for. It is nil if it cannot,
// as the app looks at every entry itself.
func (f logFormat) pattern(stage StageName, kind RequestKind) *string {
	var terms []string
	// add writes a term about a variable, if the entries have it at a usable place.
	add := func(variable string, term func(field string, text bool) string) {
		at, ok := f[variable]
		if key := strings.Join(at.path, "."); ok && plainKeys.MatchString(key) && !slices.ContainsFunc(at.path, hasDot) {
			if text := term("$."+key, at.text); text != "" {
				terms = append(terms, "("+text+")")
			}
		}
	}
	// Numbers in quotes are text, which CloudWatch does not compare with numbers.
	status := func(first int) func(string, bool) string {
		return func(field string, text bool) string {
			if text {
				return fmt.Sprintf("%s = %%^%d%%", field, first)
			}
			return fmt.Sprintf("%s >= %d && %s < %d", field, first*100, field, (first+1)*100)
		}
	}
	add("apiId", func(field string, _ bool) string { return fmt.Sprintf("%s = %q", field, stage.ID) })
	add("stage", func(field string, _ bool) string { return fmt.Sprintf("%s = %q", field, stage.Stage) })
	switch kind {
	case RequestsFailed:
		add("status", status(5))
	case RequestsRejected:
		add("status", status(4))
	case RequestsSlow:
		add("responseLatency", func(field string, text bool) string {
			if text {
				return ""
			}
			return fmt.Sprintf("%s >= %d", field, slow)
		})
	}
	if len(terms) == 0 {
		return nil
	}
	return aws.String("{ " + strings.Join(terms, " && ") + " }")
}

// hasDot tells a key with a dot from two keys.
func hasDot(key string) bool { return strings.Contains(key, ".") }
