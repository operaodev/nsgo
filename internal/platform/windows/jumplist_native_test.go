//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// jumpListHas reports whether a Jump List Windows stored for the user has a
// task with text, in the UTF-16 its links are saved in.
func jumpListHas(t *testing.T, text string) bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Recent\CustomDestinations\*.customDestinations-ms`))
	if err != nil {
		t.Fatal(err)
	}
	var want []byte
	for _, u := range utf16.Encode([]rune(text)) {
		want = binary.LittleEndian.AppendUint16(want, u)
	}
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil && bytes.Contains(data, want) {
			return true
		}
	}
	return false
}

// An app without static shortcuts clears the Jump List an earlier run of it
// left, and clearing one that is not there is no error.
func TestSetShortcutsClearsAnEarlierRunsJumpList(t *testing.T) {
	appID := fmt.Sprintf("dev.nsgo.test.jumplist.clear.%d", time.Now().UnixNano())
	link := "notes://" + appID
	stop := startJumpListShortcuts(appID, nil, false)
	if err := core.SetShortcuts(core.Shortcut{ID: "a", Title: "A", Link: link}); err != nil {
		stop()
		t.Fatalf("core.SetShortcuts: %v", err)
	}
	stop()
	if !jumpListHas(t, link) {
		t.Fatal("the Jump List did not outlive the run")
	}

	stop = startJumpListShortcuts(appID, nil, false)
	defer stop()
	for range 2 {
		if err := core.SetShortcuts(); err != nil {
			t.Fatalf("core.SetShortcuts() clear: %v", err)
		}
		if jumpListHas(t, link) {
			t.Fatal("clearing left the earlier run's Jump List")
		}
	}
}

func TestJumpListShortcutsCOMAndLinkForwarding(t *testing.T) {
	appID := fmt.Sprintf("dev.nsgo.test.jumplist.%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if hr := callOleInitialize(); !failed(hr) {
			defer callOleUninitialize()
		}
		deleteJumpList(appID)
		unregisterToast(appID)
	})

	link := "notes://" + appID

	var (
		mu      sync.Mutex
		opened  []string
		canSet  bool
		appCx   *core.Scope
		dockHit int
	)

	hwnd := startAppWith(t, func(cx *core.Scope) core.Node {
		appCx = cx
		canSet = cx.Env().CanSetShortcuts()
		cx.OnOpenLinks(func(links []string) {
			mu.Lock()
			opened = append(opened, links...)
			mu.Unlock()
		})
		cx.SetDockMenu([]core.MenuItem{
			{Label: "New Window", OnSelect: func() {
				mu.Lock()
				dockHit++
				mu.Unlock()
			}},
		})
		return core.View{}
	}, Options{
		Title: "nsgo-jumplist-shortcuts",
		ID:    appID,
		Width: 240, Height: 160,
		SkipSingleInstance: true,
		Shortcuts: []driver.AppShortcut{
			{ID: "new", Title: "New Note", Subtitle: "Blank document", Link: "notes://new"},
		},
		ShortcutLinks: []string{"notes://cold-launch"},
	})

	if !canSet {
		t.Fatal("Env.CanSetShortcuts() = false on Windows with ICustomDestinationList")
	}

	waitLinks := func(want []string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			mu.Lock()
			got := slices.Clone(opened)
			mu.Unlock()
			if slices.Equal(got, want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("opened links = %q, want %q", got, want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	// Cold-launch --nsgo-shortcut=<link> reaches OnOpenLinks.
	waitLinks([]string{"notes://cold-launch"})

	// Dynamic core.SetShortcuts commits to ICustomDestinationList alongside SetDockMenu.
	setErr := make(chan error, 1)
	appCx.Post(func() {
		setErr <- core.SetShortcuts(
			core.Shortcut{ID: "recent", Title: "Recent Note", Subtitle: "Project plan", Link: link},
		)
	})
	if err := <-setErr; err != nil {
		t.Fatalf("core.SetShortcuts: %v", err)
	}
	if !jumpListHas(t, shortcutTaskArgument+link) {
		t.Fatal("the stored Jump List lacks the dynamic shortcut")
	}

	// Simulate warm Jump List shortcut activation arriving through single-instance handoff.
	onMain(t, hwnd, func(w *window) {
		w.launched(launch{Links: []string{link}})
		w.launched(launch{Task: "New Window"})
	})
	waitLinks([]string{"notes://cold-launch", link})

	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		hits := dockHit
		mu.Unlock()
		if hits == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("SetDockMenu task hits = %d, want 1", hits)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Clearing dynamic shortcuts succeeds and preserves static Jump List tasks.
	appCx.Post(func() {
		setErr <- core.SetShortcuts()
	})
	if err := <-setErr; err != nil {
		t.Fatalf("core.SetShortcuts() clear: %v", err)
	}
	if jumpListHas(t, link) {
		t.Fatal("the stored Jump List kept the cleared shortcut")
	}
}
