package core

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestPerfPass1SelectorZeroAllocSwitchAndCleanup(t *testing.T) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	selected := NewSignal(root, 0)
	s := newSelector(root, selected.Get)

	const n = 64
	scopes := make([]*Scope, n)
	hits := make([]int, n)
	for i := range n {
		idx := i
		scopes[i] = root.Child()
		scopes[i].renderEffect(func() {
			if s.is(idx) {
				hits[idx]++
			}
		})
	}
	if len(s.keys) != n || hits[0] != 1 {
		t.Fatalf("initial keys=%d hits[0]=%d, want %d, 1", len(s.keys), hits[0], n)
	}

	// Steady-state selection switches must allocate nothing and touch only 2 keys.
	step := 0
	allocs := testing.AllocsPerRun(50, func() {
		step = (step + 1) % n
		selected.Set(step)
	})
	if allocs != 0 {
		t.Fatalf("selector steady switch allocs = %v, want 0", allocs)
	}

	// Switching which key a computation reads must unlink the old key cleanly.
	keySig := NewSignal(root, 100)
	var dynamicVal bool
	dynScope := root.Child()
	dynScope.renderEffect(func() {
		dynamicVal = s.is(keySig.Get())
	})
	if s.keys[100] == nil || s.keys[100].readers != 1 || dynamicVal {
		t.Fatalf("key 100 entry = %+v, val=%v", s.keys[100], dynamicVal)
	}
	keySig.Set(200)
	if s.keys[100] != nil {
		t.Fatalf("old key 100 leaked after reader switched keys: %+v", s.keys[100])
	}
	if s.keys[200] == nil || s.keys[200].readers != 1 {
		t.Fatalf("new key 200 entry = %+v", s.keys[200])
	}
	selected.Set(200)
	if !dynamicVal {
		t.Fatal("dynamic reader did not observe selected=200")
	}
	dynScope.Dispose()
	if s.keys[200] != nil {
		t.Fatalf("key 200 leaked after disposal: %+v", s.keys[200])
	}
	for _, sc := range scopes {
		sc.Dispose()
	}
	if len(s.keys) != 0 {
		t.Fatalf("selector retained %d keys after all readers disposed", len(s.keys))
	}
}

func TestPerfPass1EachPositionalFastPathAndDuplicates(t *testing.T) {
	type item struct {
		key int
		val string
	}
	var list *Signal[[]item]
	var rendered map[int]string
	h := newHost(t, Size{Width: 300, Height: 400}, func(cx *Scope) Node {
		rendered = map[int]string{}
		list = NewSignalFunc(cx, []item{{1, "a"}, {2, "b"}, {3, "c"}}, nil)
		return View{Children: []Node{
			Each(list.Get, func(it item) int { return it.key },
				func(cx *Scope, it func() item, idx func() int) Node {
					cx.renderEffect(func() {
						v := it()
						rendered[v.key] = fmt.Sprintf("%d:%s", idx(), v.val)
					})
					return Text{ContentFunc: func() string { return fmt.Sprintf("%d:%s", idx(), it().val) }}
				}),
		}}
	})
	h.commit()
	if rendered[1] != "0:a" || rendered[2] != "1:b" || rendered[3] != "2:c" {
		t.Fatalf("initial rendered = %v", rendered)
	}

	// Steady-state update hitting positional fast path.
	list.Set([]item{{1, "a"}, {2, "B"}, {3, "c"}})
	h.commit()
	if rendered[2] != "1:B" {
		t.Fatalf("after steady update: rendered = %v", rendered)
	}

	// Reorder + append.
	list.Set([]item{{3, "c"}, {1, "a"}, {4, "d"}})
	h.commit()
	if rendered[3] != "0:c" || rendered[1] != "1:a" || rendered[4] != "2:d" {
		t.Fatalf("after reorder+append: rendered = %v", rendered)
	}

	// Duplicate keys followed by unique keys again (must not poison prevRows).
	list.Set([]item{{1, "x"}, {1, "y"}, {3, "z"}})
	h.commit()
	list.Set([]item{{1, "x2"}, {3, "z2"}})
	h.commit()
	if rendered[1] != "0:x2" || rendered[3] != "1:z2" {
		t.Fatalf("after duplicate recovery: rendered = %v", rendered)
	}

	// Clear and refill.
	list.Set(nil)
	h.commit()
	list.Set([]item{{9, "nine"}})
	h.commit()
	if rendered[9] != "0:nine" {
		t.Fatalf("after clear+refill: rendered = %v", rendered)
	}
}

