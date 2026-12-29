package core_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// orderList is a list of 50 point rows that take the focus, each named by the id it shows.
type orderList struct {
	app  *nsgotest.App
	cx   *core.Scope
	list *core.Ref
	rows *core.Signal[[]int]
	refs map[int]*core.Ref
}

func startOrderList(t *testing.T, sticky []int, scope bool) *orderList {
	f := &orderList{list: new(core.Ref), refs: map[int]*core.Ref{}}
	ids := make([]int, 100)
	for i := range ids {
		ids[i] = i
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.cx, f.rows = cx, core.NewSignalFunc(cx, ids, nil)
		return core.View{FocusScope: scope, Children: []core.Node{core.List{
			Ref: f.list, Style: core.Style{Height: core.Pt(200)}, EstimatedSize: 50, StickyHeaderIndices: sticky,
			Count: func() int { return len(f.rows.Get()) },
			Key:   func(i int) any { return f.rows.Get()[i] },
			Row: func(_ *core.Scope, row core.ListRow) core.Node {
				ref := new(core.Ref)
				return core.View{Ref: ref, Style: core.Style{Height: core.Pt(50)}, OnPress: func(core.PressEvent) {}, TestIDFunc: func() string {
					id := f.rows.Get()[row.Index()]
					f.refs[id] = ref
					return fmt.Sprint("row-", id)
				}}
			}}}}
	}, nsgotest.Size(200, 400), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	return f
}

func (f *orderList) set(rows []int) {
	f.rows.Set(rows)
	f.app.Settle()
}

func (f *orderList) scrollTo(y core.Points) {
	f.list.ScrollTo(core.Point{Y: y}, false)
	f.app.Settle()
}

// walk moves the focus count rows on from the one at row, and back, by Tab and by MoveFocus, and expects the rows in their order.
func (f *orderList) walk(t *testing.T, row, count int) {
	t.Helper()
	rows := f.rows.GetUntracked()
	for _, by := range []string{"Tab", "MoveFocus"} {
		f.refs[rows[row]].Focus()
		f.app.Settle()
		at := row
		for step := range 2 * count {
			key, dir, by1 := "tab", core.FocusDirNext, 1
			if step >= count {
				key, dir, by1 = "shift+tab", core.FocusDirPrev, -1
			}
			if by == "Tab" {
				f.app.Key(key)
			} else {
				core.MoveFocus(f.cx, dir, false)
				f.app.Settle()
			}
			if at += by1; !f.refs[rows[at]].HoldsFocus() {
				got := "nothing"
				for id, r := range f.refs {
					if r.HoldsFocus() {
						got = fmt.Sprint("row ", id)
					}
				}
				t.Fatalf("%s, direction %d: the focus is on %s, want row %d", by, by1, got, rows[at])
			}
		}
	}
}

// Tab and MoveFocus visit a list's rows in their order, whichever cells show them.
func TestTabVisitsListRowsInOrder(t *testing.T) {
	for _, scope := range []bool{false, true} {
		for _, c := range []struct {
			name   string
			sticky []int
			change func(f *orderList)
			row    int
		}{
			{"at rest", nil, func(*orderList) {}, 0},
			{"row removed", nil, func(f *orderList) { f.set(slices.Delete(slices.Clone(f.rows.GetUntracked()), 3, 4)) }, 1},
			{"rows inserted", nil, func(f *orderList) { f.set(slices.Insert(slices.Clone(f.rows.GetUntracked()), 2, 200, 201)) }, 0},
			{"row moved", nil, func(f *orderList) {
				f.set(slices.Insert(slices.Delete(slices.Clone(f.rows.GetUntracked()), 1, 2), 4, 1))
			}, 0},
			{"scrolled down", nil, func(f *orderList) { f.scrollTo(300); f.scrollTo(730) }, 15},
			{"scrolled down and up", nil, func(f *orderList) { f.scrollTo(2000); f.scrollTo(1700); f.scrollTo(230) }, 5},
			{"sticky rows", []int{0, 6, 12}, func(*orderList) {}, 0},
			{"sticky rows scrolled", []int{0, 14, 17, 21}, func(f *orderList) { f.scrollTo(300); f.scrollTo(700) }, 15},
			{"sticky rows left behind", []int{2, 4, 6}, func(f *orderList) { f.scrollTo(280); f.scrollTo(0) }, 0},
		} {
			t.Run(fmt.Sprintf("%s, scope %v", c.name, scope), func(t *testing.T) {
				f := startOrderList(t, c.sticky, scope)
				c.change(f)
				f.walk(t, c.row, 8)
			})
		}
	}
}

