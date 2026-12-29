package core

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ScreenTransitionEvent describes a screen entering or leaving its stack.
type ScreenTransitionEvent struct {
	// Closing is true for a pop, including a back gesture that later cancels.
	Closing bool
}

func (t *Tree) beginPageGesture(top *node) {
	if t.backPage == top {
		return
	}
	t.cancelPageGesture()
	if stack := top.screen.stack; stack != nil {
		if m := t.pageMotions[stack]; m != nil {
			t.endPageMotion(stack, m, true)
		}
	}
	t.backPage = top
	if fn := top.screen.screen.OnTransitionStart; fn != nil {
		t.within(top.owner, func() { fn(ScreenTransitionEvent{Closing: true}) })
	}
}

func (t *Tree) cancelPageGesture() {
	top := t.backPage
	t.backPage = nil
	if top != nil && !top.deleted {
		if fn := top.screen.screen.OnGestureCancel; fn != nil {
			t.within(top.owner, func() { fn(ScreenTransitionEvent{Closing: true}) })
		}
	}
}

// pageMotion lives on the stack, which outlives a page removed on pop.
type pageMotion struct {
	top *node
	// under is the page a push covers, which stays shown under the
	// pushed one until the motion ends, so a fade is a cross-fade and a
	// slide uncovers nothing; nil on a pop and under UIKit.
	under *node
	// leaving is the popped page a closing motion moves out over top,
	// retained without input until the motion ends; nil on a push and
	// under UIKit.
	leaving                                               *node
	scope                                                 *Scope
	done                                                  func()
	shader, native, shared, fade, slide, closing, started bool
	request                                               uint32
	from                                                  map[string]Bounds
	bound                                                 []*node
}

// Where the core moves pages, a pushed or popped ScreenDefault or ScreenSlide page slides from or to the trailing edge over 300 ms as NSH's desktops, web and Android's StackBox do, while the page underneath moves slideUnder of the stack's width the other way.
const (
	slideDuration = 300 * time.Millisecond
	slideUnder    = 0.25
)

var slideCurve = driver.Curve{X1: 0, Y1: 0, X2: 0.2, Y2: 1}

// pageMatches visits only this page's layout tree. A nested stack and an overlay have their own transitions.
func pageMatches(n *node, visit func(*node)) {
	for _, c := range n.children {
		if c.hoist != nil || c.isStack || c.screen != nil || c.style.Display == DisplayNone {
			continue
		}
		if c.match != "" {
			visit(c)
		}
		pageMatches(c, visit)
	}
}

func (t *Tree) beginPageMotion(stack, last, top, page *node, closing, shader, instant bool) {
	if page.screen.gesturePopped {
		return
	}
	s := page.screen.screen
	ev := ScreenTransitionEvent{Closing: closing}
	if start := s.OnTransitionStart; start != nil {
		t.after(stack, func() { start(ev) })
	}
	var done func()
	if end := s.OnTransitionEnd; end != nil {
		done = func() { end(ev) }
	}
	if instant {
		if done != nil {
			t.after(stack, done)
		}
		return
	}
	env := t.root.Env()
	native := env.hostUntracked() == OSIOS && top.screen.native
	shared := s.Animation == ScreenShared && !shader
	// A ScreenFade page cross-fades through the core where UIKit does not run the fade: a push fades in over the page underneath, and a pop fades the leaving page out over the one it uncovers.
	fade := s.Animation == ScreenFade && !shader && !native
	// UIKit's backend slides its pages itself, with a native header or without.
	slide := (s.Animation == ScreenDefault || s.Animation == ScreenSlide) && !shader && env.hostUntracked() != OSIOS && stack.frame.Size.Width > 0
	if env.reduce.GetUntracked() || !shader && (s.Animation == ScreenNone || !native && !shared && !fade && !slide) {
		if done != nil {
			t.after(stack, done)
		}
		return
	}
	if done == nil && !shared && !fade && !slide {
		return
	}
	m := &pageMotion{top: top, done: done, native: native, shared: shared, fade: fade, slide: slide, closing: closing, shader: shader}
	if t.pageMotions == nil {
		t.pageMotions = make(map[*node]*pageMotion)
	}
	t.pageMotions[stack] = m
	if !native && (shared || fade || slide) && !last.deleted && last.screen != nil {
		if closing {
			m.leaving = last
			t.setLeaving(last, true)
		} else {
			m.under = last
			t.setUnder(last, true)
		}
	}
	if shared {
		// Save the source before the next layout hides it. The destination is read after layout, including on a pop to an already mounted page.
		m.from = make(map[string]Bounds)
		pageMatches(last, func(n *node) {
			if t.heroShowing(n) {
				m.from[n.match] = t.surfaceBounds(n)
			}
		})
	}
}

