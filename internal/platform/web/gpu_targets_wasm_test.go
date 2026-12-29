//go:build js && wasm

package web

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestWebGPUColorTargetsKeepTheirOwnState draws to three targets on WebGPU and on WebGL 2.
func TestWebGPUColorTargetsKeepTheirOwnState(t *testing.T) {
	prog, err := wgsl.CompilePipeline(testhost.GPUColorTargetsWGSL)
	if err != nil {
		t.Fatal(err)
	}
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		if g.ready.Limits.MaxColorAttachments < 3 {
			t.Skip("this browser shares one blend state between draw buffers")
		}
		g.submit(testhost.ColorTargetsFrame(g.ready.Generation, driver.GPUShaderStage{IR: prog.IR}))
		if err := testhost.CheckColorTargets(g.readbacks(t, 3)); err != nil {
			t.Error(err)
		}
	})
}

// TestGPUDrawsAddTheirBases draws from vertices and instances past the first, on WebGPU and on WebGL 2, whose gl_VertexID and gl_InstanceID leave out what the backend emulates.
func TestGPUDrawsAddTheirBases(t *testing.T) {
	prog, err := wgsl.CompilePipeline(testhost.GPUDrawBasesWGSL)
	if err != nil {
		t.Fatal(err)
	}
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		f, err := testhost.DrawBasesFrame(g.ready.Generation, func(vertex string) (driver.GPUShaderStage, error) {
			ir, err := prog.SelectEntries(vertex, "fs_main", "")
			return driver.GPUShaderStage{IR: ir}, err
		})
		if err != nil {
			t.Fatal(err)
		}
		g.submit(f)
		if err := testhost.CheckDrawBases(g.readbacks(t, 1)); err != nil {
			t.Error(err)
		}
	})
}
