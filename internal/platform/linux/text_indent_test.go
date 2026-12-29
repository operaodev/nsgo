//go:build linux && !android

package linux

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestTextIndentsEachParagraph checks that Pango lays the first line of each paragraph out past the indent, with its caret there, and that the measured width makes room for it.
func TestTextIndentsEachParagraph(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	w := &window{}
	const indent = 24
	plain := driver.AttributedText{Text: "One\nTwo", Style: driver.TextStyle{Font: driver.Font{Size: 16, Weight: 400}}}
	indented := plain
	indented.Style.Indent = indent
	measure := func(text *driver.AttributedText) driver.Size {
		p := w.Prepare(text)
		defer p.Release()
		return p.Measure(driver.Auto)
	}
	a, b := measure(&plain), measure(&indented)
	if math.Abs(float64(b.Width-a.Width-indent)) > 1 || a.Height != b.Height {
		t.Errorf("indented size %+v, want %+v widened by %d", b, a, indent)
	}
	p := w.Prepare(&indented)
	defer p.Release()
	l := p.Layout(b)
	defer l.Release()
	hit, ok := l.(driver.TextHitTester)
	if !ok {
		t.Fatalf("%T is not a TextHitTester", l)
	}
	for _, offset := range []int{0, 4} {
		r, ok := hit.CaretRect(driver.Caret{Offset: offset})
		if !ok || math.Abs(float64(r.Origin.X-indent)) > 1 {
			t.Errorf("caret at %d = %+v (%t), want x %d", offset, r, ok, indent)
		}
	}
}

// centeredText is text in a centered style with an indent.
func centeredText(text string, indent driver.Points, rtl bool) driver.AttributedText {
	return driver.AttributedText{Text: text, Style: driver.TextStyle{Font: driver.Font{Size: 16, Weight: 400}, Color: 0x000000ff,
		Align: driver.TextAlignCenter, Indent: indent, RTL: rtl}}
}

// TestCenteredTextIndentsEachParagraph checks that centered lines break in the room the indent leaves and are centered in it, as CSS's text-indent, CoreText and DirectWrite have them: a paragraph's first line moves by half the indent away from the start edge, and the others not at all.
func TestCenteredTextIndentsEachParagraph(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	w := &window{}
	defer w.releaseTextContexts()
	const width = 200
	for _, tc := range []struct {
		name   string
		text   string
		indent driver.Points
		rtl    bool
		// centers are the lines' middles, the last being that of every line after it too.
		centers []float64
	}{
		{"none", "One\nTwo", 0, false, []float64{100, 100}},
		{"paragraphs", "One\nTwo\n\nThree", 24, false, []float64{112, 112, 112, 112}},
		{"separators", "One\r\nTwo\u2029Three\u2028Four", 24, false, []float64{112, 112, 112, 100}},
		{"wrapped", "alpha beta gamma delta epsilon", 60, false, []float64{130, 100}},
		{"negative", "One\nTwo", -24, false, []float64{100, 100}},
		{"right-to-left", "אחד\nשתיים", 24, true, []float64{88, 88}},
		{"right-to-left wrapped", "אחד שתיים שלוש ארבע חמש שש שבע שמונה", 60, true, []float64{70, 100}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := centeredText(tc.text, tc.indent, tc.rtl)
			l := layoutText(t, w, &text, width)
			defer l.Release()
			lines := l.TextLines()
			if len(lines) < len(tc.centers) {
				t.Fatalf("lines = %+v, want at least %d", lines, len(tc.centers))
			}
			for i, line := range lines {
				if got := float64(line.Bounds.Origin.X + line.Bounds.Size.Width/2); math.Abs(got-tc.centers[min(i, len(tc.centers)-1)]) > 0.1 {
					t.Errorf("line %d is centered at %v, want %v", i, got, tc.centers[min(i, len(tc.centers)-1)])
				}
			}
		})
	}

	// The first word fits the box but not beside the indent, so the line starts at the indent and breaks inside the word.
	text := centeredText("Incomprehensibilities", 60, false)
	l := layoutText(t, w, &text, 180)
	defer l.Release()
	if lines := l.TextLines(); len(lines) < 2 || lines[0].Bounds.Origin.X < 60 {
		t.Errorf("a word too wide beside the indent = %+v, want it broken from x 60", lines)
	}
}

