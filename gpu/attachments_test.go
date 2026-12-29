package gpu_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestHardwareRendererDrawsToOneLevelAndLayer holds the host's hardware GPU to the software device in passes that draw to, resolve into or depth test with textures of several levels, layers and slices (#5323).
func TestHardwareRendererDrawsToOneLevelAndLayer(t *testing.T) {
	gputest.CheckAttachments(t, newHardwareRenderer(t, gputest.Width, gputest.Height))
}
