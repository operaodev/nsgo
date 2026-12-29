package tui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// While nothing has the focus, Tab and Shift+Tab go on from the place of a view that had it (driver.ItemFocusStart).
func TestTabGoesOnFromTheFocusStart(t *testing.T) {
	for _, c := range []struct {
		start, in driver.NodeID
		back      bool
		want      driver.NodeID
	}{
		{2, 1, false, 3},
		{2, 1, true, 2},
		{3, 1, false, 2}, // past the last stop
		{1, 1, true, 3},  // before the first
		{0, 0, false, 2},
		{0, 0, true, 3},
	} {
		tr, _ := fixture()
		tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{{Kind: driver.ItemFocusStart, ID: c.start, Parent: c.in}}})
		if tr.tab(c.back); tr.focus != tr.views[c.want] {
			t.Errorf("after view %d, back %v: Tab does not reach view %d", c.start, c.back, c.want)
		}
	}
	tr, _ := fixture()
	tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{{Kind: driver.ItemFocusStart, ID: 1, Parent: 1}}})
	tr.setFocus(tr.views[2])
	if tr.tab(false); tr.focus != tr.views[3] {
		t.Error("Tab does not go by the view with the focus")
	}
}
