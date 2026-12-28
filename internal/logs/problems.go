package logs

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

const (
	// problemPattern finds lines with any of these words. AWS distinguishes
	// upper and lower case.
	problemPattern = `?ERROR ?Error ?error ?FATAL ?Exception ?WARN ?Warn ?"timed out"`
	// mostProblems is how many lines to return, the latest ones.
	mostProblems = 50
	// maxProblemPages limits how long a call takes. AWS returns empty pages while it
	// searches.
	maxProblemPages = 20
)

// Problems returns the latest lines of a log group that are about errors or
// warnings, from all of its streams, the oldest first. Complete is false if it
// has not searched the whole period.
func (s *Service) Problems(ctx context.Context, stageID, group string, r period.Range) (Page, error) {
	client, err := s.client(stageID, "")
	if err != nil {
		return Page{}, err
	}
	start, end := r.Bounds(time.Now())
	p := Page{Lines: []Line{}}
	pages := cloudwatchlogs.NewFilterLogEventsPaginator(client, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: &group, FilterPattern: aws.String(problemPattern), StartFromHead: aws.Bool(false),
		StartTime: aws.Int64(start.UnixMilli()), EndTime: aws.Int64(end.UnixMilli()), Limit: aws.Int32(mostProblems),
	})
	for range maxProblemPages {
		page, err := pages.NextPage(ctx)
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			p.Missing = true
			return p, nil
		}
		if err != nil {
			return Page{}, err
		}
		for _, e := range page.Events {
			p.Lines = append(p.Lines, Line{Time: time.UnixMilli(aws.ToInt64(e.Timestamp)), Message: aws.ToString(e.Message)})
		}
		p.Complete = !pages.HasMorePages()
		if p.Complete || len(p.Lines) >= mostProblems {
			break
		}
	}
	slices.SortStableFunc(p.Lines, func(a, b Line) int { return a.Time.Compare(b.Time) })
	p.Lines = p.Lines[max(0, len(p.Lines)-mostProblems):]
	return p, nil
}
