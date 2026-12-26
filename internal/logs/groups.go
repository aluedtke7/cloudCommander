package logs

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// Group is a log group.
type Group struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	// Days is how long AWS keeps the logs, 0 stands for forever.
	Days int `json:"days"`
}

// Groups lists the log groups of a stage by name.
func (s *Service) Groups(ctx context.Context, stageID string) ([]Group, error) {
	client, err := s.client(stageID, "")
	if err != nil {
		return nil, err
	}
	groups := []Group{}
	pages := cloudwatchlogs.NewDescribeLogGroupsPaginator(client, &cloudwatchlogs.DescribeLogGroupsInput{Limit: aws.Int32(50)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range page.LogGroups {
			groups = append(groups, Group{aws.ToString(g.LogGroupName), aws.ToInt64(g.StoredBytes), int(aws.ToInt32(g.RetentionInDays))})
		}
	}
	slices.SortFunc(groups, func(a, b Group) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return groups, nil
}

// StreamInfo is a log stream in a list.
type StreamInfo struct {
	Name string `json:"name"`
	// Last is when the latest line was written, as far as AWS knows. It may be
	// an hour late.
	Last *time.Time `json:"last"`
}

// StreamPage is a part of a list of streams, the latest first.
type StreamPage struct {
	Streams []StreamInfo `json:"streams"`
	Next    string       `json:"next"` // continues the list, empty at its end
}

// Streams lists the streams of a log group.
func (s *Service) Streams(ctx context.Context, stageID, group, next string) (StreamPage, error) {
	client, err := s.client(stageID, "")
	if err != nil {
		return StreamPage{}, err
	}
	input := &cloudwatchlogs.DescribeLogStreamsInput{
		LogGroupName: &group, OrderBy: types.OrderByLastEventTime, Descending: aws.Bool(true), Limit: aws.Int32(50),
	}
	if next != "" {
		input.NextToken = &next
	}
	out, err := client.DescribeLogStreams(ctx, input)
	if err != nil {
		return StreamPage{}, err
	}
	page := StreamPage{Streams: []StreamInfo{}, Next: aws.ToString(out.NextToken)}
	for _, stream := range out.LogStreams {
		info := StreamInfo{Name: aws.ToString(stream.LogStreamName)}
		if stream.LastEventTimestamp != nil {
			info.Last = aws.Time(time.UnixMilli(*stream.LastEventTimestamp))
		}
		page.Streams = append(page.Streams, info)
	}
	return page, nil
}
