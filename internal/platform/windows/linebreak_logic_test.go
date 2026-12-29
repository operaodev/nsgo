package windows

import (
	"slices"
	"testing"
)

func TestEncodeBreakableKeepsOffsets(t *testing.T) {
	const text = "é😀a\u2060b\nc\u2060d"
	at := gluedStarts(text)
	if want := []int{6}; !slices.Equal(at, want) {
		t.Fatalf("glued characters start at %v, want %v", at, want)
	}
	units, offsets, orig, added := encodeBreakable(text, at)
	if want := []uint16{0xe9, 0xd83d, 0xde00, ' ', 'a', 0x2060, 'b', '\n', 'c', 0x2060, 'd'}; !slices.Equal(units, want) {
		t.Errorf("units %#x, want %#x", units, want)
	}
	if want := []uint32{3}; !slices.Equal(added, want) {
		t.Errorf("added spaces at %v, want %v", added, want)
	}
	if want := []int{0, 2, 2, 2, 6, 7, 10, 11, 12, 13, 16, 17}; !slices.Equal(offsets, want) {
		t.Errorf("offsets %v, want %v", offsets, want)
	}
	if want := []int{0, 1, 2, 3, 3, 4, 5, 6, 7, 8, 9, 10}; !slices.Equal(orig, want) {
		t.Errorf("UTF-16 offsets %v, want %v", orig, want)
	}
}
