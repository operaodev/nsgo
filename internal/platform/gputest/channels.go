package gputest

import (
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

// rowPitch is the pitch of the rows CheckChannelOrder copies from a buffer, which WebGPU wants to be a multiple of 256.
const rowPitch = 256

// CheckChannelOrder holds r's device to one order of the color channels in the 8-bit RGBA and BGRA formats, of the extended ones those it draws to: pixels uploaded whole and in part, copied from a buffer and from a texture, and cleared, in a smaller level and a later layer too, read back as R, G, B, A, and shaders read the same colors.
func CheckChannelOrder(t *testing.T, r Renderer) {
	dev := r.Device()
	for _, format := range []gpu.TextureFormat{gpu.FormatRGBA8Unorm, gpu.FormatRGBA8UnormSRGB, gpu.FormatBGRA8Unorm, gpu.FormatBGRA8UnormSRGB} {
		if !dev.SupportsFormatUsage(format, gpu.FormatUsageSampled|gpu.FormatUsageRenderable) {
			t.Logf("%s has no %s textures", dev.Adapter().API, format)
			continue
		}
		for _, shape := range []struct {
			name          string
			dim           gpu.TextureDimension
			w, h          int
			layers, depth uint32
		}{
			{"2D", gpu.Dim2D, 16, 12, 1, 1},
			{"2D array", gpu.Dim2DArray, 16, 12, 3, 1},
			{"cube", gpu.DimCube, 16, 16, 6, 1},
			{"3D", gpu.Dim3D, 16, 12, 1, 4},
		} {
			if shape.dim == gpu.Dim3D && !dev.SupportsTexture3D() {
				continue
			}
			t.Run(format.String()+"/"+shape.name, func(t *testing.T) {
				c := channelCheck{t: t, r: r, dev: dev, desc: gpu.TextureDesc{
					Dimension: shape.dim, Width: uint32(shape.w), Height: uint32(shape.h), Layers: shape.layers, Depth: shape.depth, MipLevels: 2,
					Format: format, Usage: gpu.TextureSampled | gpu.TextureCopySrc | gpu.TextureCopyDst,
				}}
				if dev.SupportsRenderPasses() {
					c.desc.Usage |= gpu.TextureRenderAttachment
				}
				c.level("first level", subresource{w: shape.w, h: shape.h})
				last := subresource{mip: 1, w: shape.w / 2, h: shape.h / 2, layer: shape.layers - 1}
				if shape.dim == gpu.Dim3D {
					last.z = shape.depth/2 - 1
				}
				c.level("last level and layer", last)
			})
		}
	}
}

// subresource is one image of a texture: a level, w by h pixels, of an array layer or a depth slice.
type subresource struct {
	mip, layer, z uint32
	w, h          int
}

type channelCheck struct {
	t    *testing.T
	r    Renderer
	dev  *gpu.Device
	desc gpu.TextureDesc
}

func (c channelCheck) check(what string, err error) {
	c.t.Helper()
	if err == nil {
		err = c.r.LastError()
	}
	if err != nil {
		c.t.Fatalf("%s: %s: %v", c.dev.Adapter().API, what, err)
	}
}

func (c channelCheck) texture(desc gpu.TextureDesc) *gpu.Texture {
	c.t.Helper()
	tex, err := c.dev.CreateTexture(nil, desc)
	c.check("CreateTexture", err)
	c.t.Cleanup(func() { _ = tex.Close() })
	return tex
}

// channelPixels is a w by h image whose channels all differ, and which differs by seed.
func channelPixels(w, h, seed int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = byte(200+seed+i%40), byte(90+seed+i%30), byte(10+seed+i%50), byte(255-i%20)
	}
	return img
}

// stored is img as a texture of the check's format takes it, its rows pitch bytes apart.
func (c channelCheck) stored(img *image.RGBA, pitch int) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, pitch*h)
	for y := range h {
		copy(out[y*pitch:], img.Pix[y*img.Stride:y*img.Stride+w*4])
		if c.desc.Format == gpu.FormatBGRA8Unorm || c.desc.Format == gpu.FormatBGRA8UnormSRGB {
			for x := range w {
				px := out[y*pitch+x*4:]
				px[0], px[2] = px[2], px[0]
			}
		}
	}
	return out
}

