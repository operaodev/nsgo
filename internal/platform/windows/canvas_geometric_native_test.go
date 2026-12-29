//go:build windows

package windows

import (
	"image"
	"math"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/canvastest"
)

func TestGlyphOffsetStructLayout(t *testing.T) {
	if got := unsafe.Sizeof(glyphOffset{}); got != 8 {
		t.Fatalf("sizeof(glyphOffset) = %d, want 8", got)
	}
}

// TestCanvasGeometricTextBesideEmojiMovesSmoothly verifies that adding a color
// emoji run ("Go 👍🏽") keeps ordinary letters ("Go") on DirectWrite outlines at
// 1/16-point (0.125-pixel at 2x) steps rather than falling back to
// DrawTextLayout and snapping "Go" to half-pixel boundaries (#6230).
func TestCanvasGeometricTextBesideEmojiMovesSmoothly(t *testing.T) {
	g, err := devices()
	if err != nil {
		t.Skip(err)
	}
	const (
		w, h      = 160, 80
		scale     = 2
		stepPx    = 0.125
		steps     = 9
		goBoxMaxX = 64 // points: covers "Go" at x=12..13, 32pt, well left of "👍🏽"
	)
	font := driver.Font{Size: 32}

	inkCentroidOverWhite := func(img *image.RGBA, maxXPt int) (cx, cy float64) {
		t.Helper()
		var sum, sx, sy float64
		maxX := min(maxXPt*scale, img.Bounds().Dx())
		for y := range img.Bounds().Dy() {
			for x := range maxX {
				c := img.RGBAAt(x, y)
				ink := (255 - float64(int(c.R)+int(c.G)+int(c.B))/3) / 255
				sum += ink
				sx += ink * float64(x)
				sy += ink * float64(y)
			}
		}
		if sum == 0 {
			t.Fatal("letters drew no ink")
		}
		return sx / sum, sy / sum
	}

	inkCentroidAlpha := func(img *image.RGBA, maxXPt int) (cx, cy float64) {
		t.Helper()
		var sum, sx, sy float64
		maxX := min(maxXPt*scale, img.Bounds().Dx())
		for y := range img.Bounds().Dy() {
			for x := range maxX {
				a := float64(img.RGBAAt(x, y).A) / 255
				sum += a
				sx += a * float64(x)
				sy += a * float64(y)
			}
		}
		if sum == 0 {
			t.Fatal("letters drew no alpha")
		}
		return sx / sum, sy / sum
	}

	t.Run("RenderDrawing", func(t *testing.T) {
		var prevX, prevY float64
		for i := range steps {
			at := float32(i) * stepPx / scale
			plain := driver.NewDrawing(TextEngine{}).
				SetTextRendering(driver.TextRenderingGeometricPrecision).
				SetFillColor(driver.RGB(0x000000)).
				FillText("Go", 12+at, 52+at, font)
			mixed := driver.NewDrawing(TextEngine{}).
				SetTextRendering(driver.TextRenderingGeometricPrecision).
				SetFillColor(driver.RGB(0x000000)).
				FillText("Go \U0001F44D\U0001F3FD", 12+at, 52+at, font)

			plainImg, err := RenderDrawing(plain, driver.Size{Width: w, Height: h}, scale)
			if err != nil {
				t.Fatal(err)
			}
			mixedImg, err := RenderDrawing(mixed, driver.Size{Width: w, Height: h}, scale)
			if err != nil {
				t.Fatal(err)
			}
			px, py := inkCentroidAlpha(plainImg, goBoxMaxX)
			mx, my := inkCentroidAlpha(mixedImg, goBoxMaxX)
			if math.Abs(mx-px) > 0.05 || math.Abs(my-py) > 0.05 {
				t.Errorf("step %d (+%v px): \"Go 👍🏽\" centroid (%.3f, %.3f) drifted from \"Go\" (%.3f, %.3f)",
					i, float64(i)*stepPx, mx, my, px, py)
			}
			if i > 0 {
				if dx, dy := mx-prevX, my-prevY; math.Abs(dx-stepPx) > 0.05 || math.Abs(dy-stepPx) > 0.05 {
					t.Errorf("step %d: \"Go 👍🏽\" moved by (%.3f, %.3f) px, want (%v, %v)", i, dx, dy, stepPx, stepPx)
				}
			}
			prevX, prevY = mx, my
		}
	})

	t.Run("window-canvas", func(t *testing.T) {
		win := &window{scale: scale, animator: driver.NewAnimator(nil)}
		var prevX, prevY float64
		for i := range steps {
			at := float32(i) * stepPx / scale
			mixed := driver.NewDrawing(win).
				SetTextRendering(driver.TextRenderingGeometricPrecision).
				SetFillColor(driver.RGB(0x000000)).
				FillText("Go \U0001F44D\U0001F3FD", 12+at, 52+at, font)
			img := drawImageAtScale(t, g, w, h, scale, func(p *painter) {
				p.canvas(&view{drawing: mixed}, w, h)
			}, win)
			mx, my := inkCentroidOverWhite(img, goBoxMaxX)
			if i > 0 {
				if dx, dy := mx-prevX, my-prevY; math.Abs(dx-stepPx) > 0.05 || math.Abs(dy-stepPx) > 0.05 {
					t.Errorf("step %d: window canvas \"Go 👍🏽\" moved by (%.3f, %.3f) px, want (%v, %v)", i, dx, dy, stepPx, stepPx)
				}
			}
			prevX, prevY = mx, my
		}
	})
}

