// Package logs reads CloudWatch Logs.
package logs

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

type api interface {
	GetLogEvents(context.Context, *cloudwatchlogs.GetLogEventsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error)
	FilterLogEvents(context.Context, *cloudwatchlogs.FilterLogEventsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error)
	DescribeLogGroups(context.Context, *cloudwatchlogs.DescribeLogGroupsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogGroupsOutput, error)
	DescribeLogStreams(context.Context, *cloudwatchlogs.DescribeLogStreamsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeLogStreamsOutput, error)
}

const (
	pageSize = 1000
	// newPageSize is the most AWS returns, so that a busy stream is no problem.
	newPageSize = 10_000
	// maxPages limits how many pages a call reads. AWS may return empty pages
	// although there is more.
	maxPages = 5
)

// Service gives the frontend access to log streams.
type Service struct {
	client func(stageID, region string) (api, error)
	// pageSize is how many lines to read at once, except for new ones.
	pageSize int32
	// containers has the ones the user has chosen, by stage and state machine.
	containers *jsonfile.Store[[]string]
	// saving is told how many lines of a file are written, now and then.
	saving func(lines int)
}

// New returns a service that gets its credentials from config. It remembers the
// chosen containers in the file at path and returns an error if it cannot read
// them, together with a usable service. It tells saving about the progress of
// Save.
func New(config func(stageID string) (aws.Config, error), path string, saving func(lines int)) (*Service, error) {
	containers, err := jsonfile.OpenStore[[]string](path)
	return &Service{containers: containers, saving: saving, pageSize: pageSize, client: func(stageID, region string) (api, error) {
		cfg, err := config(stageID)
		if err != nil {
			return nil, err
		}
		if region != "" { // logs may be in another region than the stage
			cfg.Region = region
		}
		return awsclient.NewLogs(cfg), nil
	}}, err
}

// Stream names a log stream.
type Stream struct {
	Region string `json:"region"` // empty for the one of the stage
	Group  string `json:"group"`
	Name   string `json:"name"`
}

// Line is an entry of a log stream.
type Line struct {
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
}

// Page is a part of a log stream, oldest line first.
type Page struct {
	Lines []Line `json:"lines"`
	// Older and Newer continue the page in both directions.
	Older string `json:"older"`
	Newer string `json:"newer"`
	// Complete is true if there is nothing more in the direction that was read.
	Complete bool `json:"complete"`
	// Missing is true if the stream or its group does not exist (yet).
	Missing bool `json:"missing"`
}

// Latest returns the end of a stream.
func (s *Service) Latest(ctx context.Context, stageID string, stream Stream) (Page, error) {
	return s.read(ctx, stageID, stream, "", false)
}

// OlderThan returns the lines before a page, from its token Older.
func (s *Service) OlderThan(ctx context.Context, stageID string, stream Stream, token string) (Page, error) {
	return s.read(ctx, stageID, stream, token, false)
}

// NewerThan returns the lines after a page, from its token Newer.
func (s *Service) NewerThan(ctx context.Context, stageID string, stream Stream, token string) (Page, error) {
	return s.read(ctx, stageID, stream, token, true)
}

// read collects pages in one direction. Only the page after the last line tells
// that there is no more, so a page that is not full is no reason to stop at the
// beginning of a stream. New lines are returned as soon as there are some.
func (s *Service) read(ctx context.Context, stageID string, stream Stream, token string, newer bool) (Page, error) {
	client, err := s.client(stageID, stream.Region)
	if err != nil {
		return Page{}, err
	}
	page, limit := Page{Lines: []Line{}}, s.pageSize
	if newer {
		limit = newPageSize
	}
	for range maxPages {
		input := &cloudwatchlogs.GetLogEventsInput{
			LogGroupName: &stream.Group, LogStreamName: &stream.Name, Limit: &limit, StartFromHead: &newer,
		}
		if token != "" {
			input.NextToken = &token
		}
		out, err := client.GetLogEvents(ctx, input)
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			return Page{Lines: []Line{}, Missing: true}, nil
		}
		if err != nil && len(page.Lines) > 0 {
			return page, nil // the next call goes on from here, and meets the error again
		}
		if err != nil {
			return Page{}, err
		}
		page.add(out, newer)
		next := aws.ToString(out.NextBackwardToken)
		if newer {
			next = aws.ToString(out.NextForwardToken)
		}
		// At the end, AWS returns the token it was given.
		page.Complete = next == token || next == ""
		enough := newer && len(page.Lines) > 0 || len(page.Lines) >= int(limit)
		if token = next; page.Complete || enough {
			break
		}
	}
	return page, nil
}

// add extends the page. The token of the other direction stays the first one.
func (p *Page) add(out *cloudwatchlogs.GetLogEventsOutput, newer bool) {
	lines := newLines(out.Events)
	older, next := aws.ToString(out.NextBackwardToken), aws.ToString(out.NextForwardToken)
	if newer {
		p.Lines = append(p.Lines, lines...)
	} else {
		p.Lines = append(lines, p.Lines...)
	}
	if !newer || p.Older == "" {
		p.Older = older
	}
	if newer || p.Newer == "" {
		p.Newer = next
	}
}

func newLines(events []types.OutputLogEvent) []Line {
	lines := make([]Line, 0, len(events))
	for _, e := range events {
		lines = append(lines, Line{time.UnixMilli(aws.ToInt64(e.Timestamp)), aws.ToString(e.Message)})
	}
	return lines
}
