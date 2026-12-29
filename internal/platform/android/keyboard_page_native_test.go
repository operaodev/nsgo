//go:build android && nsgotest

package android

import (
	"math"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// keyboardPages is a stack whose pages 1 and 2 each focus a field as they come, and whose page 3 has none.
type keyboardPages struct {
	show   func(pages ...int)
	height func() float32
	second atomic.Bool // page 2's field has the focus
}

// openKeyboardPages shows page 1 and waits until its field's software keyboard is up.
func openKeyboardPages(t *testing.T, animation core.ScreenAnimation) *keyboardPages {
	t.Helper()
	p := &keyboardPages{}
	var pages *core.Signal[[]int]
	var covered atomic.Uint32
	s, err := testhost.Current().Open(func(cx *core.Scope) core.Node {
		pages = core.NewSignalFunc(cx, []int{1}, slices.Equal[[]int])
		cx.Effect(func() { covered.Store(math.Float32bits(float32(cx.Env().KeyboardHeight()))) })
		return core.Stack{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.Each(pages.Get, func(n int) int { return n }, func(_ *core.Scope, page func() int, _ func() int) core.Node {
				n := page()
				var children []core.Node
				if n != 3 {
					children = []core.Node{core.Input{AutoFocus: true, OnFocus: func() { p.second.Store(n == 2) },
						Style: core.Style{Width: core.Pt(240), Height: core.Pt(48)}}}
				}
				return core.Screen{HeaderHidden: true, Animation: animation, Children: children}
			}),
		}}
	}, testhost.Options{})
	if err != nil {
		t.Fatal(err)
	}
	p.show = func(to ...int) { pages.Set(to); s.(*testSurface).Sync() }
	p.height = func() float32 { return math.Float32frombits(covered.Load()) }
	if !waitKeyboard(func() bool { return p.height() > 0 }) {
		t.Skip("the device shows no software keyboard")
	}
	return p
}

// checkPageHidesKeyboard turns from a page with a focused field to pages, whose top one has none.
func checkPageHidesKeyboard(t *testing.T, animation core.ScreenAnimation, pages ...int) {
	p := openKeyboardPages(t, animation)
	p.show(pages...)
	if !waitKeyboard(func() bool { return p.height() == 0 }) {
		t.Fatalf("the keyboard still covers %v after its page went", p.height())
	}
}

// checkPageKeepsKeyboard turns from a page with a focused field to pages, whose top one focuses its own.
func checkPageKeepsKeyboard(t *testing.T, animation core.ScreenAnimation, pages ...int) {
	p := openKeyboardPages(t, animation)
	up := p.height()
	p.show(pages...)
	least := up
	for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		least = min(least, p.height())
	}
	if !p.second.Load() {
		t.Error("the new page's field did not take the focus")
	}
	if least < up {
		t.Errorf("the keyboard went from %v to %v on its way to the new page's field", up, least)
	}
}

// A deep link or a host's event turns pages with no press that would move the focus, so the keyboard would go on typing into a page no one sees.
func TestReplacingAPageHidesKeyboard(t *testing.T) { checkPageHidesKeyboard(t, core.ScreenNone, 3) }

func TestSlidingAPageAwayHidesKeyboard(t *testing.T) {
	checkPageHidesKeyboard(t, core.ScreenDefault, 3)
}

func TestCoveringAPageHidesKeyboard(t *testing.T) {
	checkPageHidesKeyboard(t, core.ScreenDefault, 1, 3)
}

// A page that focuses a field of its own as it comes takes the keyboard over, with no hiding and showing in between.
func TestReplacingAPageKeepsKeyboardForItsField(t *testing.T) {
	checkPageKeepsKeyboard(t, core.ScreenNone, 2)
}

func TestSlidingAPageAwayKeepsKeyboardForTheNextField(t *testing.T) {
	checkPageKeepsKeyboard(t, core.ScreenDefault, 2)
}

func TestCoveringAPageKeepsKeyboardForItsField(t *testing.T) {
	checkPageKeepsKeyboard(t, core.ScreenDefault, 1, 2)
}
