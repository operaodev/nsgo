//go:build linux && !android

package linux

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// entryCaretX is where GTK would draw v's caret at character n, from the field's left edge.
func entryCaretX(v *view, n int) float32 {
	var strong, weak grapheneRect
	gtkTextComputeCursorExtents(gtkEditableGetDelegate(v.entry), uintptr(n), &strong, &weak)
	return strong.x
}

// A one-line field without the focus shows the start of a long value, wherever the caret the app knows is, and a press finds the letters it shows.
func TestEntryRestsAtItsStart(t *testing.T) {
	value := strings.Repeat("wide words ", 20)
	var a, b core.Ref
	var text *core.Signal[string]
	var scope *core.Scope
	do := func(fn func()) func(*window, *xtest) {
		return func(w *window, x *xtest) { scope.Post(fn); x.settle() }
	}
	// shows checks that field name shows its start (or not) and that the backend knows the selection.
	shows := func(name string, start bool, from, to int) func(*window, *xtest) {
		return func(w *window, x *xtest) {
			t.Helper()
			ok := func() (ok bool) {
				w.onLoop(t, func() {
					v := testInput(w, name)
					s, e := w.selection(v)
					ok = (entryCaretX(v, 0) >= 0) == start && s == from && e == to
				})
				return ok
			}
			for deadline := time.Now().Add(3 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					w.onLoop(t, func() {
						v := testInput(w, name)
						s, e := w.selection(v)
						t.Errorf("%s: the first letter is at %v and the selection %d-%d; want the start shown %v and %d-%d", name, entryCaretX(v, 0), s, e, start, from, to)
					})
					return
				}
			}
		}
	}
	runTextSteps(t, "input-rest", func(l *eventLog, cx *core.Scope) []core.Node {
		scope = cx
		text = core.NewSignal(cx, value)
		field := func(name string, in core.Input) core.Node {
			n := loggedInput(l, name, in)
			n.OnKeyPress, n.OnFocus, n.OnBlur, n.OnPaste = nil, nil, nil, nil
			n.OnChange = func(s string) { l.add("%s:change(%d)", name, len(s)) }
			return n
		}
		return []core.Node{field("a", core.Input{DefaultValue: value, Ref: &a}), field("b", core.Input{Value: text.Get, Ref: &b})}
	},
		textStep{"mounted", shows("a", true, 220, 220), ""},
		textStep{"Ref.InsertText without the focus", do(func() { a.InsertText("!") }), "a:change(221) a:sel(221-221)"},
		textStep{"after InsertText", shows("a", true, 221, 221), ""},
		textStep{"Ref.SetSelection without the focus", do(func() { a.SetSelection(100, 100) }), ""},
		textStep{"after SetSelection", func(w *window, x *xtest) {
			shows("a", true, 100, 100)(w, x)
			w.onLoop(t, func() {
				if v := testInput(w, "a"); accessText.fields[v.entry] == v && accessTextCaret(v.entry) != 100 {
					t.Errorf("AT-SPI has the caret at %d, want 100", accessTextCaret(v.entry))
				}
			})
		}, ""},
		textStep{"InsertText at the caret set", do(func() { a.InsertText("??") }), "a:change(223) a:sel(102-102)"},
		textStep{"after the second InsertText", func(w *window, x *xtest) {
			shows("a", true, 102, 102)(w, x)
			w.onLoop(t, func() {
				if got := w.editorText(testInput(w, "a")); got != value[:100]+"??"+value[100:]+"!" {
					t.Errorf("the text is %q", got)
				}
			})
		}, ""},
		textStep{"a click on the first letter", clicks(1, 15, 1), "a:sel(0-0)"},
		textStep{"after the click", shows("a", true, 0, 0), ""},
		textStep{"End", presses(xkEnd), "a:sel(223-223)"},
		textStep{"the caret shows with the focus", shows("a", false, 223, 223), ""},
		textStep{"another field takes the focus", do(func() { b.Focus() }), ""},
		textStep{"after the blur", shows("a", true, 223, 223), ""},
		textStep{"the focused field shows its caret", shows("b", false, 220, 220), ""},
		textStep{"GTK's menu on the field without the focus", func(w *window, x *xtest) {
			x.move(100, 15)
			x.down(3)
			x.up(3)
			shows("a", false, 223, 223)(w, x)
			w.onLoop(t, func() {
				if v := testInput(w, "a"); w.resting[v] != nil {
					t.Error("the field rests under its menu, whose items act at GTK's caret")
				}
			})
			x.press(xkEsc)
			shows("a", false, 223, 223)(w, x)
		}, ""},
		textStep{"the focus comes back with a selection", do(func() { a.Focus(); a.SetSelection(150, 160) }), ""},
		textStep{"with the selection", shows("a", false, 150, 160), ""},
		textStep{"a new value without the focus", do(func() { text.Set(value + "more") }), ""},
		textStep{"after the new value", shows("b", true, 224, 224), ""},
		textStep{"Shift and a click go on from the caret", func(w *window, x *xtest) {
			x.key(x.dpy, uint32(x.keycode(x.dpy, xkShift)), 1, 0)
			x.click(1, 45, 1)
			x.key(x.dpy, uint32(x.keycode(x.dpy, xkShift)), 0, 0)
			x.settle()
			w.onLoop(t, func() {
				if s, e := w.selection(testInput(w, "b")); s != 0 || e != 224 {
					t.Errorf("Shift and a click selected %d-%d, want 0-224", s, e)
				}
			})
		}, "-"},
		textStep{"leaving a whole selection", do(func() { b.Blur() }), "-"},
		textStep{"its start shows", shows("b", true, 0, 224), ""},
	)
}

