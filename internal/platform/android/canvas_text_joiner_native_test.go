//go:build android && nsgotest

package android

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestTextRPCCanvasJoinersMoveSmoothly draws geometric-precision text whose
// joiners and selectors belong to letters, a row for each text and its cells
// 1/16 of a point further right each, less than the quarter pixel Skia rounds
// glyphs to, and checks on the screen that its ink follows evenly, and that it
// has the shapes, colors and width of the ordinary text in the last cell (#6691).
func TestTextRPCCanvasJoinersMoveSmoothly(t *testing.T) {
	const (
		// Multiples of 8 points are whole pixels at every common density, such as 2.625.
		rowH, colW, left, steps = 40, 64, 6, 4 // within a phone emulator's narrow screen
	)
	font := core.Font{Size: 20}
	rows := []struct {
		name, text string
		// letters is where the letters end, before what draws as glyphs.
		letters string
	}{
		{name: "Latin", text: "Go"},
		{name: "Persian joiner", text: "سه\u200d"},
		{name: "Persian non-joiner", text: "می\u200cرو"},
		{name: "Hindi joiner", text: "क्\u200dष"},
		{name: "Hindi non-joiner", text: "क्\u200cष"},
		{name: "selector", text: "Go\ufe0f"},
		{name: "Hindi joiner and emoji", text: "क्\u200dष \U0001F600", letters: "क्\u200dष "},
		{name: "letter keycap", text: "G\u20e3", letters: "G"},
	}
	split := make([]float32, len(rows))
	live, err := testhost.Current().Open(func(cx *core.Scope) core.Node {
		return core.View{
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: core.RGB(0xffffff)},
			Children: []core.Node{core.Canvas{
				Style: core.Style{Width: core.Pt((steps + 1) * colW), Height: core.Pt(core.Points(rowH * len(rows)))},
				Draw: func(d *core.Drawing, size core.Size) {
					d.SetFillColor(core.RGB(0xffffff)).FillRect(0, 0, float32(size.Width), float32(size.Height))
					d.SetFillColor(core.RGB(0))
					for i, r := range rows {
						split[i] = colW - left
						if r.letters != "" {
							split[i] = d.MeasureText(r.letters, font)
						}
						y := float32(i*rowH + 28)
						d.SetTextRendering(core.TextRenderingGeometricPrecision)
						for c := range steps {
							d.FillText(r.text, float32(c*colW+left)+float32(c)/16, y, font)
						}
						d.SetTextRendering(core.TextRenderingAuto)
						d.FillText(r.text, steps*colW+left, y, font)
					}
				},
			}},
		}
	}, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	live.Sync()
	s := live.(*testSurface)
	ratio := float64(math.Float32frombits(s.s.ratio.Load()))

	type cell struct{ sum, x, y, from, to, colored float64 }
	check := func(img image.Image) []string {
		px := func(pt float64) int { return int(math.Round(pt * ratio)) }
		// ink measures a cell up to end points from its text: how far from
		// white it is, its middle and edges in pixels, and its colored pixels.
		ink := func(row, col int, end float64) cell {
			out := cell{from: math.Inf(1)}
			x0 := px(float64(col * colW))
			for y := px(float64(row * rowH)); y < px(float64((row+1)*rowH)); y++ {
				for x := range px(left + end) {
					r, g, b, _ := img.At(img.Bounds().Min.X+x0+x, img.Bounds().Min.Y+y).RGBA()
					v := 3 - float64(r+g+b)/0xffff
					out.sum, out.x, out.y = out.sum+v, out.x+v*float64(x), out.y+v*float64(y)
					if v > 1 {
						out.from, out.to = min(out.from, float64(x)), max(out.to, float64(x))
					}
					if max(r, g, b)-min(r, g, b) > 0x2800 {
						out.colored++
					}
				}
			}
			out.x, out.y = out.x/out.sum, out.y/out.sum
			return out
		}
		var failed []string
		failf := func(format string, args ...any) { failed = append(failed, fmt.Sprintf(format, args...)) }
		for i, r := range rows {
			first := ink(i, 0, float64(split[i]))
			if first.sum == 0 {
				failf("%s: drew no letters", r.name)
				continue
			}
			for c := 1; c < steps; c++ {
				if moved, want := ink(i, c, float64(split[i])).x-first.x, float64(c)*ratio/16; math.Abs(moved-want) > 0.05 {
					failf("%s: moved %.3f pixels in %d steps of 1/16 of a point, want %.3f", r.name, moved, c, want)
				}
			}
			// Ordinary text rounds its baseline, and its glyphs are a little lighter than outlines.
			if want := ink(i, steps, float64(split[i])); math.Abs(first.sum/want.sum-1) > 0.15 || math.Abs(first.x-want.x) > 0.5 || math.Abs(first.y-want.y) > 1 {
				failf("%s: drew %.0f ink around (%.2f, %.2f), ordinary text %.0f around (%.2f, %.2f)", r.name, first.sum, first.x, first.y, want.sum, want.x, want.y)
			}
			got, want := ink(i, 0, colW-left), ink(i, steps, colW-left)
			if math.Abs(got.from-want.from) > 1 || math.Abs(got.to-want.to) > 1 || math.Abs(got.colored-want.colored) > want.colored/10 {
				failf("%s: drew from %.0f to %.0f with %.0f colored pixels, ordinary text from %.0f to %.0f with %.0f",
					r.name, got.from, got.to, got.colored, want.from, want.to, want.colored)
			}
		}
		return failed
	}
	var failed []string
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		raw, err := s.Screenshot()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if failed = check(img); len(failed) == 0 {
			return
		}
		if time.Now().After(deadline) {
			break
		}
	}
	for _, f := range failed {
		t.Error(f)
	}
}
