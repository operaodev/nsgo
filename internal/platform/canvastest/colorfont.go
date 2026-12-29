package canvastest

import (
	"bytes"
	"encoding/binary"
	"slices"
)

// ColorFont clones baseTTF, renames its family to family, and attaches
// minimal CPAL v0 + COLR v0 tables giving r two colored layers (an
// orange-yellow r and a bright blue 'X').
func ColorFont(baseTTF []byte, family string, r rune) ([]byte, error) {
	if len(baseTTF) < 12 {
		return nil, errInvalidFont("too short")
	}
	sfntVersion := binary.BigEndian.Uint32(baseTTF[0:4])
	numTables := int(binary.BigEndian.Uint16(baseTTF[4:6]))
	type tableEntry struct {
		tag  [4]byte
		data []byte
	}
	tables := make(map[[4]byte][]byte, numTables+2)
	for i := range numTables {
		off := 12 + i*16
		if off+16 > len(baseTTF) {
			return nil, errInvalidFont("truncated table directory")
		}
		var tag [4]byte
		copy(tag[:], baseTTF[off:off+4])
		tOff := int(binary.BigEndian.Uint32(baseTTF[off+8 : off+12]))
		tLen := int(binary.BigEndian.Uint32(baseTTF[off+12 : off+16]))
		if tOff+tLen > len(baseTTF) {
			return nil, errInvalidFont("truncated table data")
		}
		tables[tag] = slices.Clone(baseTTF[tOff : tOff+tLen])
	}
	cmap := tables[[4]byte{'c', 'm', 'a', 'p'}]
	gid, ok := lookupCmapFormat4(cmap, r)
	if !ok {
		return nil, errInvalidFont("missing color glyph")
	}
	gidX, ok := lookupCmapFormat4(cmap, 'X')
	if !ok {
		return nil, errInvalidFont("missing 'X' glyph")
	}

	// CPAL v0: 1 palette, 2 colors (BGRA): orange-yellow and bright blue.
	var cpal bytes.Buffer
	binary.Write(&cpal, binary.BigEndian, uint16(0))  // version
	binary.Write(&cpal, binary.BigEndian, uint16(2))  // numPaletteEntries
	binary.Write(&cpal, binary.BigEndian, uint16(1))  // numPalettes
	binary.Write(&cpal, binary.BigEndian, uint16(2))  // numColorRecords
	binary.Write(&cpal, binary.BigEndian, uint32(14)) // colorRecordsArrayOffset
	binary.Write(&cpal, binary.BigEndian, uint16(0))  // colorRecordIndices[0]
	cpal.Write([]byte{0x00, 0xc8, 0xff, 0xff})        // color 0: BGRA -> R=255, G=200, B=0
	cpal.Write([]byte{0xff, 0x3c, 0x00, 0xff})        // color 1: BGRA -> R=0, G=60, B=255
	tables[[4]byte{'C', 'P', 'A', 'L'}] = cpal.Bytes()

	// COLR v0: base glyph r -> layer 0 (r, color 0) + layer 1 ('X', color 1).
	var colr bytes.Buffer
	binary.Write(&colr, binary.BigEndian, uint16(0))  // version
	binary.Write(&colr, binary.BigEndian, uint16(1))  // numBaseGlyphRecords
	binary.Write(&colr, binary.BigEndian, uint32(14)) // baseGlyphRecordsOffset
	binary.Write(&colr, binary.BigEndian, uint32(20)) // layerRecordsOffset
	binary.Write(&colr, binary.BigEndian, uint16(2))  // numLayerRecords
	binary.Write(&colr, binary.BigEndian, gid)        // baseGlyphRecord.glyphID
	binary.Write(&colr, binary.BigEndian, uint16(0))  // firstLayerIndex
	binary.Write(&colr, binary.BigEndian, uint16(2))  // numLayers
	binary.Write(&colr, binary.BigEndian, gid)        // layer 0: r
	binary.Write(&colr, binary.BigEndian, uint16(0))  // paletteIndex 0 (orange-yellow)
	binary.Write(&colr, binary.BigEndian, gidX)       // layer 1: 'X'
	binary.Write(&colr, binary.BigEndian, uint16(1))  // paletteIndex 1 (bright blue)
	tables[[4]byte{'C', 'O', 'L', 'R'}] = colr.Bytes()

	// Replace name table so fontconfig resolves the font under family.
	tables[[4]byte{'n', 'a', 'm', 'e'}] = buildNameTable(family)

	// Zero head.checkSumAdjustment before computing checksums.
	head := tables[[4]byte{'h', 'e', 'a', 'd'}]
	if len(head) < 12 {
		return nil, errInvalidFont("invalid head table")
	}
	binary.BigEndian.PutUint32(head[8:12], 0)

	ordered := make([]tableEntry, 0, len(tables))
	for tag, data := range tables {
		ordered = append(ordered, tableEntry{tag: tag, data: data})
	}
	slices.SortFunc(ordered, func(a, b tableEntry) int {
		return bytes.Compare(a.tag[:], b.tag[:])
	})

	n := uint16(len(ordered))
	entrySelector := uint16(0)
	maxPow2 := uint16(1)
	for maxPow2*2 <= n {
		maxPow2 *= 2
		entrySelector++
	}
	searchRange := maxPow2 * 16
	rangeShift := n*16 - searchRange

	var out bytes.Buffer
	binary.Write(&out, binary.BigEndian, sfntVersion)
	binary.Write(&out, binary.BigEndian, n)
	binary.Write(&out, binary.BigEndian, searchRange)
	binary.Write(&out, binary.BigEndian, entrySelector)
	binary.Write(&out, binary.BigEndian, rangeShift)

	dataOff := uint32(12 + int(n)*16)
	headOff := uint32(0)
	for _, e := range ordered {
		if e.tag == [4]byte{'h', 'e', 'a', 'd'} {
			headOff = dataOff
		}
		out.Write(e.tag[:])
		binary.Write(&out, binary.BigEndian, sfntChecksum(e.data))
		binary.Write(&out, binary.BigEndian, dataOff)
		binary.Write(&out, binary.BigEndian, uint32(len(e.data)))
		dataOff += uint32((len(e.data) + 3) &^ 3)
	}
	for _, e := range ordered {
		out.Write(e.data)
		for out.Len()%4 != 0 {
			out.WriteByte(0)
		}
	}
	buf := out.Bytes()
	adj := uint32(0xB1B0AFBA) - sfntChecksum(buf)
	binary.BigEndian.PutUint32(buf[headOff+8:headOff+12], adj)
	return buf, nil
}

