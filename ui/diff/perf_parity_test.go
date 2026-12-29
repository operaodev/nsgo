package diff

import (
	"testing"

	basediff "github.com/nsgo-dev/nsgo/base/diff"
	"github.com/nsgo-dev/nsgo/core"
)

func TestDiffMergeAndZeroStylesParity(t *testing.T) {
	root, _ := newDiffBenchTree()
	defer root.Dispose()

	s := Styles(root)
	if !isZeroDiffStyles(&basediff.Styles{}) {
		t.Fatal("empty diff.Styles should be zero")
	}
	if isZeroDiffStyles(&basediff.Styles{Region: core.Style{BorderWidth: 2}}) {
		t.Fatal("non-empty diff.Styles reported zero")
	}

	red := core.RGB(0xff0000)
	merged := merge(s, basediff.Styles{Content: core.Style{Color: red}})
	if merged.Content.Color != red {
		t.Fatalf("merge did not apply Content override: got %#x, want %#x", merged.Content.Color, red)
	}
	if merged.LineAdded.Background != s.LineAdded.Background {
		t.Fatalf("merge lost LineAdded background: got %#x, want %#x", merged.LineAdded.Background, s.LineAdded.Background)
	}
}
