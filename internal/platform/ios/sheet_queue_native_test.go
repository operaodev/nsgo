//go:build ios && !tvos && nsgotest

package ios_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/ios"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSheetConsecutiveCloseAndOpenInOneCommit(t *testing.T) {
	const wait = 10 * time.Second
	var (
		openA, openB, openC    *core.Signal[bool]
		shownA, shownB, shownC atomic.Int32
		dismissedA, dismissedB atomic.Int32
		mu                     sync.Mutex
		order                  []string
	)
	record := func(ev string) {
		mu.Lock()
		order = append(order, ev)
		mu.Unlock()
	}

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		openA = core.NewSignal(cx, true)
		openB = core.NewSignal(cx, false)
		openC = core.NewSignal(cx, false)
		return core.View{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{
				base.Dialog{
					Open:         openA.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(24)},
					OnOpen: func() {
						shownA.Add(1)
						record("openA")
					},
					OnClose: func() {
						dismissedA.Add(1)
						record("closeA")
					},
					Children: []core.Node{
						base.Button{
							TestID: "switch-to-b",
							Label:  "Switch to B",
							Style:  core.Style{Width: core.Pt(180), Height: core.Pt(48)},
							OnPress: func(core.PressEvent) {
								openA.Set(false)
								openB.Set(true)
							},
						},
					},
				},
				base.Dialog{
					Open:         openB.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(24)},
					OnOpen: func() {
						shownB.Add(1)
						record("openB")
					},
					OnClose: func() {
						dismissedB.Add(1)
						record("closeB")
					},
					Children: []core.Node{
						core.View{TestID: "sheet-b-body", Style: core.Style{Width: core.Pt(160), Height: core.Pt(80)}},
					},
				},
				base.Dialog{
					Open:         openC.Get,
					Presentation: core.ModalFormSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(24)},
					OnOpen: func() {
						shownC.Add(1)
						record("openC")
					},
					Children: []core.Node{
						core.View{TestID: "sheet-c-body", Style: core.Style{Width: core.Pt(160), Height: core.Pt(80)}},
					},
				},
			},
		}
	})

	app.WaitUntil(wait, func() bool {
		return shownA.Load() == 1 && ios.PresentedSheetCountForTest() == 1
	})
	app.WaitFor("id:switch-to-b", wait)
	app.Settle()

	// Trigger openA.Set(false) + openB.Set(true) in one update from inside Sheet A (#5466).
	app.Press("id:switch-to-b")
	app.WaitUntil(wait, func() bool {
		return dismissedA.Load() == 1 && shownB.Load() == 1 &&
			ios.PresentedSheetCountForTest() == 1 && !ios.SheetQueueBusyForTest()
	})
	bNode := app.WaitFor("id:sheet-b-body", wait)
	if _, ok := ios.WindowPointForTest(bNode.ID, driver.Point{X: 10, Y: 10}); !ok {
		t.Fatal("Sheet B body is not mounted in a UIWindow")
	}

	// Also verify opening formSheet C while pageSheet B's spring dismissal is mid-flight.
	app.Post(func() { openB.Set(false) })
	time.Sleep(40 * time.Millisecond)
	app.Post(func() { openC.Set(true) })

	app.WaitUntil(wait, func() bool {
		return dismissedB.Load() == 1 && shownC.Load() == 1 &&
			ios.PresentedSheetCountForTest() == 1 && !ios.SheetQueueBusyForTest()
	})
	cNode := app.WaitFor("id:sheet-c-body", wait)
	if _, ok := ios.WindowPointForTest(cNode.ID, driver.Point{X: 10, Y: 10}); !ok {
		t.Fatal("Sheet C body is not mounted in a UIWindow")
	}

	mu.Lock()
	gotOrder := append([]string(nil), order...)
	mu.Unlock()
	wantOrder := []string{"openA", "closeA", "openB", "closeB", "openC"}
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("lifecycle order = %v, want %v", gotOrder, wantOrder)
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("lifecycle order = %v, want %v", gotOrder, wantOrder)
		}
	}
}

