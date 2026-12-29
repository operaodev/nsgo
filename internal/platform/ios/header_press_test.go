//go:build ios && !tvos && nsgotest

package ios_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// A press on a button in the navigation bar leaves the page where it is: UIKit takes a tap on the bar outside a UIControl as one on the status bar and scrolled the page to its top.
func TestHeaderPressKeepsThePageInPlace(t *testing.T) {
	if nsgotest.Target() != "ios_simulator" {
		t.Skip("requires UIKit with simulator touch input")
	}
	var scroll core.Ref
	presses := 0
	na := startNav(t, func(cx *core.Scope, _ string, p *base.NavPage) {
		p.Children = []core.Node{core.Scroll{Ref: &scroll, TestID: "page", Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.View{Style: core.Style{Height: core.Pt(3000)}},
		}}}
		*p = ui.NavPage(cx, *p, ui.NavHeader{Title: "Home", Scroll: &scroll, Trailing: []core.Node{
			ui.Button{Text: "Save", TestID: "save", OnPress: func() { presses++ }},
		}})
	})
	for i := range 3 {
		na.do(func() { scroll.ScrollTo(core.Point{Y: 400}, false) })
		at := na.FindMounted("id:page").Offset.Y
		if at < 300 {
			t.Fatalf("the page scrolled to %v, want about 400", at)
		}
		na.Press("id:save")
		if presses != i+1 {
			t.Fatalf("press %d: the button heard %d presses", i+1, presses)
		}
		// UIKit waits for a second tap before it takes the first for one, then animates the scroll.
		for deadline := time.Now().Add(1500 * time.Millisecond); time.Now().Before(deadline); na.Settle() {
			if y := na.FindMounted("id:page").Offset.Y; y != at {
				t.Fatalf("press %d scrolled the page from %v to %v", i+1, at, y)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}