// heroShowing reports whether n shows: laid out and not scrolled out of the scroll views around it. A shared element pairs only with a source that shows, so one scrolled away flies nothing.
func (t *Tree) heroShowing(n *node) bool {
	if !n.created || n.frame.Size.Width <= 0 || n.frame.Size.Height <= 0 {
		return false
	}
	own := t.surfaceBounds(n)
	for p := n.parent; p != nil; p = p.parent {
		if p.scroll == nil {
			continue
		}
		box := t.surfaceBounds(p)
		if own.Origin.X+own.Size.Width <= box.Origin.X || own.Origin.X >= box.Origin.X+box.Size.Width ||
			own.Origin.Y+own.Size.Height <= box.Origin.Y || own.Origin.Y >= box.Origin.Y+box.Size.Height {
			return false
		}
	}
	return true
}

// emitPageMotions binds the incoming views after layout and before emit computes their transformed overflow.
func (t *Tree) emitPageMotions() {
	for stack, m := range t.pageMotions {
		if m.started || m.shader {
			continue
		}
		m.started = true
		if m.native {
			// UIKit owns completion, including interruptions and changes without a slide.
			m.request = t.anim.wait(stack.owner, func(driver.Event) {
				t.endPageMotion(stack, m, true)
			})
			m.top.screen.transitionRequest = m.request
			t.mark(m.top)
		}
		if !m.shared && !m.fade && !m.slide {
			continue
		}
		t.within(stack.owner, func() { m.scope = stack.owner.Child() })
		t.within(m.scope, func() {
			progress := NewAnimatedValue(m.scope, 0)
			left := Sub(Constant(1), progress)
			if m.slide {
				// The trailing edge is the right in left-to-right text and the left in right-to-left.
				w := stack.frame.Size.Width
				if stack.rtl {
					w = -w
				}
				if m.closing {
					t.bindPageView(m, m.top, &AnimatedStyle{TranslateX: Mul(left, Constant(-w*slideUnder))})
					if m.leaving != nil {
						t.bindPageView(m, m.leaving, &AnimatedStyle{TranslateX: Mul(progress, Constant(w))})
					}
				} else {
					t.bindPageView(m, m.top, &AnimatedStyle{TranslateX: Mul(left, Constant(w))})
					if m.under != nil {
						t.bindPageView(m, m.under, &AnimatedStyle{TranslateX: Mul(progress, Constant(-w*slideUnder))})
					}
				}
				m.scope.StartAnimation(Timing(progress, 1, TimingConfig{Duration: slideDuration, Easing: BezierEasing(slideCurve)}), func(bool) {
					t.endPageMotion(stack, m, true)
				})
				return
			}
			if !m.native {
				if m.leaving != nil {
					opacity := Mul(left, Constant(m.leaving.style.Opacity.Value()))
					t.bindPageView(m, m.leaving, &AnimatedStyle{Opacity: opacity})
				} else {
					opacity := Mul(progress, Constant(m.top.style.Opacity.Value()))
					t.bindPageView(m, m.top, &AnimatedStyle{Opacity: opacity})
				}
			}
			if m.shared {
				other := m.under
				if m.leaving != nil {
					other = m.leaving
				}
				pageMatches(m.top, func(n *node) {
					from, ok := m.from[n.match]
					if !ok || n.frame.Size.Width <= 0 || n.frame.Size.Height <= 0 {
						return
					}
					delete(m.from, n.match)
					if other != nil {
						// The counterpart on the other page hides while its view flies between them.
						pageMatches(other, func(src *node) {
							if src.match == n.match {
								t.bindPageView(m, src, &AnimatedStyle{Opacity: Constant(0)})
							}
						})
					}
					to := t.surfaceBounds(n)
					x := from.Origin.X - to.Origin.X + (from.Size.Width-to.Size.Width)/2
					y := from.Origin.Y - to.Origin.Y + (from.Size.Height-to.Size.Height)/2
					t.bindPageView(m, n, &AnimatedStyle{
						TranslateX: Mul(left, Constant(x)),
						TranslateY: Mul(left, Constant(y)),
						ScaleX:     Add(progress, Mul(left, Constant(from.Size.Width/to.Size.Width))),
						ScaleY:     Add(progress, Mul(left, Constant(from.Size.Height/to.Size.Height))),
					})
				})
			}
			m.from = nil
			m.scope.StartAnimation(Timing(progress, 1, TimingConfig{Duration: 350 * time.Millisecond, Easing: BezierEasing(driver.KeyboardCurve)}), func(bool) {
				if !m.native {
					t.endPageMotion(stack, m, true)
				}
			})
		})
	}
}

