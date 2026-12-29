//go:build js && wasm

package web

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
)

// TestGPUKeepsTheTopRowFirst holds WebGPU and WebGL 2 to the software device's orientation (#5488).
func TestGPUKeepsTheTopRowFirst(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		gputest.CheckOrientation(t, newTestRenderer(t, backend))
	})
}
