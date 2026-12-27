package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
)

// Logs has what the app uses of CloudWatch Logs.
type Logs struct {
	filterLogEvents    call[cloudwatchlogs.FilterLogEventsInput, cloudwatchlogs.FilterLogEventsOutput, cloudwatchlogs.Options]
	getLogEvents       call[cloudwatchlogs.GetLogEventsInput, cloudwatchlogs.GetLogEventsOutput, cloudwatchlogs.Options]
	describeLogGroups  call[cloudwatchlogs.DescribeLogGroupsInput, cloudwatchlogs.DescribeLogGroupsOutput, cloudwatchlogs.Options]
	describeLogStreams call[cloudwatchlogs.DescribeLogStreamsInput, cloudwatchlogs.DescribeLogStreamsOutput, cloudwatchlogs.Options]
}

// NewLogs returns a client that gets its credentials from config.
func NewLogs(config aws.Config) Logs {
	client := cloudwatchlogs.NewFromConfig(config)
	return Logs{
		filterLogEvents:    client.FilterLogEvents,
		getLogEvents:       client.GetLogEvents,
		describeLogGroups:  client.DescribeLogGroups,
		describeLogStreams: client.DescribeLogStreams,
	}
}

func (c Logs) FilterLogEvents(ctx context.Context, in *cloudwatchlogs.FilterLogEventsInput, options ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	return c.filterLogEvents(ctx, in, options...)
}

func (c Logs) GetLogEvents(ctx context.Context, in *cloudwatchlogs.GetLogEventsInput, options ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error) {
	return c.getLogEvents(ctx, in, options...)
}

func (c Logs) DescribeLogGroups(ctx context.Context, in *cloudwatchlogs.DescribeLogGroupsInput, options ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogGroupsOutput, error) {
	return c.describeLogGroups(ctx, in, options...)
}

func (c Logs) DescribeLogStreams(ctx context.Context, in *cloudwatchlogs.DescribeLogStreamsInput, options ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogStreamsOutput, error) {
	return c.describeLogStreams(ctx, in, options...)
}
