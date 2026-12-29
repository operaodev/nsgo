//go:build linux && !android

package linux

import (
	"bytes"
	"image"
	"math"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/canvastest"
)

var (
	testColorFontOnce sync.Once
	testColorFontErr  error
)

const testColorFontFamily = "NSGoTestColor"

// ensureTestColorFont registers a self-contained COLR+CPAL v0 font based on
// Go Regular where 'O' is a two-layer color glyph (orange-yellow 'O' with a
// blue 'X' overlay) and 'H' stays monochrome. That lets color-glyph tests run
// even in minimal Linux containers without system emoji fonts.
func ensureTestColorFont(t *testing.T) {
	t.Helper()
	testColorFontOnce.Do(func() {
		ttf, err := canvastest.ColorFont(goregular.TTF, testColorFontFamily, 'O')
		if err != nil {
			testColorFontErr = err
			return
		}
		testColorFontErr = (&window{}).RegisterFont(ttf)
	})
	if testColorFontErr != nil {
		t.Fatalf("register test color font: %v", testColorFontErr)
	}
}

func countRGBAPixels(img *image.RGBA, ptRect image.Rectangle, match func(r, g, b uint8) bool) int {
	r := image.Rect(
		ptRect.Min.X*canvastest.Scale, ptRect.Min.Y*canvastest.Scale,
		ptRect.Max.X*canvastest.Scale, ptRect.Max.Y*canvastest.Scale,
	).Intersect(img.Bounds())
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if match(c.R, c.G, c.B) {
				n++
			}
		}
	}
	return n
}

func isOrangeYellow(r, g, b uint8) bool { return r > 180 && g > 120 && b < 100 }
func isStrongBlue(r, g, b uint8) bool   { return b > 180 && r < 100 && g < 120 }
func isStrongRed(r, g, b uint8) bool    { return r > 180 && g < 80 && b < 80 }
func isStrongGreen(r, g, b uint8) bool  { return g > 150 && r < 100 && b < 100 }
func isColored(r, g, b uint8) bool      { return int(max(r, g, b))-int(min(r, g, b)) > 80 }

