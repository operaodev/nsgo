package core

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// A scroll that reuses a list's cells tells the platform the order of the rows once a commit, and moves no native views for it.
func TestScrollSendsTheRowOrderWithoutInserts(t *testing.T) {
	for _, takes := range []bool{false, true} {
		h := newHost(t, Size{Width: 200, Height: 400}, func(*Scope) Node {
			return List{Style: Style{Height: Pt(400)}, EstimatedSize: 50, Header: View{Style: Style{Height: Pt(50)}}, Footer: View{Style: Style{Height: Pt(50)}}, Count: func() int { return 1000 },
				Row: func(*Scope, ListRow) Node { return View{Style: Style{Height: Pt(50)}} }}
		})
		h.tree.SetEnvironment(Environment{OS: OSLinux, TreeOrder: takes})
		h.commit()
		var list *node
		for _, n := range h.tree.nodes {
			if n != nil && n.list != nil {
				list = n
			}
		}
		native := func() (ids []NodeID) {
			for _, c := range list.sent.children {
				ids = append(ids, c.id)
			}
			return ids
		}
		scroll := func(y Points) *driver.MountBatch {
			h.tree.Dispatch(driver.Event{Kind: driver.EventScroll, ID: list.id, Point: Point{Y: y}})
			return h.commit()
		}
		// The cells a scroll at this pace needs are all made by now.
		for y := Points(0); y < 2000; y += 25 {
			scroll(y)
		}
		before := native()
		orders := 0
		for i := range 160 {
			y := 2000 + Points(i)*25
			if i >= 80 {
				y = 6000 - Points(i)*25
			}
			b := scroll(y)
			if k := kinds(b); k[driver.ItemInsert] != 0 || k[driver.ItemRemove] != 0 || k[driver.ItemTreeOrder] > 1 {
				t.Fatalf("a scroll to %v sends %d inserts, %d removals and %d orders", y, k[driver.ItemInsert], k[driver.ItemRemove], k[driver.ItemTreeOrder])
			}
			for _, it := range b.Items {
				if it.Kind != driver.ItemTreeOrder {
					continue
				}
				orders++
				order := it.TreeOrder()
				if len(order) == 0 {
					order = native()
				}
				at, footer := -1, false
				for _, id := range driver.InTreeOrder(native(), order, func(id NodeID) NodeID { return id }) {
					if id == list.list.extras[extraFooter].id {
						footer = true
					}
					for row, c := range list.list.byIndex {
						if c.node.id != id {
							continue
						}
						if footer {
							t.Fatalf("after a scroll to %v row %d comes after the footer", y, row)
						}
						if row < at {
							t.Fatalf("after a scroll to %v row %d comes after row %d", y, row, at)
						}
						at = row
					}
				}
			}
		}
		if !slices.Equal(native(), before) {
			t.Error("the scroll moved native views")
		}
		if (orders > 0) != takes {
			t.Errorf("TreeOrder %v: the scroll sent %d orders", takes, orders)
		}
	}
}
