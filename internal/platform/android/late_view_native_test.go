//go:build android && nsgotest

package android

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// Android gives out a window's insets as it first lays it out and not again for a view that joins later, so one a host added in place of its loading screen drew its header under the status bar. Activity.setContentView asks for them again, but ViewGroup.addView, which AppCompat's setContentView calls, does not.
func TestLateViewTakesSafeArea(t *testing.T) {
	surface, err := testhost.Current().Open(func(*core.Scope) core.Node { return core.View{} }, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := surface.(*testSurface)
	s.Sync()
	data, err := s.ask(map[string]any{"op": "late-view-safe-area"})
	if err != nil {
		t.Fatal(err)
	}
	var safe struct{ Late, Shown [4]int }
	if err := json.Unmarshal([]byte(data), &safe); err != nil {
		t.Fatal(err)
	}
	if safe.Shown == [4]int{} {
		t.Skip("the device's window has no insets")
	}
	if safe.Late != safe.Shown {
		t.Errorf("a view added late has the safe area %v (top, right, bottom, left), want %v", safe.Late, safe.Shown)
	}
}
