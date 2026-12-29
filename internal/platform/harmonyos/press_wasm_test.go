//go:build js && wasm

package harmonyos

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestScrollReportsKeepAGlide holds the page's scroll reports to keeping a glide under way.
func TestScrollReportsKeepAGlide(t *testing.T) {
	m := newMounter(&surface{dispatchFn: func(driver.Event) {}})
	m.views[2] = &view{id: 2, kind: driver.KindScroll}
	now := time.Second
	m.presses.now = func() time.Duration { return now }
	n := &touchNode{id: 2, kind: driver.KindScroll}
	m.presses.glides(2, true)
	for range 20 {
		now += glideSilence / 2
		m.scrolled(2, driver.Point{Y: 10})
	}
	if !m.presses.stopsGlide(n) {
		t.Error("a glide whose scroll reports keep coming is not under way")
	}
	now += glideSilence
	if m.presses.stopsGlide(n) {
		t.Error("a glide with no scroll reports is still under way")
	}
}

// TestMounterPressesFollowTransitioningClipPath steps shrinking and growing
// clip-path transitions on the mounter and verifies that presses land by the
// clip rectangle currently drawn rather than jumping ahead to the target.
func TestMounterPressesFollowTransitioningClipPath(t *testing.T) {
	var events []driver.Event
	var now time.Duration
	s := &surface{dispatchFn: func(ev driver.Event) { events = append(events, ev) }}
	m := newMounter(s)
	m.clock = func() time.Duration { return now }
	m.presses.now = func() time.Duration { return now }

	full := driver.DefaultViewStyle
	full.Effects = &driver.Effects{ClipPath: &driver.ClipPath{}}
	m.mount(&driver.MountBatch{
		Root: 1,
		Items: slices.Concat(
			box(1, 0, driver.KindView, 0, 0, 200, 200, pressEvents),
			box(2, 1, driver.KindView, 0, 0, 100, 100, pressEvents),
			[]driver.MountItem{{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &full}},
		),
	})

	tap := func(x, y driver.Points) driver.NodeID {
		events = nil
		pt := driver.Point{X: x, Y: y}
		m.touch(driver.Event{
			Kind:    driver.EventTouch,
			Phase:   driver.GestureBegan,
			Time:    now,
			Touches: []driver.Touch{{ID: 0, Position: pt, PagePosition: pt, Changed: true}},
		})
		m.touch(driver.Event{
			Kind:    driver.EventTouch,
			Phase:   driver.GestureEnded,
			Time:    now + 20*time.Millisecond,
			Touches: []driver.Touch{{ID: 0, Position: pt, PagePosition: pt, Changed: true}},
		})
		for _, ev := range events {
			if ev.Kind == driver.EventPress {
				return ev.ID
			}
		}
		return 0
	}

	// Shrink view 2's clip path from [0, 100) to [0, 20) over 1s.
	narrow := driver.DefaultViewStyle
	narrow.Transition = driver.Transition{Duration: time.Second, Easing: driver.Linear}
	narrow.Effects = &driver.Effects{ClipPath: &driver.ClipPath{Insets: driver.Edges{Right: 80}}}
	m.mount(&driver.MountBatch{
		Root:  1,
		Items: []driver.MountItem{{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &narrow}},
	})

	// At start (drawn [0, 100), target [0, 20)): x=75 is still drawn and takes presses.
	if got := tap(75, 50); got != 2 {
		t.Fatalf("shrink t=0 tap(75,50) pressed %d, want 2", got)
	}

	// Halfway at 500ms (drawn [0, 60), target [0, 20)): x=45 is inside drawn clip
	// (outside target clip) so it is taken; x=75 has already been clipped away.
	now = 500 * time.Millisecond
	m.applyAnimated()
	if got := tap(45, 50); got != 2 {
		t.Fatalf("shrink t=500ms tap(45,50) pressed %d, want 2 (inside drawn clip)", got)
	}
	if got := tap(75, 50); got != 1 {
		t.Fatalf("shrink t=500ms tap(75,50) pressed %d, want 1 (outside drawn clip)", got)
	}

	// Settled at 1s (drawn [0, 20)): x=45 is now refused and x=10 is still taken.
	now = time.Second
	m.applyAnimated()
	if got := tap(45, 50); got != 1 {
		t.Fatalf("shrink settled tap(45,50) pressed %d, want 1", got)
	}
	if got := tap(10, 50); got != 2 {
		t.Fatalf("shrink settled tap(10,50) pressed %d, want 2", got)
	}

	// Grow view 2's clip path back from [0, 20) to [0, 100) over 1s.
	grown := driver.DefaultViewStyle
	grown.Transition = driver.Transition{Duration: time.Second, Easing: driver.Linear}
	grown.Effects = &driver.Effects{ClipPath: &driver.ClipPath{}}
	m.mount(&driver.MountBatch{
		Root:  1,
		Items: []driver.MountItem{{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &grown}},
	})

	// At start of grow (drawn [0, 20), target [0, 100)): x=45 is refused before drawn.
	if got := tap(45, 50); got != 1 {
		t.Fatalf("grow t=1s tap(45,50) pressed %d, want 1 (outside drawn clip)", got)
	}

	// Halfway at 1.5s (drawn [0, 60), target [0, 100)): x=45 is now taken, while
	// x=75 (inside target clip, outside drawn clip) is still refused.
	now = 1500 * time.Millisecond
	m.applyAnimated()
	if got := tap(45, 50); got != 2 {
		t.Fatalf("grow t=1.5s tap(45,50) pressed %d, want 2 (inside drawn clip)", got)
	}
	if got := tap(75, 50); got != 1 {
		t.Fatalf("grow t=1.5s tap(75,50) pressed %d, want 1 (outside drawn clip)", got)
	}

	// Settled at 2s (drawn [0, 100)): x=75 is now taken.
	now = 2 * time.Second
	m.applyAnimated()
	if got := tap(75, 50); got != 2 {
		t.Fatalf("grow settled tap(75,50) pressed %d, want 2", got)
	}
}