// TestCanvasGeometricTextMixedPaintsShadowAndAlpha checks gradient fills,
// offset shadows, global alpha, and active path preservation when geometric
// precision text mixes ordinary letters with color emoji.
func TestCanvasGeometricTextMixedPaintsShadowAndAlpha(t *testing.T) {
	g, err := devices()
	if err != nil {
		t.Skip(err)
	}
	win := &window{scale: canvastest.Scale, animator: driver.NewAnimator(nil)}

	countIn := func(img *image.RGBA, r image.Rectangle, match func(r, g, b uint8) bool) int {
		n := 0
		sc := canvastest.Scale
		box := image.Rect(r.Min.X*sc, r.Min.Y*sc, r.Max.X*sc, r.Max.Y*sc)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				c := img.RGBAAt(x, y)
				if match(c.R, c.G, c.B) {
					n++
				}
			}
		}
		return n
	}
	isRed := func(r, g, b uint8) bool { return r > 180 && g < 80 && b < 80 }
	isBlue := func(r, g, b uint8) bool { return b > 180 && r < 80 && g < 80 }
	isGreen := func(r, g, b uint8) bool { return g > 140 && r < 90 && b < 90 }
	isYellow := func(r, g, b uint8) bool { return r > 180 && g > 120 && b < 100 }

	t.Run("mixed-gradient-and-emoji", func(t *testing.T) {
		const split = 35
		grad := driver.CanvasLinear(0, split-20, 0, split+20,
			driver.GradientStop{Offset: 0, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0xff0000)},
			driver.GradientStop{Offset: 0.5, Color: driver.RGB(0x0000ff)},
			driver.GradientStop{Offset: 1, Color: driver.RGB(0x0000ff)},
		)
		d := driver.NewDrawing(win).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetFillGradient(grad).
			FillText("HH \U0001F600", 8, split+11, driver.Font{Size: 32})
		img := drawImage(t, g, 160, 68, func(p *painter) {
			p.canvas(&view{drawing: d}, 160, 68)
		}, win)
		if n := countIn(img, image.Rect(4, 4, 62, split-1), isRed); n < 30 {
			t.Errorf("HH above gradient split drew %d red pixels, want >= 30", n)
		}
		if n := countIn(img, image.Rect(4, split+1, 62, 60), isBlue); n < 30 {
			t.Errorf("HH below gradient split drew %d blue pixels, want >= 30", n)
		}
		if n := countIn(img, image.Rect(58, 4, 152, 60), isYellow); n < 40 {
			t.Errorf("emoji beside gradient HH drew %d yellow pixels, want >= 40", n)
		}
	})

	t.Run("mixed-shadow", func(t *testing.T) {
		d := driver.NewDrawing(win).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			SetShadow(driver.RGB(0x00bb00), 22, 18, 2).
			SetFillColor(driver.RGB(0x000000)).
			FillText("Go \U0001F600", 8, 42, driver.Font{Size: 30})
		img := drawImage(t, g, 160, 84, func(p *painter) {
			p.canvas(&view{drawing: d}, 160, 84)
		}, win)
		if n := countIn(img, image.Rect(52, 4, 120, 52), isYellow); n < 40 {
			t.Errorf("shadowed emoji drew %d yellow pixels, want >= 40", n)
		}
		if n := countIn(img, image.Rect(24, 46, 140, 78), isGreen); n < 40 {
			t.Errorf("shadowed mixed text cast %d green shadow pixels, want >= 40", n)
		}
	})

	t.Run("mixed-global-alpha", func(t *testing.T) {
		render := func(alpha float32) *image.RGBA {
			d := driver.NewDrawing(win).
				SetTextRendering(driver.TextRenderingGeometricPrecision).
				SetAlpha(alpha).
				SetFillColor(driver.RGB(0x000000)).
				FillText("Go \U0001F600", 8, 42, driver.Font{Size: 30})
			return drawImage(t, g, 140, 60, func(p *painter) {
				p.canvas(&view{drawing: d}, 140, 60)
			}, win)
		}
		opaque := render(1)
		faded := render(0.5)
		minBInEmoji := func(img *image.RGBA) uint8 {
			lo := uint8(255)
			sc := canvastest.Scale
			for y := 4 * sc; y < 52*sc; y++ {
				for x := 52 * sc; x < 120*sc; x++ {
					c := img.RGBAAt(x, y)
					if c.R > c.B+40 && c.B < lo {
						lo = c.B
					}
				}
			}
			return lo
		}
		if opB := minBInEmoji(opaque); opB > 80 {
			t.Fatalf("opaque emoji yellow min B = %d, want <= 80", opB)
		}
		if fdB := minBInEmoji(faded); fdB < 100 {
			t.Errorf("half-alpha emoji yellow min B = %d, want >= 100 over white", fdB)
		}
	})

	t.Run("keeps-current-path", func(t *testing.T) {
		d := driver.NewDrawing(win).
			SetTextRendering(driver.TextRenderingGeometricPrecision).
			BeginPath().MoveTo(4, 4).LineTo(36, 4).LineTo(36, 36).
			SetFillColor(driver.RGB(0x0000ff)).FillText("Go \U0001F600", 46, 36, driver.Font{Size: 24}).
			LineTo(4, 36).SetFillColor(driver.RGB(0xff0000)).Fill()
		img := drawImage(t, g, 150, 48, func(p *painter) {
			p.canvas(&view{drawing: d}, 150, 48)
		}, win)
		wantRed := 28 * 28 * canvastest.Scale * canvastest.Scale
		if n := countIn(img, image.Rect(6, 6, 34, 34), isRed); n != wantRed {
			t.Errorf("square kept %d/%d red pixels after mixed text", n, wantRed)
		}
		if n := countIn(img, image.Rect(42, 4, 84, 44), isBlue); n < 20 {
			t.Errorf("letters drew %d blue pixels, want >= 20", n)
		}
		if n := countIn(img, image.Rect(80, 4, 145, 44), isYellow); n < 25 {
			t.Errorf("emoji drew %d yellow pixels, want >= 25", n)
		}
	})
}