// TestCanvasPathFilledColorGlyphs verifies that Linux keeps OpenType color
// glyphs in color when filling text that would otherwise take the Cairo path
// branch (TextRenderingGeometricPrecision, gradients, and shadows), while still
// filling monochrome glyphs with the gradient/outlines and casting shadows.
func TestCanvasPathFilledColorGlyphs(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	ensureTestColorFont(t)
	w := &window{animator: driver.NewAnimator(nil), env: driver.Environment{PixelRatio: canvastest.Scale}}
	font := driver.Font{Family: testColorFontFamily, Size: 36}

	t.Run("geometric-precision", func(t *testing.T) {
		d := driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillColor(driver.RGB(0x000000)).
			FillText("O", 8, 44, font)
		img := playImage(w, d, 64, 60)
		box := image.Rect(4, 4, 56, 56)
		if n := countRGBAPixels(img, box, isOrangeYellow); n < 40 {
			t.Errorf("geometric-precision color glyph drew %d orange-yellow pixels, want >= 40", n)
		}
		if n := countRGBAPixels(img, box, isStrongBlue); n < 40 {
			t.Errorf("geometric-precision color glyph drew %d blue pixels, want >= 40", n)
		}
	})

	t.Run("gradient-preserves-color-and-monochrome", func(t *testing.T) {
		const split = 32
		grad := driver.CanvasLinear(0, split-20, 0, split+20,
			driver.GradientStop{Offset: 0, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0x0000ff)},
			driver.GradientStop{Offset: 1, Color: driver.RGB(0x0000ff)},
		)
		d := driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillGradient(grad).
			FillText("H", 8, split+12, font).
			FillText("O", 56, split+12, font)
		img := playImage(w, d, 120, 64)
		// Monochrome 'H' in the same hybrid font fills red above split, blue below.
		if n := countRGBAPixels(img, image.Rect(4, 4, 48, split-1), isStrongRed); n < 30 {
			t.Errorf("monochrome H above gradient split drew %d red pixels, want >= 30", n)
		}
		if n := countRGBAPixels(img, image.Rect(4, split+1, 48, 56), isStrongBlue); n < 30 {
			t.Errorf("monochrome H below gradient split drew %d blue pixels, want >= 30", n)
		}
		// Color glyph 'O' keeps its orange-yellow COLR layer instead of turning red.
		if n := countRGBAPixels(img, image.Rect(50, 4, 110, 56), isOrangeYellow); n < 40 {
			t.Errorf("gradient-filled color glyph drew %d orange-yellow pixels, want >= 40", n)
		}
		if n := countRGBAPixels(img, image.Rect(50, 4, 110, 56), isStrongRed); n != 0 {
			t.Errorf("gradient-filled color glyph drew %d red pixels, want 0", n)
		}
	})

	t.Run("shadow-preserves-color-and-casts-shadow", func(t *testing.T) {
		d := driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetShadow(driver.RGB(0x00cc00), 22, 18, 2).
			SetFillColor(driver.RGB(0x000000)).
			FillText("O", 8, 42, font)
		img := playImage(w, d, 100, 84)
		if n := countRGBAPixels(img, image.Rect(4, 4, 48, 52), isOrangeYellow); n < 40 {
			t.Errorf("shadowed color glyph drew %d orange-yellow pixels, want >= 40", n)
		}
		if n := countRGBAPixels(img, image.Rect(4, 4, 48, 52), isStrongBlue); n < 40 {
			t.Errorf("shadowed color glyph drew %d blue pixels, want >= 40", n)
		}
		// Offset shadow lands in the lower-right box outside the glyph's own footprint.
		if n := countRGBAPixels(img, image.Rect(28, 46, 80, 76), isStrongGreen); n < 20 {
			t.Errorf("shadowed color glyph cast %d green shadow pixels, want >= 20", n)
		}
	})

	t.Run("global-alpha", func(t *testing.T) {
		opaque := playImage(w, driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillColor(driver.RGB(0x000000)).
			FillText("O", 8, 44, font), 64, 60)
		faded := playImage(w, driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetAlpha(0.5).
			SetFillColor(driver.RGB(0x000000)).
			FillText("O", 8, 44, font), 64, 60)
		// Over white, half-alpha blue pixels lift R from ~0 toward ~128.
		minR := func(img *image.RGBA) uint8 {
			lo := uint8(255)
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < img.Bounds().Dx(); x++ {
					c := img.RGBAAt(x, y)
					if c.B > 180 && c.R < lo {
						lo = c.R
					}
				}
			}
			return lo
		}
		opMinR, fdMinR := minR(opaque), minR(faded)
		if opMinR >= 40 {
			t.Fatalf("opaque color glyph blue min R = %d, want < 40", opMinR)
		}
		if fdMinR < 100 || fdMinR > 165 {
			t.Errorf("half-alpha color glyph blue min R = %d, want around 128", fdMinR)
		}
	})

	t.Run("keeps-current-path", func(t *testing.T) {
		d := driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			BeginPath().MoveTo(4, 4).LineTo(36, 4).LineTo(36, 36).
			SetFillColor(driver.RGB(0x000000)).FillText("O", 46, 38, driver.Font{Family: testColorFontFamily, Size: 30}).
			LineTo(4, 36).SetFillColor(driver.RGB(0xff0000)).Fill()
		img := playImage(w, d, 96, 48)
		wantRed := 28 * 28 * canvastest.Scale * canvastest.Scale
		if n := countRGBAPixels(img, image.Rect(6, 6, 34, 34), isStrongRed); n != wantRed {
			t.Errorf("square kept %d/%d red pixels after color glyph fill", n, wantRed)
		}
		if n := countRGBAPixels(img, image.Rect(42, 4, 90, 44), isOrangeYellow); n < 30 {
			t.Errorf("color glyph drew %d orange-yellow pixels, want >= 30", n)
		}
		if n := countRGBAPixels(img, image.Rect(42, 4, 90, 44), isStrongRed); n != 0 {
			t.Errorf("path fill leaked %d red pixels onto color glyph", n)
		}
	})

	t.Run("monochrome-in-hybrid-font-moves-smoothly", func(t *testing.T) {
		const step = 0.25
		centroid := func(at float32) (float64, float64) {
			d := driver.NewDrawing(nil).
				SetTextRendering(driver.TextRenderingGeometricPrecision).
				SetFillColor(driver.RGB(0x000000)).
				FillText("H", 16+at, 36+at, driver.Font{Family: testColorFontFamily, Size: 20})
			img := playImage(w, d, 80, 52)
			var sum, sx, sy float64
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					c := img.RGBAAt(x, y)
					ink := (255 - float64(int(c.R)+int(c.G)+int(c.B))/3) / 255
					sum, sx, sy = sum+ink, sx+ink*float64(x), sy+ink*float64(y)
				}
			}
			if sum == 0 {
				t.Fatalf("monochrome H at +%v drew no ink", at)
			}
			return sx / sum, sy / sum
		}
		var lastX, lastY float64
		for i := range 9 {
			at := float32(i) * step / canvastest.Scale
			x, y := centroid(at)
			if i > 0 {
				if dx, dy := x-lastX, y-lastY; math.Abs(dx-step) > 0.1 || math.Abs(dy-step) > 0.1 {
					t.Errorf("step %d moved monochrome H by (%.3f, %.3f) px, want (%v, %v)", i, dx, dy, step, step)
				}
			}
			lastX, lastY = x, y
		}
	})
}

