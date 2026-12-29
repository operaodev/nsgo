package press_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A secondary click on a link or a linked image in a TextView opens its menu, the one the page draws on the web, whose rows, submenus and keys work as a desktop's.
func TestTextViewLinkMenu(t *testing.T) {
	switch nsgotest.Target() {
	case "", "web":
	default:
		t.Skipf("the platform's own menu shows on %s", nsgotest.Target())
	}
	const image = "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20width='40'%20height='40'/%3E"
	opts := []nsgotest.Option{nsgotest.Size(320, 240)}
	if nsgotest.Target() == "" {
		opts = append(opts, nsgotest.Environment(core.Environment{OS: core.OSWeb, Idiom: core.IdiomDesktop}))
	}
	log := make(chan string, 8)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.OnKey("down", func() { log <- "the app's down" })
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 8}, Children: []core.Node{
			textview.TextView{Markdown: "[Docs](https://nsgo.dev/guide)\n\n[![Logo](" + image + ")](https://nsgo.dev/)",
				Styles:      textview.Styles{textview.PartImage: {Width: core.Pt(40), Height: core.Pt(40)}},
				OnLinkPress: func(e textview.LinkPressEvent) { log <- "open " + e.URL },
				LinkMenu: func(url string, items []core.MenuItem) []core.MenuItem {
					return append(items, core.MenuItem{Separator: true},
						core.MenuItem{Label: "Share", Items: []core.MenuItem{{Label: "Mail", OnSelect: func() { log <- "mail " + url }}}})
				}},
		}}
	}, opts...)
	want := func(s string) {
		t.Helper()
		select {
		case got := <-log:
			if got != s {
				t.Fatalf("got %q, want %q", got, s)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("nothing happened, want %q", s)
		}
	}
	open := func(selector string) {
		t.Helper()
		app.RightClick(selector)
		var labels []string
		for _, it := range app.PopupMenu {
			labels = append(labels, it.Label)
		}
		if !slices.Equal(labels, []string{"Open Link", "Copy Link", "", "Share"}) {
			t.Fatalf("%s: menu %q", selector, labels)
		}
	}
	for selector, url := range map[string]string{"text:Docs": "https://nsgo.dev/guide", "label:Logo": "https://nsgo.dev/"} {
		open(selector)
		app.ChoosePopup("Open Link")
		want("open " + url)
		open(selector)
		app.ChoosePopup("Share", "Mail")
		want("mail " + url)
		open(selector)
		app.ClosePopup()
	}
	if nsgotest.Target() != "" {
		// The keys are the menu's while it shows, and the app's again after.
		open("text:Docs")
		for _, key := range []string{"down", "down", "down", "right", "enter"} {
			app.Key(key)
		}
		want("mail https://nsgo.dev/guide")
		app.Key("down")
		want("the app's down")
		open("text:Docs")
		app.Key("escape")
		// A press beside the menu closes it alone.
		open("label:Logo")
		app.PressAt("text:Docs", core.Point{X: 2, Y: 2})
	}
	if len(log) > 0 {
		t.Fatalf("a closed menu chose %q", <-log)
	}
}
