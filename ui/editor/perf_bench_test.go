package editor

import (
	"testing"
	"time"

	baseeditor "github.com/nsgo-dev/nsgo/base/editor"
	"github.com/nsgo-dev/nsgo/core"
)

func newEditorBenchTree() (*core.Scope, *core.Tree) {
	root := core.NewRoot(core.RootOptions{
		Post:         func(func()) {},
		Clock:        core.NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	tree := core.NewTree(root, core.ApproxTextEngine{})
	tree.SetViewPacing(false)
	tree.Resize(core.Size{Width: 960, Height: 720}, core.Geometry{})
	return root, tree
}

var editorStylesSink baseeditor.Styles

func BenchmarkEditorStyles(b *testing.B) {
	root, _ := newEditorBenchTree()
	defer root.Dispose()

	b.ReportAllocs()
	for b.Loop() {
		editorStylesSink = Styles(root)
	}
}

func BenchmarkEditorMount10(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		root, tree := newEditorBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 10)
			for i := range 10 {
				children[i] = Editor{
					DefaultValue: "package main\n\nfunc main() {}\n",
					Style:        core.Style{Width: core.Pt(400), Height: core.Pt(200)},
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}
