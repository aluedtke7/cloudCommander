package lambda

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/logs"
)

// Outcome says how an invocation ended, as far as the log tells.
type Outcome string

const (
	// OutcomeEnded has no known sign of an error. Some runtimes do not log one
	// that the function has returned, only the metrics count those.
	OutcomeEnded   Outcome = "ended"
	OutcomeFailed  Outcome = "failed"
	OutcomeTimeout Outcome = "timeout"
)

// Invocation is a finished run of a function. AWS keeps no list of them, this
// is from the report at the end of its log. Durations are in milliseconds.
type Invocation struct {
	RequestID string    `json:"requestId"`
	Stream    string    `json:"stream"`
	Outcome   Outcome   `json:"outcome"`
	Started   time.Time `json:"started"`
	Ended     time.Time `json:"ended"`
	Duration  float64   `json:"duration"`
	// Init is how long a cold start took before the invocation, or 0.
	Init       float64 `json:"init"`
	MemoryUsed int     `json:"memoryUsed"` // MB
}

// InvocationPage is a part of the invocations, newest first.
type InvocationPage struct {
	Invocations []Invocation `json:"invocations"`
	// Before continues with older ones. It is nil if there are none.
	Before *time.Time `json:"before"`
	// Missing is true if the log group does not exist (yet).
	Missing bool `json:"missing"`
}

const (
	// reportPattern finds the reports, and the errors that come before them.
	reportPattern = `?"REPORT RequestId:" ?"platform.report" ?"[ERROR]" ?"Invoke Error" ?"Task timed out after" ?"errorMessage"`
	// errorMargin is how long before or after its report the error of an
	// invocation may be logged.
	errorMargin = time.Second
	// eventPage is small enough for a quick answer.
	eventPage = 1000
	// maxEventPages limits how long a call takes.
	maxEventPages = 20
	// maxLogPages limits a log to its end. A page has up to 10,000 lines.
	maxLogPages = 5
)

// writtenBy reports whether a stream belongs to a function. Several can share a
// log group, their streams are named like 2026/12/27/name[$LATEST]0a1b. The
// name is missing in a group of a single function.
func writtenBy(stream, function string) bool {
	parts := strings.SplitN(stream, "/", 4)
	name, _, ok := strings.Cut(parts[len(parts)-1], "[")
	return !ok || name == "" || name == function
}

// Invocations returns the invocations of a function that ended from since until
// before.
func (s *Service) Invocations(ctx context.Context, stageID, function, group string, since, before time.Time) (InvocationPage, error) {
	c, err := s.client(stageID)
	if err != nil {
		return InvocationPage{}, err
	}
	return s.findInvocations(ctx, c.logs, function, group, since, before, s.eventPages)
}

// findInvocations gives up after some pages with events. Those may all be from
// other functions in the same log group.
func (s *Service) findInvocations(ctx context.Context, client logsAPI, function, group string, since, before time.Time, maxPages int) (InvocationPage, error) {
	pages := cloudwatchlogs.NewFilterLogEventsPaginator(client, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: &group, FilterPattern: aws.String(reportPattern), StartFromHead: aws.Bool(false),
		StartTime: aws.Int64(since.UnixMilli()), EndTime: aws.Int64(before.Add(errorMargin).UnixMilli()),
	}, func(o *cloudwatchlogs.FilterLogEventsPaginatorOptions) { o.Limit = eventPage })
	var own []types.FilteredLogEvent
	read := 0
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			return InvocationPage{Invocations: []Invocation{}, Missing: true}, nil
		}
		if err != nil {
			return InvocationPage{}, err
		}
		for _, e := range page.Events {
			if writtenBy(aws.ToString(e.LogStreamName), function) {
				own = append(own, e)
			}
		}
		if len(page.Events) == 0 || !pages.HasMorePages() {
			continue
		}
		read++
		// The errors of the oldest reports may be on the next page.
		oldest := time.UnixMilli(aws.ToInt64(page.Events[len(page.Events)-1].Timestamp)).Add(errorMargin)
		if !oldest.Before(before) {
			continue // the next call would begin at the same place
		}
		if found := invocations(own, oldest, before); len(found) >= s.pageSize || read >= maxPages {
			return InvocationPage{Invocations: found, Before: &oldest}, nil
		}
	}
	return InvocationPage{Invocations: invocations(own, since, before)}, nil
}

