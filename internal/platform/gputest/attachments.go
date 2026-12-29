package gputest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// attachmentSize is the width and height of the textures CheckAttachments draws to, square as a cube's faces must be.
const attachmentSize = 8

// CheckAttachments holds r to drawing into one mip level and layer of textures with several of them, as a color attachment, as a resolve target and as a depth attachment (#5323). The software device draws the reference.
func CheckAttachments(t *testing.T, r Renderer) {
	sr := gpu.NewSoftwareRenderer(Width, Height, gpu.FormatUndefined)
	defer sr.Close()
	type shape struct {
		name string
		desc gpu.TextureDesc
	}
	shapes := []shape{
		{"levels", gpu.TextureDesc{MipLevels: 3}},
		{"layers", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3}},
		{"layers with levels", gpu.TextureDesc{Dimension: gpu.Dim2DArray, Layers: 3, MipLevels: 3}},
		{"cube", gpu.TextureDesc{Dimension: gpu.DimCube}},
		{"cube with levels", gpu.TextureDesc{Dimension: gpu.DimCube, MipLevels: 3}},
	}
	volumes := []shape{{"volume", gpu.TextureDesc{Dimension: gpu.Dim3D, Depth: 4}}, {"volume with levels", gpu.TextureDesc{Dimension: gpu.Dim3D, Depth: 4, MipLevels: 3}}}
	features := r.Device().Capabilities().Features
	for _, use := range []struct {
		name string
		draw func(*testing.T, Renderer, gpu.TextureDesc) []picture
		skip bool
	}{
		{"color", drawnLevels, false},
		{"resolve", resolvedLevel, !features.MSAA4x},
		{"depth", depthTested, false},
	} {
		in := shapes
		if use.name == "color" && features.Texture3D {
			in = slices.Concat(shapes, volumes)
		}
		for _, shape := range in {
			t.Run(use.name+"/"+shape.name, func(t *testing.T) {
				if use.skip {
					t.Skip("the device has no MSAA")
				}
				desc := shape.desc
				desc.Width, desc.Height = attachmentSize, attachmentSize
				want, got := use.draw(t, sr, desc), use.draw(t, r, desc)
				if use.name == "resolve" && desc.Dimension == gpu.DimCube && onSwiftShader(r) {
					t.Skip("drawn without an error, but SwiftShader resolves into a cube face with the wrong row pitch")
				}
				for i, w := range want {
					t.Run(w.name, func(t *testing.T) { compare(t, got[i], w) })
				}
			})
		}
	}
}

// onSwiftShader reports whether Chromium's software rasterizer runs r, which WebGPU and WebGL 2 name in different places.
func onSwiftShader(r Renderer) bool {
	a := r.Device().Adapter()
	return strings.Contains(strings.ToLower(a.Architecture+a.Description), "swiftshader")
}

// drawnLevels clears every level of every layer to a color of its own, draws over the first level of the first and last layers, and reads them all.
func drawnLevels(t *testing.T, r Renderer, desc gpu.TextureDesc) []picture {
	s := newAttachmentScene(t, r)
	tex := s.texture(desc, gpu.FormatRGBA8Unorm)
	for mip := range max(desc.MipLevels, 1) {
		for layer := range s.layers(desc, mip) {
			s.pass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{
				Texture: tex, MipLevel: mip, ArrayLayer: layer, ClearColor: core.RGB(0x102030 * (1 + layer) / (1 + mip)),
			}}}, nil)
		}
	}
	paint := s.pipeline("full", "paint", 1, nil)
	for _, layer := range []uint32{0, s.layers(desc, 0) - 1} {
		s.pass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: tex, ArrayLayer: layer, LoadOp: gpu.LoadLoad}}}, paint)
	}
	return s.readAll(tex, desc)
}

// resolvedLevel resolves a multisampled drawing into a texture, whose first level and layer it reaches alone.
func resolvedLevel(t *testing.T, r Renderer, desc gpu.TextureDesc) []picture {
	s := newAttachmentScene(t, r)
	tex := s.texture(desc, gpu.FormatRGBA8Unorm)
	for mip := range max(desc.MipLevels, 1) {
		for layer := range s.layers(desc, mip) {
			s.pass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: tex, MipLevel: mip, ArrayLayer: layer, ClearColor: core.RGB(0x405060)}}}, nil)
		}
	}
	msaa, err := s.dev.CreateTexture(nil, gpu.TextureDesc{
		Width: attachmentSize, Height: attachmentSize, SampleCount: 4, Format: gpu.FormatRGBA8Unorm, Usage: gpu.TextureRenderAttachment,
	})
	s.check(err)
	s.pass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: msaa, ResolveTarget: tex}}}, s.pipeline("full", "side", 4, nil))
	return s.readAll(tex, desc)
}

