package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// newMenu builds the application menu. macOS shows it at the top of the screen,
// Windows and Linux in the main window.
func newMenu(text messages, openSettings func()) *application.Menu {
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

	window := menu.AddSubmenu(text["menu.window"])
	add(window, application.Minimise, "menu.minimise")
	add(window, application.Zoom, "menu.zoom")
	return menu
}
