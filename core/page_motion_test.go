package core

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func motionStack(t *testing.T, env Environment, animation ScreenAnimation) (*host, *Signal[bool], *[]string) {
	var pushed *Signal[bool]
	var events []string
	record := func(phase string) func(ScreenTransitionEvent) {
		return func(e ScreenTransitionEvent) {
			event := phase
			if e.Closing {
				event = "pop " + phase
			}
			events = append(events, event)
		}
	}
	hero := func(id string, x, width Points) View {
		return View{TestID: id, MatchID: "card", Style: Style{Position: Absolute, Left: Pt(x), Top: Pt(10), Width: Pt(width), Height: Pt(40)}}
	}
	h := newPhone(t, env, func(cx *Scope) Node {
		pushed = NewSignal(cx, false)
		return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{TestID: "main", Children: []Node{hero("source", 10, 80)}},
			Show{When: pushed.Get, Then: func(*Scope) Node {
				return Screen{TestID: "detail", Animation: animation, OnTransitionStart: record("start"), OnTransitionEnd: record("end"), OnGestureCancel: record("cancel"), Children: []Node{hero("destination", 50, 160)}}
			}},
		}}
	})
	h.commit()
	if len(events) != 0 {
		t.Fatalf("initial mount sent %v", events)
	}
	return h, pushed, &events
}

func lookupNode(h *host, testID string) *node {
	for _, n := range h.tree.nodes {
		if n != nil && !n.deleted && n.props.TestID == testID {
			return n
		}
	}
	return nil
}

func finishPage(t *testing.T, h *host, b *driver.MountBatch) *driver.MountBatch {
	t.Helper()
	for _, it := range b.Items {
		for _, op := range it.Animation() {
			if op.Kind == driver.AnimStart {
				h.tree.Dispatch(driver.Event{Kind: driver.EventAnimation, Count: op.ID, Finished: true})
				return h.commit()
			}
		}
	}
	t.Fatal("no page animation")
	return nil
}

func TestScreenSharedMatchesMountedPagesBothWays(t *testing.T) {
	h, pushed, events := motionStack(t, Environment{OS: OSWindows}, ScreenShared)
	pushed.Set(true)
	b := h.commit()
	page, hero := h.find("detail"), h.find("destination")
	if page.anim == nil || page.anim.page == nil || page.anim.page.Opacity == nil || hero.anim == nil || hero.anim.page == nil || hero.anim.page.ScaleX == nil || hero.anim.page.TranslateX == nil {
		t.Fatal("missing page fade or matched view motion")
	}
	if !slices.Equal(*events, []string{"start"}) {
		t.Fatal(*events)
	}
	// Inspect what reaches the platform before the first frame advances.
	clock := driver.NewAnimator(func(driver.Event) {})
	for _, item := range b.Items {
		clock.Apply(item.Animation())
	}
	clock.Step(0)
	var first driver.AnimatedValues
	clock.Changed(func(id NodeID, values driver.AnimatedValues) {
		if id == hero.id {
			first = values
		}
	})
	if first.TranslateX != -80 || first.ScaleX != 0.5 || first.ScaleY != 1 {
		t.Fatalf("first frame does not match the source card: %+v", first)
	}
	finishPage(t, h, b)
	if page.anim.page != nil || hero.anim.page != nil || len(h.tree.pageMotions) != 0 {
		t.Fatal("animation bindings survived completion")
	}
	pushed.Set(false)
	b = h.commit()
	main, source := h.find("main"), h.find("source")
	if page.deleted || h.find("detail") != page || page.anim == nil || page.anim.page == nil || page.anim.page.Opacity == nil {
		t.Fatal("pop did not retain and fade out the leaving page")
	}
	if main.screen.hidden || (main.anim != nil && main.anim.page != nil) {
		t.Fatal("pop hid or double-faded the uncovered page below")
	}
	if source.anim == nil || source.anim.page == nil || source.anim.page.ScaleX == nil || source.anim.page.TranslateX == nil {
		t.Fatal("pop did not fly the matched view back")
	}
	if hero.anim == nil || hero.anim.page == nil || hero.anim.page.Opacity == nil {
		t.Fatal("pop did not hide the matched counterpart on the leaving page")
	}
	popFirst := firstFrame(b)
	if popFirst[page.id].Opacity != 1 || popFirst[hero.id].Opacity != 0 {
		t.Fatalf("pop first frame opacities: page=%v hero=%v, want 1 and 0", popFirst[page.id].Opacity, popFirst[hero.id].Opacity)
	}
	if popFirst[source.id].TranslateX != 80 || popFirst[source.id].ScaleX != 2 || popFirst[source.id].ScaleY != 1 {
		t.Fatalf("pop first frame does not match destination card: %+v", popFirst[source.id])
	}
	endBatch := finishPage(t, h, b)
	if !page.deleted || !hero.deleted || lookupNode(h, "detail") != nil || h.tree.nodes[page.id] != nil || h.tree.discardedScreens != 0 {
		t.Fatal("leaving page nodes survived pop completion")
	}
	if !batchDeletes(endBatch, page.id) || !batchDeletes(endBatch, hero.id) {
		t.Fatal("pop completion did not emit ItemDelete for the leaving page")
	}
	if !slices.Equal(*events, []string{"start", "end", "pop start", "pop end"}) {
		t.Fatal(*events)
	}
}

func TestScreenSharedInterruptedByPop(t *testing.T) {
	h, pushed, events := motionStack(t, Environment{OS: OSAndroid}, ScreenShared)
	pushed.Set(true)
	push := h.commit()
	pushed.Set(false)
	pop := h.commit()
	finishPage(t, h, push)
	if !slices.Equal(*events, []string{"start", "end", "pop start"}) || len(h.tree.pageMotions) != 1 {
		t.Fatalf("stale completion disturbed the pop: %v", *events)
	}
	finishPage(t, h, pop)
	if !slices.Equal(*events, []string{"start", "end", "pop start", "pop end"}) || len(h.tree.pageMotions) != 0 {
		t.Fatalf("pop ended incorrectly: %v", *events)
	}
}

