package main

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/aluedtke7/cloudCommander/internal/settings"
	"github.com/aluedtke7/cloudCommander/internal/update"
	"github.com/aluedtke7/cloudCommander/internal/windowstate"
)

const (
	settingsWindowName = "settings"
	updateWindowName   = "update"
)

// macWindow lets the page draw up to the window edge, with glass behind it.
var macWindow = application.MacWindow{
	Backdrop: application.MacBackdropLiquidGlass,
	TitleBar: application.MacTitleBarHiddenInset,
}

// Windows opens and updates the app's windows.
type Windows struct {
	app      *application.App
	settings *settings.Service
	tracker  *windowstate.Tracker
	updates  *update.Service
	main     *application.WebviewWindow
}

// openMain creates the main window, at its last position if the user wants that.
func (w *Windows) openMain() {
	options := application.WebviewWindowOptions{
		Name:               "main",
		Title:              "cloudCommander",
		URL:                "/",
		Width:              1280,
		Height:             820,
		MinWidth:           800,
		MinHeight:          500,
		UseApplicationMenu: true,
		Mac:                macWindow,
	}
	last := w.tracker.State()
	restore := w.settings.Get().Settings.RestoreWindow && last.Bounds.Width > 0
	if restore {
		// Avoids a visible jump, restoreMain sets the exact values.
		options.InitialPosition = application.WindowXY
		options.X, options.Y = last.Bounds.X, last.Bounds.Y
		options.Width, options.Height = last.Bounds.Width, last.Bounds.Height
	}
	w.main = w.app.Window.NewWithOptions(options)
	// Nothing could reopen the main window while another one keeps the app alive.
	w.main.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { w.app.Quit() })

	var once sync.Once
	w.main.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			if restore {
				w.restoreMain(last)
			} else {
				// Maximising keeps the normal bounds, so there must be some.
				w.track()
			}
			// Track only now, or the start itself would count as a change.
			for _, event := range []events.WindowEventType{
				events.Common.WindowDidMove, events.Common.WindowDidResize,
			} {
				w.main.OnWindowEvent(event, func(*application.WindowEvent) { w.track() })
			}
		})
	})
}

// restoreMain brings the running main window to the state it was closed in.
// The window options are not enough: Wails 3.2.0 creates macOS windows one
// point too small and drops the maximised state when it positions the window.
func (w *Windows) restoreMain(last windowstate.State) {
	if bounds := last.Bounds.Fit(w.screens()); windowstate.Rect(w.main.Bounds()) != bounds {
		w.main.SetSize(bounds.Width, bounds.Height)
		w.main.SetPosition(bounds.X, bounds.Y)
	}
	if last.Maximised {
		w.main.Maximise()
	}
}

func (w *Windows) screens() []windowstate.Rect {
	var rects []windowstate.Rect
	for _, screen := range w.app.Screen.GetAll() {
		rects = append(rects, windowstate.Rect(screen.WorkArea))
	}
	return rects
}

func (w *Windows) track() {
	if w.main.IsMinimised() || w.main.IsFullscreen() {
		return
	}
	// The bounds are empty once the window is closed.
	if bounds := windowstate.Rect(w.main.Bounds()); bounds.Width > 0 {
		w.tracker.Update(bounds, w.main.IsMaximised())
	}
}

// OpenSettings shows the settings window, or brings it to the front.
func (w *Windows) OpenSettings() {
	if window, ok := w.app.Window.GetByName(settingsWindowName); ok {
		window.Focus()
		return
	}
	window := w.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          settingsWindowName,
		Title:         w.text()["settings.title"],
		URL:           "/#settings",
		Width:         740,
		Height:        500,
		DisableResize: true,
		Mac:           macWindow,
	})
	window.SetMenu(nil)
}

// CloseSettings closes the settings window.
func (w *Windows) CloseSettings() {
	if window, ok := w.app.Window.GetByName(settingsWindowName); ok {
		window.Close()
	}
}

// openUpdate shows the update window, or brings it to the front.
func (w *Windows) openUpdate() {
	if window, ok := w.app.Window.GetByName(updateWindowName); ok {
		window.Focus()
		return
	}
	window := w.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      updateWindowName,
		Title:     w.text()["update.title"],
		URL:       "/#update",
		Width:     600,
		Height:    460,
		MinWidth:  480,
		MinHeight: 320,
		Mac:       macWindow,
	})
	window.SetMenu(nil)
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { w.updates.Dismiss() })
}

// CloseUpdate closes the update window.
func (w *Windows) CloseUpdate() {
	if window, ok := w.app.Window.GetByName(updateWindowName); ok {
		window.Close()
	}
}

// settingsChanged brings everything outside the web pages in line with view.
func (w *Windows) settingsChanged(view settings.View) {
	w.app.Event.Emit(settingsChangedEvent, view)
	w.app.SetIcon(iconImage(view.Settings.Icon))
	menu := w.applyMenu()
	if runtime.GOOS != "darwin" {
		w.main.SetMenu(menu)
	}
	if window, ok := w.app.Window.GetByName(settingsWindowName); ok {
		window.SetTitle(w.text()["settings.title"])
	}
	if window, ok := w.app.Window.GetByName(updateWindowName); ok {
		window.SetTitle(w.text()["update.title"])
	}
}

func (w *Windows) applyMenu() *application.Menu {
	menu := newMenu(w.text(), w.OpenSettings)
	w.app.Menu.Set(menu)
	return menu
}

func (w *Windows) text() messages {
	text, err := loadMessages(w.settings.Get().ActiveLanguage)
	if err != nil {
		w.app.Logger.Error("load translation", "error", err)
	}
	return text
}
