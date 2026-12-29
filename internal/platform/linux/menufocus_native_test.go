//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestTypingGoesOnAfterABarMenu opens a menu of the bar with the pointer and the keyboard and closes it each way a user does, or only passes over the bar: what is typed next goes to the field that had the focus, at its caret.
func TestTypingGoesOnAfterABarMenu(t *testing.T) {
	for _, multiline := range []bool{false, true} {
		for _, c := range []struct {
			name string
			do   func(x *xtest, bar, item func() (int, int))
			want string
		}{
			{"Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.press(xkEsc)
			}, "abxcd"},
			{"Escape with a selection", func(x *xtest, bar, _ func() (int, int)) {
				x.w.onLoop(x.t, func() { x.w.selectRange(testInput(x.w, "field"), driver.TextRange{Start: 1, End: 3}) })
				x.clickAt(bar())
				x.press(xkEsc)
			}, "axd"},
			{"a press on the empty window", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.click(300, 250, 1)
			}, "abxcd"},
			{"a press on the bar's item", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.clickAt(bar())
			}, "abxcd"},
			{"an item pressed", func(x *xtest, bar, item func() (int, int)) {
				x.clickAt(bar())
				x.clickAt(item())
			}, "abxcd"},
			{"an item by the keyboard", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.press(xkRet)
			}, "abxcd"},
			{"F10 then Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.press(xkF10)
				time.Sleep(150 * time.Millisecond)
				x.press(xkEsc)
			}, "abxcd"},
			// The first menu's end takes the focus from the bar just as the next one shows.
			{"F10 and Right then Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.press(xkF10)
				x.arrowToMenu(xkRight, 1)
				x.press(xkEsc)
			}, "abxcd"},
			{"F10, Right and Left then Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.press(xkF10)
				x.arrowToMenu(xkRight, 1)
				x.arrowToMenu(xkLeft, 0)
				x.press(xkEsc)
			}, "abxcd"},
			{"a menu clicked open, Right then Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.move(300, 250)
				x.arrowToMenu(xkRight, 1)
				x.press(xkEsc)
			}, "abxcd"},
			// Before GTK 4.22 a menu that closes says the pointer entered a title, though it rests (#6736).
			{"the pointer on the title, Right then Escape", func(x *xtest, bar, _ func() (int, int)) {
				x.clickAt(bar())
				x.arrowToMenu(xkRight, 1)
				x.press(xkEsc)
			}, "abxcd"},
			{"the pointer on the title, arrows, then the next title", func(x *xtest, bar, _ func() (int, int)) {
				px, py := bar()
				x.clickAt(px, py)
				for range 2 {
					x.arrowToMenu(xkRight, 1)
					x.arrowToMenu(xkLeft, 0)
				}
				x.moveToMenu(px+titleWidth(x), py, 1)
				x.arrowToMenu(xkLeft, 0)
				x.arrowToMenu(xkRight, 1)
				x.moveToMenu(px, py, 0)
				x.press(xkEsc)
			}, "abxcd"},
			// Down passes the menu's first item for Select All. The pointer stays clear of the menu, whose item under it GTK would select.
			{"Select All by the keyboard in the next menu", func(x *xtest, bar, _ func() (int, int)) {
				x.move(300, 250)
				x.press(xkF10)
				x.arrowToMenu(xkRight, 1)
				x.press(xkDown)
				x.press(xkRet)
			}, "x"},
			{"the pointer to the next menu then Escape", func(x *xtest, bar, _ func() (int, int)) {
				px, py := bar()
				x.clickAt(px, py)
				x.moveToMenu(px+titleWidth(x), py, 1)
				x.moveToMenu(px, py, 0)
				x.moveToMenu(px+titleWidth(x), py, 1)
				x.press(xkEsc)
			}, "abxcd"},
			{"the pointer passing over the bar", func(x *xtest, bar, _ func() (int, int)) {
				px, py := bar()
				x.move(px, py)
				time.Sleep(150 * time.Millisecond)
				x.move(300, 250)
			}, "abxcd"},
			{"F10 then a press on the empty window", func(x *xtest, bar, _ func() (int, int)) {
				x.press(xkF10)
				time.Sleep(150 * time.Millisecond)
				x.click(300, 250, 1)
			}, "abxcd"},
			{"Escape twice", func(x *xtest, bar, _ func() (int, int)) {
				for range 2 {
					x.clickAt(bar())
					x.press(xkEsc)
				}
			}, "abxcd"},
			{"Select All pressed", func(x *xtest, bar, item func() (int, int)) {
				x.clickAt(bar())
				px, py := item()
				x.clickAt(px, py+menuRow(x))
			}, "x"},
		} {
			name := c.name
			if multiline {
				name += " over lines"
			}
			t.Run(name, func(t *testing.T) {
				w, x := inputWindow(t, "menu-focus", func(cx *core.Scope) []core.Node {
					cx.SetApplicationMenu([]core.MenuItem{{Label: "Edit", Items: []core.MenuItem{{Label: "Own", OnSelect: func() {}}, {Role: core.MenuSelectAll}}}, {Label: "More", Items: []core.MenuItem{{Label: "Other", OnSelect: func() {}}, {Role: core.MenuSelectAll}}}})
					style := core.Style{Width: driver.Pt(300), Height: driver.Pt(40)}
					return []core.Node{core.Input{TestID: "other", DefaultValue: "other", Style: style}, core.Input{TestID: "field", DefaultValue: "abcd", Multiline: multiline, Style: style}}
				})
				center := func(widget uintptr) (px, py int) {
					w.onLoop(t, func() {
						native, surface := gtkWidgetGetNative(widget), uintptr(0)
						surface = gtkNativeGetSurface(native)
						var p graphenePoint
						gtkWidgetComputePoint(widget, native, &graphenePoint{float32(gtkWidgetGetWidth(widget)) / 2, float32(gtkWidgetGetHeight(widget)) / 2}, &p)
						var tx, ty float64
						gtkNativeGetSurfaceTransform(native, &tx, &ty)
						var rx, ry int32
						var child uintptr
						x.translate(x.dpy, x.gdkX11SurfaceXID(surface), x.root(x.dpy), 0, 0, &rx, &ry, &child)
						px, py = int((float64(rx-x.originX))/x.scale+tx+float64(p.x)), int((float64(ry-x.originY))/x.scale+ty+float64(p.y))
					})
					return px, py
				}
				bar := func() (int, int) { return center(gtkWidgetGetFirstChild(w.menuBar)) }
				item := func() (int, int) {
					var row uintptr
					w.onLoop(t, func() { row = firstMenuButton(barMenu(w, 0)) })
					return center(row)
				}
				x.click(150, 60, 1)
				w.onLoop(t, func() { w.selectRange(testInput(w, "field"), driver.TextRange{Start: 2, End: 2}) })
				c.do(x, bar, item)
				time.Sleep(200 * time.Millisecond)
				x.settle()
				x.press('x')
				w.onLoop(t, func() {
					if got := w.editorText(testInput(w, "field")); got != c.want {
						t.Errorf("the field holds %q, want %q; %s", got, c.want, focusName(w))
					}
					if got := w.editorText(testInput(w, "other")); got != "other" {
						t.Errorf("the other field holds %q", got)
					}
					if w.inMenu(gtkWindowGetFocus(w.win)) {
						t.Errorf("the bar has the focus; %s", focusName(w))
					}
				})
			})
		}
	}
}