func TestScreenTransitionWithoutMotion(t *testing.T) {
	for _, env := range []Environment{{OS: OSWindows, ReduceMotion: true}, phone} {
		animation := ScreenShared
		if !env.ReduceMotion {
			animation = ScreenNone
		}
		h, pushed, events := motionStack(t, env, animation)
		pushed.Set(true)
		h.commit()
		if !slices.Equal(*events, []string{"start", "end"}) || len(h.tree.pageMotions) != 0 {
			t.Fatalf("events %v", *events)
		}
	}
}

func TestScreenTransitionNativeEndAndGestureCancellation(t *testing.T) {
	h, pushed, events := motionStack(t, phone, ScreenShared)
	pushed.Set(true)
	b := h.commit()
	var request uint32
	for _, it := range b.Items {
		if it.Kind == driver.ItemScreen && it.Count != 0 {
			request = it.Count
		}
	}
	if request == 0 {
		t.Fatal("missing native completion request")
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventAnimation, Count: request, Finished: true})
	h.commit()
	for _, kind := range []driver.EventKind{driver.EventBackStarted, driver.EventBackCancelled, driver.EventBackStarted} {
		h.tree.Dispatch(driver.Event{Kind: kind})
		h.commit()
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventBack, ID: h.find("detail").id})
	h.commit()
	want := []string{"start", "end", "pop start", "pop cancel", "pop start", "pop end"}
	if !slices.Equal(*events, want) || len(h.tree.pageMotions) != 0 {
		t.Fatalf("events %v, want %v", *events, want)
	}
}

func heroPage(pushed *Signal[bool], source Node) Node {
	return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
		Screen{TestID: "main", Children: []Node{source}},
		Show{When: pushed.Get, Then: func(*Scope) Node {
			return Screen{TestID: "detail", Animation: ScreenShared, Children: []Node{
				View{TestID: "destination", MatchID: "card", Style: Style{Position: Absolute, Left: Pt(50), Top: Pt(10), Width: Pt(160), Height: Pt(40)}},
			}}
		}},
	}}
}

func TestScreenSharedSkipsASourceScrolledOutOfView(t *testing.T) {
	var pushed *Signal[bool]
	h := newPhone(t, Environment{OS: OSWindows}, func(cx *Scope) Node {
		pushed = NewSignal(cx, false)
		return heroPage(pushed, Scroll{TestID: "scroll", Style: Style{Width: Pt(300), Height: Pt(200)}, Children: []Node{
			View{Style: Style{Height: Pt(400), FlexShrink: NoShrink}},
			View{TestID: "source", MatchID: "card", Style: Style{Width: Pt(80), Height: Pt(40), FlexShrink: NoShrink}},
		}})
	})
	h.commit()
	if b := h.tree.surfaceBounds(h.find("source")); b.Origin.Y < 200 {
		t.Fatalf("source shows at y %v, want it scrolled out of view", b.Origin.Y)
	}
	pushed.Set(true)
	h.commit()
	hero := h.find("destination")
	if hero.anim != nil && hero.anim.page != nil {
		t.Fatalf("a hero whose source is scrolled out of view flew: %+v", hero.anim.page)
	}
}

func TestScreenSharedSkipsAHeroScrolledOutOfThePoppedPage(t *testing.T) {
	var pushed *Signal[bool]
	h := newPhone(t, Environment{OS: OSWindows}, func(cx *Scope) Node {
		pushed = NewSignal(cx, false)
		return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{TestID: "main", Children: []Node{
				View{TestID: "source", MatchID: "card", Style: Style{Position: Absolute, Left: Pt(10), Top: Pt(10), Width: Pt(80), Height: Pt(40)}},
			}},
			Show{When: pushed.Get, Then: func(*Scope) Node {
				return Screen{TestID: "detail", Animation: ScreenShared, Children: []Node{
					Scroll{TestID: "scroll", Style: Style{Width: Pt(300), Height: Pt(200)}, Children: []Node{
						View{Style: Style{Height: Pt(400), FlexShrink: NoShrink}},
						View{TestID: "destination", MatchID: "card", Style: Style{Width: Pt(160), Height: Pt(40), FlexShrink: NoShrink}},
					}},
				}}
			}},
		}}
	})
	h.commit()
	pushed.Set(true)
	finishPage(t, h, h.commit())
	if b := h.tree.surfaceBounds(h.find("destination")); b.Origin.Y < 200 {
		t.Fatalf("destination shows at y %v, want it scrolled out of view", b.Origin.Y)
	}
	pushed.Set(false)
	h.commit()
	if source := h.find("source"); source.anim != nil && source.anim.page != nil {
		t.Fatalf("the source flew back into a hero scrolled out of view: %+v", source.anim.page)
	}
}

func TestScreenFadeFadesThePageWithoutSharedMotion(t *testing.T) {
	h, pushed, events := motionStack(t, Environment{OS: OSWindows}, ScreenFade)
	pushed.Set(true)
	b := h.commit()
	page, hero := h.find("detail"), h.find("destination")
	if page.anim == nil || page.anim.page == nil || page.anim.page.Opacity == nil {
		t.Fatal("a ScreenFade page did not fade")
	}
	if hero.anim != nil && hero.anim.page != nil {
		t.Fatal("a ScreenFade page moved matched views")
	}
	finishPage(t, h, b)
	if !slices.Equal(*events, []string{"start", "end"}) {
		t.Fatal(*events)
	}
	pushed.Set(false)
	b = h.commit()
	main, source := h.find("main"), h.find("source")
	if page.deleted || h.find("detail") != page || page.anim == nil || page.anim.page == nil || page.anim.page.Opacity == nil {
		t.Fatal("a ScreenFade pop did not retain and fade out the leaving page")
	}
	if main.screen.hidden || (main.anim != nil && main.anim.page != nil) {
		t.Fatal("a ScreenFade pop hid or moved the page below")
	}
	if (hero.anim != nil && hero.anim.page != nil) || (source.anim != nil && source.anim.page != nil) {
		t.Fatal("a ScreenFade pop moved matched views")
	}
	if got := firstFrame(b)[page.id].Opacity; got != 1 {
		t.Fatalf("leaving page starts at opacity %v, want 1", got)
	}
	endBatch := finishPage(t, h, b)
	if !page.deleted || lookupNode(h, "detail") != nil || h.tree.nodes[page.id] != nil || !batchDeletes(endBatch, page.id) {
		t.Fatal("a ScreenFade pop did not delete the leaving page when it ended")
	}
	if !slices.Equal(*events, []string{"start", "end", "pop start", "pop end"}) {
		t.Fatal(*events)
	}
}

