package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	proj "github.com/nsgo-dev/nsgo/project"
)

// TestLinuxDesktopActionsGIONative launches a generated [Desktop Action <id>]
// entry through GLib's Gio.DesktopAppInfo and verifies the shortcut Link
// argument (including percent-encoded URLs) arrives intact.
func TestLinuxDesktopActionsGIONative(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs python3 with PyGObject (Gio)")
	}
	if err := exec.CommandContext(t.Context(), py, "-c", "import gi; gi.require_version('Gio', '2.0'); from gi.repository import Gio").Run(); err != nil {
		t.Skipf("PyGObject Gio unavailable: %v", err)
	}

	dir := t.TempDir()
	exePath := filepath.Join(dir, "NotesApp")
	outPath := filepath.Join(dir, "launched-args.txt")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$NSGO_SHORTCUT_OUT\"\n"
	if err := os.WriteFile(exePath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	p := &project{
		Dir:     dir,
		Name:    "NotesApp",
		ID:      "dev.nsgo.shortcutsgio",
		Version: "1.0.0",
		Shortcuts: []proj.Shortcut{
			{ID: "shortcut_1", Title: "New Note", Icon: "document-new", Link: "notes://new?title=hello%20world&mode=blank"},
			{ID: "notes.search", Title: "Search Notes", Link: "notes://search"},
		},
	}
	desktopBytes, err := p.linuxDesktopEntry(exePath, nil)
	if err != nil {
		t.Fatalf("linuxDesktopEntry: %v", err)
	}
	desktopPath := filepath.Join(dir, p.ID+".desktop")
	if err := os.WriteFile(desktopPath, desktopBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	driverScript := `
import sys, gi
gi.require_version("Gio", "2.0")
from gi.repository import Gio
info = Gio.DesktopAppInfo.new_from_filename(sys.argv[1])
assert info is not None, "failed to load DesktopAppInfo"
actions = list(info.list_actions())
assert actions == ["shortcut-1", "notes-search"], f"unexpected actions: {actions}"
assert info.get_action_name("shortcut-1") == "New Note"
assert info.get_action_name("notes-search") == "Search Notes"
info.launch_action("shortcut-1", None)
`
	cmd := exec.CommandContext(t.Context(), py, "-c", driverScript, desktopPath)
	cmd.Env = append(os.Environ(), "NSGO_SHORTCUT_OUT="+outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Gio.DesktopAppInfo launch_action: %v\n%s\n%s", err, out, desktopBytes)
	}

	want := "--nsgo-shortcut=notes://new?title=hello%20world&mode=blank\n"
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, _ := os.ReadFile(outPath)
		if string(got) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("launched args = %q, want %q (desktop:\n%s)", strings.TrimSpace(string(got)), strings.TrimSpace(want), desktopBytes)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
