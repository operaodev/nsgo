//go:build windows

package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestD3D11DrawsToOneLevelAndLayer holds Direct3D 11 to the software device in passes that draw to, resolve into or depth test with textures of several levels, layers and slices (#5323).
func TestD3D11DrawsToOneLevelAndLayer(t *testing.T) {
	prev := driver.GPUHeadlessHost
	driver.GPUHeadlessHost = d3d11Host{d3dDriverWARP}
	defer func() { driver.GPUHeadlessHost = prev }()
	r, err := gpu.NewHardwareRenderer(gputest.Width, gputest.Height, gpu.FormatUndefined)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	gputest.CheckAttachments(t, r)
}
