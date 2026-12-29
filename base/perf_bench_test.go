package base

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func makeBenchTreeItems(folders, filesPerFolder int) ([]TreeItem, []string) {
	roots := make([]TreeItem, 0, folders/4)
	expanded := make([]string, 0, folders)
	idx := 0
	topCount := max(folders/4, 1)
	subPerTop := max(folders/topCount-1, 1)
	for t := range topCount {
		topID := fmt.Sprintf("dir-%03d", t)
		expanded = append(expanded, topID)
		top := TreeItem{
			ID:       topID,
			Label:    fmt.Sprintf("Directory_%03d", t),
			Children: make([]TreeItem, 0, subPerTop+filesPerFolder),
		}
		for s := range subPerTop {
			subID := fmt.Sprintf("dir-%03d-sub-%02d", t, s)
			expanded = append(expanded, subID)
			sub := TreeItem{
				ID:       subID,
				Label:    fmt.Sprintf("Subdir_%03d_%02d", t, s),
				Children: make([]TreeItem, 0, filesPerFolder),
			}
			for f := range filesPerFolder {
				sub.Children = append(sub.Children, TreeItem{
					ID:    fmt.Sprintf("file-%05d", idx),
					Label: fmt.Sprintf("ComponentFile_%05d_%02d.go", idx, f),
				})
				idx++
			}
			top.Children = append(top.Children, sub)
		}
		roots = append(roots, top)
	}
	return roots, expanded
}

func makeBenchSelectItems(n int, grouped bool) []SelectItem {
	items := make([]SelectItem, n)
	for i := range n {
		group := ""
		if grouped {
			group = fmt.Sprintf("Section %02d", i/50)
		}
		items[i] = SelectItem{
			Value:    fmt.Sprintf("val-%04d", i),
			Title:    fmt.Sprintf("Option Item %04d", i),
			Group:    group,
			Disabled: i%37 == 5,
		}
	}
	return items
}

func BenchmarkTreeFlatBuild2000(b *testing.B) {
	items, _ := makeBenchTreeItems(100, 20)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		f := newTreeFlat(items)
		if len(f.nodes) < 1500 {
			b.Fatalf("nodes = %d", len(f.nodes))
		}
	}
}

func BenchmarkTreeRows2000(b *testing.B) {
	items, expanded := makeBenchTreeItems(100, 20)
	f := newTreeFlat(items)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		open := f.open(expanded)
		rows := treeRows(f, open)
		if len(rows) != len(f.nodes) {
			b.Fatalf("rows = %d, want %d", len(rows), len(f.nodes))
		}
	}
}

func BenchmarkTreeTyped2000(b *testing.B) {
	items, expanded := makeBenchTreeItems(100, 20)
	f := newTreeFlat(items)
	open := f.open(expanded)
	rows := treeRows(f, open)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		got := treeTyped(f, rows, 0, "componentfile_014")
		if got < 0 {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkTreeExpandCollapse2000(b *testing.B) {
	items, allExpanded := makeBenchTreeItems(100, 20)
	var expandedSig *core.Signal[[]string]
	withoutFirst := append([]string(nil), allExpanded[1:]...)
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		expandedSig = core.NewSignalFunc(cx, allExpanded, nil)
		return Tree{
			TestID:        "tree",
			Items:         func() []TreeItem { return items },
			Expanded:      expandedSig.Get,
			EstimatedSize: 24,
			Style:         core.Style{Width: core.Pt(400), Height: core.Pt(600)},
		}
	}, nsgotest.Size(400, 600), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Settle()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { expandedSig.Set(withoutFirst) })
		app.Settle()
		app.Post(func() { expandedSig.Set(allExpanded) })
		app.Settle()
	}
}

func BenchmarkListTyped2000(b *testing.B) {
	labels := make([]string, 2000)
	for i := range labels {
		labels[i] = fmt.Sprintf("PackageFile_%04d.go", i)
	}
	cx := core.NewRoot(core.RootOptions{})
	defer cx.Dispose()
	sel := NewSelection(cx, false)
	l := List{
		Count:     func() int { return len(labels) },
		Key:       func(i int) any { return labels[i] },
		RowLabel:  func(i int) string { return labels[i] },
		Selection: sel,
	}
	k := &listKeys{
		list:     &l,
		columns:  1,
		first:    0,
		last:     2000,
		loadAt:   -1,
		ref:      new(core.Ref),
		announce: func(int) {},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		k.typed("packagefile_19")
		if sel.Cursor() != "PackageFile_1900.go" {
			b.Fatalf("cursor = %v", sel.Cursor())
		}
		sel.Set(labels[0])
		k.at = 0
	}
}

