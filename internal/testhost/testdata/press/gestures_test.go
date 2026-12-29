package press_test

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHoverAtCarriesHeldButton(t *testing.T) {
	if target := nsgotest.Target(); target != "" && target != "macos" && target != "windows" && target != "linux" {
		t.Skip("checks desktop scripted drag against headless input")
	}
	type move struct {
		view   string
		button core.MouseButton
		at     core.Point
	}
	var moves []move
	var down, up core.MouseButton
	listen := func(view string) func(core.MouseEvent) {
		return func(e core.MouseEvent) { moves = append(moves, move{view, e.PressedButton, e.Position}) }
	}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{
			TestID: "drag", Style: core.Style{Width: core.Pt(500), Height: core.Pt(400)},
			OnMouseDown: func(e core.MouseButtonEvent) { down = e.Button },
			OnMouseUp:   func(e core.MouseButtonEvent) { up = e.Button },
			OnMouseMove: listen("drag"),
			Children: []core.Node{core.View{
				Style:       core.Style{Position: core.Absolute, Left: core.Pt(200), Top: core.Pt(200), Width: core.Pt(100), Height: core.Pt(100)},
				OnMouseMove: listen("child"),
			}},
		}
	}, nsgotest.Size(500, 400))
	hover := func(button core.MouseButton) {
		t.Helper()
		moves = nil
		app.HoverAt("drag", core.Point{X: 250, Y: 250})
		want := []move{{"child", button, core.Point{X: 50, Y: 50}}, {"drag", button, core.Point{X: 250, Y: 250}}}
		if !slices.Equal(moves, want) {
			t.Fatalf("moves = %v, want %v", moves, want)
		}
	}
	for _, b := range []core.MouseButton{core.MouseButtonLeft, core.MouseButtonRight, core.MouseButtonMiddle, core.MouseButtonBack, core.MouseButtonForward} {
		app.MouseDownAt("drag", core.Point{X: 120, Y: 120}, b)
		hover(b)
		app.MouseUpAt("drag", core.Point{X: 250, Y: 250}, b)
		if down != b || up != b {
			t.Fatalf("down = %v, up = %v, want %v", down, up, b)
		}
		hover(core.MouseButtonNone)
	}
	app.MouseDownAt("drag", core.Point{X: 120, Y: 120}, core.MouseButtonRight)
	app.MouseDownAt("drag", core.Point{X: 120, Y: 120}, core.MouseButtonLeft)
	hover(core.MouseButtonLeft)
	app.MouseUpAt("drag", core.Point{X: 250, Y: 250}, core.MouseButtonLeft)
	hover(core.MouseButtonRight)
	app.MouseUpAt("drag", core.Point{X: 250, Y: 250}, core.MouseButtonRight)
	hover(core.MouseButtonNone)
	app.MouseDown("drag", core.MouseButtonLeft)
	app.BlurWindow()
	hover(core.MouseButtonNone)

	if nsgotest.Target() != "macos" {
		return // headless, Drag is a finger, which moves no mouse
	}
	moves = nil
	app.Drag("drag", core.Point{X: 0, Y: 50})
	var child int
	for _, m := range moves {
		if m.view == "child" {
			child++
			if m.button != core.MouseButtonLeft {
				t.Fatalf("drag moves = %v, want the child's with the left button", moves)
			}
		}
	}
	if child == 0 {
		t.Fatalf("drag moves = %v, want some over the child", moves)
	}
}

func TestPanEndsAtTheLastOffset(t *testing.T) {
	if target := nsgotest.Target(); target != "ios_simulator" && target != "ios" && target != "android" {
		desktopPointer(t)
	}
	var end core.PanEvent
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(90)}, Children: []core.Node{
			core.View{TestID: "pan", Style: core.Style{Width: core.Pt(80), Height: core.Pt(80)},
				OnPan: func(e core.PanEvent) { end = e }},
		}}
	}, nsgotest.Size(400, 400))
	last := core.Point{X: 36, Y: 24}
	app.Pan("id:pan", core.Point{X: 20, Y: 10}, last)
	dx, dy := end.Translation.X-last.X, end.Translation.Y-last.Y
	if end.Phase != core.GestureEnded || math.Hypot(float64(dx), float64(dy)) > 1 {
		t.Fatalf("last pan = %+v, want an end at %v", end, last)
	}
}

