package gpu_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestTexturesKeepTheirChannelOrder holds the software device, the host's hardware one and the one that computes, such as Vulkan's, to the same order of red and blue in every upload, copy and readback (#5325).
func TestTexturesKeepTheirChannelOrder(t *testing.T) { onEveryDevice(t, gputest.CheckChannelOrder) }

// onEveryDevice runs check on the software device, the host's hardware one, and the one that computes where that is another.
func onEveryDevice(t *testing.T, check func(*testing.T, gputest.Renderer)) {
	t.Run("software", func(t *testing.T) {
		r := gpu.NewSoftwareRenderer(1, 1, gpu.FormatUndefined)
		defer r.Close()
		check(t, r)
	})
	t.Run("hardware", func(t *testing.T) {
		r := newHardwareRenderer(t, 1, 1)
		t.Logf("%+v", r.Device().Adapter())
		check(t, r)
	})
	t.Run("compute", func(t *testing.T) {
		r, err := gpu.NewComputeRenderer()
		if err != nil {
			t.Skipf("no hardware GPU that computes: %v", err)
		}
		defer r.Close()
		if r.Device().SupportsRenderPasses() {
			t.Skip("no device for compute alone")
		}
		t.Logf("%+v", r.Device().Adapter())
		check(t, r)
	})
}