func BenchmarkListKeyNav2000(b *testing.B) {
	labels := make([]string, 2000)
	for i := range labels {
		labels[i] = fmt.Sprintf("Row_%04d", i)
	}
	var sel *Selection
	changes := 0
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		sel = NewSelection(cx, true)
		return List{
			TestID:            "list",
			Count:             func() int { return len(labels) },
			Key:               func(i int) any { return labels[i] },
			RowLabel:          func(i int) string { return labels[i] },
			Selection:         sel,
			OnSelectionChange: func(*Selection) { changes++ },
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return labels[r.Index()] }}
			},
			Style:         core.Style{Width: core.Pt(400), Height: core.Pt(400)},
			ItemStyle:     core.Style{Height: core.Pt(24)},
			EstimatedSize: 24,
		}
	}, nsgotest.Size(400, 400), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Press("label:Row_0000")

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Key("shift+down")
		app.Key("shift+down")
		app.Key("shift+down")
		app.Key("up")
	}
	if changes == 0 {
		b.Fatal("expected selection changes")
	}
}

func BenchmarkListIndex2000(b *testing.B) {
	items := makeBenchSelectItems(2000, true)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		x := newListIndex(items)
		if len(x.folded) != 2000 {
			b.Fatalf("folded = %d", len(x.folded))
		}
	}
}

func BenchmarkListShownAllAndFilter2000(b *testing.B) {
	items := makeBenchSelectItems(2000, true)
	x := newListIndex(items)

	b.Run("All", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m := x.matching("", nil)
			s := newListShown(x, m)
			if len(s.items) != 2000 {
				b.Fatalf("items = %d", len(s.items))
			}
		}
	})

	b.Run("Narrow", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			m1 := x.matching("item", nil)
			s1 := newListShown(x, m1)
			m2 := x.matching("item 19", m1)
			s2 := newListShown(x, m2)
			if len(s1.items) != 2000 || len(s2.items) != 100 {
				b.Fatalf("got %d, %d", len(s1.items), len(s2.items))
			}
		}
	})

	b.Run("FindTyped", func(b *testing.B) {
		s := newListShown(x, x.matching("", nil))
		b.ReportAllocs()
		for b.Loop() {
			got := findTyped(s.enabled, s.rowOf(0), x.folded, "option item 19")
			if got < 0 {
				b.Fatal("expected match")
			}
		}
	})
}

func BenchmarkComboboxFilterAndNav2000(b *testing.B) {
	items := makeBenchSelectItems(2000, true)
	selected := make([]string, 50)
	for i := range selected {
		selected[i] = fmt.Sprintf("val-%04d", i*20)
	}
	var query *core.Signal[string]
	var open *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		query = core.NewSignal(cx, "")
		open = core.NewSignal(cx, true)
		return Combobox{
			TestID:   "cb",
			Label:    "Items",
			Multiple: true,
			Items:    func() []SelectItem { return items },
			Value:    func() []string { return selected },
			Open:     open.Get,
			Query:    func() *string { q := query.Get(); return &q },
			Style:    core.Style{Width: core.Pt(300), Height: core.Pt(32)},
		}
	}, nsgotest.Size(600, 600), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Settle()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { query.Set("item 1") })
		app.Settle()
		app.Post(func() { query.Set("item 19") })
		app.Settle()
		app.Key("down")
		app.Post(func() { query.Set("") })
		app.Settle()
	}
}

func BenchmarkSelectOpenAndNav2000(b *testing.B) {
	items := makeBenchSelectItems(2000, false)
	val := "val-1850"
	var open *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return Select{
			TestID:  "sel",
			Label:   "Choice",
			Trigger: core.Text{Content: "Pick"},
			Items:   func() []SelectItem { return items },
			Value:   func() *string { return &val },
			Open:    open.Get,
			Style:   core.Style{Width: core.Pt(200), Height: core.Pt(32)},
		}
	}, nsgotest.Size(600, 600), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Settle()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { open.Set(true) })
		app.Settle()
		app.Key("down")
		app.Post(func() { open.Set(false) })
		app.Settle()
	}
}

