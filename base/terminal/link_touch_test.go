package terminal

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// touchLinks shows a terminal on a phone over a scrollback, with a URL in row 8 that wraps over the next, a program's hyperlink in row 11 and plain text in row 13, all clear of the status bar, a tap on which scrolls to the top.
type touchLinks struct {
	*nsgotest.App
	v    *view
	conn *recordingConn
	seen []Link
}

const (
	wrappedURL = "http://localhost:8080/a/rather/long/path/that/wraps/over/the/edge/of/a/phone"
	hyperlink  = "https://osc8.example/docs"
)

func startTouchLinks(t *testing.T, env core.Environment, view View, handles bool) *touchLinks {
	t.Helper()
	x := &touchLinks{conn: newRecordingConn()}
	term, ref := newTerminal(t, Options{Conn: x.conn}), &Ref{}
	view.Terminal, view.Ref, view.TestID = term, ref, "term"
	view.Style = core.Style{Width: core.Pct(100), Height: core.Pct(100)}
	if view.OnOpenLink == nil && handles {
		view.OnOpenLink = func(l Link) bool { x.seen = append(x.seen, l); return true }
	}
	x.App = nsgotest.Start(t, func(*core.Scope) core.Node { return view }, nsgotest.Size(390, 700), nsgotest.Environment(env))
	x.WaitUntil(5*time.Second, func() bool { return ref.v != nil && ref.v.cols > 20 && ref.v.cols < len(wrappedURL) })
	x.v = ref.v
	term.Feed([]byte(strings.Repeat("scrollback\r\n", 100) + "\x1b[2J\x1b[9;1H" + wrappedURL +
		"\x1b[12;1H\x1b]8;;" + hyperlink + "\x1b\\the docs\x1b]8;;\x1b\\\x1b[14;1Hplain text"))
	x.Settle()
	return x
}

func (x *touchLinks) finger(col, row int) *nsgotest.Finger {
	return x.Touch("id:term-screen", linkPoint(x.v, col, row))
}

func (x *touchLinks) opened(t *testing.T, what string, want ...string) {
	t.Helper()
	x.Settle()
	if !slices.Equal(x.OpenedURLs, want) {
		t.Fatalf("%s: opened %q, want %q", what, x.OpenedURLs, want)
	}
}

// A tap opens the link under it, as no key can be held, without focusing the view, whose keyboard would come up; anywhere else it focuses and selects as ever.
func TestTapOpensLinks(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		x := startTouchLinks(t, phone, View{ReadOnly: readOnly}, false)
		x.finger(3, 8).Lift()
		x.opened(t, "a URL", wrappedURL)
		x.finger(2, 9).Lift()
		x.opened(t, "a URL's second row", wrappedURL, wrappedURL)
		x.finger(2, 11).Lift()
		x.opened(t, "a hyperlink", wrappedURL, wrappedURL, hyperlink)
		if x.v.focused.GetUntracked() {
			t.Error("a tap on a link focused the terminal")
		}
		x.finger(2, 13).Lift()
		x.opened(t, "plain text", wrappedURL, wrappedURL, hyperlink)
		if got := x.v.focused.GetUntracked(); got == readOnly {
			t.Errorf("ReadOnly %v: focused %v after a tap beside the links", readOnly, got)
		}
	}
}

// The press a phone reports itself, whose touch may end before it begins, opens a link too.
func TestPressOpensLinksOnPhones(t *testing.T) {
	switch nsgotest.Target() {
	case "", "ios_simulator", "android":
	default:
		t.Skip("requires a phone's touches")
	}
	// The app takes the links, or the system would open a browser over it.
	x := startTouchLinks(t, phone, View{ReadOnly: true}, true)
	for _, c := range []struct{ col, row int }{{2, 9}, {2, 13}, {2, 11}} {
		x.PressAt("id:term-screen", linkPoint(x.v, c.col, c.row))
		x.Settle()
	}
	if want := []Link{{URL: wrappedURL}, {URL: hyperlink}}; !slices.Equal(x.seen, want) {
		t.Errorf("OnOpenLink had %+v, want %+v", x.seen, want)
	}
}

