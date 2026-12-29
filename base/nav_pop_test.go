package base_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A negative count removes nothing, as "up to" a negative number of
// routes is none.
func TestNavPopNegativeCountLeavesRoutes(t *testing.T) {
	var nav *base.Nav[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		nav = base.NewNav(cx, "a", "b", "c")
		return core.View{}
	})
	var routes []string
	app.Post(func() {
		nav.Pop(-1)
		routes = nav.Routes()
	})
	app.Settle()
	if want := []string{"a", "b", "c"}; !slices.Equal(routes, want) {
		t.Fatalf("routes = %v, want %v", routes, want)
	}
}

// A pop, a pop to the root or a removal that takes no route
// away leaves the routes as they were, rerunning nothing that reads them.
func TestNavChangesNothingWhenNoRouteGoes(t *testing.T) {
	var nav *base.Nav[string]
	runs := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		nav = base.NewNav(cx, "home", "detail")
		cx.Effect(func() {
			nav.Routes()
			runs++
		})
		return nav.Stack(core.Style{}, func(cx *core.Scope, route string, depth func() int) base.NavPage {
			return base.NavPage{TestID: route}
		})
	})
	app.Settle()
	app.Post(func() {
		nav.Pop(1)
	})
	app.Settle()
	before := runs
	app.Post(func() {
		nav.Pop(1)
		nav.PopToRoot()
		nav.Remove(func(r string) bool { return r == "missing" })
	})
	app.Settle()
	if runs != before {
		t.Fatalf("the routes changed %d times with no route taken away", runs-before)
	}
	app.Post(func() { nav.Push("detail") })
	app.Settle()
	if runs != before+1 {
		t.Fatalf("a push changed the routes %d times, want 1", runs-before)
	}
}

func TestNavPopAnimatesLeavingPageAndReleasesNodes(t *testing.T) {
	var nav *base.Nav[string]
	var clicks []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		nav = base.NewNav(cx, "home", "detail")
		return nav.Stack(core.Style{FlexGrow: 1}, func(_ *core.Scope, route string, _ func() int) base.NavPage {
			return base.NavPage{
				Title:  route,
				TestID: route,
				Children: []core.Node{
					core.View{
						TestID:  "btn-" + route,
						OnPress: func(core.PressEvent) { clicks = append(clicks, route) },
						Style:   core.Style{Width: core.Pt(360), Height: core.Pt(80)},
					},
				},
			}
		})
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Locale: "en-US"}))

	app.Post(func() { nav.Pop(1) })
	// Mid-pop (100 ms into the 300 ms slide), detail and home overlap near x=260; point presses pass through the leaving page to home below.
	app.Advance(100 * time.Millisecond)
	app.PressAt("id:home", core.Point{X: 300, Y: 40})
	if !slices.Equal(clicks, []string{"home"}) {
		t.Fatalf("mid-pop clicks = %v, want [home]", clicks)
	}
	app.WaitForGone("id:detail", time.Second)
}