// TestCanvasPathFilledSystemEmoji checks a real bitmap/COLR system emoji
// (such as Noto Color Emoji on desktop Linux) across geometric precision,
// mixed gradient text + emoji, and shadowed fills. Skips only when the host
// has no color emoji font installed (plain FillText draws no colored pixels).
func TestCanvasPathFilledSystemEmoji(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	w := &window{animator: driver.NewAnimator(nil), env: driver.Environment{PixelRatio: canvastest.Scale}}
	// Fill white over white: monochrome fallback glyphs (even with LCD subpixel
	// antialiasing) draw no colored pixels, whereas a color emoji font ignores
	// the fill color and paints the emoji's own colors.
	plain := playImage(w, driver.NewDrawing(nil).
		SetFillColor(driver.RGB(0xffffff)).
		FillText("\U0001F600", 8, 42, driver.Font{Size: 32}), 64, 56)
	if countRGBAPixels(plain, image.Rect(0, 0, 64, 56), isColored) < 40 {
		t.Skip("no color emoji font installed on this host")
	}

	t.Run("geometric-precision", func(t *testing.T) {
		img := playImage(w, driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillColor(driver.RGB(0x000000)).
			FillText("\U0001F600", 8, 42, driver.Font{Size: 32}), 64, 56)
		if n := countRGBAPixels(img, image.Rect(4, 4, 56, 52), isColored); n < 40 {
			t.Errorf("geometric-precision emoji drew %d colored pixels, want >= 40", n)
		}
	})

	t.Run("mixed-gradient-and-emoji", func(t *testing.T) {
		const split = 32
		grad := driver.CanvasLinear(0, split-20, 0, split+20,
			driver.GradientStop{Offset: 0, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0x0000ff)},
			driver.GradientStop{Offset: 1, Color: driver.RGB(0x0000ff)},
		)
		img := playImage(w, driver.NewDrawing(nil).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillGradient(grad).
			FillText("HH \U0001F600", 8, split+11, driver.Font{Size: 32}), 160, 64)
		if n := countRGBAPixels(img, image.Rect(4, 4, 62, split-1), isStrongRed); n < 30 {
			t.Errorf("mixed text HH above gradient split drew %d red pixels, want >= 30", n)
		}
		if n := countRGBAPixels(img, image.Rect(4, split+1, 62, 56), isStrongBlue); n < 30 {
			t.Errorf("mixed text HH below gradient split drew %d blue pixels, want >= 30", n)
		}
		if n := countRGBAPixels(img, image.Rect(58, 4, 148, 56), isOrangeYellow); n < 40 {
			t.Errorf("mixed text emoji drew %d yellow pixels, want >= 40", n)
		}
	})

	t.Run("shadowed-emoji", func(t *testing.T) {
		img := playImage(w, driver.NewDrawing(nil).
			SetShadow(driver.RGB(0x0000ff), 24, 18, 2).
			SetFillColor(driver.RGB(0x000000)).
			FillText("\U0001F600", 8, 42, driver.Font{Size: 32}), 100, 84)
		if n := countRGBAPixels(img, image.Rect(4, 4, 52, 52), isOrangeYellow); n < 40 {
			t.Errorf("shadowed emoji drew %d yellow pixels, want >= 40", n)
		}
		if n := countRGBAPixels(img, image.Rect(28, 46, 84, 76), isStrongBlue); n < 20 {
			t.Errorf("shadowed emoji cast %d blue shadow pixels, want >= 20", n)
		}
	})
}

