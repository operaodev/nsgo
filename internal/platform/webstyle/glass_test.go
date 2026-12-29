package webstyle

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestComputeGlassUniforms(t *testing.T) {
	none := driver.DefaultViewStyle
	if _, ok := ComputeGlassUniforms(&none, 100, 60, 2, false); ok {
		t.Fatal("GlassNone returned ok")
	}
	reg := driver.DefaultViewStyle
	reg.Glass = driver.GlassRegular
	reg.CornerRadius = 16
	reg.Background = driver.RGBA(0x2080ff, 0.4)
	if _, ok := ComputeGlassUniforms(&reg, 0, 60, 2, false); ok {
		t.Fatal("zero width returned ok")
	}

	u, ok := ComputeGlassUniforms(&reg, 100, 60, 2, false)
	if !ok {
		t.Fatal("light regular glass returned !ok")
	}
	if u.Rect != [4]float32{0, 0, 200, 120} {
		t.Errorf("Rect = %v, want [0 0 200 120]", u.Rect)
	}
	if u.Radii != [4]float32{32, 32, 32, 32} {
		t.Errorf("Radii = %v, want [32 32 32 32]", u.Radii)
	}
	// min(100, 60) = 60, bezel = min(36, 30) = 30 -> scaled by 2 = 60
	if u.P0[0] != 60 || math.Abs(float64(u.P0[1]-96)) > 1e-4 || u.P0[2] != 0.35 || u.P0[3] != 1 {
		t.Errorf("P0 = %v, want [60 96 0.35 1]", u.P0)
	}
	if math.Abs(float64(u.P1[3]-0.4)) > 0.01 {
		t.Errorf("P1 tint alpha = %v, want ~0.4", u.P1)
	}
	if u.P2 != [4]float32{0.541, 1, 1.2, 1} {
		t.Errorf("light P2 = %v", u.P2)
	}
	if math.Abs(float64(u.Blur-2.1)) > 1e-4 {
		t.Errorf("Blur = %v, want 2.1", u.Blur)
	}

	dark, ok := ComputeGlassUniforms(&reg, 100, 60, 1, true)
	if !ok || dark.P2 != [4]float32{0.15, 0.51, 2, 2.2} {
		t.Errorf("dark P2 = %v (ok=%v)", dark.P2, ok)
	}

	clr := reg
	clr.Glass = driver.GlassClear
	clr.Corners = driver.Corners{TopLeft: 100, TopRight: 100, BottomRight: 100, BottomLeft: 100}
	cu, ok := ComputeGlassUniforms(&clr, 100, 60, 1, true)
	if !ok {
		t.Fatal("clear glass returned !ok")
	}
	if cu.Blur != 1 || cu.P2 != [4]float32{0.125, 1.082, 1, 1} {
		t.Errorf("clear Blur=%v P2=%v", cu.Blur, cu.P2)
	}
	// Corners.Fit clamps 100px radii on a 100x60 box down to 30px each.
	for i, r := range cu.Radii {
		if math.Abs(float64(r-30)) > 1e-4 {
			t.Errorf("fitted Radii[%d] = %v, want ~30", i, r)
		}
	}
}

func TestGlassFallbackHelpers(t *testing.T) {
	none := driver.DefaultViewStyle
	if GlassFallbackBackdrop(&none) != "" || GlassFallbackTint(&none, false) != "" || GlassFallbackRim(&none, false) != "" {
		t.Fatal("GlassNone produced fallback CSS")
	}

	reg := driver.DefaultViewStyle
	reg.Glass = driver.GlassRegular
	if got := GlassFallbackBackdrop(&reg); got == "" {
		t.Error("bare GlassRegular needs fallback backdrop-filter")
	}
	if got := GlassFallbackTint(&reg, false); got == "" {
		t.Error("bare GlassRegular needs fallback light tint")
	}
	if got := GlassFallbackTint(&reg, true); got == "" {
		t.Error("bare GlassRegular needs fallback dark tint")
	}
	if got := GlassFallbackRim(&reg, false); got == "" {
		t.Error("GlassRegular needs fallback rim")
	}

	// Explicit BackdropFilters and Background take precedence.
	custom := reg
	custom.Background = driver.RGBA(0x112233, 0.5)
	custom.Effects = &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 24}}}
	if got := GlassFallbackBackdrop(&custom); got != "blur(24px)" {
		t.Errorf("explicit backdrop = %q, want blur(24px)", got)
	}
	if got := GlassFallbackTint(&custom, false); got != Fill(custom.Background) {
		t.Errorf("explicit tint = %q, want %q", got, Fill(custom.Background))
	}

	clr := driver.DefaultViewStyle
	clr.Glass = driver.GlassClear
	if got := GlassFallbackBackdrop(&clr); got == "" || got == GlassFallbackBackdrop(&reg) {
		t.Errorf("GlassClear fallback = %q", got)
	}
}