// depthTested fills the first level and layer of a depth texture with a depth pass, then draws with it as the depth buffer of a color pass that loads it.
func depthTested(t *testing.T, r Renderer, desc gpu.TextureDesc) []picture {
	s := newAttachmentScene(t, r)
	depth := s.texture(desc, gpu.FormatDepth32Float)
	out := s.texture(gpu.TextureDesc{Width: attachmentSize, Height: attachmentSize}, gpu.FormatRGBA8Unorm)
	write := s.pipeline("corner", "", 1, &gpu.DepthStencilState{Format: gpu.FormatDepth32Float, DepthWrite: true, DepthCompare: gpu.CompareAlways})
	s.passOf(gpu.RenderPassDesc{DepthStencil: &gpu.DepthStencilAttachment{Texture: depth}}, write, 6)
	test := s.pipeline("full", "paint", 1, &gpu.DepthStencilState{Format: gpu.FormatDepth32Float, DepthCompare: gpu.CompareGreater})
	s.pass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{Texture: out, ClearColor: core.RGB(0x405060)}},
		DepthStencil:     &gpu.DepthStencilAttachment{Texture: depth, DepthLoadOp: gpu.LoadLoad},
	}, test)
	return s.readAll(out, gpu.TextureDesc{})
}

// attachmentScene draws one texture's passes on a device, failing its test on any error.
type attachmentScene struct {
	t   *testing.T
	r   Renderer
	dev *gpu.Device
	mod *gpu.ShaderModule
	enc *gpu.Encoder
}

func newAttachmentScene(t *testing.T, r Renderer) *attachmentScene {
	dev := r.Device()
	return &attachmentScene{t: t, r: r, dev: dev, mod: gpu.MustCompileWGSL(orientationWGSL), enc: dev.BeginEncoder()}
}

func (s *attachmentScene) check(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", s.dev.Adapter().API, err)
	}
}

// layers counts the layers, faces or slices of desc's level mip, which an attachment's ArrayLayer picks from.
func (s *attachmentScene) layers(desc gpu.TextureDesc, mip uint32) uint32 {
	switch desc.Dimension {
	case gpu.DimCube:
		return 6
	case gpu.Dim3D:
		return max(desc.Depth>>mip, 1)
	}
	return max(desc.Layers, 1)
}

func (s *attachmentScene) texture(desc gpu.TextureDesc, format gpu.TextureFormat) *gpu.Texture {
	s.t.Helper()
	desc.Format, desc.Usage = format, gpu.TextureRenderAttachment|gpu.TextureSampled
	if !format.IsDepth() {
		desc.Usage |= gpu.TextureCopySrc
	}
	tex, err := s.dev.CreateTexture(nil, desc)
	s.check(err)
	return tex
}

// pipeline draws with two of the orientation shader's entry points, a depth-only one without fs.
func (s *attachmentScene) pipeline(vs, fs string, samples int, depth *gpu.DepthStencilState) *gpu.Pipeline {
	s.t.Helper()
	desc := gpu.PipelineDesc{Vertex: gpu.ShaderStage{Module: s.mod, EntryPoint: vs}, SampleCount: samples, DepthStencil: depth}
	if fs != "" {
		desc.Fragment = gpu.ShaderStage{Module: s.mod, EntryPoint: fs}
		desc.Targets = []gpu.ColorTargetState{{Format: gpu.FormatRGBA8Unorm}}
	}
	p, err := s.dev.CreatePipeline(nil, desc)
	s.check(err)
	return p
}

// pass draws a triangle over the whole target with p, or only clears it without one.
func (s *attachmentScene) pass(desc gpu.RenderPassDesc, p *gpu.Pipeline) { s.passOf(desc, p, 3) }

func (s *attachmentScene) passOf(desc gpu.RenderPassDesc, p *gpu.Pipeline, vertices uint32) {
	pass := s.enc.BeginRenderPass(desc)
	if p != nil {
		pass.SetPipeline(p)
		pass.Draw(vertices, 0)
	}
	pass.End()
}

// readAll submits the passes and reads every level of every layer of tex, which desc made.
func (s *attachmentScene) readAll(tex *gpu.Texture, desc gpu.TextureDesc) []picture {
	s.t.Helper()
	s.dev.Submit(s.enc.Finish())
	var pictures []picture
	for mip := range max(desc.MipLevels, 1) {
		for layer := range s.layers(desc, mip) {
			pictures = append(pictures, picture{name: fmt.Sprintf("layer %d level %d", layer, mip), w: attachmentSize >> mip})
			i := len(pictures) - 1
			region := gpu.TextureRegion{MipLevel: mip, ArrayLayer: layer}
			if desc.Dimension == gpu.Dim3D {
				region.ArrayLayer, region.Z = 0, layer
			}
			s.dev.ReadTexture(tex, region, func(rgba []byte, err error) {
				s.check(err)
				pictures[i].pixels = append([]byte(nil), rgba...)
			})
		}
	}
	s.r.WaitIdle()
	s.check(s.r.LastError())
	return pictures
}
