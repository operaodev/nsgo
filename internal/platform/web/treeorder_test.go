//go:build js && wasm && nsgotest

package web

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall/js"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

func TestZIndexTreeOrderAndVisualStacking(t *testing.T) {
	if js.Global().Get("nsgoTest").Type() != js.TypeFunction {
		t.Skip("requires the browser test host: run with nsgo test -target web")
	}
	doc := js.Global().Get("document")

	var (
		mu       sync.Mutex
		pressed  []string
		zA       *core.Signal[int]
		zC       *core.Signal[int]
		scoped   *core.Signal[bool]
		scope    *core.Scope
		stageRef core.Ref
		aRef     core.Ref
		bRef     core.Ref
	)
	recordPress := func(id string) {
		mu.Lock()
		pressed = append(pressed, id)
		mu.Unlock()
	}
	takePressed := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(pressed) == 0 {
			return ""
		}
		out := strings.Join(pressed, ",")
		pressed = nil
		return out
	}

	surf, err := (host{}).Open(func(cx *core.Scope) core.Node {
		scope = cx
		zA = core.NewSignal(cx, 10)
		zC = core.NewSignal(cx, -5)
		scoped = core.NewSignal(cx, false)
		return core.View{
			Ref:    &stageRef,
			TestID: "stage",
			Style:  core.Style{Width: core.Pt(300), Height: core.Pt(200), Background: core.RGB(0x101010)},
			Children: []core.Node{
				core.Dynamic(func(*core.Scope) core.Node {
					return core.View{
						TestID:     "group",
						FocusScope: scoped.Get(),
						Style: core.Style{
							Position: core.Absolute, Left: core.Pt(20), Top: core.Pt(20),
							Width: core.Pt(220), Height: core.Pt(120),
						},
						Children: []core.Node{
							// Logical 1st: raised with positive ZIndex=10, red, overlaps b at x=60..100.
							core.View{
								Ref:    &aRef,
								TestID: "a",
								Role:   core.RoleButton,
								Label:  "Alpha",
								StyleFunc: func() core.Style {
									return core.Style{
										Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0),
										Width: core.Pt(100), Height: core.Pt(80),
										Background: core.RGB(0xff0000),
										ZIndex:     zA.Get(),
									}
								},
								OnPress: func(core.PressEvent) { recordPress("a") },
							},
							// Logical 2nd: ZIndex=0, green Input, overlaps a at x=60..100 and c at x=120..160.
							core.Input{
								Ref:    &bRef,
								TestID: "b",
								Label:  "Bravo",
								Value:  func() string { return "hello" },
								Style: core.Style{
									Position: core.Absolute, Left: core.Pt(60), Top: core.Pt(0),
									Width: core.Pt(100), Height: core.Pt(80),
									Background: core.RGB(0x00ff00),
								},
							},
							// Logical 3rd: lowered with negative ZIndex=-5, blue, overlaps b at x=120..160.
							core.View{
								TestID: "c",
								Role:   core.RoleButton,
								Label:  "Charlie",
								StyleFunc: func() core.Style {
									return core.Style{
										Position: core.Absolute, Left: core.Pt(120), Top: core.Pt(0),
										Width: core.Pt(100), Height: core.Pt(80),
										Background: core.RGB(0x0000ff),
										ZIndex:     zC.Get(),
									}
								},
								OnPress: func(core.PressEvent) { recordPress("c") },
							},
						},
					}
				}),
				// Uncle sibling after group with ZIndex=0 overlapping a at (30, 30):
				// isolation: isolate on group must keep a's z-index from rising above uncle!
				core.View{
					TestID: "uncle",
					Role:   core.RoleButton,
					Label:  "Delta",
					Style: core.Style{
						Position: core.Absolute, Left: core.Pt(20), Top: core.Pt(20),
						Width: core.Pt(40), Height: core.Pt(40),
						Background: core.RGB(0xffff00),
					},
					OnPress: func(core.PressEvent) { recordPress("uncle") },
				},
			},
		}
	}, testhost.Options{Size: driver.Size{Width: 300, Height: 200}})
	if err != nil {
		t.Fatal(err)
	}
	ts := surf.(*testSurface)
	defer ts.s.engine.Close()
	surf.Sync()

	if !ts.s.env.TreeOrder {
		t.Fatal("web environment did not set TreeOrder: true")
	}

	find := func(id string) js.Value {
		t.Helper()
		el := ts.s.host.Call("querySelector", "[data-testid="+id+"]")
		if !el.Truthy() {
			t.Fatalf("missing [data-testid=%s]", id)
		}
		return el
	}
	activeTestID := func() string {
		act := doc.Get("activeElement")
		if !act.Truthy() {
			return ""
		}
		return act.Call("getAttribute", "data-testid").String()
	}

	// 1. DOM order (and accessible ARIA tree traversal order) must follow logical tree order: a, b, c.
	groupEl := find("group")
	if !groupEl.Get("classList").Call("contains", "nsgo-stack").Bool() {
		t.Fatal("reordered parent missing .nsgo-stack isolation class")
	}
	if iso := js.Global().Call("getComputedStyle", groupEl).Get("isolation").String(); iso != "isolate" {
		t.Fatalf("computed isolation on group = %q, want isolate", iso)
	}
	var domIDs []string
	var ariaLabels []string
	for child := groupEl.Get("firstElementChild"); child.Truthy(); child = child.Get("nextElementSibling") {
		target := child
		if !target.Call("hasAttribute", "data-testid").Bool() {
			if inner := target.Call("querySelector", "[data-testid]"); inner.Truthy() {
				target = inner
			}
		}
		domIDs = append(domIDs, target.Call("getAttribute", "data-testid").String())
		ariaLabels = append(ariaLabels, target.Call("getAttribute", "aria-label").String())
	}
	if !slices.Equal(domIDs, []string{"a", "b", "c"}) {
		t.Fatalf("DOM child order = %v, want [a b c]", domIDs)
	}
	if !slices.Equal(ariaLabels, []string{"Alpha", "Bravo", "Charlie"}) {
		t.Fatalf("ARIA tree label order = %v, want [Alpha Bravo Charlie]", ariaLabels)
	}

	// Computed stacking z-indices must match visual stacking order: c (-5) < b (0) < a (10).
	zOf := func(id string) int {
		el := find(id)
		if id == "b" {
			el = el.Get("parentElement")
		}
		z, err := strconv.Atoi(js.Global().Call("getComputedStyle", el).Get("zIndex").String())
		if err != nil {
			t.Fatalf("zIndex(%s) is not numeric: %v", id, err)
		}
		return z
	}
	if !(zOf("c") < zOf("b") && zOf("b") < zOf("a")) {
		t.Fatalf("computed z-indices c=%d b=%d a=%d, want c < b < a", zOf("c"), zOf("b"), zOf("a"))
	}

	// 2. Native browser Tab and Shift+Tab follow logical tree order: a -> b -> c -> uncle, and back.
	scope.Post(aRef.Focus)
	surf.Sync()
	if got := activeTestID(); got != "a" {
		t.Fatalf("initial focus = %q, want a", got)
	}
	var tabOrder []string
	for _, want := range []string{"b", "c", "uncle"} {
		if err := surf.Key("tab"); err != nil {
			t.Fatal(err)
		}
		surf.Sync()
		tabOrder = append(tabOrder, activeTestID())
		_ = want
	}
	if !slices.Equal(tabOrder, []string{"b", "c", "uncle"}) {
		t.Fatalf("native Tab order from a = %v, want [b c uncle]", tabOrder)
	}
	var shiftTabOrder []string
	for range 3 {
		if err := surf.Key("shift+tab"); err != nil {
			t.Fatal(err)
		}
		surf.Sync()
		shiftTabOrder = append(shiftTabOrder, activeTestID())
	}
	if !slices.Equal(shiftTabOrder, []string{"c", "b", "a"}) {
		t.Fatalf("native Shift+Tab order from uncle = %v, want [c b a]", shiftTabOrder)
	}

	// FocusScope Tab/Shift+Tab also wraps strictly in logical tree order: a -> b -> c -> a.
	scope.Post(func() { scoped.Set(true) })
	surf.Sync()
	scope.Post(aRef.Focus)
	surf.Sync()
	var scopedOrder []string
	for range 3 {
		if err := surf.Key("tab"); err != nil {
			t.Fatal(err)
		}
		surf.Sync()
		scopedOrder = append(scopedOrder, activeTestID())
	}
	if !slices.Equal(scopedOrder, []string{"b", "c", "a"}) {
		t.Fatalf("FocusScope Tab order = %v, want [b c a]", scopedOrder)
	}
	scope.Post(func() { scoped.Set(false) })
	surf.Sync()
	groupEl = find("group")

	// 3. Visual hit-testing via real browser clicks and Scope.Capture 2D canvas painter:
	// - (35, 35) hits uncle (yellow), proving group's isolation: isolate confines a's z-index.
	// - (95, 60) overlaps a and b -> hits a (ZIndex 10 > 0, red).
	// - (155, 60) overlaps b and c -> hits b (ZIndex 0 > -5, green), even though c follows b in DOM.
	// - (210, 60) is c alone -> hits c (blue).
	if err := surf.Press(driver.Point{X: 35, Y: 35}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "uncle" {
		t.Fatalf("press at uncle/a overlap hit %q, want uncle", got)
	}
	if err := surf.Press(driver.Point{X: 95, Y: 60}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "a" {
		t.Fatalf("press at a/b overlap hit %q, want a", got)
	}
	if err := surf.Press(driver.Point{X: 155, Y: 60}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "" || activeTestID() != "b" {
		t.Fatalf("press at b/c overlap: pressed=%q active=%q, want b focused and c not pressed", got, activeTestID())
	}
	if err := surf.Press(driver.Point{X: 210, Y: 60}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "c" {
		t.Fatalf("press on uncovered c hit %q, want c", got)
	}

	// Verify Scope.Capture (capture.go + effect.go painter) paints in visual ZIndex stacking order.
	captured := make(chan []byte, 1)
	captureErr := make(chan error, 1)
	scope.Post(func() {
		scope.Capture(&stageRef, func(data []byte, err error) {
			if err != nil {
				captureErr <- err
				return
			}
			captured <- data
		})
	})
	var pngData []byte
	select {
	case err := <-captureErr:
		t.Fatalf("Scope.Capture failed: %v", err)
	case pngData = <-captured:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Scope.Capture")
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("decode captured PNG: %v", err)
	}
	ratio := float64(ts.s.env.PixelRatio)
	if ratio <= 0 {
		ratio = 1
	}
	sampleAt := func(ptX, ptY float64) (uint8, uint8, uint8) {
		r, g, b, _ := img.At(int(ptX*ratio), int(ptY*ratio)).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
	}
	if r, g, b := sampleAt(35, 35); r < 230 || g < 230 || b > 30 {
		t.Errorf("Capture at uncle/a overlap = (%d,%d,%d), want yellow uncle", r, g, b)
	}
	if r, g, b := sampleAt(95, 60); r < 230 || g > 30 || b > 30 {
		t.Errorf("Capture at a/b overlap = (%d,%d,%d), want red a (ZIndex 10)", r, g, b)
	}
	if r, g, b := sampleAt(155, 60); g < 230 || r > 30 || b > 30 {
		t.Errorf("Capture at b/c overlap = (%d,%d,%d), want green b above negative-ZIndex c", r, g, b)
	}
	if r, g, b := sampleAt(210, 60); b < 230 || r > 30 || g > 30 {
		t.Errorf("Capture on c = (%d,%d,%d), want blue c", r, g, b)
	}

	// 4. Focus <input b>, select characters [1, 4], then clear ZIndex (ItemTreeOrder nil payload):
	// active focus and input selection must survive untouched, and .nsgo-stack + inline z-index clear.
	bInput := find("b")
	scope.Post(bRef.Focus)
	surf.Sync()
	bInput.Call("setSelectionRange", 1, 4)
	if activeTestID() != "b" {
		t.Fatalf("activeElement before clearing ZIndex = %q, want b", activeTestID())
	}
	blurredB := false
	blurFn := js.FuncOf(func(js.Value, []js.Value) any {
		blurredB = true
		return nil
	})
	defer blurFn.Release()
	bInput.Call("addEventListener", "blur", blurFn)

	scope.Post(func() {
		zA.Set(0)
		zC.Set(0)
	})
	surf.Sync()

	if blurredB || activeTestID() != "b" {
		t.Fatalf("clearing ItemTreeOrder lost input focus (blurred=%v active=%q)", blurredB, activeTestID())
	}
	if s0, s1 := bInput.Get("selectionStart").Int(), bInput.Get("selectionEnd").Int(); s0 != 1 || s1 != 4 {
		t.Fatalf("clearing ItemTreeOrder lost input selection: [%d, %d], want [1, 4]", s0, s1)
	}
	if groupEl.Get("classList").Call("contains", "nsgo-stack").Bool() {
		t.Fatal(".nsgo-stack remained on parent after ItemTreeOrder cleared")
	}
	for _, id := range []string{"a", "b", "c"} {
		el := find(id)
		if id == "b" {
			el = el.Get("parentElement")
		}
		if z := el.Get("style").Get("zIndex").String(); z != "" {
			t.Errorf("%s retained inline z-index %q after ItemTreeOrder cleared", id, z)
		}
	}
	// With all ZIndex=0, c (3rd in tree order) now stacks visually above b at (155, 60).
	if err := surf.Press(driver.Point{X: 155, Y: 60}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "c" {
		t.Fatalf("press at b/c overlap after clearing ZIndex hit %q, want c", got)
	}
}

func TestListRecyclingAndStickyHeadersKeepTreeOrder(t *testing.T) {
	if js.Global().Get("nsgoTest").Type() != js.TypeFunction {
		t.Skip("requires the browser test host: run with nsgo test -target web")
	}
	doc := js.Global().Get("document")

	var (
		mu       sync.Mutex
		pressed  []string
		stickyOn *core.Signal[bool]
		count    *core.Signal[int]
		scope    *core.Scope
		listRef  core.Ref
	)
	recordPress := func(id string) {
		mu.Lock()
		pressed = append(pressed, id)
		mu.Unlock()
	}
	takePressed := func() string {
		mu.Lock()
		defer mu.Unlock()
		out := strings.Join(pressed, ",")
		pressed = nil
		return out
	}

	surf, err := (host{}).Open(func(cx *core.Scope) core.Node {
		scope = cx
		stickyOn = core.NewSignal(cx, true)
		count = core.NewSignal(cx, 30)
		return core.List{
			Ref:           &listRef,
			TestID:        "list",
			Count:         func() int { return count.Get() },
			EstimatedSize: 40,
			StickyHeaderIndicesFunc: func() []int {
				if stickyOn.Get() {
					return []int{0, 5}
				}
				return nil
			},
			Style: core.Style{Width: core.Pt(240), Height: core.Pt(120)},
			Header: core.View{
				TestID:  "list-header",
				Role:    core.RoleButton,
				Label:   "Header",
				Style:   core.Style{Height: core.Pt(40), Background: core.RGB(0x333333)},
				OnPress: func(core.PressEvent) { recordPress("header") },
			},
			Footer: core.View{
				TestID:  "list-footer",
				Role:    core.RoleButton,
				Label:   "Footer",
				Style:   core.Style{Height: core.Pt(40), Background: core.RGB(0x333333)},
				OnPress: func(core.PressEvent) { recordPress("footer") },
			},
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.View{
					TestIDFunc: func() string { return fmt.Sprintf("row-%d", row.Index()) },
					Role:       core.RoleButton,
					LabelFunc:  func() string { return fmt.Sprintf("Row %d", row.Index()) },
					StyleFunc: func() core.Style {
						bg := core.RGB(0x224466)
						if row.Index() == 0 || row.Index() == 5 {
							bg = core.RGB(0xcc4400)
						}
						return core.Style{Width: core.Pct(100), Height: core.Pt(40), Background: bg}
					},
					OnPress: func(core.PressEvent) {
						recordPress(fmt.Sprintf("row-%d", row.Index()))
					},
				}
			},
		}
	}, testhost.Options{Size: driver.Size{Width: 240, Height: 120}})
	if err != nil {
		t.Fatal(err)
	}
	ts := surf.(*testSurface)
	defer ts.s.engine.Close()
	surf.Sync()

	listEl := ts.s.host.Call("querySelector", "[data-testid=list]")
	if !listEl.Truthy() {
		t.Fatal("missing [data-testid=list]")
	}
	listView := ts.s.viewOf(listEl)
	if listView == nil {
		t.Fatal("missing list view")
	}

	activeTestID := func() string {
		act := doc.Get("activeElement")
		if !act.Truthy() {
			return ""
		}
		return act.Call("getAttribute", "data-testid").String()
	}

	// Helper returning visible non-hidden row indices in DOM order inside listView.content.
	visibleDOMRows := func() []int {
		var rows []int
		for el := listView.content.Get("firstElementChild"); el.Truthy(); el = el.Get("nextElementSibling") {
			if js.Global().Call("getComputedStyle", el).Get("display").String() == "none" {
				continue
			}
			btn := el.Call("querySelector", "[data-testid^='row-']")
			if !btn.Truthy() {
				continue
			}
			id := btn.Call("getAttribute", "data-testid").String()
			n, err := strconv.Atoi(strings.TrimPrefix(id, "row-"))
			if err == nil {
				rows = append(rows, n)
			}
		}
		return rows
	}

	// 1. At offset 0, header -> row-0 (sticky) -> row-1 -> row-2 are in logical DOM and Tab order.
	if rows := visibleDOMRows(); len(rows) < 3 || !slices.IsSorted(rows) || rows[0] != 0 {
		t.Fatalf("initial DOM row order = %v, want sorted starting at 0", rows)
	}
	headerEl := ts.s.host.Call("querySelector", "[data-testid=list-header]")
	headerEl.Call("focus")
	surf.Sync()
	var initTab []string
	for range 3 {
		if err := surf.Key("tab"); err != nil {
			t.Fatal(err)
		}
		surf.Sync()
		initTab = append(initTab, activeTestID())
	}
	if !slices.Equal(initTab, []string{"row-0", "row-1", "row-2"}) {
		t.Fatalf("initial list Tab order = %v, want [row-0 row-1 row-2]", initTab)
	}

	// 2. Scroll down to y=260 (header=40, rows 0..4=200 -> row-5 starts at y=240, so at y=260
	// sticky row-5 pins to viewport top y=0..40 overlapping row-6 at y=280-260=20..60, and early
	// cells have been recycled to later rows!).
	waitRows := func(cond func([]int) bool) []int {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			surf.Sync()
			rows := visibleDOMRows()
			if cond(rows) {
				return rows
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for recycled list rows (last=%v)", rows)
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	listEl.Set("scrollTop", 260)
	listEl.Call("dispatchEvent", js.Global().Get("Event").New("scroll"))
	rows := waitRows(func(r []int) bool {
		return slices.Contains(r, 5) && slices.Contains(r, 6) && slices.Contains(r, 7) && len(ts.s.treeOrders[listView]) > 0
	})
	if !slices.IsSorted(rows) {
		t.Fatalf("DOM row order after cell recycling = %v, want strictly sorted row indices", rows)
	}
	if !listView.content.Get("classList").Call("contains", "nsgo-stack").Bool() {
		t.Fatal("listView.content missing .nsgo-stack while recycled/sticky cells are reordered")
	}

	// Sticky header row-5 overlaps scrolling row-6 at viewport (100, 25): pressing there must hit sticky row-5!
	if err := surf.Press(driver.Point{X: 100, Y: 25}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "row-5" {
		t.Fatalf("press on sticky header overlapping row-6 hit %q, want row-5", got)
	}

	// Pressing below sticky row-5 at viewport (100, 50) hits row-6 underneath.
	if err := surf.Press(driver.Point{X: 100, Y: 50}, 0, driver.Modifiers{}); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := takePressed(); got != "row-6" {
		t.Fatalf("press below sticky header hit %q, want row-6", got)
	}

	// Native browser Tab and Shift+Tab across recycled cells + sticky header visit row-5 <-> row-6 <-> row-7!
	row6El := ts.s.host.Call("querySelector", "[data-testid=row-6]")
	row6El.Call("focus", map[string]any{"preventScroll": true})
	surf.Sync()
	if err := surf.Key("shift+tab"); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := activeTestID(); got != "row-5" {
		t.Fatalf("Shift+Tab from recycled row-6 landed on %q, want sticky row-5", got)
	}
	var forward []string
	for range 3 {
		if err := surf.Key("tab"); err != nil {
			t.Fatal(err)
		}
		surf.Sync()
		forward = append(forward, activeTestID())
	}
	if !slices.Equal(forward, []string{"row-6", "row-7", "row-8"}) {
		t.Fatalf("Tab across recycled list rows = %v, want [row-6 row-7 row-8]", forward)
	}

	// 3. Keep focus on row-8 and scroll slightly to y=280 so another cell recycles while row-8 stays visible:
	// neither focus on row-8 nor scrollTop=280 may be lost!
	blurredRow8 := false
	row8El := ts.s.host.Call("querySelector", "[data-testid=row-8]")
	blurFn := js.FuncOf(func(js.Value, []js.Value) any {
		blurredRow8 = true
		return nil
	})
	defer blurFn.Release()
	row8El.Call("addEventListener", "blur", blurFn)

	listEl.Set("scrollTop", 280)
	listEl.Call("dispatchEvent", js.Global().Get("Event").New("scroll"))
	time.Sleep(40 * time.Millisecond)
	surf.Sync()

	if blurredRow8 || activeTestID() != "row-8" {
		t.Fatalf("list cell recycling blurred focused row-8 (blurred=%v active=%q)", blurredRow8, activeTestID())
	}
	if top := listEl.Get("scrollTop").Float(); top != 280 {
		t.Fatalf("list scrollTop changed during DOM tree-order move: got %v, want 280", top)
	}
	if rows := visibleDOMRows(); !slices.IsSorted(rows) {
		t.Fatalf("DOM row order at scrollTop=280 = %v, want sorted", rows)
	}

	// 4. Clearing ItemTreeOrder on the list view restores normal unstacked state without losing scrollTop or focus.
	ts.s.mount(&driver.MountBatch{Items: []driver.MountItem{
		{Kind: driver.ItemTreeOrder, ID: listView.id},
	}})
	if listView.content.Get("classList").Call("contains", "nsgo-stack").Bool() {
		t.Fatal("listView.content retained .nsgo-stack after ItemTreeOrder nil payload")
	}
	if blurredRow8 || activeTestID() != "row-8" {
		t.Fatalf("clearing list ItemTreeOrder blurred row-8 (blurred=%v active=%q)", blurredRow8, activeTestID())
	}
	if top := listEl.Get("scrollTop").Float(); top != 280 {
		t.Fatalf("clearing list ItemTreeOrder changed scrollTop: got %v, want 280", top)
	}
	_ = scope
}

func TestGlassAndModalFollowVisualStackingUnderTreeOrder(t *testing.T) {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		t.Skip("run with nsgo test -target web")
	}

	// 1. Modal inert covering follows visual stacking order (v.children), not reordered DOM order:
	// - View 2 (ZIndex -1, placed LAST in ItemTreeOrder) stacks BEFORE Modal 3 -> MUST become inert.
	// - View 4 (ZIndex 10, placed FIRST in ItemTreeOrder) stacks AFTER Modal 3 -> MUST stay non-inert.
	s := glassTestSurface(t, 300, 200, 2)
	plain := driver.DefaultViewStyle
	s.mount(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemFrame, ID: 1, Frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 200}}},
		{Kind: driver.ItemViewStyle, ID: 1, ViewStyle: &plain},
		// Stacking order in parent 1: [2 (under modal), 3 (modal), 4 (above modal)].
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1},
		{Kind: driver.ItemCreate, ID: 3, View: driver.KindModal},
		{Kind: driver.ItemModal, ID: 3, Payload: &driver.ModalConfig{}},
		{Kind: driver.ItemInsert, ID: 3, Parent: 1},
		{Kind: driver.ItemCreate, ID: 4, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 4, Parent: 1},
		// Logical tree order is reversed: [4, 3, 2].
		{Kind: driver.ItemTreeOrder, ID: 1, Payload: []driver.NodeID{4, 3, 2}},
	}})

	if !s.view(2).el.Get("inert").Bool() {
		t.Error("view 2 stacked under modal was not marked inert when placed after modal in ItemTreeOrder")
	}
	if s.view(3).el.Get("inert").Bool() {
		t.Error("modal 3 itself was marked inert")
	}
	if s.view(4).el.Get("inert").Bool() {
		t.Error("view 4 stacked above modal was marked inert when placed before modal in ItemTreeOrder")
	}

	// 2. Liquid Glass toolbar first in ItemTreeOrder with higher stacking ZIndex blurs the backdrop
	// that follows it in the DOM rather than painting that backdrop on top of the glass.
	if !htmlInCanvasSupported() {
		return
	}
	gs := glassTestSurface(t, 300, 200, 2)
	rootStyle := driver.DefaultViewStyle
	rootStyle.Background = driver.RGB(0x101010)
	backdropStyle := driver.DefaultViewStyle
	backdropStyle.Background = driver.RGB(0xff0000)
	glassStyle := driver.DefaultViewStyle
	glassStyle.Glass = driver.GlassRegular
	glassStyle.CornerRadius = 12
	glassStyle.Background = driver.RGBA(0x0080ff, 0.2)

	gs.mount(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemFrame, ID: 1, Frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 200}}},
		{Kind: driver.ItemViewStyle, ID: 1, ViewStyle: &rootStyle},
		// Stacking order: backdrop (2) behind glass toolbar (3).
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1},
		{Kind: driver.ItemFrame, ID: 2, Frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 200}}},
		{Kind: driver.ItemViewStyle, ID: 2, ViewStyle: &backdropStyle},
		{Kind: driver.ItemCreate, ID: 3, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 3, Parent: 1},
		{Kind: driver.ItemFrame, ID: 3, Frame: driver.Bounds{Origin: driver.Point{X: 40, Y: 40}, Size: driver.Size{Width: 220, Height: 80}}},
		{Kind: driver.ItemViewStyle, ID: 3, ViewStyle: &glassStyle},
		// Logical tree/DOM order: glass toolbar (3) BEFORE backdrop (2).
		{Kind: driver.ItemTreeOrder, ID: 1, Payload: []driver.NodeID{3, 2}},
	}})
	waitGlassPaint(t, gs, 0)

	if !gs.root.el.Get("firstElementChild").Equal(gs.view(3).el) {
		t.Fatal("glass toolbar (3) should be first in DOM tree order")
	}
	// Inside the glass toolbar over the red backdrop (x=150, y=80): light glass tone curve + blue tint
	// lifts green & blue channels well above raw red's (255, 0, 0). If backdrop (2) had been treated as an
	// overlay layer due to following (3) in DOM order, this pixel would be pure unblurred red (g=0, b=0)!
	px := stagePixelAt(gs, 150, 80)
	if px[1] < 40 || px[2] < 40 {
		t.Fatalf("glass toolbar over red backdrop = %v, expected glass shader output rather than raw red overlay", px)
	}
}

