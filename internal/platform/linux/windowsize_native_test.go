//go:build linux && !android

package linux

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// contentSize returns the size GTK gave the surface.
func (w *window) contentSize(t *testing.T) (width, height int32) {
	w.onLoop(t, func() { width, height = gtkWidgetGetWidth(w.surface), gtkWidgetGetHeight(w.surface) })
	return
}

// TestSetFrameSizesAFixedWindow holds SetWindowFrame to a window its user cannot resize, both larger and smaller, one change after another. Constraints set along with a frame keep it.
func TestSetFrameSizesAFixedWindow(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	for _, fixed := range []bool{false, true} {
		t.Run(fmt.Sprintf("fixed=%v", fixed), func(t *testing.T) {
			c := driver.WindowConstraints{NoResize: fixed, NoMaximize: true}
			w := startTestWindow(t, func(*core.Scope) core.Node { return core.View{} }, Options{Title: "nsgo-fixed-frame", Width: 300, Height: 200, Constraints: c})
			for i, to := range []driver.WindowFrame{{Width: 420, Height: 320}, {Width: 240, Height: 160}, {Width: 260, Height: 180}} {
				w.onLoop(t, func() {
					w.setFrame(to)
					if i == 2 {
						c.MinWidth = 50
						w.setConstraints(c)
					}
				})
				waitFrameCondition(t, fmt.Sprintf("the window did not take the frame %vx%v", to.Width, to.Height), func() (ok bool) {
					w.onLoop(t, func() {
						ok = gtkWidgetGetAllocatedWidth(w.win) == int32(to.Width) && gtkWidgetGetAllocatedHeight(w.win) == int32(to.Height)
					})
					return
				})
				time.Sleep(200 * time.Millisecond) // A Wayland compositor may still answer for the last size.
			}
		})
	}
}

// TestConstraintsKeepTheContentsSize changes constraints the content meets, which leave it its size under a menu bar and GTK's title bar, whether they bring a title bar, fix the window or let it resize again.
func TestConstraintsKeepTheContentsSize(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	for _, menu := range []bool{false, true} {
		t.Run(fmt.Sprintf("menu=%v", menu), func(t *testing.T) {
			w := startTestWindow(t, func(cx *core.Scope) core.Node {
				if menu {
					cx.SetApplicationMenu([]core.MenuItem{{Label: "File", Items: []core.MenuItem{{Label: "Open", OnSelect: func() {}}}}})
				}
				return core.View{}
			}, Options{Title: "nsgo-menu-constraints", Width: 300, Height: 260})
			waitFrameCondition(t, "the window was not laid out", func() (ok bool) {
				w.onLoop(t, func() { ok = gtkWidgetGetWidth(w.surface) > 0 && (w.menuBar != 0) == menu })
				return
			})
			time.Sleep(200 * time.Millisecond)
			width, height := w.contentSize(t)
			if width != 300 || height != 260 {
				t.Fatalf("initial content is %dx%d, want 300x260", width, height)
			}
			for _, c := range []driver.WindowConstraints{
				{MinWidth: 100}, {MinWidth: 101}, {MinWidth: 101, NoMaximize: true}, {NoResize: true}, {MinHeight: 50}, {},
			} {
				w.onLoop(t, func() { w.setConstraints(c) })
				time.Sleep(200 * time.Millisecond)
				if gotWidth, gotHeight := w.contentSize(t); gotWidth != width || gotHeight != height {
					t.Fatalf("content is %dx%d after %+v, want %dx%d", gotWidth, gotHeight, c, width, height)
				}
			}
		})
	}
}

