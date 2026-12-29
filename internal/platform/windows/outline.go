//go:build windows

package windows

import (
	"runtime"
	"sync/atomic"
	"unsafe"
)

// glyphOutlines turns a laid-out text's glyphs into path geometries, for canvases to stroke and to fill with geometric precision: DirectWrite draws the layout through outliner, an IDWriteTextRenderer of NSGo's, whose DrawGlyphRun asks each monochrome run's font face for its glyphs' outline.

var (
	iidDWriteTextRenderer = parseGUID("ef8a8135-5cc6-45fe-8825-c5a0724eb819")
	iidDWritePixelSnap    = parseGUID("eaf3a2da-ecf4-4d24-b644-b34f6842024b")
	colorGlyphFormats     atomic.Uint32
)

// outliner is the renderer DirectWrite draws a layout through.
type outliner struct {
	vtbl     *[10]uintptr
	layout   *comObject
	factory  *comObject
	baseline float32
	fill     bool
	runs     []*comObject
	nonColor []textRange
	color    bool
	// faces, when set, collects each run's font descent instead of its
	// outlines (runFontDescents).
	faces *[]runDescent
}

// runDescent is how far below the baseline the font a run of a layout's
// text units from start to end is drawn in reaches, in points.
type runDescent struct {
	start, end uint32
	descent    float32
}

// runFontDescents returns the descent of each run's font as DirectWrite
// draws layout, fallback fonts included, in drawing order.
func runFontDescents(layout *comObject) []runDescent {
	var faces []runDescent
	o := &outliner{vtbl: &outlinerVtbl, layout: layout, faces: &faces}
	layout.callF(layoutDraw, 0b1100, 0, uintptr(unsafe.Pointer(o)), f32(0), f32(0))
	runtime.KeepAlive(o)
	return faces
}

// fontFaceGetMetrics is IDWriteFontFace::GetMetrics.
const fontFaceGetMetrics = 8

// fontDescent returns the descent of run's font face at its size.
func fontDescent(run *glyphRun) float32 {
	var fm fontMetrics
	run.fontFace.call(fontFaceGetMetrics, uintptr(unsafe.Pointer(&fm)))
	if fm.designUnitsPerEm == 0 {
		return 0
	}
	return float32(fm.descent) / float32(fm.designUnitsPerEm) * run.emSize
}

// glyphOffset is DWRITE_GLYPH_OFFSET.
type glyphOffset struct {
	advanceOffset  float32
	ascenderOffset float32
}

// glyphRun is DWRITE_GLYPH_RUN.
type glyphRun struct {
	fontFace  *comObject
	emSize    float32
	count     uint32
	indices   *uint16
	advances  *float32
	offsets   *glyphOffset
	sideways  int32
	bidiLevel uint32
}

// glyphRunDescription is DWRITE_GLYPH_RUN_DESCRIPTION.
type glyphRunDescription struct {
	locale   *uint16
	text     *uint16
	length   uint32
	clusters *uint16
	position uint32
}

func sliceGlyphRun(run *glyphRun, start, count uint32) glyphRun {
	sub := *run
	sub.count = count
	if sub.indices != nil {
		sub.indices = (*uint16)(unsafe.Add(unsafe.Pointer(sub.indices), uintptr(start)*unsafe.Sizeof(uint16(0))))
	}
	if sub.advances != nil {
		sub.advances = (*float32)(unsafe.Add(unsafe.Pointer(sub.advances), uintptr(start)*unsafe.Sizeof(float32(0))))
	}
	if sub.offsets != nil {
		sub.offsets = (*glyphOffset)(unsafe.Add(unsafe.Pointer(sub.offsets), uintptr(start)*unsafe.Sizeof(glyphOffset{})))
	}
	return sub
}

