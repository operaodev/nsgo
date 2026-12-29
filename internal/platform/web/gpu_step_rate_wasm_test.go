//go:build js && wasm

package web

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestWebGPUStepRate draws with a step rate of 2 on WebGL 2, and checks that WebGPU reports that it has none.
func TestWebGPUStepRate(t *testing.T) {
	prog, err := wgsl.CompilePipeline(testhost.GPUStepRateWGSL)
	if err != nil {
		t.Fatal(err)
	}
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		want := backend == webgl.BackendWebGL2
		if got := g.ready.Features.InstanceStepRate; got != want {
			t.Errorf("InstanceStepRate %t, want %t", got, want)
		}
		if !want {
			return
		}
		g.submit(testhost.StepRateFrame(g.ready.Generation, driver.GPUShaderStage{IR: prog.IR}))
		if err := testhost.CheckStepRate(g.readbacks(t, 1)); err != nil {
			t.Error(err)
		}
	})
}
