package linux

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestDrawsPopupMaterial(t *testing.T) {
	blur := &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 24}}}
	zeroBlur := &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 0}}}
	colorOnly := &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterGrayscale, Amount: 1}}}

	cases := []struct {
		name string
		s    *driver.ViewStyle
		want bool
	}{
		{"nil style", nil, false},
		{"no effects", &driver.ViewStyle{Material: driver.BackdropRegular}, false},
		{"regular material with blur", &driver.ViewStyle{Effects: blur, Material: driver.BackdropRegular}, true},
		{"thin material with blur", &driver.ViewStyle{Effects: blur, Material: driver.BackdropThin}, true},
		{"thick material with blur", &driver.ViewStyle{Effects: blur, Material: driver.BackdropThick}, true},
		{"chrome material with blur", &driver.ViewStyle{Effects: blur, Material: driver.BackdropChrome}, true},
		{"default ultra-thin plain blur", &driver.ViewStyle{Effects: blur, Material: driver.BackdropUltraThin}, false},
		{"material with zero blur", &driver.ViewStyle{Effects: zeroBlur, Material: driver.BackdropRegular}, false},
		{"material with color filter only", &driver.ViewStyle{Effects: colorOnly, Material: driver.BackdropRegular}, false},
		{"glass effect replaces backdrop material", &driver.ViewStyle{Effects: blur, Material: driver.BackdropRegular, Glass: driver.GlassRegular}, false},
	}
	for _, tc := range cases {
		if got := drawsPopupMaterial(tc.s); got != tc.want {
			t.Errorf("%s: drawsPopupMaterial = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPlaceAndClipPopupBlurBox(t *testing.T) {
	world := driver.Translate3D(10, 20, 0).Mul(driver.Matrix3D{
		0.5, 0, 0, 0,
		0, 0.5, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	})
	got := placePopupBlurBox(world, driver.Size{Width: 100, Height: 40}, driver.AllCorners(12))
	want := popupBlurBox{
		Left:   10,
		Top:    20,
		Width:  50,
		Height: 20,
		Radii:  driver.AllCorners(6),
	}
	if got != want {
		t.Fatalf("placePopupBlurBox = %+v, want %+v", got, want)
	}

	// Excess corner radii clamp to half the mapped sides.
	clamped := placePopupBlurBox(driver.Identity3D, driver.Size{Width: 10, Height: 8}, driver.AllCorners(30))
	if clamped.Radii != driver.AllCorners(4) {
		t.Fatalf("clamped radii = %+v, want all 4", clamped.Radii)
	}

	// Clipping the top and left edges zeroes top/left corner radii while keeping bottom-right.
	base := popupBlurBox{Left: 10, Top: 20, Width: 100, Height: 80, Radii: driver.AllCorners(12)}
	clipped := clipPopupBlurBox(base, 30, 40, 200, 200)
	if clipped.Left != 30 || clipped.Top != 40 || clipped.Width != 80 || clipped.Height != 60 {
		t.Fatalf("clipped bounds = %+v, want (30,40 80x60)", clipped)
	}
	if clipped.Radii.TopLeft != 0 || clipped.Radii.TopRight != 0 || clipped.Radii.BottomLeft != 0 || clipped.Radii.BottomRight != 12 {
		t.Fatalf("clipped radii = %+v, want only BottomRight=12", clipped.Radii)
	}

	if empty := clipPopupBlurBox(base, 200, 200, 50, 50); empty != (popupBlurBox{}) {
		t.Fatalf("non-overlapping clip = %+v, want zero", empty)
	}
}

func TestPopupBlurRectsAndCardinals(t *testing.T) {
	// Unrounded box produces a single rectangle scaled to surface pixels.
	sharp := []popupBlurBox{{Left: 12, Top: 15, Width: 120, Height: 80}}
	waylandRects := popupBlurRects(sharp, 4, 6, 1)
	if want := []popupBlurRect{{X: 16, Y: 21, Width: 120, Height: 80}}; !slices.Equal(waylandRects, want) {
		t.Fatalf("Wayland sharp rects = %+v, want %+v", waylandRects, want)
	}
	x11HiDPI := popupBlurRects(sharp, 4, 6, 2)
	if want := []popupBlurRect{{X: 32, Y: 42, Width: 240, Height: 160}}; !slices.Equal(x11HiDPI, want) {
		t.Fatalf("X11 2x sharp rects = %+v, want %+v", x11HiDPI, want)
	}
	if cardinals := x11BlurBehindCardinals(x11HiDPI); !slices.Equal(cardinals, []uintptr{32, 42, 240, 160}) {
		t.Fatalf("x11BlurBehindCardinals = %v, want [32 42 240 160]", cardinals)
	}

	// Rounded box decomposes into horizontal bands inset at the 4 corners and
	// spanning the full bounding box without square corner bleed.
	rounded := []popupBlurBox{{
		Left:   12,
		Top:    12,
		Width:  120,
		Height: 150,
		Radii:  driver.AllCorners(12),
	}}
	bands := popupBlurRects(rounded, 0, 0, 1)
	if len(bands) < 3 {
		t.Fatalf("expected rounded scanline bands, got %+v", bands)
	}
	minX, minY := bands[0].X, bands[0].Y
	maxX, maxY := bands[0].X+bands[0].Width, bands[0].Y+bands[0].Height
	for i, r := range bands {
		if r.Width <= 0 || r.Height <= 0 {
			t.Fatalf("band %d has non-positive size: %+v", i, r)
		}
		if i > 0 && r.Y != bands[i-1].Y+bands[i-1].Height {
			t.Fatalf("band %d is not contiguous with band %d: %+v vs %+v", i, i-1, bands[i-1], r)
		}
		minX = min(minX, r.X)
		minY = min(minY, r.Y)
		maxX = max(maxX, r.X+r.Width)
		maxY = max(maxY, r.Y+r.Height)
	}
	if minX != 12 || minY != 12 || maxX != 132 || maxY != 162 {
		t.Fatalf("rounded bands union = (%d,%d)..(%d,%d), want (12,12)..(132,162)", minX, minY, maxX, maxY)
	}
	first, last := bands[0], bands[len(bands)-1]
	if first.X <= 12 || first.X+first.Width >= 132 {
		t.Fatalf("top band %+v was not inset for 12pt rounded corners", first)
	}
	if first.X != last.X || first.Width != last.Width {
		t.Fatalf("top band %+v and bottom band %+v are not symmetric", first, last)
	}

	css := popupBlurWidgetCSS(driver.Corners{TopLeft: 12, TopRight: 8, BottomRight: 4, BottomLeft: 0})
	if !strings.Contains(css, "backdrop-filter: blur(24px);") || !strings.Contains(css, "border-radius: 12px 8px 4px 0px;") {
		t.Fatalf("popupBlurWidgetCSS = %q", css)
	}
}
