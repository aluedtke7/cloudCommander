package logs

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// terminalCodes set colours. The app does not show them either.
var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// Source is a log stream with the name that tells its lines apart from others.
type Source struct {
	Stream Stream `json:"stream"`
	Label  string `json:"label"`
}

// Save writes everything the streams have so far into a file, in the order of
// time, and returns the number of lines. The file only changes if all of it could
// be read.
func (s *Service) Save(ctx context.Context, stageID string, sources []Source, path string) (int, error) {
	now := time.Now()
	readers := make([]*reader, len(sources))
	for i, source := range sources {
		client, err := s.client(stageID, source.Stream.Region)
		if err != nil {
			return 0, err
		}
		readers[i] = &reader{client: client, stream: source.Stream, until: now}
		if len(sources) > 1 {
			readers[i].label = "[" + source.Label + "] "
		}
	}
	count := 0
	err := replaceFile(path, func(w io.Writer) error {
		var err error
		count, err = s.merge(ctx, w, readers)
		return err
	})
	return count, err
}

// merge writes the lines of all readers, always the oldest one next.
func (s *Service) merge(ctx context.Context, w io.Writer, readers []*reader) (int, error) {
	for count := 0; ; count++ {
		var oldest *reader
		for _, r := range readers {
			if err := r.fill(ctx); err != nil {
				return 0, err
			}
			if len(r.lines) > 0 && (oldest == nil || r.lines[0].Time.Before(oldest.lines[0].Time)) {
				oldest = r
			}
		}
		if oldest == nil {
			return count, nil
		}
		line := oldest.lines[0]
		oldest.lines = oldest.lines[1:]
		message := strings.TrimRight(terminalCodes.ReplaceAllString(line.Message, ""), "\r\n")
		if _, err := fmt.Fprintf(w, "%s %s%s\n", line.Time.UTC().Format("2006-01-02T15:04:05.000Z"), oldest.label, message); err != nil {
			return 0, err
		}
		if s.saving != nil && (count+1)%newPageSize == 0 {
			s.saving(count + 1)
		}
	}
}

// reader goes through a stream from its beginning.
type reader struct {
	client api
	stream Stream
	label  string
	// until keeps the end of a stream from moving on while it is read.
	until time.Time
	token string
	lines []Line
	done  bool
}

// fill reads the next page once all lines are used up.
func (r *reader) fill(ctx context.Context) error {
	for len(r.lines) == 0 && !r.done {
		input := &cloudwatchlogs.GetLogEventsInput{
			LogGroupName: &r.stream.Group, LogStreamName: &r.stream.Name, StartFromHead: aws.Bool(true),
			Limit: aws.Int32(newPageSize), EndTime: aws.Int64(r.until.UnixMilli()),
		}
		if r.token != "" {
			input.NextToken = &r.token
		}
		out, err := r.client.GetLogEvents(ctx, input)
		var missing *types.ResourceNotFoundException
		if errors.As(err, &missing) {
			r.done = true
			return nil
		}
		if err != nil {
			return err
		}
		r.lines = newLines(out.Events)
		next := aws.ToString(out.NextForwardToken)
		r.done = next == r.token || next == ""
		r.token = next
	}
	return nil
}

// replaceFile lets write fill a temporary file, and then copies it to path. The
// temporary one is elsewhere, because macOS only gives access to the file the
// user has chosen, not to its folder.
func replaceFile(path string, write func(io.Writer) error) (err error) {
	tmp, err := os.CreateTemp("", "cloudCommander-*.log")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, tmp.Close(), os.Remove(tmp.Name())) }()
	buffered := bufio.NewWriter(tmp)
	if err := write(buffered); err != nil {
		return err
	}
	if err := buffered.Flush(); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	// Logs may contain anything, so only the user may read them.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// A file that was there keeps its rights otherwise. Some drives have none to change.
	_ = file.Chmod(0o600)
	_, err = io.Copy(file, tmp)
	return errors.Join(err, file.Close())
}
