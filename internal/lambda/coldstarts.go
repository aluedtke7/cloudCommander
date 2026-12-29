package lambda

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

const (
	// coldPattern finds the reports of invocations with a cold start.
	coldPattern = `?"Init Duration:" ?"Restore Duration:" ?"initDurationMs" ?"restoreDurationMs"`
	// maxColdPages limits how long counting takes. CloudWatch also returns empty
	// pages while it searches a large log.
	maxColdPages = 100
)

// ColdStarts is how many invocations had to wait for a cold start.
type ColdStarts struct {
	Count int `json:"count"`
	// Complete is false if the log is too large to count all of them.
	Complete bool `json:"complete"`
}

// ColdStarts counts the cold starts of a function in a period. CloudWatch has no
// metric for them, so it searches the log.
func (s *Service) ColdStarts(ctx context.Context, stageID, function, group string, r period.Range) (ColdStarts, error) {
	c, err := s.client(stageID)
	if err != nil {
		return ColdStarts{}, err
	}
	since, before := r.Bounds(time.Now())
	pages := cloudwatchlogs.NewFilterLogEventsPaginator(c.logs, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName: &group, FilterPattern: aws.String(coldPattern), StartFromHead: aws.Bool(false),
		StartTime: aws.Int64(since.UnixMilli()), EndTime: aws.Int64(before.UnixMilli()),
	})
	count := 0
	for range s.coldPages {
		page, err := pages.NextPage(ctx)
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			return ColdStarts{Complete: true}, nil
		}
		if err != nil {
			return ColdStarts{}, err
		}
		for _, e := range page.Events {
			invocation, ok := parseReport(aws.ToString(e.Message))
			if ok && invocation.Init > 0 && writtenBy(aws.ToString(e.LogStreamName), function) {
				count++
			}
		}
		if !pages.HasMorePages() {
			return ColdStarts{Count: count, Complete: true}, nil
		}
	}
	return ColdStarts{Count: count}, nil
}
