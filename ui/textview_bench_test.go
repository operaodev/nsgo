package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func newBenchTree() (*core.Scope, *core.Tree) {
	root := core.NewRoot(core.RootOptions{
		Post:         func(func()) {},
		Clock:        core.NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	tree := core.NewTree(root, core.ApproxTextEngine{})
	tree.SetViewPacing(false)
	tree.Resize(core.Size{Width: 800, Height: 600}, core.Geometry{})
	return root, tree
}

func BenchmarkTextViewStyles(b *testing.B) {
	root, _ := newBenchTree()
	defer root.Dispose()

	b.ReportAllocs()
	for b.Loop() {
		s := TextViewStyles(root)
		if len(s) == 0 {
			b.Fatal("empty styles")
		}
	}
}

func BenchmarkTextViewMount200(b *testing.B) {
	const count = 200
	docs := make([]string, count)
	for i := range count {
		docs[i] = fmt.Sprintf("## Message %d\n\nHere is some **bold** text, `inlineCode()`, and a [link](https://nsgo.dev).\n", i)
	}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, count)
			for i := range count {
				children[i] = TextView{Markdown: docs[i]}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkTextViewStreamingUpdates(b *testing.B) {
	const steps = 60
	chunks := make([]string, steps)
	var sb strings.Builder
	for i := range steps {
		fmt.Fprintf(&sb, "Token %d with **markdown** and `code_%d`. ", i, i)
		if i%10 == 9 {
			sb.WriteString("\n\n")
		}
		chunks[i] = sb.String()
	}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		var md *core.Signal[string]
		tree.Mount(func(cx *core.Scope) core.Node {
			md = core.NewSignal(cx, chunks[0])
			return TextView{MarkdownFunc: md.Get}
		})
		_ = tree.Commit()
		for i := 1; i < steps; i++ {
			md.Set(chunks[i])
			_ = tree.Commit()
		}
		root.Dispose()
	}
}
