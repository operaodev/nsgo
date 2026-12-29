package driver

import "testing"

var benchGradientPaintSink GradientPaint

func BenchmarkGradientPaint(b *testing.B) {
	size := Size{Width: 320, Height: 64}
	cases := []struct {
		name string
		g    Gradient
	}{
		{
			name: "Oklab2Stop",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 135,
				Space: ColorSpaceOklab,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb)},
					{Color: RGB(0xf97316)},
				},
			},
		},
		{
			name: "OklabAlphaFade",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 180,
				Space: ColorSpaceOklab,
				Stops: []ColorStop{
					{Color: RGBA(0x2563eb, 0.12)},
					{Color: Transparent},
				},
			},
		},
		{
			name: "OklabSameRGBFade",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 180,
				Space: ColorSpaceOklab,
				Stops: []ColorStop{
					{Color: RGBA(0x2563eb, 0.85)},
					{Color: RGBA(0x2563eb, 0.15)},
				},
			},
		},
		{
			name: "Oklch3Stop",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 90,
				Space: ColorSpaceOklch,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb)},
					{Color: RGB(0x10b981)},
					{Color: RGB(0xec4899)},
				},
			},
		},
		{
			name: "SRGB2Stop",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 90,
				Space: ColorSpaceSRGB,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb)},
					{Color: RGB(0xf97316)},
				},
			},
		},
		{
			name: "LinearSRGB2Stop",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 90,
				Space: ColorSpaceLinearSRGB,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb)},
					{Color: RGB(0xf97316)},
				},
			},
		},
		{
			name: "RepeatingLinear",
			g: Gradient{
				Kind:      GradientLinear,
				Angle:     45,
				Repeating: true,
				Space:     ColorSpaceOklab,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb), At: Pct(0)},
					{Color: RGB(0x2563eb), At: Pct(10)},
					{Color: RGB(0xf97316), At: Pct(10)},
					{Color: RGB(0xf97316), At: Pct(20)},
				},
			},
		},
		{
			name: "OutOfRangeOffsets",
			g: Gradient{
				Kind:  GradientLinear,
				Angle: 90,
				Space: ColorSpaceOklab,
				Stops: []ColorStop{
					{Color: RGB(0x2563eb), At: Pct(-25)},
					{Color: RGB(0xf97316), At: Pct(125)},
				},
			},
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var sink GradientPaint
			for b.Loop() {
				sink, _ = tc.g.Paint(size)
			}
			benchGradientPaintSink = sink
		})
	}
}