func TestScreenSharedSkipsASourceOutOfAnOuterOrHorizontalScroll(t *testing.T) {
	cases := map[string]Node{
		// The source shows in its own horizontal scroll, which the outer scroll hides.
		"outer": Scroll{TestID: "scroll", Style: Style{Width: Pt(300), Height: Pt(200)}, Children: []Node{
			View{Style: Style{Height: Pt(400), FlexShrink: NoShrink}},
			Scroll{Horizontal: true, Style: Style{Width: Pt(300), Height: Pt(40), FlexShrink: NoShrink}, Children: []Node{
				View{TestID: "source", MatchID: "card", Style: Style{Width: Pt(80), Height: Pt(40), FlexShrink: NoShrink}},
			}},
		}},
		"horizontal": Scroll{TestID: "scroll", Horizontal: true, Style: Style{Width: Pt(300), Height: Pt(40)}, Children: []Node{
			View{Style: Style{Width: Pt(400), FlexShrink: NoShrink}},
			View{TestID: "source", MatchID: "card", Style: Style{Width: Pt(80), Height: Pt(40), FlexShrink: NoShrink}},
		}},
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			var pushed *Signal[bool]
			h := newPhone(t, Environment{OS: OSWindows}, func(cx *Scope) Node {
				pushed = NewSignal(cx, false)
				return heroPage(pushed, source)
			})
			h.commit()
			pushed.Set(true)
			h.commit()
			if hero := h.find("destination"); hero.anim != nil && hero.anim.page != nil {
				t.Fatalf("a hero whose source is scrolled out of view flew: %+v", hero.anim.page)
			}
		})
	}
}

func TestScreenFadeLeavesANativeIOSPageToUIKit(t *testing.T) {
	h, pushed, _ := motionStack(t, phone, ScreenFade)
	pushed.Set(true)
	h.commit()
	if page := h.find("detail"); page.anim != nil && page.anim.page != nil && page.anim.page.Opacity != nil {
		t.Fatal("the core faded a page that UIKit already fades")
	}
}

// firstFrame reports the values each view bound in b shows before the first frame advances.
func firstFrame(b *driver.MountBatch) map[NodeID]driver.AnimatedValues {
	clock := driver.NewAnimator(func(driver.Event) {})
	for _, item := range b.Items {
		clock.Apply(item.Animation())
	}
	clock.Step(0)
	out := map[NodeID]driver.AnimatedValues{}
	clock.Changed(func(id NodeID, values driver.AnimatedValues) { out[id] = values })
	return out
}

func TestScreenDefaultSlidesAPushedPageOverTheOneUnder(t *testing.T) {
	for _, animation := range []ScreenAnimation{ScreenDefault, ScreenSlide} {
		h, pushed, events := motionStack(t, Environment{OS: OSWindows}, animation)
		pushed.Set(true)
		b := h.commit()
		page, main := h.find("detail"), h.find("main")
		if page.anim == nil || page.anim.page == nil || page.anim.page.TranslateX == nil || page.anim.page.Opacity != nil {
			t.Fatalf("%v: the pushed page did not slide", animation)
		}
		if main.screen.hidden {
			t.Fatalf("%v: the page underneath hid before the slide ended", animation)
		}
		first := firstFrame(b)
		if got := first[page.id].TranslateX; got != 300 {
			t.Fatalf("%v: the pushed page starts at %v, want the stack's width, 300", animation, got)
		}
		if got := first[main.id].TranslateX; got != 0 {
			t.Fatalf("%v: the page underneath starts at %v, want 0", animation, got)
		}
		finishPage(t, h, b)
		if !main.screen.hidden || page.anim.page != nil || main.anim.page != nil || len(h.tree.pageMotions) != 0 {
			t.Fatalf("%v: the slide did not let go of the pages when it ended", animation)
		}
		if !slices.Equal(*events, []string{"start", "end"}) {
			t.Fatalf("%v: %v", animation, *events)
		}
		// Pop slides the leaving page out to the trailing edge over 300 ms while the page below slides back from -slideUnder*width -> 0.
		pushed.Set(false)
		popBatch := h.commit()
		if page.deleted || page.screen.hidden || h.find("detail") != page || batchDeletes(popBatch, page.id) {
			t.Fatalf("%v: pop deleted or hid the leaving page before its slide ended", animation)
		}
		if page.anim == nil || page.anim.page == nil || page.anim.page.TranslateX == nil || page.anim.page.Opacity != nil {
			t.Fatalf("%v: pop did not slide the leaving page cleanly", animation)
		}
		if main.screen.hidden || main.anim == nil || main.anim.page == nil || main.anim.page.TranslateX == nil || main.anim.page.Opacity != nil {
			t.Fatalf("%v: pop did not slide uncovered page back cleanly", animation)
		}
		popFirst := firstFrame(popBatch)
		if got := popFirst[page.id].TranslateX; got != 0 {
			t.Fatalf("%v: pop leaving page starts at %v, want 0", animation, got)
		}
		if got := popFirst[main.id].TranslateX; got != -75 {
			t.Fatalf("%v: pop uncovered page starts at %v, want -75", animation, got)
		}
		mid, done299 := stepFrame(popBatch, 299*time.Millisecond)
		if done299 || mid[page.id].TranslateX <= 0 || mid[page.id].TranslateX >= 300 || mid[main.id].TranslateX <= -75 || mid[main.id].TranslateX >= 0 {
			t.Fatalf("%v: pop slide at 299ms done=%v leaving=%v main=%v", animation, done299, mid[page.id].TranslateX, mid[main.id].TranslateX)
		}
		at300, done300 := stepFrame(popBatch, 300*time.Millisecond)
		if !done300 || at300[page.id].TranslateX != 300 || at300[main.id].TranslateX != 0 {
			t.Fatalf("%v: pop slide at 300ms done=%v leaving=%v main=%v, want true, 300, 0", animation, done300, at300[page.id].TranslateX, at300[main.id].TranslateX)
		}
		endBatch := finishPage(t, h, popBatch)
		if !page.deleted || lookupNode(h, "detail") != nil || h.tree.nodes[page.id] != nil || h.tree.discardedScreens != 0 || !batchDeletes(endBatch, page.id) {
			t.Fatalf("%v: pop did not delete the leaving page on completion", animation)
		}
		if main.anim.page != nil || !slices.Equal(*events, []string{"start", "end", "pop start", "pop end"}) || len(h.tree.pageMotions) != 0 {
			t.Fatalf("%v: pop %v", animation, *events)
		}
	}
}

