package ios

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestScrollSharesPanAxis(t *testing.T) {
	vertList := scrollPanInfo{
		enabled:          true,
		nsgoScroll:       true,
		bounces:          true,
		alwaysBounceVert: true,
		contentW:         390,
		contentH:         2000,
		viewportW:        390,
		viewportH:        600,
	}
	horizPager := scrollPanInfo{
		enabled:           true,
		nsgoScroll:        true,
		horizontal:        true,
		bounces:           true,
		alwaysBounceHoriz: true,
		contentW:          1170,
		contentH:          600,
		viewportW:         390,
		viewportH:         600,
	}
	for _, tc := range []struct {
		name         string
		outer, inner scrollPanInfo
		want         bool
	}{
		{
			name:  "fitting horizontal scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:           true,
				nsgoScroll:        true,
				horizontal:        true,
				bounces:           true,
				alwaysBounceHoriz: true,
				contentW:          300,
				contentH:          120,
				viewportW:         350,
				viewportH:         120,
			},
			want: false,
		},
		{
			name:  "overflowing horizontal scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:           true,
				nsgoScroll:        true,
				horizontal:        true,
				bounces:           true,
				alwaysBounceHoriz: true,
				contentW:          900,
				contentH:          240,
				insetTop:          12,
				insetBottom:       12,
				viewportW:         350,
				viewportH:         120,
			},
			want: false,
		},
		{
			name:  "vertical list in horizontal pager",
			outer: horizPager,
			inner: vertList,
			want:  false,
		},
		{
			name:  "same-axis overflowing vertical scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:          true,
				nsgoScroll:       true,
				bounces:          true,
				alwaysBounceVert: true,
				contentW:         350,
				contentH:         500,
				viewportW:        350,
				viewportH:        200,
			},
			want: true,
		},
		{
			name:  "same-axis fitting bouncing vertical scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:          true,
				nsgoScroll:       true,
				bounces:          true,
				alwaysBounceVert: true,
				contentW:         350,
				contentH:         100,
				viewportW:        350,
				viewportH:        200,
			},
			want: true,
		},
		{
			name:  "same-axis fitting NoBounces vertical scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:    true,
				nsgoScroll: true,
				contentW:   350,
				contentH:   100,
				viewportW:  350,
				viewportH:  200,
			},
			want: false,
		},
		{
			name:  "same-axis NoScroll vertical scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:          true,
				nsgoScroll:       true,
				noScroll:         true,
				bounces:          true,
				alwaysBounceVert: true,
				contentW:         350,
				contentH:         500,
				viewportW:        350,
				viewportH:        200,
			},
			want: false,
		},
		{
			name:  "same-axis overflowing horizontal scroll in horizontal pager",
			outer: horizPager,
			inner: scrollPanInfo{
				enabled:           true,
				nsgoScroll:        true,
				horizontal:        true,
				bounces:           true,
				alwaysBounceHoriz: true,
				contentW:          800,
				contentH:          200,
				viewportW:         350,
				viewportH:         200,
			},
			want: true,
		},
		{
			name:  "same-axis fitting NoBounces horizontal scroll in horizontal pager",
			outer: horizPager,
			inner: scrollPanInfo{
				enabled:    true,
				nsgoScroll: true,
				horizontal: true,
				contentW:   200,
				contentH:   200,
				viewportW:  350,
				viewportH:  200,
			},
			want: false,
		},
		{
			name:  "unzoomed fitting zoomable scroll in horizontal pager",
			outer: horizPager,
			inner: scrollPanInfo{
				enabled:          true,
				nsgoScroll:       true,
				zooms:            true,
				bounces:          true,
				alwaysBounceVert: true,
				contentW:         390,
				contentH:         600,
				viewportW:        390,
				viewportH:        600,
			},
			want: false,
		},
		{
			name:  "zoomed overflowing zoomable scroll in horizontal pager",
			outer: horizPager,
			inner: scrollPanInfo{
				enabled:          true,
				nsgoScroll:       true,
				zooms:            true,
				bounces:          true,
				alwaysBounceVert: true,
				contentW:         780,
				contentH:         1200,
				viewportW:        390,
				viewportH:        600,
			},
			want: true,
		},
		{
			name:  "zoomed overflowing zoomable scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:    true,
				nsgoScroll: true,
				zooms:      true,
				contentW:   780,
				contentH:   1200,
				viewportW:  390,
				viewportH:  600,
			},
			want: true,
		},
		{
			name:  "unzoomed NoBounces fitting zoomable scroll in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:    true,
				nsgoScroll: true,
				zooms:      true,
				contentW:   350,
				contentH:   200,
				viewportW:  350,
				viewportH:  200,
			},
			want: false,
		},
		{
			name:  "fitting multiline text view in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:   true,
				textView:  true,
				bounces:   true,
				contentW:  350,
				contentH:  80,
				viewportW: 350,
				viewportH: 120,
			},
			want: false,
		},
		{
			name:  "overflowing multiline text view in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:   true,
				textView:  true,
				bounces:   true,
				contentW:  350,
				contentH:  280,
				viewportW: 350,
				viewportH: 120,
			},
			want: true,
		},
		{
			name:  "multiline text view in horizontal pager",
			outer: horizPager,
			inner: scrollPanInfo{
				enabled:   true,
				textView:  true,
				bounces:   true,
				contentW:  350,
				contentH:  280,
				viewportW: 350,
				viewportH: 120,
			},
			want: false,
		},
		{
			name:  "hosted web scroll view in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:   true,
				bounces:   true,
				contentW:  350,
				contentH:  200,
				viewportW: 350,
				viewportH: 200,
			},
			want: true,
		},
		{
			name:  "disabled hosted scroll view in vertical list",
			outer: vertList,
			inner: scrollPanInfo{
				enabled:   false,
				contentW:  350,
				contentH:  500,
				viewportW: 350,
				viewportH: 200,
			},
			want: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scrollSharesPanAxis(tc.outer, tc.inner); got != tc.want {
				t.Errorf("scrollSharesPanAxis = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPanYieldsToAncestor(t *testing.T) {
	type limits struct{ offset, start, end float64 }
	right := limits{240, 0, 240}
	left := limits{0, 0, 240}
	middle := limits{120, 0, 240}
	for _, tc := range []struct {
		name              string
		dx, dy            float64
		childX, parentX   limits
		childY, parentY   limits
		ordinaryScroll    bool
		childPansX        bool
		childPansY        bool
		parentPansX       bool
		parentPansY       bool
		explicitPanChecks bool
		want              bool
	}{
		{name: "no direction yet", parentX: middle},
		{name: "equal viewport and content", dx: -12, parentX: left, want: true},
		{name: "toward left edge", dx: 12, childX: left, parentX: middle, want: true},
		{name: "toward right edge", dx: -12, childX: right, parentX: middle, want: true},
		{name: "away from left edge", dx: -12, childX: left, parentX: middle},
		{name: "away from right edge", dx: 12, childX: right, parentX: middle},
		{name: "within zoomed content", dx: -12, childX: middle, parentX: middle},
		{name: "both views at the edge", dx: -12, childX: right, parentX: right},
		{name: "within half a point of trailing inset", dx: -12, childX: limits{244.75, -4, 245}, parentX: middle, want: true},
		{name: "diagonal horizontal wins", dx: -12, dy: 10, childX: right, childY: middle, parentX: middle, want: true},
		{name: "vertical pull is not gated", dy: 12, parentY: middle},
		{name: "ordinary vertical edge yields", dy: 12, parentY: middle, ordinaryScroll: true, want: true},
		{name: "ordinary vertical child keeps drag", dy: 12, childY: middle, parentY: middle, ordinaryScroll: true},
		{
			name:              "diagonal vertical drag on overflowing horizontal child yields to vertical ancestor",
			dx:                12,
			dy:                -180,
			childX:            middle,
			parentY:           middle,
			ordinaryScroll:    true,
			childPansX:        true,
			parentPansY:       true,
			explicitPanChecks: true,
			want:              true,
		},
		{
			name:              "diagonal downward pull on horizontal child yields to vertical ancestor at top edge",
			dx:                12,
			dy:                60,
			childX:            middle,
			parentY:           left,
			ordinaryScroll:    true,
			childPansX:        true,
			parentPansY:       true,
			explicitPanChecks: true,
			want:              true,
		},
		{
			name:              "horizontal drag on overflowing horizontal child stays on child",
			dx:                -60,
			dy:                4,
			childX:            middle,
			parentY:           middle,
			ordinaryScroll:    true,
			childPansX:        true,
			parentPansY:       true,
			explicitPanChecks: true,
			want:              false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			canMove := func(x, y limits) func(bool, float64) bool {
				return func(horizontal bool, delta float64) bool {
					l := y
					if horizontal {
						l = x
					}
					return scrollAxisCanMove(l.offset, l.start, l.end, delta)
				}
			}
			childMove := canMove(tc.childX, tc.childY)
			parentMove := canMove(tc.parentX, tc.parentY)
			ancestor := parentMove
			if tc.explicitPanChecks {
				ancestor = func(horizontal bool, delta float64) bool {
					childPans := tc.childPansY
					parentPans := tc.parentPansY
					if horizontal {
						childPans = tc.childPansX
						parentPans = tc.parentPansX
					}
					if tc.ordinaryScroll && !childPans {
						return parentPans
					}
					return parentMove(horizontal, delta)
				}
			}
			if got := panYieldsToAncestor(tc.dx, tc.dy, !tc.ordinaryScroll, childMove, ancestor); got != tc.want {
				t.Errorf("yields to ancestor = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIndicatorInset(t *testing.T) {
	for _, tc := range []struct {
		name         string
		app, covered driver.Points
		safe, want   float64
	}{
		{name: "UIKit adds the safe area", safe: 34},
		{name: "the app's comes on top of it", app: 20, safe: 34, want: 20},
		{name: "a header reaches past the status bar", covered: 116, safe: 62, want: 54},
		{name: "a header UIKit counts in the safe area", covered: 116, safe: 116},
		{name: "the keyboard covers the home indicator", app: 8, covered: 329, safe: 34, want: 303},
		{name: "away from the safe area", covered: 329, want: 329},
		{name: "a keyboard over less than the safe area", covered: 10, safe: 34},
	} {
		if got := indicatorInset(tc.app, tc.covered, tc.safe); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
