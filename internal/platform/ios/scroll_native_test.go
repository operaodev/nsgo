//go:build ios && !tvos && nsgotest

package ios_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/ios"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestNestedHorizontalScrollInVerticalList(t *testing.T) {
	if nsgotest.Target() != "ios_simulator" {
		t.Skip("requires UIKit with simulator touch input")
	}
	const wait = 5 * time.Second
	const narrowTable = "| Key | Value |\n| :--- | :--- |\n| host | localhost |\n| port | 8080 |\n"
	const wideTable = "| Column A | Column B | Column C | Column D | Column E |\n" +
		"| :--- | :--- | :--- | :--- | :--- |\n" +
		"| alpha beta gamma delta | epsilon zeta eta theta | iota kappa lambda mu | nu xi omicron pi | rho sigma tau upsilon |\n" +
		"| one two three four | five six seven eight | nine ten eleven twelve | thirteen fourteen fifteen | sixteen seventeen eighteen |\n"

	var listRef, fitRef, wideRef, noBounceRef core.Ref
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.List{
			Ref:           &listRef,
			TestID:        "outer-list",
			Style:         core.Style{FlexGrow: 1},
			EstimatedSize: 110,
			Count:         func() int { return 20 },
			RowType: func(i int) any {
				if i <= 4 {
					return i
				}
				return "filler"
			},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				switch row.Index() {
				case 0:
					return core.Scroll{
						Ref:        &fitRef,
						TestID:     "horiz-fit",
						Horizontal: true,
						Style:      core.Style{Width: core.Pct(100), Height: core.Pt(90)},
						Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pt(180), Height: core.Pt(90)}},
						},
					}
				case 1:
					return core.Scroll{
						Ref:        &wideRef,
						TestID:     "horiz-wide",
						Horizontal: true,
						Style:      core.Style{Width: core.Pct(100), Height: core.Pt(90)},
						Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pt(960), Height: core.Pt(90)}},
						},
					}
				case 2:
					return core.Scroll{
						Ref:        &noBounceRef,
						TestID:     "horiz-nobounce",
						Horizontal: true,
						Behavior:   core.ScrollBehavior{NoBounces: true},
						Style:      core.Style{Width: core.Pct(100), Height: core.Pt(90)},
						Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pt(180), Height: core.Pt(90)}},
						},
					}
				case 3:
					return textview.TextView{
						TestID:   "table-fit",
						Markdown: narrowTable,
					}
				case 4:
					return textview.TextView{
						TestID:   "table-wide",
						Markdown: wideTable,
					}
				default:
					return core.View{
						TestID: fmt.Sprintf("filler-%d", row.Index()),
						Style:  core.Style{Width: core.Pct(100), Height: core.Pt(110)},
					}
				}
			},
		}
	}, nsgotest.Size(390, 640))

	app.WaitFor("id:horiz-fit", wait)
	app.WaitFor("id:horiz-wide", wait)
	app.WaitFor("id:horiz-nobounce", wait)
	app.WaitFor("id:table-fit", wait)
	app.WaitFor("id:table-wide", wait)
	app.Settle()

	outerID := app.Find("id:outer-list").ID
	for _, id := range []string{"id:horiz-fit", "id:horiz-wide", "id:horiz-nobounce"} {
		waitsInner, waitsEdge, ok := ios.ScrollPanWaitsForTest(outerID, app.Find(id).ID)
		if !ok {
			t.Fatalf("ScrollPanWaitsForTest(%s) failed", id)
		}
		if waitsInner {
			t.Fatalf("vertical outer list unexpectedly requires failure of %s panGestureRecognizer", id)
		}
		if !waitsEdge {
			t.Fatalf("vertical outer list did not defer to ancestor UIScreenEdgePanGestureRecognizer")
		}
	}

	resetOffsets := func() {
		t.Helper()
		app.Post(func() {
			listRef.ScrollTo(core.Point{}, false)
			fitRef.ScrollTo(core.Point{}, false)
			wideRef.ScrollTo(core.Point{}, false)
			noBounceRef.ScrollTo(core.Point{}, false)
		})
		app.WaitUntil(wait, func() bool {
			return math.Abs(float64(app.FindMounted("id:outer-list").Offset.Y)) < 1 &&
				math.Abs(float64(app.FindMounted("id:horiz-wide").Offset.X)) < 1
		})
		app.Settle()
	}

	dragFrom := func(selector string, steps []driver.Point) {
		t.Helper()
		v := app.Find(selector)
		b := v.Bounds()
		start, ok := ios.WindowPointForTest(v.ID, driver.Point{X: b.Size.Width / 2, Y: b.Size.Height / 2})
		if !ok {
			t.Fatalf("%s has no window coordinates", selector)
		}
		path := make([]driver.Point, 0, len(steps)+1)
		path = append(path, start)
		for _, d := range steps {
			path = append(path, driver.Point{X: start.X + d.X, Y: start.Y + d.Y})
		}
		if err := ios.NativeDragWindowForTest(path, 0); err != nil {
			t.Fatal(err)
		}
		app.Settle()
	}

	// (a) Pure vertical and slightly diagonal vertical drags starting on both
	// non-overflowing and overflowing horizontal Scroll views and TextView tables.
	verticalPaths := []struct {
		name  string
		steps []driver.Point
	}{
		{
			name:  "pure vertical",
			steps: []driver.Point{{X: 0, Y: -60}, {X: 0, Y: -120}, {X: 0, Y: -180}},
		},
		{
			name:  "diagonal vertical",
			steps: []driver.Point{{X: 4, Y: -60}, {X: 8, Y: -120}, {X: 12, Y: -180}},
		},
	}
	for _, target := range []string{"id:horiz-fit", "id:horiz-wide", "id:horiz-nobounce", "id:table-fit", "id:table-wide"} {
		for _, vp := range verticalPaths {
			t.Run(target+"_"+vp.name, func(t *testing.T) {
				resetOffsets()
				dragFrom(target, vp.steps)
				gotY := app.FindMounted("id:outer-list").Offset.Y
				if gotY < 80 {
					t.Fatalf("outer list Offset.Y = %v after %s drag on %s, want >= 80", gotY, vp.name, target)
				}
				if target == "id:horiz-wide" {
					if gotX := app.FindMounted("id:horiz-wide").Offset.X; math.Abs(float64(gotX)) > 1 {
						t.Fatalf("horiz-wide moved horizontally (%v) during %s drag", gotX, vp.name)
					}
				}
			})
		}
	}

	// (b) Horizontal drag on an overflowing horizontal Scroll scrolls the inner
	// view without moving the outer vertical List.
	resetOffsets()
	dragFrom("id:horiz-wide", []driver.Point{{X: -60, Y: -4}, {X: -120, Y: -8}, {X: -180, Y: -12}})
	if gotX := app.FindMounted("id:horiz-wide").Offset.X; gotX < 80 {
		t.Fatalf("horiz-wide Offset.X = %v after horizontal drag, want >= 80", gotX)
	}
	if gotY := app.FindMounted("id:outer-list").Offset.Y; math.Abs(float64(gotY)) > 1 {
		t.Fatalf("outer list moved vertically (%v) during horizontal drag on horiz-wide", gotY)
	}

	// Horizontal drag on a fitting NoBounces horizontal Scroll does not trap a
	// subsequent vertical drag.
	resetOffsets()
	dragFrom("id:horiz-nobounce", []driver.Point{{X: -80, Y: 0}, {X: -160, Y: 0}})
	dragFrom("id:horiz-nobounce", []driver.Point{{X: 4, Y: -60}, {X: 8, Y: -120}, {X: 12, Y: -180}})
	if gotY := app.FindMounted("id:outer-list").Offset.Y; gotY < 80 {
		t.Fatalf("outer list Offset.Y = %v after horizontal then diagonal vertical drag on horiz-nobounce, want >= 80", gotY)
	}
}

