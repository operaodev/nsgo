package windows

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestPlanJumpListTasks(t *testing.T) {
	if got := planJumpListTasks(nil, nil, nil); len(got) != 0 {
		t.Fatalf("empty plan = %+v, want empty", got)
	}

	dock := []driver.MenuEntry{
		{Separator: true},
		{ID: 1, Label: "New Window", Subtitle: "Open another window"},
		{ID: 2, Label: "Disabled", Disabled: true},
		{ID: 3, Label: "Submenu", Items: []driver.MenuEntry{{ID: 4, Label: "Child"}}},
	}
	static := []driver.AppShortcut{
		{ID: "new", Title: "New Note", Subtitle: "Blank document", Link: "notes://new"},
		{ID: "search", Title: "Search", Link: "notes://search"},
	}
	dynamic := []driver.AppShortcut{
		{ID: "recent", Title: "Recent Note", Subtitle: "Last edited", Link: "notes://recent"},
		{ID: "new", Title: "New Draft", Subtitle: "Draft mode", Link: "notes://draft"},
	}

	// SetDockMenu tasks + merged static/dynamic shortcuts separated by a Jump List separator.
	got := planJumpListTasks(dock, static, dynamic)
	want := []jumpListTask{
		{Title: "New Window", Description: "Open another window", Argument: "--nsgo-dock-menu=New Window"},
		{Separator: true},
		{Title: "New Draft", Description: "Draft mode", Argument: "--nsgo-shortcut=notes://draft"},
		{Title: "Search", Argument: "--nsgo-shortcut=notes://search"},
		{Title: "Recent Note", Description: "Last edited", Argument: "--nsgo-shortcut=notes://recent"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("planJumpListTasks(dock, static, dynamic) =\n%+v\nwant:\n%+v", got, want)
	}

	// Clearing dynamic shortcuts keeps SetDockMenu tasks and original static shortcuts.
	gotCleared := planJumpListTasks(dock, static, nil)
	wantCleared := []jumpListTask{
		{Title: "New Window", Description: "Open another window", Argument: "--nsgo-dock-menu=New Window"},
		{Separator: true},
		{Title: "New Note", Description: "Blank document", Argument: "--nsgo-shortcut=notes://new"},
		{Title: "Search", Argument: "--nsgo-shortcut=notes://search"},
	}
	if !slices.Equal(gotCleared, wantCleared) {
		t.Fatalf("planJumpListTasks(dock, static, nil) =\n%+v\nwant:\n%+v", gotCleared, wantCleared)
	}

	// Shortcuts alone omit the leading separator.
	onlyShortcuts := planJumpListTasks(nil, static, nil)
	if len(onlyShortcuts) != 2 || onlyShortcuts[0].Separator || onlyShortcuts[0].Argument != "--nsgo-shortcut=notes://new" {
		t.Fatalf("onlyShortcuts = %+v", onlyShortcuts)
	}
}
