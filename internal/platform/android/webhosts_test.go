package android

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestFilterWebHosts holds the loads sent to the runtime to their view's hosts, as core's own check would were it passed by: a refused source becomes about:blank and a refused WebLoad is dropped, each reported once, and what the hosts allow, or an unrestricted view loads, goes on in the batch untouched.
func TestFilterWebHosts(t *testing.T) {
	webs := map[driver.NodeID]*driver.WebConfig{}
	var refused []string
	filter := func(items ...driver.MountItem) (*driver.MountBatch, bool) {
		t.Helper()
		refused = nil
		b := &driver.MountBatch{Items: slices.Clone(items)}
		out := filterWebHosts(webs, b, func(ev driver.Event) {
			if ev.Kind != driver.EventError || ev.ID != 4 || ev.Data != nil || ev.Navigation == nil || ev.Text != driver.RefusedNavigation(ev.Navigation.URL) {
				t.Errorf("refusal reported as %+v", ev)
			}
			refused = append(refused, ev.Navigation.URL)
		})
		for i := range items {
			if b.Items[i].Kind != items[i].Kind || b.Items[i].Payload != items[i].Payload {
				t.Fatalf("the original batch's item %d changed", i)
			}
		}
		return out, out == b
	}
	view := func(hosts string, src driver.WebSource) driver.MountItem {
		return driver.MountItem{Kind: driver.ItemWeb, ID: 4, Payload: &driver.WebConfig{Restricted: hosts != "", Hosts: hosts, Source: src}}
	}
	load := func(src driver.WebSource) driver.MountItem {
		return driver.MountItem{Kind: driver.ItemWebCommand, ID: 4, WebCommand: driver.WebLoad, Payload: &src}
	}
	other := driver.MountItem{Kind: driver.ItemKeepAwake}
	ok, evil := driver.WebSource{Src: "https://ok.example/"}, driver.WebSource{Src: "https://evil.example/"}
	badBase := driver.WebSource{HTML: "<p>x</p>", BaseURL: evil.Src}

	// No config yet: nothing loads.
	if out, _ := filter(other, load(ok), other); len(out.Items) != 2 || !slices.Equal(refused, []string{ok.Src}) {
		t.Errorf("before its config the view got %+v, refused %q", out.Items, refused)
	}
	for _, src := range []driver.WebSource{ok, {Src: "about:blank"}, {Src: "data:text/html,x"}, {HTML: "<p>x</p>"}, {HTML: "<p>x</p>", BaseURL: ok.Src}} {
		if _, same := filter(view("ok.example", src), load(src)); !same || refused != nil {
			t.Errorf("allowed %+v: batch copied, refused %q", src, refused)
		}
	}
	for _, src := range []driver.WebSource{evil, badBase, {Src: `https://evil.example\@ok.example/`}} {
		want := src.Src + src.BaseURL
		out, _ := filter(other, view("ok.example", src), other)
		if len(out.Items) != 3 || out.Items[1].Web().Source != (driver.WebSource{Src: "about:blank"}) || out.Items[1].Web().Hosts != "ok.example" || !slices.Equal(refused, []string{want}) {
			t.Errorf("source %+v: items %+v, refused %q", src, out.Items, refused)
		}
		if out, _ := filter(view("ok.example", src)); out.Items[0].Web().Source.Src != "about:blank" || refused != nil {
			t.Errorf("source %+v sent again: %+v, refused %q, want blank and not reported again", src, out.Items[0].Web().Source, refused)
		}
		if out, _ := filter(other, load(src), other); len(out.Items) != 2 || !slices.Equal(refused, []string{want}) {
			t.Errorf("load %+v: items %+v, refused %q", src, out.Items, refused)
		}
	}
	// Hosts narrowed while a page is shown hold the next load.
	filter(view("ok.example evil.example", evil))
	if refused != nil {
		t.Errorf("the wider hosts refused %q", refused)
	}
	if out, _ := filter(view("ok.example", evil), load(evil)); len(out.Items) != 1 || out.Items[0].Web().Source.Src != "about:blank" || !slices.Equal(refused, []string{evil.Src, evil.Src}) {
		t.Errorf("narrowed hosts: items %+v, refused %q", out.Items, refused)
	}
	// Without a restriction everything loads.
	for _, src := range []driver.WebSource{evil, badBase, {Src: "file:///x.html"}, {Src: "asset:x.html"}, {Src: "about:blank"}} {
		if _, same := filter(view("", src), load(src)); !same || refused != nil {
			t.Errorf("unrestricted %+v: batch copied, refused %q", src, refused)
		}
	}
	if filter(driver.MountItem{Kind: driver.ItemDelete, ID: 4}); len(webs) != 0 {
		t.Error("a deleted view's config stays")
	}
}
