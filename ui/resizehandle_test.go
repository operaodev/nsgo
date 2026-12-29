package ui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestHandleThumbFollowsTouch verifies that a resize handle's thumb follows touch input (Env.Pointer) rather than the device idiom: a tablet with a coarse pointer gets the pill, a phone with a fine pointer only the hairline (#4093).
func TestHandleThumbFollowsTouch(t *testing.T) {
	headless(t)
	cases := []struct {
		name  string
		env   core.Environment
		thumb bool
	}{
		{"tablet-coarse-pointer", core.Environment{OS: core.OSIOS, Idiom: core.IdiomTablet, Pointer: core.PointerCoarse}, true},
		{"desktop-coarse-pointer", core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop, Pointer: core.PointerCoarse}, true},
		{"phone-fine-pointer", core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone, Pointer: core.PointerFine}, false},
		{"desktop", core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var style core.Style
			var color func() core.Style
			nsgotest.Start(t, func(cx *core.Scope) core.Node {
				style, color = HandleThumb(cx), HandleThumbColor(cx)
				return core.View{}
			}, nsgotest.Environment(tc.env))
			if got := style.Height == core.Pt(44); got != tc.thumb {
				t.Fatalf("HandleThumb(%s).Height = %v, want a thumb: %v", tc.name, style.Height, tc.thumb)
			}
			if got := color != nil; got != tc.thumb {
				t.Fatalf("HandleThumbColor(%s) set = %v, want %v", tc.name, got, tc.thumb)
			}
		})
	}
}

func TestHandleThumbStaysVisibleDuringTouchDragOutsideBand(t *testing.T) {
	headless(t)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
			ResizeHandle{TestID: "edge", Edge: base.HandleTrailing},
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomTablet, Pointer: core.PointerCoarse}))
	thumb := func() *nsgotest.View { return app.Find("id:edge").Children[1].Children[0] }
	if got := thumb().Style.Opacity; got > 0.01 {
		t.Fatalf("idle thumb opacity = %v, want ~0.001", got)
	}
	f := app.Touch("id:edge", core.Point{X: 1, Y: 50})
	if got := thumb().Style.Opacity; got < 0.85 {
		t.Fatalf("pressed thumb opacity = %v, want ~0.9", got)
	}
	f.Move(core.Point{X: -60, Y: 50})
	if got := thumb().Style.Opacity; got < 0.85 {
		t.Fatalf("dragging thumb opacity outside band = %v, want ~0.9", got)
	}
	f.Lift()
	if got := thumb().Style.Opacity; got > 0.01 {
		t.Fatalf("released thumb opacity = %v, want ~0.001", got)
	}
}