// put draws img over want at x, y.
func put(want, img *image.RGBA, x, y int) {
	for row := range img.Rect.Dy() {
		copy(want.Pix[want.PixOffset(x, y+row):], img.Pix[row*img.Stride:(row+1)*img.Stride])
	}
}

// read holds what the device reads back of region x, y, w, h of s in tex to want.
func (c channelCheck) read(what string, tex *gpu.Texture, s subresource, x, y, w, h int, want *image.RGBA) {
	c.t.Helper()
	var got []byte
	var err error
	done := false
	c.dev.ReadTexture(tex, gpu.TextureRegion{MipLevel: s.mip, ArrayLayer: s.layer, Z: s.z, X: uint32(x), Y: uint32(y), Width: uint32(w), Height: uint32(h)}, func(rgba []byte, e error) {
		got, err, done = append([]byte(nil), rgba...), e, true
	})
	c.r.WaitIdle()
	c.check(what, err)
	if !done {
		c.t.Fatalf("%s: %s was not read back", c.dev.Adapter().API, what)
	}
	part := image.NewRGBA(image.Rect(0, 0, w, h))
	for row := range h {
		copy(part.Pix[row*part.Stride:(row+1)*part.Stride], want.Pix[want.PixOffset(x, y+row):])
	}
	if len(got) != len(part.Pix) {
		c.t.Fatalf("%s: read %d bytes, want %d", what, len(got), len(part.Pix))
	}
	for i := range got {
		if d := int(got[i]) - int(part.Pix[i]); d < -1 || d > 1 {
			c.t.Errorf("%s: pixel (%d, %d) = %v, want %v", what, i/4%w, i/4/w, got[i/4*4:i/4*4+4], part.Pix[i/4*4:i/4*4+4])
			return
		}
	}
}

func (c channelCheck) level(name string, s subresource) {
	c.t.Run(name, func(t *testing.T) {
		c.t = t
		tex := c.texture(c.desc)
		want := image.NewRGBA(image.Rect(0, 0, s.w, s.h))
		whole := func(what string, tex *gpu.Texture) { t.Helper(); c.read(what, tex, s, 0, 0, s.w, s.h, want) }
		write := func(img *image.RGBA, x, y, pitch int) {
			put(want, img, x, y)
			c.dev.WriteTextureRegion(gpu.TextureWrite{
				Texture: tex, MipLevel: s.mip, ArrayLayer: s.layer, OriginZ: s.z, OriginX: uint32(x), OriginY: uint32(y),
				Width: uint32(img.Rect.Dx()), Height: uint32(img.Rect.Dy()),
			}, c.stored(img, pitch), gpu.DataLayout{BytesPerRow: uint32(pitch), RowsPerImage: uint32(img.Rect.Dy())})
		}

		write(channelPixels(s.w, s.h, 0), 0, 0, s.w*4)
		whole("written", tex)
		c.read("read in part", tex, s, 2, 1, 5, 3, want)
		write(channelPixels(3, 2, 5), 4, 3, 5*4)
		whole("written in part", tex)

		img := channelPixels(4, 2, 10)
		buf, err := c.dev.CreateBuffer(nil, gpu.BufferDesc{Usage: gpu.UsageCopySrc | gpu.UsageCopyDst, Data: append(make([]byte, rowPitch), c.stored(img, rowPitch)...)})
		c.check("CreateBuffer", err)
		defer buf.Close()
		at := func(tex *gpu.Texture, x, y int) gpu.TextureCopy {
			return gpu.TextureCopy{Texture: tex, MipLevel: s.mip, ArrayLayer: s.layer, OriginZ: s.z, OriginX: uint32(x), OriginY: uint32(y)}
		}
		enc := c.dev.BeginEncoder()
		enc.CopyBufferToTexture(gpu.BufferCopy{Buffer: buf, Layout: gpu.DataLayout{Offset: rowPitch, BytesPerRow: rowPitch, RowsPerImage: 2}}, at(tex, 1, 2), 4, 2, 1)
		c.dev.Submit(enc.Finish())
		put(want, img, 1, 2)
		whole("copied from a buffer", tex)

		if s.z == 0 {
			img := channelPixels(3, 3, 15)
			c.dev.WriteTextureRGBA(tex, s.mip, s.layer, img)
			put(want, img, 0, 0)
			whole("written as RGBA", tex)
		}

		other := c.texture(c.desc)
		enc = c.dev.BeginEncoder()
		enc.CopyTextureToTexture(at(tex, 0, 0), at(other, 0, 0), uint32(s.w), uint32(s.h), 1)
		c.dev.Submit(enc.Finish())
		whole("copied from a texture", other)

		if c.desc.Dimension == gpu.Dim2D && s.mip == 0 {
			c.shown(tex, s, want)
		}
		if c.dev.SupportsRenderPasses() && c.desc.Dimension != gpu.Dim3D {
			enc = c.dev.BeginEncoder()
			enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{
				Texture: tex, MipLevel: s.mip, ArrayLayer: s.layer, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: core.RGB(0xff0000),
			}}}).End()
			c.dev.Submit(enc.Finish())
			for i := range s.w * s.h {
				copy(want.Pix[i*4:], []byte{255, 0, 0, 255})
			}
			whole("cleared", tex)
		}
	})
}