// TestWindowOpensAtRequestedContentHeight verifies that decorated (TitleBarDefault, TitleBarSystem), hidden-title-bar and transparent windows allocate w.surface at the requested content height rather than losing GTK's client-side title bar, for both resizable windows and fixed test windows, without adding fake chrome on X11/SSD.
func TestWindowOpensAtRequestedContentHeight(t *testing.T) {
	if testing.Short() {
		t.Skip("opens windows")
	}
	sizes := []driver.Size{
		{Width: 400, Height: 300},
		{Width: 240, Height: 100},
		{Width: 120, Height: 192},
	}
	modes := []struct {
		name        string
		titleBar    driver.TitleBarStyle
		transparent bool
		constraints driver.WindowConstraints
		testFixed   bool
	}{
		{name: "system", titleBar: driver.TitleBarSystem},
		{name: "default", titleBar: driver.TitleBarDefault},
		{name: "min-constraints", titleBar: driver.TitleBarSystem, constraints: driver.WindowConstraints{MinWidth: 100, MinHeight: 80}},
		{name: "test-fixed", titleBar: driver.TitleBarSystem, testFixed: true},
		{name: "hidden", titleBar: driver.TitleBarHidden},
		{name: "transparent", titleBar: driver.TitleBarSystem, transparent: true},
	}
	for _, mode := range modes {
		for _, want := range sizes {
			t.Run(fmt.Sprintf("%s/%vx%v", mode.name, want.Width, want.Height), func(t *testing.T) {
				opts := Options{
					Title:       "nsgo-content-height",
					Width:       want.Width,
					Height:      want.Height,
					TitleBar:    mode.titleBar,
					Transparent: mode.transparent,
					Constraints: mode.constraints,
				}
				if mode.testFixed {
					opts.test = &testOpen{}
				}
				w := startTestWindow(t, func(*core.Scope) core.Node { return core.View{} }, opts)
				if mode.testFixed {
					t.Cleanup(func() { w.onLoop(t, w.close) })
				}
				waitFrameCondition(t, fmt.Sprintf("surface did not reach content height %v", want.Height), func() (ok bool) {
					w.onLoop(t, func() {
						sw, sh := gtkWidgetGetWidth(w.surface), gtkWidgetGetHeight(w.surface)
						ww, wh := gtkWidgetGetAllocatedWidth(w.win), gtkWidgetGetAllocatedHeight(w.win)
						chromeW := max(ww-sw, 0)
						ok = sh == int32(want.Height) && sw >= int32(want.Width) &&
							(want.Width >= 240 && sw == int32(want.Width) || want.Width < 240 && ww >= int32(want.Width)+chromeW) &&
							wh >= sh
					})
					return
				})
				time.Sleep(150 * time.Millisecond)
				w.onLoop(t, func() {
					sw, sh := gtkWidgetGetWidth(w.surface), gtkWidgetGetHeight(w.surface)
					ww, wh := gtkWidgetGetAllocatedWidth(w.win), gtkWidgetGetAllocatedHeight(w.win)
					if sh != int32(want.Height) {
						t.Fatalf("settled content height = %d (window %dx%d), want %v", sh, ww, wh, want.Height)
					}
					if want.Width >= 240 && sw != int32(want.Width) {
						t.Fatalf("settled content width = %d (window %dx%d), want %v", sw, ww, wh, want.Width)
					}
					if mode.transparent && (ww != sw || wh != sh) {
						t.Fatalf("transparent window allocated chrome: window=%dx%d surface=%dx%d", ww, wh, sw, sh)
					}
					if !mode.testFixed {
						var reqW, reqH int32
						gtkWidgetGetSizeRequest(w.surface, &reqW, &reqH)
						wantMinW, wantMinH := w.contentMinRequest()
						if reqW != wantMinW || reqH != wantMinH {
							t.Fatalf("settled resizable surface size request = %dx%d, want %dx%d", reqW, reqH, wantMinW, wantMinH)
						}
					}
				})
				// Verify content-size resizing (including shrinking below the initial size) keeps the exact content height.
				if mode.testFixed || want == (driver.Size{Width: 400, Height: 300}) {
					for _, next := range []driver.Size{{Width: 260, Height: 140}, {Width: 340, Height: 220}} {
						w.onLoop(t, func() { w.setContentSize(next) })
						waitFrameCondition(t, fmt.Sprintf("surface did not resize to content %v", next), func() (ok bool) {
							w.onLoop(t, func() {
								ok = gtkWidgetGetWidth(w.surface) == int32(next.Width) && gtkWidgetGetHeight(w.surface) == int32(next.Height)
							})
							return
						})
					}
				}
			})
		}
	}
}

// TestWindowChromeChangesKeepTheContentsSize switches TitleBarSystem/TitleBarHidden/TitleBarDefault, toggles the application menu bar and toggles window transparency, verifying that the content surface keeps its size without drifting or double-counting chrome.
func TestWindowChromeChangesKeepTheContentsSize(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	ready := make(chan *core.Scope, 1)
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		ready <- cx
		return core.View{}
	}, Options{Title: "nsgo-chrome-keep-size", Width: 360, Height: 240, TitleBar: driver.TitleBarSystem})
	cx := <-ready

	checkSize := func(step string) {
		t.Helper()
		waitFrameCondition(t, fmt.Sprintf("%s: content did not stay 360x240", step), func() (ok bool) {
			w.onLoop(t, func() {
				ok = gtkWidgetGetWidth(w.surface) == 360 && gtkWidgetGetHeight(w.surface) == 240
			})
			return
		})
		time.Sleep(150 * time.Millisecond)
		if gotW, gotH := w.contentSize(t); gotW != 360 || gotH != 240 {
			t.Fatalf("%s: content is %dx%d, want 360x240", step, gotW, gotH)
		}
	}

	checkSize("initial TitleBarSystem")

	for _, style := range []core.TitleBarStyle{core.TitleBarHidden, core.TitleBarDefault, core.TitleBarSystem, core.TitleBarHidden, core.TitleBarSystem} {
		cx.Post(func() { cx.SetTitleBar(style, 0) })
		w.engine.Sync()
		checkSize(fmt.Sprintf("SetTitleBar(%v)", style))
	}

	menu := []core.MenuItem{{Label: "File", Items: []core.MenuItem{{Label: "Open", OnSelect: func() {}}}}}
	cx.Post(func() { cx.SetApplicationMenu(menu) })
	w.engine.Sync()
	waitFrameCondition(t, "menu bar did not appear", func() (ok bool) {
		w.onLoop(t, func() { ok = w.menuBar != 0 })
		return
	})
	checkSize("menu bar shown")

	cx.Post(func() { cx.SetMenuBar(core.MenuBarAutoHide) })
	w.engine.Sync()
	waitFrameCondition(t, "menu bar did not hide", func() (ok bool) {
		w.onLoop(t, func() { ok = w.menuBar == 0 })
		return
	})
	checkSize("menu bar auto-hidden")

	w.onLoop(t, func() {
		w.menuBarKey(gdkAltL, 0, true, false)
		w.menuBarKey(gdkAltL, gdkAlt, false, false)
	})
	checkSize("menu bar revealed by Alt")

	w.onLoop(t, func() {
		w.menuBarKey(gdkAltL, 0, true, false)
		w.menuBarKey(gdkAltL, gdkAlt, false, false)
	})
	checkSize("menu bar hidden by Alt")

	cx.Post(func() {
		cx.SetMenuBar(core.MenuBarShown)
		cx.SetApplicationMenu(nil)
	})
	w.engine.Sync()
	checkSize("menu cleared")

	w.onLoop(t, func() { w.setTransparent(true) })
	checkSize("transparent=true")
	w.onLoop(t, func() { w.setTransparent(false) })
	checkSize("transparent=false")
}
