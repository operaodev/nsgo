package windows

import (
	"reflect"
	"testing"
)

func TestAppendTextRangeCoalescesAdjacentAndOutOfOrder(t *testing.T) {
	var r []textRange
	r = appendTextRange(r, 0, 3)
	r = appendTextRange(r, 3, 2)
	if want := []textRange{{0, 5}}; !reflect.DeepEqual(r, want) {
		t.Fatalf("sequential coalesce = %+v, want %+v", r, want)
	}

	// Out-of-order (bidi drawing order) ranges that bridge an earlier gap must collapse into one range.
	var bidi []textRange
	bidi = appendTextRange(bidi, 0, 2)
	bidi = appendTextRange(bidi, 5, 3)
	bidi = appendTextRange(bidi, 2, 3)
	if want := []textRange{{0, 8}}; !reflect.DeepEqual(bidi, want) {
		t.Fatalf("bridged bidi ranges = %+v, want %+v", bidi, want)
	}

	// Zero-length range is ignored.
	if got := appendTextRange(bidi, 10, 0); !reflect.DeepEqual(got, []textRange{{0, 8}}) {
		t.Fatalf("zero-length append = %+v", got)
	}
}

func TestPlanHybridGlyphRun(t *testing.T) {
	t.Run("all-color-returns-nil", func(t *testing.T) {
		got := planHybridGlyphRun(2, []float32{20, 20}, false, []bool{true, true}, 0, []uint16{0, 0, 1, 1})
		if got != nil {
			t.Fatalf("all-color plan = %+v, want nil", got)
		}
	})

	t.Run("prefix-monochrome-before-ligated-emoji", func(t *testing.T) {
		// "Go 👍🏽": 3 ASCII chars (glyphs 0,1,2) + 4 UTF-16 units for 👍🏽 ligated to color glyph 3.
		adv := []float32{14.5, 12.25, 6.0, 32.0}
		color := []bool{false, false, false, true}
		clusters := []uint16{0, 1, 2, 3, 3, 3, 3}
		got := planHybridGlyphRun(4, adv, false, color, 10, clusters)
		want := []glyphOutlineSlice{{start: 0, count: 3, dx: 0, textStart: 10, textLen: 3}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("emoji-then-monochrome-and-interleaved", func(t *testing.T) {
		// "👍🏽 Go !": glyph 0 color (4 UTF-16 units), glyphs 1..3 mono (" Go"), glyph 4 color (2 UTF-16 units), glyph 5 mono ("!").
		adv := []float32{32.0, 6.0, 14.5, 12.25, 28.0, 5.0}
		color := []bool{true, false, false, false, true, false}
		clusters := []uint16{0, 0, 0, 0, 1, 2, 3, 4, 4, 5}
		got := planHybridGlyphRun(6, adv, false, color, 4, clusters)
		want := []glyphOutlineSlice{
			{start: 1, count: 3, dx: 32.0, textStart: 8, textLen: 3},
			{start: 5, count: 1, dx: 32.0 + 6.0 + 14.5 + 12.25 + 28.0, textStart: 13, textLen: 1},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("rtl-advances-move-left", func(t *testing.T) {
		adv := []float32{24.0, 10.0, 12.0}
		color := []bool{true, false, false}
		clusters := []uint16{0, 0, 1, 2}
		got := planHybridGlyphRun(3, adv, true, color, 0, clusters)
		want := []glyphOutlineSlice{{start: 1, count: 2, dx: -24.0, textStart: 2, textLen: 2}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("rtl plan = %+v, want %+v", got, want)
		}
	})

	t.Run("mixed-multi-glyph-cluster-stays-on-directwrite", func(t *testing.T) {
		// Cluster 0 maps to glyphs [0, 2) where glyph 0 is color and glyph 1 is monochrome;
		// cluster 1 maps to glyph [2, 3) which is monochrome.
		adv := []float32{16.0, 4.0, 11.0}
		color := []bool{true, false, false}
		clusters := []uint16{0, 0, 2}
		got := planHybridGlyphRun(3, adv, false, color, 0, clusters)
		want := []glyphOutlineSlice{{start: 2, count: 1, dx: 20.0, textStart: 2, textLen: 1}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("multi-glyph cluster plan = %+v, want %+v", got, want)
		}
	})

	t.Run("declines-invalid-or-non-monotonic-clusters", func(t *testing.T) {
		adv := []float32{10, 20}
		color := []bool{false, true}
		if got := planHybridGlyphRun(2, nil, false, color, 0, []uint16{0, 1}); got != nil {
			t.Fatalf("nil advances should decline, got %+v", got)
		}
		if got := planHybridGlyphRun(2, adv, false, color, 0, []uint16{1, 0}); got != nil {
			t.Fatalf("non-monotonic clusters should decline, got %+v", got)
		}
		if got := planHybridGlyphRun(2, adv, false, color, 0, []uint16{0, 2}); got != nil {
			t.Fatalf("out-of-range cluster index should decline, got %+v", got)
		}
	})
}
