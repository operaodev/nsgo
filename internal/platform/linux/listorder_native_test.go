//go:build linux && !android

package linux

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// Tab visits a list's rows in their order once a scroll handed its cells to other rows, and goes on from the place of a row that went.
func TestTabVisitsListRowsInOrder(t *testing.T) {
	const title = "nsgo-list-order"
	var list core.Ref
	var scroll func(row int)
	var remove func(id int)
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		ids := make([]int, 100)
		for i := range ids {
			ids[i] = i
		}
		rows, step := core.NewSignalFunc(cx, ids, nil), core.NewSignal(cx, "")
		cx.Effect(func() { cx.SetTitle(title + "|" + step.Get()) })
		scroll = func(row int) {
			cx.Post(func() {
				list.ScrollTo(core.Point{Y: core.Points(row * 50)}, false)
				step.Set(fmt.Sprint("scroll-", row))
			})
		}
		remove = func(id int) {
			cx.Post(func() {
				kept := []int(nil)
				for _, i := range rows.GetUntracked() {
					if i != id {
						kept = append(kept, i)
					}
				}
				rows.Set(kept)
				step.Set(fmt.Sprint("remove-", id))
			})
		}
		return core.List{
			Ref: &list, Style: core.Style{Height: core.Pt(400)}, EstimatedSize: 50, StickyHeaderIndices: []int{0, 34},
			Count: func() int { return len(rows.Get()) },
			Key:   func(i int) any { return rows.Get()[i] },
			Row: func(_ *core.Scope, row core.ListRow) core.Node {
				return core.View{Style: core.Style{Height: core.Pt(50)}, Focusable: func() bool { return true },
					TestIDFunc: func() string { return fmt.Sprint("row-", rows.Get()[row.Index()]) }}
			}}
	}, Options{Title: title, Width: 200, Height: 400})
	waitForTitle(t, w, title+"|")
	for _, row := range []int{10, 40, 36} {
		scroll(row)
		waitForTitle(t, w, fmt.Sprint(title, "|scroll-", row))
	}
	focused := func() string {
		if v := w.focusedView(); v != nil {
			return v.viewProps().TestID
		}
		return "nothing"
	}
	focus := func(id int) {
		for _, v := range w.views {
			if v != nil && !v.deleted && v.viewProps().TestID == fmt.Sprint("row-", id) {
				w.focusView(v)
			}
		}
		if got := focused(); got != fmt.Sprint("row-", id) {
			t.Fatalf("row %d does not take the focus, %s has it", id, got)
		}
	}
	w.onLoop(t, func() {
		if len(w.treeOrders) == 0 {
			t.Error("the window was not told of the order of the rows")
		}
		focus(37)
		for i := range 10 {
			want, back := 38+i, i >= 5
			if back {
				want = 41 - (i - 5)
			}
			if !w.tab(back) || focused() != fmt.Sprint("row-", want) {
				t.Fatalf("Tab, back %v, is on %s, want row %d", back, focused(), want)
			}
		}
	})
	for _, c := range []struct {
		row, want int
		back      bool
	}{{39, 38, true}, {40, 41, false}} {
		w.onLoop(t, func() { focus(c.row) })
		remove(c.row)
		waitForTitle(t, w, fmt.Sprint(title, "|remove-", c.row))
		w.onLoop(t, func() {
			if !w.tab(c.back) || focused() != fmt.Sprint("row-", c.want) {
				t.Errorf("from row %d's place, back %v, Tab is on %s, want row %d", c.row, c.back, focused(), c.want)
			}
		})
	}
}
