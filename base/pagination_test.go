package base_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPaginationAccessibilityCurrent(t *testing.T) {
	var page *core.Signal[int]
	var compact *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page = core.NewSignal(cx, 1)
		compact = core.NewSignal(cx, false)
		return base.Pagination{
			Page:          page.Get,
			TotalPages:    func() int { return 10 },
			Compact:       compact.Get,
			PreviousLabel: "Previous",
			NextLabel:     "Next",
			OnChange:      page.Set,
			Style:         core.Style{Height: core.Pt(32)},
			ItemStyle:     core.Style{Width: core.Pt(32), Height: core.Pt(32)},
		}
	})

	cur := app.Find("state:current")
	if cur.Props.Current != core.AccessibilityCurrentPage || app.Find(`role:button "1"`).ID != cur.ID {
		t.Fatalf("page 1 current = %+v (id %d), want AccessibilityCurrentPage on page 1", cur.Props.Current, cur.ID)
	}
	if app.Find(`role:button "2"`).Props.Current != core.AccessibilityCurrentNone {
		t.Fatalf("page 2 current = %v, want None", app.Find(`role:button "2"`).Props.Current)
	}
	if app.Find("role:button Next").Props.Current != core.AccessibilityCurrentNone {
		t.Fatalf("Next button current = %v, want None", app.Find("role:button Next").Props.Current)
	}

	app.Press(`role:button "3"`)
	app.Settle()
	if cur = app.Find("state:current"); cur.Props.Current != core.AccessibilityCurrentPage || app.Find(`role:button "3"`).ID != cur.ID {
		t.Fatalf("page 3 current = %+v (id %d), want AccessibilityCurrentPage on page 3", cur.Props.Current, cur.ID)
	}
	if app.Find(`role:button "1"`).Props.Current != core.AccessibilityCurrentNone {
		t.Fatalf("page 1 current after leaving = %v, want None", app.Find(`role:button "1"`).Props.Current)
	}

	app.Post(func() { compact.Set(true) })
	app.Settle()
	if app.Exists("state:current") {
		t.Fatal("compact pagination still exposes a visible state:current node")
	}
}
