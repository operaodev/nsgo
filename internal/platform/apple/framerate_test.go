//go:build darwin

package apple

import (
	"math"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestFrameRateRange(t *testing.T) {
	for _, c := range []struct {
		maximum float32
		want    CAFrameRateRange
	}{
		{60, CAFrameRateRange{Minimum: 60, Maximum: 60, Preferred: 60}},
		{120, CAFrameRateRange{Minimum: 80, Maximum: 120, Preferred: 120}},
		{240, CAFrameRateRange{Minimum: 80, Maximum: 240, Preferred: 240}},
	} {
		if got := FrameRateRange(c.maximum); got != c.want {
			t.Errorf("FrameRateRange(%v) = %+v, want %+v", c.maximum, got, c.want)
		}
	}
}

func TestSetAnimationFrameRate(t *testing.T) {
	anim := objc.ID(Class("CABasicAnimation")).Send(sel("animationWithKeyPath:"), NSString("transform.translation.x"))
	if anim == 0 {
		t.Fatal("failed to allocate CABasicAnimation")
	}
	if !objc.Send[bool](anim, sel("respondsToSelector:"), selSetPreferredFrameRateRange) {
		t.Skip("preferredFrameRateRange unavailable on this OS")
	}
	rangeOf := func() CAFrameRateRange { return objc.Send[CAFrameRateRange](anim, sel("preferredFrameRateRange")) }

	system := rangeOf()
	SetAnimationFrameRate(anim, 0)
	if got := rangeOf(); got != system {
		t.Fatalf("an unknown screen's rate changed the range from %+v to %+v", system, got)
	}
	for _, rate := range []int{60, 120, 144} {
		SetAnimationFrameRate(anim, rate)
		if got, want := rangeOf(), FrameRateRange(float32(rate)); got != want {
			t.Fatalf("preferredFrameRateRange(%d) = %+v, want %+v", rate, got, want)
		}
	}
}

func TestScreenRateWithoutAWindow(t *testing.T) {
	if got := ScreenRate(0); got != 0 {
		t.Fatalf("ScreenRate(0) = %d, want 0", got)
	}
	layer := objc.ID(Class("CALayer")).Send(sel("layer"))
	if got := ScreenRate(layer); got != 0 {
		t.Fatalf("ScreenRate of a layer = %d, want 0", got)
	}
}

func TestSetAnimationFrameRateCap(t *testing.T) {
	anim := objc.ID(Class("CAKeyframeAnimation")).Send(sel("animationWithKeyPath:"), NSString("opacity"))
	if anim == 0 {
		t.Fatal("failed to allocate CAKeyframeAnimation")
	}
	if !objc.Send[bool](anim, sel("respondsToSelector:"), selSetPreferredFrameRateRange) {
		t.Skip("preferredFrameRateRange unavailable on this OS")
	}
	rangeOf := func() CAFrameRateRange { return objc.Send[CAFrameRateRange](anim, sel("preferredFrameRateRange")) }

	system := rangeOf()
	for _, ignored := range []float64{0, -10, math.NaN(), math.Inf(1), math.Inf(-1), 1e300} {
		SetAnimationFrameRateCap(anim, ignored)
		if got := rangeOf(); got != system {
			t.Fatalf("SetAnimationFrameRateCap(%v) = %+v, want unchanged %+v", ignored, got, system)
		}
	}
	for _, rate := range []float64{15, 24, 30, 45, 60, 120} {
		SetAnimationFrameRateCap(anim, rate)
		hz := float32(rate)
		want := CAFrameRateRange{Minimum: hz, Maximum: hz, Preferred: hz}
		if got := rangeOf(); got != want {
			t.Fatalf("SetAnimationFrameRateCap(%v) = %+v, want %+v", rate, got, want)
		}
	}
}
