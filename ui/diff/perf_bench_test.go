package diff

import (
	"testing"
	"time"

	basediff "github.com/nsgo-dev/nsgo/base/diff"
	"github.com/nsgo-dev/nsgo/core"
)

func newDiffBenchTree() (*core.Scope, *core.Tree) {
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

var diffStylesSink basediff.Styles

func BenchmarkDiffStyles(b *testing.B) {
	root, _ := newDiffBenchTree()
	defer root.Dispose()

	b.ReportAllocs()
	for b.Loop() {
		diffStylesSink = Styles(root)
	}
}

func BenchmarkDiffViewMount20(b *testing.B) {
	oldVal := func() string { return "line 1\nline 2\nline 3\n" }
	newVal := func() string { return "line 1\nline two\nline 3\nline 4\n" }

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newDiffBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 20)
			for i := range 20 {
				children[i] = View{
					Unified:  i%2 == 0,
					OldValue: oldVal,
					NewValue: newVal,
					Style:    core.Style{Height: core.Pt(180)},
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkDiffSeparatorAndActionsMount100(b *testing.B) {
	noop := func() {}
	ref := &basediff.Ref{}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newDiffBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 0, 200)
			for i := range 100 {
				children = append(children,
					separator(cx, basediff.Separator{Lines: i + 1, First: i == 0, Last: i == 99}, ref),
					RegionActions{OnStage: noop, OnDiscard: noop},
				)
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}
