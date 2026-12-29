package testhost

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
)

// CanvasLiveMarker is the TestID of CanvasLiveApp's view whose label is the number of steps done, which changes in the same batch as what the last did.
const CanvasLiveMarker = "canvas-live-marker"

// CanvasLiveStep changes what CanvasLiveApp shows. Do runs on the app's own goroutine.
type CanvasLiveStep struct {
	Name string
	Do   func()
	// Says is what a screen reader hears of it, "" for nothing.
	Says string
}

// CanvasLiveApp is an app whose canvases' live nodes change while the canvas is shown, hidden from assistive technology with a view around it, covered by a modal, not shown and under another page, and the steps that take it there, for each backend to check what it announces. post runs a function on the app's own goroutine once the app started. A second canvas, with ElementsHidden itself, changes with the first and is never heard.
func CanvasLiveApp() (app func(*core.Scope) core.Node, steps []CanvasLiveStep, post func(func())) {
	var scope *core.Scope
	var score, step *core.Signal[int]
	var hidden, gone, modal, pushed *core.Signal[bool]
	app = func(cx *core.Scope) core.Node {
		scope = cx
		score, step = core.NewSignal(cx, 0), core.NewSignal(cx, 0)
		hidden, gone, modal, pushed = core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal(cx, false)
		size := core.Style{Width: core.Pt(80), Height: core.Pt(40)}
		draw := func(name string) func(*core.Drawing, core.Size) {
			return func(d *core.Drawing, _ core.Size) {
				d.Node(core.CanvasNode{ID: "score", Bounds: core.Bounds{Size: core.Size{Width: 80, Height: 40}},
					Label: name, ValueText: strconv.Itoa(score.Get()), Live: core.LiveRegionPolite})
			}
		}
		fill := core.Style{FlexGrow: 1}
		return core.View{Style: fill, Children: []core.Node{
			core.View{TestID: CanvasLiveMarker, LabelFunc: func() string { return strconv.Itoa(step.Get()) }, Style: size},
			core.Stack{Style: fill, Children: []core.Node{
				core.Screen{HeaderHidden: true, Style: fill, Children: []core.Node{
					core.View{AccessibilityElementsHidden: hidden.Get, StyleFunc: func() core.Style {
						if gone.Get() {
							return core.Style{Display: core.DisplayNone}
						}
						return core.Style{}
					}, Children: []core.Node{
						core.Canvas{TestID: "scene", Style: size, Draw: draw("Score")},
						core.Canvas{TestID: "secret", ElementsHidden: true, Style: size, Draw: draw("Secret")},
					}},
				}},
				core.Show{When: pushed.Get, Then: func(*core.Scope) core.Node {
					return core.Screen{HeaderHidden: true, Animation: core.ScreenNone, Style: fill}
				}},
			}},
			core.Show{When: modal.Get, Then: func(*core.Scope) core.Node {
				return core.Modal{Animation: core.ModalNone, Children: []core.Node{core.View{Style: size}}}
			}},
		}}
	}
	change := func() { score.Update(func(n int) int { return n + 1 }) }
	add := func(name, says string, do ...func()) {
		steps = append(steps, CanvasLiveStep{Name: name, Says: says, Do: func() {
			for _, f := range do {
				f()
			}
			step.Update(func(n int) int { return n + 1 })
		}})
	}
	add("shown", "Score, 1", change)
	n := 1
	for _, way := range []struct {
		name string
		on   func() *core.Signal[bool]
	}{
		{"ElementsHidden around it", func() *core.Signal[bool] { return hidden }},
		{"a modal over it", func() *core.Signal[bool] { return modal }},
		{"DisplayNone around it", func() *core.Signal[bool] { return gone }},
		{"a page over its page", func() *core.Signal[bool] { return pushed }},
	} {
		set := func(on bool) func() { return func() { way.on().Set(on) } }
		add(way.name+", with a change", "", set(true), change)
		add(way.name+", changed", "", change)
		add(way.name+", gone again", "", set(false))
		add(way.name+", then changed", "Score, "+strconv.Itoa(n+3), change)
		add(way.name+" once more", "", set(true))
		add(way.name+", changed once more", "", change)
		add(way.name+", gone again with a change", "", set(false), change)
		n += 5
	}
	return app, steps, func(f func()) { scope.Post(f) }
}
