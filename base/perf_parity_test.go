package base

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTreeFlatAndRowsParity(t *testing.T) {
	if f := newTreeFlat(nil); len(f.nodes) != 0 || treeRows(f, nil) != nil || f.open([]string{"x"}) != nil {
		t.Fatalf("empty tree flat = %+v", f)
	}
	items := []TreeItem{
		{ID: "f1", Label: "Folder 1", Children: []TreeItem{
			{ID: "f1a", Label: "Sub A", Children: []TreeItem{
				{ID: "leaf1", Label: "Leaf 1"},
				{ID: "leaf2", Label: "Leaf 2", Disabled: true},
			}},
			{ID: "leaf3", Label: "Leaf 3"},
		}},
		{ID: "f2", Label: "Folder 2", Children: []TreeItem{
			{ID: "leaf4", Label: "Leaf 4"},
		}},
		{ID: "leaf5", Label: "Leaf 5"},
	}
	f := newTreeFlat(items)
	if len(f.nodes) != 8 {
		t.Fatalf("nodes = %d, want 8", len(f.nodes))
	}
	// Collapsed root: only top-level items visible.
	if got := treeRows(f, nil); !slices.Equal(got, []int{0, 5, 7}) {
		t.Fatalf("collapsed rows = %v, want [0 5 7]", got)
	}
	// Unsorted + duplicate + leaf IDs in open().
	open := f.open([]string{"f2", "leaf5", "f1a", "f2", "missing"})
	if !slices.Equal(open, []int{1, 5}) {
		t.Fatalf("open = %v, want [1 5]", open)
	}
	// f1a (node 1) is open, but its parent f1 (node 0) is closed: subtree of f1 skipped whole.
	if got := treeRows(f, open); !slices.Equal(got, []int{0, 5, 6, 7}) {
		t.Fatalf("rows with closed parent = %v, want [0 5 6 7]", got)
	}
	// Already sorted open IDs skip sort path and produce identical result.
	openSorted := f.open([]string{"f1", "f1a", "f2"})
	if !slices.Equal(openSorted, []int{0, 1, 5}) {
		t.Fatalf("openSorted = %v, want [0 1 5]", openSorted)
	}
	if got := treeRows(f, openSorted); !slices.Equal(got, []int{0, 1, 2, 3, 4, 5, 6, 7}) {
		t.Fatalf("fully expanded rows = %v", got)
	}
	// treeRowNear walks ancestors without allocating.
	collapsed := treeRows(f, nil)
	if got := treeRowNear(f, collapsed, 2); got != 0 {
		t.Fatalf("treeRowNear(leaf1) = %d, want 0", got)
	}
	// keyAt caches boxed string keys.
	if k := f.keyAt(0); k != "f1" {
		t.Fatalf("keyAt(0) = %v, want f1", k)
	}
	if k := f.keyAt(0); k != "f1" {
		t.Fatalf("cached keyAt(0) = %v, want f1", k)
	}
}

func TestTreeTypedASCIIAndUnicodeParity(t *testing.T) {
	items := []TreeItem{
		{ID: "a", Label: "Alpha"},
		{ID: "b", Label: "apricot"},
		{ID: "c", Label: "Disabled", Disabled: true},
		{ID: "d", Label: "Éclair"},
		{ID: "e", Label: "İ"},
		{ID: "f", Label: "Go"},
		{ID: "g", Label: "Gamma"},
	}
	f := newTreeFlat(items)
	rows := treeRows(f, nil)
	for _, tc := range []struct {
		from  int
		typed string
		want  int
	}{
		{-1, "", -1},
		{0, "a", 1},
		{1, "aa", 0},
		{0, "ap", 1},
		{-1, "d", -1},
		{-1, "é", 3},
		{-1, "éclair", 3},
		{-1, "i", 4},
		{-1, "gol", -1},
		{-1, "ga", 6},
		{-1, "G", -1}, // uppercase prefix never matches strings.ToLower output
	} {
		if got := treeTyped(f, rows, tc.from, tc.typed); got != tc.want {
			t.Errorf("treeTyped(from=%d, %q) = %d, want %d", tc.from, tc.typed, got, tc.want)
		}
	}

	// ASCII-only tree typeahead must not allocate.
	asciiFlat := newTreeFlat([]TreeItem{
		{ID: "a", Label: "Alpha"},
		{ID: "b", Label: "apricot"},
		{ID: "c", Label: "Go"},
		{ID: "d", Label: "Gamma"},
	})
	asciiRows := treeRows(asciiFlat, nil)
	if allocs := testing.AllocsPerRun(20, func() {
		if got := treeTyped(asciiFlat, asciiRows, 0, "ga"); got != 3 {
			t.Fatalf("got %d", got)
		}
	}); allocs != 0 {
		t.Fatalf("ASCII treeTyped allocated %v times, want 0", allocs)
	}
}

