//go:build windows

package windows

import (
	"bytes"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/canvastest"
)

// TestCanvasTextAlphaFadesColorGlyphs draws text with an emoji under half a
// global alpha: the emoji's pixels lie halfway from their opaque colors to
// the white below, its shadow's too, and the letters are those the text
// draws without it (#6678).
func TestCanvasTextAlphaFadesColorGlyphs(t *testing.T) {
	g, err := devices()
	if err != nil {
		t.Skip(err)
	}
	const (
		w, h   = 150, 84
		emojiX = 52 // points: right of "Go", left of the emoji
	)
	win := &window{scale: canvastest.Scale, animator: driver.NewAnimator(nil)}
	black := func(d *driver.Drawing) { d.SetFillColor(driver.RGB(0)) }
	shadow := func(d *driver.Drawing) { black(d); d.SetShadow(driver.RGB(0x00bb00), 0, 36, 0) }
	gradient := func(d *driver.Drawing) {
		d.SetFillGradient(driver.CanvasLinear(8, 0, 44, 0,
			driver.GradientStop{Offset: 0, Color: driver.RGB(0xff0000)}, driver.GradientStop{Offset: 1, Color: driver.RGB(0x0000ff)}))
	}
	for _, tc := range []struct {
		name      string
		composite driver.CompositeOp
		paint     func(*driver.Drawing)
	}{
		{name: "plain", paint: black},
		{name: "shadow", paint: shadow},
		{name: "gradient", paint: gradient},
		{name: "operator", composite: driver.CompositeSourceAtop, paint: black},
	} {
		t.Run(tc.name, func(t *testing.T) {
			render := func(text string, alpha float32) *image.RGBA {
				d := driver.NewDrawing(win).SetFillColor(driver.RGB(0xffffff)).FillRect(0, 0, w, h)
				d.SetAlpha(alpha).SetComposite(tc.composite)
				tc.paint(d)
				d.FillText(text, 8, 34, driver.Font{Size: 30})
				return drawImage(t, g, w, h, func(p *painter) {
					p.canvas(&view{drawing: d}, w, h)
				}, win)
			}
			opaque, faded := render("Go \U0001F600", 1), render("Go \U0001F600", 0.5)
			letters := render("Go", 0.5)
			const split = emojiX * canvastest.Scale
			colored, off := 0, 0
			for y := range h * canvastest.Scale {
				row := y * faded.Stride
				if !bytes.Equal(faded.Pix[row:row+split*4], letters.Pix[row:row+split*4]) {
					t.Fatalf("row %d of the letters differs from the same letters without an emoji", y)
				}
				for x := split; x < w*canvastest.Scale; x++ {
					a, b := opaque.RGBAAt(x, y), faded.RGBAAt(x, y)
					if a == (color.RGBA{255, 255, 255, 255}) {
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
			if colored < 1000 {
				t.Fatalf("the opaque emoji drew %d pixels, want at least 1000", colored)
			}
			if off > 0 {
				t.Errorf("%d of the emoji's %d pixels did not fade by half", off, colored)
			}
		})
	}
}

// TestMonochromeRanges tells letters from color glyphs, which decides whether
// translucent canvas text takes a layer.
func TestMonochromeRanges(t *testing.T) {
	c := &canvasPlayer{}
	for _, tc := range []struct {
		text  string
		want  []textRange
		color bool
	}{
		{"Go", []textRange{{0, 2}}, false},
		{"Go \U0001F600", []textRange{{0, 3}}, true},
		{"\U0001F600", nil, true},
		{"a\U0001F600b", []textRange{{0, 1}, {3, 1}}, true},
	} {
		layout := c.plainLayout(tc.text, driver.Font{Size: 30})
		if layout == nil {
			t.Fatal("no text layout")
		}
		got, color := monochromeRanges(layout)
		layout.release()
		if color != tc.color || !slices.Equal(got, tc.want) {
			t.Errorf("%q: monochrome ranges %v, color %v; want %v, %v", tc.text, got, color, tc.want, tc.color)
		}
	}
}

func BenchmarkCanvasTranslucentText(b *testing.B) {
	c := &canvasPlayer{}
	for _, tc := range []struct {
		name string
		scan bool
	}{{"layout", false}, {"layout-and-scan", true}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				layout := c.plainLayout("Frames per second", driver.Font{Size: 14})
				if tc.scan {
					monochromeRanges(layout)
				}
				layout.release()
			}
		})
	}
}
