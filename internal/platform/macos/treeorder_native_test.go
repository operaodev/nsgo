//go:build darwin && !ios

package macos

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

func axRoleAndLabel(el objc.ID) (string, bool) {
	if el == 0 || !objc.Send[bool](el, sel("respondsToSelector:"), sel("accessibilityRole")) {
		return "", false
	}
	role := apple.GoString(el.Send(sel("accessibilityRole")))
	var label string
	if objc.Send[bool](el, sel("respondsToSelector:"), sel("accessibilityLabel")) {
		label = apple.GoString(el.Send(sel("accessibilityLabel")))
	}
	return role + ":" + label, true
}

func axDescribeList(list objc.ID) []string {
	if list == 0 {
		return nil
	}
	n := objc.Send[int](list, sel("count"))
	out := make([]string, 0, n)
	for i := range n {
		if desc, ok := axRoleAndLabel(list.Send(sel("objectAtIndex:"), i)); ok {
			out = append(out, desc)
		}
	}
	return out
}

func checkAXChildrenQueries(t *testing.T, phase string, el objc.ID, want []string) {
	t.Helper()
	queries := []struct {
		name string
		list objc.ID
	}{
		{"accessibilityChildren", el.Send(selAccessibilityChildren)},
		{"accessibilityChildrenInNavigationOrder", el.Send(selAccessibilityChildrenInNavigationOrder)},
		{"AXChildren", el.Send(sel("accessibilityAttributeValue:"), apple.NSString(axAttrChildren))},
		{"AXChildrenInNavigationOrder", el.Send(sel("accessibilityAttributeValue:"), apple.NSString(axAttrChildrenInNavigationOrder))},
	}
	for _, q := range queries {
		if got := axDescribeList(q.list); !slices.Equal(got, want) {
			t.Fatalf("%s (%s): got %v, want %v", phase, q.name, got, want)
		}
	}
}

// TestFocusScopeTabFollowsTreeOrderUnderZIndex verifies forward Tab and
// Shift+Tab inside a FocusScope across positive and negative ZIndex siblings,
// ignored wrapper views, text inputs, dynamic ZIndex flips, and clearing
// ItemTreeOrder back to nil.
func TestFocusScopeTabFollowsTreeOrderUnderZIndex(t *testing.T) {
	onMain(func() { focusScopeTabFollowsTreeOrderUnderZIndex(t) })
}

