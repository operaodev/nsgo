package driver

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestPathGrow(t *testing.T) {
	p := &Path{}
	if got := p.Grow(0); got != p {
		t.Fatal("Grow(0) did not return receiver")
	}
	if cap(p.ops) != 0 {
		t.Fatalf("Grow(0) allocated cap = %d, want 0", cap(p.ops))
	}
	if got := p.Grow(-10); got != p {
		t.Fatal("Grow(-10) did not return receiver")
	}
	if cap(p.ops) != 0 {
		t.Fatalf("Grow(-10) allocated cap = %d, want 0", cap(p.ops))
	}

	if got := p.Grow(64); got != p {
		t.Fatal("Grow(64) did not return receiver")
	}
	if cap(p.ops) < 64 {
		t.Fatalf("cap(p.ops) = %d after Grow(64), want >= 64", cap(p.ops))
	}
	p.MoveTo(0, 0).LineTo(10, 0)
	firstElem := &p.ops[0]
	capBefore := cap(p.ops)

	// Grow within existing spare capacity must not reallocate.
	p.Grow(capBefore - len(p.ops))
	if &p.ops[0] != firstElem || cap(p.ops) != capBefore {
		t.Fatal("Grow reallocated when spare capacity was already sufficient")
	}
	if got := p.Length(); got != 10 {
		t.Fatalf("Length = %v, want 10", got)
	}

	// Growing beyond current capacity preserves ops and cached measurement.
	p.Grow(256)
	if cap(p.ops) < len(p.ops)+256 {
		t.Fatalf("cap(p.ops) = %d, want >= %d", cap(p.ops), len(p.ops)+256)
	}
	if got := p.Length(); got != 10 {
		t.Fatalf("Length after Grow = %v, want 10", got)
	}
	if x, y := p.PointAt(5); x != 5 || y != 0 {
		t.Fatalf("PointAt(5) = (%v, %v), want (5, 0)", x, y)
	}
	if got := len(slices.Collect(p.Segments())); got != 2 {
		t.Fatalf("len(Segments) = %d, want 2", got)
	}

	// Building into a pre-grown path performs zero allocations.
	p.Reset()
	if allocs := testing.AllocsPerRun(50, func() {
		p.Reset()
		p.MoveTo(0, 0)
		for i := 1; i <= 100; i++ {
			p.LineTo(float32(i), float32(i))
		}
		p.ClosePath()
	}); allocs != 0 {
		t.Fatalf("rebuilding after Grow+Reset allocated %.2f times, want 0", allocs)
	}
}