func (t *Tree) bindPageView(m *pageMotion, n *node, style *AnimatedStyle) {
	if n.anim == nil {
		n.ownExtra().anim = &viewAnimation{}
	}
	n.anim.page = style
	t.mark(n)
	m.bound = append(m.bound, n)
}

func (t *Tree) endPageMotion(stack *node, m *pageMotion, notify bool) {
	if t.pageMotions[stack] != m {
		return
	}
	delete(t.pageMotions, stack)
	if m.request != 0 {
		delete(t.anim.waits, m.request)
	}
	for _, n := range m.bound {
		if !n.deleted && n.anim != nil {
			n.anim.page = nil
			if l := m.leaving; l != nil && l.screen.discarded && l.holds(n) {
				t.bindAnimated(n)
			} else {
				t.mark(n)
			}
		}
	}
	if u := m.under; u != nil && u.screen != nil {
		t.setUnder(u, false)
		if !stack.deleted {
			t.showTop(stack)
		}
	}
	if l := m.leaving; l != nil && l.screen != nil {
		t.setLeaving(l, false)
		if l.screen.discarded {
			t.releaseLeavingScreen(l)
		} else if !stack.deleted {
			t.showTop(stack)
		}
	}
	if m.scope != nil {
		m.scope.Dispose()
	}
	if notify && !stack.deleted && m.done != nil {
		if t.rt.committing {
			t.after(stack, m.done)
		} else {
			t.within(stack.owner, m.done)
		}
	}
}

// setUnder keeps page n shown under a push, without input, or lets it go.
func (t *Tree) setUnder(n *node, under bool) {
	n.screen.under = under
	t.keysChanged, t.backPlaces = true, nil
	t.pointerStyled, t.pointersMoved = true, true
	if !n.deleted {
		t.restyle(n)
	}
}

// setLeaving keeps popped page n shown over its stack while it exits, without input, or lets it go.
func (t *Tree) setLeaving(n *node, leaving bool) {
	n.screen.leaving = leaving
	t.keysChanged, t.backPlaces = true, nil
	t.pointerStyled, t.pointersMoved = true, true
	if !n.deleted && (!n.screen.discarded || leaving) {
		t.restyle(n)
	}
}

// holdLeavingScreen parks a removed top screen on its live stack so the next
// commit's navigate can animate its exit before deleting its native views.
func (t *Tree) holdLeavingScreen(n *node) bool {
	if t.closed || t.root.Disposed() || n.screen == nil || !n.created || n.screen.discarded {
		return false
	}
	stack := n.screen.stack
	if stack == nil || stack.deleted {
		return false
	}
	m := t.pageMotions[stack]
	if t.navTops[stack] != n && (m == nil || m.leaving != n) {
		return false
	}
	n.screen.popped = true
	n.screen.discarded = true
	t.discardedScreens++
	t.dropLeavingCommands(n)
	t.freezeLeavingNode(n, n)
	n.parent = stack
	addChild(stack, n)
	t.childrenChanged(stack)
	t.carry(n)
	t.keysChanged = true
	t.changed = true
	return true
}

func (t *Tree) dropLeavingCommands(root *node) {
	if len(t.commands) == 0 {
		return
	}
	for i := range slices.Backward(t.commands) {
		it := &t.commands[i]
		if it.ID == 0 {
			continue
		}
		n := t.nodes[it.ID]
		if n != nil && root.holds(n) && n.scroll != nil &&
			(it.Kind == driver.ItemScrollTo || it.Kind == driver.ItemScrollBy) {
			n.scroll.CancelLast()
		}
	}
	kept := t.commands[:0]
	for _, it := range t.commands {
		if it.ID != 0 {
			if n := t.nodes[it.ID]; n != nil && root.holds(n) {
				continue
			}
		}
		kept = append(kept, it)
	}
	clear(t.commands[len(kept):])
	t.commands = kept
}