func focusScopeTabFollowsTreeOrderUnderZIndex(t *testing.T) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))

	window := objc.ID(classWindow).Send(selAlloc).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(200, 400, 260, 260), uint(0), uint(2), false,
	)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()

	var post *core.Scope
	var mode *core.Signal[int]
	ev := NewView(func(cx *core.Scope) core.Node {
		post = cx
		mode = core.NewSignal(cx, 0)
		styled := func(top core.Points, w, h core.Points, a, b int) func() core.Style {
			return func() core.Style {
				z := 0
				switch mode.Get() {
				case 0:
					z = a
				case 1:
					z = b
				}
				return core.Style{
					Position: core.Absolute,
					Top:      core.Pt(top),
					Width:    core.Pt(w),
					Height:   core.Pt(h),
					ZIndex:   z,
				}
			}
		}
		return core.View{
			TestID:     "scope",
			FocusScope: true,
			Style:      core.Style{Width: core.Pt(260), Height: core.Pt(260)},
			Children: []core.Node{
				core.View{
					TestID:    "first",
					OnPress:   func(core.PressEvent) {},
					StyleFunc: styled(180, 80, 28, 10, -6),
				},
				core.View{
					TestID:    "wrap",
					StyleFunc: styled(120, 200, 32, -4, 8),
					Children: []core.Node{
						core.View{TestID: "wrap-a", OnPress: func(core.PressEvent) {}, Style: core.Style{Width: core.Pt(80), Height: core.Pt(28)}},
						core.View{TestID: "wrap-b", Focusable: func() bool { return true }, Style: core.Style{Width: core.Pt(80), Height: core.Pt(28)}},
					},
				},
				core.Input{
					TestID:    "field",
					StyleFunc: styled(20, 120, 28, 5, 2),
				},
				core.View{
					TestID:    "last",
					OnPress:   func(core.PressEvent) {},
					StyleFunc: styled(60, 80, 28, -9, 12),
				},
			},
		}
	}, Options{Width: 260, Height: 260})
	defer ev.Close()

	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFront:"), objc.ID(0))

	find := func(id string) *view {
		for _, v := range ev.s.views {
			if v != nil && v.viewProps().TestID == id {
				return v
			}
		}
		return nil
	}
	if !pumpAppUntil(func() bool { return find("last") != nil && find("field") != nil }, 3*time.Second) {
		t.Fatal("focus scope did not mount")
	}

	scopeView := find("scope")
	if len(ev.s.treeOrders[scopeView]) == 0 {
		t.Fatal("expected non-empty ItemTreeOrder for ZIndex scope")
	}
	// Confirm AppKit's subviews are stacked in visual ZIndex order (last=-9 at index 0, first=+10 at end).
	subs := apple.Subviews(scopeView.childHost())
	if len(subs) != 4 || views[subs[0]] != find("last") || views[subs[len(subs)-1]] != find("first") {
		t.Fatalf("unexpected initial subview stacking: first=%v last=%v", views[subs[0]], views[subs[len(subs)-1]])
	}

	focusedID := func() string {
		first := ev.s.firstResponder()
		if objc.Send[bool](first, sel("isKindOfClass:"), apple.Class("NSTextView")) &&
			objc.Send[bool](first, sel("isFieldEditor")) {
			first = first.Send(sel("delegate"))
		}
		if v := views[first]; v != nil {
			return v.viewProps().TestID
		}
		return "none"
	}

	wantOrder := []string{"first", "wrap-a", "wrap-b", "field", "last"}
	verifyCycle := func(phase string) {
		t.Helper()
		find("first").focus()
		if got := focusedID(); got != "first" {
			t.Fatalf("%s: initial focus = %q, want first", phase, got)
		}
		// Forward Tab across all stops and wrap around.
		for i := 1; i <= len(wantOrder)+1; i++ {
			want := wantOrder[i%len(wantOrder)]
			if !ev.s.tab(ev.s.firstResponder(), false) {
				t.Fatalf("%s: forward Tab step %d returned false", phase, i)
			}
			if got := focusedID(); got != want {
				t.Fatalf("%s: forward Tab step %d landed on %q, want %q", phase, i, got, want)
			}
		}
		// Shift+Tab backward across all stops and wrap around.
		find("first").focus()
		for step := 1; step <= len(wantOrder)+1; step++ {
			idx := (len(wantOrder)*2 - step) % len(wantOrder)
			want := wantOrder[idx]
			if !ev.s.tab(ev.s.firstResponder(), true) {
				t.Fatalf("%s: Shift+Tab step %d returned false", phase, step)
			}
			if got := focusedID(); got != want {
				t.Fatalf("%s: Shift+Tab step %d landed on %q, want %q", phase, step, got, want)
			}
		}
	}

	verifyCycle("initial ZIndex")

	// Flip ZIndex stacking dynamically so first is lowest and last is highest.
	post.Post(func() { mode.Set(1) })
	if !pumpAppUntil(func() bool {
		s := apple.Subviews(scopeView.childHost())
		return len(s) == 4 && views[s[0]] == find("first") && views[s[3]] == find("last")
	}, 3*time.Second) {
		t.Fatal("flipped ZIndex stacking did not apply")
	}
	if len(ev.s.treeOrders[scopeView]) == 0 {
		t.Fatal("expected non-empty ItemTreeOrder after flipping ZIndex")
	}
	verifyCycle("flipped ZIndex")

	// Clear all ZIndex values to 0 so core sends ItemTreeOrder with nil payload.
	post.Post(func() { mode.Set(2) })
	if !pumpAppUntil(func() bool { return len(ev.s.treeOrders[scopeView]) == 0 }, 3*time.Second) {
		t.Fatal("clearing ZIndex did not clear s.treeOrders[scopeView]")
	}
	verifyCycle("cleared ItemTreeOrder")
}

// TestAccessibilityChildrenFollowTreeOrderUnderZIndex verifies VoiceOver child
// order (accessibilityChildren, accessibilityChildrenInNavigationOrder,
// AXChildren, AXChildrenInNavigationOrder, and window navigation order) across
// positive/negative ZIndex siblings, ignored wrapper containers, clipped child
// holders, input editors, spoken labels built from ZIndex-reordered Text
// children, hidden/ElementsHidden siblings, modal cover/uncover, BeyondWindow
// overlay panels, and clearing ItemTreeOrder.
func TestAccessibilityChildrenFollowTreeOrderUnderZIndex(t *testing.T) {
	for _, clipped := range []bool{false, true} {
		t.Run(fmt.Sprint("clipped_", clipped), func(t *testing.T) {
			onMain(func() { accessibilityChildrenFollowTreeOrderUnderZIndex(t, clipped) })
		})
	}
}

