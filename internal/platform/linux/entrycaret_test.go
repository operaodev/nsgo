//go:build linux && !android

package linux

import "testing"

func TestEntryXalign(t *testing.T) {
	const ltr, rtl, neutral = pangoDirectionLTR, pangoDirectionRTL, pangoDirectionNeutral
	for _, c := range []struct {
		name              string
		x                 float32
		letters, keyboard int32
		rtl               bool
		want              float32
	}{
		{"letters along the direction", 0, ltr, neutral, false, 0},
		{"Hebrew along the direction", 0, rtl, neutral, true, 0},
		{"Latin in a right-to-left field", 0, ltr, neutral, true, 1},
		{"Hebrew in a left-to-right field", 0, rtl, neutral, false, 1},
		{"at the end", 1, ltr, neutral, true, 0},
		{"centered", 0.5, ltr, neutral, true, 0.5},
		{"no letters", 0, neutral, neutral, true, 0},
		{"no letters, a keyboard against the direction", 0, neutral, ltr, true, 1},
		{"no letters, a keyboard along the direction", 0, neutral, rtl, true, 0},
		{"letters before the keyboard", 0, rtl, ltr, true, 0},
	} {
		if got := entryXalign(c.x, c.letters, c.keyboard, c.rtl); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
