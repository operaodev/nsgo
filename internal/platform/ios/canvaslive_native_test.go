//go:build ios && nsgotest

package ios_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/ios"
	"github.com/nsgo-dev/nsgo/internal/testhost"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestHiddenCanvasAnnouncesNothing checks that VoiceOver is told of a canvas's live nodes only while it sees the canvas, and not of what changed meanwhile once it does again (#5519).
func TestHiddenCanvasAnnouncesNothing(t *testing.T) {
	view, steps, _ := testhost.CanvasLiveApp()
	app := nsgotest.Start(t, view)
	heard, restore := ios.AnnouncementsForTest()
	defer restore()
	for _, step := range steps {
		app.Post(step.Do)
		app.Settle()
		var want []string
		if step.Says != "" {
			want = []string{step.Says}
		}
		if got := heard(); !slices.Equal(got, want) {
			t.Errorf("%s: announced %q, want %q", step.Name, got, want)
		}
	}
}
