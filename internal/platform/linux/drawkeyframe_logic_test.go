//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestDrawKeyframe checks which views draw their running keyframe animation
// in their own snapshot instead of their parent's allocation, following
// NSH's uses_draw_extra: unless pointer events are none, a view with
// children or events keeps its allocation, as do views with a style or
// animated transform, hosted widgets, continuous corners or an outer
// shadow. Such a view queues no parent allocation, so GTK does not lay the
// window out each frame and request a motion event for it.
func TestDrawKeyframe(t *testing.T) {
	spin := driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	leaf := func() *view {
		return &view{
			widget: 1,
			kind:   driver.KindView,
			style: new(func() driver.ViewStyle {
				s := driver.DefaultViewStyle
				s.Animation, s.Background, s.CornerRadius = spin, driver.RGB(0x3366ff), 6
				return s
			}()),
		}
	}
	if !leaf().drawKeyframe() {
		t.Fatal("a plain leaf view with a spin keyframe should draw it in its snapshot")
	}
	// As NSH: what the snapshot draws anyway (opacity, clip, effects, blend,
	// backface, a text or canvas leaf) does not keep the keyframe out of it.
	more := []struct {
		name string
		make func() *view
	}{
		{"text leaf", func() *view { v := leaf(); v.kind = driver.KindText; return v }},
		{"opacity", func() *view { v := leaf(); v.ownStyle().Opacity = 0.5; return v }},
		{"effects", func() *view { v := leaf(); v.ownStyle().Effects = &driver.Effects{}; return v }},
		{"inset box shadow", func() *view {
			v := leaf()
			v.ownStyle().Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4, Inset: true}}}
			return v
		}},

		{"clip", func() *view { v := leaf(); v.ownStyle().Clip = true; return v }},
		{"backface hidden", func() *view { v := leaf(); v.ownStyle().BackfaceHidden = true; return v }},
		{"blend", func() *view { v := leaf(); v.ownStyle().BlendMode = driver.BlendMultiply; return v }},
		{"box-none child", func() *view {
			v := leaf()
			v.ownProps().PointerEvents = driver.PointerEventsNone
			v.children = []*view{{}}
			return v
		}},
		{"box-none events", func() *view {
			v := leaf()
			v.ownProps().PointerEvents = driver.PointerEventsNone
			v.events = 1 << driver.EventPress
			return v
		}},
	}
	for _, c := range more {
		if !c.make().drawKeyframe() {
			t.Errorf("%s: drawKeyframe = false, want true", c.name)
		}
	}
	cases := []struct {
		name string
		make func() *view
	}{
		{"no animation", func() *view { v := leaf(); v.ownStyle().Animation = driver.KeyframeAnimation{}; return v }},
		{"child", func() *view { v := leaf(); v.children = []*view{{}}; return v }},
		{"events", func() *view { v := leaf(); v.events = 1 << driver.EventPress; return v }},
		{"hosted editor", func() *view { v := leaf(); v.entry = 1; return v }},
		{"effect area", func() *view { v := leaf(); v.fxArea = 1; return v }},
		{"canvas parts", func() *view { v := leaf(); v.parts = []canvasPart{{}}; return v }},
		{"hosted native", func() *view { v := leaf(); v.native = &component{}; return v }},
		{"static transform", func() *view {
			v := leaf()
			v.ownStyle().Transform = driver.Transform{Scale: 2}
			return v
		}},
		{"animated transform", func() *view {
			v := leaf()
			v.animated = &driver.AnimatedValues{Set: 1 << driver.PropScale}
			return v
		}},
		{"transition", func() *view { v := leaf(); v.transition = &transition{}; return v }},
		{"shadow", func() *view {
			v := leaf()
			v.ownStyle().ShadowColor = driver.RGB(0)
			v.ownStyle().ShadowRadius = 8
			return v
		}},
		{"outer box shadow", func() *view {
			v := leaf()
			v.ownStyle().Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4}}}
			return v
		}},
		{"continuous corners", func() *view { v := leaf(); v.ownStyle().ContinuousCorners = true; return v }},
		{"zoomed scroll parent", func() *view {
			v := leaf()
			v.parent = &view{kind: driver.KindScroll, zoom: 2, scroll: &driver.ScrollConfig{MinZoomScale: 1, MaxZoomScale: 2}}
			return v
		}},
		{"perspective parent", func() *view {
			v := leaf()
			v.parent = &view{style: &driver.ViewStyle{ChildPerspective: 500}}
			return v
		}},
	}
	for _, c := range cases {
		if c.make().drawKeyframe() {
			t.Errorf("%s: drawKeyframe = true, want false", c.name)
		}
	}
}