// invocations returns those that ended since a time and before another, the
// newest first.
func invocations(events []types.FilteredLogEvent, since, before time.Time) []Invocation {
	found := []Invocation{}
	var logged []loggedError
	next := map[string]Outcome{} // of the next report in a stream
	for _, e := range oldestFirst(events) {
		stream, message := aws.ToString(e.LogStreamName), aws.ToString(e.Message)
		invocation, ok := parseReport(message)
		if !ok {
			if id, outcome := loggedOutcome(message); id != "" {
				logged = append(logged, loggedError{id, stream, time.UnixMilli(aws.ToInt64(e.Timestamp)), outcome})
			} else if outcome != "" {
				next[stream] = outcome
			}
			continue
		}
		if outcome, ok := next[stream]; ok && invocation.Outcome == OutcomeEnded {
			invocation.Outcome = outcome
		}
		delete(next, stream)
		invocation.Stream, invocation.Ended = stream, time.UnixMilli(aws.ToInt64(e.Timestamp))
		invocation.Started = invocation.Ended.Add(-milliseconds(invocation.Duration))
		if !invocation.Ended.Before(since) && invocation.Ended.Before(before) {
			found = append(found, invocation)
		}
	}
	for i := range found {
		if j := slices.IndexFunc(logged, found[i].hasLogged); j >= 0 && found[i].Outcome == OutcomeEnded {
			found[i].Outcome = logged[j].outcome
		}
	}
	slices.Reverse(found)
	return found
}

// loggedError is a line about an error that names the invocation.
type loggedError struct {
	requestID, stream string
	at                time.Time
	outcome           Outcome
}

// hasLogged compares more than the ID, because AWS repeats a failed invocation
// with the same one.
func (i Invocation) hasLogged(e loggedError) bool {
	return e.requestID == i.RequestID && e.stream == i.Stream && e.at.Sub(i.Ended).Abs() <= errorMargin
}

// oldestFirst sorts events by time. In the same millisecond, a report comes
// after the error it belongs to.
func oldestFirst(events []types.FilteredLogEvent) []types.FilteredLogEvent {
	sorted := slices.Clone(events)
	slices.Reverse(sorted)
	isReport := func(e types.FilteredLogEvent) bool {
		_, ok := parseReport(aws.ToString(e.Message))
		return ok
	}
	slices.SortStableFunc(sorted, func(a, b types.FilteredLogEvent) int {
		if byTime := cmp.Compare(aws.ToInt64(a.Timestamp), aws.ToInt64(b.Timestamp)); byTime != 0 {
			return byTime
		}
		return compareBool(isReport(a), isReport(b))
	})
	return sorted
}

func milliseconds(ms float64) time.Duration { return time.Duration(ms * float64(time.Millisecond)) }

// loggedOutcome recognises what the runtimes log when an invocation fails. What
// the function logs itself does not count. The ID is empty if the line has none.
func loggedOutcome(message string) (requestID string, outcome Outcome) {
	if before, _, ok := strings.Cut(message, " Task timed out after "); ok {
		return before[strings.LastIndex(before, " ")+1:], OutcomeTimeout
	}
	if before, _, ok := strings.Cut(message, "\tERROR\tInvoke Error"); ok { // Node.js
		return before[strings.LastIndex(before, "\t")+1:], OutcomeFailed
	}
	if strings.HasPrefix(message, "[ERROR] ") { // Python, its loggers use a tab
		return "", OutcomeFailed
	}
	if goError.MatchString(message) {
		return "", OutcomeFailed
	}
	return "", ""
}

// goError matches what the Go library logs when a function returns an error or
// panics. It uses the standard logger, which begins with the time. The function
// may have led that to slog.
var goError = regexp.MustCompile(`^(?:[\d/:. ]*\{"errorMessage":"|\{.*"(?:msg|message)":"[\d/:. ]*\{\\"errorMessage\\":)`)

