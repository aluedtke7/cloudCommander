package main

import (
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/aluedtke7/cloudCommander/internal/secret"
	"github.com/aluedtke7/cloudCommander/internal/signin"
	"github.com/aluedtke7/cloudCommander/internal/stage"
)

// stagesChangedEvent tells every window about new stages and sign-in states.
const stagesChangedEvent = "stages:changed"

// keychainEntry names the app's entry in the keychain. A variable, so that a
// test build does not touch the real one.
var keychainEntry = "cloudCommander"

func init() {
	application.RegisterEvent[[]signin.View](stagesChangedEvent)
}

// addStages registers the stages and their sign-ins with app. The first check
// follows once the app has started.
func addStages(app *application.App, windows *Windows, configDir string) {
	stages, err := stage.Open(filepath.Join(configDir, "stages.json"))
	if err != nil {
		app.Logger.Error("start without stages", "error", err)
	}
	service := signin.New(signin.Options{
		Stages:      stages,
		Secrets:     secret.NewVault(secret.Keychain{Service: keychainEntry}),
		OpenBrowser: app.Browser.OpenURL,
		Page: func(success bool) (title, text string) {
			messages := windows.text()
			if success {
				return messages["signin.page.done"], messages["signin.page.close"]
			}
			return messages["signin.page.failed"], messages["signin.page.retry"]
		},
		Changed: func(views []signin.View) { app.Event.Emit(stagesChangedEvent, views) },
		Log:     app.Logger,
	})
	app.RegisterService(application.NewService(service))
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go service.Run(app.Context(), windows.settings.Get().Settings.RenewSignIns)
	})
}