func TestStickyToggleAndReparentClearStackZ(t *testing.T) {
	if js.Global().Get("nsgoTest").Type() != js.TypeFunction {
		t.Skip("requires the browser test host: run with nsgo test -target web")
	}
	doc := js.Global().Get("document")

	var (
		isSticky *core.Signal[bool]
		scope    *core.Scope
		headRef  core.Ref
	)
	surf, err := (host{}).Open(func(cx *core.Scope) core.Node {
		scope = cx
		isSticky = core.NewSignal(cx, false)
		return core.Scroll{
			TestID: "scroll",
			Style:  core.Style{Width: core.Pt(200), Height: core.Pt(100)},
			Children: []core.Node{
				core.View{
					Ref:    &headRef,
					TestID: "head",
					Role:   core.RoleButton,
					Label:  "Head",
					StyleFunc: func() core.Style {
						pos := core.Relative
						if isSticky.Get() {
							pos = core.Sticky
						}
						return core.Style{Position: pos, Top: core.Pt(0), Height: core.Pt(40), Background: core.RGB(0xcc3300)}
					},
					OnPress: func(core.PressEvent) {},
				},
				core.View{
					TestID:  "body-btn",
					Role:    core.RoleButton,
					Label:   "Body",
					Style:   core.Style{Height: core.Pt(200), Background: core.RGB(0x225588)},
					OnPress: func(core.PressEvent) {},
				},
			},
		}
	}, testhost.Options{Size: driver.Size{Width: 200, Height: 100}})
	if err != nil {
		t.Fatal(err)
	}
	ts := surf.(*testSurface)
	defer ts.s.engine.Close()
	surf.Sync()

	headEl := ts.s.host.Call("querySelector", "[data-testid=head]")
	scope.Post(headRef.Focus)
	surf.Sync()
	if !doc.Get("activeElement").Equal(headEl) {
		t.Fatal("head did not take initial focus")
	}

	// Toggle Position: Relative -> Sticky -> Relative while head holds focus.
	scope.Post(func() { isSticky.Set(true) })
	surf.Sync()
	if !doc.Get("activeElement").Equal(headEl) {
		t.Fatal("wrapping focused view in sticky .nsgo-track lost focus")
	}
	if err := surf.Key("tab"); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if got := doc.Get("activeElement").Call("getAttribute", "data-testid").String(); got != "body-btn" {
		t.Fatalf("Tab from sticky head landed on %q, want body-btn", got)
	}
	if err := surf.Key("shift+tab"); err != nil {
		t.Fatal(err)
	}
	surf.Sync()
	if !doc.Get("activeElement").Equal(headEl) {
		t.Fatal("Shift+Tab did not return to sticky head")
	}

	scope.Post(func() { isSticky.Set(false) })
	surf.Sync()
	if !doc.Get("activeElement").Equal(headEl) {
		t.Fatal("unsticking focused view lost focus")
	}
	if z := headEl.Get("style").Get("zIndex").String(); z != "" {
		t.Fatalf("unstuck head retained inline z-index %q", z)
	}

	// Also verify reparenting a child out of a stacked parent into an unstacked parent clears its inline z-index.
	s2 := glassTestSurface(t, 200, 100, 1)
	s2.mount(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1},
		{Kind: driver.ItemCreate, ID: 3, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 3, Parent: 1},
		{Kind: driver.ItemCreate, ID: 4, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 4, Parent: 2},
		{Kind: driver.ItemCreate, ID: 5, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 5, Parent: 2},
		{Kind: driver.ItemTreeOrder, ID: 2, Payload: []driver.NodeID{5, 4}},
	}})
	if s2.view(5).el.Get("style").Get("zIndex").String() == "" {
		t.Fatal("expected non-empty z-index on child 5 in stacked parent 2")
	}
	s2.mount(&driver.MountBatch{Items: []driver.MountItem{
		{Kind: driver.ItemInsert, ID: 5, Parent: 3},
		{Kind: driver.ItemTreeOrder, ID: 2},
	}})
	if z := s2.view(5).el.Get("style").Get("zIndex").String(); z != "" {
		t.Fatalf("reparented child 5 retained inline z-index %q in unstacked parent 3", z)
	}
}
