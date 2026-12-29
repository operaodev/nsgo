//go:build windows

package windows

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestReducedMotionKeyframes checks that keyframes that stopped for reduced motion run again once the setting turns off.
func TestReducedMotionKeyframes(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	if !systemFlag(spiGetClientAreaAnimation, true) {
		t.Skip("Windows' animation effects are off")
	}
	hwnd := startApp(t, "nsgo-reduced-motion-keyframes", func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(50), Height: core.Pt(50), Background: core.RGB(0xff0000),
			Animation: core.KeyframeAnimation{Keyframes: core.KeyframesSpin}}}
	}, 200, 200)
	want := func(what string, runs bool) {
		t.Helper()
		var got bool
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			onMain(t, hwnd, func(w *window) {
				got = slices.ContainsFunc(w.animating, func(v *view) bool { return v.viewStyle().Animation.Active() })
			})
			if got == runs {
				return
			}
		}
		t.Errorf("%s, the keyframes tick: %v", what, got)
	}
	want("at first", true)
	// The setting is the whole desktop's, so only the window's view of it changes: pinned, then its own again.
	onMain(t, hwnd, func(w *window) {
		w.envPin = func(e driver.Environment) driver.Environment { e.ReduceMotion = true; return e }
	})
	want("under reduced motion", false)
	onMain(t, hwnd, func(w *window) {
		w.envPin = nil
		w.env.ReduceMotion = true
		w.updateEnvironment()
	})
	want("after it turned off", true)
}

