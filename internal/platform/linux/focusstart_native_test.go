//go:build linux && !android

package linux

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// Tab and Shift+Tab go on from where the focused view was once it left the tree, rather than from the window's first stop.
func TestTabGoesOnFromTheRemovedView(t *testing.T) {
	const title = "nsgo-focus-start"
	var show func(gone string)
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		gone := core.NewSignal(cx, "")
		show = func(id string) { cx.Post(func() { gone.Set(id) }) }
		cx.Effect(func() { cx.SetTitle(title + "|" + gone.Get()) })
		stop := func(id string) core.Node {
			return core.Show{When: func() bool { return gone.Get() != id }, Then: func(*core.Scope) core.Node {
				style := core.Style{Width: core.Pt(100), Height: core.Pt(24)}
				if id == "field" {
					return core.Input{TestID: id, Style: style}
				}
				return core.View{TestID: id, Focusable: func() bool { return true }, Style: style}
			}, Else: func(*core.Scope) core.Node { return core.Text{Content: "done"} }}
		}
		return core.View{Children: []core.Node{
			stop("first"), stop("a"), stop("b"), stop("c"),
			core.View{Disabled: func() bool { return true }, Children: []core.Node{stop("off")}},
			stop("d"),
			core.View{FocusScope: true, Children: []core.Node{stop("in-1"), stop("in-2"), stop("in-3")}},
			stop("field"), stop("last"),
		}}
	}, Options{Title: title, Width: 240, Height: 400})
	waitForTitle(t, w, title+"|")
	for _, c := range []struct {
		focus, want string
		back        bool
	}{
		{focus: "b", want: "c"},
		{focus: "b", want: "a", back: true},
		{focus: "d", want: "in-1"},
		{focus: "d", want: "c", back: true},
		{focus: "last", want: "first"},
		{focus: "last", want: "field", back: true},
		{focus: "field", want: "last"},
		{focus: "field", want: "in-3", back: true},
		{focus: "in-1", want: "in-2"},
		{focus: "in-3", want: "in-1"},
	} {
		w.onLoop(t, func() {
			for _, v := range w.views {
				if v != nil && !v.deleted && v.viewProps().TestID == c.focus {
					w.focusView(v)
				}
			}
			if v := w.focusedView(); v == nil || v.viewProps().TestID != c.focus {
				t.Errorf("%s does not take the focus", c.focus)
			}
		})
		show(c.focus)
		waitForTitle(t, w, title+"|"+c.focus)
		w.onLoop(t, func() {
			if v := w.focusedView(); v != nil {
				t.Errorf("after %s left, %s took the focus by itself", c.focus, v.viewProps().TestID)
			}
			if !w.tab(c.back) || w.focusedView() == nil || w.focusedView().viewProps().TestID != c.want {
				t.Errorf("from %s's place, back %v, Tab does not reach %s", c.focus, c.back, c.want)
			}
		})
		show("")
		waitForTitle(t, w, title+"|")
	}
}
