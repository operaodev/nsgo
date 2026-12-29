package windows

import (
	"strings"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// gluedStarts returns the byte offsets of the characters of text a word joiner ties to the next, but those that open the text or a paragraph.
func gluedStarts(text string) []int {
	if !strings.ContainsAny(text, "\u2060\ufeff") {
		return nil
	}
	var out []int
	start := 0
	for _, end := range driver.ClusterEnds(text) {
		if strings.ContainsAny(text[start:end], "\u2060\ufeff") && start > 0 && text[start-1] != '\n' && text[start-1] != '\r' {
			out = append(out, start)
		}
		start = end
	}
	return out
}

// encodeBreakable encodes text into UTF-16 units for DirectWrite with a space, one of added, at the byte offsets at, before characters a word joiner ties together: its character wrapping breaks beside a joiner, so where they do not fit a line breakLines ends it at that space, which has no width otherwise (collapseBreakable). offsets and origUTF16 are encodeKeepAllText's, but an added space has the byte offset of the character before it, so an offset still finds its own character. Justified text stretches one as it does the text's spaces.
func encodeBreakable(text string, at []int) (units []uint16, offsets, origUTF16 []int, added []uint32) {
	orig, before := 0, 0
	for i, r := range text {
		if len(at) > 0 && at[0] == i {
			added = append(added, uint32(len(units)))
			units, offsets, origUTF16 = append(units, ' '), append(offsets, before), append(origUTF16, orig)
			at = at[1:]
		}
		n := len(units)
		units = utf16.AppendRune(units, r)
		for k := range len(units) - n {
			offsets, origUTF16 = append(offsets, i), append(origUTF16, orig+k)
		}
		orig += len(units) - n
		before = i
	}
	return units, append(offsets, len(text)), append(origUTF16, orig), added
}
