package gpupixels_test

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const swapchainWGSL = `
// A triangle over the side of the view where x has far's sign, up to the line through (-1.1, -3) and (1.3, 3).
fn side(i: u32, far: f32) -> vec4<f32> {
	let up = f32(i & 1u);
	let away = f32(i >> 1u);
	return vec4<f32>(mix(2.4 * up - 1.1, far, away), mix(6.0 * up - 3.0, 0.0, away), 0.5, 1.0);
}

@vertex
fn vs_left(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
	return side(i, -9.0);
}

@vertex
fn vs_right(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
	return side(i, 9.0);
}

@fragment
fn fs_red() -> @location(0) vec4<f32> {
	return vec4<f32>(1.0, 0.0, 0.0, 1.0);
}

@fragment
fn fs_blue() -> @location(0) vec4<f32> {
	return vec4<f32>(0.0, 0.0, 1.0, 1.0);
}
`

// TestViewSwapchainSamples checks that a view presents the sample count Device.SurfaceSampleCount reports (#5285), in views of 1 and of 4 samples that show together. Two passes of a frame draw red left and blue right of one slanted edge, the second over what the first drew: with 4 samples the edge's pixels mix the two and nothing of the black below shows, and with 1 every pixel is one of them. The passes draw with the view's own depth buffer, with a depth texture of the app's, or one with each, and the views then change their size.
func TestViewSwapchainSamples(t *testing.T) {
	const width = 60
	mod := gpu.MustCompileWGSL(swapchainWGSL)
	var views []*swapchainView
	for _, samples := range []int{1, 4} {
		for _, textures := range [][2]bool{{false, false}, {true, true}, {false, true}, {true, false}} {
			views = append(views, &swapchainView{id: fmt.Sprintf("%dx-%t-%t", samples, textures[0], textures[1]), samples: samples, textures: textures})
		}
	}
	var supported bool
	var height *core.Signal[core.Points]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		supported = cx.Env().SupportsGPU()
		height = core.NewSignal(cx, core.Points(60))
		var nodes []core.Node
		for _, v := range views {
			nodes = append(nodes, v.node(t, cx, mod, func() core.Style {
				return core.Style{Width: core.Pt(width), Height: core.Pt(height.Get())}
			}))
		}
		return core.View{Style: core.Style{FlexGrow: 1, Background: core.RGB(0x000000)}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row}, Children: nodes[:4]}, // 1 sample
			core.View{Style: core.Style{Direction: core.Row}, Children: nodes[4:]}, // 4 samples
		}}
	}, nsgotest.Size(300, 200), nsgotest.Measure())
	if !supported {
		t.Skip("no GPU device here")
	}
	for _, h := range []int{60, 40} {
		app.Post(func() { height.Set(core.Points(h)) })
		wrong := map[string]string{}
		for deadline := time.Now().Add(20 * time.Second); ; {
			app.Advance(50 * time.Millisecond)
			clear(wrong)
			for _, v := range views {
				img, err := app.GPUReadPixels("id:" + v.id)
				if err != nil {
					t.Fatal(err)
				}
				if s := v.check(img, float64(h)/width); s != "" {
					wrong[v.id] = s
				}
			}
			if len(wrong) == 0 || time.Now().After(deadline) {
				break
			}
		}
		if len(wrong) > 0 {
			app.Screenshot("gpu-view-swapchain-samples")
			for _, v := range views {
				if s := wrong[v.id]; s != "" {
					t.Errorf("%s, %d points high: %s", v.id, h, s)
				}
			}
			return
		}
	}
}

// swapchainView is one of TestViewSwapchainSamples' views.
type swapchainView struct {
	id       string
	samples  int     // what it asks for
	textures [2]bool // which passes bring a depth texture

	mu       sync.Mutex
	reported int
	msaa4x   bool
	err      error
	read     *image.RGBA // the latest ReadSurface
}

func (v *swapchainView) fail(err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.err == nil {
		v.err = err
	}
}

