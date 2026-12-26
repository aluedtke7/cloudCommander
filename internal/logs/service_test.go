package logs

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// fakeLogs has a single stream with two lines per page. A token is "f/" or "b/"
// with a position, like those of AWS it stays the same at the end.
type fakeLogs struct {
	lines []string
	empty int // that many pages come back empty first
	err   error
	after int // that many calls succeed before err
	calls int
}

func (f *fakeLogs) GetLogEvents(_ context.Context, in *cloudwatchlogs.GetLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error) {
	f.calls++
	if f.err != nil && f.calls > f.after {
		return nil, f.err
	}
	first, last := max(0, len(f.lines)-2), len(f.lines)
	if token := aws.ToString(in.NextToken); token != "" {
		direction, position, _ := strings.Cut(token, "/")
		at, _ := strconv.Atoi(position)
		if (direction == "f") != aws.ToBool(in.StartFromHead) {
			return nil, errors.New("wrong direction")
		}
		first, last = at, min(at+2, len(f.lines))
		if direction == "b" {
			first, last = max(0, at-2), at
		}
	}
	if f.empty > 0 {
		f.empty--
		// An empty page still moves on.
		return &cloudwatchlogs.GetLogEventsOutput{
			NextBackwardToken: aws.String("b/" + strconv.Itoa(last)), NextForwardToken: aws.String("f/" + strconv.Itoa(first) + strings.Repeat(" ", f.empty)),
		}, nil
	}
	out := &cloudwatchlogs.GetLogEventsOutput{
		NextBackwardToken: aws.String("b/" + strconv.Itoa(first)), NextForwardToken: aws.String("f/" + strconv.Itoa(last)),
	}
	for i := first; i < last; i++ {
		out.Events = append(out.Events, types.OutputLogEvent{Message: &f.lines[i], Timestamp: aws.Int64(int64(i) * 1000)})
	}
	return out, nil
}

func (f *fakeLogs) DescribeLogGroups(_ context.Context, in *cloudwatchlogs.DescribeLogGroupsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogGroupsOutput, error) {
	if in.NextToken == nil {
		return &cloudwatchlogs.DescribeLogGroupsOutput{NextToken: aws.String("2"), LogGroups: []types.LogGroup{
			{LogGroupName: aws.String("/ecs/b"), StoredBytes: aws.Int64(7), RetentionInDays: aws.Int32(30)},
		}}, f.err
	}
	return &cloudwatchlogs.DescribeLogGroupsOutput{LogGroups: []types.LogGroup{{LogGroupName: aws.String("/ecs/A")}}}, f.err
}

func (f *fakeLogs) DescribeLogStreams(_ context.Context, in *cloudwatchlogs.DescribeLogStreamsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogStreamsOutput, error) {
	if in.OrderBy != types.OrderByLastEventTime || !aws.ToBool(in.Descending) {
		return nil, errors.New("the latest one must come first")
	}
	if in.NextToken == nil {
		return &cloudwatchlogs.DescribeLogStreamsOutput{NextToken: aws.String("2"), LogStreams: []types.LogStream{
			{LogStreamName: aws.String("ecs/app/2"), LastEventTimestamp: aws.Int64(2000)},
		}}, f.err
	}
	return &cloudwatchlogs.DescribeLogStreamsOutput{LogStreams: []types.LogStream{{LogStreamName: aws.String("empty")}}}, f.err
}

func newFixture(lines ...string) (*Service, *fakeLogs) {
	f := &fakeLogs{lines: lines}
	return &Service{pageSize: 2, client: func(stageID, region string) (api, error) {
		if stageID != "dev" || region != "eu-west-1" {
			return nil, errors.New("wrong stage or region")
		}
		return f, nil
	}}, f
}

var stream = Stream{Region: "eu-west-1", Group: "/ecs/job", Name: "ecs/app/1"}

func messages(p Page) (result []string) {
	for _, l := range p.Lines {
		result = append(result, l.Message)
	}
	return result
}

func TestReadsInBothDirections(t *testing.T) {
	s, f := newFixture("a", "b", "c", "d", "e")
	latest, err := s.Latest(t.Context(), "dev", stream)
	if err != nil || !slices.Equal(messages(latest), []string{"d", "e"}) || latest.Complete || latest.Lines[1].Time.UnixMilli() != 4000 {
		t.Fatalf("latest = %+v, %v", latest, err)
	}
	older, err := s.OlderThan(t.Context(), "dev", stream, latest.Older)
	if err != nil || !slices.Equal(messages(older), []string{"b", "c"}) || older.Complete {
		t.Errorf("older = %+v, %v", older, err)
	}
	if oldest, _ := s.OlderThan(t.Context(), "dev", stream, older.Older); !slices.Equal(messages(oldest), []string{"a"}) || !oldest.Complete {
		t.Errorf("oldest = %+v, want to know that it is the first line", oldest)
	}

	quiet, err := s.NewerThan(t.Context(), "dev", stream, latest.Newer)
	if err != nil || len(quiet.Lines) != 0 || !quiet.Complete || quiet.Newer != latest.Newer {
		t.Errorf("nothing new = %+v, %v", quiet, err)
	}
	f.lines = append(f.lines, "f", "g", "h")
	newer, _ := s.NewerThan(t.Context(), "dev", stream, quiet.Newer)
	if !slices.Equal(messages(newer), []string{"f", "g"}) || newer.Complete {
		t.Errorf("newer = %+v", newer)
	}
}

func TestSkipsEmptyPages(t *testing.T) {
	s, f := newFixture("a", "b")
	f.empty = 1
	if got, err := s.Latest(t.Context(), "dev", stream); err != nil || !slices.Equal(messages(got), []string{"a", "b"}) || f.calls != 2 {
		t.Errorf("page = %+v, %v after %d calls", got, err, f.calls)
	}
}

func TestStreamThatDoesNotExistYet(t *testing.T) {
	s, f := newFixture()
	f.err = &types.ResourceNotFoundException{}
	if got, err := s.Latest(t.Context(), "dev", stream); err != nil || !got.Missing || got.Lines == nil {
		t.Errorf("page = %+v, %v", got, err)
	}
	f.err = errors.New("AccessDenied")
	if _, err := s.Latest(t.Context(), "dev", stream); !errors.Is(err, f.err) {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Latest(t.Context(), "prod", stream); err == nil {
		t.Error("answered for a stage that is not signed in")
	}
}

func TestShortStreamIsComplete(t *testing.T) {
	s, _ := newFixture("a")
	got, err := s.Latest(t.Context(), "dev", stream)
	if err != nil || !slices.Equal(messages(got), []string{"a"}) || !got.Complete {
		t.Errorf("latest = %+v, %v, want everything", got, err)
	}
	if next, err := s.NewerThan(t.Context(), "dev", stream, got.Newer); err != nil || len(next.Lines) != 0 {
		t.Errorf("newer = %+v, %v, want nothing twice", next, err)
	}
}

func TestKeepsLinesIfTheNextPageFails(t *testing.T) {
	s, f := newFixture("a")
	f.err, f.after = errors.New("ThrottlingException"), 1
	got, err := s.Latest(t.Context(), "dev", stream)
	if err != nil || !slices.Equal(messages(got), []string{"a"}) || got.Complete || got.Older == "" {
		t.Errorf("latest = %+v, %v, want the first page", got, err)
	}
	if _, err := s.OlderThan(t.Context(), "dev", stream, got.Older); !errors.Is(err, f.err) {
		t.Errorf("err = %v, want %v", err, f.err)
	}
}
