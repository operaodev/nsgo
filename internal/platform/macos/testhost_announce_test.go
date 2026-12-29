//go:build darwin && !ios && nsgotest

package macos

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// An announcement opens nothing on the screen, so an offscreen test of an app that makes one goes on.
func TestOffscreenAcceptsAnnouncements(t *testing.T) {
	accept := offscreenGuard(t.Errorf)
	for _, it := range []driver.MountItem{{Kind: driver.ItemAnnounce, Value: "Saved"}, {Kind: driver.ItemFrame}} {
		if !accept(&driver.MountBatch{Items: []driver.MountItem{it}}) {
			t.Errorf("%s is refused", it.Kind)
		}
	}
}