func TestScreenSlideComesFromTheLeftInRightToLeft(t *testing.T) {
	var pushed *Signal[bool]
	h := newPhone(t, Environment{OS: OSAndroid}, func(cx *Scope) Node {
		pushed = NewSignal(cx, false)
		return Stack{Style: Style{FlexGrow: 1, LayoutDirection: DirectionRTL}, Children: []Node{
			Screen{TestID: "main"},
			Show{When: pushed.Get, Then: func(*Scope) Node { return Screen{TestID: "detail"} }},
		}}
	})
	h.commit()
	pushed.Set(true)
	pushBatch := h.commit()
	detail, main := h.find("detail"), h.find("main")
	first := firstFrame(pushBatch)
	if got := first[detail.id].TranslateX; got != -300 {
		t.Fatalf("the pushed page starts at %v, want -300", got)
	}
	if got := first[main.id].TranslateX; got != 0 {
		t.Fatalf("the page underneath starts at %v, want 0", got)
	}
	finishPage(t, h, pushBatch)

	pushed.Set(false)
	popBatch := h.commit()
	popFirst := firstFrame(popBatch)
	if got := popFirst[detail.id].TranslateX; got != 0 {
		t.Fatalf("RTL pop leaving page starts at %v, want 0", got)
	}
	if got := popFirst[main.id].TranslateX; got != 75 {
		t.Fatalf("RTL pop uncovered page starts at %v, want 75", got)
	}
	at300, done := stepFrame(popBatch, 300*time.Millisecond)
	if !done || at300[detail.id].TranslateX != -300 || at300[main.id].TranslateX != 0 {
		t.Fatalf("RTL pop at 300ms done=%v detail=%v main=%v, want true, -300, 0", done, at300[detail.id].TranslateX, at300[main.id].TranslateX)
	}
	finishPage(t, h, popBatch)
	if !detail.deleted || lookupNode(h, "detail") != nil {
		t.Fatal("RTL pop did not delete leaving page after completion")
	}
}

func TestScreenSlideLeavesIOSToUIKitAndReducedMotion(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  Environment
		anim ScreenAnimation
	}{
		{"ios-native", phone, ScreenDefault},
		{"ios-headless", Environment{OS: OSIOS}, ScreenDefault},
		{"reduced-motion", Environment{OS: OSWindows, ReduceMotion: true}, ScreenDefault},
		{"screen-none", Environment{OS: OSWindows}, ScreenNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, pushed, events := motionStack(t, tc.env, tc.anim)
			pushed.Set(true)
			pushBatch := h.commit()
			page := h.find("detail")
			if page.anim != nil && page.anim.page != nil {
				t.Fatalf("the core slid a page on %s", tc.name)
			}
			if !h.find("main").screen.hidden {
				t.Fatalf("the page underneath stayed on %s", tc.name)
			}
			if tc.env.OS == OSIOS {
				for _, it := range pushBatch.Items {
					if it.Kind == driver.ItemScreen && it.Count != 0 {
						h.tree.Dispatch(driver.Event{Kind: driver.EventAnimation, Count: it.Count, Finished: true})
						h.commit()
					}
				}
			} else if !slices.Equal(*events, []string{"start", "end"}) {
				t.Fatalf("the push did not end at once: %v", *events)
			}
			*events = nil
			pushed.Set(false)
			popBatch := h.commit()
			if !page.deleted || lookupNode(h, "detail") != nil || h.tree.discardedScreens != 0 || !batchDeletes(popBatch, page.id) {
				t.Fatalf("%s retained the popped page in core", tc.name)
			}
			if tc.env.OS != OSIOS && (!slices.Equal(*events, []string{"pop start", "pop end"}) || len(h.tree.pageMotions) != 0) {
				t.Fatalf("%s pop events = %v motions = %d", tc.name, *events, len(h.tree.pageMotions))
			}
		})
	}
}

func TestAPushedFadeCrossFadesOverThePageUnder(t *testing.T) {
	for _, animation := range []ScreenAnimation{ScreenFade, ScreenShared} {
		h, pushed, _ := motionStack(t, Environment{OS: OSLinux}, animation)
		pushed.Set(true)
		b := h.commit()
		main, source := h.find("main"), h.find("source")
		if main.screen.hidden {
			t.Fatalf("%v: the page underneath hid before the fade ended", animation)
		}
		if main.anim != nil && main.anim.page != nil {
			t.Fatalf("%v: the page underneath moved", animation)
		}
		hidden := source.anim != nil && source.anim.page != nil && source.anim.page.Opacity != nil
		if hidden != (animation == ScreenShared) {
			t.Fatalf("%v: the source under the page hid: %v", animation, hidden)
		}
		finishPage(t, h, b)
		if !main.screen.hidden || (source.anim != nil && source.anim.page != nil) {
			t.Fatalf("%v: the fade did not let go of the page underneath", animation)
		}
	}
}

