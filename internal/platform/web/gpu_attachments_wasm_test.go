//go:build js && wasm

package web

import (
	"syscall/js"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
)

// TestWebDrawsToOneLevelAndLayer holds WebGPU and WebGL 2 to the software device in passes that draw to, resolve into or depth test with textures of several levels, layers and slices (#5323).
func TestWebDrawsToOneLevelAndLayer(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		gputest.CheckAttachments(t, newTestRenderer(t, backend))
	})
}

// TestWebGPUMakesEachAttachmentViewOnce draws two frames on a device that records its calls, which needs no WebGPU: each attachment has a view of one level and layer, and the second frame makes none (#5323).
func TestWebGPUMakesEachAttachmentViewOnce(t *testing.T) {
	calls := js.Global().Call("eval", `(() => {
		const calls = { views: 0, attachments: [] };
		const pass = { end() {} };
		calls.queue = { submit() {} };
		calls.device = {
			createTexture: () => ({ destroy() {}, createView(desc) { calls.views++; return desc; } }),
			createCommandEncoder: () => ({
				beginRenderPass(desc) {
					for (const c of desc.colorAttachments) {
						calls.attachments.push(c.view);
						if (c.resolveTarget) calls.attachments.push(c.resolveTarget);
					}
					if (desc.depthStencilAttachment) calls.attachments.push(desc.depthStencilAttachment.view);
					return pass;
				},
				finish() {},
			}),
		};
		return calls;
	})()`)
	b := &webgpuBackend{
		g: &gpuView{ctrl: &webgl.Controller{}}, device: calls.Get("device"), queue: calls.Get("queue"),
		textures: map[driver.GPUID]*webgpuTexture{},
	}
	texture := func(id driver.GPUID, desc driver.GPUTextureDesc) driver.GPUResourceOp {
		desc.Width, desc.Height, desc.Usage = 8, 8, driver.GPUTextureRenderAttachment
		return driver.GPUResourceOp{Kind: driver.GPUOpCreateTexture, ID: id, Texture: &desc}
	}
	b.submit(driver.GPUFrame{Ops: []driver.GPUResourceOp{
		texture(1, driver.GPUTextureDesc{Format: driver.GPUFormatRGBA8Unorm, MipLevels: 3}),
		texture(2, driver.GPUTextureDesc{Format: driver.GPUFormatRGBA8Unorm, SampleCount: 4}),
		texture(3, driver.GPUTextureDesc{Format: driver.GPUFormatDepth32Float, Dimension: driver.GPUDim2DArray, Layers: 2}),
	}})
	frame := driver.GPUFrame{Passes: []driver.GPUPass{
		{ColorAttachments: []driver.GPUColorAttachment{{Texture: 1}}, DepthStencil: &driver.GPUDepthStencilAttachment{Texture: 3}},
		{ColorAttachments: []driver.GPUColorAttachment{{Texture: 1, MipLevel: 2}}},
		{ColorAttachments: []driver.GPUColorAttachment{{Texture: 2, ResolveTarget: 1}}},
	}}
	b.submit(frame)
	attachments, views := calls.Get("attachments"), calls.Get("views").Int()
	if attachments.Length() != 5 {
		t.Fatalf("%d attachments, want 5", attachments.Length())
	}
	for i := range attachments.Length() {
		// The multisampled texture has one level and layer, so its default view will do.
		if v := attachments.Index(i); i != 3 && (v.Get("dimension").String() != "2d" || !v.Get("mipLevelCount").Equal(js.ValueOf(1)) || !v.Get("arrayLayerCount").Equal(js.ValueOf(1))) {
			t.Errorf("attachment %d's view: %s", i, js.Global().Get("JSON").Call("stringify", v).String())
		}
	}
	b.submit(frame)
	if n := calls.Get("views").Int(); n != views {
		t.Errorf("the second frame made %d more views", n-views)
	}
}
