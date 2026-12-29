package colorspace

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func refLChRGB(c LCh) RGB {
	c.L = min(max(c.L, 0), 1)
	c.C = max(c.C, 0)
	if rgb := c.Lab().RGB(); rgb.InGamut() {
		return rgb.Clamped()
	}
	low, high := 0.0, min(c.C, 0.5)
	for range 24 {
		mid := (low + high) / 2
		if (LCh{c.L, mid, c.H}).Lab().RGB().InGamut() {
			low = mid
		} else {
			high = mid
		}
	}
	return LCh{c.L, low, c.H}.Lab().RGB().Clamped()
}

func TestLChRGBBitExactParity(t *testing.T) {
	ls := []float64{-0.1, 0, 0.05, 0.3, 0.5, 0.7, 0.9, 0.999999, 1, 1.2}
	cs := []float64{-0.05, 0, 0.02, 0.1, 0.2, 0.35, 0.5, 1e6, math.Inf(1)}
	hs := []float64{-45, 0, 29, 110, 150, 220, 260, 325, 360, 410}
	for _, l := range ls {
		for _, ch := range cs {
			for _, h := range hs {
				in := LCh{L: l, C: ch, H: h}
				got := in.RGB()
				want := refLChRGB(in)
				for i := range 3 {
					if math.Float64bits(got[i]) != math.Float64bits(want[i]) {
						t.Fatalf("LCh%+v.RGB()[%d] = %x, want %x", in, i, math.Float64bits(got[i]), math.Float64bits(want[i]))
					}
				}
			}
		}
	}
	// Verify linearChannelInGamut across boundary values around 0 and 1.
	for _, v := range []float64{
		math.NaN(), math.Inf(-1), math.Inf(1),
		-1e-3, -gamutEpsilon / 12.92 * 1.0001, -gamutEpsilon / 12.92, -gamutEpsilon / 12.92 * 0.9999,
		0, 0.0031308, 0.5, 1.0,
		1.0 + 1e-7, 1.0 + 2e-6, 1.0 + 2.4e-6, 1.0 + 2.5e-6, 1.00001, 1.00002, 2.0,
	} {
		d := Delinearize(v)
		want := d >= -gamutEpsilon && d <= 1+gamutEpsilon
		if got := linearChannelInGamut(v); got != want {
			t.Fatalf("linearChannelInGamut(%g) = %v, want %v (Delinearize=%g)", v, got, want, d)
		}
	}
}

func TestExpandVideoRangeUnrolledParity(t *testing.T) {
	refRemap := func(src []byte, lut [256]byte) []byte {
		out := make([]byte, len(src))
		for i, v := range src {
			out[i] = lut[v]
		}
		return out
	}
	for _, size := range [][2]int{{1, 1}, {3, 5}, {7, 7}, {8, 8}, {9, 9}, {15, 17}, {33, 19}} {
		img := image.NewYCbCr(image.Rect(0, 0, size[0], size[1]), image.YCbCrSubsampleRatio420)
		for i := range img.Y {
			img.Y[i] = byte((i*37 + 13) & 0xff)
		}
		for i := range img.Cb {
			img.Cb[i] = byte((i*53 + 7) & 0xff)
			img.Cr[i] = byte((i*97 + 29) & 0xff)
		}
		wantY := refRemap(img.Y, videoLuma)
		wantCb := refRemap(img.Cb, videoChroma)
		wantCr := refRemap(img.Cr, videoChroma)
		ExpandVideoRange(img)
		if !bytes.Equal(img.Y, wantY) || !bytes.Equal(img.Cb, wantCb) || !bytes.Equal(img.Cr, wantCr) {
			t.Fatalf("size %v mismatch after ExpandVideoRange", size)
		}
	}
}
