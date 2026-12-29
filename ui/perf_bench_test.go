package ui

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

var (
	perfPaletteSink Palette
	perfFinishSink  Finish
	perfStyleSink   core.Style
)

func BenchmarkThemeHelpers(b *testing.B) {
	root, _ := newBenchTree()
	defer root.Dispose()

	b.Run("ColorsNow", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			perfPaletteSink = ColorsOf(root).Now()
		}
	})

	b.Run("FinMenu", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			perfFinishSink = FinOf(root).Menu()
		}
	})

	b.Run("FinishOver", func(b *testing.B) {
		fin := FinOf(root).Menu()
		over := core.Style{
			Padding:      core.All(menuPadding),
			MinWidth:     core.Pt(180),
			CornerRadius: RadiusControl + 2,
			BorderWidth:  1,
			Color:        core.ColorText,
			Transition:   popupPop,
		}
		b.ReportAllocs()
		for b.Loop() {
			perfStyleSink = fin.Over(over)
		}
	})
}

func BenchmarkButtonMount100(b *testing.B) {
	variants := []ButtonVariant{ButtonPrimary, ButtonSecondary, ButtonOutline, ButtonGhost, ButtonTinted, ButtonDanger}
	labels := make([]string, 100)
	for i := range labels {
		labels[i] = fmt.Sprintf("Action %d", i)
	}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 100)
			for i := range 100 {
				btn := Button{
					Text:    labels[i],
					Variant: variants[i%len(variants)],
					OnPress: noop,
				}
				if i%3 == 0 {
					btn.Icon = lucide.Plus
				}
				if i%5 == 0 {
					btn.Shortcut = "mod+k"
				}
				children[i] = btn
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkBadgeMount200(b *testing.B) {
	variants := []BadgeVariant{BadgeNeutral, BadgeAccent, BadgeSuccess, BadgeWarn, BadgeDanger}
	labels := make([]string, 200)
	for i := range labels {
		labels[i] = fmt.Sprintf("Status %d", i)
	}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 200)
			for i := range 200 {
				v := variants[i%len(variants)]
				if i%4 == 0 {
					children[i] = Badge{
						Text:        labels[i],
						VariantFunc: func() BadgeVariant { return v },
					}
				} else {
					children[i] = Badge{
						Text:    labels[i],
						Variant: v,
					}
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkAvatarMount100(b *testing.B) {
	names := []string{"Ada Lovelace", "Grace Hopper", "Alan Turing", "Ken Thompson", "Rob Pike"}
	statuses := []AvatarStatus{AvatarNoStatus, AvatarOnline, AvatarOffline}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			children := make([]core.Node, 100)
			for i := range 100 {
				children[i] = Avatar{
					Name:   names[i%len(names)],
					Status: statuses[i%len(statuses)],
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkIconButtonMount100(b *testing.B) {
	variants := []IconButtonVariant{IconButtonGhost, IconButtonPrimary, IconButtonRaised, IconButtonFilled}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			sel := core.NewSignal(cx, false)
			children := make([]core.Node, 100)
			for i := range 100 {
				ib := IconButton{
					Icon:    lucide.Plus,
					Label:   "Add",
					Variant: variants[i%len(variants)],
					OnPress: noop,
				}
				if i%4 == 0 {
					ib.Selected = sel.Get
				}
				children[i] = ib
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkListRowMount200(b *testing.B) {
	titles := make([]string, 200)
	subs := make([]string, 200)
	for i := range 200 {
		titles[i] = fmt.Sprintf("Thread %d", i)
		subs[i] = fmt.Sprintf("Updated %dm ago", i)
	}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			selected := core.NewSignal(cx, 0)
			children := make([]core.Node, 200)
			for i := range 200 {
				idx := i
				r := ListRow{
					Icon:     lucide.Folder,
					Title:    titles[i],
					Selected: func() bool { return selected.Get() == idx },
					OnPress:  noop,
				}
				if i%2 == 0 {
					r.Subtitle = subs[i]
				}
				children[i] = r
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkCheckboxRadioMount100(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			checked := core.NewSignal(cx, true)
			children := make([]core.Node, 100)
			for i := range 50 {
				children[i] = Checkbox{
					Text:     "Option",
					Checked:  checked.Get,
					OnChange: checked.Set,
				}
				children[50+i] = Radio{
					Text:     "Choice",
					Checked:  checked.Get,
					OnChange: checked.Set,
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkInputMount50(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			val := core.NewSignal(cx, "hello")
			children := make([]core.Node, 50)
			for i := range 50 {
				children[i] = Input{
					Value:       val.Get,
					OnChange:    val.Set,
					Placeholder: "Enter text",
					Multiline:   i%5 == 0,
				}
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkTabsSwitch(b *testing.B) {
	opts := make([]Option[string], 8)
	for i := range opts {
		id := "tab-" + strconv.Itoa(i)
		opts[i] = Option[string]{Value: id, Label: "Tab " + strconv.Itoa(i)}
	}
	root, tree := newBenchTree()
	defer root.Dispose()
	var active *core.Signal[string]
	tree.Mount(func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, opts[0].Value)
		return core.View{Children: []core.Node{
			Tabs[string]{Variant: TabsSegmented, Options: opts, Value: active.Get, OnChange: active.Set},
			Tabs[string]{Variant: TabsUnderline, Options: opts, Value: active.Get, OnChange: active.Set},
		}}
	})
	_ = tree.Commit()

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		active.Set(opts[i%len(opts)].Value)
		_ = tree.Commit()
	}
}

func BenchmarkSelectMenuPopoverMount(b *testing.B) {
	opts := make([]Option[string], 20)
	for i := range opts {
		opts[i] = Option[string]{Value: strconv.Itoa(i), Label: fmt.Sprintf("Choice %d", i)}
	}
	noop := func() {}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			val := core.NewSignal(cx, "0")
			items := make([]core.Node, 10)
			for i := range items {
				items[i] = MenuItem{Text: opts[i].Label, Icon: lucide.Check, Shortcut: "mod+c", OnSelect: noop}
			}
			children := make([]core.Node, 0, 30)
			for range 10 {
				children = append(children,
					Select[string]{Options: opts, Value: val.Get, OnChange: val.Set, Placeholder: "Pick one"},
					Menu{Trigger: Button{Text: "Menu"}, Children: items},
					Popover{Trigger: Button{Text: "Open"}, Children: []core.Node{core.Text{Content: "Body"}}},
				)
			}
			return core.View{Children: children}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}

func BenchmarkTreeWalk1000(b *testing.B) {
	roots := make([]any, 20)
	kids := make(map[any][]any, 100)
	for i := range 20 {
		r := fmt.Sprintf("dir-%02d", i)
		roots[i] = r
		sub := make([]any, 5)
		for j := range 5 {
			s := fmt.Sprintf("dir-%02d-sub-%02d", i, j)
			sub[j] = s
			files := make([]any, 10)
			for k := range 10 {
				files[k] = i*50 + j*10 + k
			}
			kids[s] = files
		}
		kids[r] = sub
	}

	b.ReportAllocs()
	for b.Loop() {
		root, tree := newBenchTree()
		tree.Mount(func(cx *core.Scope) core.Node {
			return Tree{
				Roots:    func() []any { return roots },
				Children: func(key any) []any { return kids[key] },
				Expanded: func(key any) bool { _, ok := kids[key]; return ok },
				Row: func(cx *core.Scope, item TreeItem) core.Node {
					return core.Text{Content: "item"}
				},
				Style: core.Style{Width: core.Pt(300), Height: core.Pt(500)},
			}
		})
		_ = tree.Commit()
		root.Dispose()
	}
}
