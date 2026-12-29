package main

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"runtime"
	"slices"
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

// Windows opens and updates the app's windows. The main ones show stages, the
// others are dialogs.
type Windows struct {
	app      *application.App
	settings *settings.Service
	session  *windowstate.Session
	updates  *update.Service
	icon     settings.Icon // the one the app on disk has

	mu   sync.Mutex
	main map[string]*mainWindow // by name, which is the ID in the session
	used string                 // the main window the user has turned to last
	// started is true once the windows of the last session are open.
	started bool
	// menu is the one of macOS, which all windows share.
	menu commandMenu
}

// mainWindow is a window with stages.
type mainWindow struct {
	*application.WebviewWindow
	state ViewState
	menu  commandMenu // unused on macOS
	// discarded is true once the user has agreed to lose the frozen tabs.
	discarded bool
}

// openLast opens the windows of the last session, if the user wants that.
func (w *Windows) openLast() {
	last := windowsToOpen(w.session.Windows(), w.settings.Get().Settings.RestoreWindow)
	w.session.Clear()
	for i, next := range last {
		window := w.openMain(next)
		if i == len(last)-1 {
			// The windows appear in any order, but this one was used last.
			window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
				w.mu.Lock()
				defer w.mu.Unlock()
				if !w.started {
					w.started = true
					go window.Focus()
				}
			})
		}
	}
}

// windowsToOpen returns the windows for the start of the app. There is always
// one. The text size is kept even if the user does not want the windows back.
func windowsToOpen(last []windowstate.Window, restore bool) []windowstate.Window {
	switch {
	case len(last) == 0:
		return []windowstate.Window{{}}
	case !restore:
		return []windowstate.Window{{Zoom: last[len(last)-1].Zoom}}
	}
	return last
}

// openMain creates a main window. It gets the default size if last has none.
func (w *Windows) openMain(last windowstate.Window) *mainWindow {
	last = w.session.Add(last)
	options := application.WebviewWindowOptions{
		Name:             last.ID,
		Title:            "cloudCommander",
		URL:              "/#" + last.ID,
		Width:            1280,
		Height:           820,
		MinWidth:         800,
		MinHeight:        500,
		BackgroundColour: windowColour(),
		Mac:              macWindow,
		KeyBindings:      w.keyBindings(runtime.GOOS),
	}
	restore := last.Bounds.Width > 0
	if restore {
		// Avoids a visible jump, restore sets the exact values.
		options.InitialPosition = application.WindowXY
		options.X, options.Y = last.Bounds.X, last.Bounds.Y
		options.Width, options.Height = last.Bounds.Width, last.Bounds.Height
	}
	window := &mainWindow{WebviewWindow: w.app.Window.NewWithOptions(options)}
	w.mu.Lock()
	if w.main == nil {
		w.main = map[string]*mainWindow{}
	}
	w.main[last.ID] = window
	w.used = last.ID
	w.mu.Unlock()

	// Wails skips the hook when the app quits, which keeps the tabs.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if w.losesFrozenTabs(last.ID) {
			event.Cancel()
			go w.askToClose(window)
		}
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { w.closed(last.ID) })
	window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { w.turnedTo(window) })
	var once sync.Once
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			if level := savedZoom(last.Zoom); level != 1 {
				setZoom(window, level)
			}
			if restore {
				w.restore(window, last)
			} else {
				// Maximising keeps the normal bounds, so there must be some.
				w.track(window)
			}
			// Track only now, or the start itself would count as a change.
			for _, event := range []events.WindowEventType{
				events.Common.WindowDidMove, events.Common.WindowDidResize,
			} {
				window.OnWindowEvent(event, func(*application.WindowEvent) { w.track(window) })
			}
		})
	})
	return window
}

// keyBindings returns the keys of a main window that its menu cannot have.
func (w *Windows) keyBindings(goos string) map[string]func(application.Window) {
	if goos == "darwin" {
		// macOS takes these keys for itself before the menu sees them.
		return map[string]func(application.Window){
			"ctrl+tab":       func(application.Window) { w.send(nextTab) },
			"ctrl+shift+tab": func(application.Window) { w.send(previousTab) },
		}
	}
	// The menu item has Ctrl+Q already. Many Linux desktops take Alt+F4 for
	// themselves and close the window instead.
	return map[string]func(application.Window){
		"alt+f4": func(application.Window) { w.app.Quit() },
	}
}

// losesFrozenTabs reports whether closing a window would discard frozen tabs
// without the user's consent. The last window opens again with its tabs.
func (w *Windows) losesFrozenTabs(id string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	window := w.main[id]
	return window != nil && !window.discarded && window.state.FrozenTabs > 0 && len(w.main) > 1
}

// askToClose closes a window with frozen tabs if the user agrees.
func (w *Windows) askToClose(window *mainWindow) {
	text := w.text()
	dialog := w.app.Dialog.Question().AttachToWindow(window).SetTitle(text["closeFrozen.title"]).SetMessage(text["closeFrozen.note"])
	dialog.AddButton(text["menu.closeWindow"]).OnClick(func() {
		w.mu.Lock()
		window.discarded = true
		w.mu.Unlock()
		go window.Close()
	})
	cancel := dialog.AddButton(text["button.cancel"]).SetAsCancel()
	// Return must not discard anything. On macOS it does nothing then, and a
	// default button would no longer react to Escape.
	if runtime.GOOS != "darwin" {
		cancel.SetAsDefault()
	}
	dialog.Show()
}

