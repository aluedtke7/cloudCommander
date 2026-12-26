package main

import "testing"

func TestCommandsFollowTheView(t *testing.T) {
	tests := map[string]struct {
		state   ViewState
		allowed []string
		denied  []string
	}{
		"single tab": {ViewState{Tabs: 1}, []string{newTab, closeTab, split, search}, []string{nextTab, detachTab, goBack, logNext, logShowJSON}},
		"two tabs":   {ViewState{Tabs: 2, Back: true}, []string{nextTab, previousTab, detachTab, goBack}, []string{goForward, logSave}},
		"logs":       {ViewState{Tabs: 1, Logs: true}, []string{logNext, logPrevious, logSave}, []string{logShowJSON}},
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
	hidden := ViewState{Split: true, SidebarHidden: true}
	for _, tt := range []struct {
		state         ViewState
		command, want string
	}{
		{ViewState{}, split, "menu.split"}, {hidden, split, "menu.unsplit"},
		{ViewState{}, sidebar, "menu.hideSidebar"}, {hidden, sidebar, "menu.showSidebar"},
		{hidden, newTab, ""},
	} {
		if got := tt.state.label(tt.command); got != tt.want {
			t.Errorf("label(%s) = %q, want %q", tt.command, got, tt.want)
		}
	}
}
