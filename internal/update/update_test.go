package update

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/aluedtke7/cloudCommander/internal/releasenotes"
)

type fakeUpdater struct {
	version   string // the latest release, empty if there is none
	err       error
	download  func(ctx context.Context) error
	hangs     bool // the server accepts the connection but never answers
	checks    int
	restarted bool
}

func (f *fakeUpdater) Check(ctx context.Context) (*updater.Release, error) {
	f.checks++
	if f.hangs {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.err != nil || f.version == "" {
		return nil, f.err
	}
	return &updater.Release{
		Version:  f.version,
		Notes:    "## Fixed\n\n- From the manifest\n",
		Artifact: updater.Artifact{Size: 42},
	}, nil
}

func (f *fakeUpdater) DownloadAndInstall(ctx context.Context) error {
	if f.download != nil {
		return f.download(ctx)
	}
	return nil
}

func (f *fakeUpdater) Restart(context.Context) error {
	f.restarted = true
	return nil
}

type fixture struct {
	*Service
	updater   *fakeUpdater
	opened    int
	automatic atomic.Bool
	notesErr  error
}

func newFixture(t *testing.T, path string) *fixture {
	t.Helper()
	f := &fixture{updater: &fakeUpdater{version: "1.1.0"}}
	f.automatic.Store(true)
	f.Service = New(Options{
		Current: "1.0.0",
		Updater: f.updater,
		Notes: func(_ context.Context, from, to string) (releasenotes.Notes, error) {
			return releasenotes.Notes{releasenotes.New: {from + " to " + to}}, f.notesErr
		},
		Path:      path,
		Automatic: f.automatic.Load,
		Open:      func() { f.opened++ },
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	f.replaceable = func() bool { return true }
	return f
}

func statePath(t *testing.T) string { return filepath.Join(t.TempDir(), "update.json") }

func (f *fixture) mustCheck(t *testing.T, asked bool) {
	t.Helper()
	if found, err := f.check(t.Context(), asked); !found || err != nil {
		t.Fatalf("check = %v, %v, want an update", found, err)
	}
}

func TestCheckOffersUpdate(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.mustCheck(t, false)
	want := &Offer{
		Version: "1.1.0", Current: "1.0.0", Size: 42, Replaceable: true,
		Sections: []releasenotes.Section{{Category: releasenotes.New, Changes: []string{"1.0.0 to 1.1.0"}}},
	}
	if got := f.Offer(); !reflect.DeepEqual(got, want) {
		t.Errorf("Offer = %+v, want %+v", got, want)
	}
	if f.opened != 1 {
		t.Errorf("window opened %d times, want 1", f.opened)
	}
}

func TestCheckFallsBackToNotesOfManifest(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.notesErr = errors.New("rate limit")
	f.mustCheck(t, false)
	want := []releasenotes.Section{{Category: releasenotes.Fixed, Changes: []string{"From the manifest"}}}
	if got := f.Offer().Sections; !reflect.DeepEqual(got, want) {
		t.Errorf("Sections = %+v, want %+v", got, want)
	}
}

func TestCheckWithoutUpdate(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.updater.version = ""
	if found, err := f.Check(t.Context()); found || err != nil {
		t.Errorf("Check = %v, %v, want nothing", found, err)
	}
	f.updater.err = errors.New("offline")
	if _, err := f.Check(t.Context()); err == nil {
		t.Error("Check returned no error")
	}
	if f.opened != 0 || f.Offer() != nil {
		t.Error("offered an update that does not exist")
	}
}

func TestLaterIsQuietUntilNewerVersion(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.mustCheck(t, false)
	f.Dismiss()
	f.mustCheck(t, false)
	if f.opened != 1 {
		t.Errorf("window opened %d times after Later, want 1", f.opened)
	}
	f.mustCheck(t, true)
	if f.opened != 2 {
		t.Error("asking for updates did not show the version again")
	}
	f.Dismiss()
	f.updater.version = "1.2.0"
	f.mustCheck(t, false)
	if f.opened != 3 {
		t.Error("newer version was not offered")
	}
}

func TestSkipSurvivesRestart(t *testing.T) {
	path := statePath(t)
	f := newFixture(t, path)
	f.mustCheck(t, false)
	if err := f.Skip(); err != nil {
		t.Fatal(err)
	}
	f.Dismiss()

	f = newFixture(t, path)
	f.mustCheck(t, false)
	if f.opened != 0 {
		t.Error("skipped version was offered after a restart")
	}
	f.mustCheck(t, true)
	if f.opened != 1 {
		t.Error("asking for updates did not show the skipped version")
	}
}

func TestInstallRestarts(t *testing.T) {
	f := newFixture(t, statePath(t))
	if err := f.Install(t.Context()); err == nil {
		t.Error("Install without an offer returned no error")
	}
	f.mustCheck(t, false)
	f.updater.download = func(context.Context) error { return errors.New("bad signature") }
	if err := f.Install(t.Context()); err == nil || f.updater.restarted {
		t.Errorf("failed download: err = %v, restarted = %v", err, f.updater.restarted)
	}
	f.updater.download = nil
	if err := f.Install(t.Context()); err != nil || !f.updater.restarted {
		t.Errorf("Install: err = %v, restarted = %v", err, f.updater.restarted)
	}
}

func TestClosingWindowStopsInstall(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.mustCheck(t, false)
	f.updater.download = func(context.Context) error {
		f.Dismiss()
		return nil // finished just before the window closed
	}
	if err := f.Install(t.Context()); !errors.Is(err, context.Canceled) || f.updater.restarted {
		t.Errorf("err = %v, restarted = %v, want a cancelled install", err, f.updater.restarted)
	}
}

func TestRunChecksEverySixHours(t *testing.T) {
	path := statePath(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, path)
		f.updater.version = ""
		ctx, cancel := context.WithCancel(t.Context())
		go f.Run(ctx)
		time.Sleep(12*time.Hour + time.Minute)
		synctest.Wait()
		if f.updater.checks != 3 {
			t.Errorf("%d checks in 12 hours, want 3", f.updater.checks)
		}
		f.automatic.Store(false)
		time.Sleep(12 * time.Hour)
		synctest.Wait()
		if f.updater.checks != 3 {
			t.Error("checked although the user turned it off")
		}
		cancel()
	})
}

func TestCheckGivesUp(t *testing.T) {
	path := statePath(t)
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, path)
		f.updater.hangs = true
		if _, err := f.Check(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want a timeout", err)
		}
	})
}