func TestGlassBoxTransform(t *testing.T) {
	vs := driver.DefaultViewStyle
	x, y, sw, sh, ok := GlassBoxTransform(10, 20, 100, 60, &vs)
	if !ok || x != 10 || y != 20 || sw != 100 || sh != 60 {
		t.Fatalf("identity = (%v,%v,%v,%v,%v)", x, y, sw, sh, ok)
	}

	vs.Transform = driver.Transform{TranslateX: 15, TranslateY: -5, ScaleX: 2, ScaleY: 0.5}
	x, y, sw, sh, ok = GlassBoxTransform(10, 20, 100, 60, &vs)
	// ox=50, oy=30 -> x = 10 + 15 + 50*(1-2) = -25; y = 20 - 5 + 30*(1-0.5) = 30
	if !ok || x != -25 || y != 30 || sw != 200 || sh != 30 {
		t.Fatalf("translate+scale = (%v,%v,%v,%v,%v)", x, y, sw, sh, ok)
	}

	for _, bad := range []driver.Transform{
		{Rotate: 15},
		{RotateZ: 10},
		{RotateX: 20},
		{SkewX: 5},
		{Perspective: 400},
		{Then: driver.Matrix3D{1}},
	} {
		vs.Transform = bad
		if _, _, _, _, ok := GlassBoxTransform(0, 0, 100, 60, &vs); ok {
			t.Errorf("expected non-upright transform %+v to return false", bad)
		}
	}
}

func TestGlassUnsafeAncestor(t *testing.T) {
	safe := driver.DefaultViewStyle
	if GlassUnsafeAncestor(&safe) {
		t.Error("default style marked unsafe")
	}

	blend := driver.DefaultViewStyle
	blend.BlendMode = driver.BlendMultiply
	if !GlassUnsafeAncestor(&blend) {
		t.Error("BlendMultiply should be unsafe")
	}

	masked := driver.DefaultViewStyle
	masked.Effects = &driver.Effects{Mask: &driver.GradientPaint{}}
	if !GlassUnsafeAncestor(&masked) {
		t.Error("Mask should be unsafe")
	}

	translucentBackdrop := driver.DefaultViewStyle
	translucentBackdrop.Opacity = 0.8
	translucentBackdrop.Effects = &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 4}}}
	if !GlassUnsafeAncestor(&translucentBackdrop) {
		t.Error("translucent backdrop should be unsafe")
	}

	nestedGlass := driver.DefaultViewStyle
	nestedGlass.Glass = driver.GlassRegular
	if !GlassUnsafeAncestor(&nestedGlass) {
		t.Error("nested glass should be unsafe")
	}
}

func TestComputeGlassBackdropClip(t *testing.T) {
	t.Run("unclipped includes blur padding within stage", func(t *testing.T) {
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(100, 80, 500, 320, 16, 0, 0, 600, 400, 600, 400)
		if !ok || sx != 84 || sy != 64 || ex != 516 || ey != 336 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (84,64,516,336,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("scroll top clip clamps snapshot top and keeps interior bottom pad", func(t *testing.T) {
		// Card at y=-90..150 inside scroll clip [40, 120, 560, 360] -> visible y=120..150.
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(100, -90, 500, 150, 16, 40, 120, 560, 360, 600, 400)
		if !ok || sx != 84 || sy != 120 || ex != 516 || ey != 166 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (84,120,516,166,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("scroll bottom clip clamps snapshot bottom and keeps interior top pad", func(t *testing.T) {
		// Card at y=330..570 inside scroll clip [40, 120, 560, 360] -> visible y=330..360.
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(100, 330, 500, 570, 16, 40, 120, 560, 360, 600, 400)
		if !ok || sx != 84 || sy != 314 || ex != 516 || ey != 360 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (84,314,516,360,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("blur padding near ancestor clip edge stays inside clip", func(t *testing.T) {
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(44, 124, 200, 220, 16, 40, 120, 560, 360, 600, 400)
		if !ok || sx != 40 || sy != 120 || ex != 216 || ey != 236 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (40,120,216,236,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("fractional clip edge rounds inward", func(t *testing.T) {
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(100, -90, 500, 150, 16, 40.2, 120.4, 559.7, 359.8, 600, 400)
		if !ok || sx != 84 || sy != 121 || ex != 516 || ey != 166 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (84,121,516,166,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("sub-pixel visible sliver copies at least one pixel", func(t *testing.T) {
		sx, sy, ex, ey, ok := ComputeGlassBackdropClip(-199.4, 40, 0.6, 200, 0, 0.3, 0, 320, 260, 320, 260)
		if !ok || sx != 0 || ex != 1 || sy != 40 || ey != 200 {
			t.Fatalf("got (%v,%v,%v,%v,%v), want (0,40,1,200,true)", sx, sy, ex, ey, ok)
		}
	})

	t.Run("completely outside clip or stage reports false", func(t *testing.T) {
		if _, _, _, _, ok := ComputeGlassBackdropClip(100, -250, 500, 120, 16, 40, 120, 560, 360, 600, 400); ok {
			t.Fatal("expected invisible above scroll clip")
		}
		if _, _, _, _, ok := ComputeGlassBackdropClip(100, 360, 500, 520, 16, 40, 120, 560, 360, 600, 400); ok {
			t.Fatal("expected invisible below scroll clip")
		}
		if _, _, _, _, ok := ComputeGlassBackdropClip(-200, 40, 0, 200, 16, 0, 0, 320, 260, 320, 260); ok {
			t.Fatal("expected invisible left of stage")
		}
	})
}