// TestCanvasTextAlphaFadesColorGlyphs draws ordinary text under half a global
// alpha: a color glyph's pixels lie halfway from their opaque colors to the
// white below, and letters beside an emoji are those the text draws without
// it (#6678).
func TestCanvasTextAlphaFadesColorGlyphs(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	ensureTestColorFont(t)
	w := &window{animator: driver.NewAnimator(nil), env: driver.Environment{PixelRatio: canvastest.Scale}}
	const width, height = 140, 60
	render := func(text string, font driver.Font, alpha float32) *image.RGBA {
		return playImage(w, driver.NewDrawing(nil).SetAlpha(alpha).
			SetFillColor(driver.RGB(0)).FillText(text, 8, 42, font), width, height)
	}
	// checkHalf compares the pixels from x0 points on.
	checkHalf := func(t *testing.T, opaque, faded *image.RGBA, x0 int) {
		t.Helper()
		colored, off := 0, 0
		for y := range height * canvastest.Scale {
			for x := x0 * canvastest.Scale; x < width*canvastest.Scale; x++ {
				a, b := opaque.RGBAAt(x, y), faded.RGBAAt(x, y)
				if !isColored(a.R, a.G, a.B) {
					continue
				}
				colored++
				for _, c := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
					if d := int(c[1]) - (int(c[0])+255)/2; d < -3 || d > 3 {
						off++
						break
					}
				}
			}
		}
		if colored < 40 {
			t.Fatalf("the opaque color glyph drew %d colored pixels, want at least 40", colored)
		}
		if off > 0 {
			t.Errorf("%d of the color glyph's %d colored pixels did not fade by half", off, colored)
		}
	}

	t.Run("color-font", func(t *testing.T) {
		font := driver.Font{Family: testColorFontFamily, Size: 36}
		checkHalf(t, render("O", font, 1), render("O", font, 0.5), 0)
	})

	t.Run("letters-beside-emoji", func(t *testing.T) {
		font := driver.Font{Size: 30}
		if img := render("\U0001F600", font, 1); countRGBAPixels(img, image.Rect(0, 0, width, height), isColored) < 40 {
			t.Skip("no color emoji font installed on this host")
		}
		faded, letters := render("Go \U0001F600", font, 0.5), render("Go", font, 0.5)
		const split = 52 // points: right of "Go", left of the emoji
		for y := range height * canvastest.Scale {
			row := y * faded.Stride
			if !bytes.Equal(faded.Pix[row:row+split*canvastest.Scale*4], letters.Pix[row:row+split*canvastest.Scale*4]) {
				t.Fatalf("row %d of the letters differs from the same letters without an emoji", y)
			}
		}
		checkHalf(t, render("Go \U0001F600", font, 1), faded, split)
	})
}
