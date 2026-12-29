//go:build linux && !android

package linux

import (
	"slices"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestHiddenCanvasAnnouncesNothing checks that GTK announces a canvas's live nodes only while assistive technology sees the canvas, and nothing of what changed meanwhile once it does again (#5519).
func TestHiddenCanvasAnnouncesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	app, steps, post := testhost.CanvasLiveApp()
	w := startTestWindow(t, app, Options{Title: "canvas live", Width: 360, Height: 240})
	var said []string
	announce := gtkAccessibleAnnounce
	w.onLoop(t, func() {
		gtkAccessibleAnnounce = func(_ uintptr, text *byte, _ int32) { said = append(said, goString(uintptr(unsafe.Pointer(text)))) }
	})
	defer w.onLoop(t, func() { gtkAccessibleAnnounce = announce })
	wait := func(step int) (got []string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			done := false
			w.onLoop(t, func() {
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
