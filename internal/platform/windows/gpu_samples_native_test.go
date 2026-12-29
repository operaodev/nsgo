//go:build windows

package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// singleSampleOps are the native ops of an adapter that refuses 4x swap targets while refuse is set, for which CreateSwapTargets falls back to one sample.
type singleSampleOps struct {
	*d3d11NativeOps
	refuse bool
}

func (o *singleSampleOps) CreateSwapTargets(pw, ph uint32, cfg driver.GPUViewConfig) (d3dReleaser, uint32, error) {
	if o.refuse {
		cfg.SampleCount = 1
	}
	return o.d3d11NativeOps.CreateSwapTargets(pw, ph, cfg)
}

// TestD3D11DrawsTheSamplesItReports checks that a view of 4 samples draws what its ready event says, 4 or the 1 it fell back to, and that one that loses them at a new size draws on with the same pipelines (#6722).
func TestD3D11DrawsTheSamplesItReports(t *testing.T) {
	if !gpuAvailable() {
		t.Skip("Direct3D 11 or D3DCompile unavailable")
	}
	prog, err := wgsl.CompilePipeline(testhost.GPUSurfaceSamplesWGSL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		refuse bool
		want   int
	}{{"given", false, 4}, {"refused", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			var last *driver.GPUEvent
			ops := &singleSampleOps{d3d11NativeOps: &d3d11NativeOps{scaleFn: func() float32 { return 1 }}, refuse: tc.refuse}
			ctrl := newD3DGPUController(ops, func(ev *driver.GPUEvent) { last = ev })
			defer ctrl.Release()
			ctrl.Configure(driver.GPUViewConfig{SampleCount: 4, DepthFormat: driver.GPUFormatDepth24Plus})
			if !ctrl.MountOrResize(32, 24) {
				t.Fatal("MountOrResize failed")
			}
			ready := last
			if ready.Kind != driver.GPUEventDeviceReady || ready.SurfaceSamples != tc.want {
				t.Fatalf("event %+v, want ready with %d samples", ready, tc.want)
			}
			ctrl.Submit(driver.GPUFrame{Generation: ready.Generation, Ops: []driver.GPUResourceOp{testhost.SurfaceSamplesPipeline(driver.GPUShaderStage{IR: prog.IR}, ready.SurfaceFormat, tc.want)}})
			draw := func(width, samples int) {
				t.Helper()
				ctrl.Submit(testhost.SurfaceSamplesFrame(ready.Generation))
				if last.Kind != driver.GPUEventReadback {
					t.Fatalf("event %+v, want the readback", last)
				}
				if err := testhost.CheckSurfaceSamples(last.Pixels, width, samples); err != nil {
					t.Error(err)
				}
			}
			draw(32, tc.want)
			ops.refuse = true
			ctrl.MountOrResize(40, 28)
			if lost := last.Kind == driver.GPUEventError && last.ErrorCode == driver.GPUErrorOutOfMemory; lost != (tc.want == 4) {
				t.Errorf("event %+v after a size without 4 samples", last)
			}
			draw(40, 1)
			ops.refuse = false
			ctrl.MountOrResize(48, 28)
			draw(48, tc.want)
		})
	}
}
