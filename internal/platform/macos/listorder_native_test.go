//go:build darwin && !ios

package macos

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// Tab visits a list's rows in their order once a scroll handed its cells to other rows, in a FocusScope, where the surface moves it, and outside one, where AppKit does.
func TestTabVisitsListRowsInOrder(t *testing.T) {
	for _, scope := range []bool{true, false} {
		t.Run(fmt.Sprint("scope ", scope), func(t *testing.T) { onMain(func() { tabVisitsListRowsInOrder(t, scope) }) })
	}
}

func tabVisitsListRowsInOrder(t *testing.T, scope bool) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))
	window := objc.ID(classWindow).Send(selAlloc).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(200, 400, 200, 400), uint(0), uint(2), false,
	)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()
	var list core.Ref
	var post *core.Scope
	ev := NewView(func(cx *core.Scope) core.Node {
		post = cx
		return core.View{FocusScope: scope, Children: []core.Node{core.List{
			Ref: &list, Style: core.Style{Height: core.Pt(400)}, EstimatedSize: 50, StickyHeaderIndices: []int{0, 34},
			Count: func() int { return 100 },
			Row: func(_ *core.Scope, row core.ListRow) core.Node {
				return core.View{Style: core.Style{Height: core.Pt(50)}, OnPress: func(core.PressEvent) {},
					TestIDFunc: func() string { return fmt.Sprint("row-", row.Index()) }}
			}}}}
	}, Options{Width: 200, Height: 400})
	defer ev.Close()
	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFront:"), objc.ID(0))
	find := func(row int) *view {
		for _, v := range ev.s.views {
			if v != nil && v.viewProps().TestID == fmt.Sprint("row-", row) {
				return v
			}
		}
		return nil
	}
	if !pumpAppUntil(func() bool { return find(7) != nil }, 3*time.Second) {
		t.Fatal("the list did not mount")
	}
	for _, to := range []int{10, 40, 36} {
		post.Post(func() { list.ScrollTo(core.Point{Y: core.Points(to * 50)}, false) })
		if !pumpAppUntil(func() bool { return find(to) != nil && find(to+7) != nil }, 3*time.Second) {
			t.Fatalf("the scroll to row %d did not show its rows", to)
		}
	}
	// The cells must be out of order for the test to say anything.
	order := []driver.NodeID(nil)
	for _, ids := range ev.s.treeOrders {
		order = ids
	}
	if order == nil {
		t.Fatal("the surface was not told of the order of the rows")
	}
	name := func() string {
		if v := views[ev.s.firstResponder()]; v != nil {
			return v.viewProps().TestID
		}
		return "nothing"
	}
	find(37).focus()
	for step := range 10 {
		want, backward := 38+step, step >= 5
		if backward {
			want = 41 - (step - 5)
		}
		if !ev.s.tab(ev.s.firstResponder(), backward) {
			t.Fatalf("Tab stopped before row %d", want)
		}
		if got := name(); got != fmt.Sprint("row-", want) {
			t.Fatalf("Tab, backward %v, landed on %q, want row %d", backward, got, want)
		}
	}
}
