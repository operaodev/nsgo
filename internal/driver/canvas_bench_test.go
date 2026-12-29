package driver

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"unsafe"
)

// recordRealisticScene records ~4,500 drawing ops modeled on a dense dashboard
// or chart canvas: mostly path/primitive geometry, colors, transforms, fills
// and strokes, with occasional text labels, gradients, and dashed rules.
func recordRealisticScene(d *Drawing, grad *CanvasGradient) {
	// 25 grid/rule strokes with a dash (~150 ops)
	d.Save().SetStrokeColor(RGB(0xcccccc)).SetLineWidth(1).SetLineDash(4, 3)
	for i := range 25 {
		y := float32(i * 20)
		d.BeginPath().MoveTo(0, y).LineTo(800, y).Stroke()
	}
	d.SetLineDash().Restore()

	// 10 gradient bars (~70 ops)
	d.SetFillGradient(grad)
	for i := range 10 {
		x := float32(i * 70)
		d.BeginPath().RoundRect(x, 100, 50, 200, 4).Fill()
	}

	// 1,000 polyline path segments across 20 series (~1,080 ops)
	for s := range 20 {
		d.SetStrokeColor(RGB(uint32(0x224466 + s*0x080402))).SetLineWidth(1.5).BeginPath()
		d.MoveTo(0, float32(50+s*10))
		for p := 1; p < 50; p++ {
			d.LineTo(float32(p*16), float32(50+s*10+(p%7)*5))
		}
		d.Stroke()
	}

	// 600 data points as arcs/rects (~3,000 ops: BeginPath + Arc/Rect + Fill/Stroke + SetFillColor)
	for i := range 600 {
		x := float32((i % 40) * 20)
		y := float32((i / 40) * 30)
		d.SetFillColor(RGB(uint32(0x112233 + i))).BeginPath()
		if i%2 == 0 {
			d.Arc(x, y, 4, 0, 6.2831855, false)
		} else {
			d.Rect(x-3, y-3, 6, 6)
		}
		d.Fill()
	}

	// 40 text labels (~120 ops)
	font := Font{Family: "Inter", Size: 12, Weight: FontWeightNormal}
	d.SetFillColor(RGB(0x111111))
	for i := range 40 {
		d.FillText("42.5%", float32(i*20), 20, font)
	}
}

func TestDrawOpSize(t *testing.T) {
	if got := unsafe.Sizeof(DrawOp{}); got > 56 {
		t.Fatalf("unsafe.Sizeof(DrawOp{}) = %d bytes, want <= 56", got)
	}
}

func BenchmarkDrawingAlloc4500Ops(b *testing.B) {
	grad := CanvasLinear(0, 0, 0, 200,
		GradientStop{Offset: 0, Color: RGB(0x2563eb)},
		GradientStop{Offset: 1, Color: RGB(0x60a5fa)},
	)
	probe := &Drawing{}
	recordRealisticScene(probe, grad)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		d := &Drawing{}
		recordRealisticScene(d, grad)
	}
	b.ReportMetric(float64(unsafe.Sizeof(DrawOp{})), "B/DrawOp")
	b.ReportMetric(float64(len(probe.Ops)), "ops/drawing")
}

func BenchmarkDrawingResetAndRecord4500Ops(b *testing.B) {
	grad := CanvasLinear(0, 0, 0, 200,
		GradientStop{Offset: 0, Color: RGB(0x2563eb)},
		GradientStop{Offset: 1, Color: RGB(0x60a5fa)},
	)
	d := &Drawing{}
	recordRealisticScene(d, grad)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		d.Reset()
		recordRealisticScene(d, grad)
	}
	b.ReportMetric(float64(unsafe.Sizeof(DrawOp{})), "B/DrawOp")
	b.ReportMetric(float64(len(d.Ops)), "ops/drawing")
}

