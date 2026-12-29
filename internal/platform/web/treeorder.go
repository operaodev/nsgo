//go:build js && wasm

package web

import (
	"cmp"
	"slices"
	"strconv"
	"syscall/js"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// stackCSS isolates a parent whose DOM order follows ItemTreeOrder while CSS
// z-index keeps its children in visual stacking order, and keeps an over-drawn
// border above those stacked children (below .nsgo-fx-out at 2147483647).
const stackCSS = `.nsgo-stack { isolation: isolate; }
.nsgo-stack.nsgo-over::after { z-index: 2147483646; }`

func (s *surface) ensureStackCSS() {
	if !s.stackCSS {
		s.stackCSS = true
		pageStyle(s.doc, "nsgo-stack", stackCSS)
	}
}

// stackHost is the element carrying .nsgo-stack: a scroll view's content box
// (so stacked cells and sticky headers stay below its edge bands, pinned bars
// and overlay scrollbar) or the view's own element otherwise.
func (v *view) stackHost() js.Value {
	if v.kind == driver.KindScroll {
		return v.content
	}
	return v.el
}

// setStackZ sets or clears v's inline z-index on its outer element.
func (v *view) setStackZ(z int) {
	if v.stackZ == z {
		return
	}
	v.stackZ = z
	val := ""
	if z > 0 {
		val = strconv.Itoa(z)
	}
	if out := v.outer(); out.Truthy() {
		out.Get("style").Call("setProperty", cssName("z-index"), val)
	}
}

func (s *surface) setStacked(p *view, on bool) {
	if p.stacked == on {
		return
	}
	p.stacked = on
	if on {
		s.stackedCount++
		s.ensureStackCSS()
		p.stackHost().Get("classList").Call("add", "nsgo-stack")
	} else {
		s.stackedCount--
		p.stackHost().Get("classList").Call("remove", "nsgo-stack")
	}
}

// markOrder queues parent p to have its DOM child order and stacking z-indices
// reconciled before focus/cover checks or the end of the mount batch.
func (s *surface) markOrder(p *view) {
	if p != nil && !p.stackDirty {
		p.stackDirty = true
		s.dirtyOrder = append(s.dirtyOrder, p)
	}
}

func (s *surface) flushOrder() {
	if len(s.dirtyOrder) == 0 {
		return
	}
	dirty := s.dirtyOrder
	s.dirtyOrder = nil
	for _, p := range dirty {
		p.stackDirty = false
		if s.view(p.id) == p {
			s.syncOrder(p)
		}
	}
}

// treeChildren returns v's native children in logical tree order.
func (v *view) treeChildren(s *surface) []*view {
	if s == nil || len(s.treeOrders) == 0 {
		return v.children
	}
	return driver.InTreeOrder(v.children, s.treeOrders[v], func(c *view) driver.NodeID { return c.id })
}

// childOuterID returns the NodeID of the view whose outer element is el (v.el
// or its sticky .nsgo-track wrapper), or 0 when el is not a view's outer node.
func childOuterID(el js.Value) driver.NodeID {
	if !el.Truthy() || el.Get("nodeType").Int() != 1 {
		return 0
	}
	if id := el.Get("nsgoID"); !id.IsUndefined() {
		return driver.NodeID(id.Int())
	}
	if id := el.Get("nsgoTrackID"); !id.IsUndefined() {
		return driver.NodeID(id.Int())
	}
	return 0
}

// syncOrder places p's non-pinned children in logical tree order in p.content
// with minimal state-preserving moves, while applying CSS z-index and
// isolation: isolate whenever visual stacking order differs from tree order.
func (s *surface) syncOrder(p *view) {
	want := p.treeChildren(s)
	reordered := !slices.Equal(want, p.children)
	s.setStacked(p, reordered)
	if reordered {
		z := 0
		for _, c := range p.children {
			if c.pinnedTrack {
				c.setStackZ(0)
				continue
			}
			z++
			c.setStackZ(z)
		}
	} else {
		for _, c := range p.children {
			c.setStackZ(0)
		}
	}

	host := p.content
	if !host.Truthy() {
		return
	}
	inHost := make([]*view, 0, len(want))
	for _, c := range want {
		if !c.pinnedTrack && c.outer().Truthy() {
			inHost = append(inHost, c)
		}
	}
	m := len(inHost)
	if m == 0 {
		return
	}
	wantPos := make(map[driver.NodeID]int, m)
	for i, c := range inHost {
		wantPos[c.id] = i
	}
	curOrder := make([]int, 0, m)
	inOrder := true
	for el := host.Get("firstElementChild"); el.Truthy(); el = el.Get("nextElementSibling") {
		id := childOuterID(el)
		if id == 0 {
			continue
		}
		idx, ok := wantPos[id]
		if !ok || !inHost[idx].outer().Equal(el) {
			continue
		}
		if idx != len(curOrder) {
			inOrder = false
		}
		curOrder = append(curOrder, idx)
	}
	if inOrder && len(curOrder) == m {
		return
	}

	keep := lisKeep(curOrder, m)
	anchor := js.Null()
	if p.fx != nil && p.fx.shown && p.fx.canvas.Truthy() && p.fx.canvas.Get("parentNode").Equal(host) {
		anchor = p.fx.canvas
	}
	for i := m - 1; i >= 0; i-- {
		el := inHost[i].outer()
		if !keep[i] {
			s.placeChild(host, el, anchor)
		}
		anchor = el
	}
}

// stackedContentView returns the stacked view whose child container is el, or
// nil when el's DOM child order already equals its visual paint order.
func (s *surface) stackedContentView(el js.Value) *view {
	if s == nil || s.stackedCount == 0 || !el.Truthy() {
		return nil
	}
	v := s.viewOf(el)
	if v == nil {
		if up := el.Get("parentElement"); up.Truthy() {
			v = s.viewOf(up)
		}
	}
	if v != nil && v.stacked && v.content.Equal(el) {
		return v
	}
	return nil
}

// isStackedChildNode reports whether n is the outer DOM element of one of p's
// non-pinned child views.
func (s *surface) isStackedChildNode(p *view, n js.Value) bool {
	id := childOuterID(n)
	if id == 0 {
		return false
	}
	c := s.view(id)
	return c != nil && c.parent == p && !c.pinnedTrack && c.outer().Equal(n)
}

// followingPaintSiblings returns cur's sibling elements that paint visually
// after (above) cur inside cur.parentElement.
func (s *surface) followingPaintSiblings(cur js.Value) []js.Value {
	parent := cur.Get("parentElement")
	if p := s.stackedContentView(parent); p != nil {
		idx := slices.IndexFunc(p.children, func(c *view) bool { return !c.pinnedTrack && c.outer().Equal(cur) })
		if idx >= 0 {
			var out []js.Value
			for _, c := range p.children[idx+1:] {
				if !c.pinnedTrack {
					if el := c.outer(); el.Truthy() && el.Get("parentNode").Equal(parent) {
						out = append(out, el)
					}
				}
			}
			return out
		}
	}
	var out []js.Value
	for sib := cur.Get("nextElementSibling"); sib.Truthy(); sib = sib.Get("nextElementSibling") {
		out = append(out, sib)
	}
	return out
}

// comparePaintOrder orders DOM elements a and b in visual paint order (back to front).
func (s *surface) comparePaintOrder(a, b js.Value) int {
	if a.Equal(b) {
		return 0
	}
	if s != nil && s.stackedCount > 0 {
		if a.Call("contains", b).Bool() {
			return -1
		}
		if b.Call("contains", a).Bool() {
			return 1
		}
		var chainA, chainB []js.Value
		for cur := a; cur.Truthy(); cur = cur.Get("parentElement") {
			chainA = append(chainA, cur)
			if s.host.Truthy() && cur.Equal(s.host) {
				break
			}
		}
		for cur := b; cur.Truthy(); cur = cur.Get("parentElement") {
			chainB = append(chainB, cur)
			if s.host.Truthy() && cur.Equal(s.host) {
				break
			}
		}
		ia, ib := len(chainA)-1, len(chainB)-1
		if ia >= 0 && ib >= 0 && chainA[ia].Equal(chainB[ib]) {
			for ia > 0 && ib > 0 && chainA[ia-1].Equal(chainB[ib-1]) {
				ia--
				ib--
			}
			lca := chainA[ia]
			childA, childB := chainA[ia-1], chainB[ib-1]
			if p := s.stackedContentView(lca); p != nil {
				pa := slices.IndexFunc(p.children, func(c *view) bool { return !c.pinnedTrack && c.outer().Equal(childA) })
				pb := slices.IndexFunc(p.children, func(c *view) bool { return !c.pinnedTrack && c.outer().Equal(childB) })
				if pa >= 0 && pb >= 0 {
					return cmp.Compare(pa, pb)
				}
			}
			a, b = childA, childB
		}
	}
	pos := a.Call("compareDocumentPosition", b).Int()
	if pos&4 != 0 { // DOCUMENT_POSITION_FOLLOWING: b follows a
		return -1
	}
	if pos&2 != 0 { // DOCUMENT_POSITION_PRECEDING: b precedes a
		return 1
	}
	return 0
}
