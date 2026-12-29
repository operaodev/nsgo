package base_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestLinkOpenSystemAllowlistsSchemes(t *testing.T) {
	var reported []string
	links := []struct {
		id      string
		href    string
		schemes []string
	}{
		{"https", "https://nsgo.dev", nil},
		{"upper", "HTTPS://example.com/docs", nil},
		{"mailto", "mailto:ada@nsgo.dev", nil},
		{"tel", "tel:+15550100", nil},
		{"searchms", `search-ms:query=invoice&crumb=location:\\attacker.example\share`, nil},
		{"msdt", "ms-msdt:/id", nil},
		{"office", "ms-officecmd:foo", nil},
		{"smb", "smb://attacker.example/share/x", nil},
		{"js", "javascript:alert(1)", nil},
		{"slack-blocked", "slack://open", nil},
		{"slack-allowed", "slack://open", []string{"slack"}},
		{"js-optin", "javascript:alert(1)", []string{"javascript"}},
		{"searchms-optin", "search-ms:query=x", []string{"search-ms"}},
	}

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var children []core.Node
		for _, l := range links {
			children = append(children, base.Link{
				TestID:      l.id,
				Href:        l.href,
				LinkSchemes: l.schemes,
				OnOpen:      func(href string) { reported = append(reported, href) },
				Style:       core.Style{Height: core.Pt(24)},
				Children:    []core.Node{core.Text{Content: l.id}},
			})
		}
		return core.View{Children: children}
	})

	for _, l := range links {
		app.Press(l.id)
	}

	if len(reported) != len(links) {
		t.Fatalf("OnOpen called %d times, want %d", len(reported), len(links))
	}
	wantOpened := []string{
		"https://nsgo.dev",
		"HTTPS://example.com/docs",
		"mailto:ada@nsgo.dev",
		"tel:+15550100",
		"slack://open",
	}
	if !slices.Equal(app.OpenedURLs, wantOpened) {
		t.Errorf("OpenedURLs = %v, want %v", app.OpenedURLs, wantOpened)
	}
}

func TestLinkCurrent(t *testing.T) {
	var active *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		active = core.NewSignal(cx, "/docs")
		item := func(id, href string) core.Node {
			return base.Link{
				TestID:   id,
				Href:     href,
				OpenWith: base.LinkOpenApp,
				Current:  func() bool { return active.Get() == href },
				OnOpen:   active.Set,
				Style:    core.Style{Height: core.Pt(24)},
				Children: []core.Node{core.Text{Content: id}},
			}
		}
		return core.View{Children: []core.Node{
			item("docs", "/docs"),
			item("blog", "/blog"),
			base.Link{TestID: "plain", Href: "/about", OpenWith: base.LinkOpenApp, Children: []core.Node{core.Text{Content: "about"}}},
		}}
	})

	if got := app.Find("docs").Props.Current; got != core.AccessibilityCurrentPage {
		t.Fatalf("docs Current = %v, want AccessibilityCurrentPage", got)
	}
	if got := app.Find("blog").Props.Current; got != core.AccessibilityCurrentNone {
		t.Fatalf("blog Current = %v, want None", got)
	}
	if got := app.Find("plain").Props.Current; got != core.AccessibilityCurrentNone {
		t.Fatalf("plain Current = %v, want None", got)
	}

	app.Press("blog")
	app.Settle()
	if got := app.Find("docs").Props.Current; got != core.AccessibilityCurrentNone {
		t.Fatalf("docs Current after switch = %v, want None", got)
	}
	if got := app.Find("blog").Props.Current; got != core.AccessibilityCurrentPage {
		t.Fatalf("blog Current after switch = %v, want AccessibilityCurrentPage", got)
	}
}
