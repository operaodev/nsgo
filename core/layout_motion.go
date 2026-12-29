package core

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// What the frames, inserts, deletes and matches of a commit animate on. Emitting them says nothing of it: once the rounds are over, resolveLayoutMotion gives each item its transition, so a backend only plays what an item carries.

// leavingView is the ItemDelete at item of a view whose parent the commit keeps: the top of a subtree it deletes.
type leavingView struct {
	item   int
	parent *node
}

// layoutAnimOf returns the layout animation that moves n, or nil: the tree's, which moves whatever the commit changes.
func (t *Tree) layoutAnimOf(*node) *LayoutAnimation { return t.layoutAnim }

// resolveLayoutMotion sets what the items of this commit animate on as their Payload. DevTools has it run after each round too, so it works out every item anew.
//
// A frame lands at once when its view is new, a modal or in a list's cell that now shows another row, whose old frame was that row's. Else it moves on the view's own transition (TransitionLayout, FollowTransition), else on its layout animation's Update, and else goes on with the motion the view may be in (driver.LayoutContinue), so what moves together stays together, unless the surface got another size. The top view of each subtree the commit adds appears on Create, that of each it deletes leaves on Delete, and a match moves on Update; modals do none of it. Reduced motion lands everything.
func (t *Tree) resolveLayoutMotion() {
	ongoing := t.commitStart.Before(t.layoutUntil) && !t.resized
	if !ongoing && t.layoutAnim == nil && len(t.transits) == 0 && !t.followersMove() || t.root.Env().reduce.GetUntracked() {
		return
	}
	var created map[NodeID]bool
	var replaced []NodeID // by a match, so hidden already
	leaving := t.leaving
	for i := range t.items {
		it := &t.items[i]
		var tr *LayoutTransition
		switch it.Kind {
		case driver.ItemCreate:
			if created == nil {
				created = map[NodeID]bool{}
			}
			created[it.ID] = true
			continue
		case driver.ItemInsert:
			if created[it.ID] && !created[it.Parent] {
				if n := t.node(it.ID); n != nil && n.kind != driver.KindModal {
					if a := t.layoutAnimOf(n); a != nil {
						tr = a.Create
					}
				}
			}
		case driver.ItemDelete:
			if len(leaving) > 0 && leaving[0].item == i {
				if a := t.layoutAnimOf(leaving[0].parent); a != nil && !created[it.ID] && !slices.Contains(replaced, it.ID) {
					tr = a.Delete
				}
				leaving = leaving[1:]
			}
			delete(created, it.ID)
		case driver.ItemMatch:
			if a := t.layoutAnimOf(t.node(it.ID)); a != nil {
				tr = a.Update
				t.noteLayoutMotion(tr)
				replaced = append(replaced, it.Before)
			}
		case driver.ItemFrame:
			n := t.node(it.ID)
			if created[it.ID] || n == nil || n.kind == driver.KindModal || t.showsAnotherRow(n) {
				break
			}
			if tr = t.frameTransition(n); tr != nil {
				t.noteLayoutMotion(tr)
			} else if ongoing {
				it.Payload = driver.LayoutContinue{}
				continue
			}
		default:
			continue
		}
		it.Payload = nil
		if tr != nil {
			it.Payload = tr
		}
	}
}

// frameTransition returns the transition a new frame of n moves on, or nil: n's own before its layout animation's.
func (t *Tree) frameTransition(n *node) *LayoutTransition {
	if f := n.follow; f != nil && f.moved != nil {
		return f.moved
	}
	if n.transit {
		return n.style.Transition.Layout()
	}
	if a := t.layoutAnimOf(n); a != nil {
		return a.Update
	}
	return nil
}

// followersMove reports whether a follower goes to another view on its FollowTransition in this commit.
func (t *Tree) followersMove() bool {
	for _, n := range t.followers {
		if n.follow.moved != nil {
			return true
		}
	}
	return false
}

// showsAnotherRow reports whether n is in a List cell that this commit gave another row.
func (t *Tree) showsAnotherRow(n *node) bool {
	for ; n != nil; n = n.parent {
		if n.reusedIn == t.commits {
			return true
		}
	}
	return false
}

// layoutMotionSlack is how much later than its own time a layout animation may be over, as the platform starts it when its batch arrives and again after a stalled first frame.
const layoutMotionSlack = 250 * time.Millisecond

// noteLayoutMotion records that a view may move on tr from this commit on.
func (t *Tree) noteLayoutMotion(tr *LayoutTransition) {
	if tr == nil {
		return
	}
	end := tr.End()
	if tr.Curve == LayoutSpring {
		// End is for a move of one point: a long one, or one that begins fast, takes up to about twice as long to settle.
		end *= 2
	}
	if until := t.commitStart.Add(end + layoutMotionSlack); until.After(t.layoutUntil) {
		t.layoutUntil = until
	}
}
