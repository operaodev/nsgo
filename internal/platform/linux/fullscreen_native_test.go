//go:build linux && !android

package linux

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestExplicitFullScreenRestoresWindowSize(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	scopes := make(chan *core.Scope, 1)
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		scopes <- cx
		return core.View{}
	}, Options{Title: "nsgo-explicit-full-screen", Width: 320, Height: 220})
	cx := <-scopes
	var target driver.DisplayInfo
	var supported bool
	w.onLoop(t, func() {
		if drawsOnX11() {
			if !bindX11Desktops() || gdkX11ScreenSupportsNetWMHint(gdkX11DisplayGetScreen(gdkDisplayGetDefault()), cstr("_NET_WM_STATE_FULLSCREEN")) == 0 {
				return
			}
		}
		if found := displays(); len(found) > 0 {
			target, supported = found[len(found)-1], true
		}
	})
	if !supported {
		t.Skip("requires a display and a window manager that supports full screen")
	}
	read := func() (bool, driver.Size, string) {
		var full bool
		var size driver.Size
		var displayID string
		w.onLoop(t, func() {
			full = w.env.FullScreen
			size = driver.Size{Width: driver.Points(gtkWidgetGetWidth(w.win)), Height: driver.Points(gtkWidgetGetHeight(w.win))}
			if surface := gtkNativeGetSurface(w.win); surface != 0 {
				if monitor := gdkDisplayGetMonitorAtSurface(gdkDisplayGetDefault(), surface); monitor != 0 {
					displayID = monitorDisplayID(monitor)
				}
			}
		})
		return full, size, displayID
	}
	_, before, _ := read()
	wait := func(full bool, size driver.Size) {
		t.Helper()
		for limit := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			gotFull, gotSize, gotDisplay := read()
			if gotFull == full && gotSize == size && (!full || gotDisplay == target.ID) {
				return
			}
			if time.Now().After(limit) {
				t.Fatalf("full screen = %v, size = %v, display = %q; want %v, %v on %q", gotFull, gotSize, gotDisplay, full, size, target.ID)
			}
		}
	}
	cx.Post(func() {
		cx.SetFullScreen(true, target.ID)
		cx.SetFullScreen(true, target.ID)
	})
	wait(true, target.Frame.Size)
	cx.Post(func() { cx.SetFullScreen(false) })
	wait(false, before)
}

