package editor

import (
	"testing"

	baseeditor "github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
)

func TestEditorMergeAndZeroStylesParity(t *testing.T) {
	root, _ := newEditorBenchTree()
	defer root.Dispose()

	s := Styles(root)
	if !isZeroEditorStyles(&baseeditor.Styles{}) {
		t.Fatal("empty editor.Styles should be zero")
	}
	if isZeroEditorStyles(&baseeditor.Styles{OverviewRuler: core.Style{Width: core.Pt(10)}}) {
		t.Fatal("non-empty editor.Styles reported zero")
	}

	red := core.RGB(0xff0000)
	merged := merge(s, baseeditor.Styles{Content: core.Style{Color: red}})
	if merged.Content.Color != red {
		t.Fatalf("merge did not apply Content override: got %#x, want %#x", merged.Content.Color, red)
	}
	if merged.Caret.Background != s.Caret.Background {
		t.Fatalf("merge lost Caret background: got %#x, want %#x", merged.Caret.Background, s.Caret.Background)
	}
}