func TestTreeOpenFollowAndNavigationParity(t *testing.T) {
	var itemsSig *core.Signal[[]TreeItem]
	var ref TreeRef
	var expandedLog []string
	initial := []TreeItem{
		{ID: "d0", Label: "Dir0", Children: []TreeItem{
			{ID: "d0-dis", Label: "DisabledChild", Disabled: true},
			{ID: "d0-ok", Label: "EnabledChild"},
		}},
		{ID: "d1", Label: "Dir1", Children: []TreeItem{
			{ID: "d1-sub", Label: "Sub1", Children: []TreeItem{
				{ID: "d1-leaf", Label: "DeepLeaf"},
			}},
		}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		itemsSig = core.NewSignalFunc(cx, initial, nil)
		return Tree{
			Ref:             &ref,
			TestID:          "tree",
			Label:           "Files",
			Items:           itemsSig.Get,
			DefaultExpanded: []string{"d0"},
			OnExpandedChange: func(ids []string) {
				expandedLog = slices.Clone(ids)
			},
			Row: func(_ *core.Scope, r TreeRow) core.Node {
				return core.Text{ContentFunc: func() string {
					e := r.Entry()
					if e.Folder && r.Expanded() {
						return "open:" + e.Label
					}
					return "closed:" + e.Label
				}}
			},
			EstimatedSize: 24,
			Style:         core.Style{Width: core.Pt(300), Height: core.Pt(300)},
		}
	}, nsgotest.Size(300, 300), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))

	// DefaultExpanded is reflected immediately on mount.
	app.Find("text:open:Dir0")
	app.Find("text:closed:Dir1")

	// Right on already-expanded folder skips disabled child and selects EnabledChild.
	app.Focus("id:tree")
	app.Key("down")  // selects Dir0
	app.Key("right") // enters EnabledChild
	if !app.Find("label:EnabledChild").Props.Selected {
		t.Fatal("Right did not move to first enabled child")
	}

	// Left moves back to parent Dir0, second Left collapses Dir0.
	app.Key("left")
	if !app.Find("label:Dir0").Props.Selected {
		t.Fatal("Left did not move back to parent")
	}
	app.Key("left")
	app.Find("text:closed:Dir0")
	if len(expandedLog) != 0 {
		t.Fatalf("expandedLog = %v, want empty", expandedLog)
	}

	// RevealItem expands nested ancestors and shows DeepLeaf.
	app.Post(func() { ref.RevealItem("d1-leaf") })
	app.Settle()
	app.Find("text:open:Dir1")
	app.Find("text:open:Sub1")
	app.Find("text:closed:DeepLeaf")

	// Replacing Items where Dir1 becomes a leaf updates Expanded cleanly.
	app.Post(func() {
		itemsSig.Set([]TreeItem{{ID: "d1", Label: "Dir1"}})
	})
	app.Settle()
	app.Find("text:closed:Dir1")
}

