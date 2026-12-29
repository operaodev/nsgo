package gpu_test

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestComputeBarriersInHelpers waits at workgroupBarrier and storageBarrier in helper functions on the software device and on the host's GPUs that draw and that compute alone (#5453).
func TestComputeBarriersInHelpers(t *testing.T) {
	t.Run("software", func(t *testing.T) {
		r := gpu.NewSoftwareRenderer(1, 1, gpu.FormatUndefined)
		t.Cleanup(r.Close)
		gputest.CheckBarrierHelpers(t, r)
	})
	for name, open := range map[string]func() (*gpu.HardwareRenderer, error){
		"hardware": func() (*gpu.HardwareRenderer, error) { return gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined) },
		"compute":  gpu.NewComputeRenderer,
	} {
		t.Run(name, func(t *testing.T) {
			r, err := open()
			if errors.Is(err, gpu.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			if !r.Device().SupportsCompute() {
				t.Skipf("%s runs no compute", r.Device().Adapter().API)
			}
			gputest.CheckBarrierHelpers(t, r)
		})
	}
}

// TestComputeCallEffects calls helpers that write memory within expressions on the software device and on the host's GPUs that draw and that compute alone (#6726).
func TestComputeCallEffects(t *testing.T) {
	t.Run("software", func(t *testing.T) {
		r := gpu.NewSoftwareRenderer(1, 1, gpu.FormatUndefined)
		t.Cleanup(r.Close)
		gputest.CheckCallEffects(t, r)
	})
	for name, open := range map[string]func() (*gpu.HardwareRenderer, error){
		"hardware": func() (*gpu.HardwareRenderer, error) { return gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined) },
		"compute":  gpu.NewComputeRenderer,
	} {
		t.Run(name, func(t *testing.T) {
			r, err := open()
			if errors.Is(err, gpu.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			if !r.Device().SupportsCompute() {
				t.Skipf("%s runs no compute", r.Device().Adapter().API)
			}
			gputest.CheckCallEffects(t, r)
		})
	}
}
