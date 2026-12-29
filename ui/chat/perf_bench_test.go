package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func newChatBenchTree() (*core.Scope, *core.Tree) {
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

func BenchmarkChatTurnMount30(b *testing.B) {
	steps := []Step{
		{
			ID:    "step-1",
			Title: "Ran 3 tools",
			Activities: []Activity{
				{ID: "a1", Action: "Read", Detail: "ui/button.go", Status: Completed, Content: func(*core.Scope) core.Node { return core.Text{Content: "done"} }},
				{ID: "a2", Action: "Search", Detail: "core.Style", Status: Completed},
				{ID: "a3", Action: "Edit", Detail: "ui/badge.go", Status: Completed, Content: func(*core.Scope) core.Node { return core.Text{Content: "ok"} }},
			},
		},
	}
	user := Author{Name: "Evan"}
	agent := Author{Name: "Assistant", Icon: lucide.Bot}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newChatBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			state := NewConversationState(cx)
			turns := make([]core.Node, 30)
			for i := range 30 {
				running := i == 29
				st := Completed
				if running {
					st = Running
				}
				turns[i] = Turn{
					Status:       func() Status { return st },
					Steps:        func() []Step { return steps },
					HasFinal:     func() bool { return !running },
					Prompt:       func(*core.Scope) core.Node { return core.Text{Content: "Optimize UI hotpaths"} },
					Final:        func(*core.Scope) core.Node { return core.Text{Content: "Done with pass 1 optimizations."} },
					User:         user,
					Agent:        agent,
					Conversation: state,
					Actions: func(*core.Scope) core.Node {
						return Actions{
							Text:    func() string { return "reply" },
							OnRetry: noop,
							OnEdit:  noop,
						}
					},
				}
			}
			return Conversation{State: state, JumpLabel: "Jump to latest", ContentWidth: 720, Children: turns}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkChatComposerMount(b *testing.B) {
	opts := make([]Option, 20)
	for i := range opts {
		opts[i] = Option{
			ID:          fmt.Sprintf("model-%d", i),
			Label:       fmt.Sprintf("Model %d", i),
			Group:       fmt.Sprintf("Provider %d", i/5),
			Detail:      "128k",
			Description: "Fast reasoning model",
		}
	}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newChatBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			state := NewConversationState(cx)
			draft := core.NewSignal(cx, "hello world")
			selected := core.NewSignal(cx, "model-0")
			return Composer{
				Draft:         draft.Get,
				OnDraftChange: draft.Set,
				OnSend:        noop,
				OnStop:        noop,
				Placeholder:   "Ask anything...",
				SendLabel:     "Send",
				StopLabel:     "Stop",
				Glass:         true,
				State:         state,
				Accessory: func(*core.Scope) core.Node {
					return Picker{
						Label:       func() string { return "Model 0" },
						Options:     opts,
						Selected:    selected.Get,
						OnChange:    selected.Set,
						SearchLabel: "Search models",
						EmptyText:   "No matches",
					}
				},
				Trailing: func(*core.Scope) core.Node {
					return ContextMeter{
						Label:    "Context",
						Title:    "Context window",
						Value:    func() string { return "40k / 200k" },
						Fraction: func() float64 { return 0.2 },
					}
				},
			}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

var plainDocSink textview.Document

func BenchmarkChatPlainDocument50Lines(b *testing.B) {
	var sb strings.Builder
	for i := range 50 {
		if i > 0 {
			sb.WriteByte('\n')
		}
		fmt.Fprintf(&sb, "Step %d: inspecting component style allocations and layout constraints.", i)
	}
	text := sb.String()

	b.ReportAllocs()
	for b.Loop() {
		plainDocSink = plainDocument(text)
	}
}

var (
	draftBoolSink bool
	draftSink     Draft
	draftStrSink  string
)

func BenchmarkChatDraftOps(b *testing.B) {
	a := Draft{Runs: []Run{
		TextRun("Compare "),
		TokenRun(Token{ID: "f1", Label: "button.go", Kind: "file"}),
		TextRun(" with "),
		TokenRun(Token{ID: "f2", Label: "badge.go", Kind: "file"}),
		TextRun(" and report allocations."),
	}}
	c := Draft{Runs: []Run{
		TextRun("Compare "),
		TokenRun(Token{ID: "f1", Label: "button.go", Kind: "file"}),
		TextRun(" with"),
		TextRun(" "),
		TokenRun(Token{ID: "f2", Label: "badge.go", Kind: "file"}),
		TextRun(""),
		TextRun(" and report allocations."),
	}}

	b.Run("Equal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			draftBoolSink = a.Equal(c)
		}
	})

	b.Run("Normalized", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			draftSink = c.Normalized()
		}
	})

	b.Run("Text", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			draftStrSink = a.Text()
		}
	})
}
