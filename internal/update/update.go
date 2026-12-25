// Package update looks for new versions of the app and installs them once the
// user agrees.
package update

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/releasenotes"
)

// Development is the version of builds that are not a release. They do not look
// for updates, every release would be newer.
const Development = "0.0.0"

const (
	interval     = 6 * time.Hour
	checkTimeout = 30 * time.Second
)

// Updater finds, downloads and installs a release. *updater.Updater from Wails
// implements it.
type Updater interface {
	Check(ctx context.Context) (*updater.Release, error)
	DownloadAndInstall(ctx context.Context) error
	Restart(ctx context.Context) error
}

// Offer describes an available version to the user.
type Offer struct {
	Version string `json:"version"`
	Current string `json:"current"`
	// Size is the download size in bytes, 0 if unknown.
	Size     int64                  `json:"size"`
	Sections []releasenotes.Section `json:"sections"`
	// Replaceable is false if the app cannot replace itself where it is.
	Replaceable bool `json:"replaceable"`
}

// Options configure a Service.
type Options struct {
	Current string
	Updater Updater
	// Notes returns the changes after version from up to version to.
	Notes func(ctx context.Context, from, to string) (releasenotes.Notes, error)
	// Path is the file that keeps the skipped version.
	Path string
	// Automatic reports whether the user wants regular checks.
	Automatic func() bool
	// Open shows the update window, or brings it to the front.
	Open func()
	Log  *slog.Logger
}

// Service gives the frontend access to updates.
type Service struct {
	Options
	replaceable func() bool

	checking sync.Mutex // one check at a time

	mu      sync.Mutex // guards the fields below
	offer   *Offer     // set while the update window is open
	skipped string     // never offer this version by itself again
	later   string     // do not offer this version again before the next start
	cancel  context.CancelFunc
}

type state struct {
	SkippedVersion string `json:"skippedVersion"`
}

// New returns a service that has not checked for updates yet.
func New(o Options) *Service {
	var s state
	if err := jsonfile.Read(o.Path, &s); err != nil {
		o.Log.Error("read skipped version", "error", err)
	}
	return &Service{Options: o, replaceable: replaceable, skipped: s.SkippedVersion}
}

// Run checks now and then every six hours, until ctx ends.
//
//wails:ignore
func (s *Service) Run(ctx context.Context) {
	if s.Current == Development {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if s.Automatic() {
			if _, err := s.check(ctx, false); err != nil {
				s.Log.Warn("check for updates", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Version returns the version of the running app.
func (s *Service) Version() string { return s.Current }

// Check looks for a new version because the user asked for it. It shows any
// version it finds, even a skipped one, and reports whether there is one.
func (s *Service) Check(ctx context.Context) (bool, error) { return s.check(ctx, true) }

func (s *Service) check(ctx context.Context, asked bool) (bool, error) {
	s.checking.Lock()
	defer s.checking.Unlock()
	if s.Offer() != nil {
		if asked {
			s.Open()
		}
		return true, nil
	}
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	release, err := s.Updater.Check(checkCtx)
	if err != nil || release == nil {
		return false, err
	}
	s.mu.Lock()
	quiet := !asked && (release.Version == s.skipped || release.Version == s.later)
	s.mu.Unlock()
	if quiet {
		return true, nil
	}
	notes, err := s.Notes(ctx, s.Current, release.Version)
	if err != nil {
		s.Log.Warn("read the notes of all versions, showing only the latest", "error", err)
		notes = releasenotes.Parse(release.Notes)
	}
	s.mu.Lock()
	s.offer = &Offer{
		Version:     release.Version,
		Current:     s.Current,
		Size:        release.Artifact.Size,
		Sections:    notes.Sections(),
		Replaceable: s.replaceable(),
	}
	s.mu.Unlock()
	s.Open()
	return true, nil
}

// Offer returns the version the update window is about, or nil.
func (s *Service) Offer() *Offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.offer
}

// Install downloads the offered version and restarts the app with it. It
// returns early if the update window closes.
func (s *Service) Install(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.offer == nil {
		s.mu.Unlock()
		return errors.New("no update to install")
	}
	s.cancel = cancel
	s.mu.Unlock()

	if err := s.Updater.DownloadAndInstall(ctx); err != nil {
		return err
	}
	// Closing the window at the last moment must not restart the app.
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Updater.Restart(ctx)
}

// Skip makes regular checks ignore the offered version for good.
func (s *Service) Skip() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.offer == nil {
		return nil
	}
	if err := jsonfile.Write(s.Path, state{SkippedVersion: s.offer.Version}); err != nil {
		return err
	}
	s.skipped = s.offer.Version
	return nil
}

// Dismiss ends the offer because the update window closes. It stops a running
// download.
//
//wails:ignore
func (s *Service) Dismiss() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.offer == nil {
		return
	}
	s.later = s.offer.Version
	s.offer = nil
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