func TestSheetRapidCancelAndChainDuringDismissal(t *testing.T) {
	const wait = 10 * time.Second
	var (
		openA, openB, openC    *core.Signal[bool]
		shownA, shownB, shownC atomic.Int32
		dismissedA             atomic.Int32
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		openA = core.NewSignal(cx, true)
		openB = core.NewSignal(cx, false)
		openC = core.NewSignal(cx, false)
		return core.View{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{
				base.Dialog{
					Open:         openA.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownA.Add(1) },
					OnClose:      func() { dismissedA.Add(1) },
					Children:     []core.Node{core.View{TestID: "rapid-a", Style: core.Style{Height: core.Pt(80)}}},
				},
				base.Dialog{
					Open:         openB.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownB.Add(1) },
					Children:     []core.Node{core.View{TestID: "rapid-b", Style: core.Style{Height: core.Pt(80)}}},
				},
				base.Dialog{
					Open:         openC.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownC.Add(1) },
					Children:     []core.Node{core.View{TestID: "rapid-c", Style: core.Style{Height: core.Pt(80)}}},
				},
			},
		}
	})

	app.WaitUntil(wait, func() bool {
		return shownA.Load() == 1 && ios.PresentedSheetCountForTest() == 1
	})

	// 1. openA(false) + openB(true), then immediately cancel B before A finishes dismissing.
	app.Post(func() {
		openA.Set(false)
		openB.Set(true)
	})
	time.Sleep(15 * time.Millisecond)
	app.Post(func() {
		openB.Set(false)
	})
	app.WaitUntil(wait, func() bool {
		return dismissedA.Load() == 1 && ios.PresentedSheetCountForTest() == 0 && !ios.SheetQueueBusyForTest()
	})
	if got := shownB.Load(); got != 0 {
		t.Fatalf("cancelled queued Sheet B fired OnOpen %d times, want 0", got)
	}

	// 2. Re-open A, then chain openA(false)+openB(true) -> openB(false)+openC(true).
	app.Post(func() { openA.Set(true) })
	app.WaitUntil(wait, func() bool {
		return shownA.Load() == 2 && ios.PresentedSheetCountForTest() == 1 && !ios.SheetQueueBusyForTest()
	})

	app.Post(func() {
		openA.Set(false)
		openB.Set(true)
	})
	time.Sleep(15 * time.Millisecond)
	app.Post(func() {
		openB.Set(false)
		openC.Set(true)
	})
	app.WaitUntil(wait, func() bool {
		return shownC.Load() == 1 && ios.PresentedSheetCountForTest() == 1 && !ios.SheetQueueBusyForTest()
	})
	if got := shownB.Load(); got != 0 {
		t.Fatalf("replaced queued Sheet B fired OnOpen %d times, want 0", got)
	}
	cNode := app.WaitFor("id:rapid-c", wait)
	if _, ok := ios.WindowPointForTest(cNode.ID, driver.Point{X: 10, Y: 10}); !ok {
		t.Fatal("Sheet C is not mounted in a UIWindow")
	}
}

func TestSheetNestedPresentationsAndReplacement(t *testing.T) {
	const wait = 10 * time.Second
	var (
		openA, openB, openC                *core.Signal[bool]
		shownA, shownB, shownC             atomic.Int32
		dismissedA, dismissedB, dismissedC atomic.Int32
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		openA = core.NewSignal(cx, false)
		openB = core.NewSignal(cx, false)
		openC = core.NewSignal(cx, false)
		return core.View{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{
				base.Dialog{
					Open:         openA.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownA.Add(1) },
					OnClose:      func() { dismissedA.Add(1) },
					Children:     []core.Node{core.View{TestID: "nested-a", Style: core.Style{Height: core.Pt(80)}}},
				},
				base.Dialog{
					Open:         openB.Get,
					Presentation: core.ModalPageSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownB.Add(1) },
					OnClose:      func() { dismissedB.Add(1) },
					Children:     []core.Node{core.View{TestID: "nested-b", Style: core.Style{Height: core.Pt(80)}}},
				},
				base.Dialog{
					Open:         openC.Get,
					Presentation: core.ModalFormSheet,
					Animation:    core.ModalSlide,
					PopupStyle:   core.Style{Width: core.Pct(100), Height: core.Pct(100)},
					OnOpen:       func() { shownC.Add(1) },
					OnClose:      func() { dismissedC.Add(1) },
					Children:     []core.Node{core.View{TestID: "nested-c", Style: core.Style{Height: core.Pt(80)}}},
				},
			},
		}
	})
	app.Settle()

	// Present both A and nested B in a single commit.
	app.Post(func() {
		openA.Set(true)
		openB.Set(true)
	})
	app.WaitUntil(wait, func() bool {
		return shownA.Load() == 1 && shownB.Load() == 1 &&
			ios.PresentedSheetCountForTest() == 2 && !ios.SheetQueueBusyForTest()
	})

	// Close nested B and open nested C over A in a single commit.
	app.Post(func() {
		openB.Set(false)
		openC.Set(true)
	})
	app.WaitUntil(wait, func() bool {
		return dismissedB.Load() == 1 && shownC.Load() == 1 &&
			ios.PresentedSheetCountForTest() == 2 && !ios.SheetQueueBusyForTest()
	})
	if got := dismissedA.Load(); got != 0 {
		t.Fatalf("underlying Sheet A dismissed unexpectedly (%d)", got)
	}

	// Dismiss both A and C together in one commit.
	app.Post(func() {
		openA.Set(false)
		openC.Set(false)
	})
	app.WaitUntil(wait, func() bool {
		return dismissedA.Load() == 1 && dismissedC.Load() == 1 &&
			ios.PresentedSheetCountForTest() == 0 && !ios.SheetQueueBusyForTest()
	})
}
