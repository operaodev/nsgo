//go:build linux && !android

package linux

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
)

// TestPanPositionPassesThroughAncestors pans a view inside an offset, a scrolled and a turned one: every phase, a cancel's included, reports the point in the view.
func TestPanPositionPassesThroughAncestors(t *testing.T) {
	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	box := func(x, y, width, height driver.Points) driver.Bounds {
		return driver.Bounds{Origin: driver.Point{X: x, Y: y}, Size: driver.Size{Width: width, Height: height}}
	}
	plain := &driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: plain, frame: box(0, 0, 400, 400)}
	offset := &view{id: 2, kind: driver.KindView, parent: root, style: plain, frame: box(10, 20, 300, 300)}
	scrolled := &view{id: 3, kind: driver.KindScroll, parent: offset, style: plain, frame: box(5, 5, 200, 200), offset: driver.Point{Y: 30}}
	turned := &view{id: 4, kind: driver.KindView, parent: scrolled, frame: box(0, 50, 40, 40),
		style: &driver.ViewStyle{Opacity: 1, Transform: driver.Transform{Rotate: 90, Scale: 2}}}
	panned := &view{id: 5, kind: driver.KindView, parent: turned, style: plain, frame: box(5, 5, 30, 30), events: 1 << driver.EventPan}
	views := []*view{nil, root, offset, scrolled, turned, panned}
	w := &window{engine: eng, root: root.id, views: views, animator: driver.NewAnimator(func(driver.Event) {}), ticking: true}
	for _, v := range views[1:] {
		v.win = w
		if v.parent != nil {
			v.parent.children, v.parent.transformedKids = []*view{v}, true
		}
	}
	w.handle = registerWindow(w)
	t.Cleanup(func() { windowHandles.Delete(w.handle) })

	// turned's middle is at (35, 65) of the window; a quarter turn clockwise shows the view's x downward and its y leftward.
	start := driver.Point{X: 35, Y: 65}
	w.panDown(start, driver.PointerMouse)
	dragUpdateCallback(0, 20, 0, w.handle)
	dragUpdateCallback(0, 20, 10, w.handle)
	dragEndCallback(0, 22, 10, w.handle)
	w.panDown(start, driver.PointerMouse)
	dragUpdateCallback(0, 20, 0, w.handle)
	w.cancelPan()

	want := []struct {
		phase driver.GesturePhase
		at    driver.Point
	}{
		{driver.GestureBegan, driver.Point{X: 15, Y: 5}},
		{driver.GestureChanged, driver.Point{X: 15, Y: 5}},
		{driver.GestureChanged, driver.Point{X: 20, Y: 5}},
		{driver.GestureEnded, driver.Point{X: 20, Y: 4}},
		{driver.GestureBegan, driver.Point{X: 15, Y: 5}},
		{driver.GestureChanged, driver.Point{X: 15, Y: 5}},
		{driver.GestureCancelled, driver.Point{X: 15, Y: 5}},
	}
	var pans []driver.Event
	for _, ev := range events {
		if ev.Kind == driver.EventPan {
			pans = append(pans, ev)
		}
	}
	if len(pans) != len(want) {
		t.Fatalf("pans = %+v, want %d", pans, len(want))
	}
	for i, ev := range pans {
		if d := math.Hypot(float64(ev.Position.X-want[i].at.X), float64(ev.Position.Y-want[i].at.Y)); ev.Phase != want[i].phase || !(d < 0.01) {
			t.Errorf("pan %d: phase %v at %v for %v on the page, want phase %v at %v", i, ev.Phase, ev.Position, ev.PagePosition, want[i].phase, want[i].at)
		}
	}
}