func TestPathResetInvalidatesMeasureAndTrack(t *testing.T) {
	// Reset on empty path is a no-op and returns receiver.
	p := &Path{}
	if got := p.Reset(); got != p {
		t.Fatal("Reset did not return receiver")
	}

	// Build a 2-op path and populate both measure and track caches.
	p.Grow(16).MoveTo(0, 0).LineTo(10, 0)
	if got := p.Length(); got != 10 {
		t.Fatalf("initial Length = %v, want 10", got)
	}
	if x, y := p.PointAt(5); x != 5 || y != 0 {
		t.Fatalf("initial PointAt(5) = (%v, %v), want (5, 0)", x, y)
	}
	if dx, dy := p.TangentAt(5); dx != 1 || dy != 0 {
		t.Fatalf("initial TangentAt(5) = (%v, %v), want (1, 0)", dx, dy)
	}
	if segs := slices.Collect(p.Segments()); len(segs) != 2 {
		t.Fatalf("initial Segments len = %d, want 2", len(segs))
	}
	_ = p.tracked()
	capBefore := cap(p.ops)

	// Reset must keep backing capacity, clear ops, and invalidate cached measure/track.
	if got := p.Reset(); got != p {
		t.Fatal("Reset did not return receiver")
	}
	if len(p.ops) != 0 || cap(p.ops) != capBefore {
		t.Fatalf("after Reset: len=%d cap=%d, want len=0 cap=%d", len(p.ops), cap(p.ops), capBefore)
	}
	if got := p.Length(); got != 0 {
		t.Fatalf("Length after Reset = %v, want 0", got)
	}
	if segs := slices.Collect(p.Segments()); len(segs) != 0 {
		t.Fatalf("Segments after Reset = %v, want empty", segs)
	}

	// Rebuild with the EXACT same op count (2 ops) so a stale p.measure.n == len(p.ops) check would fail.
	p.MoveTo(0, 0).LineTo(0, 25)
	if got := p.Length(); got != 25 {
		t.Fatalf("Length after Reset+rebuild = %v, want 25", got)
	}
	if x, y := p.PointAt(10); x != 0 || y != 10 {
		t.Fatalf("PointAt(10) after Reset+rebuild = (%v, %v), want (0, 10)", x, y)
	}
	if dx, dy := p.TangentAt(10); dx != 0 || dy != 1 {
		t.Fatalf("TangentAt(10) after Reset+rebuild = (%v, %v), want (0, 1)", dx, dy)
	}
	segs := slices.Collect(p.Segments())
	wantSegs := []PathSegment{{Kind: PathMoveTo, X: 0, Y: 0}, {Kind: PathLineTo, X: 0, Y: 25}}
	if !slices.Equal(segs, wantSegs) {
		t.Fatalf("Segments after Reset+rebuild = %v, want %v", segs, wantSegs)
	}
	trimmed := p.Trim(5, 15)
	if got := trimmed.Length(); got != 10 {
		t.Fatalf("Trim(5, 15).Length after Reset+rebuild = %v, want 10", got)
	}

	// Track invalidation: ArcTo and EllipseArc after Reset must behave as on an empty path (start with MoveTo).
	p.Reset().MoveTo(0, 0).LineTo(50, 0).ArcTo(100, 0, 100, 50, 10)
	p.Reset().ArcTo(30, 40, 80, 40, 10)
	if len(p.ops) != 1 || p.ops[0].Kind != DrawMoveTo || p.ops[0].X != 30 || p.ops[0].Y != 40 {
		t.Fatalf("ArcTo after Reset = %+v, want single MoveTo(30, 40)", p.ops)
	}
	p.Reset().EllipseArc(10, 20, 5, 5, 0, 0, math.Pi, false)
	if len(p.ops) == 0 || p.ops[0].Kind != DrawMoveTo {
		t.Fatalf("EllipseArc after Reset started with %+v, want MoveTo", p.ops)
	}
}

func TestPathPointAtZeroLengthPieces(t *testing.T) {
	// Zero-length pieces at start, middle, and end verify binary search parity in pathMeasure.at.
	p := (&Path{}).
		MoveTo(0, 0).
		LineTo(0, 0).  // len 0 at start
		LineTo(10, 0). // len 10: [0, 10]
		LineTo(10, 0). // len 0 in middle
		LineTo(20, 0). // len 10: [10, 20]
		LineTo(20, 0)  // len 0 at end
	if got := p.Length(); got != 20 {
		t.Fatalf("Length = %v, want 20", got)
	}
	checkPoint(t, p, 0, 0, 0)
	checkPoint(t, p, 5, 5, 0)
	checkPoint(t, p, 10, 10, 0)
	checkPoint(t, p, 15, 15, 0)
	checkPoint(t, p, 20, 20, 0)
	checkPoint(t, p, 30, 20, 0)

	// Path with only zero-length pieces.
	zero := (&Path{}).MoveTo(7, 8).LineTo(7, 8).LineTo(7, 8)
	if got := zero.Length(); got != 0 {
		t.Fatalf("zero Length = %v, want 0", got)
	}
	checkPoint(t, zero, 0, 7, 8)
	checkPoint(t, zero, 5, 7, 8)
}

