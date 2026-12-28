package dashboards

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Answer is what a query has found in logs.
type Answer struct {
	Fields []string   `json:"fields"`
	Rows   [][]string `json:"rows"`
	// Scanned is how many bytes AWS has read, which it charges for.
	Scanned int64 `json:"scanned"`
}

// pause is how long to wait before looking for the result of a query again.
const pause = time.Second

// pointer is a field with an internal ID that AWS adds to log events.
const pointer = "@ptr"

// logSource is how a dashboard names a log group in front of its query.
var logSource = regexp.MustCompile(`(?i)^\s*SOURCE\s+(?:'([^']+)'|"([^"]+)")\s*\|\s*`)

// split takes the log groups from the begin of a query. Dashboards name them
// there, while AWS expects them next to the query.
func split(query string) (groups []string, rest string) {
	rest = query
	for {
		match := logSource.FindStringSubmatch(rest)
		if match == nil {
			return groups, rest
		}
		groups, rest = append(groups, cmp.Or(match[1], match[2])), rest[len(match[0]):]
	}
}

// Query runs the query of a widget and waits for the result. AWS charges for
// the data it scans, so the user has to ask for it. If ctx ends, AWS stops, too.
func (s *Service) Query(ctx context.Context, stageID string, widget Widget, r period.Range) (Answer, error) {
	c, err := s.client(stageID, widget.Region)
	if err != nil {
		return Answer{}, err
	}
	start, end := bounds(r, time.Now())
	groups, query := split(widget.Query)
	started, err := c.logs.StartQuery(ctx, &cloudwatchlogs.StartQueryInput{
		QueryString: &query, LogGroupNames: groups, QueryLanguage: types.QueryLanguage(widget.Language),
		StartTime: aws.Int64(start.Unix()), EndTime: aws.Int64(end.Unix()),
	})
	if err != nil {
		return Answer{}, err
	}
	for {
		out, err := c.logs.GetQueryResults(ctx, &cloudwatchlogs.GetQueryResultsInput{QueryId: started.QueryId})
		if err == nil {
			switch out.Status {
			case types.QueryStatusComplete:
				return newAnswer(out), nil
			case types.QueryStatusFailed, types.QueryStatusCancelled, types.QueryStatusTimeout:
				return Answer{}, errors.New("CloudWatch Logs: " + strings.ToLower(string(out.Status)))
			}
			select {
			case <-ctx.Done():
				err = ctx.Err()
			case <-time.After(pause):
				continue
			}
		}
		// Nobody waits for the result any more, and AWS would go on scanning.
		_, _ = c.logs.StopQuery(context.WithoutCancel(ctx), &cloudwatchlogs.StopQueryInput{QueryId: started.QueryId})
		return Answer{}, err
	}
}

func newAnswer(out *cloudwatchlogs.GetQueryResultsOutput) Answer {
	a := Answer{Fields: []string{}, Rows: [][]string{}}
	if out.Statistics != nil {
		a.Scanned = int64(out.Statistics.BytesScanned)
	}
	column := map[string]int{}
	for _, result := range out.Results {
		// A row leaves out the fields it does not have.
		row := make([]string, len(a.Fields))
		for _, f := range result {
			field := aws.ToString(f.Field)
			if field == pointer {
				continue
			}
			i, ok := column[field]
			if !ok {
				i = len(a.Fields)
				column[field] = i
				a.Fields, row = append(a.Fields, field), append(row, "")
			}
			row[i] = aws.ToString(f.Value)
		}
		a.Rows = append(a.Rows, row)
	}
	for i, row := range a.Rows {
		a.Rows[i] = append(row, make([]string, len(a.Fields)-len(row))...)
	}
	return a
}