func BenchmarkDrawingReplay4500Ops(b *testing.B) {
	grad := CanvasLinear(0, 0, 0, 200,
		GradientStop{Offset: 0, Color: RGB(0x2563eb)},
		GradientStop{Offset: 1, Color: RGB(0x60a5fa)},
	)
	d := &Drawing{}
	recordRealisticScene(d, grad)
	ops := make([]DrawOp, len(d.Ops))
	copy(ops, d.Ops)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, _ = CanvasDamage(d, d.Ops, ops)
	}
	b.ReportMetric(float64(unsafe.Sizeof(DrawOp{})), "B/DrawOp")
	b.ReportMetric(float64(len(d.Ops)), "ops/drawing")
}

func recordPurePathScene(d *Drawing) {
	// 150 paths x 30 ops each (~4,500 pure path ops)
	for s := range 150 {
		y := float32(s * 5)
		d.BeginPath().MoveTo(0, y)
		for p := 1; p <= 25; p++ {
			d.LineTo(float32(p*10), y+float32(p%5))
		}
		d.QuadTo(260, y+4, 270, y).ClosePath().Stroke()
	}
}

func BenchmarkDrawingPurePath4500Ops(b *testing.B) {
	d := &Drawing{}
	recordPurePathScene(d)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		d.Reset()
		recordPurePathScene(d)
	}
	b.ReportMetric(float64(unsafe.Sizeof(DrawOp{})), "B/DrawOp")
	b.ReportMetric(float64(len(d.Ops)), "ops/drawing")
}

func BenchmarkDrawingRoundRectAndFillText(b *testing.B) {
	metrics := &TextMetricsCache{}
	d := NewDrawingWithMetrics(nil, metrics)
	font := Font{Family: "Inter", Size: 12, Weight: FontWeightNormal}
	draw := func() {
		d.Reset()
		d.SetTextAlign(TextAlignCenter).SetTextBaseline(BaselineMiddle)
		for i := range 50 {
			x := float32((i % 10) * 80)
			y := float32((i / 10) * 32)
			d.SetFillColor(RGB(0x1f2937)).BeginPath().RoundRect(x, y, 72, 24, 6).Fill()
			d.SetFillColor(RGB(0xffffff)).FillText("Label", x+36, y+12, font)
		}
	}
	draw()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		draw()
	}
}

const benchSmallIconPath = "M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5M12 22a10 10 0 1 0-10-10c0 2.5 1.25 4.75 3.125 6.25s4.375 2.5 6.875 3.75z"

func makeBenchSVGPath(subpaths, segsPerSubpath int) string {
	var sb strings.Builder
	for s := range subpaths {
		baseX := float64(s * 120)
		baseY := float64((s % 5) * 80)
		fmt.Fprintf(&sb, "M%.2f %.2f", baseX, baseY)
		for i := range segsPerSubpath {
			switch i % 6 {
			case 0:
				fmt.Fprintf(&sb, "c%.2f %.2f %.2f %.2f %.2f %.2f",
					12.5, -8.25, 24.75, 14.5, 36.25, -4.125)
			case 1:
				fmt.Fprintf(&sb, "s%.2f %.2f %.2f %.2f",
					15.5, -12.25, 28.0, 6.5)
			case 2:
				fmt.Fprintf(&sb, "q%.2f %.2f %.2f %.2f",
					-9.5, 18.75, 14.25, 9.5)
			case 3:
				fmt.Fprintf(&sb, "l%.2f %.2fh%.2fv%.2f",
					8.5, -6.25, 11.75, -9.5)
			case 4:
				fmt.Fprintf(&sb, "a12.5 8.25 15 0 1 %.2f %.2f",
					16.5, 7.25)
			case 5:
				fmt.Fprintf(&sb, "t%.2f %.2f", -7.5, 13.25)
			}
		}
		sb.WriteByte('z')
	}
	return sb.String()
}

