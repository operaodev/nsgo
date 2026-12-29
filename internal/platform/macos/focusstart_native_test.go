//go:build darwin && !ios

package macos

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// Tab and Shift+Tab go on from where the focused view was once it left the tree, rather than from the window's first key view, until the user presses elsewhere. Read from the window's first responder in a live window, so the test gets a process of its own.
func TestTabGoesOnFromTheRemovedView(t *testing.T) {
	if os.Getenv("NSGO_TEST_FOCUS_PROCESS") != t.Name() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), "NSGO_TEST_FOCUS_PROCESS="+t.Name(), "HOME="+t.TempDir())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	const title = "nsgo-focus-start"
	var show func(gone string)
	app := func(cx *core.Scope) core.Node {
		gone := core.NewSignal(cx, "")
		show = func(id string) { cx.Post(func() { gone.Set(id) }) }
		cx.OnKeyWith("mod+q", core.KeyOptions{When: core.KeyAlways}, cx.Quit)
		stop := func(id string) core.Node {
			return core.Show{When: func() bool { return gone.Get() != id }, Then: func(*core.Scope) core.Node {
				style := core.Style{Width: core.Pt(100), Height: core.Pt(24)}
				if id == "field" {
					return core.Input{TestID: id, Style: style}
				}
				return core.View{TestID: id, Focusable: func() bool { return true }, Style: style}
			}, Else: func(*core.Scope) core.Node { return core.Text{TestID: "no-" + id, Content: "done"} }}
		}
		return core.View{Children: []core.Node{
			stop("first"), stop("a"), stop("b"), stop("c"),
			core.View{FocusScope: true, Children: []core.Node{stop("in-1"), stop("in-2"), stop("in-3")}},
			stop("field"), stop("last"),
		}}
	}
	done := make(chan error, 1)
	go func() {
		var live *surface
		main := func(fn func()) {
			barrier := make(chan struct{})
			apple.OnMain(func() { defer close(barrier); fn() })
			<-barrier
		}
		until := func(ok func() bool) bool {
			for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				var got bool
				if main(func() { got = ok() }); got {
					return true
				}
			}
			return false
		}
		find := func(id string) *view {
			for _, v := range live.views {
				if v != nil && v.viewProps().TestID == id {
					return v
				}
			}
			return nil
		}
		focused := func() string {
			r := live.firstResponder()
			if objc.Send[bool](r, sel("isKindOfClass:"), apple.Class("NSTextView")) {
				r = r.Send(sel("delegate"))
			}
			if v := views[r]; v != nil {
				return v.viewProps().TestID
			}
			return ""
		}
		check := func() error {
			if !until(func() bool {
				for s := range surfaces {
					if s.window != 0 && strings.HasPrefix(apple.GoString(s.window.Send(sel("title"))), title) {
						live = s
					}
				}
				return live != nil && find("last") != nil
			}) {
				return fmt.Errorf("the window never came")
			}
			for _, c := range []struct {
				focus, want     string
				back, elsewhere bool
			}{
				{focus: "b", want: "c"},
				{focus: "b", want: "a", back: true},
				{focus: "a", want: "first", back: true},
				{focus: "last", want: "first"},
				{focus: "last", want: "field", back: true},
				{focus: "field", want: "last"},
				{focus: "field", want: "in-3", back: true},
				{focus: "in-1", want: "in-2"},
				{focus: "in-3", want: "in-1"},
				{focus: "in-1", want: "in-3", back: true},
				{focus: "b", want: "first", elsewhere: true},
			} {
				main(func() { find(c.focus).focus() })
				if !until(func() bool { return focused() == c.focus }) {
					return fmt.Errorf("%s does not take the focus", c.focus)
				}
				show(c.focus)
				if !until(func() bool { return find("no-"+c.focus) != nil && live.focusStart != 0 }) {
					return fmt.Errorf("%s leaves no place to go on from", c.focus)
				}
				if c.elsewhere {
					main(func() {
						live.engine.InputModality(driver.ModalityPointer)
					})
					if !until(func() bool { return live.focusStart == 0 }) {
						return fmt.Errorf("a press does not end %s's place", c.focus)
					}
				}
				var got string
				main(func() {
					if got = focused(); got != "" {
						return
					}
					flags, chars := uint(0), "\t"
					if c.back {
						flags, chars = flagShift, "\x19"
					}
					ev := apple.KeyEvent(evKeyDown, flags, uptime(), objc.Send[int](live.window, sel("windowNumber")), chars, chars, false, 48)
					if ev = live.filter(ev); ev != 0 {
						live.tabFromSurface(c.back) // AppKit's part, which a window that is not key does not play
					}
				})
				if got != "" {
					return fmt.Errorf("after %s left, %s took the focus by itself", c.focus, got)
				}
				if !until(func() bool { return focused() == c.want }) {
					main(func() { got = focused() })
					return fmt.Errorf("from %s's place, back %v, Tab reaches %q, want %q", c.focus, c.back, got, c.want)
				}
				show("")
				if !until(func() bool { return find(c.focus) != nil && live.focusStart == 0 }) {
					return fmt.Errorf("%s does not come back", c.focus)
				}
			}
			return nil
		}
		err := check()
		done <- err
		apple.OnMain(func() {
			if live != nil {
				for _, b := range live.keys {
					if b.Key == "mod+q" {
						live.engine.Dispatch(driver.Event{Kind: driver.EventKey, Count: b.ID})
					}
				}
			} else {
				finish()
			}
		})
	}()
	onMain(func() {
		Run(core.AppRoot(func(cx *core.Scope) { cx.SetMainView(app) }), Options{Title: title, Width: 240, Height: 320})
	})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A panel keeps the keys as its focused view leaves the tree, and Tab goes on in it.
