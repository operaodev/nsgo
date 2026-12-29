package viewtree

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

type liveView struct {
	parent  *liveView
	hides   bool
	drawing *driver.Drawing
}

func (v *liveView) CanvasDrawing() *driver.Drawing { return v.drawing }
func (v *liveView) AccessParent() *liveView        { return v.parent }
func (v *liveView) HidesAccess() bool              { return v.hides }

// A canvas's live changes are announced only when neither it nor a view around it is hidden, before its batch and after.
func TestCanvasLiveChanges(t *testing.T) {
	drawing := func(label string) *driver.Drawing {
		return &driver.Drawing{Nodes: []driver.CanvasNode{{ID: "score", Label: label, Live: driver.LiveRegionPolite}}}
	}
	root := &liveView{}
	page := &liveView{parent: root}
	canvas := &liveView{parent: page, drawing: drawing("0")}
	views := []*liveView{nil, root, page, canvas}
	view := func(id driver.NodeID) *liveView { return views[id] }
	draw := func(label string, during func()) (said []string) {
		d := drawing(label)
		live := CanvasLiveChanges(&driver.MountBatch{Items: []driver.MountItem{{Kind: driver.ItemCanvas, ID: 3, Drawing: d}}}, view)
		canvas.drawing = d
		if during != nil {
			during()
		}
		AnnounceCanvasLive(live, view, func(v *liveView, a driver.CanvasLiveAnnouncement) {
			if v != canvas {
				t.Errorf("announced for %v", v)
			}
			said = append(said, a.Text)
		})
		return said
	}
	check := func(when string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: announced %q, want %q", when, got, want)
		}
	}
	check("shown", draw("1", nil), "1")
	check("unchanged", draw("1", nil))
	for name, v := range map[string]*liveView{"itself": canvas, "its parent": page, "the root": root} {
		check(name+" hides with the change", draw(name+" 1", func() { v.hides = true }))
		check(name+" hidden", draw(name+" 2", nil))
		check(name+" shows with the change", draw(name+" 3", func() { v.hides = false }))
		check(name+" shown again", draw(name+" 3", nil))
		check(name+" shown, then changed", draw(name+" 4", nil), name+" 4")
	}
	check("deleted, its ID another view's", draw("5", func() { views[3] = &liveView{} }))
}
