//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

const xkMenu = 0xff67

// TestContextMenuKeyOnViews presses the menu key and Shift+F10 through XTest on views with the focus: the nearest view around one that listens opens its menu, once per press, and only when nothing else took the key (#5752).
func TestContextMenuKeyOnViews(t *testing.T) {
	var first, hears, off core.Ref
	var scope *core.Scope
	var bound *core.Signal[bool]
	focus := func(r *core.Ref) func(*window, *xtest) {
		return func(*window, *xtest) { scope.Post(r.Focus); time.Sleep(100 * time.Millisecond) }
	}
	runTextSteps(t, "context-menu-key", func(l *eventLog, cx *core.Scope) []core.Node {
		scope = cx
		bound = core.NewSignal(cx, false)
		row := core.Style{Width: driver.Pt(120), Height: driver.Pt(30)}
		menu := func(name string) func(core.ContextMenuEvent) {
			return func(e core.ContextMenuEvent) {
				l.add("%s(%v,%v key %v)", name, e.PagePosition.X, e.PagePosition.Y, e.Keyboard)
			}
		}
		press := func(core.PressEvent) {}
		return []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				if bound.Get() {
					cx.OnKey("shift+f10", func() { l.add("binding") })
				}
				return nil
			}),
			core.View{OnContextMenu: menu("outer"), Children: []core.Node{
				core.View{Ref: &first, OnPress: press, Style: row},
				core.View{Ref: &hears, OnPress: press, Style: row, OnKeyDown: func(e core.KeyEvent) bool {
					if e.Key == "f10" {
						l.add("view")
						return true
					}
					return false
				}},
				core.View{Ref: &off, OnPress: press, Style: row},
			}},
		}
	},
		textStep{"the menu key without a focus", presses(xkMenu), ""},
		textStep{"focus the first", focus(&first), ""},
		textStep{"the menu key", presses(xkMenu), "outer(1,29 key true)"},
		textStep{"Shift+F10", presses(xkF10, xkShift), "outer(1,29 key true)"},
		textStep{"F10 alone", presses(xkF10), ""},
		textStep{"Shift+F10 held", func(_ *window, x *xtest) {
			shift, f10 := uint32(x.keycode(x.dpy, xkShift)), uint32(x.keycode(x.dpy, xkF10))
			x.key(x.dpy, shift, 1, 0)
			x.key(x.dpy, f10, 1, 0)
			x.settle()
			time.Sleep(900 * time.Millisecond) // the server repeats it after 660 ms
			x.key(x.dpy, f10, 0, 0)
			x.key(x.dpy, shift, 0, 0)
		}, "outer(1,29 key true)"},
		textStep{"focus the one that takes F10", focus(&hears), ""},
		textStep{"Shift+F10 there", presses(xkF10, xkShift), "view"},
		textStep{"the menu key there", presses(xkMenu), "outer(1,59 key true)"},
		textStep{"focus the first again", focus(&first), ""},
		textStep{"bind", func(*window, *xtest) { scope.Post(func() { bound.Set(true) }); time.Sleep(100 * time.Millisecond) }, ""},
		textStep{"Shift+F10 bound", presses(xkF10, xkShift), "binding"},
	)
}

// TestContextMenuKeyFocus opens a drawn menu with the menu key, whose first item takes the focus, and closes it with Escape, which gives the focus back.
func TestContextMenuKeyFocus(t *testing.T) {
	var target core.Ref
	var scope *core.Scope
	named := func(l *eventLog, name string) core.View {
		return core.View{OnFocus: func() { l.add("%s focus", name) }, OnBlur: func() { l.add("%s blur", name) }}
	}
	runTextSteps(t, "context-menu-focus", func(l *eventLog, cx *core.Scope) []core.Node {
		scope = cx
		v := named(l, "view")
		v.Ref, v.OnPress, v.Style = &target, func(core.PressEvent) {}, core.Style{Width: driver.Pt(120), Height: driver.Pt(30)}
		return []core.Node{base.ContextMenu{Trigger: v, Children: []core.Node{
			base.MenuItem{Children: []core.Node{core.Text{Content: "One"}}, OnSelect: func() { l.add("one") }},
			base.MenuItem{Children: []core.Node{core.Text{Content: "Two"}}, OnSelect: func() { l.add("two") }},
		}}}
	},
		textStep{"focus", func(*window, *xtest) { scope.Post(target.Focus); time.Sleep(100 * time.Millisecond) }, "view focus"},
		textStep{"the menu key", presses(xkMenu), "view blur"},
		textStep{"Escape", presses(0xff1b), "view focus"},
		textStep{"Shift+F10", presses(xkF10, xkShift), "view blur"},
		textStep{"Return on the first item", presses(0xff0d), "one view focus"},
		textStep{"the menu key once more", presses(xkMenu), "view blur"},
		textStep{"Down and Return", func(_ *window, x *xtest) { x.press(0xff54); x.press(0xff0d) }, "two view focus"},
	)
}
