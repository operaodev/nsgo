package driver

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// WOFFChunkName is the lazy WebAssembly chunk name carrying the WOFF/WOFF2
// font decoder and RFC 7932 Brotli static dictionary on web release builds
// that do not ship a WOFF font at startup.
const WOFFChunkName = "woff"

const (
	woff1Signature     = 0x774F4646 // "wOFF"
	woff2Signature     = 0x774F4632 // "wOF2"
	woff1HeaderSize    = 44
	woff1DirEntrySize  = 20
	sfntHeaderSize     = 12
	sfntDirEntrySize   = 16
	sfntTagHead        = 0x68656164 // "head"
	sfntChecksumMagic  = 0xB1B0AFBA
	maxWOFFDecodedSize = 64 << 20 // 64 MiB cap against decompression bombs
	maxWOFFTables      = 4095     // searchRange and rangeShift are uint16 multiples of 16
	maxTTCFaces        = 1024     // bound TTC face iteration against duplicate-offset DoS
)

// IsWOFF1 reports whether data starts with the WOFF 1.0 signature ("wOFF").
func IsWOFF1(data []byte) bool {
	return len(data) >= 4 && binary.BigEndian.Uint32(data[:4]) == woff1Signature
}

// IsWOFF2 reports whether data starts with the WOFF 2.0 signature ("wOF2").
func IsWOFF2(data []byte) bool {
	return len(data) >= 4 && binary.BigEndian.Uint32(data[:4]) == woff2Signature
}

// IsWOFF reports whether data needs decoding before a native SFNT reader
// can use it, independent of the resource's filename.
func IsWOFF(data []byte) bool {
	return IsWOFF1(data) || IsWOFF2(data)
}

func validSFNTFlavor(tag uint32) bool {
	switch tag {
	case 0x00010000, // TrueType
		0x4F54544F, // "OTTO" (CFF OpenType)
		0x74727565: // "true" (Apple TrueType)
		return true
	}
	return false
}

// ValidateSFNT checks that data is a structurally valid TrueType, OpenType, or
// TrueType Collection (TTC/OTC) font file with all table ranges in bounds.
func ValidateSFNT(data []byte) error {
	if len(data) < sfntHeaderSize {
		return errors.New("font: truncated header")
	}
	if string(data[:4]) == "ttcf" {
		ver := binary.BigEndian.Uint32(data[4:8])
		if ver != 0x00010000 && ver != 0x00020000 {
			return fmt.Errorf("font: unsupported TTC version 0x%08x", ver)
		}
		count := binary.BigEndian.Uint32(data[8:12])
		if count == 0 || count > maxTTCFaces || uint64(12)+uint64(count)*4 > uint64(len(data)) {
			return errors.New("font: invalid TTC header")
		}
		for i := range count {
			off := binary.BigEndian.Uint32(data[12+4*i : 16+4*i])
			if err := validateSFNTFace(data, uint64(off)); err != nil {
				return err
			}
		}
		return nil
	}
	return validateSFNTFace(data, 0)
}

func validateSFNTFace(data []byte, offset uint64) error {
	size := uint64(len(data))
	if offset > size || size-offset < sfntHeaderSize {
		return errors.New("font: truncated SFNT header")
	}
	if !validSFNTFlavor(binary.BigEndian.Uint32(data[offset : offset+4])) {
		return errors.New("font: not a TrueType, OpenType, WOFF 1.0 or WOFF2 font")
	}
	numTables := uint64(binary.BigEndian.Uint16(data[offset+4 : offset+6]))
	if numTables == 0 {
		return errors.New("font: SFNT has no tables")
	}
	if offset+sfntHeaderSize+sfntDirEntrySize*numTables > size {
		return errors.New("font: truncated SFNT table directory")
	}
	hasName := false
	for i := range numTables {
		rec := offset + sfntHeaderSize + sfntDirEntrySize*i
		at := uint64(binary.BigEndian.Uint32(data[rec+8 : rec+12]))
		length := uint64(binary.BigEndian.Uint32(data[rec+12 : rec+16]))
		if at > size || length > size-at {
			return errors.New("font: truncated SFNT table data")
		}
		if string(data[rec:rec+4]) == "name" && length >= 6 {
			hasName = true
		}
	}
	if !hasName {
		return errors.New("font: missing name table")
	}
	return nil
}

// NormalizeFontData validates font bytes and decodes WOFF 1.0 and WOFF2
// into valid SFNT bytes. TrueType, OpenType, and TTC/OTC files are validated
// and returned unchanged. A build with nsgo_nowoff returns an error for WOFF.
func NormalizeFontData(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("font: empty font data")
	}
	if IsWOFF(data) {
		return decodeWOFFData(data)
	}
	if err := ValidateSFNT(data); err != nil {
		return nil, err
	}
	return data, nil
}
