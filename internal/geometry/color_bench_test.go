package geometry

import "testing"

var benchColorLookupSink Color

type benchPalette struct{}

func (benchPalette) LookupColorRole(role uint8, _ string) Color {
	return RGB(0x2563eb + uint32(role))
}

func BenchmarkParseColor(b *testing.B) {
	cases := []struct {
		name string
		in   string
	}{
		{"Hex6", "#2563eb"},
		{"Hex3", "#f90"},
		{"Hex8", "#2563eb80"},
		{"Named", "rebeccapurple"},
		{"NamedMixedCase", "AliceBlue"},
		{"Transparent", "transparent"},
		{"RGB", "rgb(37, 99, 235)"},
		{"RGBA", "rgba(37, 99, 235, 0.5)"},
		{"HSL", "hsl(220deg 83% 53% / 0.8)"},
		{"Oklab", "oklab(0.6 0.1 -0.1 / 0.9)"},
		{"Oklch", "oklch(0.65 0.18 250deg)"},
		{"ColorMixSRGB", "color-mix(in srgb, #2563eb 60%, white)"},
		{"ColorMixOklab", "color-mix(in oklab, red 30%, blue)"},
		{"ColorMixDeferred", "color-mix(in oklab, currentColor 25%, transparent)"},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var sink Color
			for b.Loop() {
				c, err := ParseColor(tc.in)
				if err != nil {
					b.Fatal(err)
				}
				sink = c
			}
			benchColorLookupSink = sink
		})
	}
}

func BenchmarkResolveColor(b *testing.B) {
	pal := benchPalette{}
	ink := RGB(0x111827)
	mixed := MixColors(ColorAccent, CurrentColor, 0.35, ColorSpaceOklab)
	fadedRole := ColorAccent.Faded(0.5)
	cases := []struct {
		name string
		c    Color
	}{
		{"Literal", RGB(0x2563eb)},
		{"BuiltinRole", ColorAccent},
		{"BuiltinRoleFaded", fadedRole},
		{"CurrentColor", CurrentColor},
		{"DeferredMix", mixed},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var sink Color
			for b.Loop() {
				sink = ResolveColor(tc.c, ink, pal)
			}
			benchColorLookupSink = sink
		})
	}
}

func BenchmarkColorUsesCurrent(b *testing.B) {
	nested := MixColors(ColorAccent, ColorWithAlpha(CurrentColor, 0.5), 0.25, ColorSpaceOklab)
	cases := []struct {
		name string
		c    Color
	}{
		{"BuiltinRole", ColorAccent},
		{"CurrentColor", CurrentColor},
		{"NestedMix", nested},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var sink bool
			for b.Loop() {
				sink = ColorUsesCurrent(tc.c)
			}
			benchBoolSink = sink
		})
	}
}

func BenchmarkColorOver(b *testing.B) {
	under := RGB(0xffffff)
	cases := []struct {
		name string
		top  Color
	}{
		{"Opaque", RGB(0x2563eb)},
		{"Transparent", Transparent},
		{"Translucent", RGBA(0x2563eb, 0.45)},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var sink Color
			for b.Loop() {
				sink = tc.top.Over(under)
			}
			benchColorLookupSink = sink
		})
	}
}
