//go:build linux && !android

package linux

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// TestReducedMotionKeyframes checks that running keyframes stop when reduced motion turns on and run again when it turns off.
func TestReducedMotionKeyframes(t *testing.T) {
	const title = "nsgo-reduced-motion-keyframes"
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		cx.SetTitle(title + "|ready")
		return core.View{Style: core.Style{Width: core.Pt(50), Height: core.Pt(50), Background: core.RGB(0xff0000),
			Animation: core.KeyframeAnimation{Keyframes: core.KeyframesSpin}}}
	}, Options{Title: title, Width: 200, Height: 200})
	waitForTitle(t, w, title+"|ready")
	want := func(what string, runs bool) {
		t.Helper()
		var got bool
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			w.onLoop(t, func() {
				got = slices.ContainsFunc(w.animating, func(v *view) bool { return v.viewStyle().Animation.Active() })
			})
			if got == runs {
				return
			}
		}
		t.Errorf("%s, the keyframes tick: %v", what, got)
	}
	reduce := func(on bool) {
		w.onLoop(t, func() { gObjectSetBool(gtkSettingsGetDefault(), cstr("gtk-enable-animations"), boolInt(!on), 0) })
	}
	t.Cleanup(func() {
		w.onLoop(t, func() { gtkSettingsResetProperty(gtkSettingsGetDefault(), cstr("gtk-enable-animations")) })
	})
	reduce(false)
	want("at first", true)
	reduce(true)
	want("after reduced motion turned on", false)
	reduce(false)
	want("after it turned off", true)
}

func TestRateCappedFiniteKeyframesSettleCleanly(t *testing.T) {
	const title = "nsgo-rate-capped-keyframes"
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		cx.SetTitle(title + "|ready")
		return core.View{Style: core.Style{
			Width:      core.Pt(50),
			Height:     core.Pt(50),
			Background: core.RGB(0x3366ff),
			Animation: core.KeyframeAnimation{
				Keyframes: core.CustomKeyframes(
					core.KeyframeStep{Offset: 0, Opacity: core.Alpha(1), Rotate: 0},
					core.KeyframeStep{Offset: 1, Opacity: core.Alpha(0.25), Rotate: 180},
				),
				Duration:   180 * time.Millisecond,
				Iterations: 1,
				FrameRate:  10,
			},
		}}
	}, Options{Title: title, Width: 200, Height: 200})
	waitForTitle(t, w, title+"|ready")

	var settled bool
	var gotRotate, gotOpacity float32
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		w.onLoop(t, func() {
			if slices.ContainsFunc(w.animating, func(v *view) bool { return v.viewStyle().Animation.Active() }) {
				return
			}
			for _, v := range w.views {
				if v != nil && !v.deleted && v.viewStyle().Animation.Active() {
					k, _ := v.keyframe()
					gotRotate, gotOpacity = k.Rotate, k.Opacity
					settled = true
				}
			}
		})
		if settled {
			break
		}
	}
	if !settled {
		t.Fatal("rate-capped finite keyframe animation did not settle")
	}
	if gotRotate != 0 || gotOpacity != 1 {
		t.Fatalf("settled FillNone keyframe left stale step Rotate=%v Opacity=%v, want 0 and 1", gotRotate, gotOpacity)
	}
}
