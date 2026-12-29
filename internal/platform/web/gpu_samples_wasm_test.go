//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

var fourSamples = driver.GPUViewConfig{SampleCount: 4, DepthFormat: driver.GPUFormatDepth24Plus}

func surfaceSamplesShader(t *testing.T) driver.GPUShaderStage {
	t.Helper()
	prog, err := wgsl.CompilePipeline(testhost.GPUSurfaceSamplesWGSL)
	if err != nil {
		t.Fatal(err)
	}
	return driver.GPUShaderStage{IR: prog.IR}
}

// refuseSamples makes the browser refuse multisampled renderbuffers while the returned function was last called with true, as it does without memory for them.
func refuseSamples(t *testing.T) func(bool) {
	t.Helper()
	hook := js.Global().Call("eval", `(() => {
		const proto = WebGL2RenderingContext.prototype, make = proto.renderbufferStorageMultisample;
		const hook = { refuse: false, restore() { proto.renderbufferStorageMultisample = make; } };
		proto.renderbufferStorageMultisample = function(target, samples, ...rest) {
			// More samples than any browser has: an error, and no storage.
			return make.call(this, target, hook.refuse ? 1 << 20 : samples, ...rest);
		};
		return hook;
	})()`)
	t.Cleanup(func() { hook.Call("restore") })
	return func(refuse bool) { hook.Set("refuse", refuse) }
}

// drawSamples draws the test's frame and checks that the view shows samples samples.
func (g *testGPU) drawSamples(t *testing.T, samples int) {
	t.Helper()
	g.submit(testhost.SurfaceSamplesFrame(g.ready.Generation))
	if err := testhost.CheckSurfaceSamples(g.next(t, driver.GPUEventReadback).Pixels, g.v.gpu.ctrl.Width, samples); err != nil {
		t.Error(err)
	}
}

// TestWebGL2ReportsTheSamplesItGot checks that the ready event names the samples a view of 4 draws with, and that a view the browser refuses them draws right with 1, depth buffer included (#6722).
func TestWebGL2ReportsTheSamplesItGot(t *testing.T) {
	shader := surfaceSamplesShader(t)
	refuse := refuseSamples(t)
	for _, tc := range []struct {
		name   string
		refuse bool
		want   int
	}{{"given", false, 4}, {"refused", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			refuse(tc.refuse)
			defer refuse(false)
			g, err := openTestGPU(newTestGPUSurface(), 2, webgl.BackendWebGL2, fourSamples, 32, 24)
			if err != nil {
				t.Skip(err)
			}
			defer g.close()
			if g.ready.SurfaceSamples != tc.want {
				t.Fatalf("the view is ready with %d samples, want %d", g.ready.SurfaceSamples, tc.want)
			}
			g.submit(driver.GPUFrame{Ops: []driver.GPUResourceOp{testhost.SurfaceSamplesPipeline(shader, g.ready.SurfaceFormat, tc.want)}})
			g.drawSamples(t, tc.want)
			// The app keeps the count it was told when the browser has room again at another size.
			refuse(false)
			g.v.size = driver.Size{Width: 40, Height: 28}
			g.v.gpu.syncSize(true)
			g.next(t, driver.GPUEventResize)
			g.drawSamples(t, tc.want)
		})
	}
}