func TestTapAsksOnOpenLinkFirst(t *testing.T) {
	x := startTouchLinks(t, phone, View{ReadOnly: true}, true)
	x.finger(3, 8).Lift()
	x.finger(2, 11).Lift()
	x.opened(t, "links the app handles")
	if want := []Link{{URL: wrappedURL}, {URL: hyperlink}}; !slices.Equal(x.seen, want) {
		t.Errorf("OnOpenLink had %+v, want %+v", x.seen, want)
	}
}

// Only a tap opens a link: not a finger that scrolls, is held, slides off, is joined by another or is taken away.
func TestOnlyATapOpensALink(t *testing.T) {
	x := startTouchLinks(t, phone, View{}, false)
	at := linkPoint(x.v, 3, 8)

	f := x.finger(3, 8)
	f.LiftAt(linkPoint(x.v, 3, 13))
	x.opened(t, "a finger lifted off the link")

	x.finger(3, 8).Cancel()
	x.opened(t, "a cancelled touch")

	f = x.finger(3, 8)
	second := x.finger(3, 11)
	second.Lift()
	f.Lift()
	x.opened(t, "two fingers")

	f = x.finger(2, 11)
	f.Hold(300 * time.Millisecond)
	f.Lift()
	x.opened(t, "a long press")
	if !x.v.selected.GetUntracked() {
		t.Error("a long press on a link selected no word")
	}
	if !x.v.focused.GetUntracked() {
		t.Error("a long press on a link left the terminal unfocused")
	}

	f = x.finger(3, 8)
	for i := range 6 {
		f.Move(core.Point{X: at.X, Y: at.Y + core.Points(20*(i+1))})
	}
	f.Lift()
	x.opened(t, "a scroll")
}

// A program that takes the mouse hears a tap beside its links, and none on one.
func TestTapOnALinkIsNotReported(t *testing.T) {
	x := startTouchLinks(t, phone, View{}, false)
	x.v.t.Feed([]byte("\x1b[?1000h\x1b[?1006h"))
	x.Settle()
	x.conn.take()
	tap := func(col, row int) {
		at := linkPoint(x.v, col, row)
		f := x.Touch("id:term-screen", at)
		x.Post(func() {
			x.v.mouseDown(core.MouseButtonEvent{Position: at, Button: core.MouseButtonLeft, Clicks: 1, Pointer: core.PointerTouch})
			x.v.mouseUp(core.MouseButtonEvent{Position: at, Button: core.MouseButtonLeft, Clicks: 1, Pointer: core.PointerTouch})
		})
		f.Lift()
		x.Settle()
	}
	tap(2, 11)
	x.opened(t, "a hyperlink", hyperlink)
	tap(2, 13)
	var got string
	x.WaitUntil(2*time.Second, func() bool { got += x.conn.take(); return strings.Contains(got, "m") })
	if want := "\x1b[<0;3;14M\x1b[<0;3;14m"; got != want {
		t.Errorf("the program heard %q, want %q", got, want)
	}
}

// The mouse still needs the key on desktops, where a finger on a touch screen has none, and no tap opens a path found in the text, which a listing is full of.
func TestTapOnDesktops(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("a target's environment is its own")
	}
	desktop := core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}
	x := startTouchLinks(t, desktop, View{}, false)
	x.PressAt("id:term-screen", linkPoint(x.v, 3, 8))
	x.opened(t, "a plain click")
	if !x.v.focused.GetUntracked() {
		t.Error("a click on a link left the terminal unfocused")
	}
	x.finger(3, 8).Lift()
	x.opened(t, "a finger", wrappedURL)

	if runtime.GOOS == "js" {
		return // no local files
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file.go"), []byte("package p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	x = startTouchLinks(t, desktop, View{}, true)
	x.v.t.Feed([]byte("\x1b]7;" + directoryURL(dir) + "\x07\x1b[2J\x1b[Hfile.go\r\n\x1b]8;;" + directoryURL(filepath.Join(dir, "file.go")) + "\x1b\\named\x1b]8;;\x1b\\"))
	x.Settle()
	x.finger(2, 0).Lift()
	x.finger(2, 1).Lift()
	x.Settle()
	if len(x.seen) != 1 || filepath.Base(x.seen[0].Path) != "file.go" {
		t.Errorf("taps on a listed file and a program's hyperlink to it opened %+v, want the hyperlink alone", x.seen)
	}
}