// shown holds what a shader loads from tex to want, through a render pass or, on a device that only computes, a compute pass.
func (c channelCheck) shown(tex *gpu.Texture, s subresource, want *image.RGBA) {
	c.t.Helper()
	srgb := c.desc.Format.IsSRGB()
	loaded := image.NewRGBA(want.Rect)
	for i, v := range want.Pix {
		if srgb && i%4 != 3 {
			v = byte(math.Round(colorspace.Linearize(float64(v)/255) * 255))
		}
		loaded.Pix[i] = v
	}
	desc := gpu.TextureDesc{Width: uint32(s.w), Height: uint32(s.h), Format: gpu.FormatRGBA8Unorm, Usage: gpu.TextureCopySrc}
	enc := c.dev.BeginEncoder()
	var out *gpu.Texture
	if c.dev.SupportsRenderPasses() {
		desc.Usage |= gpu.TextureRenderAttachment
		out = c.texture(desc)
		layout, err := c.dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture}})
		c.check("CreateBindGroupLayout", err)
		mod := gpu.MustCompileWGSL(orientationWGSL)
		pipe, err := c.dev.CreatePipeline(nil, gpu.PipelineDesc{
			Vertex:   gpu.ShaderStage{Module: mod, EntryPoint: "full"},
			Fragment: gpu.ShaderStage{Module: mod, EntryPoint: "loaded"},
			Layouts:  []*gpu.BindGroupLayout{layout},
			Targets:  []gpu.ColorTargetState{{Format: gpu.FormatRGBA8Unorm}},
		})
		c.check("CreatePipeline", err)
		group, err := c.dev.CreateBindGroup(nil, layout, []gpu.BindGroupEntry{{Binding: 0, Texture: tex}})
		c.check("CreateBindGroup", err)
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: out, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore}}})
		pass.SetPipeline(pipe)
		pass.SetBindGroup(0, group)
		pass.Draw(3, 0)
		pass.End()
	} else {
		desc.Usage |= gpu.TextureStorageBinding
		out = c.texture(desc)
		layout, err := c.dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
			{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingTexture},
			{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingStorageTexture},
		})
		c.check("CreateBindGroupLayout", err)
		pipe, err := c.dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
			Compute: gpu.ShaderStage{Module: gpu.MustCompileWGSL(orientationComputeWGSL), EntryPoint: "copy"},
			Layouts: []*gpu.BindGroupLayout{layout},
		})
		c.check("CreateComputePipeline", err)
		group, err := c.dev.CreateBindGroup(nil, layout, []gpu.BindGroupEntry{{Binding: 0, Texture: tex}, {Binding: 1, Texture: out}})
		c.check("CreateBindGroup", err)
		pass := enc.BeginComputePass()
		pass.SetPipeline(pipe)
		pass.SetBindGroup(0, group)
		c.check("Dispatch", pass.Dispatch(uint32(s.w), uint32(s.h), 1))
		pass.End()
	}
	c.dev.Submit(enc.Finish())
	c.read("read by a shader", out, subresource{w: s.w, h: s.h}, 0, 0, s.w, s.h, loaded)
}