func accessibilityChildrenFollowTreeOrderUnderZIndex(t *testing.T, clipped bool) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))

	window := objc.ID(classWindow).Send(selAlloc).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(200, 400, 300, 240), uint(0), uint(2), false,
	)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()

	var post *core.Scope
	var stacked, modalOpen, overlayOpen *core.Signal[bool]
	ev := NewView(func(cx *core.Scope) core.Node {
		post = cx
		stacked = core.NewSignal(cx, true)
		modalOpen = core.NewSignal(cx, false)
		overlayOpen = core.NewSignal(cx, false)
		var anchor core.Ref
		zStyle := func(base core.Style, z int) func() core.Style {
			return func() core.Style {
				s := base
				if stacked.Get() {
					s.ZIndex = z
				}
				return s
			}
		}
		groupStyle := core.Style{Width: core.Pt(280), Height: core.Pt(220)}
		if clipped {
			groupStyle.Overflow = core.Hidden
			groupStyle.CornerRadius = 10
			groupStyle.OutlineWidth = 2
			groupStyle.OutlineColor = core.RGB(0x333333)
		}
		return core.View{
			TestID: "root",
			Style:  core.Style{Width: core.Pt(300), Height: core.Pt(240)},
			Children: []core.Node{
				core.View{
					Ref:    &anchor,
					TestID: "group",
					Role:   core.RoleGroup,
					Label:  "Controls",
					Style:  groupStyle,
					Children: []core.Node{
						core.View{
							TestID:    "first",
							Role:      core.RoleButton,
							Label:     "First",
							OnPress:   func(core.PressEvent) {},
							StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(180), Width: core.Pt(80), Height: core.Pt(28)}, 10),
						},
						core.View{
							// Ignored container (!axElement) whose accessible descendants AppKit unignores.
							TestID:    "ignored-wrap",
							StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(120), Width: core.Pt(200), Height: core.Pt(30)}, -3),
							Children: []core.Node{
								core.View{Role: core.RoleButton, Label: "Wrap A", OnPress: func(core.PressEvent) {}, Style: core.Style{Width: core.Pt(80), Height: core.Pt(28)}},
								core.Text{Content: "Wrap B"},
							},
						},
						core.Input{
							TestID:    "query",
							Label:     "Query",
							StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(20), Width: core.Pt(120), Height: core.Pt(28)}, 4),
						},
						core.View{
							// Unlabelled pressable button whose spokenLabel collects child Texts in tree order.
							TestID:    "buy-btn",
							OnPress:   func(core.PressEvent) {},
							StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(60), Width: core.Pt(100), Height: core.Pt(28)}, 2),
							Children: []core.Node{
								core.Text{Content: "Buy", StyleFunc: zStyle(core.Style{}, 3)},
								core.Text{Content: "now"},
							},
						},
						core.View{
							Role:      core.RoleButton,
							Label:     "DisplayNone",
							OnPress:   func(core.PressEvent) {},
							StyleFunc: zStyle(core.Style{Display: core.DisplayNone}, 7),
						},
						core.View{
							Role:                        core.RoleButton,
							Label:                       "ElementsHidden",
							AccessibilityElementsHidden: func() bool { return true },
							OnPress:                     func(core.PressEvent) {},
							StyleFunc:                   zStyle(core.Style{Position: core.Absolute, Top: core.Pt(90), Width: core.Pt(80), Height: core.Pt(28)}, 6),
						},
						core.View{
							TestID:    "last",
							Role:      core.RoleButton,
							Label:     "Last",
							OnPress:   func(core.PressEvent) {},
							StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(5), Width: core.Pt(80), Height: core.Pt(28)}, -9),
						},
					},
				},
				core.View{
					TestID:    "root-after",
					Role:      core.RoleButton,
					Label:     "After Group",
					OnPress:   func(core.PressEvent) {},
					StyleFunc: zStyle(core.Style{Position: core.Absolute, Top: core.Pt(10), Width: core.Pt(90), Height: core.Pt(28)}, -5),
				},
				core.Show{When: overlayOpen.Get, Then: func(*core.Scope) core.Node {
					return core.Overlay{
						Anchor:    &anchor,
						Placement: core.PlaceBottom,
						Align:     core.AlignStart,
						TestID:    "beyond-menu",
						Style:     core.Style{Width: core.Pt(140), Height: core.Pt(120)},
						Children: []core.Node{
							core.View{Role: core.RoleButton, Label: "Menu 1", OnPress: func(core.PressEvent) {},
								Style: core.Style{Position: core.Absolute, Top: core.Pt(70), Width: core.Pt(120), Height: core.Pt(28), ZIndex: 5}},
							core.View{Role: core.RoleButton, Label: "Menu 2", OnPress: func(core.PressEvent) {},
								Style: core.Style{Position: core.Absolute, Top: core.Pt(10), Width: core.Pt(120), Height: core.Pt(28)}},
						},
					}
				}},
				core.Show{When: modalOpen.Get, Then: func(*core.Scope) core.Node {
					return core.Modal{Children: []core.Node{
						core.View{Role: core.RoleButton, Label: "Modal Action", OnPress: func(core.PressEvent) {}, Style: core.Style{Width: core.Pt(100), Height: core.Pt(30)}},
					}}
				}},
			},
		}
	}, Options{Width: 300, Height: 240})
	defer ev.Close()

	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFront:"), objc.ID(0))

	find := func(id string) *view {
		for _, v := range ev.s.views {
			if v != nil && v.viewProps().TestID == id {
				return v
			}
		}
		return nil
	}
	if !pumpAppUntil(func() bool { return find("last") != nil && find("root-after") != nil }, 3*time.Second) {
		t.Fatal("views did not mount")
	}

	group := find("group")
	root := find("root")
	if clipped && group.content == group.native {
		t.Fatal("expected clipped group to allocate a separate child holder v.content")
	}
	if len(ev.s.treeOrders[group]) == 0 || len(ev.s.treeOrders[root]) == 0 {
		t.Fatalf("expected treeOrders on group (%d) and root (%d)", len(ev.s.treeOrders[group]), len(ev.s.treeOrders[root]))
	}

	wantGroup := []string{
		"AXButton:First",
		"AXButton:Wrap A",
		"AXStaticText:Wrap B",
		"AXTextField:Query",
		"AXButton:Buy now",
		"AXButton:Last",
	}
	checkAXChildrenQueries(t, "stacked group", group.native, wantGroup)

	// Window-level children and navigation order must also keep Controls before After Group
	// despite root being an ignored view (!axElement) and After Group sitting at Top=10 with ZIndex=-5.
	wantRoot := []string{"AXGroup:Controls", "AXButton:After Group"}
	checkAXChildrenQueries(t, "stacked surface", ev.s.native, wantRoot)
	winNav := axDescribeList(window.Send(selAccessibilityChildrenInNavigationOrder))
	idxControls := slices.Index(winNav, "AXGroup:Controls")
	idxAfter := slices.Index(winNav, "AXButton:After Group")
	if idxControls < 0 || idxAfter < 0 || idxControls >= idxAfter {
		t.Fatalf("window accessibilityChildrenInNavigationOrder = %v, want AXGroup:Controls before AXButton:After Group", winNav)
	}

	// Open a BeyondWindow anchored overlay panel: root's treeOrders now includes the panel's view,
	// while root's in-window AX children must still stay in tree order and the panel's own window
	// must report Menu 1 before Menu 2 despite Menu 1 sitting lower at Top=70 with ZIndex=5.
	post.Post(func() { overlayOpen.Set(true) })
	if !pumpAppUntil(func() bool {
		m := find("beyond-menu")
		return m != nil && overlayPanelOf(m) != nil
	}, 3*time.Second) {
		t.Fatal("BeyondWindow overlay panel did not open")
	}
	checkAXChildrenQueries(t, "surface with BeyondWindow panel open", ev.s.native, wantRoot)
	panel := overlayPanelOf(find("beyond-menu")).panel
	wantMenu := []string{"AXButton:Menu 1", "AXButton:Menu 2"}
	if got := axDescribeList(panel.Send(selAccessibilityChildren)); !slices.Equal(got, wantMenu) {
		t.Fatalf("panel accessibilityChildren = %v, want %v", got, wantMenu)
	}
	if got := axDescribeList(panel.Send(selAccessibilityChildrenInNavigationOrder)); !slices.Equal(got, wantMenu) {
		t.Fatalf("panel accessibilityChildrenInNavigationOrder = %v, want %v", got, wantMenu)
	}
	post.Post(func() { overlayOpen.Set(false) })
	if !pumpAppUntil(func() bool { return find("beyond-menu") == nil }, 3*time.Second) {
		t.Fatal("BeyondWindow overlay panel did not close")
	}

	// Opening a modal covers the ZIndex siblings; closing it restores them in tree order.
	post.Post(func() { modalOpen.Set(true) })
	if !pumpAppUntil(func() bool { return findAX(window, axIs("AXButton", "Modal Action")) != 0 }, 3*time.Second) {
		t.Fatal("modal did not appear in accessibility tree")
	}
	if findAX(window, axIs("AXButton", "First")) != 0 || findAX(window, axIs("AXButton", "After Group")) != 0 {
		t.Fatal("modal-covered ZIndex views remained visible to VoiceOver")
	}
	post.Post(func() { modalOpen.Set(false) })
	if !pumpAppUntil(func() bool { return findAX(window, axIs("AXButton", "Modal Action")) == 0 }, 3*time.Second) {
		t.Fatal("modal did not leave accessibility tree")
	}
	checkAXChildrenQueries(t, "after modal close", group.native, wantGroup)

	// Clearing ZIndex removes ItemTreeOrder (nil payload) and preserves logical order.
	post.Post(func() { stacked.Set(false) })
	if !pumpAppUntil(func() bool {
		return len(ev.s.treeOrders[group]) == 0 && len(ev.s.treeOrders[root]) == 0
	}, 3*time.Second) {
		t.Fatal("clearing ZIndex did not clear s.treeOrders")
	}
	checkAXChildrenQueries(t, "cleared ItemTreeOrder group", group.native, wantGroup)
	checkAXChildrenQueries(t, "cleared ItemTreeOrder surface", ev.s.native, wantRoot)
}