// TestColorGlyphRun4TellsLettersFromEmoji checks that IDWriteFactory4 itself
// answers for each run, as hasColorGlyphRun would hide its failure behind
// IDWriteFactory2, which misses every color format but COLR v0.
func TestColorGlyphRun4TellsLettersFromEmoji(t *testing.T) {
	if theDWriteFactory4() == nil {
		t.Skip("DirectWrite has no IDWriteFactory4")
	}
	c := &canvasPlayer{}
	layout := c.plainLayout("Go \U0001F44D\U0001F3FD", driver.Font{Size: 32})
	if layout == nil {
		t.Fatal("no text layout")
	}
	defer layout.release()
	var letters, emoji int
	check := func(run *glyphRun, desc *glyphRunDescription) {
		color, ok := colorGlyphRun4(run, desc)
		if !ok {
			t.Errorf("IDWriteFactory4 cannot tell whether the run at %d has color glyphs", desc.position)
			return
		}
		if want := desc.position+desc.length > 3; color != want {
			t.Errorf("run at %d has color glyphs: %v, want %v", desc.position, color, want)
		}
		if color {
			emoji++
		} else {
			letters++
		}
	}
	vtbl := outlinerVtbl
	const drawGlyphRun = 6
	if runtime.GOARCH == "arm64" { // floats skip the callback's words
		vtbl[drawGlyphRun] = syscall.NewCallback(func(_ *outliner, _, _ uintptr, run *glyphRun, desc *glyphRunDescription, _ uintptr) uintptr {
			check(run, desc)
			return sOK
		})
	} else {
		vtbl[drawGlyphRun] = syscall.NewCallback(func(_ *outliner, _, _, _, _ uintptr, run *glyphRun, desc *glyphRunDescription, _ uintptr) uintptr {
			check(run, desc)
			return sOK
		})
	}
	o := &outliner{vtbl: &vtbl, layout: layout}
	layout.callF(layoutDraw, 0b1100, 0, uintptr(unsafe.Pointer(o)), f32(0), f32(0))
	runtime.KeepAlive(o)
	if letters == 0 || emoji == 0 {
		t.Errorf("drew %d runs of letters and %d of emoji, want some of each", letters, emoji)
	}
}
