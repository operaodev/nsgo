//go:build android && nsgotest

package android

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

func TestTextRPCReportsErrorsAndRecoversOnDevice(t *testing.T) {
	live, err := testhost.Current().Open(func(*core.Scope) core.Node { return core.View{} }, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	live.Sync()
	s := live.(*testSurface).s
	for _, tc := range []struct {
		kind byte
		want string
	}{
		{textPrepare, "EOFException"},
		{textMeasure, "unknown prepared text"},
		{textCarets, "unknown text layout"},
		{255, "unknown text operation"},
	} {
		_, got := s.textRPC.call(tc.kind, textTimeout, func(w *writer) { w.u32(0) })
		if got.err == nil || !strings.Contains(got.err.Error(), tc.want) {
			t.Fatalf("%s error = %v, want %q", textOperation(tc.kind), got.err, tc.want)
		}
	}
	a := driver.AttributedText{Text: "RPC text", Style: driver.TextStyle{Font: driver.Font{Size: 16}}}
	missing := preparedText{s: s, ready: true, text: a}
	if size := missing.Measure(120); size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("a failed measurement returned an empty estimate: %+v", size)
	}
	p := s.Prepare(&a)
	defer p.Release()
	size := p.Measure(120)
	l := p.Layout(size).(*textLayout)
	defer l.Release()
	if size.Width <= 0 || size.Height <= 0 || !l.native || len(l.TextLines()) != 1 || len(l.caretLines()) != 1 {
		t.Fatalf("text RPCs did not recover after the rejected requests: size %+v, native %t", size, l.native)
	}
	legacy := preparedText{s: s, id: s.ids.Add(1), text: a}
	_, legacy.ready = s.requestText(textPrepare, func(w *writer) {
		writeLegacyPreparedText(w, legacy.id, &a)
	})
	defer legacy.Release()
	if old := legacy.Measure(120); !legacy.ready || old != size {
		t.Fatalf("legacy prepare returned %+v, want %+v (ready %t)", old, size, legacy.ready)
	}
}

