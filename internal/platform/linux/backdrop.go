//go:build linux && !android

package linux

import (
	"math"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Backdrop filters draw what the window drew behind a view through them,
// under its fill and clipped to its box: the surface is snapshotted up to
// the view, walking its ancestors directly as an effect's sample_backdrop
// does (backdropNode), and the node goes through GSK's blur and color
// matrix nodes. As GTK keeps each widget's render node until the widget
// draws again, every view with backdrop filters is queued to draw at the
// start of each frame (the frame clock's before-paint), so it follows what
// changed behind it. Snapshotting a backdrop for another view reuses the
// one each view last drew rather than snapshotting again.

var (
	cbBackdropBeforePaint uintptr
	backdropsBound        bool
)

func bindBackdrops() {
	if backdropsBound {
		return
	}
	backdropsBound = true
	bindEffects()
	if gtkWidgetGetFrameClock == nil {
		purego.RegisterLibFunc(&gtkWidgetGetFrameClock, gtkLib, "gtk_widget_get_frame_clock")
	}
	cbBackdropBeforePaint = newCallback(backdropBeforePaintCallback)
}

// attachBackdropClock connects the surface's frame clock to redraw backdrop
// views when the surface is mapped and has a frame clock.
func (w *window) attachBackdropClock() {
	if w.surface == 0 {
		return
	}
	bindBackdrops()
	if clock := gtkWidgetGetFrameClock(w.surface); clock != 0 && clock != w.backdropClock {
		if w.backdropClock != 0 && w.backdropClockHandler != 0 {
			gSignalHandlerDisconnect(w.backdropClock, w.backdropClockHandler)
			w.backdropClockHandler = 0
		}
		w.backdropClock = clock
		w.backdropClockHandler = gSignalConnect(clock, "before-paint", cbBackdropBeforePaint, w.handle)
	}
}

// snapshotBackdrop draws what is behind v through filters into snap,
// clipped to sh.
func (w *window) snapshotBackdrop(v *view, snap uintptr, sh *shape, filters []driver.Filter) {
	bindBackdrops()
	if w.backdrops == nil {
		w.backdrops = map[*view]uintptr{}
	}
	node, known := w.backdrops[v]
	if w.backdropStop == nil {
		n := w.backdropOf(v, sh, filters)
		if node != 0 {
			gskRenderNodeUnref(node)
		}
		node = n
		if node != 0 {
			w.attachBackdropClock()
			w.backdrops[v] = node
		} else {
			delete(w.backdrops, v)
		}
	} else if !known {
		w.backdrops[v] = 0
	}
	if node == 0 {
		return
	}
	sh.pushClip(snap)
	gtkSnapshotAppendNode(snap, node)
	gtkSnapshotPop(snap)
}

// backdropOf returns a new node of what the window drew behind v, in v's
// points, through filters: what lies within the blur's reach around v's
// box; 0 where there is nothing behind it.
func (w *window) backdropOf(v *view, sh *shape, filters []driver.Filter) uintptr {
	reach := float32(math.Ceil(3 * float64(backdropBlur(filters))))
	snap := gtkSnapshotNew()
	pops := pushFilters(snap, filters)
	gtkSnapshotPushClip(snap, &grapheneRect{-reach, -reach, sh.w + 2*reach, sh.h + 2*reach})
	ok := w.snapshotBehind(v, snap, reach)
	gtkSnapshotPop(snap)
	for range pops {
		gtkSnapshotPop(snap)
	}
	node := gtkSnapshotFreeToNode(snap)
	if !ok {
		if node != 0 {
			gskRenderNodeUnref(node)
		}
		return 0
	}
	return node
}

// backdropBlur is the widest blur among filters, as a standard deviation
// in points.
func backdropBlur(filters []driver.Filter) driver.Points {
	var blur driver.Points
	for _, f := range filters {
		switch f.Kind {
		case driver.FilterBlur:
			blur = max(blur, driver.Points(f.Amount))
		case driver.FilterDropShadow:
			blur = max(blur, f.Shadow.Blur)
		}
	}
	return blur
}

// snapshotBehind draws what the window (or v's popover, when host shows in one
// past its window) drew behind host into snap, in host's points: for the
// window, the surface's background reach points wider than the surface and the
// root view up to host; for a see-through popover, only what the popover's
// overlay drew behind host. It reports false where host has no backdrop.
func (w *window) snapshotBehind(host *view, snap uintptr, reach float32) bool {
	if p := w.popupContaining(host); p != nil {
		if p.v == nil || p.v.widget == 0 || host == p.v {
			return false
		}
		path, popupToHost, ok := backdropPath(p.v, host)
		if !ok {
			return false
		}
		gtkSnapshotSave(snap)
		defer gtkSnapshotRestore(snap)
		if t := gskMatrixTransform(0, popupToHost); t != 0 {
			gtkSnapshotTransform(snap, t)
			gskTransformUnref(t)
		}
		prevStop, prevPath, prevStopped := w.backdropStop, w.backdropPath, w.backdropStopped
		w.backdropStop, w.backdropPath, w.backdropStopped = host, path, false
		defer func() {
			w.backdropStop, w.backdropPath, w.backdropStopped = prevStop, prevPath, prevStopped
		}()
		gtkSnapshotSave(snap)
		if t := gskMatrixTransform(0, p.v.placedMatrix(0, 0)); t != 0 {
			gtkSnapshotTransform(snap, t)
			gskTransformUnref(t)
		}
		w.snapshotView(p.v, snap)
		gtkSnapshotRestore(snap)
		return true
	}
	root := w.view(w.root)
	if w.surface == 0 || root == nil || root.widget == 0 {
		return false
	}
	path, surfaceToHost, ok := backdropPath(root, host)
	if !ok {
		return false
	}
	gtkSnapshotSave(snap)
	defer gtkSnapshotRestore(snap)
	if t := gskMatrixTransform(0, surfaceToHost); t != 0 {
		gtkSnapshotTransform(snap, t)
		gskTransformUnref(t)
	}
	prevStop, prevPath, prevStopped := w.backdropStop, w.backdropPath, w.backdropStopped
	w.backdropStop, w.backdropPath, w.backdropStopped = host, path, false
	defer func() {
		w.backdropStop, w.backdropPath, w.backdropStopped = prevStop, prevPath, prevStopped
	}()
	rect := grapheneRect{-reach, -reach, float32(gtkWidgetGetWidth(w.surface)) + 2*reach, float32(gtkWidgetGetHeight(w.surface)) + 2*reach}
	c := rgba(background(root))
	gtkSnapshotAppendColor(snap, &c, &rect)
	if gtkWidgetGetParent(root.widget) == w.surface {
		gtkSnapshotSave(snap)
		if t := gskMatrixTransform(0, root.placedMatrix(0, 0)); t != 0 {
			gtkSnapshotTransform(snap, t)
			gskTransformUnref(t)
		}
		w.snapshotView(root, snap)
		gtkSnapshotRestore(snap)
	}
	return true
}

// isBackdropAncestor reports whether v lies strictly above an unreached
// backdrop capture target during snapshotBehind or snapshotBehindCluster.
func (w *window) isBackdropAncestor(v *view) bool {
	if v == nil {
		return false
	}
	if w.backdropTargets != nil {
		return w.backdropSubtree[v] > 0
	}
	return w.backdropPath[v] != nil
}

// hitBackdropStop reports whether child is a target backdrop host under parent,
// marking it reached and reporting whether parent has no remaining unreached
// backdrop targets in its subtree.
func (w *window) hitBackdropStop(parent, child *view) (hit, parentDone bool) {
	if child == nil {
		return false, false
	}
	if w.backdropTargets != nil {
		if !w.backdropTargets[child] {
			return false, false
		}
		delete(w.backdropTargets, child)
		for a := parent; a != nil; a = a.parent {
			n, ok := w.backdropSubtree[a]
			if !ok {
				break
			}
			if n <= 1 {
				delete(w.backdropSubtree, a)
			} else {
				w.backdropSubtree[a] = n - 1
			}
		}
		if len(w.backdropTargets) == 0 {
			w.backdropStopped = true
		}
		return true, w.backdropSubtree[parent] <= 0
	}
	if w.backdropStop != nil && child == w.backdropStop {
		w.backdropStopped = true
		return true, true
	}
	return false, false
}

// hitBackdropStopWidget is hitBackdropStop for a child GtkWidget handle c.
func (w *window) hitBackdropStopWidget(parent *view, c uintptr) (hit, parentDone bool) {
	if w.backdropTargets != nil {
		if r, ok := lookupWidget(c); ok && r.v != nil && !r.scrollContent {
			return w.hitBackdropStop(parent, r.v)
		}
		return false, false
	}
	if w.backdropStop != nil && c == w.backdropStop.widget {
		w.backdropStopped = true
		return true, true
	}
	return false, false
}

// snapshotBehindCluster draws container (either the surface root or an overlay
// popup root) once into snap, stopping each target branch at its host in hosts
// and ending as soon as all hosts have been reached. snap's coordinate space is
// container's parent/surface space (before container.placedMatrix).
func (w *window) snapshotBehindCluster(container *view, isPopup bool, hosts []*view, snap uintptr) bool {
	if container == nil || container.widget == 0 || len(hosts) < 2 {
		return false
	}
	if !isPopup && w.surface == 0 {
		return false
	}
	targets := make(map[*view]bool, len(hosts))
	subtree := make(map[*view]int, len(hosts)*4)
	for _, h := range hosts {
		if h == nil || h == container || targets[h] {
			return false
		}
		targets[h] = true
		found := false
		for p := h.parent; p != nil; p = p.parent {
			subtree[p]++
			if p == container {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	prevStop, prevPath, prevStopped := w.backdropStop, w.backdropPath, w.backdropStopped
	prevTargets, prevSubtree := w.backdropTargets, w.backdropSubtree
	w.backdropStop = hosts[0]
	w.backdropPath = nil
	w.backdropTargets = targets
	w.backdropSubtree = subtree
	w.backdropStopped = false
	defer func() {
		w.backdropStop, w.backdropPath, w.backdropStopped = prevStop, prevPath, prevStopped
		w.backdropTargets, w.backdropSubtree = prevTargets, prevSubtree
	}()
	if !isPopup {
		rect := grapheneRect{0, 0, float32(gtkWidgetGetWidth(w.surface)), float32(gtkWidgetGetHeight(w.surface))}
		c := rgba(background(container))
		gtkSnapshotAppendColor(snap, &c, &rect)
		if gtkWidgetGetParent(container.widget) != w.surface {
			return true
		}
	}
	gtkSnapshotSave(snap)
	if t := gskMatrixTransform(0, container.placedMatrix(0, 0)); t != 0 {
		gtkSnapshotTransform(snap, t)
		gskTransformUnref(t)
	}
	w.snapshotView(container, snap)
	gtkSnapshotRestore(snap)
	return true
}

// releaseBackdrop drops v's cached backdrop render node, if any.
func (w *window) releaseBackdrop(v *view) {
	if node, ok := w.backdrops[v]; ok {
		if node != 0 {
			gskRenderNodeUnref(node)
		}
		delete(w.backdrops, v)
	}
}

// clearBackdrops unrefs every cached backdrop render node and disconnects the
// frame clock's before-paint handler.
func (w *window) clearBackdrops() {
	if w.backdropClock != 0 && w.backdropClockHandler != 0 {
		gSignalHandlerDisconnect(w.backdropClock, w.backdropClockHandler)
	}
	w.backdropClock, w.backdropClockHandler = 0, 0
	for v, node := range w.backdrops {
		if node != 0 {
			gskRenderNodeUnref(node)
		}
		delete(w.backdrops, v)
	}
	w.backdrops = nil
}

// backdropBeforePaintCallback queues every view with backdrop filters to
// draw in the frame starting, forgetting those gone or without them.
func backdropBeforePaintCallback(clock, data uintptr) {
	w := windowOf(data)
	if w == nil || w.closing.Load() || clock != w.backdropClock {
		return
	}
	for v, node := range w.backdrops {
		if s := w.styleOf(v); v.deleted || v.widget == 0 || s.Effects == nil || len(s.Effects.BackdropFilters) == 0 {
			if node != 0 {
				gskRenderNodeUnref(node)
			}
			delete(w.backdrops, v)
			continue
		}
		gtkWidgetQueueDraw(v.widget)
	}
}