// TestMounterTouchesFollowTransitioningTransformAndOpacity verifies that hit
// testing and TouchGeometry local coordinates follow in-flight transform and
// opacity transitions stepped by the mounter.
func TestMounterTouchesFollowTransitioningTransformAndOpacity(t *testing.T) {
	var events []driver.Event
	var now time.Duration
	s := &surface{dispatchFn: func(ev driver.Event) { events = append(events, ev) }}
	m := newMounter(s)
	m.clock = func() time.Duration { return now }
	m.presses.now = func() time.Duration { return now }

	base := driver.DefaultViewStyle
	m.mount(&driver.MountBatch{
		Root: 1,
		Items: slices.Concat(
			box(1, 0, driver.KindView, 0, 0, 300, 200, pressEvents|1<<driver.EventTouch),
			box(2, 1, driver.KindView, 0, 0, 60, 60, pressEvents|1<<driver.EventTouch),
			[]driver.MountItem{
				{Kind: driver.ItemOverflow, ID: 1, Transformed: true},
				{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &base},
			},
		),
	})

	tap := func(x, y driver.Points) (pressed driver.NodeID, pressLocal driver.Point, touchTarget driver.NodeID, touchLocal driver.Point) {
		events = nil
		pt := driver.Point{X: x, Y: y}
		m.touch(driver.Event{
			Kind:    driver.EventTouch,
			Phase:   driver.GestureBegan,
			Time:    now,
			Touches: []driver.Touch{{ID: 0, Position: pt, PagePosition: pt, Changed: true}},
		})
		m.touch(driver.Event{
			Kind:    driver.EventTouch,
			Phase:   driver.GestureEnded,
			Time:    now + 20*time.Millisecond,
			Touches: []driver.Touch{{ID: 0, Position: pt, PagePosition: pt, Changed: true}},
		})
		for _, ev := range events {
			if ev.Kind == driver.EventTouch && ev.Phase == driver.GestureBegan && ev.TouchGeometry != nil {
				touchTarget = ev.TouchGeometry.Targets[0]
				if pts := ev.TouchGeometry.Positions[2]; len(pts) > 0 {
					touchLocal = pts[0]
				}
			}
			if ev.Kind == driver.EventPress {
				pressed = ev.ID
				pressLocal = ev.Point
			}
		}
		return
	}

	// Transition TranslateX from 0 ([0, 60)) to 120 ([120, 180)) over 1s.
	shifted := driver.DefaultViewStyle
	shifted.Transition = driver.Transition{Duration: time.Second, Easing: driver.Linear}
	shifted.Transform = driver.Transform{TranslateX: 120}
	m.mount(&driver.MountBatch{
		Root:  1,
		Items: []driver.MountItem{{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &shifted}},
	})

	// Halfway at 500ms: view 2 is drawn at TranslateX=60 ([60, 120)).
	now = 500 * time.Millisecond
	m.applyAnimated()
	if id, _, _, _ := tap(30, 30); id != 1 {
		t.Fatalf("transform t=500ms tap(30,30) pressed %d, want 1", id)
	}
	if id, _, _, _ := tap(150, 30); id != 1 {
		t.Fatalf("transform t=500ms tap(150,30) pressed %d, want 1", id)
	}
	id, pLocal, tTarget, tLocal := tap(85, 30)
	if id != 2 || tTarget != 2 || !nearPoint(pLocal, driver.Point{X: 25, Y: 30}) || !nearPoint(tLocal, driver.Point{X: 25, Y: 30}) {
		t.Fatalf("transform t=500ms tap(85,30) = press(%d, %v) touch(%d, %v), want view 2 local (25, 30)", id, pLocal, tTarget, tLocal)
	}

	// Settled at 1s: view 2 is at TranslateX=120 ([120, 180)).
	now = time.Second
	m.applyAnimated()
	if id, _, _, _ := tap(85, 30); id != 1 {
		t.Fatalf("transform settled tap(85,30) pressed %d, want 1", id)
	}
	id, pLocal, tTarget, tLocal = tap(150, 30)
	if id != 2 || tTarget != 2 || !nearPoint(pLocal, driver.Point{X: 30, Y: 30}) || !nearPoint(tLocal, driver.Point{X: 30, Y: 30}) {
		t.Fatalf("transform settled tap(150,30) = press(%d, %v) touch(%d, %v), want view 2 local (30, 30)", id, pLocal, tTarget, tLocal)
	}

	// Fade opacity from 1 to 0 over 1s: halfway (0.5) still takes presses; settled (0) passes through.
	faded := shifted
	faded.Opacity = 0
	m.mount(&driver.MountBatch{
		Root:  1,
		Items: []driver.MountItem{{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &faded}},
	})
	now = 1500 * time.Millisecond
	m.applyAnimated()
	if id, _, _, _ := tap(150, 30); id != 2 {
		t.Fatalf("opacity t=1.5s (0.5) tap(150,30) pressed %d, want 2", id)
	}
	now = 2 * time.Second
	m.applyAnimated()
	if id, _, _, _ := tap(150, 30); id != 1 {
		t.Fatalf("opacity settled (0) tap(150,30) pressed %d, want 1", id)
	}
}
