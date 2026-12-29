//go:build darwin && !ios

package macos

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

func TestDockShortcutsAndCoexistence(t *testing.T) {
	onMain(func() {
		loadAppKit()
		s := &surface{}
		defer func() {
			stopDockShortcuts()
			dockShortcutHook = nil
			delete(menuTargets, s.menuTarget)
		}()

		startDockShortcuts([]driver.AppShortcut{
			{ID: "new", Title: "New Note", Subtitle: "Start blank", Icon: "square.and.pencil", Link: "notes://new"},
			{ID: "search", Title: "Search", Icon: "magnifyingglass", Link: "notes://search"},
		})

		cx := core.NewRoot(core.RootOptions{})
		defer cx.Dispose()
		if !cx.Env().CanSetShortcuts() {
			t.Fatal("Env.CanSetShortcuts() = false on macOS after startDockShortcuts")
		}

		// NSMenu's performActionForItemAtIndex: goes through a launched NSApp, which TestDockShortcutsDeliverLinksThroughRun has; here the item's own action is sent to its target.
		choose := func(m objc.ID, i int) {
			it := m.Send(selItemAtIndex, i)
			it.Send(sel("target")).Send(objc.Send[objc.SEL](it, sel("action")), it)
		}

		titlesOf := func(m objc.ID) []string {
			if m == 0 {
				return nil
			}
			var out []string
			for i := range objc.Send[int](m, sel("numberOfItems")) {
				out = append(out, apple.GoString(m.Send(selItemAtIndex, i).Send(sel("title"))))
			}
			return out
		}

		// Static shortcuts populate the Dock menu immediately.
		m := currentDockMenu()
		if got, want := titlesOf(m), []string{"New Note", "Search"}; !slices.Equal(got, want) {
			t.Fatalf("initial static Dock shortcuts = %q, want %q", got, want)
		}
		first := m.Send(selItemAtIndex, 0)
		if first.Send(sel("image")) == 0 {
			t.Error("SF Symbol square.and.pencil produced no NSMenuItem image")
		}
		if objc.Send[bool](first, sel("respondsToSelector:"), sel("subtitle")) {
			if got := apple.GoString(first.Send(sel("subtitle"))); got != "Start blank" {
				t.Errorf("subtitle = %q, want Start blank", got)
			}
		}

		// Clicking a shortcut delivers its Link.
		var clicked []string
		dockShortcutHook = func(link string) { clicked = append(clicked, link) }
		choose(m, 0)
		if !slices.Equal(clicked, []string{"notes://new"}) {
			t.Fatalf("clicked = %q, want [notes://new]", clicked)
		}

		// Dynamic shortcuts update in-place matching IDs and append new ones.
		if err := core.SetShortcuts(
			core.Shortcut{ID: "recent", Title: "Recent Project", Link: "notes://recent"},
			core.Shortcut{ID: "new", Title: "New Draft", Link: "notes://draft"},
		); err != nil {
			t.Fatalf("core.SetShortcuts: %v", err)
		}
		m = currentDockMenu()
		if got, want := titlesOf(m), []string{"New Draft", "Search", "Recent Project"}; !slices.Equal(got, want) {
			t.Fatalf("merged Dock shortcuts = %q, want %q", got, want)
		}

		// Coexist with SetDockMenu entries, separated by a separator item.
		s.setDockMenu([]driver.MenuEntry{
			{Label: "New Window", ID: 42},
		})
		m = currentDockMenu()
		if got, want := titlesOf(m), []string{"New Window", "", "New Draft", "Search", "Recent Project"}; !slices.Equal(got, want) {
			t.Fatalf("Dock menu with SetDockMenu + shortcuts = %q, want %q", got, want)
		}
		if it := m.Send(selItemAtIndex, 0); objc.Send[objc.SEL](it, sel("action")) != selDockMenuChosen || objc.Send[int](it, sel("tag")) != 42 {
			t.Error("SetDockMenu item lost its action or tag")
		}
		choose(m, 4)
		if !slices.Equal(clicked, []string{"notes://new", "notes://recent"}) {
			t.Fatalf("clicked after SetDockMenu = %q", clicked)
		}

		// Closing or clearing SetDockMenu leaves static + dynamic shortcuts intact.
		s.clearSurfaceDockMenu()
		m = currentDockMenu()
		if got, want := titlesOf(m), []string{"New Draft", "Search", "Recent Project"}; !slices.Equal(got, want) {
			t.Fatalf("after clearSurfaceDockMenu = %q, want %q", got, want)
		}

		// Clearing dynamic shortcuts restores static shortcuts alone.
		if err := core.SetShortcuts(); err != nil {
			t.Fatalf("core.SetShortcuts() clear: %v", err)
		}
		m = currentDockMenu()
		if got, want := titlesOf(m), []string{"New Note", "Search"}; !slices.Equal(got, want) {
			t.Fatalf("after clearing dynamic shortcuts = %q, want %q", got, want)
		}
		choose(m, 0)
		if !slices.Equal(clicked, []string{"notes://new", "notes://recent", "notes://new"}) {
			t.Fatalf("clicked static after clear = %q", clicked)
		}
	})
}

func TestDockShortcutsDeliverLinksThroughRun(t *testing.T) {
	// Run registers its app delegate class once a process.
	if os.Getenv("NSGO_DOCK_SHORTCUTS_TEST") != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), "NSGO_DOCK_SHORTCUTS_TEST=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	var (
		canSet   bool
		setErr   error
		gotLinks []string
	)
	onMain(func() {
		Run(core.AppRoot(func(cx *core.Scope) {
			canSet = cx.Env().CanSetShortcuts()
			setErr = core.SetShortcuts(
				core.Shortcut{ID: "dyn", Title: "Dynamic Note", Icon: "bolt", Link: "notes://dynamic"},
			)
			cx.OnOpenLinks(func(links []string) {
				gotLinks = append(gotLinks, links...)
				if len(gotLinks) >= 3 {
					cx.Quit()
				}
			})
			apple.OnMain(func() {
				app := nsApp()
				menu := app.Send(sel("delegate")).Send(sel("applicationDockMenu:"), app)
				if menu == 0 || objc.Send[int](menu, sel("numberOfItems")) != 2 {
					cx.Post(cx.Quit)
					return
				}
				menu.Send(sel("performActionForItemAtIndex:"), 0)
				menu.Send(sel("performActionForItemAtIndex:"), 1)
			})
		}), Options{
			Title:              "Dock shortcuts run",
			HideDock:           true,
			SkipSingleInstance: true,
			Shortcuts: []driver.AppShortcut{
				{ID: "static", Title: "Static Note", Subtitle: "From nsgo.yaml", Icon: "doc", Link: "notes://static"},
			},
			ShortcutLinks: []string{"notes://cli-flag"},
		})
	})
	if !canSet {
		t.Fatal("Env.CanSetShortcuts() = false inside macos.Run")
	}
	if setErr != nil {
		t.Fatalf("core.SetShortcuts inside macos.Run: %v", setErr)
	}
	if want := []string{"notes://cli-flag", "notes://static", "notes://dynamic"}; !slices.Equal(gotLinks, want) {
		t.Fatalf("OnOpenLinks received %q, want %q", gotLinks, want)
	}
}
