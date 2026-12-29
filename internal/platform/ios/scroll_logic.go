package ios

import (
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// scrollPanInfo describes a UIScrollView's configuration and geometry for
// deciding which axes its UIKit panGestureRecognizer can recognize.
type scrollPanInfo struct {
	enabled                 bool
	nsgoScroll              bool
	noScroll                bool
	horizontal              bool
	zooms                   bool
	textView                bool
	bounces                 bool
	alwaysBounceHoriz       bool
	alwaysBounceVert        bool
	hasRefreshControl       bool
	contentW, contentH      float64
	insetTop, insetLeft     float64
	insetBottom, insetRight float64
	viewportW, viewportH    float64
}

// pansAlong reports whether the scroll view's UIKit panGestureRecognizer can
// pan or rubber-band along horizontal (true = X, false = Y).
func (s scrollPanInfo) pansAlong(horizontal bool) bool {
	if !s.enabled {
		return false
	}
	if s.nsgoScroll {
		if s.noScroll {
			return false
		}
		if !s.zooms && s.horizontal != horizontal {
			return false
		}
	} else if s.textView {
		if horizontal {
			return false
		}
	} else {
		// Other UIKit UIScrollView subclasses (such as WKScrollView, which
		// drives internal CSS overflow scrollers even when top-level contentSize
		// fits bounds) may pan on either axis while enabled.
		return true
	}
	if horizontal {
		if s.bounces && s.alwaysBounceHoriz {
			return true
		}
		return s.contentW+s.insetLeft+s.insetRight > s.viewportW
	}
	if (s.bounces && s.alwaysBounceVert) || s.hasRefreshControl {
		return true
	}
	return s.contentH+s.insetTop+s.insetBottom > s.viewportH
}

// scrollSharesPanAxis reports whether outer's panGestureRecognizer must wait
// for descendant inner's panGestureRecognizer to fail because both scroll views
// can pan along at least one common axis.
func scrollSharesPanAxis(outer, inner scrollPanInfo) bool {
	return (outer.pansAlong(false) && inner.pansAlong(false)) ||
		(outer.pansAlong(true) && inner.pansAlong(true))
}

// panYieldsToAncestor is shared by the native scroll pan and the zoom gate,
// which only intervenes for horizontal drags.
func panYieldsToAncestor(dx, dy float64, horizontalOnly bool, inner, ancestor func(horizontal bool, delta float64) bool) bool {
	horizontal := math.Abs(dx) > math.Abs(dy)
	delta := dy
	if horizontal {
		delta = dx
	}
	return delta != 0 && (!horizontalOnly || horizontal) && !inner(horizontal, delta) && ancestor(horizontal, delta)
}

func scrollAxisCanMove(offset, start, end, delta float64) bool {
	const slack = 0.5 // offsets land on fractions of a point
	// The content offset moves in the opposite direction to the finger.
	return delta > 0 && offset > start+slack || delta < 0 && offset < end-slack
}

// indicatorInset is a scroll indicator's inset on one side: app, the app's
// own, past what covers the view there (a header, the keyboard), less the
// part of covered in the safe area, which UIKit adds itself.
func indicatorInset(app, covered driver.Points, safe float64) float64 {
	return float64(app) + max(float64(covered)-safe, 0)
}