// TestWebGL2LosesItsSamplesAtANewSize checks that a view of 4 samples the browser refuses at a new size says so once and draws with the same pipelines, single sampled, until a size it can have (#6722).
func TestWebGL2LosesItsSamplesAtANewSize(t *testing.T) {
	refuse := refuseSamples(t)
	g, err := openTestGPU(newTestGPUSurface(), 2, webgl.BackendWebGL2, fourSamples, 32, 24)
	if err != nil {
		t.Skip(err)
	}
	defer g.close()
	g.submit(driver.GPUFrame{Ops: []driver.GPUResourceOp{testhost.SurfaceSamplesPipeline(surfaceSamplesShader(t), g.ready.SurfaceFormat, 4)}})
	g.drawSamples(t, 4)
	resize := func(w, h int) {
		g.v.size = driver.Size{Width: driver.Points(w), Height: driver.Points(h)}
		g.v.gpu.syncSize(true)
		g.next(t, driver.GPUEventResize)
	}
	refuse(true)
	resize(40, 28)
	g.submit(testhost.SurfaceSamplesFrame(g.ready.Generation))
	lost := <-g.events
	if lost.Kind != driver.GPUEventError || lost.ErrorCode != driver.GPUErrorOutOfMemory || lost.Message != driver.GPUSamplesLost(40, 28) {
		t.Fatalf("event %+v, want the loss of the samples", lost)
	}
	if err := testhost.CheckSurfaceSamples(g.next(t, driver.GPUEventReadback).Pixels, 40, 1); err != nil {
		t.Error(err)
	}
	// next and drawSamples fail on another error.
	g.drawSamples(t, 1)
	resize(44, 28)
	g.drawSamples(t, 1)
	refuse(false)
	g.drawSamples(t, 1)
	resize(48, 28)
	g.drawSamples(t, 4)
}

// TestWebGL2DrawsSamplesIntoATarget draws as a mini game's screen does, into a framebuffer of a context the backend shares (#6722).
func TestWebGL2DrawsSamplesIntoATarget(t *testing.T) {
	shader := surfaceSamplesShader(t)
	refuse := refuseSamples(t)
	const width, height = 32, 24
	for _, tc := range []struct {
		name   string
		refuse bool
		want   int
	}{{"given", false, 4}, {"refused", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			refuse(tc.refuse)
			defer refuse(false)
			canvas := js.Global().Get("document").Call("createElement", "canvas")
			gl := canvas.Call("getContext", "webgl2")
			if !gl.Truthy() {
				t.Skip("the browser has no WebGL 2")
			}
			defer gl.Call("getExtension", "WEBGL_lose_context").Call("loseContext")
			target := js.Global().Call("eval", `((gl, w, h) => {
				const fbo = gl.createFramebuffer(), tex = gl.createTexture(), depth = gl.createRenderbuffer();
				gl.bindTexture(gl.TEXTURE_2D, tex);
				gl.texStorage2D(gl.TEXTURE_2D, 1, gl.RGBA8, w, h);
				gl.bindRenderbuffer(gl.RENDERBUFFER, depth);
				gl.renderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, w, h);
				gl.bindFramebuffer(gl.FRAMEBUFFER, fbo);
				gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, tex, 0);
				gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, depth);
				gl.bindFramebuffer(gl.FRAMEBUFFER, null);
				return fbo;
			})`).Invoke(gl, width, height)
			ctrl := webgl.NewController(1)
			ctrl.Configure(fourSamples)
			ctrl.Resize(width, height, 1)
			var events []*driver.GPUEvent
			b := webgl.New(gl, ctrl, func(ev *driver.GPUEvent) { events = append(events, ev) }, webgl.Options{Target: target, Shared: true})
			defer b.Destroy()
			ready := b.MarkReady()
			if ready.SurfaceSamples != tc.want {
				t.Fatalf("the view is ready with %d samples, want %d", ready.SurfaceSamples, tc.want)
			}
			b.Submit(driver.GPUFrame{Ops: []driver.GPUResourceOp{testhost.SurfaceSamplesPipeline(shader, ready.SurfaceFormat, tc.want)}})
			b.Submit(testhost.SurfaceSamplesFrame(ready.Generation))
			if len(events) != 1 || events[0].Kind != driver.GPUEventReadback {
				t.Fatalf("%d events, want the readback alone: %+v", len(events), events)
			}
			if err := testhost.CheckSurfaceSamples(events[0].Pixels, width, tc.want); err != nil {
				t.Error(err)
			}
			if code := gl.Call("getError").Int(); code != 0 {
				t.Errorf("WebGL error %#x", code)
			}
		})
	}
}

func newTestGPUSurface() *surface {
	s := &surface{doc: js.Global().Get("document")}
	s.env.PixelRatio = 1
	return s
}
