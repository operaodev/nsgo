//go:build ios && !tvos && nsgotest

package ios

import (
	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// ScrollPanWaitsForTest queries outer's gestureRecognizer:shouldRequireFailureOfGestureRecognizer:
// for inner's panGestureRecognizer and for an ancestor UIScreenEdgePanGestureRecognizer.
func ScrollPanWaitsForTest(outerID, innerID driver.NodeID) (waitsForInner, waitsForScreenEdge bool, ok bool) {
	onMainSync(func() {
		if runner == nil || int(outerID) >= len(runner.views) || int(innerID) >= len(runner.views) {
			return
		}
		outer := runner.views[outerID]
		inner := runner.views[innerID]
		if outer == nil || inner == nil || outer.native == 0 || inner.native == 0 {
			return
		}
		outerPan := outer.native.Send(selPanRecognizer)
		innerPan := inner.native.Send(selPanRecognizer)
		if outerPan == 0 || innerPan == 0 {
			return
		}
		cmd := sel("gestureRecognizer:shouldRequireFailureOfGestureRecognizer:")
		waitsForInner = scrollPanWaits(outer.native, cmd, outerPan, innerPan)

		host := outer.native.Send(selSuperview)
		if host != 0 {
			edge := objc.ID(apple.Class("UIScreenEdgePanGestureRecognizer")).Send(selAlloc).
				Send(sel("initWithTarget:action:"), objc.ID(0), objc.SEL(0))
			host.Send(sel("addGestureRecognizer:"), edge)
			waitsForScreenEdge = scrollPanWaits(outer.native, cmd, outerPan, edge)
			host.Send(sel("removeGestureRecognizer:"), edge)
			edge.Send(selRelease)
		}
		ok = true
	})
	return waitsForInner, waitsForScreenEdge, ok
}
