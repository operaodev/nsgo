//go:build linux && !android

package linux

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestLinuxOpenGLBarriersInHelpers runs helper functions that wait at barriers on OpenGL and OpenGL ES, software implementations included (#5453).
func TestLinuxOpenGLBarriersInHelpers(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckBarrierHelpers(t, newTestGLComputeRenderer(t, 1, 1, forceES))
		})
	}
}

// TestLinuxOpenGLCallEffects calls helpers that write memory within expressions on OpenGL and OpenGL ES, software implementations included (#6726).
func TestLinuxOpenGLCallEffects(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckCallEffects(t, newTestGLComputeRenderer(t, 1, 1, forceES))
		})
	}
}