func TestListAnchorCacheAndZeroAllocSelectionParity(t *testing.T) {
	t.Run("index keys without Key func", func(t *testing.T) {
		var sel *Selection
		changes := 0
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			sel = NewSelection(cx, true)
			return List{
				TestID:            "list",
				Count:             func() int { return 30 },
				RowLabel:          func(i int) string { return fmt.Sprintf("Item %02d", i) },
				Selection:         sel,
				OnSelectionChange: func(*Selection) { changes++ },
				Row: func(_ *core.Scope, r core.ListRow) core.Node {
					return core.Text{ContentFunc: func() string { return fmt.Sprintf("Item %02d", r.Index()) }}
				},
				Style:     core.Style{Height: core.Pt(300)},
				ItemStyle: core.Style{Height: core.Pt(24)},
			}
		}, nsgotest.Environment(core.Environment{Idiom: core.IdiomDesktop}))

		app.Press("label:Item 02")
		app.Key("shift+down")
		app.Key("shift+down")
		if got := sel.Keys(); !slices.Equal(got, []any{2, 3, 4}) {
			t.Fatalf("selected = %v, want [2 3 4]", got)
		}
		if changes != 3 {
			t.Fatalf("changes = %d, want 3", changes)
		}
		// Pressing shift+up back to 3 updates selection to [2 3].
		app.Key("shift+up")
		if got := sel.Keys(); !slices.Equal(got, []any{2, 3}) {
			t.Fatalf("after shift+up selected = %v, want [2 3]", got)
		}
	})

	t.Run("single-select changeSelection zero allocs", func(t *testing.T) {
		cx := core.NewRoot(core.RootOptions{})
		defer cx.Dispose()
		sel := NewSelection(cx, false)
		sel.Set(0)
		calls := 0
		l := List{
			Count:             func() int { return 10 },
			Selection:         sel,
			OnSelectionChange: func(*Selection) { calls++ },
		}
		k := &listKeys{list: &l, columns: 1, at: 0, anchorAt: 0, first: 0, last: 10, ref: new(core.Ref), announce: func(int) {}}
		noop := func() {}
		if allocs := testing.AllocsPerRun(20, func() {
			k.changeSelection(noop)
		}); allocs != 0 {
			t.Fatalf("no-op single-select changeSelection allocated %v times, want 0", allocs)
		}
		if calls != 0 {
			t.Fatalf("no-op changeSelection fired %d times", calls)
		}

		// Multi-select reorder check must not allocate a lookup map.
		multi := NewSelection(cx, true)
		multi.Set("a", "b", "c", "d")
		reordered := []any{"d", "b", "a", "c"}
		if allocs := testing.AllocsPerRun(20, func() {
			if !sameSelectionRows(reordered, multi) {
				t.Fatal("expected reordered selection to match")
			}
		}); allocs != 0 {
			t.Fatalf("sameSelectionRows allocated %v times, want 0", allocs)
		}
	})
}

func TestListboxIndexArenaAndLookupParity(t *testing.T) {
	items := make([]SelectItem, 0, 40)
	items = append(items,
		SelectItem{Value: "empty", Title: "", Group: "G1"},
		SelectItem{Value: "lower", Title: "already lower", Group: "G1"},
		SelectItem{Value: "mixed", Title: "MixedCase Title", Group: "G1"},
		SelectItem{Value: "uni", Title: "Café İstanbul 日本語", Group: "G2"},
		SelectItem{Value: "dup", Title: "Dup Disabled", Disabled: true, Group: "G2"},
		SelectItem{Value: "dup", Title: "Dup Enabled", Group: "G2"},
	)
	for i := range 34 {
		items = append(items, SelectItem{
			Value: fmt.Sprintf("v-%02d", i),
			Title: fmt.Sprintf("Extra Item %02d", i),
			Group: "G3",
		})
	}

	x := newListIndex(items)
	for i, it := range items {
		want := strings.ToLower(it.Title)
		if x.folded[i] != want {
			t.Fatalf("folded[%d] = %q, want %q", i, x.folded[i], want)
		}
	}

	// newListShownAll must match newListShown(x, x.matching("", nil)) exactly.
	sAll := newListShownAll(x)
	sMatch := newListShown(x, x.matching("", nil))
	if !slices.Equal(sAll.rows, sMatch.rows) || !slices.Equal(sAll.items, sMatch.items) || !slices.Equal(sAll.enabled, sMatch.enabled) {
		t.Fatalf("newListShownAll diverged from newListShown")
	}
	for r := range sAll.rows {
		if sAll.keyAt(x, r) != sMatch.keyAt(x, r) {
			t.Fatalf("keyAt(%d) mismatch", r)
		}
	}

	// Value lookup parity: first wins for titleOf / findValue, first enabled for findEnabledValue.
	if got := x.findValue("dup"); got != 4 {
		t.Fatalf("findValue(dup) = %d, want 4", got)
	}
	if got := x.findEnabledValue("dup"); got != 5 {
		t.Fatalf("findEnabledValue(dup) = %d, want 5", got)
	}
	if got := x.titleOf("dup"); got != "Dup Disabled" {
		t.Fatalf("titleOf(dup) = %q, want Dup Disabled", got)
	}
	if got := x.selectedTitles([]string{"uni", "dup", "missing", "v-33"}).Text; got != "Café İstanbul 日本語, Dup Disabled, Extra Item 33" {
		t.Fatalf("selectedTitles = %q", got)
	}
	if got := sAll.followIndex(x, "dup"); got != 5 {
		t.Fatalf("followIndex(dup) = %d, want 5", got)
	}

	// noFilter index skips folded allocation and produces identical rows.
	xNoFold := buildListIndex(items, false)
	if xNoFold.folded != nil {
		t.Fatal("buildListIndex(fold=false) allocated folded slice")
	}
	if !slices.Equal(newListShownAll(xNoFold).rows, sAll.rows) {
		t.Fatal("noFilter rows mismatch")
	}
}

