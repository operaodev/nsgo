//go:build js && wasm

package web

import (
	"context"
	"runtime"
	"syscall/js"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/webgl"
)

// TestWebGPUFrameCompletesAfterTheGPU checks that a frame submitted to a GPU view completes (gpu.FrameFence) only once the GPU has finished it, from a later turn of the event loop, rather than as SubmitGPU returns (#6017).
func TestWebGPUFrameCompletesAfterTheGPU(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		s, v := g.s, g.v
		var done []int
		for i := range 3 {
			s.SubmitGPU(clearFrame(v, func() { done = append(done, i) }))
		}
		if len(done) != 0 {
			t.Fatalf("frames %v completed as they were submitted, before the GPU ran them", done)
		}
		waitFor(t, "the GPU to finish 3 frames", func() bool { return len(done) == 3 })
		if done[0] != 0 || done[1] != 1 || done[2] != 2 {
			t.Fatalf("frames completed in order %v, want [0 1 2]", done)
		}
	})
}

// TestWebGPUFramesCompleteWithoutTheEventLoop checks the frames no later turn of the event loop will complete: those waiting when a key handler holds the loop on the engine, those submitted while it holds it, and those waiting when the view goes.
func TestWebGPUFramesCompleteWithoutTheEventLoop(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		g := newTestGPU(t, backend)
		s, v := g.s, g.v
		var held, during, released int
		s.SubmitGPU(clearFrame(v, func() { held++ }))
		release := s.holdGPUWaits()
		if held != 1 {
			t.Fatalf("a frame waiting on the GPU when a handler held the event loop completed %d times, want 1", held)
		}
		s.SubmitGPU(clearFrame(v, func() { during++ }))
		if during != 1 {
			t.Fatalf("a frame submitted while a handler held the event loop completed %d times, want 1", during)
		}
		release()
		s.SubmitGPU(clearFrame(v, func() { released++ }))
		if released != 0 {
			t.Fatal("a frame submitted after the handler returned completed at once")
		}
		v.gpu.release()
		if released != 1 {
			t.Fatalf("a frame waiting when its view went completed %d times, want 1", released)
		}
		// Nothing completes twice once the fence the frame waited on signals.
		time.Sleep(50 * time.Millisecond)
		if held != 1 || during != 1 || released != 1 {
			t.Fatalf("completions after settling: %d, %d, %d, want 1 each", held, during, released)
		}
		// A frame to a view that is gone completes at once.
		var gone int
		s.SubmitGPU(driver.GPUFrame{ViewID: v.id + 100, OnComplete: func() { gone++ }})
		if gone != 1 {
			t.Fatalf("a frame no view takes completed %d times, want 1", gone)
		}
	})
}

// TestWebHidingPageDoesNotWaitOnTheGPU checks that a page hiding into the back-forward cache, whose pagehide handler blocks the event loop on the engine's OnQuit handlers, completes the frame the engine is waiting on: the handlers would otherwise not run before the handler gives up on them.
func TestWebHidingPageDoesNotWaitOnTheGPU(t *testing.T) {
	onEachGPUBackend(t, func(t *testing.T, backend webgl.BackendKind) {
		doc := js.Global().Get("document")
		mount := doc.Call("createElement", "div")
		mount.Set("id", "nsgo-gpu-hide")
		doc.Get("body").Call("appendChild", mount)
		defer mount.Call("remove")

		var scope *core.Scope
		quits := 0
		s := open(func(cx *core.Scope) core.Node {
			scope = cx
			cx.OnQuit(func(context.Context) { quits++ })
			return core.View{}
		}, Options{Mount: "#nsgo-gpu-hide"}, nil)
		defer s.engine.Close()
		s.EnableGPU()
		s.engine.Sync()
		v := newTestGPUOn(t, s, 1000, backend).v

		waiting, waited := false, false
		scope.Post(func() {
			done := make(chan struct{})
			s.SubmitGPU(clearFrame(v, func() { close(done) }))
			waiting = true
			<-done // as gpu.Device.BeginFrame waits on a slot's fence
			waited = true
		})
		// Yielding runs the engine without a turn of the event loop, which would signal the fence.
		for !waiting {
			runtime.Gosched()
		}
		if waited {
			t.Fatal("the frame completed as it was submitted")
		}
		js.Global().Call("dispatchEvent", js.Global().Get("PageTransitionEvent").New("pagehide", map[string]any{"persisted": true}))
		if !waited || quits != 1 {
			t.Fatalf("after pagehide the engine's wait ended: %v, and OnQuit ran %d times, want true and 1", waited, quits)
		}
	})
}

func clearFrame(v *view, complete func()) driver.GPUFrame {
	return driver.GPUFrame{
		ViewID:     v.id,
		Generation: v.gpu.ctrl.Generation,
		Passes: []driver.GPUPass{{ColorAttachments: []driver.GPUColorAttachment{{
			LoadOp: driver.GPULoadClear, StoreOp: driver.GPUStoreStore, ClearColor: driver.RGBA(0x2040c0, 1),
		}}}},
		Present:    true,
		OnComplete: complete,
	}
}
