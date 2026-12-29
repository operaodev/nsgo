package richeditor_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A long press on a link or a linked image in a TextView opens the system's context menu on iOS and presses nothing, in selectable text too; a tap still opens the link.
func TestTextViewLinkMenuOnIOS(t *testing.T) {
	if target := nsgotest.Target(); target != "" && target != "ios_simulator" {
		t.Skipf("requires iOS's context menus, skipping %s", target)
	}
	const image = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	opts := []nsgotest.Option{nsgotest.Size(320, 480)}
	if nsgotest.Target() == "" {
		opts = append(opts, nsgotest.Environment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone}))
	}
	log := make(chan string, 8)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(80), Gap: 16}, Children: []core.Node{
			textview.TextView{Markdown: "[Docs](https://nsgo.dev/guide)\n\n[![Logo](" + image + ")](https://nsgo.dev/)", Selectable: true,
				Styles:      textview.Styles{textview.PartImage: {Width: core.Pt(60), Height: core.Pt(60)}},
				OnLinkPress: func(e textview.LinkPressEvent) { log <- "open " + e.URL },
				LinkMenu: func(url string, items []core.MenuItem) []core.MenuItem {
					return append(items, core.MenuItem{Label: "Share", OnSelect: func() { log <- "share " + url }})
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
	for _, c := range []struct{ selector, url string }{{"text:Docs", "https://nsgo.dev/guide"}, {"label:Logo", "https://nsgo.dev/"}} {
		app.LongPressAt(c.selector, core.Point{X: 10, Y: 10})
		var labels []string
		for _, it := range app.PopupMenu {
			labels = append(labels, it.Label)
		}
		if !slices.Equal(labels, []string{"Open Link", "Copy Link", "Share"}) {
			t.Fatalf("%s: menu %q", c.selector, labels)
		}
		app.ChoosePopup("Share")
		want("share " + c.url)
		if nsgotest.Target() != "" {
			time.Sleep(time.Second) // UIKit takes the closing menu away, which holds the touches meanwhile.
		}
		app.PressAt(c.selector, core.Point{X: 10, Y: 10})
		want("open " + c.url)
	}
	if len(log) > 0 {
		t.Fatalf("something more happened: %q", <-log)
	}
}
