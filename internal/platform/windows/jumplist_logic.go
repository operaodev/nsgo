package windows

import "github.com/nsgo-dev/nsgo/internal/driver"

// dockTaskArgument starts the argument a Jump List task from desktop.SetDockMenu
// passes to the app's exe (Options.DockTask); the rest is the item's label.
const dockTaskArgument = "--nsgo-dock-menu="

// shortcutTaskArgument starts the argument a Jump List task from nsgo.yaml
// shortcuts or core.SetShortcuts passes to the app's exe (Options.ShortcutLinks);
// the rest is the shortcut's Link delivered to core.Scope.OnOpenLinks.
const shortcutTaskArgument = "--nsgo-shortcut="

// jumpListTask is one entry planned for ICustomDestinationList::AddUserTasks.
type jumpListTask struct {
	Title       string
	Description string
	Argument    string
	Separator   bool
}

// jumpTask reports whether e is a Jump List task: an enabled top-level action
// with a label, as tasks have no submenus, separators or check marks.
func jumpTask(e driver.MenuEntry) bool {
	return e.ID != 0 && e.Label != "" && !e.Disabled && !e.Separator && len(e.Items) == 0
}

// planJumpListTasks merges SetDockMenu top-level tasks with static and dynamic
// app shortcuts. When both SetDockMenu tasks and app shortcuts are present, a
// Jump List separator item divides the two groups.
func planJumpListTasks(dockEntries []driver.MenuEntry, static, dynamic []driver.AppShortcut) []jumpListTask {
	var out []jumpListTask
	for _, e := range dockEntries {
		if jumpTask(e) {
			out = append(out, jumpListTask{
				Title:       e.Label,
				Description: e.Subtitle,
				Argument:    dockTaskArgument + e.Label,
			})
		}
	}
	shortcuts := driver.MergeAppShortcuts(static, dynamic)
	if len(out) > 0 && len(shortcuts) > 0 {
		out = append(out, jumpListTask{Separator: true})
	}
	for _, s := range shortcuts {
		out = append(out, jumpListTask{
			Title:       s.Title,
			Description: s.Subtitle,
			Argument:    shortcutTaskArgument + s.Link,
		})
	}
	return out
}
