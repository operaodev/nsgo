package web

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestPopupPlaceKeepsTheMenuInTheWindow(t *testing.T) {
	for _, c := range []struct {
		name                     string
		from, before, size, room float64
		want                     float64
	}{
		{"fits", 100, 100, 50, 400, 100},
		{"flips before the point", 380, 380, 50, 400, 330},
		{"flips a submenu to its parent's other side", 380, 200, 50, 400, 150},
		{"fits on neither side", 60, 60, 80, 100, popupMargin},
		{"larger than the window", 10, 10, 500, 400, popupMargin},
	} {
		if got := popupPlace(c.from, c.before, c.size, c.room); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPopupEntriesAndPath(t *testing.T) {
	sep := driver.MenuEntry{Separator: true}
	entries := []driver.MenuEntry{sep, {ID: 1, Label: "A"}, sep, sep,
		{Label: "More", Items: []driver.MenuEntry{{ID: 2, Label: "B"}, {ID: 3, Label: "C", Disabled: true}}}, sep}
	var labels []string
	for _, e := range popupEntries(entries) {
		labels = append(labels, e.Label)
	}
	if !slices.Equal(labels, []string{"A", "", "More"}) {
		t.Errorf("entries %q", labels)
	}
	for id, want := range map[uint32][]int{1: {0}, 2: {2, 0}, 3: nil, 9: nil} {
		if got := popupPath(entries, id); !slices.Equal(got, want) {
			t.Errorf("path to %d = %v, want %v", id, got, want)
		}
	}
}

func TestPopupColorsMeetWCAGAA(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := alertPalette(dark)
		for _, fg := range []string{p.ink, p.muted} {
			for _, bg := range []string{p.panel, popupHighlight(dark)} {
				if ratio := hexContrastRatio(t, fg, bg); ratio < 4.5 {
					t.Errorf("dark %v: %s on %s = %.2f:1, want at least 4.5:1", dark, fg, bg, ratio)
				}
			}
		}
	}
}