// TestPanPositionFollowsTheViewsAround reads each pan's point in the panned view through the offsets, scrolling and transforms of the views around it.
func TestPanPositionFollowsTheViewsAround(t *testing.T) {
	desktopPointer(t)
	var scroll core.Ref
	var events []core.PanEvent
	panned := func(style core.Style) core.Node {
		return core.View{TestID: "pan", Style: style, OnPan: func(e core.PanEvent) { events = append(events, e) }}
	}
	at := func(x, y, w, h core.Points) core.Style {
		return core.Style{Position: core.Absolute, Left: core.Pt(x), Top: core.Pt(y), Width: core.Pt(w), Height: core.Pt(h)}
	}
	turned := at(100, 100, 80, 80)
	turned.Transform = core.Transform{Rotate: 90, Scale: 2}
	for _, c := range []struct {
		name   string
		around core.Node
		local  func(page core.Point) core.Point
		end    core.Point
	}{
		{
			"nested",
			core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(34)}},
				core.View{Style: core.Style{Padding: core.All(20)}, Children: []core.Node{panned(core.Style{Width: core.Pt(80), Height: core.Pt(60)})}},
			}},
			func(p core.Point) core.Point { return core.Point{X: p.X - 32, Y: p.Y - 66} },
			core.Point{X: 40 + 30, Y: 30 + 16},
		},
		{
			"scrolled",
			core.Scroll{Ref: &scroll, Style: at(20, 30, 200, 150), Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(300), FlexShrink: core.NoShrink}},
				panned(core.Style{Width: core.Pt(100), Height: core.Pt(80), FlexShrink: core.NoShrink}),
				core.View{Style: core.Style{Height: core.Pt(300), FlexShrink: core.NoShrink}},
			}},
			func(p core.Point) core.Point { return core.Point{X: p.X - 20, Y: p.Y - 90} },
			core.Point{X: 50 + 30, Y: 40 + 16},
		},
		{
			"transformed",
			core.View{Style: turned, Children: []core.Node{panned(at(5, 10, 40, 30))}},
			// A quarter turn clockwise and twice the size about (140, 140).
			func(p core.Point) core.Point {
				return core.Point{X: 40 + (p.Y-140)/2 - 5, Y: 40 - (p.X-140)/2 - 10}
			},
			core.Point{X: 20 + 8, Y: 15 - 15},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			events = nil
			app := nsgotest.Start(t, func(*core.Scope) core.Node {
				return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{c.around}}
			}, nsgotest.Size(400, 400))
			if c.name == "scrolled" {
				app.Post(func() { scroll.ScrollTo(core.Point{Y: 240}, false) })
				app.Settle()
			}
			app.Pan("id:pan", core.Point{X: 14, Y: 8}, core.Point{X: 30, Y: 16})
			near := func(a, b core.Point) bool { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) <= 1 }
			for _, e := range events {
				if want := c.local(e.PagePosition); !near(e.Position, want) {
					t.Errorf("phase %v at %v on the page is %v in the view, want %v", e.Phase, e.PagePosition, e.Position, want)
				}
			}
			if len(events) < 3 || events[0].Phase != core.GestureBegan || events[len(events)-1].Phase != core.GestureEnded {
				t.Fatalf("events = %+v, want a pan from its start to its end", events)
			}
			if end := events[len(events)-1]; !near(end.Position, c.end) {
				t.Errorf("the pan ended at %v in the view, want %v", end.Position, c.end)
			}
		})
	}
}

