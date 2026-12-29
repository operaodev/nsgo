//go:build !nsgo_nowoff

package driver

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"sort"

	"github.com/nsgo-dev/nsgo/internal/brotli"
)

// SetWOFF2Dictionary installs the RFC 7932 static Brotli dictionary fetched on
// demand alongside the lazy WOFF WebAssembly chunk.
func SetWOFF2Dictionary(data []byte) {
	brotli.SetDictionary(data)
}

// ensureWOFFDecoder loads the on-demand WOFF/WOFF2 decoder chunk when running
// under a split web build that kept it out of the primary module. On native
// targets and builds that embed the decoder, it returns nil immediately.
//
//go:noinline
func ensureWOFFDecoder() error {
	loader, ok := ChunkHost.(ChunkLoader)
	if !ok {
		return nil
	}
	if checker, ok := loader.(ChunkReadyChecker); ok && checker.ChunkReady(WOFFChunkName) {
		return nil
	}
	if err := loader.LoadChunk(context.Background(), WOFFChunkName); err != nil {
		return fmt.Errorf("woff: web WOFF decoder failed to load: %w", err)
	}
	return nil
}

// decodeWOFFData decodes data, a WOFF 1.0 or WOFF2 font by its signature, loading the decoder first in a build that keeps it in a chunk of its own.
func decodeWOFFData(data []byte) ([]byte, error) {
	if err := ensureWOFFDecoder(); err != nil {
		return nil, err
	}
	if IsWOFF1(data) {
		return DecodeWOFF(data)
	}
	return decodeWOFF2(data)
}

func writeSFNTHeader(out []byte, flavor uint32, numTables uint16) {
	entrySelector := uint16(bits.Len16(numTables) - 1)
	searchRange := uint16(1<<entrySelector) * 16
	rangeShift := numTables*16 - searchRange

	binary.BigEndian.PutUint32(out[0:4], flavor)
	binary.BigEndian.PutUint16(out[4:6], numTables)
	binary.BigEndian.PutUint16(out[6:8], searchRange)
	binary.BigEndian.PutUint16(out[8:10], entrySelector)
	binary.BigEndian.PutUint16(out[10:12], rangeShift)
}

