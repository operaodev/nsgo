package android

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const samplesWGSL = `
@vertex
fn vs_main(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
	let up = f32(i & 1u);
	let away = f32(i >> 1u);
	return vec4<f32>(mix(2.4 * up - 1.1, -9.0, away), mix(6.0 * up - 3.0, 0.0, away), 0.5, 1.0);
}

@fragment
fn fs_main() -> @location(0) vec4<f32> {
	return vec4<f32>(1.0, 0.0, 0.0, 1.0);
}
`

// TestGpuViewSamplesOverTheWindow draws red over the left part of transparent views of 4 samples above a white window, and checks that the edge mixes the two rather than show the black of transparent pixels (#5285). The second view's passes bring a depth texture of 1 sample, which OpenGL ES cannot attach beside the view's 4: it draws all the same, without mixing.
func TestGpuViewSamplesOverTheWindow(t *testing.T) {
	if nsgotest.Target() != "android" {
		t.Skip("requires Android's GpuView")
	}
	mod := gpu.MustCompileWGSL(samplesWGSL)
	samples := make(chan int, 16)
	view := func(cx *core.Scope, id string, depthTexture bool) core.Node {
		var device *gpu.Device
		var pipe *gpu.Pipeline
		var depth *gpu.Texture
		return gpu.View(cx, gpu.ViewProps{
			TestID:      id,
			SampleCount: 4,
			Style:       core.Style{Width: core.Pt(100), Height: core.Pt(100)},
			OnError:     func(err gpu.Error) { t.Errorf("%s: %v", id, err) },
			OnReady: func(dev *gpu.Device) {
				samples <- dev.SurfaceSampleCount()
				device = dev
				var err error
				if pipe, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
					Vertex:      gpu.ShaderStage{Module: mod, EntryPoint: "vs_main"},
					Fragment:    gpu.ShaderStage{Module: mod, EntryPoint: "fs_main"},
					Targets:     []gpu.ColorTargetState{{Format: dev.SurfaceFormat()}},
					SampleCount: dev.SurfaceSampleCount(),
				}); err != nil {
					t.Error(err)
				}
			},
			OnFrame: func(f *gpu.Frame) {
				for _, load := range []gpu.LoadOp{gpu.LoadClear, gpu.LoadLoad} {
					desc := gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{LoadOp: load, ClearColor: core.RGBA(0, 0)}}}
					if depthTexture {
						if depth == nil {
							w, h := f.Size()
							var err error
							if depth, err = device.CreateTexture(cx, gpu.TextureDesc{Width: uint32(w), Height: uint32(h), Format: gpu.FormatDepth24Plus, Usage: gpu.TextureRenderAttachment}); err != nil {
								t.Error(err)
								return
							}
						}
						desc.DepthStencil = &gpu.DepthStencilAttachment{Texture: depth, ClearDepth: 1}
					}
					pass := f.BeginRenderPass(desc)
					if load == gpu.LoadClear {
						pass.SetPipeline(pipe)
						pass.Draw(3, 0)
					}
					pass.End()
				}
				f.Submit()
			},
		})
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, Background: core.RGB(0xffffff)}, Children: []core.Node{
			view(cx, "view", false), view(cx, "texture", true),
		}}
	}, nsgotest.Size(300, 200), nsgotest.Measure())
	app.WaitUntil(20*time.Second, func() bool { return len(samples) >= 2 })
	if n := <-samples; n != 4 {
		t.Skipf("this device presents %d samples", n)
	}
	for id, mixes := range map[string]bool{"view": true, "texture": false} {
		var wrong string
		for deadline := time.Now().Add(20 * time.Second); ; {
			img, err := app.GPUReadPixels("id:" + id)
			if err != nil {
				t.Fatal(err)
			}
			if wrong = checkRedOverWhite(img, mixes); wrong == "" || time.Now().After(deadline) {
				break
			}
			app.Advance(50 * time.Millisecond)
		}
		if wrong != "" {
			app.Screenshot("gpu-view-samples-" + id)
			t.Errorf("%s: %s", id, wrong)
		}
	}
}

// checkRedOverWhite says what is wrong with img, red on the left, more so on top, and white on the right, with pixels between the two if mixes is set.
func checkRedOverWhite(img *image.RGBA, mixes bool) string {
	s := img.Bounds().Size()
	mixed := 0
	for y := 1; y < s.Y-1; y++ {
		for x := 1; x < s.X-1; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 240 || max(c.G, c.B)-min(c.G, c.B) > 8 {
				return fmt.Sprintf("pixel (%d, %d) of %v is %v, not red, white or a mix of them", x, y, s, c)
			}
			if c.G > 16 && c.G < 240 {
				mixed++
			}
		}
	}
	for _, p := range []struct {
		x, y float64
		red  bool
	}{{0.1, 0.9, true}, {0.6, 0.05, true}, {0.6, 0.95, false}, {0.9, 0.1, false}} {
		if c := img.RGBAAt(int(p.x*float64(s.X)), int(p.y*float64(s.Y))); (c.G < 128) != p.red {
			return fmt.Sprintf("pixel at (%g, %g) of the view is %v, want red %t", p.x, p.y, c, p.red)
		}
	}
	if (mixed > s.Y/3) != mixes {
		return fmt.Sprintf("%d mixed pixels in %d rows, want some %t", mixed, s.Y, mixes)
	}
	return ""
}
