//go:build linux && !android && nsgotest

package linux

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestTestSurfaceResizeKeepsContentHeight(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	w := startTestWindow(t, func(*core.Scope) core.Node { return core.View{} }, Options{
		Title:    "nsgo-testsurface-resize",
		Width:    240,
		Height:   100,
		TitleBar: driver.TitleBarSystem,
		test:     &testOpen{},
	})
	t.Cleanup(func() { w.onLoop(t, w.close) })
	ts := &testSurface{w: w}
	check := func(want driver.Size) {
		t.Helper()
		waitFrameCondition(t, fmt.Sprintf("testSurface content did not reach %v", want), func() (ok bool) {
			w.onLoop(t, func() {
				sw, sh := gtkWidgetGetWidth(w.surface), gtkWidgetGetHeight(w.surface)
				ok = sh == int32(want.Height) && sw >= int32(want.Width) && (want.Width < 240 || sw == int32(want.Width))
			})
			return
		})
		time.Sleep(150 * time.Millisecond)
		gotW, gotH := w.contentSize(t)
		if gotH != int32(want.Height) || (want.Width >= 240 && gotW != int32(want.Width)) {
			t.Fatalf("testSurface content is %dx%d, want %v", gotW, gotH, want)
		}
	}
	check(driver.Size{Width: 240, Height: 100})
	for _, size := range []driver.Size{
		{Width: 400, Height: 300},
		{Width: 240, Height: 90},
		{Width: 120, Height: 192},
	} {
		if err := ts.Resize(size); err != nil {
			t.Fatal(err)
		}
		check(size)
	}
}