// framedList is a list with a header, a footer and something for when it is empty, each a stop named by its test ID, as the rows are.
type framedList struct {
	app  *nsgotest.App
	cx   *core.Scope
	list core.Ref
	rows *core.Signal[[]int]
	// refs are the views that show each ID, and shows the ID each shows now, as cells take other rows.
	refs  map[string]*core.Ref
	shows map[*core.Ref]string
}

func startFramedList(t *testing.T, count int, sticky []int, scope bool) *framedList {
	f := &framedList{refs: map[string]*core.Ref{}, shows: map[*core.Ref]string{}}
	stop := func(id func() string) core.Node {
		ref := new(core.Ref)
		return core.View{Ref: ref, Style: core.Style{Height: core.Pt(50)}, OnPress: func(core.PressEvent) {}, TestIDFunc: func() string {
			id := id()
			f.refs[id], f.shows[ref] = ref, id
			return id
		}}
	}
	named := func(id string) core.Node { return stop(func() string { return id }) }
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		ids := make([]int, count)
		for i := range ids {
			ids[i] = i
		}
		f.cx, f.rows = cx, core.NewSignalFunc(cx, ids, nil)
		return core.View{FocusScope: scope, Children: []core.Node{named("before"), core.List{
			Ref: &f.list, Style: core.Style{Height: core.Pt(200)}, EstimatedSize: 50, StickyHeaderIndices: sticky,
			Header: named("header"), Footer: named("footer"), Empty: named("empty"),
			Count: func() int { return len(f.rows.Get()) },
			Key:   func(i int) any { return f.rows.Get()[i] },
			Row: func(_ *core.Scope, row core.ListRow) core.Node {
				return stop(func() string { return fmt.Sprint("row-", f.rows.Get()[row.Index()]) })
			}}, named("after")}}
	}, nsgotest.Size(200, 400), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	return f
}

func (f *framedList) focused() string {
	for ref, id := range f.shows {
		if ref.HoldsFocus() {
			return id
		}
	}
	return "nothing"
}

// walk expects Tab, then MoveFocus, to go through ids and back.
func (f *framedList) walk(t *testing.T, ids ...string) {
	t.Helper()
	for _, by := range []string{"Tab", "MoveFocus"} {
		f.refs[ids[0]].Focus()
		f.app.Settle()
		for i := 1; i < 2*len(ids)-1; i++ {
			at, key, dir := i, "tab", core.FocusDirNext
			if i >= len(ids) {
				at, key, dir = 2*len(ids)-2-i, "shift+tab", core.FocusDirPrev
			}
			if by == "Tab" {
				f.app.Key(key)
			} else {
				core.MoveFocus(f.cx, dir, false)
				f.app.Settle()
			}
			if got := f.focused(); got != ids[at] {
				t.Fatalf("%s, %s: the focus is on %s, want %s", by, key, got, ids[at])
			}
		}
	}
}

// Tab and MoveFocus go through a list as it reads: the header, the rows or what shows in their stead, then the footer.
func TestTabVisitsAListsFooterAfterItsRows(t *testing.T) {
	for _, scope := range []bool{false, true} {
		for _, sticky := range [][]int{nil, {0, 2}} {
			t.Run(fmt.Sprintf("sticky %v, scope %v", sticky, scope), func(t *testing.T) {
				startFramedList(t, 3, sticky, scope).walk(t, "before", "header", "row-0", "row-1", "row-2", "footer", "after")
				startFramedList(t, 0, sticky, scope).walk(t, "before", "header", "empty", "footer", "after")
				f := startFramedList(t, 60, sticky, scope)
				for _, y := range []core.Points{700, 1500, 1e6} {
					f.list.ScrollTo(core.Point{Y: y}, false)
					f.app.Settle()
				}
				f.walk(t, "row-57", "row-58", "row-59", "footer", "after")
			})
		}
	}
}

// Tab and Shift+Tab go on from the place of a removed row to the footer and the header beside it.
func TestFocusGoesOnFromARemovedRowToTheFooter(t *testing.T) {
	for _, c := range []struct {
		name           string
		count, remove  int
		next, previous string
	}{
		{"last row", 3, 2, "footer", "row-1"},
		{"first row", 3, 0, "row-1", "header"},
		{"only row", 1, 0, "empty", "header"},
	} {
		for _, back := range []bool{false, true} {
			f := startFramedList(t, c.count, nil, false)
			f.refs[fmt.Sprint("row-", c.remove)].Focus()
			f.app.Settle()
			f.rows.Set(slices.Delete(slices.Clone(f.rows.GetUntracked()), c.remove, c.remove+1))
			f.app.Settle()
			key, want := "tab", c.next
			if back {
				key, want = "shift+tab", c.previous
			}
			f.app.Key(key)
			if got := f.focused(); got != want {
				t.Errorf("%s, %s: the focus is on %s, want %s", c.name, key, got, want)
			}
		}
	}
}
