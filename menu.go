package main

import (
	"maps"
	"runtime"
	"slices"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// commandEvent tells the page of a main window what the user has chosen in a
// menu.
const commandEvent = "window:command"

// Commands of the menus. The pages know those that Go does not carry out, see
// workspace.svelte.ts and logs/menu.svelte.ts.
const (
	openSettings = "settings"
	newWindow    = "newWindow"
	closeWindow  = "closeWindow"
	actualSize   = "actualSize"
	zoomIn       = "zoomIn"
	zoomOut      = "zoomOut"

	newTab      = "newTab"
	closeTab    = "closeTab"
	previousTab = "previousTab"
	nextTab     = "nextTab"
	detachTab   = "detachTab"
	showTabs    = "showTabs"
	renameTab   = "renameTab"
	freezeTab   = "freezeTab"
	search      = "search"
	goBack      = "back"
	goForward   = "forward"
	splitRight  = "splitRight"
	splitDown   = "splitDown"
	closeView   = "closeView"
	sidebar     = "sidebar"

	// These are about the tab whose context menu is open.
	closeThisTab   = "closeThisTab"
	closeOtherTabs = "closeOtherTabs"
	detachThisTab  = "detachThisTab"
	renameThisTab  = "renameThisTab"
	freezeThisTab  = "freezeThisTab"

	// These are about the entry whose context menu is open.
	openRight       = "openRight"
	openBelow       = "openBelow"
	openInTab       = "openInTab"
	openInWindow    = "openInWindow"
	toggleFavourite = "toggleFavourite"
	showContent     = "showContent"
	copyContent     = "copyContent"

	logNext     = "next" // error or warning
	logPrevious = "previous"
	logShowJSON = "json"
	logCopy     = "copy"
	logSave     = "save"
)

func init() {
	application.RegisterEvent[string](commandEvent)
}

// ViewState is what a main window shows, as far as the menu depends on it.
type ViewState struct {
	Tabs int `json:"tabs"`
	// Split is true if the tab has several views, and Full if there is no room
	// for more.
	Split bool `json:"split"`
	Full  bool `json:"full"`
	// Frozen is true if the views of the tab stay as they are.
	Frozen bool `json:"frozen"`
	// FrozenTabs is the number of such tabs in the window.
	FrozenTabs    int  `json:"frozenTabs"`
	SidebarHidden bool `json:"sidebarHidden"`
	Back          bool `json:"back"`
	Forward       bool `json:"forward"`
	Logs          bool `json:"logs"`
	// JSON is true if the marked entry of the logs has some.
	JSON bool `json:"json"`
}

// allows reports whether a command applies. closeTab always does, although the
// page ignores it for a frozen tab: on macOS, it also closes dialogs.
func (s ViewState) allows(command string) bool {
	switch command {
	case previousTab, nextTab, showTabs, detachTab:
		return s.Tabs > 1
	case splitRight, splitDown:
		return !s.Full
	case closeView:
		return s.Split && !s.Frozen
	case renameTab:
		return s.Split
	case goBack:
		return s.Back
	case goForward:
		return s.Forward
	case logNext, logPrevious, logSave:
		return s.Logs
	case logShowJSON:
		return s.JSON
	}
	return true
}

// label returns the key of the text for a command whose name depends on the
// state.
func (s ViewState) label(command string) string {
	switch {
	case command == sidebar && s.SidebarHidden:
		return "menu.showSidebar"
	case command == sidebar:
		return "menu.hideSidebar"
	case command == freezeTab && s.Frozen:
		return "menu.unfreezeTab"
	case command == freezeTab:
		return "menu.freezeTab"
	}
	return ""
}

// commandMenu has the commands for a window. They are disabled while they do
// not apply.
type commandMenu struct {
	send func(command string)

	showing sync.Mutex // keeps the changes of the items in their order
	mu      sync.Mutex // guards the rest
	text    messages
	state   ViewState
	items   map[string]*application.MenuItem
}

func (c *commandMenu) add(menu *application.Menu, key, command, accelerator string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if changing := c.state.label(command); changing != "" {
		key = changing
	}
	item := addCommand(menu, c.text[key], command, c.send).SetEnabled(c.state.allows(command))
	if accelerator != "" {
		item.SetAccelerator(accelerator)
	}
	c.items[command] = item
}

func addCommand(menu *application.Menu, label, command string, send func(string)) *application.MenuItem {
	return menu.Add(label).OnClick(func(*application.Context) { send(command) })
}

// show adapts the menu to what the window shows.
func (c *commandMenu) show(state ViewState) {
	c.showing.Lock()
	defer c.showing.Unlock()
	c.mu.Lock()
	old, items, text := c.state, c.items, c.text
	c.state = state
	c.mu.Unlock()
	// This may wait for the main thread, which may wait for the lock.
	for command, item := range items {
		if state.allows(command) != old.allows(command) {
			item.SetEnabled(state.allows(command))
		}
		if label := state.label(command); label != old.label(command) {
			item.SetLabel(text[label])
		}
	}
}

// newMenu builds the application menu, whose commands go into commands. macOS
// shows it at the top of the screen, Windows and Linux in every main window.
// The tooltips of the buttons repeat its shortcuts, see shortcuts.ts.
func newMenu(text messages, commands *commandMenu) *application.Menu {
	commands.mu.Lock()
	commands.text, commands.items = text, map[string]*application.MenuItem{}
	commands.mu.Unlock()

	mac := runtime.GOOS == "darwin"
	menu := application.NewMenu()
	add := func(parent *application.Menu, role application.Role, key string) {
		parent.AddRole(role)
		parent.FindByRole(role).SetLabel(text[key])
	}

	if mac {
		app := menu.AddSubmenu("cloudCommander")
		add(app, application.About, "menu.about")
		app.AddSeparator()
		commands.add(app, "menu.settings", openSettings, "CmdOrCtrl+,")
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
	commands.add(file, "menu.newWindow", newWindow, "CmdOrCtrl+N")
	commands.add(file, "menu.newTab", newTab, "CmdOrCtrl+T")
	file.AddSeparator()
	commands.add(file, "menu.closeTab", closeTab, "CmdOrCtrl+W")
	commands.add(file, "menu.closeWindow", closeWindow, "")
	if !mac {
		file.AddSeparator()
		commands.add(file, "menu.settings", openSettings, "CmdOrCtrl+,")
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
	edit.AddSeparator()
	commands.add(edit, "menu.search", search, "CmdOrCtrl+F")

	view := menu.AddSubmenu(text["menu.view"])
	toggleSidebar := "Ctrl+Cmd+S"
	if !mac {
		toggleSidebar = "Ctrl+Shift+S"
	}
	// On macOS, Alt is the Option key. In a text field there, the page keeps
	// these keys to move the caret by a word.
	commands.add(view, "shell.back", goBack, "Alt+Left")
	commands.add(view, "shell.forward", goForward, "Alt+Right")
	view.AddSeparator()
	commands.add(view, "menu.splitRight", splitRight, "CmdOrCtrl+D")
	commands.add(view, "menu.splitDown", splitDown, "CmdOrCtrl+Shift+D")
	commands.add(view, "menu.closeView", closeView, "")
	view.AddSeparator()
	commands.add(view, "menu.hideSidebar", sidebar, toggleSidebar)
	view.AddSeparator()
	commands.add(view, "menu.actualSize", actualSize, "CmdOrCtrl+0")
	commands.add(view, "menu.zoomIn", zoomIn, "CmdOrCtrl+plus")
	commands.add(view, "menu.zoomOut", zoomOut, "CmdOrCtrl+-")
	view.AddSeparator()
	add(view, application.ToggleFullscreen, "menu.fullscreen")

	// macOS and most other apps use ⌘G for the next and previous match. Other
	// systems have no such standard, but editors use F8 for problems.
	next, previous := "CmdOrCtrl+G", "CmdOrCtrl+Shift+G"
	if !mac {
		next, previous = "F8", "Shift+F8"
	}
	logs := menu.AddSubmenu(text["menu.logs"])
	commands.add(logs, "menu.nextProblem", logNext, next)
	commands.add(logs, "menu.previousProblem", logPrevious, previous)
	logs.AddSeparator()
	commands.add(logs, "menu.showJSON", logShowJSON, "")
	logs.AddSeparator()
	commands.add(logs, "menu.saveLog", logSave, "CmdOrCtrl+S")

	window := menu.AddSubmenu(text["menu.window"])
	add(window, application.Minimise, "menu.minimise")
	add(window, application.Zoom, "menu.zoom")
	window.AddSeparator()
	commands.add(window, "menu.previousTab", previousTab, "Ctrl+Shift+Tab")
	commands.add(window, "menu.nextTab", nextTab, "Ctrl+Tab")
	commands.add(window, "menu.showTabs", showTabs, "CmdOrCtrl+Shift+T")
	commands.add(window, "menu.renameTab", renameTab, "")
	commands.add(window, "menu.freezeTab", freezeTab, "")
	commands.add(window, "menu.detachTab", detachTab, "")
	return menu
}

// contextItem is an item of a context menu. Without a command, it is a line.
type contextItem struct{ key, command string }

// placeMenus returns the menus for entries that lead somewhere, by name. The
// entry may be a resource, which may be a favourite, and the tab may be full.
// Parameters and secrets can also show their content.
func placeMenus() map[string][]contextItem {
	elsewhere := []contextItem{{"menu.openInTab", openInTab}, {"menu.openInWindow", openInWindow}}
	beside := append([]contextItem{{"menu.openRight", openRight}, {"menu.openBelow", openBelow}, {}}, elsewhere...)
	menus := map[string][]contextItem{}
	for name, items := range map[string][]contextItem{"place": beside, "place-full": elsewhere} {
		menus[name] = items
		menus[name+"-resource"] = append(slices.Clone(items), contextItem{}, contextItem{"favourite.add", toggleFavourite})
		menus[name+"-favourite"] = append(slices.Clone(items), contextItem{}, contextItem{"favourite.remove", toggleFavourite})
		for _, resource := range []string{"-resource", "-favourite"} {
			menus[name+resource+"-content"] = append([]contextItem{{"menu.showContent", showContent}, {}}, menus[name+resource]...)
		}
	}
	return menus
}

// tabMenus returns the menus for tabs, by name. Only a split tab has a name that
// can be changed, the only tab of a window stays there, and a frozen one cannot
// be closed.
func tabMenus() map[string][]contextItem {
	menus := map[string][]contextItem{}
	for _, only := range []bool{false, true} {
		for _, split := range []bool{false, true} {
			for _, frozen := range []bool{false, true} {
				name, items := tabMenu(only, split, frozen)
				menus[name] = items
			}
		}
	}
	return menus
}

func tabMenu(only, split, frozen bool) (name string, items []contextItem) {
	name = "tab"
	if only {
		name = "only-tab"
	}
	if split {
		name += "-split"
		items = append(items, contextItem{"menu.renameTab", renameThisTab})
	}
	if frozen {
		name += "-frozen"
		items = append(items, contextItem{"menu.unfreezeTab", freezeThisTab})
	} else {
		items = append(items, contextItem{"menu.freezeTab", freezeThisTab})
	}
	if !only {
		items = append(items, contextItem{"menu.detachTab", detachThisTab})
	}
	var closing []contextItem
	if !frozen {
		closing = append(closing, contextItem{"menu.closeTab", closeThisTab})
	}
	if !only {
		closing = append(closing, contextItem{"menu.closeOtherTabs", closeOtherTabs})
	}
	if len(closing) > 0 {
		items = append(append(items, contextItem{}), closing...)
	}
	return name, items
}

// addContextMenus registers the menus for tabs, for entries that lead somewhere,
// for the content of parameters and secrets and for entries of a log. Apple's
// guidelines want items that do not apply to be hidden, so there are several of
// each. TabBar.svelte, placeMenu.ts, contentMenu.svelte.ts and entryMenu.ts name
// them.
func addContextMenus(text messages, send func(command string)) {
	menus := map[string][]contextItem{
		"log-entry":      {{"menu.copy", logCopy}},
		"log-entry-json": {{"menu.showJSON", logShowJSON}, {}, {"menu.copy", logCopy}},
		"content":        {{"menu.showContent", showContent}},
		"content-copy":   {{"menu.showContent", showContent}, {}, {"menu.copy", copyContent}},
		"content-text":   {{"menu.copy", copyContent}},
	}
	maps.Copy(menus, tabMenus())
	maps.Copy(menus, placeMenus())
	for name, items := range menus {
		menu := application.NewContextMenu(name)
		for _, i := range items {
			if i.command == "" {
				menu.AddSeparator()
				continue
			}
			addCommand(menu.Menu, text[i.key], i.command, send)
		}
		menu.Update()
	}
}
