package logs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// streams has several fake streams by name.
type streams struct {
	api
	byName map[string]*fakeLogs
}

func (s streams) GetLogEvents(ctx context.Context, in *cloudwatchlogs.GetLogEventsInput, options ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error) {
	f := s.byName[*in.LogStreamName]
	if f == nil {
		return nil, &types.ResourceNotFoundException{}
	}
	if in.EndTime == nil {
		return nil, errors.New("no end")
	}
	return f.GetLogEvents(ctx, in, options...)
}

func sources(names ...string) (result []Source) {
	for _, name := range names {
		result = append(result, Source{Stream{Name: name}, name})
	}
	return result
}

func TestSave(t *testing.T) {
	// The fake begins at the end unless it gets a token, so the first page of a
	// whole stream must not be larger than its page of two.
	aws := streams{byName: map[string]*fakeLogs{"app": {lines: []string{"\x1b[31ma\x1b[0m\n", "b"}}, "sidecar": {lines: []string{"x"}}}}
	s := &Service{client: func(string, string) (api, error) { return aws, nil }}
	path := filepath.Join(t.TempDir(), "out.log")
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if n, err := s.Save(t.Context(), "dev", sources("app"), path); n != 2 || err != nil {
		t.Errorf("saved %d lines, %v", n, err)
	}
	if got, want := read(), "1970-01-01T00:00:00.000Z a\n1970-01-01T00:00:01.000Z b\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	if n, err := s.Save(t.Context(), "dev", sources("app", "gone", "sidecar"), path); n != 3 || err != nil {
		t.Errorf("saved %d lines, %v", n, err)
	}
	if got, want := read(), "1970-01-01T00:00:00.000Z [app] a\n1970-01-01T00:00:00.000Z [sidecar] x\n1970-01-01T00:00:01.000Z [app] b\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}

	aws.byName["app"].err = errors.New("AccessDenied")
	if _, err := s.Save(t.Context(), "dev", sources("app"), path); !errors.Is(err, aws.byName["app"].err) || !strings.Contains(read(), "[sidecar]") {
		t.Errorf("err = %v, the old file must stay", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Save(cancelled, "dev", sources("app"), path); err == nil {
		t.Error("no error")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a failed save left a file: %v", err)
	}
}

func TestSavedLogsArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such rights")
	}
	path := filepath.Join(t.TempDir(), "old.log")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(path, func(w io.Writer) error {
		_, err := io.WriteString(w, "new")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode %o, others can read the log", got)
	}
}
