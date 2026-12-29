//go:build js && wasm

package web

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestWebGPUFloatTexturesKeepTheirBits uploads, draws and reads back each float format on WebGPU and on WebGL 2.
func TestWebGPUFloatTexturesKeepTheirBits(t *testing.T) {
	prog, err := wgsl.CompilePipeline(testhost.GPUFloatCopyWGSL)
	if err != nil {
		t.Fatal(err)
	}
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		features := g.ready.Features
		t.Log(features.FormatUsages)
		if features.ExtendedFormatUsage(driver.GPUFormatRGBA32Float)&driver.GPUFormatSampled == 0 {
			t.Error("RGBA32Float cannot be sampled")
		}
		f := testhost.FloatCopyFrame(g.ready.Generation, features, driver.GPUShaderStage{IR: prog.IR})
		g.submit(f)
		if err := testhost.CheckFloatCopies(features, g.readbacks(t, len(f.Passes))); err != nil {
			t.Error(err)
		}
	})
}