func TestKeyframeFrameRatePacesSamplingAndClock(t *testing.T) {
	origInvalidate := invalidateRectFn
	t.Cleanup(func() { invalidateRectFn = origInvalidate })
	var invalidations int
	invalidateRectFn = func(uintptr) { invalidations++ }

	steps := driver.CustomKeyframes(
		driver.KeyframeStep{Offset: 0, Opacity: driver.Alpha(1), TranslateX: 0},
		driver.KeyframeStep{Offset: 1, Opacity: driver.Alpha(0.25), TranslateX: 1},
	)

	for _, fill := range []driver.KeyframeFill{driver.FillNone, driver.FillForwards} {
		w := &window{
			hwnd:     0x1234,
			animator: driver.NewAnimator(func(driver.Event) {}),
			env:      driver.Environment{DisplayID: "1", Displays: []driver.DisplayInfo{{ID: "1", RefreshRate: 60}}},
		}
		defer func() {
			if w.clock != nil {
				w.clock.close()
			}
		}()

		rootStyle := driver.DefaultViewStyle
		childStyle := driver.DefaultViewStyle
		childStyle.Animation = driver.KeyframeAnimation{
			Keyframes:  steps,
			Duration:   250 * time.Millisecond,
			Iterations: 1,
			FrameRate:  10, // 100 ms period
			Fill:       fill,
		}
		w.apply(&driver.MountBatch{
			Root: 1,
			Items: []driver.MountItem{
				{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
				{Kind: driver.ItemFrame, ID: 1, Frame: driver.Bounds{Size: driver.Size{Width: 200, Height: 200}}},
				{Kind: driver.ItemViewStyle, ID: 1, ViewStyle: &rootStyle},
				{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
				{Kind: driver.ItemInsert, ID: 2, Parent: 1},
				{Kind: driver.ItemFrame, ID: 2, Frame: driver.Bounds{Size: driver.Size{Width: 50, Height: 50}}},
				{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &childStyle},
			},
		})
		v := w.view(2)
		start := v.keyframeStart

		// Only the 10 Hz keyframe runs: clock uses a 100ms timer, not DwmFlush fullRate.
		if got := w.clockPace(start); got != 100*time.Millisecond {
			t.Fatalf("fill %d initial clockPace = %v, want 100ms", fill, got)
		}
		if w.fullRate.Load() {
			t.Fatalf("fill %d fullRate set for rate-capped keyframe", fill)
		}
		if k, ok := v.keyframe(); !ok || k.TranslateX != 0 || k.Opacity != 1 {
			t.Fatalf("fill %d initial keyframe = (%+v, %v), want step 0", fill, k, ok)
		}

		// Adding a 30 Hz Animator run raises the timer pace to 30 Hz; stopping it restores 10 Hz.
		w.applyAnimations([]driver.AnimationOp{
			{Kind: driver.AnimCreateValue, Node: 1},
			{Kind: driver.AnimBind, View: 1, Prop: driver.PropOpacity, Node: 1},
			{Kind: driver.AnimStart, ID: 1, Endless: true, Animation: &driver.Animation{
				Kind: driver.AnimationTiming, Value: 1, To: 0.5,
				Timing: driver.TimingConfig{Duration: time.Second}, FrameRate: 30,
			}},
		})
		if got, want := w.clockPace(start), animationFramePace(30, 60); got != want {
			t.Fatalf("fill %d mixed 10+30 Hz clockPace = %v, want %v", fill, got, want)
		}
		w.applyAnimations([]driver.AnimationOp{{Kind: driver.AnimStop, ID: 1}})
		if got := w.clockPace(start); got != 100*time.Millisecond {
			t.Fatalf("fill %d restored clockPace = %v, want 100ms", fill, got)
		}

		// Starting an uncapped animation promotes immediately to frameDisplay.
		w.applyAnimations([]driver.AnimationOp{
			{Kind: driver.AnimStart, ID: 2, Endless: true, Animation: &driver.Animation{
				Kind: driver.AnimationTiming, Value: 1, To: 1,
				Timing: driver.TimingConfig{Duration: time.Second},
			}},
		})
		if got := w.clockPace(start); got != frameDisplay || !w.fullRate.Load() {
			t.Fatalf("fill %d uncapped promotion: pace=%v fullRate=%v", fill, got, w.fullRate.Load())
		}
		w.applyAnimations([]driver.AnimationOp{{Kind: driver.AnimStop, ID: 2}})
		w.animatedChanged() // the stopped animations' last value, for the root

		// Step through 60 Hz display ticks: invalidations happen only on 10 Hz boundaries and the final settle frame.
		w.damage = damage{}
		v.queued = false
		invalidations = 0
		w.tick(start, frameTick{paced: true}) // period 0 (0ms)
		if invalidations != 1 {
			t.Fatalf("fill %d period 0 invalidations = %d, want 1", fill, invalidations)
		}
		v.queued = false
		w.damage = damage{}
		invalidations = 0
		for _, ms := range []time.Duration{16, 33, 50, 66, 83} {
			w.tick(start.Add(ms*time.Millisecond), frameTick{})
		}
		if invalidations != 0 {
			t.Fatalf("fill %d skipped frames triggered %d invalidations, want 0", fill, invalidations)
		}
		if k, _ := v.keyframe(); k.TranslateX != 0 {
			t.Fatalf("fill %d skipped frames advanced TranslateX to %v, want held 0", fill, k.TranslateX)
		}

		// 100ms -> period 1 (0.4), 200ms -> period 2 (0.8, 50ms remaining clamps clockPace to 50ms).
		w.tick(start.Add(100*time.Millisecond), frameTick{paced: true})
		v.queued = false
		w.damage = damage{}
		w.tick(start.Add(200*time.Millisecond), frameTick{paced: true})
		if got := w.clockPace(start.Add(200 * time.Millisecond)); got != 50*time.Millisecond {
			t.Fatalf("fill %d clockPace with 50ms left = %v, want 50ms", fill, got)
		}

		// 250ms settles mid-period: MUST invalidate, leave animating, stop clock, and clear intermediate 0.8 pose.
		v.queued = false
		w.damage = damage{}
		invalidations = 0
		w.tick(start.Add(250*time.Millisecond), frameTick{paced: true})
		if invalidations != 1 {
			t.Fatalf("fill %d final settled tick invalidations = %d, want 1", fill, invalidations)
		}
		if len(w.animating) != 0 || w.clockPace(start.Add(250*time.Millisecond)) != frameStopped {
			t.Fatalf("fill %d after settle: animating=%d pace=%v", fill, len(w.animating), w.clockPace(start.Add(250*time.Millisecond)))
		}
		k, _ := v.keyframe()
		wantX, wantOp := float32(0), float32(1)
		if fill == driver.FillForwards {
			wantX, wantOp = 1, 0.25
		}
		if k.TranslateX != wantX || k.Opacity != wantOp {
			t.Fatalf("fill %d settled keyframe = %+v, want TranslateX=%v Opacity=%v", fill, k, wantX, wantOp)
		}
	}
}
