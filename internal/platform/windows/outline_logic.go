package windows

// textRange is a UTF-16 range on an IDWriteTextLayout.
type textRange struct{ start, length uint32 }

// glyphOutlineSlice describes a contiguous monochrome sub-run of glyphs within
// a DWRITE_GLYPH_RUN to outline at baselineX + dx and its corresponding UTF-16
// range in the layout.
type glyphOutlineSlice struct {
	start, count       uint32
	dx                 float32
	textStart, textLen uint32
}

// appendTextRange appends [start, start+length) to ranges, coalescing adjacent
// or overlapping ranges so SetDrawingEffect makes the fewest calls.
func appendTextRange(ranges []textRange, start, length uint32) []textRange {
	if length == 0 {
		return ranges
	}
	end := start + length
	for i := range ranges {
		r := &ranges[i]
		rEnd := r.start + r.length
		if start <= rEnd && end >= r.start {
			lo := min(r.start, start)
			hi := max(rEnd, end)
			r.start, r.length = lo, hi-lo
			return compactTextRanges(ranges)
		}
	}
	return append(ranges, textRange{start: start, length: length})
}

func compactTextRanges(ranges []textRange) []textRange {
	for i := 0; i < len(ranges); i++ {
		for j := i + 1; j < len(ranges); {
			a, b := ranges[i], ranges[j]
			aEnd, bEnd := a.start+a.length, b.start+b.length
			if b.start <= aEnd && bEnd >= a.start {
				lo := min(a.start, b.start)
				hi := max(aEnd, bEnd)
				ranges[i] = textRange{start: lo, length: hi - lo}
				ranges = append(ranges[:j], ranges[j+1:]...)
				j = i + 1
				continue
			}
			j++
		}
	}
	return ranges
}

// planHybridGlyphRun splits a glyph run that contains at least one color glyph
// into its monochrome cluster slices so ordinary characters sharing a font face
// with color glyphs still fill as geometric-precision outlines while color
// clusters remain on DirectWrite. It declines splitting when all glyphs are
// colored or when advances or cluster mappings cannot isolate UTF-16 ranges.
func planHybridGlyphRun(count uint32, advances []float32, rtl bool, glyphColor []bool, textPos uint32, clusters []uint16) []glyphOutlineSlice {
	if count == 0 || len(glyphColor) != int(count) {
		return nil
	}
	hasMono := false
	for _, c := range glyphColor {
		if !c {
			hasMono = true
			break
		}
	}
	if !hasMono || len(advances) != int(count) || len(clusters) == 0 || clusters[0] != 0 {
		return nil
	}
	for i, g := range clusters {
		if uint32(g) >= count || (i > 0 && g < clusters[i-1]) {
			return nil
		}
	}

	var out []glyphOutlineSlice
	var runOpen bool
	var gStart, gEnd uint32
	var uStart, uEnd int

	flush := func() {
		if !runOpen {
			return
		}
		var sum float64
		for g := uint32(0); g < gStart; g++ {
			sum += float64(advances[g])
		}
		dx := float32(sum)
		if rtl {
			dx = -dx
		}
		out = append(out, glyphOutlineSlice{
			start:     gStart,
			count:     gEnd - gStart,
			dx:        dx,
			textStart: textPos + uint32(uStart),
			textLen:   uint32(uEnd - uStart),
		})
		runOpen = false
	}

	for u0 := 0; u0 < len(clusters); {
		c0 := clusters[u0]
		u1 := u0 + 1
		for u1 < len(clusters) && clusters[u1] == c0 {
			u1++
		}
		cg0 := uint32(c0)
		cg1 := count
		if u1 < len(clusters) {
			cg1 = uint32(clusters[u1])
		}
		mono := cg1 > cg0
		for g := cg0; mono && g < cg1; g++ {
			if glyphColor[g] {
				mono = false
			}
		}
		if mono {
			if !runOpen {
				runOpen = true
				gStart, uStart = cg0, u0
			}
			gEnd, uEnd = cg1, u1
		} else {
			flush()
		}
		u0 = u1
	}
	flush()
	return out
}