func TestSVGScannerNumberParity(t *testing.T) {
	cases := []string{
		"0", "-0", "+0", "0.0", "-0.0", "+0.0",
		"1", "-1", "+1", "42", "-42",
		".5", "-.5", "+.5", "5.", "-5.", "+5.",
		"0.1", "0.2", "0.3", "12.345", "-123.456",
		"0.0000000001", "0.00000000001", "-0.0000000001",
		"16777215", "16777216", "16777217", "1677721.5", "1677721.6",
		"99999999", "-99999999", "12345678901234567890",
		"00000000.125", "1.50000000000", "3.141592653589793",
		"1e5", "1E-5", "-2.5e+3", ".5e2", "1e38",
		"1e39", "1e-50", // out-of-range for float32
	}
	for _, s := range cases {
		sc := svgScanner{s: s}
		got, ok := sc.number()
		want64, err := strconv.ParseFloat(s, 32)
		wantOK := err == nil
		if ok != wantOK {
			t.Errorf("number(%q): ok=%v, want %v (err=%v)", s, ok, wantOK, err)
			continue
		}
		if ok {
			if sc.i != len(s) {
				t.Errorf("number(%q): consumed %d bytes, want %d", s, sc.i, len(s))
			}
			want := float32(want64)
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Errorf("number(%q) = %v (0x%08x), want %v (0x%08x)",
					s, got, math.Float32bits(got), want, math.Float32bits(want))
			}
		} else if sc.i != 0 {
			t.Errorf("number(%q) failed but moved i to %d", s, sc.i)
		}
	}

	// Deterministic sweep across mantissa/scale boundaries around 2^24 and 10^10.
	var sb strings.Builder
	for _, sign := range []string{"", "-"} {
		for _, mant := range []uint64{0, 1, 7, 123, 999999, 1<<24 - 2, 1<<24 - 1, 1 << 24, 1<<24 + 1, 99999999} {
			for frac := 0; frac <= 12; frac++ {
				sb.Reset()
				sb.WriteString(sign)
				digits := strconv.FormatUint(mant, 10)
				if frac == 0 {
					sb.WriteString(digits)
				} else if len(digits) <= frac {
					sb.WriteString("0.")
					for range frac - len(digits) {
						sb.WriteByte('0')
					}
					sb.WriteString(digits)
				} else {
					cut := len(digits) - frac
					sb.WriteString(digits[:cut])
					sb.WriteByte('.')
					sb.WriteString(digits[cut:])
				}
				s := sb.String()
				sc := svgScanner{s: s}
				got, ok := sc.number()
				want64, err := strconv.ParseFloat(s, 32)
				if ok != (err == nil) {
					t.Fatalf("number(%q): ok=%v, want %v", s, ok, err == nil)
				}
				if ok && math.Float32bits(got) != math.Float32bits(float32(want64)) {
					t.Fatalf("number(%q) = %v (0x%08x), want %v (0x%08x)",
						s, got, math.Float32bits(got), float32(want64), math.Float32bits(float32(want64)))
				}
			}
		}
	}

	// Compact SVG adjacency and unit suffixes.
	sc := svgScanner{s: " , -12.5-3.4.5"}
	wantSeq := []float32{-12.5, -3.4, 0.5}
	for i, w := range wantSeq {
		got, ok := sc.number()
		if !ok || got != w {
			t.Fatalf("compact[%d] = (%v, %v), want (%v, true)", i, got, ok, w)
		}
	}
	sc = svgScanner{s: "10em"}
	if got, ok := sc.number(); !ok || got != 10 || sc.s[sc.i:] != "em" {
		t.Fatalf("10em: got=(%v, %v), rest=%q", got, ok, sc.s[sc.i:])
	}
	sc = svgScanner{s: "1e+foo"}
	if got, ok := sc.number(); !ok || got != 1 || sc.s[sc.i:] != "e+foo" {
		t.Fatalf("1e+foo: got=(%v, %v), rest=%q", got, ok, sc.s[sc.i:])
	}
	for _, invalid := range []string{"", "   ", ".", "+", "-", "+.", "-.", "L10"} {
		sc = svgScanner{s: invalid}
		if _, ok := sc.number(); ok {
			t.Errorf("number(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestParsePathEdgeCases(t *testing.T) {
	// Empty / whitespace-only path data allocates nothing and produces empty path.
	for _, d := range []string{"", "   \t\n\r, "} {
		p, err := ParsePath(d)
		if err != nil {
			t.Fatalf("ParsePath(%q): %v", d, err)
		}
		if len(p.ops) != 0 || cap(p.ops) != 0 {
			t.Fatalf("ParsePath(%q): len=%d cap=%d, want 0/0", d, len(p.ops), cap(p.ops))
		}
	}

	// Compact syntax: implicit L after M, jammed signs/dots, compact arc flags "01".
	p, err := ParsePath("M0 0 10 0 10 10z M0 0l10-5.5.5-2.5A10 10 0 0110 10S20 20 30 10Q35 0 40 10T50 10H60V20z")
	if err != nil {
		t.Fatalf("ParsePath compact: %v", err)
	}
	if len(p.ops) < 12 {
		t.Fatalf("expected >= 12 ops, got %d", len(p.ops))
	}
	if p.ops[0] != (DrawOp{Kind: DrawMoveTo, X: 0, Y: 0}) ||
		p.ops[1] != (DrawOp{Kind: DrawLineTo, X: 10, Y: 0}) ||
		p.ops[2] != (DrawOp{Kind: DrawLineTo, X: 10, Y: 10}) ||
		p.ops[3] != (DrawOp{Kind: DrawClosePath}) {
		t.Fatalf("first subpath ops = %+v", p.ops[:4])
	}

	// Smooth cubic S/s and smooth quad T/t reflection vs non-curve predecessor.
	sPath := MustParsePath("M 0 0 C 1 2 3 4 10 0 S 17 4 20 0 M 0 0 L 10 0 S 17 4 20 0")
	// First S reflects (3, 4) across (10, 0) -> (17, -4).
	if op := sPath.ops[2]; op.Kind != DrawCubicTo || op.X1 != 17 || op.Y1 != -4 {
		t.Fatalf("reflected S = %+v, want X1=17 Y1=-4", op)
	}
	// Second S follows L -> first control point is current point (10, 0).
	if op := sPath.ops[5]; op.Kind != DrawCubicTo || op.X1 != 10 || op.Y1 != 0 {
		t.Fatalf("unpaired S = %+v, want X1=10 Y1=0", op)
	}

	tPath := MustParsePath("M 0 0 Q 5 10 10 0 T 20 0 M 0 0 L 10 0 T 20 0")
	if op := tPath.ops[2]; op.Kind != DrawQuadTo || op.X1 != 15 || op.Y1 != -10 {
		t.Fatalf("reflected T = %+v, want X1=15 Y1=-10", op)
	}
	if op := tPath.ops[5]; op.Kind != DrawQuadTo || op.X1 != 10 || op.Y1 != 0 {
		t.Fatalf("unpaired T = %+v, want X1=10 Y1=0", op)
	}

	// Error cases.
	for _, bad := range []string{
		"X 0 0",
		"10 20",
		"M 10",
		"M 0 0 L",
		"M 0 0 H",
		"M 0 0 V",
		"M 0 0 C 1 2 3",
		"M 0 0 A 10 10 0 2 0 10 10",
		"M 0 0 A 10 10 0 0 2 10 10",
		fmt.Sprintf("M 0 0 %s", strings.Repeat("1", 50)),
	} {
		if _, err := ParsePath(bad); err == nil {
			t.Errorf("ParsePath(%q) succeeded, want error", bad)
		}
	}
}