func TestTabGoesOnInAPopoverPanel(t *testing.T) {
	onMain(func() {
		loadAppKit()
		pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
		defer pool.Send(sel("drain"))
		window := objc.ID(classWindow).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"),
			apple.Rect(200, 400, 320, 200), uint(0), uint(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer func() {
			window.Send(sel("close"))
			window.Send(selRelease)
		}()
		var gone *core.Signal[string]
		var post func(func())
		ev := NewView(func(cx *core.Scope) core.Node {
			gone, post = core.NewSignal(cx, ""), cx.Post
			var trigger core.Ref
			style := core.Style{Width: core.Pt(160), Height: core.Pt(24)}
			stop := func(id string) core.Node {
				return core.Show{When: func() bool { return gone.Get() != id }, Then: func(*core.Scope) core.Node {
					return core.View{TestID: id, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Style: style}
				}, Else: func(*core.Scope) core.Node { return core.View{TestID: "no-" + id, Style: style} }}
			}
			return core.View{Style: core.Style{Width: core.Pt(320), Height: core.Pt(200)}, Children: []core.Node{
				core.View{Ref: &trigger, TestID: "trigger", Role: core.RoleButton, OnPress: func(core.PressEvent) {},
					Style: core.Style{Position: core.Absolute, Left: core.Pt(20), Top: core.Pt(150), Width: core.Pt(80), Height: core.Pt(24)}},
				core.Overlay{Anchor: &trigger, Placement: core.PlaceBottom, Align: core.AlignStart, Role: core.RoleDialog, TestID: "popover",
					Style:    core.Style{Width: core.Pt(200), Height: core.Pt(140), Background: core.RGB(0xffffff)},
					Children: []core.Node{stop("one"), stop("two"), stop("three")}},
			}}
		}, Options{Width: 320, Height: 200})
		defer ev.Close()
		window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
		window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
		find := func(id string) *view {
			for _, v := range ev.s.views {
				if v != nil && v.viewProps().TestID == id {
					return v
				}
			}
			return nil
		}
		if !pumpAppUntil(func() bool {
			return find("popover") != nil && overlayPanelOf(find("popover")) != nil && find("two") != nil
		}, 3*time.Second) {
			t.Fatal("the popover's panel did not mount")
		}
		for _, c := range []struct {
			flags uint
			chars string
			want  string
		}{{0, "\t", "three"}, {flagShift, "\x19", "one"}} {
			find("two").focus()
			post(func() { gone.Set("two") })
			if !pumpAppUntil(func() bool { return find("no-two") != nil && ev.s.focusStart != 0 }, 3*time.Second) {
				t.Fatal("the focused view leaves no place to go on from")
			}
			if v := views[ev.s.firstResponder()]; v != nil {
				t.Fatalf("%s took the focus by itself", v.viewProps().TestID)
			}
			key := apple.KeyEvent(evKeyDown, c.flags, uptime(), objc.Send[int](ev.s.focusWindow(), sel("windowNumber")), c.chars, c.chars, false, 48)
			if ev.s.filter(key) != 0 {
				t.Error("the panel left Tab to AppKit")
			}
			if v := views[ev.s.firstResponder()]; v == nil || v.viewProps().TestID != c.want {
				t.Errorf("Tab does not reach %s", c.want)
			}
			post(func() { gone.Set("") })
			if !pumpAppUntil(func() bool { return find("two") != nil && ev.s.focusStart == 0 }, 3*time.Second) {
				t.Fatal("the view does not come back")
			}
		}
	})
}
