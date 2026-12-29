package geometry

import (
	"math"
	"strings"
	"testing"
)

func TestColorOverParity(t *testing.T) {
	refOver := func(c, under Color) Color {
		a := uint32(c & 0xff)
		mix := func(shift uint) Color {
			top, bottom := uint32(c>>shift&0xff), uint32(under>>shift&0xff)
			return Color((top*a + bottom*(255-a) + 127) / 255 << shift)
		}
		return mix(24) | mix(16) | mix(8) | 0xff
	}
	chVals := []uint32{0, 1, 2, 15, 64, 127, 128, 191, 253, 254, 255}
	for a := uint32(0); a <= 255; a++ {
		for _, tr := range chVals {
			for _, br := range chVals {
				top := Color(tr<<24 | ((255 - tr) << 16) | ((tr ^ 0x55) << 8) | a)
				under := Color(br<<24 | ((255 - br) << 16) | ((br ^ 0xaa) << 8) | 0xff)
				if got, want := top.Over(under), refOver(top, under); got != want {
					t.Fatalf("%08x.Over(%08x) = %08x, want %08x", uint32(top), uint32(under), uint32(got), uint32(want))
				}
			}
		}
	}
}

func TestParseColorHotpathCoverage(t *testing.T) {
	// Verify all named colors in cssColorNames (lower, upper, mixed case).
	count := 0
	for entry := range strings.FieldsSeq(cssColorNames) {
		name, hex, ok := strings.Cut(entry, ":")
		if !ok {
			t.Fatalf("malformed entry %q", entry)
		}
		count++
		want, err := ParseColor("#" + hex)
		if err != nil {
			t.Fatalf("hex %q: %v", hex, err)
		}
		for _, variant := range []string{name, strings.ToUpper(name), strings.ToUpper(name[:1]) + name[1:], "  " + name + "\t"} {
			got, err := ParseColor(variant)
			if err != nil || got != want {
				t.Fatalf("ParseColor(%q) = (%08x, %v), want (%08x, nil)", variant, uint32(got), err, uint32(want))
			}
		}
	}
	if count != 148 {
		t.Fatalf("expected 148 CSS named colors, parsed %d", count)
	}

	// Verify hex, rgb/rgba, hsl/hsla, oklab/oklch, color-mix, transparent, currentColor.
	cases := []struct {
		in   string
		want Color
	}{
		{"transparent", 0},
		{"TRANSPARENT", 0},
		{"#f90", RGB(0xff9900)},
		{"#F908", Color(0xff990088)},
		{"#2563eb", RGB(0x2563eb)},
		{"#2563EB80", Color(0x2563eb80)},
		{"rgb(37, 99, 235)", RGB(0x2563eb)},
		{"RGB(37 99 235 / 50%)", RGBA(0x2563eb, 0.5)},
		{"rgba(100%, 0%, 0%, 1)", RGB(0xff0000)},
		{"hsl(0deg, 100%, 50%)", RGB(0xff0000)},
		{"HSL(0.5TURN 100% 50% / 1)", RGB(0x00ffff)},
		{"hsl(200grad 100% 50%)", RGB(0x00ffff)},
		{"oklab(1 0 0)", RGB(0xffffff)},
		{"OKLAB(0 none none)", RGB(0x000000)},
		{"oklch(0 0 none)", RGB(0x000000)},
		{"OKLCH(1 0 180DEG)", RGB(0xffffff)},
		{"color-mix(in srgb, #ff0000 50%, #0000ff 50%)", MixColors(RGB(0xff0000), RGB(0x0000ff), 0.5, ColorSpaceSRGB)},
		{"COLOR-MIX(IN  OKLAB, Red 25%, Blue)", MixColors(RGB(0xff0000), RGB(0x0000ff), 0.75, ColorSpaceOklab)},
		{"color-mix(in srgb-linear, white, black)", MixColors(RGB(0xffffff), RGB(0x000000), 0.5, ColorSpaceLinearSRGB)},
		{"color-mix(in oklch longer hue, #2563eb 40%, #f97316)", MixColors(RGB(0x2563eb), RGB(0xf97316), 0.6, ColorSpaceOklch)},
	}
	for _, tc := range cases {
		got, err := ParseColor(tc.in)
		if err != nil {
			t.Fatalf("ParseColor(%q) failed: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseColor(%q) = %08x, want %08x", tc.in, uint32(got), uint32(tc.want))
		}
	}

	// Deferred color-mix with currentColor.
	def, err := ParseColor("color-mix(in srgb, currentColor 40%, white)")
	if err != nil || !def.IsDeferred() || !ColorUsesCurrent(def) || ColorUsesPalette(def) {
		t.Fatalf("deferred color-mix = (%#x, %v, usesCurrent=%v, usesPalette=%v)", def, err, ColorUsesCurrent(def), ColorUsesPalette(def))
	}
	if _, ok, err := ParseSVGColor("color-mix(in srgb, currentColor 40%, white)"); ok || err != nil {
		t.Fatalf("ParseSVGColor accepted deferred currentColor: ok=%v err=%v", ok, err)
	}

	// Invalid inputs must fail cleanly.
	for _, bad := range []string{
		"",
		"   ",
		"#12",
		"#12345",
		"#1234567",
		"#12345g",
		"#+12345",
		"rgb(1, 2)",
		"rgb(1, 2, 3, 4, 5)",
		"color-mix(in bogus, red, blue)",
		"color-mix(in srgb, red, blue, green)",
		"color-mix(on srgb, red, blue)",
		"notacolor",
		"rgb(1, 2, 3) trailing",
	} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) succeeded, want error", bad)
		}
	}
}