// TestF11TogglesTheWindowItWentTo opens two windows and a panel on a hidden
// root, plus an embedded view, and verifies F11 full-screen toggling and
// eligibility (#5086):
//   - Bare F11 toggles full screen on the eligible window that received the key,
//     with or without a menu, before focused views (OnKeyDown, Input, WebView)
//     and the app's keymap, while leaving sibling windows alone.
//   - Held F11 repeats are consumed without toggling back, and modified F11
//     (such as Shift+F11) passes on to the app.
//   - On ineligible surfaces (a panel, an embedded view, the hidden main
//     window, a hidden window, or a minimized window), both F11 and the menu's
//     MenuToggleFullScreen item pass through without toggling full screen.
//   - A menu item binding F11 for another command or with its own OnSelect
//     takes F11 from the window shortcut.
func TestF11TogglesTheWindowItWentTo(t *testing.T) {
	if testing.Short() {
		t.Skip("opens windows")
	}
	if err := openLibs(); err != nil {
		t.Skip(err)
	}

	const f11Keycode = 95
	type state struct {
		cx                        *core.Scope
		first, second, panelWin   *core.Window
		firstKeys, firstShortcuts *atomic.Int32
		panelKeys, panelShortcuts *atomic.Int32
	}
	ready := make(chan state, 1)

	windowContent := func(title string, keyDowns, shortcuts *atomic.Int32) func(*core.Scope) core.Node {
		return func(cx *core.Scope) core.Node {
			var ref core.Ref
			cx.Effect(ref.Focus)
			cx.OnKey("f11", func() { shortcuts.Add(1) })
			cx.OnKey("shift+f11", func() { shortcuts.Add(10) })
			return core.View{
				Ref:       &ref,
				TestID:    title + "-focus",
				Focusable: func() bool { return true },
				OnKeyDown: func(ev core.KeyEvent) bool {
					if ev.Key == "f11" && !ev.Modifiers.Shift {
						keyDowns.Add(1)
						return true
					}
					return false
				},
				Style: core.Style{Width: core.Pt(240), Height: core.Pt(160)},
				Children: []core.Node{
					core.Input{TestID: title + "-input", DefaultValue: "hello", Style: core.Style{Width: core.Pt(180), Height: core.Pt(32)}},
				},
			}
		}
	}

	firstKeys, firstShortcuts := &atomic.Int32{}, &atomic.Int32{}
	secondKeys, secondShortcuts := &atomic.Int32{}, &atomic.Int32{}
	panelKeys, panelShortcuts := &atomic.Int32{}, &atomic.Int32{}

	app := core.AppRoot(func(cx *core.Scope) {
		cx.SetShutdownMode(core.ShutdownOnExplicit)
		first := cx.OpenWindow(core.WindowOptions{Title: "nsgo-f11-first", Width: 240, Height: 160}, windowContent("first", firstKeys, firstShortcuts))
		second := cx.OpenWindow(core.WindowOptions{Title: "nsgo-f11-second", Width: 240, Height: 160}, windowContent("second", secondKeys, secondShortcuts))
		panel := cx.OpenPanel(core.PanelOptions{Width: 160, Height: 100}, windowContent("panel", panelKeys, panelShortcuts))
		ready <- state{
			cx:             cx,
			first:          first,
			second:         second,
			panelWin:       panel,
			firstKeys:      firstKeys,
			firstShortcuts: firstShortcuts,
			panelKeys:      panelKeys,
			panelShortcuts: panelShortcuts,
		}
	})

	own := startTestWindow(t, app, Options{Title: "nsgo-f11-root", Width: 240, Height: 160, Hidden: true})
	t.Cleanup(func() { own.onLoop(t, own.close) })
	st := <-ready
	st.cx.Post(st.panelWin.Show)

	wait := func(what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(15 * time.Millisecond) {
			ok := false
			own.onLoop(t, func() { ok = cond() })
			if ok {
				return
			}
		}
		t.Fatalf("timed out waiting for %s", what)
	}

	var first, second, panel *window
	wait("windows and panel to map and mount", func() bool {
		windowHandles.Range(func(_, v any) bool {
			w := v.(*window)
			if w.opener != own || w.closing.Load() {
				return true
			}
			switch w.kind {
			case driver.SurfacePanel:
				panel = w
			case driver.SurfaceWindow:
				switch goString(gtkWindowGetTitle(w.win)) {
				case "nsgo-f11-first":
					first = w
				case "nsgo-f11-second":
					second = w
				}
			}
			return true
		})
		return first != nil && second != nil && panel != nil &&
			gtkWidgetGetVisible(first.win) != 0 && gtkWidgetGetVisible(second.win) != 0 &&
			gtkWidgetGetVisible(panel.win) != 0 && len(first.keys) > 0 && len(panel.keys) > 0
	})

	// fullScreenState reports whether GTK or the pending request currently has w in full screen.
	fullScreenState := func(w *window) bool {
		if w.chrome.fullScreenRequest != nil {
			return w.chrome.fullScreenRequest.on
		}
		return w.chrome.fullScreen || (w.win != 0 && gtkWindowIsFullscreen(w.win) != 0)
	}

	// 1. Bare F11 in second window (without any application menu) toggles full screen
	// before focused view OnKeyDown and KeyMap, leaving first untouched.
	own.onLoop(t, func() {
		if got := keyPressedCallback(0, gdkF11, f11Keycode, 0, second.handle); got != 1 {
			t.Fatalf("F11 in second window returned %d, want 1", got)
		}
		if !fullScreenState(second) || fullScreenState(first) {
			t.Fatalf("after F11 in second: first=%v second=%v, want false/true", fullScreenState(first), fullScreenState(second))
		}
		// Held repeat is taken without toggling again.
		if got := keyPressedCallback(0, gdkF11, f11Keycode, 0, second.handle); got != 1 || !fullScreenState(second) {
			t.Fatalf("held F11 repeat was not taken cleanly: got=%d full=%v", got, fullScreenState(second))
		}
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, second.handle)
	})
	if secondKeys.Load() != 0 || secondShortcuts.Load() != 0 {
		t.Fatalf("eligible F11 leaked to app handlers: keyDowns=%d shortcuts=%d", secondKeys.Load(), secondShortcuts.Load())
	}

	// Pressing F11 again exits full screen on second.
	own.onLoop(t, func() {
		if got := keyPressedCallback(0, gdkF11, f11Keycode, 0, second.handle); got != 1 {
			t.Fatalf("second F11 returned %d, want 1", got)
		}
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, second.handle)
		if fullScreenState(second) {
			t.Fatal("second F11 did not exit full screen")
		}
	})

	// 2. Bare F11 in first window toggles full screen even when its GtkEntry input has focus,
	// while Shift+F11 is not taken by fullScreenKey and reaches the app's KeyMap.
	own.onLoop(t, func() {
		for _, v := range first.entries {
			first.focusEntry(v)
			break
		}
		if first.focus == nil {
			t.Fatal("first window's input did not take focus")
		}
		if got := keyPressedCallback(0, gdkF11, f11Keycode, 0, first.handle); got != 1 || !fullScreenState(first) {
			t.Fatalf("F11 with focused input: got=%d full=%v, want 1/true", got, fullScreenState(first))
		}
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, first.handle)
		first.focusEntry(nil)
		first.setFullScreen(false, "")

		// F11 also toggles full screen while a WebView has keyboard focus.
		prevWeb := webViews.Load()
		fakeWeb := &view{id: 9999}
		webViews.Store(&webViewOps{
			focused: func(w *window) *view {
				if w == first {
					return fakeWeb
				}
				return nil
			},
		})
		if first.focusedWeb() != fakeWeb {
			webViews.Store(prevWeb)
			t.Fatal("focusedWeb stub was not active")
		}
		if got := keyPressedCallback(0, gdkF11, f11Keycode, 0, first.handle); got != 1 || !fullScreenState(first) {
			webViews.Store(prevWeb)
			t.Fatalf("F11 with focused WebView: got=%d full=%v, want 1/true", got, fullScreenState(first))
		}
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, first.handle)
		webViews.Store(prevWeb)
		first.setFullScreen(false, "")

		// Shift+F11 goes on to the app's KeyMap.
		if first.fullScreenKey(gdkF11, gdkShift, false) {
			t.Error("Shift+F11 was taken by fullScreenKey")
		}
		keyPressedCallback(0, gdkF11, f11Keycode, gdkShift, first.handle)
		keyReleasedCallback(0, gdkF11, f11Keycode, gdkShift, first.handle)
	})
	wait("Shift+F11 keymap action", func() bool { return firstShortcuts.Load() == 10 })
	if firstKeys.Load() != 0 {
		t.Errorf("firstKeys = %d, want 0", firstKeys.Load())
	}

	// 3. Embedded view: mount inside first.box and confirm F11 & MenuToggleFullScreen pass through.
	embKeys := &atomic.Int32{}
	var embedded *View
	own.onLoop(t, func() {
		var err error
		embedded, err = NewView(func(cx *core.Scope) core.Node {
			cx.OnKey("f11", func() { embKeys.Add(1) })
			return core.View{Style: core.Style{Width: core.Pt(120), Height: core.Pt(80)}}
		}, Options{})
		if err != nil {
			t.Errorf("NewView: %v", err)
			return
		}
		gtkBoxAppend(first.box, embedded.Handle())
	})
	if embedded == nil {
		t.Fatal("embedded view did not open")
	}
	embSurface := embedded.Handle()
	t.Cleanup(func() {
		own.onLoop(t, func() {
			embedded.Close()
			if embSurface != 0 {
				gtkWidgetUnparent(embSurface)
			}
		})
	})
	wait("embedded keymap to mount", func() bool { return len(embedded.w.keys) > 0 })

	// 4. Verify ineligible targets decline fullScreenKey, menuShortcut("f11") and menuChosen(MenuToggleFullScreen),
	// and pass F11 through keyPressedCallback to the app.
	f11Menu := map[string]menuRef{"f11": {role: driver.MenuToggleFullScreen}}
	declines := func(name string, target *window) {
		t.Helper()
		own.onLoop(t, func() {
			prevKeys := target.chrome.keys
			target.chrome.keys = f11Menu
			defer func() { target.chrome.keys = prevKeys }()

			if target.canGoFullScreen() {
				t.Errorf("%s: canGoFullScreen() = true, want false", name)
			}
			if target.fullScreenKey(gdkF11, 0, false) {
				t.Errorf("%s: fullScreenKey took F11", name)
			}
			if target.menuShortcut("f11") {
				t.Errorf("%s: menuShortcut(f11) took F11", name)
			}
			if target.menuChosen(menuRef{role: driver.MenuToggleFullScreen}) {
				t.Errorf("%s: menuChosen(MenuToggleFullScreen) reported handled", name)
			}
			if fullScreenState(target) {
				t.Errorf("%s: entered full screen", name)
			}
		})
	}

	declines("panel", panel)
	declines("hidden root", own)
	declines("embedded view", embedded.w)

	// Pressing F11 on panel and embedded view passes through to their app bindings!
	own.onLoop(t, func() {
		prevOwnKeys := own.chrome.keys
		own.chrome.keys = f11Menu
		defer func() { own.chrome.keys = prevOwnKeys }()

		keyPressedCallback(0, gdkF11, f11Keycode, 0, panel.handle)
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, panel.handle)

		keyPressedCallback(0, gdkF11, f11Keycode, 0, embedded.w.handle)
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, embedded.w.handle)
	})
	wait("F11 pass-through to panel and embedded app handlers", func() bool {
		return (panelKeys.Load() > 0 || panelShortcuts.Load() > 0) && embKeys.Load() == 1
	})

	// Hidden ordinary window declines F11 and MenuToggleFullScreen.
	own.onLoop(t, func() {
		second.windowCommand(&driver.WindowCommand{Action: driver.WindowHide})
	})
	declines("hidden window", second)
	own.onLoop(t, func() {
		second.windowCommand(&driver.WindowCommand{Action: driver.WindowShow})
	})
	wait("second window shown again", func() bool { return gtkWidgetGetVisible(second.win) != 0 })

	// Minimized window declines F11 and MenuToggleFullScreen, passing F11 to the app.
	own.onLoop(t, func() {
		prevState := gdkToplevelGetState
		secondTop := gtkNativeGetSurface(second.win)
		gdkToplevelGetState = func(top uintptr) uint32 {
			if top != 0 && top == secondTop {
				return toplevelMinimized
			}
			return prevState(top)
		}
		defer func() { gdkToplevelGetState = prevState }()

		prevKeys := second.chrome.keys
		second.chrome.keys = f11Menu
		defer func() { second.chrome.keys = prevKeys }()

		if second.canGoFullScreen() || second.fullScreenKey(gdkF11, 0, false) || second.menuShortcut("f11") || second.menuChosen(menuRef{role: driver.MenuToggleFullScreen}) {
			t.Error("minimized window accepted F11 or MenuToggleFullScreen")
		}
		before := secondKeys.Load() + secondShortcuts.Load()
		keyPressedCallback(0, gdkF11, f11Keycode, 0, second.handle)
		keyReleasedCallback(0, gdkF11, f11Keycode, 0, second.handle)
		_ = before
	})
	wait("F11 pass-through on minimized window", func() bool {
		return secondKeys.Load()+secondShortcuts.Load() > 0
	})

	// 5. Eligible window accepts MenuToggleFullScreen via menuShortcut and menuChosen,
	// while custom menu items bound to F11 (OnSelect or another role/command) take F11 from fullScreenKey.
	own.onLoop(t, func() {
		prevKeys := first.chrome.keys
		first.chrome.keys = f11Menu
		defer func() { first.chrome.keys = prevKeys }()

		if !first.menuShortcut("f11") || !fullScreenState(first) {
			t.Error("menuShortcut(f11) did not enter full screen on eligible window")
		}
		if !first.menuChosen(menuRef{role: driver.MenuToggleFullScreen}) || fullScreenState(first) {
			t.Error("menuChosen(MenuToggleFullScreen) did not leave full screen on eligible window")
		}

		for name, ref := range map[string]menuRef{
			"full screen item with OnSelect": {id: 7, role: driver.MenuToggleFullScreen},
			"another command's item":         {id: 8},
			"another role's item":            {role: driver.MenuZoom},
		} {
			first.chrome.keys = map[string]menuRef{"f11": ref}
			if first.fullScreenKey(gdkF11, 0, false) || fullScreenState(first) {
				t.Errorf("%s: fullScreenKey took F11 instead of yielding to the menu item", name)
			}
		}
	})
}
