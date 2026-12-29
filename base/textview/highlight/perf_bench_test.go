package highlight

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/internal/syntax"
)

func buildGoSource(lines int) string {
	var sb strings.Builder
	sb.Grow(lines * 48)
	sb.WriteString("package demo\n\nimport \"fmt\"\n\n")
	for i := range lines {
		fmt.Fprintf(&sb, "// compute%d calculates the running sum.\nfunc compute%d(a, b int) int { return a*2 + b + %d }\n", i, i, i)
	}
	return sb.String()
}

func BenchmarkHighlightLexGo(b *testing.B) {
	code := buildGoSource(100)
	b.ReportAllocs()
	b.SetBytes(int64(len(code)))
	for b.Loop() {
		toks := lex("go", code)
		if len(toks) == 0 {
			b.Fatal("expected tokens")
		}
	}
}

func BenchmarkHighlightStreamCacheLookup(b *testing.B) {
	code := buildGoSource(100)
	cache.Lock()
	clear(cache.entries)
	cache.order = nil
	cache.Unlock()

	// Seed cache with prefixes representing a streaming code block.
	var prefixes []string
	for n := 200; n <= len(code); n += 200 {
		prefixes = append(prefixes, code[:n])
	}
	for _, p := range prefixes[:len(prefixes)-1] {
		tokensEntry("Go", p)
	}
	final := prefixes[len(prefixes)-1]

	b.Run("GrownFromEntry", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			e := grownFromEntry("Go", final)
			if e == nil {
				b.Fatal("expected prefix entry")
			}
			_ = e.highlights(&syntax.Dark)
		}
	})
	b.Run("CachedHit", func(b *testing.B) {
		tokensEntry("Go", final)
		b.ReportAllocs()
		for b.Loop() {
			e, ok := cachedEntry("Go", final)
			if !ok || e == nil {
				b.Fatal("expected cache hit")
			}
			_ = e.highlights(&syntax.Dark)
		}
	})
}