func (v *swapchainView) node(t *testing.T, cx *core.Scope, mod *gpu.ShaderModule, style func() core.Style) core.Node {
	const depthFormat = gpu.FormatDepth24Plus
	var device *gpu.Device
	var pipes [2]*gpu.Pipeline
	var depth *gpu.Texture
	var depthW, depthH int
	return gpu.View(cx, gpu.ViewProps{
		TestID:      v.id,
		SampleCount: v.samples,
		DepthFormat: depthFormat,
		StyleFunc:   style,
		OnError:     func(err gpu.Error) { v.fail(err) },
		OnReady: func(dev *gpu.Device) {
			t.Logf("%s: %d samples on %+v", v.id, dev.SurfaceSampleCount(), dev.Capabilities().Adapter)
			device, depth = dev, nil
			v.mu.Lock()
			v.reported, v.msaa4x = dev.SurfaceSampleCount(), dev.Features().MSAA4x
			v.mu.Unlock()
			for i, entries := range [][2]string{{"vs_left", "fs_red"}, {"vs_right", "fs_blue"}} {
				var err error
				if pipes[i], err = dev.CreatePipeline(cx, gpu.PipelineDesc{
					Vertex:       gpu.ShaderStage{Module: mod, EntryPoint: entries[0]},
					Fragment:     gpu.ShaderStage{Module: mod, EntryPoint: entries[1]},
					DepthStencil: &gpu.DepthStencilState{Format: depthFormat, DepthWrite: true, DepthCompare: gpu.CompareLess},
					Targets:      []gpu.ColorTargetState{{Format: dev.SurfaceFormat()}},
					SampleCount:  dev.SurfaceSampleCount(),
				}); err != nil {
					v.fail(err)
				}
			}
		},
		OnFrame: func(f *gpu.Frame) {
			w, h := f.Size()
			if v.textures != [2]bool{} && (depth == nil || depthW != w || depthH != h) {
				if depth != nil {
					_ = depth.Close()
				}
				var err error
				if depth, err = device.CreateTexture(cx, gpu.TextureDesc{Width: uint32(w), Height: uint32(h), SampleCount: device.SurfaceSampleCount(), Format: depthFormat, Usage: gpu.TextureRenderAttachment}); err != nil {
					v.fail(err)
					return
				}
				depthW, depthH = w, h
			}
			for i, pipe := range pipes {
				ds := &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, StencilLoadOp: gpu.LoadClear, ClearDepth: 1}
				if v.textures[i] {
					ds.Texture = depth
				}
				color := gpu.ColorAttachment{LoadOp: gpu.LoadClear, ClearColor: core.RGB(0x000000)}
				if i > 0 {
					color.LoadOp = gpu.LoadLoad
				}
				pass := f.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{color}, DepthStencil: ds})
				pass.SetPipeline(pipe)
				pass.Draw(3, 0)
				pass.End()
			}
			f.Submit()
			device.ReadSurface(func(rgba []byte, err error) {
				if err != nil {
					v.fail(err)
				} else if len(rgba) == w*h*4 { // else the view changed its size meanwhile
					v.mu.Lock()
					defer v.mu.Unlock()
					v.read = &image.RGBA{Pix: rgba, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
				}
			})
		},
	})
}

// check says what is wrong with what the view shows, img, or reads back, when it is ratio times as high as wide.
func (v *swapchainView) check(img *image.RGBA, ratio float64) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	want := 1
	if v.samples == 4 && v.msaa4x {
		want = 4
	}
	switch {
	case v.err != nil:
		return v.err.Error()
	case v.read == nil:
		return "no frame was drawn"
	case v.reported != want:
		return fmt.Sprintf("SurfaceSampleCount() = %d, want %d", v.reported, want)
	}
	for name, img := range map[string]*image.RGBA{"shows": img, "reads back": v.read} {
		if s := img.Bounds().Size(); math.Abs(float64(s.Y)-ratio*float64(s.X)) > 2 {
			return fmt.Sprintf("%s %v pixels, not %g times as high as wide", name, s, ratio)
		}
		if s := checkSwapchainEdge(img, v.reported); s != "" {
			return name + " " + s
		}
	}
	return ""
}

// checkSwapchainEdge says what is wrong with img, which vs_left and vs_right drew with samples samples a pixel.
func checkSwapchainEdge(img *image.RGBA, samples int) string {
	s := img.Bounds().Size()
	mixed := 0
	for y := 1; y < s.Y-1; y++ {
		for x := 1; x < s.X-1; x++ {
			c := img.RGBAAt(x, y)
			if sum := int(c.R) + int(c.B); sum < 255-24 || sum > 255+24 || c.G > 16 {
				return fmt.Sprintf("pixel (%d, %d) of %v is %v, not red, blue or a mix of them", x, y, s, c)
			}
			if c.R > 24 && c.B > 24 {
				mixed++
			}
			// The edge crosses the view's middle row at x 0.1 of clip space, and leans right going up.
			edge := (0.1 + 0.4*(1-2*(float64(y)+0.5)/float64(s.Y)) + 1) / 2 * float64(s.X)
			want := color.RGBA{R: 255, A: 255}
			if float64(x) > edge+2 {
				want = color.RGBA{B: 255, A: 255}
			} else if float64(x) > edge-3 {
				continue
			}
			if !near(c, want) {
				return fmt.Sprintf("pixel (%d, %d) of %v is %v, want %v", x, y, s, c, want)
			}
		}
	}
	if samples == 1 && mixed > 0 {
		return fmt.Sprintf("%d of %d rows' edge pixels are mixed with 1 sample", mixed, s.Y)
	}
	if samples > 1 && mixed < s.Y/3 {
		return fmt.Sprintf("the edge is aliased: %d mixed pixels in %d rows with %d samples", mixed, s.Y, samples)
	}
	return ""
}
