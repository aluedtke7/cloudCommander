package main

import (
	"net/url"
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
	addStageWindowName = "addStage"
	updateWindowName   = "update"
)

// macWindow lets the page draw up to the window edge, with frosted glass behind
// it. The page only lets it through with the build tag private_mac_apis.
var macWindow = application.MacWindow{
	Backdrop:            application.MacBackdropTranslucent,
	TranslucentMaterial: application.NSVisualEffectMaterialSidebar,
	TitleBar:            application.MacTitleBarHiddenInset,
}

// windowColour returns the colour behind the page. On macOS it must be opaque,
// although the glass covers it: the GPU never comes to rest behind a window that
// is see-through, as it is by default and with Liquid Glass.
func windowColour() application.RGBA {
	if runtime.GOOS == "darwin" {
		return application.NewRGB(246, 247, 249)
	}
	return application.RGBA{}
}

// Windows opens and updates the app's windows.
type Windows struct {
	app      *application.App
	settings *settings.Service
	tracker  *windowstate.Tracker
	updates  *update.Service
	icon     settings.Icon // the one the app on disk has
	main     *application.WebviewWindow
	logs     logMenu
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
		BackgroundColour:   windowColour(),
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

// showStageEvent tells the open settings window to show a stage.
const showStageEvent = "settings:showStage"

func init() {
	application.RegisterEvent[string](showStageEvent)
}

// OpenSettings shows the settings window, or brings it to the front. It starts
// with the stage that has the given ID, if there is one.
func (w *Windows) OpenSettings(stageID string) {
	options := application.WebviewWindowOptions{
		Name:          settingsWindowName,
		Title:         w.text()["settings.title"],
		URL:           "/#settings/" + url.PathEscape(stageID),
		Width:         940,
		Height:        740,
		DisableResize: true,
	}
	if runtime.GOOS == "darwin" {
		// Apple's design guidelines ask for this in a settings window.
		options.MinimiseButtonState = application.ButtonDisabled
		options.MaximiseButtonState = application.ButtonDisabled
	}
	opened := w.openDialog(options)
	if opened == nil && stageID != "" {
		w.app.Event.Emit(showStageEvent, stageID)
	}
}

// CloseSettings closes the settings window.
func (w *Windows) CloseSettings() { w.closeDialog(settingsWindowName) }

// OpenAddStage shows the window that adds a stage, or brings it to the front.
func (w *Windows) OpenAddStage() {
	w.openDialog(application.WebviewWindowOptions{
		Name:          addStageWindowName,
		Title:         w.text()["addStage.title"],
		URL:           "/#addStage",
		Width:         800,
		Height:        620,
		DisableResize: true,
	})
}

// CloseAddStage closes the window that adds a stage.
func (w *Windows) CloseAddStage() { w.closeDialog(addStageWindowName) }

// ShowsLogs is told by the main window what it shows of logs, so that the menu
// offers the commands that apply.
func (w *Windows) ShowsLogs(state LogState) { w.logs.setState(state) }

// openUpdate shows the update window, or brings it to the front.
func (w *Windows) openUpdate() {
	opened := w.openDialog(application.WebviewWindowOptions{
		Name:      updateWindowName,
		Title:     w.text()["update.title"],
		URL:       "/#update",
		Width:     600,
		Height:    460,
		MinWidth:  480,
		MinHeight: 320,
	})
	if opened != nil {
		opened.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { w.updates.Dismiss() })
	}
}

// CloseUpdate closes the update window.
func (w *Windows) CloseUpdate() { w.closeDialog(updateWindowName) }

// openDialog opens a window next to the main one. If it is open already, it
// comes to the front and the result is nil.
func (w *Windows) openDialog(options application.WebviewWindowOptions) *application.WebviewWindow {
	if window, ok := w.app.Window.GetByName(options.Name); ok {
		window.Focus()
		return nil
	}
	options.BackgroundColour, options.Mac = windowColour(), macWindow
	window := w.app.Window.NewWithOptions(options)
	window.SetMenu(nil)
	return window
}

func (w *Windows) closeDialog(name string) {
	if window, ok := w.app.Window.GetByName(name); ok {
		window.Close()
	}
}

// settingsChanged brings everything outside the web pages in line with view.
func (w *Windows) settingsChanged(view settings.View) {
	w.app.Event.Emit(settingsChangedEvent, view)
	w.app.SetIcon(iconImage(view.Settings.Icon))
	if view.Settings.Icon != w.icon {
		w.icon = view.Settings.Icon
		setBundleIcon(w.icon, false)
	}
	setAppearance(view.Settings.Theme)
	menu := w.applyMenu()
	if runtime.GOOS != "darwin" {
		w.main.SetMenu(menu)
	}
	// The settings window sets its title itself.
	for name, title := range map[string]string{
		addStageWindowName: "addStage.title",
		updateWindowName:   "update.title",
	} {
		if window, ok := w.app.Window.GetByName(name); ok {
			window.SetTitle(w.text()[title])
		}
	}
}

func (w *Windows) applyMenu() *application.Menu {
	w.logs.send = func(command string) { w.app.Event.Emit(logCommandEvent, command) }
	w.logs.addContextMenus(w.text())
	menu := newMenu(w.text(), func() { w.OpenSettings("") }, &w.logs)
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