func TestDevelopmentBuildDoesNotCheck(t *testing.T) {
	f := newFixture(t, statePath(t))
	f.Current = Development
	f.Run(t.Context())
	if f.updater.checks != 0 {
		t.Error("development build looked for updates")
	}
}

func TestHistoryBetween(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[
			{"tag_name": "v1.9.0", "body": "## New\n- nine"},
			{"tag_name": "v1.10.0", "body": "## New\n- ten"},
			{"tag_name": "v1.11.0", "body": "## New\n- too new"},
			{"tag_name": "v1.8.0", "body": "## New\n- installed"},
			{"tag_name": "v1.9.5", "body": "## New\n- draft", "draft": true},
			{"tag_name": "v1.9.6", "body": "## New\n- beta", "prerelease": true},
			{"tag_name": "nightly", "body": "## New\n- no version"}
		]`)
	}))
	defer server.Close()
	got, err := History{URL: server.URL}.Between(t.Context(), "1.8.0", "1.10.0")
	if want := (releasenotes.Notes{releasenotes.New: {"ten", "nine"}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Between = %+v, %v, want %+v", got, err, want)
	}
}

func TestHistoryReportsErrors(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"rate limit": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		"no JSON":    func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") },
	} {
		server := httptest.NewServer(handler)
		if _, err := (History{URL: server.URL}).Between(t.Context(), "1.0.0", "1.1.0"); err == nil {
			t.Errorf("%s: no error", name)
		}
		server.Close()
	}
}

func TestInstallDir(t *testing.T) {
	path := filepath.FromSlash
	for _, test := range []struct{ exe, appImage, mount, want string }{
		{exe: "/opt/app/cloudCommander", want: "/opt/app"},
		{exe: "/Applications/cloudCommander.app/Contents/MacOS/cloudCommander", want: "/Applications"},
		{exe: "/tmp/.mount_x/usr/bin/cloudCommander", appImage: "/home/me/cc.AppImage", mount: "/tmp/.mount_x", want: "/home/me"},
		{exe: "/opt/app/cloudCommander", appImage: "/home/me/other.AppImage", mount: "/tmp/.mount_y", want: "/opt/app"},
	} {
		if got := installDir(path(test.exe), path(test.appImage), path(test.mount)); got != path(test.want) {
			t.Errorf("installDir(%q) = %q, want %q", test.exe, got, test.want)
		}
	}
}

func TestReplaceable(t *testing.T) {
	if !replaceable() {
		t.Error("the test binary's folder is not writable")
	}
}
