package gpu_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestCopiesFillEveryLayer holds the software device, the host's hardware one and the one that computes, such as Vulkan's, to copying every layer, face and slice asked for (#6699).
func TestCopiesFillEveryLayer(t *testing.T) { onEveryDevice(t, gputest.CheckCopies) }

// TestCopiesThatDoNotFitAreRefused checks that a copy that does not fit its texture or buffer reports an error and changes nothing, rather than copying the part that fits (#6699).
func TestCopiesThatDoNotFitAreRefused(t *testing.T) {
	const size = 8
	const fromBuffer, fromTexture, both = 1, 2, 3
	msaa := gpu.TextureDesc{SampleCount: 4}
	pixels := bytes.Repeat([]byte{0xff}, size*size*4*3)
	for _, c := range []struct {
		name         string
		dst          gpu.TextureDesc
		at           gpu.TextureCopy
		layout       gpu.DataLayout
		w, h, layers uint32
		want         string
		from         int             // what the region is refused from
		src          gpu.TextureDesc // of a copy from a texture; a larger array without a size
	}{
		{"layers past an array's end", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3}, gpu.TextureCopy{ArrayLayer: 2}, gpu.DataLayout{}, size, size, 2, "layers 2 to 3 do not fit the texture's 3", both, gpu.TextureDesc{}},
		{"layers of a 2D texture", gpu.TextureDesc{}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 2, "layers 0 to 1", both, gpu.TextureDesc{}},
		{"faces past a cube's end", gpu.TextureDesc{Dimension: gpu.DimCube}, gpu.TextureCopy{ArrayLayer: 4}, gpu.DataLayout{}, 1, 1, 3, "layers 4 to 6", both, gpu.TextureDesc{}},
		{"slices past a level's end", gpu.TextureDesc{Dimension: gpu.Dim3D, Depth: 4, MipLevels: 2}, gpu.TextureCopy{MipLevel: 1}, gpu.DataLayout{}, 1, 1, 3, "slices 0 to 2 do not fit the texture's 2", both, gpu.TextureDesc{}},
		{"a 3D texture's layer", gpu.TextureDesc{Dimension: gpu.Dim3D, Depth: 4}, gpu.TextureCopy{ArrayLayer: 1}, gpu.DataLayout{}, 1, 1, 1, "OriginZ picks its slice", both, gpu.TextureDesc{}},
		{"an array's slice", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3}, gpu.TextureCopy{OriginZ: 1}, gpu.DataLayout{}, 1, 1, 1, "ArrayLayer picks a layer", both, gpu.TextureDesc{}},
		{"a missing level", gpu.TextureDesc{}, gpu.TextureCopy{MipLevel: 1}, gpu.DataLayout{}, 1, 1, 1, "no mip level 1", both, gpu.TextureDesc{}},
		{"texels past the edge", gpu.TextureDesc{}, gpu.TextureCopy{OriginX: 1}, gpu.DataLayout{}, size, 1, 1, "do not fit mip level 0", both, gpu.TextureDesc{}},
		{"part of a block", gpu.TextureDesc{Format: gpu.FormatBC1RGBAUnorm}, gpu.TextureCopy{}, gpu.DataLayout{}, 2, 4, 1, "4x4 blocks", both, gpu.TextureDesc{}},
		{"a depth texture from a buffer", gpu.TextureDesc{Format: gpu.FormatDepth32Float}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "takes no copies from a buffer", fromBuffer, gpu.TextureDesc{}},
		{"a multisampled texture", msaa, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "a multisampled texture takes no copies from a buffer", fromBuffer, gpu.TextureDesc{}},
		{"4 samples to 1", gpu.TextureDesc{}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "4 samples does not copy to one of 1: ResolveTexture does that", fromTexture, msaa},
		{"1 sample to 4", msaa, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "1 samples does not copy to one of 4", fromTexture, gpu.TextureDesc{SampleCount: 1}},
		{"4 samples of depth to 1", gpu.TextureDesc{Format: gpu.FormatDepth32Float}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "4 samples does not copy to one of 1", fromTexture, msaa},
		{"part of a multisampled level", msaa, gpu.TextureCopy{}, gpu.DataLayout{}, size, size / 2, 1, "copied whole", fromTexture, msaa},
		{"a multisampled level into a larger one", gpu.TextureDesc{Width: 2 * size, SampleCount: 4}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "copied whole", fromTexture, msaa},
		{"a multisampled level of another format", gpu.TextureDesc{Format: gpu.FormatRGBA8UnormSRGB, SampleCount: 4}, gpu.TextureCopy{}, gpu.DataLayout{}, size, size, 1, "does not copy to", fromTexture, gpu.TextureDesc{Format: gpu.FormatRGBA8Unorm, SampleCount: 4}},
		{"a short buffer", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3}, gpu.TextureCopy{}, gpu.DataLayout{Offset: 1}, size, size, 3, "of a buffer of 768", fromBuffer, gpu.TextureDesc{}},
		{"rows that overlap", gpu.TextureDesc{}, gpu.TextureCopy{}, gpu.DataLayout{BytesPerRow: 16}, size, size, 1, "BytesPerRow 16", fromBuffer, gpu.TextureDesc{}},
		{"images that overlap", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3}, gpu.TextureCopy{}, gpu.DataLayout{RowsPerImage: 4}, size, size, 2, "RowsPerImage 4", fromBuffer, gpu.TextureDesc{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, from := range []int{fromBuffer, fromTexture} {
				if c.from&from == 0 {
					continue
				}
				r := gpu.NewSoftwareRenderer(1, 1, gpu.FormatUndefined)
				defer r.Close()
				dev := r.Device()
				c.dst.Width, c.dst.Height, c.dst.Usage = max(c.dst.Width, size), size, gpu.TextureSampled|gpu.TextureCopySrc|gpu.TextureCopyDst
				if c.dst.SampleCount > 1 {
					c.dst.Usage |= gpu.TextureRenderAttachment
				}
				if c.dst.Format == gpu.FormatUndefined {
					c.dst.Format = gpu.FormatRGBA8Unorm
				}
				tex, err := dev.CreateTexture(nil, c.dst)
				if err != nil {
					t.Fatal(err)
				}
				at, enc := c.at, dev.BeginEncoder()
				at.Texture = tex
				if from == fromTexture {
					c.src.Width, c.src.Height, c.src.Usage = size, size, gpu.TextureRenderAttachment|gpu.TextureCopySrc
					if c.src.SampleCount == 0 {
						c.src = gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 4, Width: 16, Height: 16, Usage: gpu.TextureCopySrc}
					}
					if c.src.Format == gpu.FormatUndefined {
						c.src.Format = c.dst.Format
					}
					src, err := dev.CreateTexture(nil, c.src)
					if err != nil {
						t.Fatal(err)
					}
					if c.src.SampleCount > 1 && !c.src.Format.IsDepth() {
						enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: src, ClearColor: core.RGB(0xffffff)}}}).End()
					}
					enc.CopyTextureToTexture(gpu.TextureCopy{Texture: src}, at, c.w, c.h, c.layers)
				} else {
					buf, err := dev.CreateBuffer(nil, gpu.BufferDesc{Usage: gpu.UsageCopySrc, Data: pixels})
					if err != nil {
						t.Fatal(err)
					}
					enc.CopyBufferToTexture(gpu.BufferCopy{Buffer: buf, Layout: c.layout}, at, c.w, c.h, c.layers)
				}
				cb := enc.Finish()
				dev.Submit(cb)
				if err := r.LastError(); !errors.Is(err, gpu.ErrInvalidDescriptor) || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("from a texture %t: LastError = %v, want ErrInvalidDescriptor saying %q", from == fromTexture, err, c.want)
				}
				dev.ReadTexture(tex, gpu.TextureRegion{}, func(got []byte, err error) {
					if err != nil {
						t.Error(err)
					}
					if i := slices.IndexFunc(got, func(b byte) bool { return b != 0 }); i >= 0 && !c.dst.Format.IsDepth() {
						t.Errorf("the refused copy wrote byte %d", i)
					}
				})
				r.WaitIdle()
			}
		})
	}
}
