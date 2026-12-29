package colorspace

import (
	"image"
	"testing"
)

var (
	benchRGBSink RGB
	benchHCTSink HCT
)

func BenchmarkLChRGB(b *testing.B) {
	b.Run("InGamut", func(b *testing.B) {
		c := LCh{L: 0.62, C: 0.08, H: 250}
		b.ReportAllocs()
		var sink RGB
		for b.Loop() {
			sink = c.RGB()
		}
		benchRGBSink = sink
	})
	b.Run("OutOfGamut", func(b *testing.B) {
		c := LCh{L: 0.7, C: 0.4, H: 150}
		b.ReportAllocs()
		var sink RGB
		for b.Loop() {
			sink = c.RGB()
		}
		benchRGBSink = sink
	})
}

func BenchmarkRGBHCT(b *testing.B) {
	c := RGB{0.145, 0.388, 0.922}
	b.ReportAllocs()
	var sink HCT
	for b.Loop() {
		sink = c.HCT()
	}
	benchHCTSink = sink
}

func BenchmarkHCTRGB(b *testing.B) {
	b.Run("InGamut", func(b *testing.B) {
		c := HCT{H: 250, C: 42, T: 55}
		b.ReportAllocs()
		var sink RGB
		for b.Loop() {
			sink = c.RGB()
		}
		benchRGBSink = sink
	})
	b.Run("OutOfGamut", func(b *testing.B) {
		c := HCT{H: 150, C: 200, T: 65}
		b.ReportAllocs()
		var sink RGB
		for b.Loop() {
			sink = c.RGB()
		}
		benchRGBSink = sink
	})
}

func BenchmarkExpandVideoRange(b *testing.B) {
	img := image.NewYCbCr(image.Rect(0, 0, 1920, 1080), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = byte(16 + (i % 220))
	}
	for i := range img.Cb {
		img.Cb[i] = byte(16 + (i % 225))
		img.Cr[i] = byte(16 + ((i * 7) % 225))
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(img.Y) + len(img.Cb) + len(img.Cr)))
	for b.Loop() {
		ExpandVideoRange(img)
	}
}