// hasColorGlyphRun reports whether run carries any color glyph representation
// (COLR v0/v1, OpenType-SVG, or CBDT/sbix bitmap glyphs).
func hasColorGlyphRun(run *glyphRun, desc *glyphRunDescription) bool {
	if run == nil || run.count == 0 || run.fontFace == nil {
		return false
	}
	if color, ok := colorGlyphRun4(run, desc); ok {
		return color
	}
	// Before Windows 10 1607 DirectWrite knows COLR v0 alone.
	f2 := theDWriteFactory2()
	if f2 == nil {
		return false
	}
	var enum *comObject
	if failed(f2.callF(dw2TranslateColorGlyphRun, 0b11, f32(0), f32(0), uintptr(unsafe.Pointer(run)),
		uintptr(unsafe.Pointer(desc)), 0, 0, 0, uintptr(unsafe.Pointer(&enum)))) || enum == nil {
		return false
	}
	enum.release()
	return true
}

// colorGlyphRun4 asks IDWriteFactory4 whether run has color glyphs in any
// format; ok is false when it cannot tell.
func colorGlyphRun4(run *glyphRun, desc *glyphRunDescription) (color, ok bool) {
	f4 := theDWriteFactory4()
	if f4 == nil {
		return false, false
	}
	translate := func(formats uint32) (uintptr, *comObject) {
		var enum *comObject
		hr := f4.callPoint(dw4TranslateColorGlyphRun, 0, 0, uintptr(unsafe.Pointer(run)),
			uintptr(unsafe.Pointer(desc)), uintptr(formats), 0, 0, 0, uintptr(unsafe.Pointer(&enum)))
		return hr, enum
	}
	formats := colorGlyphFormats.Load()
	if formats == 0 {
		formats = dwGlyphImageFormatsColor | dwGlyphImageFormatsCOLRPaintTree
	}
	hr, enum := translate(formats)
	if uint32(hr) == eInvalidArg && formats != dwGlyphImageFormatsColor {
		// Windows before COLR v1 rejects its format.
		colorGlyphFormats.Store(dwGlyphImageFormatsColor)
		hr, enum = translate(dwGlyphImageFormatsColor)
	}
	if uint32(hr) == dwriteErrNoColor {
		return false, true
	}
	if failed(hr) || enum == nil {
		return false, false
	}
	enum.release()
	return true, true
}

// glyphOutlines returns the outlines of layout's monochrome runs in the
// layout's space, on the line whose baseline is baseline below its top, the
// UTF-16 ranges those outlined runs cover, and whether any run has color
// glyphs, such as COLR emoji, whose outlines are only their silhouettes; the
// caller releases the geometries. When fill is false, every run is outlined.
func glyphOutlines(factory, layout *comObject, baseline float32, fill bool) ([]*comObject, []textRange, bool) {
	o := &outliner{vtbl: &outlinerVtbl, layout: layout, factory: factory, baseline: baseline, fill: fill}
	layout.callF(layoutDraw, 0b1100, 0, uintptr(unsafe.Pointer(o)), f32(0), f32(0))
	runtime.KeepAlive(o)
	return o.runs, o.nonColor, o.color
}

// monochromeRanges returns the UTF-16 ranges of layout's glyphs without
// colors, and whether any glyph has them, outlining none.
func monochromeRanges(layout *comObject) ([]textRange, bool) {
	_, nonColor, color := glyphOutlines(nil, layout, 0, true)
	return nonColor, color
}

func outlinerQueryInterface(o *outliner, iid *guid, out *unsafe.Pointer) uintptr {
	if *iid == iidUnknown || *iid == iidDWriteTextRenderer || *iid == iidDWritePixelSnap {
		*out = unsafe.Pointer(o)
		return sOK
	}
	*out = nil
	return eNoInterface
}

// The outliner lives as long as glyphOutlines, which outlasts the draw.
func outlinerAddRef(*outliner) uintptr  { return 1 }
func outlinerRelease(*outliner) uintptr { return 1 }

func outlinerSnapping(_ *outliner, _ uintptr, disabled *int32) uintptr {
	*disabled = 1
	return sOK
}

func outlinerTransform(_ *outliner, _ uintptr, m *matrix3x2) uintptr {
	*m = identity.d2d()
	return sOK
}

func outlinerPixelsPerDip(_ *outliner, _ uintptr, ppd *float32) uintptr {
	*ppd = 1
	return sOK
}

