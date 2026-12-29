//go:build linux && !android

package linux

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// clippedText is text cut after maxLines lines without an ellipsis, each character on a background and underlined.
func clippedText(text string, maxLines int, align driver.TextAlign, rtl bool) driver.AttributedText {
	at := centeredText(text, 0, rtl)
	at.Style.Align = align
	at.MaxLines, at.Ellipsize = maxLines, driver.EllipsizeClip
	st := at.Style
	st.Decoration = driver.TextDecorationUnderline
	at.Spans = []driver.TextSpan{{Start: 0, End: len(text), Style: st, Background: driver.TextBackground{Color: 0x00ff00ff}}}
	return at
}

// lineInk returns the first and the past-last column inked at the height of line's capitals, which leaves out its underline and that of the line above.
func lineInk(pix []byte, width int, line driver.TextLine) (left, right int) {
	left, right = -1, -1
	for y := int(line.Bounds.Origin.Y + line.Ascender - line.CapHeight); y < int(line.Bounds.Origin.Y+line.Ascender); y++ {
		for x := range width {
			if pix[(y*width+x)*4+3] > 0x40 {
				if left < 0 || x < left {
					left = x
				}
				right = max(right, x+1)
			}
		}
	}
	return left, right
}

// checkClipped checks that each line of l has its glyphs, background, underline and selection within its bounds, in a box width wide, and nothing elsewhere.
func checkClipped(t *testing.T, l *textLayout, width int) {
	t.Helper()
	lines := l.TextLines()
	node := l.buildLayoutNode(0, 0)
	defer gskRenderNodeUnref(node)
	const past = 20 // columns beside the box, where nothing shows
	pix, _ := renderNodePixels(t, node, width+past, 200)
	mask, _ := renderNodePixels(t, l.maskNode(0, 0), width+past, 200)
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.1 }
	type span struct{ x0, x1, y float64 }
	joined := func(at []span) (out []span) {
		for _, s := range at {
			if n := len(out); n > 0 && out[n-1].y == s.y {
				out[n-1].x0, out[n-1].x1 = min(out[n-1].x0, s.x0), max(out[n-1].x1, s.x1)
			} else {
				out = append(out, s)
			}
		}
		return out
	}
	var under, over, selected []span
	for _, r := range l.under {
		under = append(under, span{r.x, r.x + r.w, r.y})
	}
	for _, d := range l.over {
		over = append(over, span{d.x, d.x + d.w, d.y})
	}
	for _, r := range l.RangeRects(0, driver.UTF16Len(l.text), nil) {
		selected = append(selected, span{float64(r.Origin.X), float64(r.Origin.X + r.Size.Width), float64(r.Origin.Y)})
	}
	for what, at := range map[string][]span{"backgrounds": joined(under), "underlines": joined(over), "selection": joined(selected)} {
		if len(at) != len(lines) {
			t.Errorf("%s %+v, want one on each of %d lines", what, at, len(lines))
			continue
		}
		for i, line := range lines {
			x0, x1 := float64(line.Bounds.Origin.X), float64(line.Bounds.Origin.X+line.Bounds.Size.Width)
			if !near(at[i].x0, x0) || !near(at[i].x1, x1) {
				t.Errorf("line %d's %s are %v to %v, want its bounds %v to %v", i, what, at[i].x0, at[i].x1, x0, x1)
			}
		}
	}
	for i, line := range lines {
		x0, x1 := float64(line.Bounds.Origin.X), float64(line.Bounds.Origin.X+line.Bounds.Size.Width)
		for what, p := range map[string][]byte{"glyphs": pix, "mask": mask} {
			// A box can cut a line between two letters.
			if left, right := lineInk(p, width+past, line); math.Abs(float64(left)-x0) > 4 || math.Abs(float64(right)-x1) > 4 {
				t.Errorf("line %d's %s are inked from %d to %d, want its bounds %v to %v", i, what, left, right, x0, x1)
			}
		}
	}
	for y := int(l.height) + 6; y < 200; y++ {
		for x := range width + past {
			if at := (y*(width+past) + x) * 4; pix[at+3] > 0x40 || mask[at+3] > 0x40 {
				t.Fatalf("a line past the limit shows at %d, %d", x, y)
			}
		}
	}
}