// TestPlacementLeavesOutDrawnKeyframe checks the one matrix helper the
// allocation and the snapshot paths use: a view that draws its keyframe in
// its own snapshot is placed without it, while hit tests keep the full
// placement, and a style change that stops the draw puts it back.
func TestPlacementLeavesOutDrawnKeyframe(t *testing.T) {
	v := &view{widget: 1, kind: driver.KindView}
	v.style = new(driver.DefaultViewStyle)
	v.ownStyle().Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	v.frame = driver.Bounds{Origin: driver.Point{X: 5, Y: 7}, Size: driver.Size{Width: 24, Height: 24}}
	v.keyframeStart = time.Now().Add(-250 * time.Millisecond) // a quarter turn of the 1 s spin
	base := driver.Translate3D(5, 7, 0)
	if got := v.placedMatrix(0, 0); got != base {
		t.Fatalf("placedMatrix = %v, want its frame alone %v while it draws the keyframe", got, base)
	}
	if v.placement(0, 0) == base {
		t.Fatal("hit-testing placement lost the keyframe")
	}
	v.ownStyle().Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4}}}
	if v.placedMatrix(0, 0) == base {
		t.Fatal("placedMatrix kept out the keyframe of a view with an outer shadow")
	}
}

// TestKeyframeDrawFlipReallocatesOnce checks the flip: a view takes the
// keyframe into its snapshot once (allocating its parent), redraws alone
// while it stays drawn there, and allocates its parent again when it stops
// drawing it, as NSH's moved() does when uses_draw_extra changes.
func TestKeyframeDrawFlipReallocatesOnce(t *testing.T) {
	w := &window{}
	v := &view{widget: 1, kind: driver.KindView}
	v.style = new(driver.DefaultViewStyle)
	v.ownStyle().Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	if got := w.keyframeDraw(v); got != keyframeReallocate || !v.keyframeDrawn {
		t.Fatalf("starting to draw the keyframe: %v, drawn=%v", got, v.keyframeDrawn)
	}
	for range 3 {
		if got := w.keyframeDraw(v); got != keyframeRedraw {
			t.Fatalf("a frame that keeps drawing the keyframe allocated its parent: %v", got)
		}
	}
	// A child appears: the view leaves the snapshot path, and its parent is
	// allocated once.
	v.children = []*view{{}}
	if got := w.keyframeDraw(v); got != keyframeReallocate || v.keyframeDrawn {
		t.Fatalf("a child taking the keyframe out of the snapshot: %v, drawn=%v", got, v.keyframeDrawn)
	}
	// The animation stops while the view still draws it: allocated once.
	v.children = nil
	if got := w.keyframeDraw(v); got != keyframeReallocate || !v.keyframeDrawn {
		t.Fatalf("drawing the keyframe again: %v, drawn=%v", got, v.keyframeDrawn)
	}
	if got := w.keyframeDraw(v); got != keyframeRedraw {
		t.Fatalf("steady drawn frame: %v", got)
	}
	if v.setKeyframeDrawn(false) != true {
		t.Fatal("the animation stopping did not flip the drawn flag")
	}
}

// TestFiniteKeyframeEndsApplied checks a finite animation: after its last
// iteration At returns what its fill holds with running false while the style
// still names the keyframes (Animation.Active() stays true), so the resting
// matrix still applies and the view still draws it in its snapshot. The view
// is no longer stepped then, so the flag must flip at a change to its style:
// a shadow or hosted widget takes the keyframe back into the placement once.
func TestFiniteKeyframeEndsApplied(t *testing.T) {
	w := &window{}
	v := &view{widget: 1, kind: driver.KindView, win: w}
	v.style = new(driver.DefaultViewStyle)
	v.ownStyle().Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin, Iterations: 1}
	v.frame = driver.Bounds{Origin: driver.Point{X: 5, Y: 7}, Size: driver.Size{Width: 24, Height: 24}}
	v.keyframeStart = time.Now().Add(-5 * time.Second)
	if _, running := v.viewStyle().Animation.At(5 * time.Second); running {
		t.Fatal("a one-iteration animation still runs after its cycle")
	}
	if !v.viewStyle().Animation.Active() {
		t.Fatal("Active() should stay true: it names the keyframes, not the run")
	}
	if !v.drawKeyframe() {
		t.Fatal("the resting keyframe still applies, so it should draw in the snapshot")
	}
	if w.keyframeDraw(v) != keyframeReallocate || !v.keyframeDrawn {
		t.Fatal("the last stepped frame did not record the drawn keyframe")
	}
	// The animation is over and v is never stepped again: a style change that
	// adds an outer shadow must flip the flag and allocate its parent once.
	v.ownStyle().Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4}}}
	if v.drawKeyframe() {
		t.Fatal("a view with an outer shadow should not draw its keyframe in the snapshot")
	}
	if !v.setKeyframeDrawn(v.drawKeyframe()) || v.keyframeDrawn {
		t.Fatal("the style change did not flip the flag of a view out of the animation list")
	}
	if w.keyframeDraw(v) != keyframeReallocate {
		t.Fatal("the parent was not allocated again after the flip")
	}
	// A style that drops the animation clears the draw too.
	v.ownStyle().Effects = nil
	if !v.drawKeyframe() {
		t.Fatal("removing the shadow should restore the draw")
	}
	v.ownStyle().Animation = driver.KeyframeAnimation{}
	if v.drawKeyframe() {
		t.Fatal("a view without a keyframe animation should not draw one")
	}
}

