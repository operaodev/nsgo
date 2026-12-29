//go:build js && wasm

package miniprogram

import (
	"syscall/js"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
)

type noopWasmPlatform struct{ core.ApproxTextEngine }

func (noopWasmPlatform) Mount(*driver.MountBatch)  {}
func (noopWasmPlatform) RequestFrame()             {}
func (noopWasmPlatform) SubmitGPU(driver.GPUFrame) {}

// TestWasmSurfaceEventsUndoKeyframesWithMonotonicClock verifies that tap and
// touch events arriving over the JS bridge undo active render-layer keyframe
// transforms on surface.m.clock without being skewed by WebView DOM timestamps.
func TestWasmSurfaceEventsUndoKeyframesWithMonotonicClock(t *testing.T) {
	events := make(chan driver.Event, 16)
	bridge := js.Global().Get("Function").New(`return { submit() {}, tick() {} }`).Invoke()
	started := time.Now().Add(-200 * time.Millisecond)
	s := &surface{bridge: bridge, started: started}
	s.m = newMounter(s)
	s.m.clock = func() time.Duration { return time.Since(s.started) }
	s.engine = engine.Start(noopWasmPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events <- ev },
	})
	t.Cleanup(s.engine.Close)

	var clock time.Duration
	s.m.clock = func() time.Duration { return clock }
	s.m.mount(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1},
		frame(1, 0, 0, 375, 667),
		frame(2, 20, 30, 100, 60),
		{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &driver.ViewStyle{
			Opacity: 1,
			Animation: driver.KeyframeAnimation{
				Keyframes: driver.CustomKeyframes(
					driver.KeyframeStep{Offset: 0, TranslateX: 0},
					driver.KeyframeStep{Offset: 1, TranslateX: 1},
				),
				Duration: 400 * time.Millisecond,
			},
		}},
		{Kind: driver.ItemEvents, ID: 2, Events: (1 << driver.EventPress) | (1 << driver.EventTouch)},
	}})

	// Halfway through 400ms: view 2 (20,30 100x60) is shifted +50pt in X to (70,30).
	clock = 200 * time.Millisecond
	s.event([]js.Value{js.ValueOf("tap"), js.ValueOf(2), js.ValueOf(95), js.ValueOf(45)})
	tapEv := <-events
	if tapEv.Kind != driver.EventPress || tapEv.ID != 2 || !nearPoint(tapEv.Point, driver.Point{X: 25, Y: 15}) {
		t.Fatalf("wasm tap event = %+v, want ID 2 Point (25,15)", tapEv)
	}

	// Touch event carrying a WebView epoch-like DOM timeStamp (1.7e12 ms) still evaluates
	// keyframes against s.m.clock rather than treating the animation as finished.
	list := js.Global().Get("Function").New(`return [[0, 95, 45, 0.5]]`).Invoke()
	s.event([]js.Value{js.ValueOf("touch"), js.ValueOf(2), js.ValueOf(1), js.ValueOf(0), list, list, js.ValueOf(1.7e12)})
	touchEv := <-events
	if touchEv.Kind != driver.EventTouch || touchEv.TouchGeometry == nil {
		t.Fatalf("wasm touch event = %+v, want TouchGeometry", touchEv)
	}
	if got := touchEv.TouchGeometry.Positions[2]; len(got) != 1 || !nearPoint(got[0], driver.Point{X: 25, Y: 15}) {
		t.Fatalf("wasm touch local position = %v, want (25,15)", got)
	}
}
