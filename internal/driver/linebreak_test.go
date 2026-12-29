package driver_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/linebreaktest"
)

// TestWrapLines breaks the shared cases with every character as wide as another, and asks fits no more than a few times a line.
func TestWrapLines(t *testing.T) {
	width := func(s string) (n int) {
		for _, u := range driver.LineUnits(driver.LineBreakAnywhere, s) {
			if u[1] > u[0] {
				n++
			}
		}
		for _, r := range s {
			if driver.BreakingSpace(r) && r != '\n' {
				n++
			}
		}
		return n
	}
	for _, c := range linebreaktest.Cases {
		if c.Name == "word joiner" || strings.HasPrefix(c.Name, "padding") {
			continue // what a joiner glues is wider than one character
		}
		limit, asked := width(c.Fits), 0
		lines := driver.WrapLines(c.LineBreak, c.Text, func(start, end int, first bool) bool {
			asked++
			if c.Text[start:end] == "" {
				t.Errorf("%s: asked of nothing", c)
			}
			return width(c.Text[start:end]) <= limit
		})
		var got []string
		at := 0
		for _, l := range lines {
			if l.Start != at {
				t.Errorf("%s: a line starts at %d, want %d", c, l.Start, at)
			}
			at = l.End
			got = append(got, c.Text[l.Start:l.Content])
		}
		if at != len(c.Text) || !slices.Equal(got, c.Want) {
			t.Errorf("%s: %q to %d, want %q", c, got, at, c.Want)
		}
		if asked > 12*len(lines) {
			t.Errorf("%s: asked %d times for %d lines", c, asked, len(lines))
		}
	}
}

func TestLineUnits(t *testing.T) {
	for _, c := range []struct {
		b    driver.LineBreak
		text string
		want []string
	}{
		{driver.LineBreakSpaces, " git  status\n--short\ta\u00a0b 中文", []string{"git", "status", "--short", "a\u00a0b", "中文"}},
		{driver.LineBreakAnywhere, "a e\u0301\r\n👩\u200d👧🇫🇷x\u2060y", []string{"a", "e\u0301", "👩\u200d👧", "🇫🇷", "x\u2060y"}},
		{driver.LineBreakSpaces, " ", nil},
	} {
		var got []string
		for _, u := range driver.LineUnits(c.b, c.text) {
			got = append(got, c.text[u[0]:u[1]])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// TestWrapCountsIndentsAndTabs gives every character a width of 10.
func TestWrapCountsIndentsAndTabs(t *testing.T) {
	for _, c := range []struct {
		text                      string
		limit, indent, tab, least driver.Points
		want                      []string
	}{
		{"aa bb cc", 50, 0, 0, 0, []string{"aa bb", "cc"}},
		{"aa bb cc", 50, 10, 0, 0, []string{"aa", "bb cc"}},
		{"aa bb cc\naa bb", 50, 10, 0, 0, []string{"aa", "bb cc", "aa", "bb"}},
		{"a\tb", 40, 0, 40, 0, []string{"a", "b"}},
		{"a\tb", 50, 0, 40, 0, []string{"a\tb"}},
		{"aaa a\tb", 50, 0, 40, 0, []string{"aaa a", "b"}},
		{"aaaaa a\tb", 50, 0, 40, 0, []string{"aaaaa", "a\tb"}},
		{"aaa\tb", 50, 0, 40, 10, []string{"aaa\tb"}},
		{"aaa\tb", 50, 0, 40, 11, []string{"aaa", "b"}},
		{"aa bb", driver.Auto, 0, 0, 0, []string{"aa bb"}},
		{"", 10, 0, 0, 0, []string{""}},
		{"aa\r\nb\n", 90, 0, 0, 0, []string{"aa", "b", ""}},
	} {
		widths := make([]driver.Points, len(c.text))
		for i := range widths {
			widths[i] = 10
		}
		var got []string
		for _, l := range driver.WrapText(driver.LineBreakSpaces, c.text, widths, c.limit, c.indent, c.tab, c.least) {
			got = append(got, c.text[l.Start:l.Content])
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q in %v, indent %v: %q, want %q", c.text, c.limit, c.indent, got, c.want)
		}
	}
}