type errInvalidFont string

func (e errInvalidFont) Error() string { return string(e) }

func sfntChecksum(data []byte) uint32 {
	var sum uint32
	for i := 0; i < len(data); i += 4 {
		var word [4]byte
		copy(word[:], data[i:])
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}

func lookupCmapFormat4(cmap []byte, r rune) (uint16, bool) {
	if len(cmap) < 4 {
		return 0, false
	}
	numSub := int(binary.BigEndian.Uint16(cmap[2:4]))
	for i := range numSub {
		off := 4 + i*8
		if off+8 > len(cmap) {
			break
		}
		subOff := int(binary.BigEndian.Uint32(cmap[off+4 : off+8]))
		if subOff+14 > len(cmap) || binary.BigEndian.Uint16(cmap[subOff:subOff+2]) != 4 {
			continue
		}
		segCount := int(binary.BigEndian.Uint16(cmap[subOff+6:subOff+8])) / 2
		endOff := subOff + 14
		startOff := endOff + segCount*2 + 2
		deltaOff := startOff + segCount*2
		rangeOff := deltaOff + segCount*2
		if rangeOff+segCount*2 > len(cmap) {
			continue
		}
		code := uint16(r)
		for s := range segCount {
			endCode := binary.BigEndian.Uint16(cmap[endOff+s*2 : endOff+s*2+2])
			startCode := binary.BigEndian.Uint16(cmap[startOff+s*2 : startOff+s*2+2])
			if code < startCode || code > endCode {
				continue
			}
			idDelta := int16(binary.BigEndian.Uint16(cmap[deltaOff+s*2 : deltaOff+s*2+2]))
			idRangeOffset := binary.BigEndian.Uint16(cmap[rangeOff+s*2 : rangeOff+s*2+2])
			if idRangeOffset == 0 {
				return uint16(int32(code) + int32(idDelta)), true
			}
			idxPos := rangeOff + s*2 + int(idRangeOffset) + int(code-startCode)*2
			if idxPos+2 > len(cmap) {
				return 0, false
			}
			gid := binary.BigEndian.Uint16(cmap[idxPos : idxPos+2])
			if gid == 0 {
				return 0, false
			}
			return uint16(int32(gid) + int32(idDelta)), true
		}
	}
	return 0, false
}

func buildNameTable(family string) []byte {
	type rec struct {
		id  uint16
		val string
	}
	recs := []rec{
		{1, family},              // Font Family
		{2, "Regular"},           // Subfamily
		{3, family + "-Regular"}, // Unique ID
		{4, family},              // Full Name
		{6, family},              // PostScript Name
	}
	var strBuf bytes.Buffer
	type encoded struct {
		id     uint16
		offset uint16
		length uint16
	}
	enc := make([]encoded, len(recs))
	for i, r := range recs {
		off := uint16(strBuf.Len())
		for _, ch := range r.val {
			binary.Write(&strBuf, binary.BigEndian, uint16(ch))
		}
		enc[i] = encoded{id: r.id, offset: off, length: uint16(strBuf.Len()) - off}
	}
	var out bytes.Buffer
	storageOff := uint16(6 + len(enc)*12)
	binary.Write(&out, binary.BigEndian, uint16(0))        // format
	binary.Write(&out, binary.BigEndian, uint16(len(enc))) // count
	binary.Write(&out, binary.BigEndian, storageOff)       // stringOffset
	for _, e := range enc {
		binary.Write(&out, binary.BigEndian, uint16(3))      // platformID: Windows
		binary.Write(&out, binary.BigEndian, uint16(1))      // encodingID: Unicode BMP
		binary.Write(&out, binary.BigEndian, uint16(0x0409)) // languageID: en-US
		binary.Write(&out, binary.BigEndian, e.id)
		binary.Write(&out, binary.BigEndian, e.length)
		binary.Write(&out, binary.BigEndian, e.offset)
	}
	out.Write(strBuf.Bytes())
	return out.Bytes()
}
