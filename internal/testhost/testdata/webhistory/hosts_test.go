package webhistory_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// hostsAccess allows the hosts it holds now, which a test narrows.
type hostsAccess struct{ hosts atomic.Pointer[[]string] }

func (a *hostsAccess) set(hosts ...string)            { a.hosts.Store(&hosts) }
func (a *hostsAccess) Allows(core.AccessRequest) bool { return true }
func (a *hostsAccess) WebHosts() []string             { return *a.hosts.Load() }
func (a *hostsAccess) WebSchemes() []string           { return nil }

// hostsServer serves one server under two hosts, 127.0.0.1 (inside) and localhost (outside), each page's body its path, and counts the requests that named the second.
func hostsServer(t *testing.T) (inside, outside string, reached *atomic.Int32) {
	t.Helper()
	if nsgotest.Target() != "android" {
		t.Skip("checks how Android holds the loads its WebView asks no one about")
	}
	reached = new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Host, "localhost") {
			reached.Add(1)
		}
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "<!doctype html><link rel=icon href=data:,><body>%s</body>", strings.TrimPrefix(r.URL.Path, "/"))
	}))
	t.Cleanup(server.Close)
	return server.URL, strings.Replace(server.URL, "127.0.0.1", "localhost", 1), reached
}

// TestBackendHoldsLoadsToHosts swaps the sources core checked for ones outside the view's hosts on their way to the backend, which refuses them itself (#5116).
func TestBackendHoldsLoadsToHosts(t *testing.T) {
	inside, outside, reached := hostsServer(t)
	access := new(hostsAccess)
	access.set("127.0.0.1")
	var (
		mu     sync.Mutex
		swap   *driver.WebSource
		scope  *core.Scope
		source *core.Signal[core.WebSource]
		ref    core.Ref
	)
	loads, errs, ready := make(chan string, 16), make(chan error, 16), make(chan struct{})
	_, err := testhost.Current().Open(func(cx *core.Scope) core.Node {
		cx.ProvideAccess(access)
		scope, source = cx, core.NewSignal(cx, core.WebSrc(inside+"/first"))
		close(ready)
		return core.WebView{Ref: &ref, SourceFunc: source.Get, Style: core.Style{Width: core.Pt(260), Height: core.Pt(180)},
			OnLoad: func(nav core.WebNavigation) { loads <- nav.URL }, OnError: func(err error) { errs <- err }}
	}, testhost.Options{Observe: func(_ uint32, b *driver.MountBatch) {
		mu.Lock()
		defer mu.Unlock()
		for i := range b.Items {
			it := &b.Items[i]
			switch {
			case swap == nil:
			case it.Kind == driver.ItemWeb:
				c := *it.Web()
				c.Source = *swap
				it.Payload = &c
			case it.Kind == driver.ItemWebCommand && it.WebCommand == driver.WebLoad:
				it.Payload = swap
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	<-ready
	loaded := func(want string) {
		t.Helper()
		select {
		case got := <-loads:
			if got != want {
				t.Fatalf("loaded %s, want %s", got, want)
			}
		case err := <-errs:
			t.Fatalf("loading %s: %v", want, err)
		case <-time.After(15 * time.Second):
			t.Fatalf("%s did not load", want)
		}
	}
	loaded(inside + "/first")

	html := driver.WebSource{HTML: "<!doctype html><body>based</body>", BaseURL: outside + "/based"}
	for i, c := range []struct {
		name string
		src  driver.WebSource
		load bool
	}{
		{"Load of a URL", driver.WebSource{Src: outside + "/load"}, true},
		{"Load with a base URL", html, true},
		{"source", driver.WebSource{Src: outside + "/source"}, false},
		{"source's base URL", html, false},
	} {
		mu.Lock()
		swap = &c.src
		mu.Unlock()
		next := core.WebSrc(fmt.Sprintf("%s/checked%d", inside, i))
		scope.Post(func() {
			if c.load {
				ref.Load(next)
			} else {
				source.Set(next)
			}
		})
		want := c.src.Src + c.src.BaseURL
		select {
		case err := <-errs:
			var web *core.WebError
			if !errors.As(err, &web) || web.URL != want || web.Message != driver.RefusedNavigation(want) {
				t.Errorf("%s: OnError heard %v, want the refusal of %s", c.name, err, want)
			}
		case url := <-loads:
			t.Fatalf("%s: loaded %s, outside the view's hosts", c.name, url)
		case <-time.After(15 * time.Second):
			t.Fatalf("%s: neither loaded nor refused", c.name)
		}
		if !c.load {
			// What a refused source leaves shown.
			select {
			case url := <-loads:
				if url != "about:blank" {
					t.Fatalf("%s: loaded %s, want about:blank", c.name, url)
				}
			case <-time.After(5 * time.Second):
				// The view was blank already.
			}
		}
		mu.Lock()
		swap = nil
		mu.Unlock()
	}
	scope.Post(func() { ref.Load(core.WebSrc(inside + "/last")) })
	loaded(inside + "/last")
	if n := reached.Load(); n != 0 {
		t.Errorf("%d requests reached the host left out", n)
	}
}

// narrowedPage shows a page of the outside host, reached from the source's by the page itself, and then narrows the view's hosts to the source's.
func narrowedPage(t *testing.T) (app *nsgotest.App, page *historyPage, outside string, reached *atomic.Int32) {
	t.Helper()
	inside, outside, reached := hostsServer(t)
	access := new(hostsAccess)
	access.set("127.0.0.1", "localhost")
	var muted *core.Signal[bool]
	page = &historyPage{messages: map[string]bool{}}
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page.scope = cx
		muted = core.NewSignal(cx, false)
		cx.ProvideAccess(access)
		return core.WebView{
			Ref: &page.ref, Source: core.WebSrc(inside + "/owned"), TestID: "history", MutedFunc: muted.Get,
			Style: core.Style{Width: core.Pt(260), Height: core.Pt(180)},
			OnLoad: func(nav core.WebNavigation) {
				page.mu.Lock()
				defer page.mu.Unlock()
				page.loads = append(page.loads, nav)
			},
			OnError: func(err error) {
				page.mu.Lock()
				defer page.mu.Unlock()
				page.errors = append(page.errors, err)
			},
		}
	}, nsgotest.Size(280, 200))
	page.load(t, app, 1, "owned")
	// Chromium skips history entries made without a user's touch.
	app.Drag("history")
	page.evaluate(t, app, fmt.Sprintf("location.href=%q", outside+"/next"))
	page.load(t, app, 2, "next")
	if n := reached.Load(); n != 1 {
		t.Fatalf("the outside page took %d requests, want 1", n)
	}
	access.set("127.0.0.1")
	// The config goes to the view again, with the hosts of now.
	page.scope.Post(func() { muted.Set(true) })
	app.Settle()
	page.body(t, app, "next")
	return app, page, outside, reached
}

// TestNarrowedHostsHoldReloadAndHistory reloads a page, and goes forward to it, once its hosts narrowed.
func TestNarrowedHostsHoldReloadAndHistory(t *testing.T) {
	app, page, outside, reached := narrowedPage(t)
	page.scope.Post(page.ref.Reload)
	page.refused(t, app, outside+"/next")
	page.body(t, app, "next")
	page.mu.Lock()
	page.errors = nil
	page.mu.Unlock()
	page.scope.Post(page.ref.GoBack)
	page.load(t, app, 3, "owned")
	page.scope.Post(page.ref.GoForward)
	page.refused(t, app, outside+"/next")
	page.body(t, app, "owned")
	if n := reached.Load(); n != 1 {
		t.Errorf("the outside host took %d requests, want the first page's alone", n)
	}
}

// TestNarrowedHostsHoldRecovery ends the renderer process of a page whose hosts narrowed, which then does not load again.
func TestNarrowedHostsHoldRecovery(t *testing.T) {
	app, page, outside, reached := narrowedPage(t)
	app.EndWebProcess("id:history")
	app.WaitUntil(15*time.Second, func() bool {
		page.mu.Lock()
		defer page.mu.Unlock()
		return len(page.errors) >= 2 || len(page.loads) > 2
	})
	page.mu.Lock()
	errs, loads := page.errors, len(page.loads)
	page.errors = nil
	page.mu.Unlock()
	if loads != 2 || len(errs) != 2 || !errors.Is(errs[0], core.ErrWebProcessGone) || errs[1].Error() != driver.RefusedNavigation(outside+"/next") {
		t.Fatalf("after its process ended the view loaded %d pages and reported %v", loads-2, errs)
	}
	if n := reached.Load(); n != 1 {
		t.Errorf("the outside host took %d requests, want the first page's alone", n)
	}
	page.scope.Post(func() { page.ref.Load(core.WebHTML("<!doctype html><body>back</body>", "")) })
	page.load(t, app, 3, "back")
}
