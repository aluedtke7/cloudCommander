package main

import (
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// newMenu builds the application menu. macOS shows it at the top of the screen,
// Windows and Linux in the main window.
func newMenu(text messages, openSettings func(), logs *logMenu) *application.Menu {
	menu := application.NewMenu()
	add := func(parent *application.Menu, role application.Role, key string) {
		parent.AddRole(role)
		parent.FindByRole(role).SetLabel(text[key])
	}
	addSettings := func(parent *application.Menu) {
		parent.Add(text["menu.settings"]).
			SetAccelerator("CmdOrCtrl+,").
			OnClick(func(*application.Context) { openSettings() })
	}

	if runtime.GOOS == "darwin" {
		app := menu.AddSubmenu("cloudCommander")
		add(app, application.About, "menu.about")
		app.AddSeparator()
		addSettings(app)
		app.AddSeparator()
		add(app, application.ServicesMenu, "menu.services")
		app.AddSeparator()
		add(app, application.Hide, "menu.hide")
		add(app, application.HideOthers, "menu.hideOthers")
		add(app, application.UnHide, "menu.showAll")
		app.AddSeparator()
		add(app, application.Quit, "menu.quit")
	}

	file := menu.AddSubmenu(text["menu.file"])
	if runtime.GOOS == "darwin" {
		add(file, application.CloseWindow, "menu.closeWindow")
	} else {
		addSettings(file)
		file.AddSeparator()
		add(file, application.Quit, "menu.quit")
	}

	edit := menu.AddSubmenu(text["menu.edit"])
	add(edit, application.Undo, "menu.undo")
	add(edit, application.Redo, "menu.redo")
	edit.AddSeparator()
	add(edit, application.Cut, "menu.cut")
	add(edit, application.Copy, "menu.copy")
	add(edit, application.Paste, "menu.paste")
	add(edit, application.SelectAll, "menu.selectAll")

	view := menu.AddSubmenu(text["menu.view"])
	add(view, application.ResetZoom, "menu.actualSize")
	add(view, application.ZoomIn, "menu.zoomIn")
	add(view, application.ZoomOut, "menu.zoomOut")
	view.AddSeparator()
	add(view, application.ToggleFullscreen, "menu.fullscreen")

	logs.addTo(menu, text)

	window := menu.AddSubmenu(text["menu.window"])
	add(window, application.Minimise, "menu.minimise")
	add(window, application.Zoom, "menu.zoom")
	return menu
}

// logCommandEvent tells the main window what to do with the logs it shows.
const logCommandEvent = "logs:command"

// The commands are also known to logs/menu.ts.
const (
	logNext     = "next" // error or warning
	logPrevious = "previous"
	logShowJSON = "json"
	logCopy     = "copy"
	logSave     = "save"
)

func init() {
	application.RegisterEvent[string](logCommandEvent)
}

// LogState is what the main window shows of logs.
type LogState struct {
	Shown bool `json:"shown"`
	// JSON is true if the marked entry has some.
	JSON bool `json:"json"`
}

// logMenu has the commands for logs. They are disabled while they do not apply.
type logMenu struct {
	send func(command string)

	mu    sync.Mutex
	state LogState
	items map[string]*application.MenuItem
}

func (l *logMenu) addTo(menu *application.Menu, text messages) {
	// macOS and most other apps use this for the next and previous match. Other
	// systems have no such standard, but editors use F8 for problems.
	next, previous := "CmdOrCtrl+G", "CmdOrCtrl+Shift+G"
	if runtime.GOOS != "darwin" {
		next, previous = "F8", "Shift+F8"
	}
	logs := menu.AddSubmenu(text["menu.logs"])
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = map[string]*application.MenuItem{}
	add := func(key, command, accelerator string) {
		item := l.add(logs, text[key], command).SetEnabled(l.state.allows(command))
		if accelerator != "" {
			item.SetAccelerator(accelerator)
		}
		l.items[command] = item
	}
	add("menu.nextProblem", logNext, next)
	add("menu.previousProblem", logPrevious, previous)
	logs.AddSeparator()
	add("menu.showJSON", logShowJSON, "")
	logs.AddSeparator()
	add("menu.saveLog", logSave, "CmdOrCtrl+S")
}

func (l *logMenu) add(menu *application.Menu, label, command string) *application.MenuItem {
	return menu.Add(label).OnClick(func(*application.Context) { l.send(command) })
}

// addContextMenus registers the menus for an entry of a log. Apple's guidelines
// want items that do not apply to be hidden, so there is one for entries with
// JSON and one for others. LogView.svelte names them.
func (l *logMenu) addContextMenus(text messages) {
	plain := application.NewContextMenu("log-entry")
	l.add(plain.Menu, text["menu.copy"], logCopy)
	plain.Update()

	withJSON := application.NewContextMenu("log-entry-json")
	l.add(withJSON.Menu, text["menu.showJSON"], logShowJSON)
	withJSON.AddSeparator()
	l.add(withJSON.Menu, text["menu.copy"], logCopy)
	withJSON.Update()
}

func (s LogState) allows(command string) bool {
	return s.Shown && (command != logShowJSON || s.JSON)
}

func (l *logMenu) setState(state LogState) {
	l.mu.Lock()
	l.state = state
	items := l.items
	l.mu.Unlock()
	// This may wait for the main thread, which may wait for the lock.
	for command, item := range items {
		item.SetEnabled(state.allows(command))
	}
}