func recordProceduralPath(p *Path, groups int) {
	for i := range groups {
		x := float32(i * 10)
		y := float32((i % 7) * 8)
		p.MoveTo(x, y).
			LineTo(x+12, y+4).
			LineTo(x+24, y-3).
			QuadTo(x+30, y+10, x+36, y+2).
			CubicTo(x+40, y-8, x+48, y+12, x+54, y).
			ClosePath()
	}
}

func BenchmarkParsePath(b *testing.B) {
	cases := []struct {
		name string
		data string
	}{
		{"SmallIcon", benchSmallIconPath},
		{"GlyphOutline", makeBenchSVGPath(4, 15)},
		{"DiagramLarge", makeBenchSVGPath(25, 20)},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			probe, err := ParsePath(tc.data)
			if err != nil {
				b.Fatalf("ParsePath(%s): %v", tc.name, err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.data)))
			b.ResetTimer()
			var sink *Path
			for range b.N {
				p, err := ParsePath(tc.data)
				if err != nil {
					b.Fatal(err)
				}
				sink = p
			}
			_ = sink
			b.ReportMetric(float64(len(probe.ops)), "ops")
		})
	}
}

func BenchmarkPathBuild(b *testing.B) {
	// 84 groups * 6 ops = 504 ops
	const groups = 84
	const totalOps = groups * 6
	b.Run("NoGrow", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sink *Path
		for range b.N {
			p := &Path{}
			recordProceduralPath(p, groups)
			sink = p
		}
		_ = sink
	})
	b.Run("Grow", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sink *Path
		for range b.N {
			p := (&Path{}).Grow(totalOps)
			recordProceduralPath(p, groups)
			sink = p
		}
		_ = sink
	})
	b.Run("ReuseReset", func(b *testing.B) {
		p := (&Path{}).Grow(totalOps)
		recordProceduralPath(p, groups)
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			p.Reset()
			recordProceduralPath(p, groups)
		}
	})
}

func BenchmarkPathRoundRectCorners(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink *Path
	for range b.N {
		p := &Path{}
		p.RoundRectCorners(10, 20, 120, 60, 8, 12, 6, 10)
		sink = p
	}
	_ = sink
}

func BenchmarkPathEllipseArc(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	var sink *Path
	for range b.N {
		p := &Path{}
		p.EllipseArc(50, 50, 40, 25, 0.3, 0, 2*math.Pi, false)
		sink = p
	}
	_ = sink
}

func BenchmarkPathAddPath(b *testing.B) {
	src := &Path{}
	recordProceduralPath(src, 34) // 204 ops
	b.ReportAllocs()
	b.ResetTimer()
	var sink *Path
	for range b.N {
		dst := &Path{}
		for range 5 {
			dst.AddPath(src)
		}
		sink = dst
	}
	_ = sink
}

func BenchmarkPathAddPathGrow(b *testing.B) {
	src := &Path{}
	recordProceduralPath(src, 34) // 204 ops
	b.ReportAllocs()
	b.ResetTimer()
	var sink *Path
	for range b.N {
		dst := (&Path{}).Grow(5 * len(src.ops))
		for range 5 {
			dst.AddPath(src)
		}
		sink = dst
	}
	_ = sink
}

func BenchmarkPathMeasure(b *testing.B) {
	base := &Path{}
	recordProceduralPath(base, 34) // 204 ops
	total := base.Length()

	b.Run("LengthCold", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sink float32
		for range b.N {
			p := &Path{ops: base.ops}
			sink = p.Length()
		}
		_ = sink
	})

	b.Run("PointAt", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sx, sy float32
		for range b.N {
			for i := range 32 {
				x, y := base.PointAt(total * float32(i) / 31)
				sx += x
				sy += y
			}
		}
		_, _ = sx, sy
	})

	b.Run("Segments", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var count int
		for range b.N {
			for range base.Segments() {
				count++
			}
		}
		_ = count
	})

	b.Run("Trim", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		var sink *Path
		for range b.N {
			sink = base.Trim(total*0.2, total*0.8)
		}
		_ = sink
	})
}