type testPinnedScrollbar struct{}

func (testPinnedScrollbar) Scrollbar(*core.Scope, *core.Ref, bool) core.Node {
	return core.View{}
}

// TestAccessibilityScrollAndListFollowTreeOrder verifies that Scroll views
// with ZIndex-reordered children and core.List views with recycled row cells,
// sticky headers, and optional pinned scrollbar hosts report their
// accessibilityChildren, accessibilityChildrenInNavigationOrder, and
// FocusScope Tab order in logical tree order, omit hidden spare cells, and
// keep AXScrollBar at the end.
func TestAccessibilityScrollAndListFollowTreeOrder(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		t.Run(fmt.Sprint("pinned_bar_", pinned), func(t *testing.T) {
			onMain(func() { accessibilityScrollAndListFollowTreeOrder(t, pinned) })
		})
	}
}

func accessibilityScrollAndListFollowTreeOrder(t *testing.T, pinned bool) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))

	window := objc.ID(classWindow).Send(selAlloc).Send(
		sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(200, 400, 240, 400), uint(0), uint(2), false,
	)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()

	var list core.Ref
	var post *core.Scope
	ev := NewView(func(cx *core.Scope) core.Node {
		post = cx
		if pinned {
			cx.SetScrollbars(testPinnedScrollbar{})
		}
		return core.View{
			FocusScope: true,
			Style:      core.Style{Width: core.Pt(240), Height: core.Pt(400)},
			Children: []core.Node{
				core.Scroll{
					TestID: "z-scroll",
					Style:  core.Style{Width: core.Pt(240), Height: core.Pt(80)},
					Children: []core.Node{
						core.View{
							Style: core.Style{Width: core.Pt(240), Height: core.Pt(160)},
							Children: []core.Node{
								core.View{Role: core.RoleButton, Label: "Card 1", OnPress: func(core.PressEvent) {},
									Style: core.Style{Position: core.Absolute, Top: core.Pt(90), Width: core.Pt(100), Height: core.Pt(30), ZIndex: 4}},
								core.View{Role: core.RoleButton, Label: "Card 2", OnPress: func(core.PressEvent) {},
									Style: core.Style{Position: core.Absolute, Top: core.Pt(10), Width: core.Pt(100), Height: core.Pt(30), ZIndex: -2}},
							},
						},
					},
				},
				core.List{
					Ref:                 &list,
					TestID:              "recycled-list",
					Style:               core.Style{Width: core.Pt(240), Height: core.Pt(320)},
					EstimatedSize:       50,
					StickyHeaderIndices: []int{0, 34},
					Count:               func() int { return 100 },
					Row: func(_ *core.Scope, row core.ListRow) core.Node {
						return core.View{
							Role:    core.RoleButton,
							Style:   core.Style{Height: core.Pt(50)},
							OnPress: func(core.PressEvent) {},
							LabelFunc: func() string {
								return fmt.Sprint("row-", row.Index())
							},
							TestIDFunc: func() string {
								return fmt.Sprint("row-", row.Index())
							},
						}
					},
				},
			},
		}
	}, Options{Width: 240, Height: 400})
	defer ev.Close()

	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFront:"), objc.ID(0))

	find := func(id string) *view {
		for _, v := range ev.s.views {
			if v != nil && v.viewProps().TestID == id {
				return v
			}
		}
		return nil
	}
	if !pumpAppUntil(func() bool { return find("z-scroll") != nil && find("row-5") != nil }, 3*time.Second) {
		t.Fatal("scroll and list did not mount")
	}

	// 1. Scroll view with ZIndex children inside an ignored content wrapper + trailing AXScrollBar.
	zScroll := find("z-scroll")
	checkAXChildrenQueries(t, "Scroll with ZIndex children", zScroll.native, []string{
		"AXButton:Card 1",
		"AXButton:Card 2",
		"AXScrollBar:",
	})

	// 2. Recycled core.List with sticky headers: scroll across ranges so cells are reused out of creation order,
	// then stop at 36*50+15 (1815pt) where row-36's top (1800pt) sits 15pt above sticky header row-34 (pinned at 1815pt).
	for _, y := range []core.Points{500, 2000, 1815} {
		targetRow := int(y) / 50
		post.Post(func() { list.ScrollTo(core.Point{Y: y}, false) })
		if !pumpAppUntil(func() bool {
			return find(fmt.Sprint("row-", targetRow)) != nil && find(fmt.Sprint("row-", targetRow+5)) != nil
		}, 3*time.Second) {
			t.Fatalf("list scroll to y=%v did not mount target rows", y)
		}
	}
	if !pumpAppUntil(func() bool { return find("row-34") != nil && find("row-36") != nil && find("row-41") != nil }, 3*time.Second) {
		t.Fatal("expected sticky row-34 and rows 36..41 mounted at y=1815")
	}

	listView := find("recycled-list")
	if len(ev.s.treeOrders[listView]) == 0 {
		t.Fatal("expected non-empty ItemTreeOrder on recycled list")
	}
	if pinned {
		hasPinned := false
		for _, sub := range apple.Subviews(listView.native) {
			if c := views[sub]; c != nil && c.up == listView && c.pinnedBar {
				hasPinned = true
				break
			}
		}
		if !hasPinned {
			t.Fatal("expected pinned scrollbar host lifted into listView.native")
		}
	}

	// Verify FocusScope Tab and Shift+Tab across the recycled rows even when a pinned scrollbar host is present.
	find("row-37").focus()
	for _, step := range []struct {
		back bool
		want string
	}{{false, "row-38"}, {false, "row-39"}, {true, "row-38"}, {true, "row-37"}, {true, "row-36"}} {
		if !ev.s.tab(ev.s.firstResponder(), step.back) {
			t.Fatalf("Tab(back=%v) stopped before %s", step.back, step.want)
		}
		gotFocus := ""
		if v := views[ev.s.firstResponder()]; v != nil {
			gotFocus = v.viewProps().TestID
		}
		if gotFocus != step.want {
			t.Fatalf("Tab(back=%v) landed on %q, want %q", step.back, gotFocus, step.want)
		}
	}

	// Verify all four AX child queries return visible rows in strictly ascending row index order
	// with sticky header row-34 ahead of row-36, no hidden spare cells, and AXScrollBar last.
	got := axDescribeList(listView.native.Send(selAccessibilityChildren))
	if len(got) < 4 || got[len(got)-1] != "AXScrollBar:" {
		t.Fatalf("recycled list accessibilityChildren = %v, want trailing AXScrollBar:", got)
	}
	rows := got[:len(got)-1]
	prevIdx := -1
	sawSticky34, sawRow36 := false, false
	for _, item := range rows {
		numStr, ok := strings.CutPrefix(item, "AXButton:row-")
		if !ok {
			t.Fatalf("unexpected non-row item %q in %v", item, got)
		}
		idx, err := strconv.Atoi(numStr)
		if err != nil {
			t.Fatalf("invalid row label %q: %v", item, err)
		}
		if idx <= prevIdx {
			t.Fatalf("rows out of logical order: %v (row %d after row %d)", rows, idx, prevIdx)
		}
		if idx == 34 {
			sawSticky34 = true
		}
		if idx == 36 {
			sawRow36 = true
		}
		prevIdx = idx
	}
	if !sawSticky34 || !sawRow36 {
		t.Fatalf("expected sticky row-34 and row-36 in %v", rows)
	}
	checkAXChildrenQueries(t, "recycled list with sticky header", listView.native, got)
}
