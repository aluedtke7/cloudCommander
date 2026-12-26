// cloudCommander is a desktop client for AWS resources.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/aluedtke7/cloudCommander/internal/locale"
	"github.com/aluedtke7/cloudCommander/internal/settings"
	"github.com/aluedtke7/cloudCommander/internal/windowstate"
)

//go:embed all:frontend/dist
var assets embed.FS

// settingsChangedEvent tells every window about new settings.
const settingsChangedEvent = "settings:changed"

func init() {
	application.RegisterEvent[settings.View](settingsChangedEvent)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	configDir = filepath.Join(configDir, "cloudCommander")

	windows := &Windows{}
	system := settings.System{Language: locale.System(), Style: settings.SystemStyle(runtime.GOOS)}
	preferences, err := settings.Open(filepath.Join(configDir, "settings.json"), system, windows.settingsChanged)
	if err != nil {
		log.Printf("settings start with defaults: %v", err)
	}
	session, err := windowstate.Open(filepath.Join(configDir, "windows.json"), func(err error) {
		log.Printf("save open windows: %v", err)
	})
	if err != nil {
		log.Printf("start with a new window: %v", err)
	}

	var icon []byte // none means the one built into the app, which is glass
	if chosen := preferences.Get().Settings.Icon; chosen != settings.IconGlass {
		icon = iconImage(chosen)
	}
	app := application.New(application.Options{
		Name:        "cloudCommander",
		Description: "Desktop client for AWS resources",
		Icon:        icon,
		Services: []application.Service{
			application.NewService(preferences),
			application.NewService(windows),
		},
		Assets:     application.AssetOptions{Handler: application.AssetFileServerFS(assets), Middleware: onlyOwnPages},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		OnShutdown: session.Flush,
	})
	windows.app, windows.settings, windows.session = app, preferences, session
	if err := addUpdates(app, windows, configDir); err != nil {
		return err
	}
	addStages(app, windows, configDir)
	setAppearance(preferences.Get().Settings.Theme)
	windows.icon = preferences.Get().Settings.Icon
	setBundleIcon(windows.icon, true)
	windows.openLast()
	windows.applyMenus()
	return app.Run()
}