func TestThePageUnderAPushTakesNoInput(t *testing.T) {
	h, pushed, _ := motionStack(t, Environment{OS: OSWindows}, ScreenDefault)
	pushed.Set(true)
	b := h.commit()
	main := h.find("main")
	if main.screen.hidden || main.style.PointerEvents != PointerEventsNone {
		t.Fatalf("the page underneath shows %v with pointer events %v, want shown without them", !main.screen.hidden, main.style.PointerEvents)
	}
	finishPage(t, h, b)
	if main.style.PointerEvents == PointerEventsNone {
		t.Fatal("the page underneath kept its pointer events off after the slide")
	}
}

func batchDeletes(b *driver.MountBatch, id NodeID) bool {
	for _, it := range b.Items {
		if it.Kind == driver.ItemDelete && it.ID == id {
			return true
		}
	}
	return false
}

func stepFrame(b *driver.MountBatch, dt time.Duration) (map[NodeID]driver.AnimatedValues, bool) {
	finished := false
	clock := driver.NewAnimator(func(ev driver.Event) {
		if ev.Finished {
			finished = true
		}
	})
	for _, item := range b.Items {
		clock.Apply(item.Animation())
	}
	clock.Step(0)
	clock.Step(dt)
	out := map[NodeID]driver.AnimatedValues{}
	clock.Changed(func(id NodeID, values driver.AnimatedValues) { out[id] = values })
	return out, finished
}

func TestPoppedPageAnimatesOnBackNavigationAndInteractiveSwipeSkipsMotion(t *testing.T) {
	// 1. Back navigation removing a route through OnDismiss (as base.Nav does).
	for _, animation := range []ScreenAnimation{ScreenDefault, ScreenFade, ScreenShared} {
		var routes *Signal[[]string]
		var events []string
		h := newPhone(t, Environment{OS: OSMacOS}, func(cx *Scope) Node {
			routes = NewSignalFunc(cx, []string{"home", "detail"}, nil)
			return Stack{TestID: "stack", Style: Style{FlexGrow: 1}, Children: []Node{
				Each(routes.Get, func(r string) string { return r }, func(_ *Scope, r func() string, _ func() int) Node {
					name := r()
					x, w := Points(10), Points(80)
					if name == "detail" {
						x, w = 40, 120
					}
					return Screen{
						TestID:    name,
						Animation: animation,
						OnDismiss: func() {
							routes.Update(func(rs []string) []string { return rs[:len(rs)-1] })
						},
						OnTransitionStart: func(e ScreenTransitionEvent) {
							if e.Closing {
								events = append(events, "pop start")
							}
						},
						OnTransitionEnd: func(e ScreenTransitionEvent) {
							if e.Closing {
								events = append(events, "pop end")
							}
						},
						Children: []Node{
							View{TestID: "hero-" + name, MatchID: "card", Style: Style{Position: Absolute, Left: Pt(x), Top: Pt(10), Width: Pt(w), Height: Pt(40)}},
						},
					}
				}),
			}}
		})
		h.commit()
		detail, home, stack := h.find("detail"), h.find("home"), h.find("stack")
		h.tree.Dispatch(driver.Event{Kind: driver.EventBack})
		popBatch := h.commit()
		if detail.deleted || h.find("detail") != detail {
			t.Fatalf("%v: back navigation deleted leaving page immediately", animation)
		}
		if h.tree.topScreen(stack) != home || h.tree.historyDepth() != 0 {
			t.Fatalf("%v: leaving page remained topScreen or counted in historyDepth=%d", animation, h.tree.historyDepth())
		}
		if !slices.Equal(events, []string{"pop start"}) {
			t.Fatalf("%v: events at pop start = %v", animation, events)
		}
		endBatch := finishPage(t, h, popBatch)
		if !detail.deleted || !batchDeletes(endBatch, detail.id) || lookupNode(h, "detail") != nil || h.tree.discardedScreens != 0 {
			t.Fatalf("%v: back navigation leaving page survived completion", animation)
		}
		if !slices.Equal(events, []string{"pop start", "pop end"}) {
			t.Fatalf("%v: events after completion = %v", animation, events)
		}
	}

	// 2. Raw Stack back navigation where OnDismiss leaves the Screen node mounted: slides out, then hides.
	dismissed := 0
	h := newPhone(t, Environment{OS: OSLinux}, func(*Scope) Node {
		return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{TestID: "main"},
			Screen{TestID: "detail", OnDismiss: func() { dismissed++ }},
		}}
	})
	h.commit()
	detail, main := h.find("detail"), h.find("main")
	h.tree.Dispatch(driver.Event{Kind: driver.EventBack})
	popBatch := h.commit()
	if dismissed != 1 || detail.screen.hidden || detail.anim == nil || detail.anim.page == nil || detail.anim.page.TranslateX == nil {
		t.Fatal("raw Stack pop did not slide out the popped screen")
	}
	if got := firstFrame(popBatch)[main.id].TranslateX; got != -75 {
		t.Fatalf("raw Stack pop main TranslateX = %v, want -75", got)
	}
	finishPage(t, h, popBatch)
	if detail.deleted || !detail.screen.hidden || detail.style.Display != DisplayNone {
		t.Fatalf("raw Stack popped screen after completion: deleted=%v hidden=%v display=%v", detail.deleted, detail.screen.hidden, detail.style.Display)
	}

	// 3. Interactive gesture pop (EventBackStarted -> EventBack) already moved the page, so core deletes it at once.
	var pushed *Signal[bool]
	var gestureEvents []string
	gh := newPhone(t, Environment{OS: OSAndroid, HeaderHeight: 56}, func(cx *Scope) Node {
		pushed = NewSignal(cx, true)
		return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{TestID: "main"},
			Show{When: pushed.Get, Then: func(*Scope) Node {
				return Screen{
					TestID:    "detail",
					OnDismiss: func() { pushed.Set(false) },
					OnTransitionStart: func(e ScreenTransitionEvent) {
						if e.Closing {
							gestureEvents = append(gestureEvents, "pop start")
						}
					},
					OnTransitionEnd: func(e ScreenTransitionEvent) {
						if e.Closing {
							gestureEvents = append(gestureEvents, "pop end")
						}
					},
				}
			}},
		}}
	})
	gh.commit()
	gDetail := gh.find("detail")
	gh.tree.Dispatch(driver.Event{Kind: driver.EventBackStarted})
	gh.commit()
	gh.tree.Dispatch(driver.Event{Kind: driver.EventBack, ID: gDetail.id})
	gb := gh.commit()
	if !gDetail.deleted || !batchDeletes(gb, gDetail.id) || len(gh.tree.pageMotions) != 0 || gh.tree.discardedScreens != 0 {
		t.Fatal("interactive gesture pop still ran an exit pageMotion")
	}
	if !slices.Equal(gestureEvents, []string{"pop start", "pop end"}) {
		t.Fatalf("gesture pop events = %v, want [pop start pop end]", gestureEvents)
	}
}

