package main

import (
	_ "embed"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"

	"github.com/aluedtke7/cloudCommander/internal/update"
)

var (
	// The release workflow writes the version of the tag into this file.
	//go:embed build/version.txt
	version string

	// The release workflow signs with the private key that belongs to this one.
	// Without a key, the updater refuses to install anything.
	//go:embed build/updater.pub
	updateKey []byte
)

// Variables, so that a test build can point them to a local server.
var (
	manifestURL = "https://github.com/aluedtke7/cloudCommander/releases/latest/download/manifest.json"
	releasesURL = "https://api.github.com/repos/aluedtke7/cloudCommander/releases"
)

// addUpdates registers the update service with app. The first check follows
// once the app has started.
func addUpdates(app *application.App, windows *Windows, configDir string) error {
	current := strings.TrimSpace(version)
	// The provider's own client would stop every download after 30 seconds.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 30 * time.Second
	provider, err := endpoint.New(endpoint.Config{
		URL:        manifestURL,
		HTTPClient: &http.Client{Transport: transport},
	})
	if err != nil {
		return err
	}
	if err := app.Updater.Init(updater.Config{
		CurrentVersion: current,
		Providers:      []updater.Provider{provider},
		PublicKey:      updateKey,
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}
	windows.updates = update.New(update.Options{
		Current:   current,
		Updater:   app.Updater,
		Notes:     update.History{URL: releasesURL}.Between,
		Path:      filepath.Join(configDir, "update.json"),
		Automatic: func() bool { return windows.settings.Get().Settings.CheckForUpdates },
		Open:      windows.openUpdate,
		Log:       app.Logger,
	})
	app.RegisterService(application.NewService(windows.updates))
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go windows.updates.Run(app.Context())
	})
	return nil
}