// A paste, an undo and a menu's focus act at the caret the user knows.
func TestEntryAtRestEditsAtItsCaret(t *testing.T) {
	var a core.Ref
	var scope *core.Scope
	runTextSteps(t, "input-rest-edit", func(l *eventLog, cx *core.Scope) []core.Node {
		scope = cx
		in := loggedInput(l, "a", core.Input{DefaultValue: "abcdef", Ref: &a})
		in.OnKeyPress, in.OnPaste, in.OnSelectionChange = nil, nil, nil
		return []core.Node{in}
	},
		textStep{"Ref.Paste without the focus", func(w *window, x *xtest) {
			w.onLoop(t, func() { w.setClipboard("XY") })
			scope.Post(func() { a.SetSelection(3, 3); a.Paste() })
			x.settle()
		}, `a:change("abcXYdef")`},
		textStep{"at rest again", func(w *window, x *xtest) {
			w.onLoop(t, func() {
				v := testInput(w, "a")
				if s, e := w.selection(v); w.resting[v] == nil || s != 5 || e != 5 {
					t.Errorf("after the paste the selection is %d-%d, at rest %v; want 5-5 at rest", s, e, w.resting[v] != nil)
				}
			})
		}, ""},
		textStep{"Ref.SelectAll, then Cut", func(w *window, x *xtest) { scope.Post(func() { a.SelectAll(); a.Cut() }); x.settle() }, `a:change("")`},
	)
}

// A one-line field aligns by its direction whatever its letters, with GTK before 4.18 too.
func TestEntryAlignsByItsDirection(t *testing.T) {
	const width, inset = 300, 30
	type side struct {
		name string
		in   core.Input
		want string // where the text is: left or right
	}
	rtl := core.Style{LayoutDirection: core.DirectionRTL}
	ltr := core.Style{LayoutDirection: core.DirectionLTR}
	rtlEnd := rtl
	rtlEnd.TextAlign = core.TextAlignEnd
	sides := []side{
		{"Latin, right to left", core.Input{DefaultValue: "text", Style: rtl}, "right"},
		{"Hebrew, left to right", core.Input{DefaultValue: "שלום", Style: ltr}, "left"},
		{"digits, right to left", core.Input{DefaultValue: "123", Style: rtl}, "right"},
		{"mixed, right to left", core.Input{DefaultValue: "12 ab שלום", Style: rtl}, "right"},
		{"masked, right to left", core.Input{DefaultValue: "text", Masked: true, Style: rtl}, "right"},
		{"at the end, right to left", core.Input{DefaultValue: "text", Style: rtlEnd}, "left"},
		{"empty, right to left", core.Input{Placeholder: "hint", Style: rtl}, "right"},
	}
	w, x := inputWindow(t, "input-side", func(cx *core.Scope) []core.Node {
		var nodes []core.Node
		for _, s := range sides {
			s.in.TestID = s.name
			s.in.Style.Width, s.in.Style.Height, s.in.Style.FontSize = driver.Pt(width), driver.Pt(30), 16
			nodes = append(nodes, s.in)
		}
		return nodes
	})
	check := func(when string) {
		t.Helper()
		x.settle()
		w.onLoop(t, func() {
			for _, s := range sides {
				v := testInput(w, s.name)
				n := len([]rune(w.editorText(v)))
				lo, hi := entryCaretX(v, 0), entryCaretX(v, 0)
				for i := 1; i <= n; i++ {
					lo, hi = min(lo, entryCaretX(v, i)), max(hi, entryCaretX(v, i))
				}
				if s.want == "left" && lo > inset || s.want == "right" && hi < width-inset {
					t.Errorf("%s: %s stands from %v to %v of %d, want it at the %s", when, s.name, lo, hi, width, s.want)
				}
				if label := entryPlaceholder(v.entry); label != 0 && gtkLabelGetXalign(label) != 0 && s.in.Style.TextAlign != core.TextAlignEnd {
					t.Errorf("%s: the placeholder of %s has xalign %v", when, s.name, gtkLabelGetXalign(label))
				}
			}
		})
	}
	check("mounted")
	for i, s := range sides {
		x.click(150, 15+30*i, 1)
		check("with the focus in " + s.name)
	}
	x.click(150, 15, 1)
	x.typeText("z")
	check("typed")
	x.press('a', xkControl)
	x.press(xkBack)
	check("emptied")
	x.typeText("5")
	check("a digit typed")
}

func testInput(w *window, id string) *view {
	for _, v := range w.views {
		if v != nil && !v.deleted && v.kind == driver.KindInput && v.viewProps().TestID == id {
			return v
		}
	}
	return nil
}