func TestNestedSameAxisVerticalScrollHandoff(t *testing.T) {
	if nsgotest.Target() != "ios_simulator" {
		t.Skip("requires UIKit with simulator touch input")
	}
	const wait = 5 * time.Second
	var outerRef, innerRef core.Ref
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.Scroll{
			Ref:    &outerRef,
			TestID: "outer-vert",
			Style:  core.Style{FlexGrow: 1},
			Children: []core.Node{
				core.Scroll{
					Ref:    &innerRef,
					TestID: "inner-vert",
					Style:  core.Style{Width: core.Pct(100), Height: core.Pt(220)},
					Children: []core.Node{
						core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(460)}},
					},
				},
				core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pt(1200)}},
			},
		}
	}, nsgotest.Size(390, 640))

	app.WaitFor("id:outer-vert", wait)
	app.WaitFor("id:inner-vert", wait)
	app.Settle()

	outerID := app.Find("id:outer-vert").ID
	innerID := app.Find("id:inner-vert").ID
	waitsInner, _, ok := ios.ScrollPanWaitsForTest(outerID, innerID)
	if !ok || !waitsInner {
		t.Fatalf("same-axis vertical outer scroll must wait for inner vertical scroll (ok=%v waits=%v)", ok, waitsInner)
	}

	dragInner := func(dy driver.Points) {
		t.Helper()
		v := app.Find("id:inner-vert")
		b := v.Bounds()
		start, ok := ios.WindowPointForTest(v.ID, driver.Point{X: b.Size.Width / 2, Y: b.Size.Height / 2})
		if !ok {
			t.Fatal("inner-vert has no window coordinates")
		}
		path := []driver.Point{
			start,
			{X: start.X, Y: start.Y + dy/3},
			{X: start.X, Y: start.Y + 2*dy/3},
			{X: start.X, Y: start.Y + dy},
		}
		if err := ios.NativeDragWindowForTest(path, 0); err != nil {
			t.Fatal(err)
		}
		app.Settle()
	}

	// 1. Inner vertical Scroll has room downward -> inner scrolls first, outer stays at 0.
	dragInner(-150)
	if innerY := app.FindMounted("id:inner-vert").Offset.Y; innerY < 60 {
		t.Fatalf("inner-vert Offset.Y = %v, want >= 60 while inner has room", innerY)
	}
	if outerY := app.FindMounted("id:outer-vert").Offset.Y; math.Abs(float64(outerY)) > 1 {
		t.Fatalf("outer-vert moved (%v) while inner-vert still had vertical room", outerY)
	}

	// 2. Move inner to its bottom edge (460 - 220 = 240); dragging upward yields to outer.
	app.Post(func() { innerRef.ScrollTo(core.Point{Y: 240}, false) })
	app.WaitUntil(wait, func() bool {
		return math.Abs(float64(app.FindMounted("id:inner-vert").Offset.Y-240)) < 1
	})
	app.Settle()

	dragInner(-150)
	if outerY := app.FindMounted("id:outer-vert").Offset.Y; outerY < 60 {
		t.Fatalf("outer-vert Offset.Y = %v after inner reached bottom edge, want >= 60", outerY)
	}
}
