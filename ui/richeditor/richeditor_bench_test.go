package richeditor

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/richeditor"
	"github.com/nsgo-dev/nsgo/core"
)

func BenchmarkRichEditorStyles(b *testing.B) {
	root := core.NewRoot(core.RootOptions{
		Post:         func(func()) {},
		Clock:        core.NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	defer root.Dispose()

	b.ReportAllocs()
	for b.Loop() {
		s := merge(styles(root), richeditor.Styles{})
		if len(s.Nodes) == 0 {
			b.Fatal("empty nodes styles")
		}
	}
}

func TestRichEditorStylesCacheIsolation(t *testing.T) {
	root := core.NewRoot(core.RootOptions{
		Post:         func(func()) {},
		Clock:        core.NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	defer root.Dispose()

	base := styles(root)
	origCodeColor := base.Marks["code"].Color

	override := core.RGB(0x112233)
	merged := merge(base, richeditor.Styles{
		Marks: map[string]core.Style{"code": {Color: override}},
		Nodes: map[string]core.Style{"blockquote": {Color: override}},
	})
	if merged.Marks["code"].Color != override || merged.Nodes["blockquote"].Color != override {
		t.Fatalf("override not applied: code=%x blockquote=%x", merged.Marks["code"].Color, merged.Nodes["blockquote"].Color)
	}
	if again := styles(root); again.Marks["code"].Color != origCodeColor {
		t.Fatalf("cached Marks map corrupted: got %x, want %x", again.Marks["code"].Color, origCodeColor)
	}
}