const xkF10, xkDown = 0xffc7, 0xff54

func (x *xtest) clickAt(px, py int) { x.click(px, py, 1); time.Sleep(150 * time.Millisecond) }

// arrowToMenu goes to the bar's menu i with an arrow key.
func (x *xtest) arrowToMenu(arrow uint, i int) {
	x.t.Helper()
	time.Sleep(150 * time.Millisecond)
	x.press(arrow)
	time.Sleep(150 * time.Millisecond)
	x.wantMenu(i)
}

// moveToMenu moves the pointer to a title, whose menu i opens.
func (x *xtest) moveToMenu(px, py, i int) {
	x.t.Helper()
	x.move(px, py)
	time.Sleep(150 * time.Millisecond)
	x.wantMenu(i)
}

// titleWidth is the width of the bar's first title, from whose middle it reaches into the next.
func titleWidth(x *xtest) (width int) {
	x.w.onLoop(x.t, func() { width = int(gtkWidgetGetWidth(gtkWidgetGetFirstChild(x.w.menuBar))) })
	return width
}

// wantMenu checks that the bar's menu i alone shows, with the focus in it.
func (x *xtest) wantMenu(i int) {
	x.t.Helper()
	x.w.onLoop(x.t, func() {
		focus := gtkWindowGetFocus(x.w.win)
		for m := range 2 {
			menu := barMenu(x.w, m)
			if shown := gtkWidgetGetVisible(menu) != 0; shown != (m == i) {
				x.t.Errorf("menu %d shows = %v, want menu %d alone", m, shown, i)
			}
			if m == i && !hasAncestor(focus, menu) {
				x.t.Errorf("menu %d lacks the focus; %s", m, focusName(x.w))
			}
		}
	})
}

func hasAncestor(widget, ancestor uintptr) bool {
	for ; widget != 0; widget = gtkWidgetGetParent(widget) {
		if widget == ancestor {
			return true
		}
	}
	return false
}

func menuRow(x *xtest) (h int) {
	x.w.onLoop(x.t, func() { h = int(gtkWidgetGetHeight(firstMenuButton(barMenu(x.w, 0)))) })
	return h
}

// firstMenuButton is the first item GTK shows in popover, a menu.
func firstMenuButton(widget uintptr) uintptr {
	if goString(gtkWidgetGetCSSName(widget)) == "modelbutton" {
		return widget
	}
	for c := gtkWidgetGetFirstChild(widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		if b := firstMenuButton(c); b != 0 {
			return b
		}
	}
	return 0
}

// focusName says what has the focus, for a failure.
func focusName(w *window) string {
	f := gtkWindowGetFocus(w.win)
	if f == 0 {
		return "nothing has the focus"
	}
	return "the focus is on a " + goString(gtkWidgetGetCSSName(f))
}