// glyphRun outlines a run (or its monochrome clusters when mixed with color
// glyphs in one font), moved to its origin in the layout so one brush space
// serves every run. Callbacks cannot read the baseline origin, which
// DirectWrite passes as floats, so the run's x is where the layout places its
// first character and its y the line's baseline.
func (o *outliner) glyphRun(run *glyphRun, desc *glyphRunDescription) uintptr {
	if run == nil || run.count == 0 || run.fontFace == nil {
		return sOK
	}
	if o.faces != nil {
		if desc != nil {
			*o.faces = append(*o.faces, runDescent{desc.position, desc.position + desc.length, fontDescent(run)})
		}
		return sOK
	}
	var x, y float32
	var metrics hitTestMetrics
	if desc != nil {
		o.layout.call(layoutHitTestTextPosition, uintptr(desc.position), 0, uintptr(unsafe.Pointer(&x)),
			uintptr(unsafe.Pointer(&y)), uintptr(unsafe.Pointer(&metrics)))
	}
	if o.fill && hasColorGlyphRun(run, desc) {
		o.color = true
		if run.count <= 1 || run.advances == nil || desc == nil || desc.length == 0 || desc.clusters == nil {
			return sOK
		}
		var stack [16]bool
		glyphColor := stack[:0]
		if int(run.count) <= len(stack) {
			glyphColor = stack[:run.count]
		} else {
			glyphColor = make([]bool, run.count)
		}
		for i := range run.count {
			sub := sliceGlyphRun(run, i, 1)
			glyphColor[i] = hasColorGlyphRun(&sub, nil)
		}
		advances := unsafe.Slice(run.advances, int(run.count))
		clusters := unsafe.Slice(desc.clusters, int(desc.length))
		for _, s := range planHybridGlyphRun(run.count, advances, run.bidiLevel&1 != 0, glyphColor, desc.position, clusters) {
			if o.addOutline(run, s, x) {
				o.nonColor = appendTextRange(o.nonColor, s.textStart, s.textLen)
			}
		}
		return sOK
	}
	var textPos, textLen uint32
	if desc != nil {
		textPos, textLen = desc.position, desc.length
	}
	if o.addOutline(run, glyphOutlineSlice{start: 0, count: run.count, textStart: textPos, textLen: textLen}, x) && o.fill {
		o.nonColor = appendTextRange(o.nonColor, textPos, textLen)
	}
	return sOK
}

// addOutline adds the outline of a slice of run, and reports whether it did.
// Without a factory, which monochromeRanges leaves out, it adds none.
func (o *outliner) addOutline(run *glyphRun, s glyphOutlineSlice, x float32) bool {
	if o.factory == nil {
		return true
	}
	sub := sliceGlyphRun(run, s.start, s.count)
	var geometry, sink *comObject
	if failed(o.factory.call(d2dFactoryCreatePathGeometry, uintptr(unsafe.Pointer(&geometry)))) || geometry == nil {
		return false
	}
	if failed(geometry.call(pathOpen, uintptr(unsafe.Pointer(&sink)))) || sink == nil {
		geometry.release()
		return false
	}
	hr := sub.fontFace.callF(fontFaceGlyphOutline, 0b1, f32(sub.emSize),
		uintptr(unsafe.Pointer(sub.indices)), uintptr(unsafe.Pointer(sub.advances)), uintptr(unsafe.Pointer(sub.offsets)),
		uintptr(sub.count), uintptr(sub.sideways), uintptr(sub.bidiLevel&1), sink.ptr())
	closeHR := sink.call(sinkClose)
	sink.release()
	defer geometry.release()
	if failed(hr) || failed(closeHR) {
		return false
	}
	at := translation(float64(x+s.dx), float64(o.baseline)).d2d()
	var moved *comObject
	if failed(o.factory.call(d2dFactoryCreateTransformedGeometry, geometry.ptr(), uintptr(unsafe.Pointer(&at)),
		uintptr(unsafe.Pointer(&moved)))) || moved == nil {
		return false
	}
	o.runs = append(o.runs, moved)
	return true
}