func TestComboboxGroupedRowTypePoolingParity(t *testing.T) {
	items := []SelectItem{
		{Value: "a", Title: "Apple", Group: "Fruits"},
		{Value: "b", Title: "Apricot", Group: "Fruits"},
		{Value: "c", Title: "Carrot", Group: "Vegetables"},
		{Value: "d", Title: "Celery", Group: "Vegetables"},
	}
	var chosen []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Combobox{
			TestID:     "cb",
			Label:      "Food",
			Items:      func() []SelectItem { return items },
			Empty:      core.Text{Content: "None"},
			OnChange:   func(v []string) { chosen = v },
			Style:      core.Style{Width: core.Pt(220), Height: core.Pt(32)},
			ListStyle:  core.Style{MaxHeight: core.Pt(200)},
			ItemStyle:  core.Style{Height: core.Pt(28)},
			GroupStyle: core.Style{Height: core.Pt(24)},
		}
	}, nsgotest.Size(400, 400), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))

	app.Focus("role:combobox")
	app.Key("down")
	app.Find("role:header Fruits")
	app.Find("role:header Vegetables")

	app.Type("role:combobox", "ca")
	if app.Exists("role:header Fruits") {
		t.Fatal("Fruits header stayed after filtering to 'ca'")
	}
	app.Find("role:header Vegetables")
	if active := app.ActiveDescendant("role:combobox"); active == nil || active.Props.Label != "Carrot" {
		t.Fatalf("active = %+v, want Carrot", active)
	}

	app.Key("backspace")
	app.Type("role:combobox", "el")
	if active := app.ActiveDescendant("role:combobox"); active == nil || active.Props.Label != "Celery" {
		t.Fatalf("active = %+v, want Celery", active)
	}
	app.Key("enter")
	if !slices.Equal(chosen, []string{"d"}) {
		t.Fatalf("chosen = %v, want [d]", chosen)
	}
}

func TestMenuSheetCachedHideStyleSubmenuIsolation(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Menu{
			TestID:       "m",
			Presentation: PresentSheet,
			DefaultOpen:  true,
			Trigger:      core.Text{Content: "Open"},
			Children: []core.Node{
				MenuItem{TestID: "top1", Label: "Top 1", Indicator: core.Text{Content: "*"}, Children: []core.Node{core.Text{Content: "Top 1"}}},
				MenuSeparator{TestID: "sep"},
				Submenu{
					TestID:  "sub",
					Label:   "More",
					Trigger: core.Text{Content: "More"},
					Back:    core.Text{Content: "Back"},
					Children: []core.Node{
						MenuItem{TestID: "sub1", Label: "Sub 1", Children: []core.Node{core.Text{Content: "Sub 1"}}},
					},
				},
			},
		}
	}, nsgotest.Size(400, 600), nsgotest.Environment(core.Environment{Idiom: core.IdiomPhone}))

	app.Find("text:Top 1")
	if app.Exists("text:Sub 1") {
		t.Fatal("submenu item shown at top level")
	}
	app.Press("id:sub")
	app.Find("text:Sub 1")
	if app.Exists("text:Top 1") {
		t.Fatal("top-level item stayed visible inside submenu")
	}
	app.Press("text:Back")
	app.Find("text:Top 1")
	if app.Exists("text:Sub 1") {
		t.Fatal("submenu item stayed visible after Back")
	}
}