func TestKeyframeFrameRatePacesDrawsAndSettles(t *testing.T) {
	prevDraw, prevAlloc, prevParent := gtkWidgetQueueDraw, gtkWidgetQueueAllocate, gtkWidgetGetParent
	var draws, allocs int
	gtkWidgetQueueDraw = func(uintptr) { draws++ }
	gtkWidgetQueueAllocate = func(uintptr) { allocs++ }
	gtkWidgetGetParent = func(w uintptr) uintptr {
		if w == 2 {
			return 1
		}
		return 0
	}
	t.Cleanup(func() {
		gtkWidgetQueueDraw, gtkWidgetQueueAllocate, gtkWidgetGetParent = prevDraw, prevAlloc, prevParent
	})

	steps := driver.CustomKeyframes(
		driver.KeyframeStep{Offset: 0, Opacity: driver.Alpha(1), TranslateX: 0},
		driver.KeyframeStep{Offset: 1, Opacity: driver.Alpha(0.25), TranslateX: 1},
	)

	for _, fill := range []driver.KeyframeFill{driver.FillNone, driver.FillForwards} {
		w := &window{root: 1}
		root := &view{id: 1, widget: 1, kind: driver.KindView, win: w, style: new(driver.DefaultViewStyle)}
		v := &view{
			id:     2,
			widget: 2,
			kind:   driver.KindView,
			win:    w,
			parent: root,
			style:  new(driver.DefaultViewStyle),
			frame:  driver.Bounds{Size: driver.Size{Width: 40, Height: 40}},
		}
		root.children = []*view{v}
		w.views = []*view{nil, root, v}

		start := time.Now()
		v.ownStyle().Animation = driver.KeyframeAnimation{
			Keyframes:  steps,
			Duration:   250 * time.Millisecond,
			Iterations: 1,
			FrameRate:  10, // 100 ms period
			Fill:       fill,
		}
		v.keyframeStart = start
		w.resetKeyframePacer(v, v.viewStyle().Animation)
		v.keyframeDrawn = v.drawKeyframe()

		if k, ok := v.keyframe(); !ok || k.TranslateX != 0 || k.Opacity != 1 {
			t.Fatalf("fill %d initial keyframe = (%+v, %v), want step 0", fill, k, ok)
		}

		// Period 0 at 0ms draws once; intermediate 60 Hz ticks (16..83ms) queue neither draw nor allocate.
		draws, allocs = 0, 0
		if !w.step(v, start, true) || draws != 1 || allocs != 0 {
			t.Fatalf("fill %d period 0: draws=%d allocs=%d", fill, draws, allocs)
		}
		draws, allocs = 0, 0
		for _, ms := range []time.Duration{16, 33, 50, 66, 83} {
			if !w.step(v, start.Add(ms*time.Millisecond), true) {
				t.Fatalf("fill %d stopped early at %dms", fill, ms)
			}
		}
		if draws != 0 || allocs != 0 {
			t.Fatalf("fill %d skipped ticks queued draws=%d allocs=%d, want 0", fill, draws, allocs)
		}
		if k, _ := v.keyframe(); k.TranslateX != 0 {
			t.Fatalf("fill %d skipped ticks advanced TranslateX to %v, want held 0", fill, k.TranslateX)
		}

		// 100ms (period 1) and 200ms (period 2 = 0.8) each draw once.
		if !w.step(v, start.Add(100*time.Millisecond), true) || !w.step(v, start.Add(200*time.Millisecond), true) {
			t.Fatalf("fill %d stopped early before 250ms", fill)
		}
		if draws != 2 {
			t.Fatalf("fill %d periods 1..2 draws = %d, want 2", fill, draws)
		}

		// 250ms ends mid-period: MUST queue the final draw, return keep=false, and show settled style.
		draws, allocs = 0, 0
		if w.step(v, start.Add(250*time.Millisecond), true) {
			t.Fatalf("fill %d still kept animating at 250ms", fill)
		}
		if draws != 1 {
			t.Fatalf("fill %d final settled tick draws = %d, want 1", fill, draws)
		}
		k, _ := v.keyframe()
		wantX, wantOp := float32(0), float32(1)
		if fill == driver.FillForwards {
			wantX, wantOp = 1, 0.25
		}
		if k.TranslateX != wantX || k.Opacity != wantOp {
			t.Fatalf("fill %d settled keyframe = %+v, want TranslateX=%v Opacity=%v", fill, k, wantX, wantOp)
		}
	}
}
