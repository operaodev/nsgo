package ui

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/core"
)

// TestDockArea selects a tab, which takes the surface, and closes a
// closable panel from its tab.
func TestDockArea(t *testing.T) {
	var drags []dock.DividerDrag
	app, p := start(t, desktopEnv, func(cx *core.Scope) core.Node {
		return DockArea{TestID: "dock", Style: core.Style{Height: core.Pt(400)},
			DefaultLayout: dock.Layout{Center: dock.Split(base.Horizontal, dock.Tabs("editor", "notes"), dock.Tabs("preview")),
				Left: &dock.Region{Root: dock.Tabs("files"), Size: 200}},
			Panels:        map[string]dock.PanelOptions{"editor": {NoClose: true}},
			OnDividerDrag: func(d dock.DividerDrag) { drags = append(drags, d) },
			HandleStyleOf: func(h dock.Handle) core.Style {
				if h.State.Active() {
					return core.Style{Background: core.ColorAccent}
				}
				return core.Style{}
			},
			RenderTab: func(cx *core.Scope, tab dock.Tab) core.Node {
				return DockTabLabel{Tab: tab, Text: tab.Key, CloseLabel: "Close " + tab.Key}
			},
			RenderPanel: func(cx *core.Scope, key string) core.Node { return core.Text{Content: key + " panel"} }}
	})
	app.Press("role:tab notes")
	tab := app.Find("role:tab notes")
	if !tab.Props.Selected || tab.Style.Background != p.Surface {
		t.Fatalf("selected tab = %x, want the surface", tab.Style.Background)
	}
	app.Find("notes panel")
	app.Press("role:button Close notes")
	if app.Exists("role:tab notes") {
		t.Fatal("the close button left the tab")
	}
	if app.Exists("role:button Close editor") {
		t.Fatal("a panel that is not closable has a close button")
	}
	// Dragging the center split divider through ui.DockArea forwards OnDividerDrag
	// and keeps HandleStyleOf active while the pointer leaves the 3pt band, leaving
	// the left dock-edge divider on ColorBorder.
	// The left dock is 200pt wide and the remaining 768pt splits evenly at x=584.
	handles := app.Query("role:adjustable")
	if len(handles) != 2 {
		t.Fatalf("got %d handles, want 2", len(handles))
	}
	f := app.Touch("id:dock", core.Point{X: 584, Y: 200})
	f.Move(core.Point{X: 644, Y: 200})
	handles = app.Query("role:adjustable")
	var accentCount, borderCount int
	for _, h := range handles {
		switch h.Children[0].Style.Background {
		case p.Accent:
			accentCount++
		case p.Border:
			borderCount++
		}
	}
	if accentCount != 1 || borderCount != 1 {
		t.Fatalf("mid-drag handle colors: accent=%d border=%d, want 1 dragged accent and 1 idle border", accentCount, borderCount)
	}
	f.Lift()
	for _, h := range app.Query("role:adjustable") {
		if got := h.Children[0].Style.Background; got != p.Border {
			t.Fatalf("post-drag handle color = %#x, want border %#x", got, p.Border)
		}
	}
	if len(drags) != 2 || drags[0].Region != dock.Center || drags[0].Phase != core.GestureBegan ||
		drags[1].Phase != core.GestureEnded || len(drags[0].Sizes) != 2 || !slices.Equal(drags[0].Sizes, drags[1].Sizes) {
		t.Fatalf("ui.DockArea OnDividerDrag = %+v, want Center split began and ended with 2 sizes", drags)
	}
}
