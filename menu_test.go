package main

import (
	"slices"
	"strings"
	"testing"
)

func TestCommandsFollowTheView(t *testing.T) {
	tests := map[string]struct {
		state   ViewState
		allowed []string
		denied  []string
	}{
		"single tab": {ViewState{Tabs: 1}, []string{newTab, closeTab, splitRight, splitDown, search}, []string{closeView, renameTab, nextTab, showTabs, detachTab, goBack, logNext, logShowJSON}},
		"two tabs":   {ViewState{Tabs: 2, Back: true}, []string{nextTab, previousTab, showTabs, detachTab, goBack}, []string{goForward, logSave}},
		"split tab":  {ViewState{Tabs: 1, Split: true}, []string{splitRight, closeView, renameTab}, nil},
		"full tab":   {ViewState{Tabs: 1, Split: true, Full: true}, []string{closeView}, []string{splitRight, splitDown}},
		"logs":       {ViewState{Tabs: 1, Logs: true}, []string{logNext, logPrevious, logSave}, []string{logShowJSON}},
		"dashboard":  {ViewState{Tabs: 1, JSON: true}, []string{logShowJSON}, []string{logNext, logPrevious, logSave}},
		"json":       {ViewState{Tabs: 1, Logs: true, JSON: true}, []string{logShowJSON}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			for _, command := range tt.allowed {
				if !tt.state.allows(command) {
					t.Errorf("%s is not allowed", command)
				}
			}
			for _, command := range tt.denied {
				if tt.state.allows(command) {
					t.Errorf("%s is allowed", command)
				}
			}
		})
	}
}

func TestLabelsSayWhatHappensNext(t *testing.T) {
	hidden := ViewState{SidebarHidden: true}
	for _, tt := range []struct {
		state         ViewState
		command, want string
	}{
		{ViewState{}, sidebar, "menu.hideSidebar"}, {hidden, sidebar, "menu.showSidebar"},
		{hidden, newTab, ""},
	} {
		if got := tt.state.label(tt.command); got != tt.want {
			t.Errorf("label(%s) = %q, want %q", tt.command, got, tt.want)
		}
	}
}

func TestOnlySplitTabsCanBeRenamed(t *testing.T) {
	for name, items := range tabMenus() {
		got := slices.ContainsFunc(items, func(i contextItem) bool { return i.command == renameThisTab })
		if want := strings.HasSuffix(name, "-split"); got != want {
			t.Errorf("%s: rename = %v, want %v", name, got, want)
		}
	}
}

func TestPlaceMenusOfferWhatApplies(t *testing.T) {
	menus := placeMenus()
	for name, want := range map[string][]string{
		"place":               {openRight, openBelow, openInTab, openInWindow},
		"place-favourite":     {openRight, openBelow, openInTab, openInWindow, toggleFavourite},
		"place-full":          {openInTab, openInWindow},
		"place-full-resource": {openInTab, openInWindow, toggleFavourite},
	} {
		var got []string
		for _, item := range menus[name] {
			if item.command != "" {
				got = append(got, item.command)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if add, remove := menus["place-resource"], menus["place-favourite"]; add[len(add)-1].key == remove[len(remove)-1].key {
		t.Error("the menus do not say what happens to the favourite")
	}
}
