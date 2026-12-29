//go:build darwin && !ios

package macos

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/platform/apple"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestHiddenCanvasAnnouncesNothing checks that VoiceOver is told of a canvas's live nodes only while it sees the canvas, and not of what changed meanwhile once it does again (#5519).
func TestHiddenCanvasAnnouncesNothing(t *testing.T) {
	onMain(func() { testHiddenCanvasAnnouncesNothing(t) })
}

func testHiddenCanvasAnnouncesNothing(t *testing.T) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))
	window := objc.ID(classWindow).Send(selAlloc).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(200, 400, 360, 240), uint(0), uint(2), false,
	)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()

	var said []string
	post := axPost
	axPost = func() func(element, name, info objc.ID) {
		return func(_, name, info objc.ID) {
			if apple.GoString(name) == apple.GoString(apple.Global(appKitPath, "NSAccessibilityAnnouncementRequestedNotification")) {
				said = append(said, apple.GoString(info.Send(sel("objectForKey:"), apple.Global(appKitPath, "NSAccessibilityAnnouncementKey"))))
			}
		}
	}
	defer func() { axPost = post }()

	app, steps, run := testhost.CanvasLiveApp()
	ev := NewView(app, Options{})
	defer ev.Close()
	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFront:"), objc.ID(0))
	wait := func(step int) {
		t.Helper()
		if !pumpAppUntil(func() bool {
			return slices.ContainsFunc(ev.s.views, func(v *view) bool {
				return v != nil && v.viewProps().TestID == testhost.CanvasLiveMarker && v.viewProps().Label == strconv.Itoa(step)
			})
		}, 5*time.Second) {
			t.Fatalf("step %d did not mount", step)
		}
	}
	wait(0)
	for i, step := range steps {
		said = nil
		run(step.Do)
		wait(i + 1)
		var want []string
		if step.Says != "" {
			want = []string{step.Says}
		}
		if !slices.Equal(said, want) {
			t.Errorf("%s: announced %q, want %q", step.Name, said, want)
		}
	}
}
