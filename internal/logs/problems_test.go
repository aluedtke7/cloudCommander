package logs

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// FilterLogEvents returns the latest lines first, two per page.
func (f *fakeLogs) FilterLogEvents(_ context.Context, in *cloudwatchlogs.FilterLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	f.calls++
	if f.err != nil && f.calls > f.after {
		return nil, f.err
	}
	if aws.ToBool(in.StartFromHead) || aws.ToString(in.FilterPattern) == "" {
		return nil, errors.New("wrong lines")
	}
	if f.calls <= f.empty {
		return &cloudwatchlogs.FilterLogEventsOutput{NextToken: aws.String("0")}, nil
	}
	done, _ := strconv.Atoi(aws.ToString(in.NextToken))
	out := &cloudwatchlogs.FilterLogEventsOutput{}
	for i := done; i < min(done+2, len(f.lines)); i++ {
		n := len(f.lines) - 1 - i
		out.Events = append(out.Events, types.FilteredLogEvent{Message: &f.lines[n], Timestamp: aws.Int64(int64(n))})
	}
	if done+2 < len(f.lines) {
		out.NextToken = aws.String(strconv.Itoa(done + 2))
	}
	return out, nil
}

func problemsOf(t *testing.T, f *fakeLogs) (Page, error) {
	t.Helper()
	s := &Service{client: func(string, string) (api, error) { return f, nil }}
	return s.Problems(t.Context(), "dev", "/app", period.Range{Hours: 3})
}

func TestProblems(t *testing.T) {
	p, err := problemsOf(t, &fakeLogs{lines: []string{"a", "b", "c"}, empty: 2})
	if err != nil || !p.Complete || len(p.Lines) != 3 || p.Lines[0].Message != "a" || p.Lines[2].Message != "c" {
		t.Errorf("Problems = %+v, %v", p, err)
	}

	many := make([]string, 60)
	for i := range many {
		many[i] = strconv.Itoa(i)
	}
	p, err = problemsOf(t, &fakeLogs{lines: many[:39]})
	if err != nil || !p.Complete || len(p.Lines) != 39 {
		t.Errorf("%d lines, complete %v, %v", len(p.Lines), p.Complete, err)
	}
	p, err = problemsOf(t, &fakeLogs{lines: many})
	if err != nil || p.Complete || !slices.IsSortedFunc(p.Lines, func(a, b Line) int { return a.Time.Compare(b.Time) }) || p.Lines[len(p.Lines)-1].Message != "59" {
		t.Errorf("Problems = %+v, %v", p, err)
	}
}

func TestProblemsFail(t *testing.T) {
	if p, err := problemsOf(t, &fakeLogs{err: &types.ResourceNotFoundException{}}); err != nil || !p.Missing || p.Lines == nil {
		t.Errorf("Problems = %+v, %v", p, err)
	}
	denied := errors.New("denied")
	if _, err := problemsOf(t, &fakeLogs{err: denied}); !errors.Is(err, denied) {
		t.Errorf("error %v", err)
	}
}