// parseReport reads what Lambda logs at the end of an invocation, as text or as
// JSON.
func parseReport(message string) (Invocation, bool) {
	if text, ok := strings.CutPrefix(message, "REPORT "); ok {
		return parseTextReport(text)
	}
	if !strings.Contains(message, "platform.report") {
		return Invocation{}, false
	}
	var event struct {
		Type   string
		Record struct {
			RequestID string
			Status    string
			Metrics   struct {
				DurationMs, InitDurationMs, RestoreDurationMs float64
				MaxMemoryUsedMB                               int
			}
		}
	}
	if json.Unmarshal([]byte(message), &event) != nil || event.Type != "platform.report" {
		return Invocation{}, false
	}
	r := event.Record
	return Invocation{
		RequestID: r.RequestID, Outcome: outcomeOf(r.Status), Duration: r.Metrics.DurationMs,
		Init: r.Metrics.InitDurationMs + r.Metrics.RestoreDurationMs, MemoryUsed: r.Metrics.MaxMemoryUsedMB,
	}, true
}

func parseTextReport(text string) (Invocation, bool) {
	fields := map[string]string{}
	for field := range strings.SplitSeq(text, "\t") {
		if name, value, ok := strings.Cut(strings.TrimSpace(field), ": "); ok {
			fields[name] = value
		}
	}
	number := func(name string) float64 {
		value, _, _ := strings.Cut(fields[name], " ")
		n, _ := strconv.ParseFloat(value, 64) // 0 if the field is missing
		return n
	}
	return Invocation{
		RequestID: fields["RequestId"], Outcome: outcomeOf(fields["Status"]), Duration: number("Duration"),
		Init: number("Init Duration") + number("Restore Duration"), MemoryUsed: int(number("Max Memory Used")),
	}, fields["RequestId"] != ""
}

func outcomeOf(status string) Outcome {
	switch status {
	case "timeout":
		return OutcomeTimeout
	case "error", "failure":
		return OutcomeFailed
	default:
		return OutcomeEnded
	}
}

// InvocationLog is what an invocation has logged.
type InvocationLog struct {
	Lines []logs.Line `json:"lines"`
	// Trimmed is true if there are more lines at the beginning.
	Trimmed bool `json:"trimmed"`
}

// InvocationLog returns the lines of an invocation. An instance of a function
// handles one after the other, so they are next to each other in the stream.
func (s *Service) InvocationLog(ctx context.Context, stageID, group string, invocation Invocation) (InvocationLog, error) {
	c, err := s.client(stageID)
	if err != nil {
		return InvocationLog{}, err
	}
	from := invocation.Started.Add(-milliseconds(invocation.Init) - errorMargin)
	input := &cloudwatchlogs.GetLogEventsInput{
		LogGroupName: &group, LogStreamName: &invocation.Stream, StartFromHead: aws.Bool(false),
		StartTime: aws.Int64(from.UnixMilli()), EndTime: aws.Int64(invocation.Ended.Add(errorMargin).UnixMilli()),
	}
	var pages [][]logs.Line // the last lines first
	complete := false
	for !complete && len(pages) < s.logPages {
		page, err := c.logs.GetLogEvents(ctx, input)
		if err != nil {
			return InvocationLog{}, err
		}
		lines := make([]logs.Line, 0, len(page.Events))
		for _, e := range page.Events {
			lines = append(lines, logs.Line{Time: time.UnixMilli(aws.ToInt64(e.Timestamp)), Message: aws.ToString(e.Message)})
		}
		if len(lines) > 0 {
			pages = append(pages, lines)
		}
		// AWS repeats the token at the beginning of the stream.
		complete = page.NextBackwardToken == nil || aws.ToString(page.NextBackwardToken) == aws.ToString(input.NextToken)
		input.NextToken = page.NextBackwardToken
	}
	slices.Reverse(pages)
	lines, whole := cut(slices.Concat(pages...), invocation)
	return InvocationLog{Lines: lines, Trimmed: !complete && !whole}, nil
}

// cut leaves out the lines of other invocations. It also reports whether it has
// found the first line.
func cut(lines []logs.Line, invocation Invocation) (own []logs.Line, whole bool) {
	first := 0
	for i, line := range lines {
		report, ok := parseReport(line.Message)
		switch {
		case ok && report.RequestID == invocation.RequestID:
			end := i + 1
			// A timeout may be logged after the report.
			for end < len(lines) && strings.Contains(lines[end].Message, invocation.RequestID) {
				end++
			}
			return lines[first:end], whole
		case ok:
			first, whole = i+1, true
		// What comes before the start belongs to a cold start.
		case invocation.Init == 0 && strings.HasPrefix(line.Message, "START RequestId: "+invocation.RequestID):
			first, whole = i, true
		}
	}
	return lines[first:], whole
}