func BenchmarkSuggestListUpdate500(b *testing.B) {
	all := make([]SuggestItem, 500)
	for i := range all {
		all[i] = SuggestItem{
			ID:     fmt.Sprintf("u-%03d", i),
			Label:  fmt.Sprintf("UserName_%03d", i),
			Insert: fmt.Sprintf("@user_%03d", i),
		}
	}
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		s := core.NewSuggest(cx, core.SuggestOptions{})
		return core.View{Children: []core.Node{
			core.Input{TestID: "f", Label: "To", Suggest: s, Role: core.RoleCombobox},
			SuggestList{
				Suggest:    s,
				Label:      "People",
				TestID:     "people",
				PopupStyle: core.Style{Width: core.Pt(240), MaxHeight: core.Pt(240)},
				ItemStyle:  core.Style{Height: core.Pt(28)},
				Items: func(q string) []SuggestItem {
					if q == "a" {
						return all[:250]
					}
					return all
				},
			},
		}}
	}, nsgotest.Size(600, 600), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Type("id:f", "@")

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Type("id:f", "a")
		app.Key("down")
		app.Key("down")
		app.Key("backspace")
	}
}

func BenchmarkTabsRenderWithIndicator(b *testing.B) {
	tabs := make([]core.Node, 20)
	for i := range tabs {
		tabs[i] = Tab{Label: fmt.Sprintf("Tab %d", i)}
	}
	indStyle := core.Style{Height: core.Pt(2), Background: core.RGB(0x2563EB)}
	var show *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		show = core.NewSignal(cx, false)
		return core.Show{
			When: show.Get,
			Then: func(*core.Scope) core.Node {
				return Tabs{
					Label:          "Navigation",
					IndicatorStyle: indStyle,
					Children:       tabs,
				}
			},
		}
	}, nsgotest.Size(600, 100), nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))
	app.Settle()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { show.Set(true) })
		app.Settle()
		app.Post(func() { show.Set(false) })
		app.Settle()
	}
}

func BenchmarkMenuRenderSheet50(b *testing.B) {
	items := make([]core.Node, 0, 55)
	for i := range 50 {
		if i > 0 && i%10 == 0 {
			items = append(items, MenuSeparator{})
		}
		items = append(items, MenuItem{
			Label:     fmt.Sprintf("Action %02d", i),
			Indicator: core.Text{Content: "*"},
			Children:  []core.Node{core.Text{Content: fmt.Sprintf("Action %02d", i)}},
		})
	}
	var open *core.Signal[bool]
	app := nsgotest.Start(b, func(cx *core.Scope) core.Node {
		open = core.NewSignal(cx, false)
		return Menu{
			TestID:       "menu",
			Presentation: PresentSheet,
			Open:         open.Get,
			Trigger:      core.Text{Content: "Menu"},
			Children:     items,
		}
	}, nsgotest.Size(400, 800), nsgotest.Environment(core.Environment{Idiom: core.IdiomPhone}))
	app.Settle()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		app.Post(func() { open.Set(true) })
		app.Settle()
		app.Post(func() { open.Set(false) })
		app.Settle()
	}
}

func BenchmarkTableRender200(b *testing.B) {
	rows := make([]core.Node, 200)
	for i := range rows {
		rows[i] = TableRow{Children: []core.Node{
			TableCell{Children: []core.Node{core.Text{Content: fmt.Sprintf("INV%04d", i)}}},
			TableCell{Children: []core.Node{core.Text{Content: "Paid"}}},
			TableCell{Children: []core.Node{core.Text{Content: "$120.00"}}},
		}}
	}
	cx := core.NewRoot(core.RootOptions{})
	defer cx.Dispose()

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		n := Table{
			Label: "Invoices",
			Children: []core.Node{
				TableBody{Children: rows},
			},
		}.Render(cx)
		if n == nil {
			b.Fatal("nil node")
		}
	}
}