func TestLeavingPageTakesNoInputAndDropsHoistsImmediately(t *testing.T) {
	var pushed *Signal[bool]
	var sig *Signal[int]
	var homeRef, detailRef, detailForceRef Ref
	var log []string
	effectRuns := 0

	h := newPhone(t, Environment{OS: OSMacOS, Idiom: IdiomDesktop}, func(cx *Scope) Node {
		pushed = NewSignal(cx, false)
		sig = NewSignal(cx, 0)
		return Stack{TestID: "stack", Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{
				TestID: "home",
				Search: &HeaderSearch{Placeholder: "Search home", OnChange: func(s string) { log = append(log, "home-search:"+s) }},
				Children: []Node{
					Func(func(cx *Scope) Node {
						cx.OnKey("k", func() { log = append(log, "home-key") })
						cx.OnBackPress(func() bool { log = append(log, "home-back"); return true })
						return View{
							Ref:        &homeRef,
							TestID:     "home-btn",
							Focusable:  func() bool { return true },
							OnPress:    func(PressEvent) { log = append(log, "home-press") },
							OnAuxClick: func(AuxClickEvent) { log = append(log, "home-aux") },
							Style:      Style{Position: Absolute, Left: Pt(0), Top: Pt(0), Width: Pt(200), Height: Pt(200)},
						}
					}),
				},
			},
			Show{When: pushed.Get, Then: func(cx *Scope) Node {
				cx.Effect(func() {
					_ = sig.Get()
					effectRuns++
				})
				cx.OnKey("k", func() { log = append(log, "detail-key") })
				cx.OnBackPress(func() bool { log = append(log, "detail-back"); return true })
				return Screen{
					TestID: "detail",
					Search: &HeaderSearch{Placeholder: "Search detail", OnChange: func(s string) { log = append(log, "detail-search:"+s) }},
					Children: []Node{
						View{
							Ref:           &detailForceRef,
							TestID:        "detail-btn",
							PointerEvents: PointerEventsOn,
							OnPress:       func(PressEvent) { log = append(log, "detail-press") },
							OnMouseDown:   func(MouseButtonEvent) { log = append(log, "detail-mousedown") },
							OnAuxClick:    func(AuxClickEvent) { log = append(log, "detail-aux") },
							OnWheel:       func(WheelEvent) bool { log = append(log, "detail-wheel"); return true },
							OnKeyDown:     func(KeyEvent) bool { log = append(log, "detail-keydown"); return true },
							Style:         Style{Position: Absolute, Left: Pt(0), Top: Pt(0), Width: Pt(200), Height: Pt(200)},
						},
						Input{
							Ref:      &detailRef,
							TestID:   "detail-input",
							OnChange: func(string) { log = append(log, "detail-input") },
							Style:    Style{Width: Pt(120), Height: Pt(32)},
						},
						Modal{TestID: "detail-modal", Children: []Node{View{TestID: "modal-body"}}},
						Overlay{TestID: "detail-overlay", Children: []Node{View{TestID: "overlay-body"}}},
					},
				}
			}},
		}}
	})
	h.commit()
	pushed.Set(true)
	finishPage(t, h, h.commit())

	detail := h.find("detail")
	detailBtn := h.find("detail-btn")
	detailInput := h.find("detail-input")
	detailModal := h.find("detail-modal")
	detailOverlay := h.find("detail-overlay")
	homeBtn := h.find("home-btn")

	// Focus the input on detail before popping.
	h.tree.Dispatch(driver.Event{Kind: driver.EventFocus, ID: detailInput.id})
	h.commit()
	if h.tree.focus != detailInput {
		t.Fatal("detail-input did not take focus before pop")
	}
	runsBeforePop := effectRuns

	// Pop detail: it stays mounted for 300 ms to slide out, but takes zero input.
	pushed.Set(false)
	popBatch := h.commit()

	if detail.deleted || h.find("detail") != detail {
		t.Fatal("detail was deleted before its exit slide finished")
	}
	if !detailModal.deleted || !detailOverlay.deleted || lookupNode(h, "detail-modal") != nil || lookupNode(h, "detail-overlay") != nil {
		t.Fatal("hoisted Modal or Overlay inside popped page was not discarded immediately")
	}
	if detailRef.placed() || detailForceRef.placed() {
		t.Fatal("Refs inside popped page remained live after route disposal")
	}
	blurredInput := false
	for _, it := range popBatch.Items {
		if it.Kind == driver.ItemBlur && it.ID == detailInput.id {
			blurredInput = true
		}
	}
	if !blurredInput || (h.tree.focus != nil && detail.holds(h.tree.focus)) {
		t.Fatalf("focused input on leaving page was not blurred: blurred=%v focus=%v", blurredInput, h.tree.focus)
	}
	if sp := detail.sent.props; sp == nil || sp.PointerEvents != PointerEventsNone || !sp.ElementsHidden || sp.Accessible != AccessibleNo {
		t.Fatalf("leaving page sent props = %+v, want PointerEventsNone + ElementsHidden + AccessibleNo", sp)
	}
	if cfg, ok := screenItems(popBatch)[detail.id]; !ok || cfg.Search != nil {
		t.Fatalf("leaving page kept native toolbar search: ok=%v search=%+v", ok, cfg.Search)
	}

	// Hit-testing passes right through detail (even detail-btn with PointerEventsOn) to home-btn below.
	if got := h.tree.HitTest(Point{X: 20, Y: 20}); got != homeBtn.id {
		t.Fatalf("Tree.HitTest(20, 20) = %d, want home-btn (%d)", got, homeBtn.id)
	}
	if _, ok := homeRef.HitTest(Point{X: 20, Y: 20}); !ok {
		t.Fatal("homeRef.HitTest(20, 20) blocked by leaving page")
	}

	// Direct events targeting retained nodes on detail are ignored.
	h.tree.Dispatch(driver.Event{Kind: driver.EventPressDown, ID: detailBtn.id})
	h.tree.Dispatch(driver.Event{Kind: driver.EventPress, ID: detailBtn.id})
	h.tree.Dispatch(driver.Event{Kind: driver.EventMouseDown, ID: detailBtn.id, Button: driver.MouseButtonLeft})
	h.tree.Dispatch(driver.Event{Kind: driver.EventAuxClick, ID: detailBtn.id, Index: int(detailBtn.id), Button: driver.MouseButtonMiddle})
	if h.tree.Wheel(driver.Event{Kind: driver.EventWheel, ID: detailBtn.id, Delta: Point{Y: -10}}) {
		t.Fatal("Wheel on leaving page was consumed")
	}
	if h.tree.KeyDown(driver.Event{Kind: driver.EventKeyDown, ID: detailBtn.id, Text: "k"}) {
		t.Fatal("KeyDown on leaving page was consumed")
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventChangeText, ID: detailInput.id, Text: "ghost"})
	h.tree.Dispatch(driver.Event{Kind: driver.EventScreenSearch, ID: detail.id, Text: "ghost"})

	// Signal writes during the exit animation never re-run disposed effects of detail.
	sig.Set(42)
	h.commit()
	if effectRuns != runsBeforePop {
		t.Fatalf("disposed route effect ran during exit animation: %d -> %d", runsBeforePop, effectRuns)
	}

	// Keyboard shortcuts and Back reach home immediately, never detail.
	var keymap []driver.KeyBinding
	for _, it := range popBatch.Items {
		if it.Kind == driver.ItemKeymap {
			keymap = it.Keys()
		}
	}
	keyID, consumed := driver.FindKey(keymap, []string{"k"}, 0, false)
	if !consumed || keyID == 0 {
		t.Fatalf("popBatch keymap = %+v, expected home's 'k' binding active", keymap)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventKey, Count: keyID})
	h.tree.Dispatch(driver.Event{Kind: driver.EventBack})
	h.commit()
	if !slices.Equal(log, []string{"home-key", "home-back"}) {
		t.Fatalf("events during exit = %v, want [home-key home-back]", log)
	}

	finishPage(t, h, popBatch)
	if !detail.deleted || h.tree.nodes[detail.id] != nil || h.tree.nodes[detailBtn.id] != nil || h.tree.discardedScreens != 0 {
		t.Fatal("leaving page nodes remained after completion")
	}
}