func TestPerfPass1ListIndexedScratchAndDuplicates(t *testing.T) {
	// Exercise > indexedFullLimit (4096) with swaps, prepends, duplicate keys, and shrinking.
	const initialN = 4200
	base := make([]int, initialN)
	for i := range base {
		base[i] = i
	}
	h, rows, _, past, list := indexedList(t, base, 0)
	if *past != 0 {
		t.Fatalf("initial OOB reads = %d", *past)
	}
	c2, c4 := list.byIndex[2], list.byIndex[4]

	// Repeated swaps in the live window reuse scratch maps/slices cleanly.
	for round := range 4 {
		next := slices.Clone(rows.GetUntracked())
		next[2], next[4] = next[4], next[2]
		h.setIndexed(rows, next)
		if round%2 == 0 {
			if list.byIndex[4] != c2 || list.byIndex[2] != c4 {
				t.Fatalf("round %d: swapped cells did not follow keys", round)
			}
		} else {
			if list.byIndex[2] != c2 || list.byIndex[4] != c4 {
				t.Fatalf("round %d: cells did not return to original positions", round)
			}
		}
	}

	// Duplicate keys inside the probe window must pair deterministically without leaking scratch state.
	dup := slices.Clone(rows.GetUntracked())
	dup[1], dup[3] = dup[2], dup[2]
	h.setIndexed(rows, dup)
	if *past != 0 {
		t.Fatalf("OOB reads after dup = %d", *past)
	}
	// Restore unique keys and shrink below indexedFullLimit.
	h.setIndexed(rows, keysFrom(100, 300))
	if list.st.count != 300 || *past != 0 {
		t.Fatalf("after shrink: count=%d past=%d", list.st.count, *past)
	}
}

func TestPerfPass1TailwindFastPathsAndStateSpill(t *testing.T) {
	// Verify all rounded side combinations, filter prefixes, color alpha, and >4 states (spill past stack stateBuf).
	classes := "flex flex-row items-center gap-2 px-3 py-2 rounded-tl-md rounded-br-lg " +
		"bg-blue-600/50 border-x border-zinc-300/80 shadow-md blur-sm brightness-125 " +
		"hover:bg-blue-700 active:bg-blue-800 focus:bg-blue-900 disabled:opacity-50 " +
		"selected:bg-zinc-200 checked:bg-green-500 !p-4"
	normal, important, _ := resolveFor(t, classes, narrow)
	if normal.Display != DisplayFlex || normal.Direction != Row || normal.AlignItems != AlignCenter {
		t.Fatalf("layout mismatch: %+v", normal)
	}
	if normal.CornerRadii.TopLeft != 6 || normal.CornerRadii.BottomRight != 8 {
		t.Fatalf("rounded sides mismatch: %+v", normal.CornerRadii)
	}
	if normal.Borders.Left != 1 || normal.Borders.Right != 1 {
		t.Fatalf("border-x mismatch: %+v", normal.Borders)
	}
	if normal.Background != withAlpha(tailwindPalette["blue"][6], 0.5) {
		t.Fatalf("bg alpha mismatch: %#x", normal.Background)
	}
	if len(normal.Filters) != 2 || normal.Filters[0].Kind != FilterBlur || normal.Filters[1].Kind != FilterBrightness {
		t.Fatalf("filters mismatch: %+v", normal.Filters)
	}
	if normal.Hover == nil || normal.Active == nil || normal.Focus == nil || normal.Disabled == nil ||
		normal.Selected == nil || normal.Checked == nil {
		t.Fatalf("state spill (>4 states) missing style: hover=%v active=%v focus=%v disabled=%v selected=%v checked=%v",
			normal.Hover, normal.Active, normal.Focus, normal.Disabled, normal.Selected, normal.Checked)
	}
	if important.Padding != All(16) {
		t.Fatalf("!p-4 mismatch: %+v", important.Padding)
	}
}

func TestPerfPass1ApproxTextWordWidthAndPoolParity(t *testing.T) {
	eng := ApproxTextEngine{}
	cases := []struct {
		name string
		text driver.AttributedText
		w    Points
	}{
		{
			name: "plain_multiline",
			text: driver.AttributedText{
				Text:  "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon phi chi psi omega",
				Style: driver.TextStyle{Font: driver.Font{Size: 14}},
			},
			w: 120,
		},
		{
			name: "word_joiner",
			text: driver.AttributedText{
				Text:  "foo\u2060bar\nbaz",
				Style: driver.TextStyle{Font: driver.Font{Size: 10}},
			},
			w: 400,
		},
		{
			name: "with_attachment",
			text: driver.AttributedText{
				Text:  "hi " + string(driver.AttachmentRune) + " world",
				Style: driver.TextStyle{Font: driver.Font{Size: 10}},
				Attachments: []driver.TextAttachment{
					{Offset: 3, Size: Size{Width: 24, Height: 16}},
				},
			},
			w: 400,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := eng.Prepare(&tc.text)
			sz := p.Measure(tc.w)
			l := p.Layout(sz).(*ApproxLayout)
			if sz.Width <= 0 || sz.Height <= 0 || len(l.Lines) == 0 {
				t.Fatalf("unexpected measure/layout: size=%v lines=%v", sz, l.Lines)
			}
			if tc.name == "word_joiner" {
				// "foo\u2060bar" = 6 visible runes * 6pt = 36pt (U+2060 has zero width).
				if sz.Width < 35.9 || sz.Width > 36.1 {
					t.Fatalf("word_joiner width = %v, want 36", sz.Width)
				}
			}
			if tc.name == "with_attachment" {
				// "hi " (3*6=18) + att (24) + " world" (6*6=36) = 78pt.
				if sz.Width < 77.9 || sz.Width > 78.1 {
					t.Fatalf("attachment width = %v, want 78", sz.Width)
				}
				box, shown := l.Attachment(0)
				if !shown || box.Size.Width != 24 {
					t.Fatalf("attachment box = (%v, %v), want shown width 24", box, shown)
				}
			}
			l.Release()
			p.Release()
		})
	}
}