func TestDeferredFlagsAndResolveFastPaths(t *testing.T) {
	pal := benchPalette{}
	ink := RGB(0x112233)
	if !ColorUsesCurrent(CurrentColor) || ColorUsesPalette(CurrentColor) {
		t.Fatal("CurrentColor flags mismatch")
	}
	if ResolveColor(CurrentColor, ink, pal) != ink {
		t.Fatal("ResolveColor(CurrentColor) mismatch")
	}
	if ResolveColor(CurrentColor.Faded(0.5), ink, pal) != ink.Faded(0.5) {
		t.Fatal("ResolveColor(CurrentColor.Faded) mismatch")
	}
	for _, r := range paletteRoles {
		rc := roleColor(r.role)
		if ColorUsesCurrent(rc) || !ColorUsesPalette(rc) {
			t.Fatalf("role %s flags mismatch", r.camel)
		}
		want := pal.LookupColorRole(r.role, "")
		if got := ResolveColor(rc, ink, pal); got != want {
			t.Fatalf("ResolveColor(role %s) = %08x, want %08x", r.camel, uint32(got), uint32(want))
		}
		if got := ResolveColor(rc.Faded(0.4), ink, pal); got != want.Faded(0.4) {
			t.Fatalf("ResolveColor(role %s faded) = %08x, want %08x", r.camel, uint32(got), uint32(want.Faded(0.4)))
		}
	}

	// Compound deferred expressions propagate usesCurrent and usesPalette accurately.
	overCur := ColorWithAlpha(CurrentColor, 0.5).Over(ColorSurface)
	if !ColorUsesCurrent(overCur) || !ColorUsesPalette(overCur) {
		t.Fatalf("overCur flags: usesCurrent=%v usesPalette=%v", ColorUsesCurrent(overCur), ColorUsesPalette(overCur))
	}
	wantOver := ColorWithAlpha(ink, 0.5).Over(pal.LookupColorRole(PaletteRoleSurface, ""))
	if got := ResolveColor(overCur, ink, pal); got != wantOver {
		t.Fatalf("ResolveColor(overCur) = %08x, want %08x", uint32(got), uint32(wantOver))
	}
	mixNoCur := MixColors(ColorAccent, ColorBorder, 0.25, ColorSpaceOklab)
	if ColorUsesCurrent(mixNoCur) || !ColorUsesPalette(mixNoCur) {
		t.Fatalf("mixNoCur flags: usesCurrent=%v usesPalette=%v", ColorUsesCurrent(mixNoCur), ColorUsesPalette(mixNoCur))
	}
	// Ensure math.NaN alpha in Faded stays deterministic on deferred colors.
	if got := ResolveColor(ColorAccent.Faded(float32(math.NaN())), ink, pal); got&0xff != 0 {
		t.Fatalf("faded NaN alpha = %#x, want 0 alpha", got)
	}
}