// A page shown under the one sliding over it is hidden from screen readers until it shows alone again.
func TestPageUnderAnotherIsHiddenFromScreenReaders(t *testing.T) {
	h, pushed, _ := motionStack(t, Environment{OS: OSAndroid}, ScreenSlide)
	under := h.find("main")
	readable := func(when string, want bool) {
		t.Helper()
		if p := under.sent.props; p.ElementsHidden == want || (p.Accessible == AccessibleNo) == want {
			t.Fatalf("%s: sent props = %+v, want readable = %v", when, p, want)
		}
	}
	readable("alone", true)

	pushed.Set(true)
	b := h.commit()
	if !under.screen.under {
		t.Fatal("main is not under the page sliding in")
	}
	readable("under the page sliding in", false)
	finishPage(t, h, b)

	pushed.Set(false)
	finishPage(t, h, h.commit())
	readable("alone again", true)
}

// A page that leaves gives up its tooltips' overlays before it moves, and what they said of its views with them.
func TestLeavingPageDropsItsTooltips(t *testing.T) {
	button := func(id, tip string) View {
		return View{TestID: id, Role: RoleButton, Tooltip: Text{Content: tip}, Style: Style{Width: Pt(20), Height: Pt(20)}}
	}
	var pushed *Signal[bool]
	h := newPhone(t, Environment{OS: OSLinux}, func(cx *Scope) Node {
		pushed = NewSignal(cx, true)
		return Stack{Style: Style{FlexGrow: 1}, Children: []Node{
			Screen{TestID: "main", Children: []Node{button("reload", "Reload")}},
			Show{When: pushed.Get, Then: func(*Scope) Node {
				return Screen{TestID: "detail", Children: []Node{button("back", "Back")}}
			}},
		}}
	})
	h.commit()
	reload, back := h.find("reload"), h.find("back")
	if got := back.sent.props.Label; got != "Back" {
		t.Fatalf("the button on the page in front is named %q, not by its tooltip", got)
	}
	pushed.Set(false)
	b := h.commit()
	if back.deleted || !h.tree.inDiscardedScreen(back) {
		t.Fatal("the page does not leave with a motion")
	}
	if got := back.sent.props.Label; got != "" {
		t.Errorf("the button on the page that leaves is still named %q", got)
	}
	if got := reload.sent.props.Label; got != "Reload" {
		t.Errorf("the button on the page that shows again is named %q", got)
	}
	finishPage(t, h, b)
}