// TestIndentWidensItsText checks that a text measures wide enough for its indent and its letter spacing together, and keeps its lines at that width, however it is aligned.
func TestIndentWidensItsText(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	w := &window{}
	defer w.releaseTextContexts()
	const indent = 24
	for _, align := range []driver.TextAlign{driver.TextAlignStart, driver.TextAlignCenter, driver.TextAlignEnd, driver.TextAlignJustify} {
		for _, tc := range []struct {
			name, text string
			rtl        bool
			spacing    driver.Points
			// spaced is how many bytes at the text's start take the spacing, 0 for all.
			spaced int
		}{
			{name: "paragraphs", text: "One\nTwo"},
			{name: "words", text: "alpha beta gamma"},
			{name: "spaced paragraphs", text: "One\nTwo", spacing: 3},
			{name: "spaced words", text: "alpha beta gamma", spacing: 3},
			{name: "spaced first word", text: "alpha beta gamma", spacing: 8, spaced: 5},
			{name: "spaced, right to left", text: "אחד שתיים שלוש", rtl: true, spacing: 3},
		} {
			measure := func(indent driver.Points) (size, again driver.Size) {
				text := centeredText(tc.text, indent, tc.rtl)
				text.Style.Align = align
				if tc.spaced > 0 {
					st := text.Style
					st.LetterSpacing = tc.spacing
					text.Spans = []driver.TextSpan{{Start: 0, End: tc.spaced, Style: st}}
				} else {
					text.Style.LetterSpacing = tc.spacing
				}
				p := w.Prepare(&text)
				defer p.Release()
				size = p.Measure(driver.Auto)
				return size, p.Measure(size.Width)
			}
			plain, _ := measure(0)
			size, again := measure(indent)
			if math.Abs(float64(size.Width-plain.Width-indent)) > 0.01 || size.Height != plain.Height {
				t.Errorf("%s, alignment %v: indented size %+v, want %+v widened by %d", tc.name, align, size, plain, indent)
			}
			if again != size {
				t.Errorf("%s, alignment %v: size %+v at its measured width, want %+v", tc.name, align, again, size)
			}
		}
	}
}

// TestCenteredIndentPlacesLinesWithTheirGlyphs checks that carets, presses and line bounds are where the glyphs of centered text with an indent are drawn, by Cairo and by both kinds of render node.
func TestCenteredIndentPlacesLinesWithTheirGlyphs(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	initGTK(t)
	w := &window{}
	defer w.releaseTextContexts()
	const width, height = 200, 120
	// Letters whose ink fills their advance to within a point or two.
	const ltr, hebrew = "HHH HHH\nHHHHH HHHH HHHH HHHH HHHH", "םםם םםם\nםםםםם םםםם םםםםםם םםםםםםם םםםםםםם"
	for _, tc := range []struct {
		name string
		text string
		rtl  bool
		edit func(*driver.AttributedText)
	}{
		{name: "left to right", text: ltr},
		{name: "right to left", text: hebrew, rtl: true},
		{name: "struck by Pango", text: ltr, edit: func(a *driver.AttributedText) { a.Style.Decoration = driver.TextDecorationLineThrough }},
		{name: "hidden span", text: ltr, edit: func(a *driver.AttributedText) {
			a.Spans = []driver.TextSpan{{Start: 12, End: 13, Style: a.Style, Hidden: true}}
		}},
		{name: "ellipsis", text: ltr, edit: func(a *driver.AttributedText) { a.MaxLines, a.Ellipsize = 2, driver.EllipsizeTail }},
		{name: "ellipsis, right to left", text: hebrew, rtl: true, edit: func(a *driver.AttributedText) { a.MaxLines, a.Ellipsize = 2, driver.EllipsizeTail }},
		{name: "ellipsis at the start", text: ltr, edit: func(a *driver.AttributedText) {
			a.MaxLines, a.Ellipsize = 2, driver.EllipsizeHead
		}},
		{name: "clipped", text: "HHH HHH\nHHHH\nHHH", edit: func(a *driver.AttributedText) {
			a.MaxLines, a.Ellipsize = 2, driver.EllipsizeClip
		}},
		{name: "one line clipped", text: "HHH HHH", edit: func(a *driver.AttributedText) {
			a.MaxLines, a.Ellipsize = 1, driver.EllipsizeClip
		}},
		{name: "one line clipped, right to left", text: "םםם םםם", rtl: true, edit: func(a *driver.AttributedText) {
			a.MaxLines, a.Ellipsize = 1, driver.EllipsizeClip
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := centeredText(tc.text, 40, tc.rtl)
			if tc.edit != nil {
				tc.edit(&text)
			}
			l := layoutText(t, w, &text, width)
			lines := l.TextLines()
			check := func(what string, ink func(x, y int) bool) {
				t.Helper()
				for i, line := range lines {
					b := line.Bounds
					left, right := -1, -1
					for x := range width {
						for y := int(b.Origin.Y); y < int(b.Origin.Y+b.Size.Height); y++ {
							if ink(x, y) {
								if left < 0 {
									left = x
								}
								right = x + 1
							}
						}
					}
					// Pango counts the room left over in an ellipsized line's width, after its ellipsis.
					slack := 3.0
					if line.End == len(tc.text) && text.MaxLines > 1 && text.Ellipsize == driver.EllipsizeTail {
						slack = 16
					}
					if math.Abs(float64(left)-float64(b.Origin.X)) > 3 || math.Abs(float64(right)-float64(b.Origin.X+b.Size.Width)) > slack {
						t.Errorf("%s: line %d's ink is %d to %d, want its bounds %+v", what, i, left, right, b)
					}
				}
			}
			node := l.buildLayoutNode(0, 0)
			defer gskRenderNodeUnref(node)
			pix, _ := renderNodePixels(t, node, width, height)
			check("layout node", func(x, y int) bool { return pix[(y*width+x)*4+3] > 0x40 })
			mask, _ := renderNodePixels(t, l.maskNode(0, 0), width, height)
			check("mask", func(x, y int) bool { return mask[(y*width+x)*4+3] > 0x40 })
			if direct, ok := l.buildDirectNode(0, 0, 1); ok {
				defer gskRenderNodeUnref(direct)
				direct, _ := renderNodePixels(t, direct, width, height)
				check("direct node", func(x, y int) bool { return direct[(y*width+x)*4+3] > 0x40 })
			}

			for i, line := range lines {
				b := line.Bounds
				start := driver.UTF16Len(tc.text[:line.Start])
				lead := b.Origin.X
				if tc.rtl {
					lead += b.Size.Width
				}
				if text.Ellipsize != driver.EllipsizeHead {
					if r, ok := l.CaretRect(driver.Caret{Offset: start}); !ok || math.Abs(float64(r.Origin.X-lead)) > 1.5 {
						t.Errorf("line %d's first caret = %+v (%t), want x %v", i, r, ok, lead)
					}
				}
				middle := driver.Point{X: b.Origin.X + 3, Y: b.Origin.Y + b.Size.Height/2}
				if tc.rtl {
					middle.X = b.Origin.X + b.Size.Width - 3
				}
				if text.Ellipsize != driver.EllipsizeHead {
					if got := l.glyphAt(middle.X, middle.Y); got != line.Start {
						t.Errorf("press at line %d's first letter hits %d, want %d", i, got, line.Start)
					}
					if got := l.HitTest(middle).Offset; got != start {
						t.Errorf("caret nearest line %d's first letter = %d, want %d", i, got, start)
					}
				}
				for _, x := range []driver.Points{b.Origin.X - 3, b.Origin.X + b.Size.Width + 3} {
					if got := l.glyphAt(x, middle.Y); got != -1 {
						t.Errorf("press beside line %d at x %v hits %d, want none", i, x, got)
					}
				}
			}
			data, stride := drawText(t, l, width, height)
			check("cairo", func(x, y int) bool { return pixelAt(data, stride, x, y)[3] > 0x40 })
		})
	}
}

