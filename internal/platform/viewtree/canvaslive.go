package viewtree

import (
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// LiveNode gives CanvasLiveChanges a backend's current views.
type LiveNode[V any] interface {
	comparable
	// CanvasDrawing is a canvas's drawing, nil before its first.
	CanvasDrawing() *driver.Drawing
	// AccessParent is the view around it, the zero V at the root.
	AccessParent() V
	// HidesAccess reports whether the backend keeps it and all in it out of the accessibility tree: its ElementsHidden, a modal covering it, or it not being shown.
	HidesAccess() bool
}

// accessHidden reports whether v or a view around it hides it from assistive technology.
func accessHidden[V LiveNode[V]](v V) bool {
	var none V
	for ; v != none; v = v.AccessParent() {
		if v.HidesAccess() {
			return true
		}
	}
	return false
}

// CanvasLive is a change of a canvas's live CanvasNodes that waits for the rest of its batch.
type CanvasLive[V LiveNode[V]] struct {
	id      driver.NodeID
	view    V
	changes []driver.CanvasLiveAnnouncement
}

// CanvasLiveChanges returns what batch b, not applied yet, changes in the live nodes of the canvases assistive technology sees. A canvas hidden until now has nothing to announce even when b shows it, as the core draws one that is not laid out only once it shows again, with all that changed meanwhile.
func CanvasLiveChanges[V LiveNode[V]](b *driver.MountBatch, view func(driver.NodeID) V) []CanvasLive[V] {
	var none V
	var live []CanvasLive[V]
	for i := range b.Items {
		it := &b.Items[i]
		if it.Kind != driver.ItemCanvas || it.Drawing == nil || len(it.Drawing.Nodes) == 0 {
			continue
		}
		v := view(it.ID)
		if v == none {
			continue
		}
		was := v.CanvasDrawing()
		if was == nil || slices.Equal(was.Nodes, it.Drawing.Nodes) {
			continue
		}
		if changes := driver.CanvasLiveChanges(was.Nodes, it.Drawing.Nodes); len(changes) > 0 && !accessHidden(v) {
			live = append(live, CanvasLive[V]{id: it.ID, view: v, changes: changes})
		}
	}
	return live
}

// AnnounceCanvasLive calls say with each change in live, once its batch is applied and its modals cover what they do, except in canvases the batch deleted or hid.
func AnnounceCanvasLive[V LiveNode[V]](live []CanvasLive[V], view func(driver.NodeID) V, say func(V, driver.CanvasLiveAnnouncement)) {
	for _, l := range live {
		if view(l.id) != l.view || accessHidden(l.view) {
			continue
		}
		for _, a := range l.changes {
			say(l.view, a)
		}
	}
}