// TestClippedLineAlignsInItsBox checks that one clipped line stands where its alignment puts it, and one wider than its box starts at its start edge, past its indent, as browsers have it.
func TestClippedLineAlignsInItsBox(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	initGTK(t)
	w := &window{}
	defer w.releaseTextContexts()
	const width = 200
	for _, rtl := range []bool{false, true} {
		short, long := "HHH", "HHHHHHHHHHHHHHHHHHHHHHHHHHHHHHHH"
		if rtl {
			short, long = "םםם", "םםםםםםםםםםםםםםםםםםםםםםםםםםםםםםםםםםםם"
		}
		for name, align := range map[string]driver.TextAlign{"start": driver.TextAlignStart, "center": driver.TextAlignCenter, "end": driver.TextAlignEnd, "justify": driver.TextAlignJustify} {
			for _, content := range []string{short, long, short + "\n" + long} {
				for _, indent := range []driver.Points{0, 40} {
					text := clippedText(content, 1, align, rtl)
					text.Style.Indent = indent
					l := layoutText(t, w, &text, width)
					line := l.TextLines()
					if len(line) != 1 {
						t.Fatalf("lines = %+v, want 1", line)
					}
					size := line[0].Bounds.Size.Width
					want := indent
					if content != long {
						if size >= width-indent {
							t.Fatalf("%q is %v wide, want it to fit", content, size)
						}
						switch align {
						case driver.TextAlignCenter:
							want += (width - indent - size) / 2
						case driver.TextAlignEnd:
							want = width - size
						}
					} else if math.Abs(float64(size-(width-indent))) > 0.1 {
						t.Errorf("a line past its box is %v wide, want the box's %v", size, width-indent)
					}
					if rtl {
						want = width - size - want
					}
					if got := line[0].Bounds.Origin.X; math.Abs(float64(got-want)) > 0.1 {
						t.Errorf("%s-aligned %q, right to left %v, indent %v: line at %v, want %v", name, content, rtl, indent, got, want)
					}
					// The first letter is under its start edge, for presses and carets alike.
					at := driver.Point{X: line[0].Bounds.Origin.X + 3, Y: l.height / 2}
					edge := line[0].Bounds.Origin.X
					if rtl {
						at.X += size - 6
						edge += size
					}
					if got := l.glyphAt(at.X, at.Y); got != 0 {
						t.Errorf("%s-aligned %q, right to left %v: press at its first letter hits %d", name, content, rtl, got)
					}
					if r, ok := l.CaretRect(driver.Caret{}); !ok || math.Abs(float64(r.Origin.X-edge)) > 0.1 {
						t.Errorf("%s-aligned %q, right to left %v: first caret %+v, want x %v", name, content, rtl, r, edge)
					}
					checkClipped(t, l, width)
					l.Release()
				}
			}
		}
	}
}

// TestClippedTextMatchesItsGlyphs checks that the last line of a text cut after several lines has its bounds, background, underline and selection at its glyphs, that the lines past the limit leave none, and that it measures as wide as an ellipsized one.
func TestClippedTextMatchesItsGlyphs(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	initGTK(t)
	w := &window{}
	defer w.releaseTextContexts()
	const width = 180
	for _, tc := range []struct {
		name, text string
		rtl        bool
	}{
		{"wrapped", "HHHHH HHHH HHHHHHHH HHHH HHHH HHHH", false},
		{"paragraphs", "HHHH\nHHH\nHHHHH", false},
		{"wrapped, right to left", "םםםםם םםםםםם םםםםםםםםםםם םםםםםםםםםםםם םםםםםםםםםםם", true},
	} {
		for name, align := range map[string]driver.TextAlign{"start": driver.TextAlignStart, "center": driver.TextAlignCenter, "end": driver.TextAlignEnd} {
			t.Run(tc.name+", "+name, func(t *testing.T) {
				text := clippedText(tc.text, 2, align, tc.rtl)
				l := layoutText(t, w, &text, width)
				defer l.Release()
				if lines := l.TextLines(); len(lines) != 2 {
					t.Fatalf("lines = %+v, want 2", lines)
				}
				checkClipped(t, l, width)
				ellipsized := text
				ellipsized.Ellipsize = driver.EllipsizeTail
				p, q := w.Prepare(&text), w.Prepare(&ellipsized)
				defer p.Release()
				defer q.Release()
				if a, b := p.Measure(width), q.Measure(width); a != b {
					t.Errorf("size %+v, want %+v", a, b)
				}
			})
		}
	}

	// An inline view on the shown line is placed with it, and one past the limit is not shown.
	text := clippedText("HH"+string(driver.AttachmentRune)+"\n"+string(driver.AttachmentRune), 1, driver.TextAlignEnd, false)
	text.Attachments = []driver.TextAttachment{{Offset: 2, Size: driver.Size{Width: 20, Height: 10}}, {Offset: 6, Size: driver.Size{Width: 20, Height: 10}}}
	l := layoutText(t, w, &text, width)
	defer l.Release()
	if at, ok := l.Attachment(0); !ok || math.Abs(float64(at.Origin.X-(width-20))) > 0.1 {
		t.Errorf("inline view = %+v (%t), want it at the end edge", at, ok)
	}
	if at, ok := l.Attachment(1); ok {
		t.Errorf("inline view past the limit is shown at %+v", at)
	}
}