// closed forgets a window. The last one ends the app, and opens again with it.
func (w *Windows) closed(id string) {
	w.mu.Lock()
	delete(w.main, id)
	last := len(w.main) == 0
	w.mu.Unlock()
	if last {
		// Nothing could open a main window while a dialog keeps the app alive.
		w.app.Quit()
		return
	}
	w.session.Remove(id)
}

// turnedTo makes the commands of the menu apply to window.
func (w *Windows) turnedTo(window *mainWindow) {
	// Wails may deliver the news of two windows in the wrong order.
	if !window.IsFocused() {
		return
	}
	w.mu.Lock()
	w.used = window.Name()
	state := window.state
	w.mu.Unlock()
	w.session.Used(window.Name())
	w.menuOf(window).show(state)
}

// restore brings a running window to the state it was closed in. The window
// options are not enough: Wails 3.2.0 creates macOS windows one point too small
// and drops the maximised state when it positions the window.
func (w *Windows) restore(window *mainWindow, last windowstate.Window) {
	if bounds := last.Bounds.Fit(w.screens()); windowstate.Rect(window.Bounds()) != bounds {
		window.SetSize(bounds.Width, bounds.Height)
		window.SetPosition(bounds.X, bounds.Y)
	}
	if last.Maximised {
		window.Maximise()
	}
}

func (w *Windows) screens() []windowstate.Rect {
	var rects []windowstate.Rect
	for _, screen := range w.app.Screen.GetAll() {
		rects = append(rects, windowstate.Rect(screen.WorkArea))
	}
	return rects
}

func (w *Windows) track(window *mainWindow) {
	if window.IsMinimised() || window.IsFullscreen() {
		return
	}
	// The bounds are empty once the window is closed.
	if bounds := windowstate.Rect(window.Bounds()); bounds.Width > 0 {
		w.session.Place(window.Name(), bounds, window.IsMaximised())
	}
}

// Tabs returns what the main window with the given ID has shown last, as its
// page has saved it. It is empty for a new window.
func (w *Windows) Tabs(id string) string { return string(w.session.Window(id).Tabs) }

// SaveTabs keeps what a main window shows, which is JSON.
func (w *Windows) SaveTabs(id, tabs string) error {
	if !json.Valid([]byte(tabs)) {
		return errors.New("the tabs are no JSON")
	}
	w.session.SetTabs(id, json.RawMessage(tabs))
	return nil
}

// OpenWindow opens another main window with the given tabs, or a new one if
// they are empty. It appears a little below the one used last, with the same
// text size.
func (w *Windows) OpenWindow(tabs string) error {
	if tabs != "" && !json.Valid([]byte(tabs)) {
		return errors.New("the tabs are no JSON")
	}
	const offset = 28
	w.mu.Lock()
	used := w.session.Window(w.used)
	w.mu.Unlock()
	next := windowstate.Window{Bounds: used.Bounds, Zoom: used.Zoom, Tabs: json.RawMessage(tabs)}
	next.Bounds.X += offset
	next.Bounds.Y += offset
	window := w.openMain(next)
	if runtime.GOOS != "darwin" {
		w.addMenu(window)
	}
	return nil
}

// Shows is told by the page of a main window what it shows, so that the menu
// offers the commands that apply.
func (w *Windows) Shows(id string, state ViewState) {
	w.mu.Lock()
	window := w.main[id]
	if window == nil { // closed already
		w.mu.Unlock()
		return
	}
	window.state = state
	used := w.used == id
	w.mu.Unlock()
	if used || runtime.GOOS != "darwin" {
		w.menuOf(window).show(state)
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
	w.applyMenus()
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

// menuOf returns the menu with the commands for a window.
func (w *Windows) menuOf(window *mainWindow) *commandMenu {
	if runtime.GOOS == "darwin" {
		return &w.menu
	}
	return &window.menu
}

// applyMenus creates all menus in the current language.
func (w *Windows) applyMenus() {
	addContextMenus(w.text(), w.send)
	if runtime.GOOS == "darwin" {
		w.menu.send = w.send
		w.app.Menu.Set(newMenu(w.text(), &w.menu))
		return
	}
	w.mu.Lock()
	windows := slices.Collect(maps.Values(w.main))
	w.mu.Unlock()
	for _, window := range windows {
		w.addMenu(window)
	}
}

// addMenu gives a window a menu of its own, as its commands may differ from
// those of other windows.
func (w *Windows) addMenu(window *mainWindow) {
	window.menu.send = w.send
	window.SetMenu(newMenu(w.text(), &window.menu))
}

// send carries out a command of a menu, or passes it on to the main window that
// is in front.
func (w *Windows) send(command string) {
	current := w.app.Window.Current()
	w.mu.Lock()
	window := w.main[w.used]
	if current != nil {
		window = w.main[current.Name()] // nil for a dialog
	}
	w.mu.Unlock()
	switch {
	case command == newWindow:
		if err := w.OpenWindow(""); err != nil {
			w.app.Logger.Error("open a window", "error", err)
		}
	case command == openSettings:
		w.OpenSettings("")
	case command == actualSize || command == zoomIn || command == zoomOut:
		if current != nil {
			// The session ignores dialogs, which begin with the actual size again.
			zoom(current, command, func(level float64) { w.session.SetZoom(current.Name(), level) })
		}
	case command == closeWindow || command == closeTab && window == nil:
		if current != nil {
			current.Close()
		}
	case window != nil:
		// Events that the app emits would reach all windows.
		window.DispatchWailsEvent(&application.CustomEvent{Name: commandEvent, Data: command})
	}
}

func (w *Windows) text() messages {
	text, err := loadMessages(w.settings.Get().ActiveLanguage)
	if err != nil {
		w.app.Logger.Error("load translation", "error", err)
	}
	return text
}
