//go:build windows

package windows

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestHiddenCanvasAnnouncesNothing checks that a canvas's live nodes raise LiveRegionChanged only while UI Automation sees the canvas, and not for what changed meanwhile once it does again (#5519).
func TestHiddenCanvasAnnouncesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	app, steps, post := testhost.CanvasLiveApp()
	hwnd := startApp(t, "nsgo-canvas-live", app, 360, 240)
	var said []string
	onMain(t, hwnd, func(*window) {
		uiaCanvasLiveHook = func(_ *view, a driver.CanvasLiveAnnouncement) { said = append(said, a.Text) }
	})
	defer onMain(t, hwnd, func(*window) { uiaCanvasLiveHook = nil })
	wait := func(step int) (got []string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			done := false
			onMain(t, hwnd, func(w *window) {
				done = slices.ContainsFunc(w.views, func(v *view) bool {
					return v != nil && v.viewProps().TestID == testhost.CanvasLiveMarker && v.viewProps().Label == strconv.Itoa(step)
				})
				got, said = slices.Concat(got, said), nil
			})
			if done {
				return got
			}
			if time.Now().After(deadline) {
				t.Fatalf("step %d did not mount", step)
			}
		}
	}
	wait(0)
	for i, step := range steps {
		post(step.Do)
		var want []string
		if step.Says != "" {
			want = []string{step.Says}
		}
		if got := wait(i + 1); !slices.Equal(got, want) {
			t.Errorf("%s: announced %q, want %q", step.Name, got, want)
		}
	}
}