func TestLeavingPageInterruptedByPushPopRemountAndStackUnmount(t *testing.T) {
	newStackHost := func(t *testing.T) (*host, *Signal[[]string], *Signal[bool], *[]string) {
		var routes *Signal[[]string]
		var mounted *Signal[bool]
		var events []string
		h := newPhone(t, Environment{OS: OSWindows}, func(cx *Scope) Node {
			routes = NewSignalFunc(cx, []string{"a"}, nil)
			mounted = NewSignal(cx, true)
			return Show{When: mounted.Get, Then: func(*Scope) Node {
				return Stack{TestID: "stack", Style: Style{FlexGrow: 1}, Children: []Node{
					Each(routes.Get, func(r string) string { return r }, func(_ *Scope, r func() string, _ func() int) Node {
						name := r()
						rec := func(phase string) func(ScreenTransitionEvent) {
							return func(e ScreenTransitionEvent) {
								if e.Closing {
									events = append(events, name+":pop-"+phase)
								} else {
									events = append(events, name+":"+phase)
								}
							}
						}
						return Screen{
							TestID:            name,
							OnTransitionStart: rec("start"),
							OnTransitionEnd:   rec("end"),
							Children:          []Node{View{TestID: "body-" + name, Style: Style{Width: Pt(40), Height: Pt(40)}}},
						}
					}),
				}}
			}}
		})
		h.commit()
		return h, routes, mounted, &events
	}

	t.Run("push-interrupts-pop", func(t *testing.T) {
		h, routes, _, events := newStackHost(t)
		routes.Set([]string{"a", "b"})
		finishPage(t, h, h.commit())
		*events = nil

		bNode := h.find("b")
		routes.Set([]string{"a"})
		popB := h.commit()
		if bNode.deleted {
			t.Fatal("b deleted before exit motion")
		}
		// Interrupt b's pop with a push of c.
		routes.Set([]string{"a", "c"})
		pushC := h.commit()
		if !bNode.deleted || lookupNode(h, "b") != nil || h.tree.nodes[bNode.id] != nil || h.tree.discardedScreens != 0 {
			t.Fatal("interrupted leaving page b was not deleted immediately when c pushed")
		}
		if !slices.Equal(*events, []string{"b:pop-start", "b:pop-end", "c:start"}) {
			t.Fatalf("events = %v, want [b:pop-start b:pop-end c:start]", *events)
		}
		// Stale completion from popB does not disturb pushC.
		finishPage(t, h, popB)
		if len(h.tree.pageMotions) != 1 {
			t.Fatalf("stale pop completion ended c's push: %v", *events)
		}
		finishPage(t, h, pushC)
		if !slices.Equal(*events, []string{"b:pop-start", "b:pop-end", "c:start", "c:end"}) {
			t.Fatalf("events after c push = %v", *events)
		}
	})

	t.Run("pop-interrupts-pop", func(t *testing.T) {
		h, routes, _, events := newStackHost(t)
		routes.Set([]string{"a", "b"})
		finishPage(t, h, h.commit())
		routes.Set([]string{"a", "b", "c"})
		finishPage(t, h, h.commit())
		*events = nil

		bNode, cNode := h.find("b"), h.find("c")
		routes.Set([]string{"a", "b"})
		popC := h.commit()
		if cNode.deleted {
			t.Fatal("c deleted before exit motion")
		}
		// Interrupt c's pop by popping b as well.
		routes.Set([]string{"a"})
		popB := h.commit()
		if !cNode.deleted || lookupNode(h, "c") != nil || h.tree.nodes[cNode.id] != nil {
			t.Fatal("interrupted leaving page c was not deleted when b popped")
		}
		if bNode.deleted || h.find("b") != bNode || h.tree.discardedScreens != 1 {
			t.Fatal("b did not become the active leaving page")
		}
		finishPage(t, h, popC)
		if bNode.deleted || len(h.tree.pageMotions) != 1 {
			t.Fatal("stale completion from c disturbed b's exit slide")
		}
		finishPage(t, h, popB)
		if !bNode.deleted || lookupNode(h, "b") != nil || h.tree.discardedScreens != 0 {
			t.Fatal("b was not deleted after its exit slide completed")
		}
		if !slices.Equal(*events, []string{"c:pop-start", "c:pop-end", "b:pop-start", "b:pop-end"}) {
			t.Fatalf("events = %v", *events)
		}
	})

	t.Run("pop-to-root-discards-middle-at-once", func(t *testing.T) {
		h, routes, _, events := newStackHost(t)
		routes.Set([]string{"a", "b"})
		finishPage(t, h, h.commit())
		routes.Set([]string{"a", "b", "c"})
		finishPage(t, h, h.commit())
		*events = nil

		bNode, cNode := h.find("b"), h.find("c")
		routes.Set([]string{"a"})
		popBatch := h.commit()
		if !bNode.deleted || lookupNode(h, "b") != nil || !batchDeletes(popBatch, bNode.id) {
			t.Fatal("covered middle page b was retained on pop-to-root")
		}
		if cNode.deleted || h.find("c") != cNode || h.tree.discardedScreens != 1 {
			t.Fatal("top page c did not animate out over root page a")
		}
		finishPage(t, h, popBatch)
		if !cNode.deleted || lookupNode(h, "c") != nil || h.tree.discardedScreens != 0 {
			t.Fatal("c survived pop-to-root completion")
		}
		if !slices.Equal(*events, []string{"c:pop-start", "c:pop-end"}) {
			t.Fatalf("events = %v, want [c:pop-start c:pop-end]", *events)
		}
	})

	t.Run("remount-and-stack-unmount-mid-pop", func(t *testing.T) {
		h, routes, mounted, _ := newStackHost(t)
		routes.Set([]string{"a", "b"})
		finishPage(t, h, h.commit())
		bNode := h.find("b")
		routes.Set([]string{"a"})
		h.commit()
		if bNode.deleted {
			t.Fatal("b deleted before Remount")
		}
		h.tree.Remount()
		h.commit()
		if !bNode.deleted || h.tree.discardedScreens != 0 || len(h.tree.pageMotions) != 0 {
			t.Fatal("Remount leaked leaving page or pageMotion")
		}

		// Now push again, pop, and unmount the entire Stack mid-pop.
		routes.Set([]string{"a", "b"})
		finishPage(t, h, h.commit())
		b2 := h.find("b")
		stack := h.find("stack")
		routes.Set([]string{"a"})
		h.commit()
		if b2.deleted {
			t.Fatal("b2 deleted before stack unmount")
		}
		mounted.Set(false)
		unmountBatch := h.commit()
		if !stack.deleted || !b2.deleted || !batchDeletes(unmountBatch, b2.id) || h.tree.discardedScreens != 0 || len(h.tree.pageMotions) != 0 {
			t.Fatal("unmounting the Stack mid-pop leaked the leaving page")
		}
	})
}
