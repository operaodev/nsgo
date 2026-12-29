package ios

import (
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestIOSKeyName(t *testing.T) {
	if got := iosKeyName(43, "\t"); got != "tab" {
		t.Fatalf("HID 43 = %q, want tab", got)
	}
	if got := iosKeyName(0, "\t"); got != "tab" {
		t.Fatalf("literal \\t = %q, want tab", got)
	}
	for n := 1; n <= 12; n++ {
		want := "f" + strconv.Itoa(n)
		if got := iosKeyName(57+n, ""); got != want {
			t.Fatalf("HID %d = %q, want %q", 57+n, got, want)
		}
		if got := iosKeyName(0, "UIKeyInputF"+strconv.Itoa(n)); got != want {
			t.Fatalf("UIKeyInputF%d = %q, want %q", n, got, want)
		}
	}
	for n := 13; n <= 24; n++ {
		want := "f" + strconv.Itoa(n)
		if got := iosKeyName(104+(n-13), ""); got != want {
			t.Fatalf("HID %d = %q, want %q", 104+(n-13), got, want)
		}
		if got := iosKeyName(0, string(rune(0xF704+n-1))); got != want {
			t.Fatalf("private-use F%d = %q, want %q", n, got, want)
		}
	}
	for code, want := range map[int]string{
		224: "ctrl", 228: "ctrl", 225: "shift", 229: "shift",
		226: "alt", 230: "alt", 227: "meta", 231: "meta",
		73: "insert", 70: "printscreen",
	} {
		if got := iosKeyName(code, ""); got != want {
			t.Fatalf("HID %d = %q, want %q", code, got, want)
		}
	}
	if got := iosKeyName(4, "A"); got != "a" {
		t.Fatalf("letter A = %q, want a", got)
	}
}

func TestIOSAncestorHearsKeys(t *testing.T) {
	type node struct {
		parent *node
		events driver.EventMask
		alive  bool
	}
	step := func(n *node) (*node, driver.EventMask, bool) {
		if n.parent == nil {
			return nil, 0, false
		}
		return n.parent, n.parent.events, n.parent.alive
	}

	root := &node{alive: true}
	pressOnly := &node{parent: root, events: 1 << driver.EventPress, alive: true}
	field := &node{parent: pressOnly, events: 1 << driver.EventKeyDown, alive: true}
	// The field's own mask does not make it pass to itself; only ancestors count.
	if iosAncestorHearsKeys(field, nil, step) {
		t.Fatal("reported key ancestor when no ancestor had EventKeyDown")
	}

	root.events = 1 << driver.EventKeyDown
	if !iosAncestorHearsKeys(field, nil, step) {
		t.Fatal("missed outer ancestor with EventKeyDown")
	}

	root.alive = false
	if iosAncestorHearsKeys(field, nil, step) {
		t.Fatal("counted unmounted ancestor with EventKeyDown")
	}

	// Guard against accidental parent cycles.
	a := &node{alive: true}
	b := &node{parent: a, alive: true}
	a.parent = b
	if iosAncestorHearsKeys(a, nil, step) {
		t.Fatal("cycle without EventKeyDown reported true")
	}
}

func TestIOSFieldPassesKey(t *testing.T) {
	none := driver.Modifiers{}
	shift := driver.Modifiers{Shift: true}
	ctrl := driver.Modifiers{Control: true}
	alt := driver.Modifiers{Alt: true}
	cmd := driver.Modifiers{Platform: true}

	cases := []struct {
		name      string
		key       string
		mods      driver.Modifiers
		multiline bool
		marked    bool
		ancestor  bool
		want      bool
	}{
		{"single-line tab", "tab", none, false, false, true, true},
		{"single-line shift+tab", "tab", shift, false, false, true, true},
		{"single-line ctrl+tab", "tab", ctrl, false, false, true, false},
		{"single-line alt+tab", "tab", alt, false, false, true, false},
		{"single-line cmd+tab", "tab", cmd, false, false, true, false},
		{"multiline tab", "tab", none, true, false, true, false},
		{"multiline shift+tab", "tab", shift, true, false, true, false},
		{"single-line f1", "f1", none, false, false, true, true},
		{"multiline shift+f6", "f6", shift, true, false, true, true},
		{"single-line ctrl+f13", "f13", ctrl, false, false, true, true},
		{"multiline cmd+f24", "f24", cmd, true, false, true, true},
		{"f25 rejected", "f25", none, false, false, true, false},
		{"typing rejected", "a", none, false, false, true, false},
		{"enter rejected", "enter", none, false, false, true, false},
		{"escape rejected", "escape", none, false, false, true, false},
		{"marked text blocks tab", "tab", none, false, true, true, false},
		{"marked text blocks f5", "f5", none, false, true, true, false},
		{"no ancestor blocks tab", "tab", none, false, false, false, false},
		{"no ancestor blocks f5", "f5", none, false, false, false, false},
	}
	for _, tc := range cases {
		if got := iosFieldPassesKey(tc.key, tc.mods, tc.multiline, tc.marked, tc.ancestor); got != tc.want {
			t.Errorf("%s: iosFieldPassesKey(%q, %+v, multiline=%v, marked=%v, ancestor=%v) = %v, want %v",
				tc.name, tc.key, tc.mods, tc.multiline, tc.marked, tc.ancestor, got, tc.want)
		}
	}
}