// freezeLeavingNode detaches interactive, hoisted and reactive handles inside
// a removed screen while keeping its in-flow native views intact for its exit.
func (t *Tree) freezeLeavingNode(root, d *node) {
	if d.deleted {
		return
	}
	if t.focus == d {
		if d.created && t.blurredHidden != d {
			t.blurLeaving = append(t.blurLeaving, d.id)
		}
		t.blurRemoved(d, false)
		t.focus, t.blurredHidden, t.focusMoved = nil, nil, true
		if t.focusKeys() {
			t.keysChanged = true
		}
	} else if d.states&stateFocusWithin != 0 {
		t.focusMoved = true
	}
	if t.focusVisibleOn == d {
		t.focusVisibleOn = nil
	}
	if t.focusHint == d {
		t.focusHint = nil
	}
	if t.focusNoReveal == d {
		t.focusNoReveal = nil
	}
	if t.focusAsked == d {
		t.focusAsked = nil
	}
	if t.modalFocus == d {
		t.modalFocus = nil
	}
	if t.peeking == d {
		t.peeking = nil
	}
	if t.backPage == d {
		t.backPage = nil
	}
	if drag := t.drag; drag != nil {
		delete(drag.checked, d)
		if drag.source == d {
			t.finishViewDrag(false)
		} else if drag.target == d {
			drag.target = nil
		}
	}
	if t.pointerLock != nil && t.pointerLock.node == d {
		t.releasePointer(t.pointerLock, false)
	}
	t.discardTouch(d)
	if d.part.Focused {
		t.forgetFocusPart(d)
	}
	if d.ref != nil && d.ref.n == d {
		d.ref.n = nil
	}
	d.ref = nil
	if d != root {
		if m := t.pageMotions[d]; m != nil {
			t.endPageMotion(d, m, false)
		}
	}
	delete(t.navTops, d)
	delete(t.suspended, d)
	delete(t.devScrolls, d)
	delete(t.classParents, d)
	delete(t.peerParents, d)
	delete(t.containerReaders, d)
	delete(t.containers, d)
	delete(t.relationRoots, d)
	if _, ok := t.relationSources[d]; ok {
		delete(t.relationSources, d)
		t.relationScopes = nil
	}
	if d.nodeExtra != &zeroExtra {
		if d.endStop != nil {
			d.endStop()
			d.nodeExtra.endStop = nil
		}
		if d.placeholder != nil {
			d.nodeExtra.placeholder = nil
		}
		if d.tip != nil {
			for i, v := range slices.Backward(t.tipHovered) {
				if v == d {
					t.tipHovered = append(t.tipHovered[:i], t.tipHovered[i+1:]...)
				}
			}
		}
		if d.place != nil {
			d.place.unplace(d)
		}
	}
	if d.web != nil && t.webClose != nil {
		t.webClose(t, d)
	}
	if d.input != nil && d.input.suggest != nil {
		d.input.suggest.unbind(d)
		d.input.suggest = nil
	}
	kept := d.children[:0]
	for _, c := range d.children {
		if c.hoist != nil || c.accessory != nil || c.pip != nil {
			// Detached, it no longer leads to the view it is the tooltip of.
			t.noteTooltipChange(c)
			c.parent = nil
			t.discard(c)
			continue
		}
		kept = append(kept, c)
		t.freezeLeavingNode(root, c)
	}
	clear(d.children[len(kept):])
	d.children = kept
}

// releaseUnclaimedLeaving finishes discarding any parked screen on stack that
// navigate did not animate out.
func (t *Tree) releaseUnclaimedLeaving(stack *node) {
	if t.discardedScreens == 0 {
		return
	}
	var active *node
	if m := t.pageMotions[stack]; m != nil {
		active = m.leaving
	}
	var stale []*node
	for _, c := range stack.children {
		if c.screen != nil && c.screen.discarded && c != active {
			stale = append(stale, c)
		}
	}
	for _, c := range stale {
		t.releaseLeavingScreen(c)
	}
}

func (t *Tree) releaseLeavingScreen(n *node) {
	if n.parent != nil && !n.parent.deleted {
		t.detach(n)
	}
	if !n.deleted {
		t.discard(n)
	}
}

// inInactiveScreen reports whether n sits inside a screen that takes no input:
// covered under a push, popped or leaving.
func (t *Tree) inInactiveScreen(n *node) bool {
	if len(t.stacks) == 0 && t.discardedScreens == 0 {
		return false
	}
	for p := n; p != nil; p = p.parent {
		if p.screen != nil && (p.screen.under || p.screen.leaving || p.screen.popped) {
			return true
		}
		if p.hoist != nil {
			return false
		}
	}
	return false
}

// inDiscardedScreen reports whether n sits inside a removed screen whose views
// are retained only until its exit motion finishes.
func (t *Tree) inDiscardedScreen(n *node) bool {
	if t.discardedScreens == 0 {
		return false
	}
	for p := n; p != nil; p = p.parent {
		if p.screen != nil && p.screen.discarded {
			return true
		}
	}
	return false
}