func TestPinchReportsScaleAndPhase(t *testing.T) {
	if target := nsgotest.Target(); target != "" && target != "macos" && target != "windows" && target != "linux" && target != "web" && target != "ios_simulator" && target != "ios" && target != "android" {
		t.Skipf("native pinch input is unavailable on %s", target)
	}
	type sample struct {
		phase core.GesturePhase
		scale float32
		at    core.Point
	}
	var samples []sample
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(90)}, Children: []core.Node{
			core.View{TestID: "pinch", Style: core.Style{Width: core.Pt(80), Height: core.Pt(60)},
				OnPinch: func(e core.GestureEvent) { samples = append(samples, sample{e.Phase, e.Value, e.Position}) }},
		}}
	}, nsgotest.Size(400, 400))
	at := core.Point{X: 40, Y: 30}
	app.Pinch("id:pinch", 1, 1.5, 2)
	if target := nsgotest.Target(); target == "ios_simulator" || target == "ios" || target == "android" {
		// Phone recognizers begin only after their movement threshold.
		if len(samples) < 3 || samples[0].phase != core.GestureBegan {
			t.Fatalf("pinch did not begin and move: %v", samples)
		}
		last, end := samples[len(samples)-2], samples[len(samples)-1]
		dx, dy := last.at.X-at.X, last.at.Y-at.Y
		if last.phase != core.GestureChanged || math.Hypot(float64(dx), float64(dy)) > 1 || last.scale <= samples[0].scale || end.phase != core.GestureEnded || end.scale != last.scale {
			t.Fatalf("pinch did not expand around %v and end: %v", at, samples)
		}
		if target == "android" && math.Abs(float64(end.scale)-2) > 0.02 {
			t.Fatalf("pinch ended at %v, want scale 2", end.scale)
		}
		return
	}
	// The engine can coalesce consecutive moves. The last move must
	// still arrive before the end, at the requested center and scale.
	began := sample{core.GestureBegan, 1, at}
	changed := sample{core.GestureChanged, 2, at}
	ended := sample{core.GestureEnded, 2, at}
	if len(samples) < 3 || samples[0] != began || samples[len(samples)-2] != changed || samples[len(samples)-1] != ended {
		t.Fatalf("pinch events = %v, want begin at %v and move and end at %v around %v", samples, began.scale, ended.scale, at)
	}
	if nsgotest.Target() != "web" {
		samples = nil
		app.Pinch("id:pinch", 0.75)
		want := []sample{{core.GestureBegan, 0.75, at}, {core.GestureEnded, 0.75, at}}
		if !slices.Equal(samples, want) {
			t.Fatalf("one-sample pinch = %v, want %v", samples, want)
		}
	}
}

func TestDoublePressPinchAndPanTogether(t *testing.T) {
	if target := nsgotest.Target(); target != "" && target != "macos" && target != "windows" && target != "linux" && target != "web" && target != "ios_simulator" && target != "ios" && target != "android" {
		t.Skipf("native pinch input is unavailable on %s", target)
	}
	var clicks []int
	var pinchEnd core.GestureEvent
	var panEnd core.PanEvent
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(80)}, Children: []core.Node{
			core.View{
				TestID:  "stage",
				Style:   core.Style{Width: core.Pt(100), Height: core.Pt(80)},
				OnPress: func(e core.PressEvent) { clicks = append(clicks, e.Clicks) },
				OnPinch: func(e core.GestureEvent) { pinchEnd = e },
				OnPan:   func(e core.PanEvent) { panEnd = e },
			},
		}}
	}, nsgotest.Size(400, 400))

	app.DoublePress("id:stage")
	if !slices.Equal(clicks, []int{1, 2}) {
		t.Fatalf("double press clicks = %v, want [1 2]", clicks)
	}
	app.Pinch("id:stage", 1, 1.5, 2)
	if pinchEnd.Phase != core.GestureEnded || pinchEnd.Value <= 1 {
		t.Fatalf("pinch end = %+v, want ended with scale > 1", pinchEnd)
	}
	last := core.Point{X: 30, Y: 20}
	app.Pan("id:stage", core.Point{X: 15, Y: 10}, last)
	dx, dy := panEnd.Translation.X-last.X, panEnd.Translation.Y-last.Y
	if panEnd.Phase != core.GestureEnded || math.Hypot(float64(dx), float64(dy)) > 1 {
		t.Fatalf("pan end = %+v, want ended at %v", panEnd, last)
	}
}
