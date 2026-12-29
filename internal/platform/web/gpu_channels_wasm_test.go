//go:build js && wasm

package web

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
)

// TestWebKeepsTheChannelOrder holds WebGPU and WebGL 2 to one order of red and blue in every upload, copy and readback (#5325).
func TestWebKeepsTheChannelOrder(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		gputest.CheckChannelOrder(t, newTestRenderer(t, backend))
	})
}

// TestWebCopiesEveryLayer holds WebGPU and WebGL 2 to copying every layer, face and slice asked for (#6699).
func TestWebCopiesEveryLayer(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		gputest.CheckCopies(t, newTestRenderer(t, backend))
	})
}