// TestCenteredIndentPlacesSpansAndInlineViews checks that a link's background, underline and selection, and an inline view, move with their centered line.
func TestCenteredIndentPlacesSpansAndInlineViews(t *testing.T) {
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	w := &window{}
	defer w.releaseTextContexts()
	text := centeredText("Link "+string(driver.AttachmentRune)+"\nnext", 40, false)
	link := text.Style
	link.Decoration = driver.TextDecorationUnderline
	text.Spans = []driver.TextSpan{{Start: 0, End: 4, Style: link, Link: true, Background: driver.TextBackground{Color: 0xff0000ff}}}
	text.Attachments = []driver.TextAttachment{{Offset: 5, Size: driver.Size{Width: 20, Height: 10}}}
	l := layoutText(t, w, &text, 200)
	defer l.Release()
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.1 }
	b := l.TextLines()[0].Bounds
	left, right := float64(b.Origin.X), float64(b.Origin.X+b.Size.Width)
	if !near((left+right)/2, 120) {
		t.Errorf("the line's bounds are %+v, want them centered at 120", b)
	}
	if len(l.under) != 1 || !near(l.under[0].x, left) {
		t.Errorf("backgrounds = %+v, want one from x %v", l.under, left)
	}
	if len(l.over) != 1 || !near(l.over[0].x, left) {
		t.Errorf("decorations = %+v, want one from x %v", l.over, left)
	}
	if at, ok := l.Attachment(0); !ok || !near(float64(at.Origin.X+at.Size.Width), right) {
		t.Errorf("inline view = %+v (%t), want it to end at x %v", at, ok, right)
	}
	if r := l.RangeRects(0, 4, nil); len(r) != 1 || !near(float64(r[0].Origin.X), left) || !near(float64(r[0].Size.Width), l.under[0].w) {
		t.Errorf("selection = %+v, want the link's background %+v", r, l.under)
	}
}
