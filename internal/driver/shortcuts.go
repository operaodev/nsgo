package driver

import (
	"errors"
	"sync"
	"sync/atomic"
)

// ErrShortcutsUnavailable is what the dynamic app shortcuts API reports where
// no host registers shortcuts: a platform without them (such as tvOS, watchOS,
// the web, HarmonyOS, mini programs or the terminal), Linux without an app ID
// or session D-Bus, Windows without Jump Lists, an older Android runtime
// without FEAT_APP_SHORTCUTS, or a call before the backend started.
var ErrShortcutsUnavailable = errors.New("app shortcuts are unavailable")

// AppShortcut is one app shortcut registered with the system.
type AppShortcut struct {
	ID       string
	Title    string
	Subtitle string
	Icon     string
	Link     string
}

// MergeAppShortcuts combines static shortcuts declared in nsgo.yaml with
// dynamic shortcuts set via core.SetShortcuts: static entries keep their order,
// a dynamic entry with the same ID replaces the static entry in place, and
// remaining dynamic entries follow in order. Passing empty dynamic shortcuts
// returns a copy of static.
func MergeAppShortcuts(static, dynamic []AppShortcut) []AppShortcut {
	if len(static) == 0 && len(dynamic) == 0 {
		return nil
	}
	if len(dynamic) == 0 {
		out := make([]AppShortcut, len(static))
		copy(out, static)
		return out
	}
	if len(static) == 0 {
		out := make([]AppShortcut, len(dynamic))
		copy(out, dynamic)
		return out
	}
	byID := make(map[string]AppShortcut, len(dynamic))
	for _, d := range dynamic {
		byID[d.ID] = d
	}
	out := make([]AppShortcut, 0, len(static)+len(dynamic))
	replaced := make(map[string]bool, len(static))
	for _, s := range static {
		if d, ok := byID[s.ID]; ok {
			out = append(out, d)
			replaced[s.ID] = true
			continue
		}
		out = append(out, s)
	}
	for _, d := range dynamic {
		if !replaced[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

// AppShortcutsHost is how core's dynamic app shortcuts reach the platform
// outside any surface: UIApplication.shortcutItems on iOS, ShortcutManager on
// Android, the Dock menu on macOS, Jump Lists on Windows, the Unity launcher
// quicklist on Linux, or nsgotest's model.
type AppShortcutsHost struct {
	// Set replaces the app's dynamic shortcuts with shortcuts (empty clears all
	// dynamic shortcuts while leaving static shortcuts intact).
	Set func(shortcuts []AppShortcut) error
}

var appShortcuts struct {
	sync.Mutex
	host *AppShortcutsHost
}

// appShortcutsTest is nsgotest's host, which takes the platform's place while a
// test owns it.
var appShortcutsTest atomic.Pointer[AppShortcutsHost]

// ConnectAppShortcuts installs the platform's dynamic app shortcuts host, nil
// to disconnect it.
func ConnectAppShortcuts(h *AppShortcutsHost) {
	appShortcuts.Lock()
	appShortcuts.host = h
	appShortcuts.Unlock()
}

// ConnectAppShortcutsTest installs a test's dynamic app shortcuts host until
// the returned function disconnects it. The second result is false while
// another test owns it.
func ConnectAppShortcutsTest(h *AppShortcutsHost) (func(), bool) {
	if !appShortcutsTest.CompareAndSwap(nil, h) {
		return nil, false
	}
	return func() { appShortcutsTest.CompareAndSwap(h, nil) }, true
}

// CurrentAppShortcutsHost is the test's host while a test owns it, else the
// platform's, nil where no host registers dynamic shortcuts.
func CurrentAppShortcutsHost() *AppShortcutsHost {
	if h := appShortcutsTest.Load(); h != nil {
		return h
	}
	appShortcuts.Lock()
	defer appShortcuts.Unlock()
	return appShortcuts.host
}