// DecodeWOFF decodes a WOFF 1.0 font file into valid SFNT (TrueType or OpenType)
// bytes, validating the header, directory bounds, decompression size limits,
// and SFNT table checksums.
func DecodeWOFF(data []byte) ([]byte, error) {
	if len(data) < woff1HeaderSize {
		return nil, errors.New("woff: truncated header")
	}
	if binary.BigEndian.Uint32(data[0:4]) != woff1Signature {
		return nil, errors.New("woff: invalid signature")
	}
	flavor := binary.BigEndian.Uint32(data[4:8])
	if !validSFNTFlavor(flavor) {
		return nil, fmt.Errorf("woff: unsupported SFNT flavor 0x%08x", flavor)
	}
	totalLen := binary.BigEndian.Uint32(data[8:12])
	if uint64(totalLen) != uint64(len(data)) {
		return nil, fmt.Errorf("woff: length %d does not match data size %d", totalLen, len(data))
	}
	numTables := binary.BigEndian.Uint16(data[12:14])
	if numTables == 0 || numTables > maxWOFFTables {
		return nil, fmt.Errorf("woff: invalid table count %d", numTables)
	}
	reserved := binary.BigEndian.Uint16(data[14:16])
	if reserved != 0 {
		return nil, errors.New("woff: non-zero reserved header field")
	}
	totalSfntSize := binary.BigEndian.Uint32(data[16:20])
	if totalSfntSize <= sfntHeaderSize || uint64(totalSfntSize) > maxWOFFDecodedSize {
		return nil, fmt.Errorf("woff: invalid totalSfntSize %d", totalSfntSize)
	}
	metaOff := uint64(binary.BigEndian.Uint32(data[24:28]))
	metaLen := uint64(binary.BigEndian.Uint32(data[28:32]))
	metaOrigLen := uint64(binary.BigEndian.Uint32(data[32:36]))
	privOff := uint64(binary.BigEndian.Uint32(data[36:40]))
	privLen := uint64(binary.BigEndian.Uint32(data[40:44]))

	size := uint64(len(data))
	dirEnd := uint64(woff1HeaderSize) + uint64(numTables)*woff1DirEntrySize
	if dirEnd > size {
		return nil, errors.New("woff: truncated table directory")
	}

	if metaOff == 0 {
		if metaLen != 0 || metaOrigLen != 0 {
			return nil, errors.New("woff: metadata length set with zero offset")
		}
	} else {
		if metaLen == 0 || metaOff%4 != 0 || metaOff < dirEnd || metaOff > size || metaLen > size-metaOff {
			return nil, errors.New("woff: invalid metadata bounds")
		}
	}
	if privOff == 0 {
		if privLen != 0 {
			return nil, errors.New("woff: private data length set with zero offset")
		}
	} else {
		if privLen == 0 || privOff < dirEnd || privOff > size || privLen > size-privOff {
			return nil, errors.New("woff: invalid private data bounds")
		}
	}
	if metaOff != 0 && privOff != 0 {
		if metaOff < privOff+privLen && privOff < metaOff+metaLen {
			return nil, errors.New("woff: metadata and private data overlap")
		}
	}

	type woffEntry struct {
		tag          uint32
		offset       uint64
		compLength   uint64
		origLength   uint64
		origChecksum uint32
	}
	entries := make([]woffEntry, numTables)
	sfntSize := uint64(sfntHeaderSize) + uint64(numTables)*sfntDirEntrySize
	for i := range int(numTables) {
		rec := woff1HeaderSize + i*woff1DirEntrySize
		e := woffEntry{
			tag:          binary.BigEndian.Uint32(data[rec : rec+4]),
			offset:       uint64(binary.BigEndian.Uint32(data[rec+4 : rec+8])),
			compLength:   uint64(binary.BigEndian.Uint32(data[rec+8 : rec+12])),
			origLength:   uint64(binary.BigEndian.Uint32(data[rec+12 : rec+16])),
			origChecksum: binary.BigEndian.Uint32(data[rec+16 : rec+20]),
		}
		if i > 0 && e.tag <= entries[i-1].tag {
			return nil, errors.New("woff: table directory is not strictly sorted by tag")
		}
		if e.offset < dirEnd || e.offset%4 != 0 || e.offset > size || e.compLength > size-e.offset {
			return nil, errors.New("woff: table data out of bounds")
		}
		if e.compLength > e.origLength {
			return nil, errors.New("woff: compressed table length exceeds original length")
		}
		if e.origLength > maxWOFFDecodedSize {
			return nil, errors.New("woff: decompressed table exceeds size limit")
		}
		if metaOff != 0 && e.offset < metaOff+metaLen && metaOff < e.offset+e.compLength {
			return nil, errors.New("woff: table overlaps metadata")
		}
		if privOff != 0 && e.offset < privOff+privLen && privOff < e.offset+e.compLength {
			return nil, errors.New("woff: table overlaps private data")
		}
		paddedLen := (e.origLength + 3) &^ 3
		sfntSize += paddedLen
		if sfntSize > maxWOFFDecodedSize {
			return nil, errors.New("woff: decompressed font exceeds size limit")
		}
		entries[i] = e
	}
	if sfntSize != uint64(totalSfntSize) {
		return nil, fmt.Errorf("woff: reconstructed SFNT size %d does not match totalSfntSize %d", sfntSize, totalSfntSize)
	}
	type byteSpan struct{ start, end uint64 }
	spans := make([]byteSpan, 0, len(entries))
	for _, e := range entries {
		if e.compLength > 0 {
			spans = append(spans, byteSpan{e.offset, e.offset + e.compLength})
		}
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end < spans[j].end
	})
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return nil, errors.New("woff: overlapping table data blocks")
		}
	}

	out := make([]byte, sfntSize)
	writeSFNTHeader(out, flavor, numTables)

	writeOff := uint64(sfntHeaderSize) + uint64(numTables)*sfntDirEntrySize
	var headOff, headLen uint64
	hasName := false

	for i, e := range entries {
		src := data[e.offset : e.offset+e.compLength]
		dst := out[writeOff : writeOff+e.origLength]
		if e.compLength == e.origLength {
			copy(dst, src)
		} else {
			zr, err := zlib.NewReader(bytes.NewReader(src))
			if err != nil {
				return nil, fmt.Errorf("woff: invalid zlib header: %w", err)
			}
			if _, err := io.ReadFull(zr, dst); err != nil {
				_ = zr.Close()
				return nil, fmt.Errorf("woff: table decompression failed: %w", err)
			}
			// Reject streams that expand beyond the declared origLength.
			if n, err := io.CopyN(io.Discard, zr, 1); n > 0 {
				_ = zr.Close()
				return nil, errors.New("woff: decompressed table exceeds declared length")
			} else if err != nil && !errors.Is(err, io.EOF) {
				_ = zr.Close()
				return nil, fmt.Errorf("woff: corrupt zlib stream: %w", err)
			}
			if err := zr.Close(); err != nil {
				return nil, fmt.Errorf("woff: invalid zlib checksum: %w", err)
			}
		}

		paddedLen := (e.origLength + 3) &^ 3
		isHead := e.tag == sfntTagHead
		if got := sfntTableChecksum(out[writeOff:writeOff+paddedLen], isHead); got != e.origChecksum {
			return nil, fmt.Errorf("woff: table checksum mismatch (got 0x%08x, want 0x%08x)", got, e.origChecksum)
		}
		if isHead {
			headOff, headLen = writeOff, e.origLength
		}
		if e.tag == 0x6E616D65 && e.origLength >= 6 { // "name"
			hasName = true
		}

		rec := sfntHeaderSize + i*sfntDirEntrySize
		binary.BigEndian.PutUint32(out[rec:rec+4], e.tag)
		binary.BigEndian.PutUint32(out[rec+4:rec+8], e.origChecksum)
		binary.BigEndian.PutUint32(out[rec+8:rec+12], uint32(writeOff))
		binary.BigEndian.PutUint32(out[rec+12:rec+16], uint32(e.origLength))
		writeOff += paddedLen
	}

	if !hasName {
		return nil, errors.New("woff: missing name table")
	}

	if headOff != 0 && headLen >= 12 {
		binary.BigEndian.PutUint32(out[headOff+8:headOff+12], 0)
		sum := sfntTableChecksum(out, false)
		binary.BigEndian.PutUint32(out[headOff+8:headOff+12], sfntChecksumMagic-sum)
	}
	return out, nil
}

func sfntTableChecksum(padded []byte, isHead bool) uint32 {
	var sum uint32
	for i := 0; i+4 <= len(padded); i += 4 {
		if isHead && i == 8 {
			continue
		}
		sum += binary.BigEndian.Uint32(padded[i : i+4])
	}
	return sum
}