// Withhold the rest of a picture while the native text engine prepares,
// measures and lays out a string on the same pipe.
func TestTextRPCPassesAnUnfinishedImageOnDevice(t *testing.T) {
	live, err := testhost.Current().Open(func(*core.Scope) core.Node { return core.View{} }, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	live.Sync()
	s := live.(*testSurface).s
	for end := time.Now().Add(2 * time.Second); !s.bulkReady.Load(); {
		if time.Now().After(end) {
			t.Fatal("runtime did not acknowledge bulk transfers")
		}
		time.Sleep(time.Millisecond)
	}

	// An image for a node no longer mounted still goes through the runtime
	// framing and image dispatch, and is discarded on the UI thread.
	const bytes = 2 * bulkChunk
	var metadata writer
	metadata.u32(0)
	metadata.u32(^uint32(0))
	metadata.u32(1)
	metadata.byte(imageSource)
	metadata.floats(1, 0, 0)
	metadata.u32(bytes)
	var fragments [][]byte
	var encode bulkWriter
	if err := encode.write(msgImage, metadata.buf, make([]byte, bytes), func(part []byte) error {
		fragments = append(fragments, append([]byte(nil), part...))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	send := func(part []byte) {
		t.Helper()
		if err := s.sendExtended(extBulk, func(w *writer) { w.buf = append(w.buf, part...) }); err != nil {
			t.Fatal(err)
		}
	}
	send(fragments[0])

	p := s.Prepare(&driver.AttributedText{Text: "text ahead of a picture", Style: driver.TextStyle{Font: driver.Font{Size: 16}}})
	defer p.Release()
	size := p.Measure(160)
	layout := p.Layout(size).(*textLayout)
	defer layout.Release()
	if !layout.native || size.Width <= 0 || len(layout.TextLines()) == 0 {
		t.Fatalf("text did not finish natively with an incomplete image: %+v, native %t", size, layout.native)
	}
	for _, part := range fragments[1:] {
		send(part)
	}
	live.Sync()
}

func TestTextCachesFollowEngineAndSurfaceLifetimesOnDevice(t *testing.T) {
	live, err := testhost.Current().Open(func(*core.Scope) core.Node { return core.View{} }, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	live.Sync()
	target := live.(*testSurface)
	s := target.s
	step := func(op map[string]any) {
		t.Helper()
		if err := target.do(op); err != nil {
			t.Fatal(err)
		}
	}
	text := driver.AttributedText{Text: "Engine-owned 甲😀", Style: driver.TextStyle{Font: driver.Font{Size: 16}}}
	check := func(owner uint32) *preparedText {
		t.Helper()
		p := s.prepare(owner, &text)
		size := p.Measure(200)
		layout := p.Layout(size).(*textLayout)
		if !p.ready || !layout.native || size.Height <= 0 || len(layout.TextLines()) == 0 || len(layout.caretLines()) == 0 {
			t.Fatalf("surface %d text unavailable: size %+v, ready %t, native %t", owner, size, p.ready, layout.native)
		}
		layout.Release()
		return &p
	}
	primary := check(0)
	defer primary.Release()
	step(map[string]any{"op": "detach-view"})
	defer func() { _ = target.do(map[string]any{"op": "reattach-view"}) }()
	check(0).Release()
	const first, second = uint32(0x7fff0001), uint32(0x7fff0002)
	for id, density := range map[uint32]float64{first: 1.25, second: 2.5} {
		step(map[string]any{"op": "text-cache-surface", "surface": id, "density": density})
		defer func(id uint32) {
			_ = target.do(map[string]any{"op": "text-cache-surface", "surface": id, "remove": true})
		}(id)
	}
	removed, sibling := check(first), check(second)
	defer removed.Release()
	defer sibling.Release()
	step(map[string]any{"op": "text-cache-surface", "surface": first, "remove": true})
	measure := func(p *preparedText) textReply {
		_, reply := s.textRPC.call(textMeasure, textTimeout, func(w *writer) {
			w.u32(p.id)
			w.float(200)
			w.u32(p.owner)
		})
		return reply
	}
	if reply := measure(removed); reply.err == nil || !strings.Contains(reply.err.Error(), "unknown text surface") {
		t.Fatalf("removed surface reply = %v", reply.err)
	}
	step(map[string]any{"op": "text-cache-surface", "surface": first, "density": 2.5})
	if reply := measure(removed); reply.err == nil || !strings.Contains(reply.err.Error(), "unknown prepared text") {
		t.Fatalf("recreated surface retained old text: %v", reply.err)
	}
	check(first).Release()
	if reply := measure(sibling); reply.err != nil {
		t.Fatalf("removing another surface discarded sibling text: %v", reply.err)
	}
	step(map[string]any{"op": "reattach-view"})
	if reply := measure(primary); reply.err != nil {
		t.Fatalf("reattaching lost the primary cache: %v", reply.err)
	}
	var request writer
	request.u64(1)
	request.byte(textPrepare)
	request.u32(1)
	writeTextPrepare(&request, &text, 0)
	step(map[string]any{"op": "text-cache-engine-close", "request": base64.StdEncoding.EncodeToString(request.buf)})
	if reply := measure(primary); reply.err != nil {
		t.Fatalf("closing another engine discarded primary text: %v", reply.err)
	}
}

func TestTextRPCCanvasLanguageDrawsAndMatchesMeasure(t *testing.T) {
	const (
		// A multiple of 8 points is whole pixels at every common density, such as 2.625, so rows of the same glyphs have the same pixels.
		rowPt   = 56
		canvasW = 240
		canvasH = 10 * rowPt
		sample  = "骨直。"
		xStart  = 10
		fontPt  = 36
	)
	baseline := func(row int) float32 { return float32(row*rowPt + 42) }
	var measured struct {
		ja     float32
		zhHans float32
	}
	gradient := core.CanvasLinear(xStart, 0, xStart+120, 0,
		core.GradientStop{Offset: 0, Color: core.RGB(0x1122aa)},
		core.GradientStop{Offset: 1, Color: core.RGB(0xcc2244)},
	)
	ready := make(chan struct{}, 1)
	live, err := testhost.Current().Open(func(*core.Scope) core.Node {
		return core.View{
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Background: core.RGB(0xffffff)},
			Children: []core.Node{
				core.Canvas{
					Style: core.Style{Width: core.Pt(canvasW), Height: core.Pt(canvasH)},
					Draw: func(d *core.Drawing, size core.Size) {
						d.SetFillColor(core.RGB(0xffffff)).FillRect(0, 0, float32(size.Width), float32(size.Height))
						fDefault := core.Font{Size: fontPt}
						fJa := core.Font{Size: fontPt, Language: "ja"}
						fZh := core.Font{Size: fontPt, Language: "zh-Hans"}
						measured.ja = d.MeasureText(sample, fJa)
						measured.zhHans = d.MeasureText(sample, fZh)

						// Rows 0..3: filled default, ja, default (reset after ja), zh-Hans, with end-of-advance markers.
						d.SetFillColor(core.RGB(0x111111))
						d.FillText(sample, xStart, baseline(0), fDefault)
						d.FillText(sample, xStart, baseline(1), fJa)
						d.FillText(sample, xStart, baseline(2), fDefault)
						d.FillText(sample, xStart, baseline(3), fZh)

						d.SetFillColor(core.RGB(0x00aa44))
						d.FillRect(xStart+measured.ja+2, 1*rowPt+8, 2, 42)
						d.FillRect(xStart+measured.zhHans+2, 3*rowPt+8, 2, 42)

						// Rows 4..5: stroked ja vs zh-Hans.
						d.SetStrokeColor(core.RGB(0x111111)).SetLineWidth(1.5)
						d.StrokeText(sample, xStart, baseline(4), fJa)
						d.StrokeText(sample, xStart, baseline(5), fZh)

						// Rows 6..7: gradient ja vs zh-Hans.
						d.SetFillGradient(gradient)
						d.FillText(sample, xStart, baseline(6), fJa)
						d.FillText(sample, xStart, baseline(7), fZh)

						// Rows 8..9: shadowed + geometric-precision ja vs zh-Hans.
						d.Save()
						d.SetFillColor(core.RGB(0x111111))
						d.SetShadow(core.RGBA(0x2266cc, 0.75), 3, 3, 4)
						d.SetTextRendering(core.TextRenderingGeometricPrecision)
						d.FillText(sample, xStart, baseline(8), fJa)
						d.FillText(sample, xStart, baseline(9), fZh)
						d.Restore()

						select {
						case ready <- struct{}{}:
						default:
						}
					},
				},
			},
		}
	}, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := live.(*testSurface)
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("canvas Draw did not run")
	}
	live.Sync()

	ratio := float64(math.Float32frombits(s.s.ratio.Load()))
	if !(ratio > 0) {
		ratio = 1
	}
	px := func(pt float64) int { return int(math.Round(pt * ratio)) }

	var img image.Image
	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := s.Screenshot()
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		img = decoded
		b := img.Bounds()
		hasInk := false
		for y := px(10); y < px(52) && y < b.Dy() && !hasInk; y++ {
			for x := px(xStart); x < px(140) && x < b.Dx(); x++ {
				c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
				if c.R < 200 || c.G < 200 || c.B < 200 {
					hasInk = true
					break
				}
			}
		}
		if hasInk {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canvas text ink did not appear in screenshot")
		}
		time.Sleep(30 * time.Millisecond)
	}

	rowBounds := func(row int) (y0, y1 int) {
		y0 = px(float64(row * rowPt))
		return y0 + px(8), min(y0+px(54), img.Bounds().Dy())
	}
	bandBytes := func(row int, maxXPt float64) []uint8 {
		b := img.Bounds()
		y0, y1 := rowBounds(row)
		x0, x1 := max(px(xStart-2), 0), min(px(maxXPt), b.Dx())
		out := make([]uint8, 0, (y1-y0)*(x1-x0)*3)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
				out = append(out, c.R, c.G, c.B)
			}
		}
		return out
	}

	compareMaxX := min(float64(xStart+measured.ja), float64(xStart+measured.zhHans))
	defaultBefore := bandBytes(0, compareMaxX)
	jaFill := bandBytes(1, compareMaxX)
	defaultAfter := bandBytes(2, compareMaxX)
	zhFill := bandBytes(3, compareMaxX)

	if !slices.Equal(defaultBefore, defaultAfter) {
		t.Fatal("empty-language FillText after \"ja\" kept the previous op's text locale")
	}
	if slices.Equal(jaFill, zhFill) {
		t.Fatal("filled \"骨直。\" in \"ja\" and \"zh-Hans\" rendered identical pixels")
	}
	if slices.Equal(bandBytes(4, 130), bandBytes(5, 130)) {
		t.Fatal("stroked \"骨直。\" in \"ja\" and \"zh-Hans\" rendered identical pixels")
	}
	if slices.Equal(bandBytes(6, 130), bandBytes(7, 130)) {
		t.Fatal("gradient \"骨直。\" in \"ja\" and \"zh-Hans\" rendered identical pixels")
	}
	if slices.Equal(bandBytes(8, 135), bandBytes(9, 135)) {
		t.Fatal("shadowed geometric-precision \"骨直。\" in \"ja\" and \"zh-Hans\" rendered identical pixels")
	}

	checkInkWidth := func(name string, row int, measuredWidth float32) {
		b := img.Bounds()
		y0, y1 := rowBounds(row)
		minX, maxX := b.Dx(), -1
		limitX := min(px(float64(xStart+measuredWidth)+1.5), b.Dx())
		for y := y0; y < y1; y++ {
			for x := max(px(xStart-2), 0); x < limitX; x++ {
				c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
				// Ignore the green end-of-advance marker drawn past xStart + measuredWidth + 2.
				if c.G > c.R+40 && c.G > c.B+40 {
					continue
				}
				if c.R < 235 || c.G < 235 || c.B < 235 {
					minX = min(minX, x)
					maxX = max(maxX, x)
				}
			}
		}
		if maxX < minX {
			t.Fatalf("%s: found no drawn glyph ink", name)
		}
		inkSpanPt := float64(maxX-minX+1) / ratio
		// "骨直。" is 2 full Han glyphs plus an ideographic full stop whose ink sits in the third em cell.
		if inkSpanPt < float64(measuredWidth)*0.65 || float64(maxX)/ratio > float64(xStart+measuredWidth)+1.5 {
			t.Fatalf("%s: ink span = %.2f pt (maxX=%.2f pt), MeasureText = %.2f pt",
				name, inkSpanPt, float64(maxX)/ratio, measuredWidth)
		}
	}
	checkInkWidth("ja", 1, measured.ja)
	checkInkWidth("zh-Hans", 3, measured.zhHans)
}
