//go:build windows

package windows

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

var (
	iidUIAutomationInvokePattern           = parseGUID("fb377fbe-8ea6-46d5-9c73-6499642d3059")
	iidUIAutomationFocusChangedHandler     = parseGUID("c270f6b5-5c69-4290-9745-7a7f97169468")
	iidUIAutomationStructureChangedHandler = parseGUID("e81d1b4e-11c5-42f8-9754-e7036c79f054")
)

const (
	uiaAddStructureChangedEventHandler = 37
	uiaAddFocusChangedEventHandler     = 39
	uiaElementSetFocus                 = 3
	uiaElementGetCurrentPropertyValue  = 10
	uiaElementGetCurrentPattern        = 16
	uiaArrayGetElement                 = 4
	uiaInvokePatternInvoke             = 3
)

// clientProperty reads property of a client's element: a string, an integer or a boolean, nil for none.
func clientProperty(e *comObject, property uintptr) (any, uintptr) {
	var buf [3]uint64 // a whole VARIANT
	v := (*variant)(unsafe.Pointer(&buf))
	hr := e.call(uiaElementGetCurrentPropertyValue, property, uintptr(unsafe.Pointer(v)))
	defer variantClear.Call(uintptr(unsafe.Pointer(v)))
	if failed(hr) {
		return nil, hr
	}
	switch v.vt {
	case vtBSTR:
		return wideString(*(**uint16)(unsafe.Pointer(&v.val))), hr
	case vtI4:
		return int32(uint32(v.val)), hr
	case vtBool:
		return uint16(v.val) != 0, hr
	}
	return nil, hr
}

// focusHandler is an IUIAutomationFocusChangedEventHandler: its vtable first, as COM reads it. It keeps the names of the app's elements that took the focus.
type focusHandler struct {
	vtbl *[4]uintptr
	mu   sync.Mutex
	got  []string
}

var focusHandlerVtbl = [4]uintptr{
	syscall.NewCallback(func(this *focusHandler, iid *guid, out *uintptr) uintptr {
		if *iid == iidUnknown || *iid == iidUIAutomationFocusChangedHandler {
			*out = uintptr(unsafe.Pointer(this))
			return sOK
		}
		*out = 0
		return eNoInterface
	}),
	syscall.NewCallback(func(this *focusHandler) uintptr { return 1 }), // the test owns it
	syscall.NewCallback(func(this *focusHandler) uintptr { return 1 }),
	syscall.NewCallback(func(this *focusHandler, sender *comObject) uintptr {
		// The desktop's focus changes come here, other apps' too.
		if class, _ := clientProperty(sender, propClassName); class != "NsgoView" {
			return sOK
		}
		if name, _ := clientProperty(sender, propName); name != nil {
			this.mu.Lock()
			this.got = append(this.got, name.(string))
			this.mu.Unlock()
		}
		return sOK
	}),
}

// structureHandler is an IUIAutomationStructureChangedEventHandler, which counts the events.
type structureHandler struct {
	vtbl  *[4]uintptr
	mu    sync.Mutex
	count int
}

var structureHandlerVtbl = [4]uintptr{
	syscall.NewCallback(func(this *structureHandler, iid *guid, out *uintptr) uintptr {
		if *iid == iidUnknown || *iid == iidUIAutomationStructureChangedHandler {
			*out = uintptr(unsafe.Pointer(this))
			return sOK
		}
		*out = 0
		return eNoInterface
	}),
	syscall.NewCallback(func(this *structureHandler) uintptr { return 1 }),
	syscall.NewCallback(func(this *structureHandler) uintptr { return 1 }),
	syscall.NewCallback(func(this *structureHandler, sender, change, runtimeID uintptr) uintptr {
		this.mu.Lock()
		this.count++
		this.mu.Unlock()
		return sOK
	}),
}

// take returns the events since the last call.
func (h *structureHandler) take() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.count
	h.count = 0
	return n
}

// treeClient is a UI Automation client on a window, as Narrator is one, on a thread of its own in the multithreaded apartment: the window's thread answers its calls.
type treeClient struct {
	t         *testing.T
	calls     chan func()
	window    *comObject
	condition *comObject
	focus     focusHandler
	structure structureHandler
	enabled   propertyHandler // IsEnabled's changes
}

// startTreeClient starts a client on hwnd that listens to focus, structure and IsEnabled changes until the test ends.
func startTreeClient(t *testing.T, hwnd uintptr) *treeClient {
	t.Helper()
	c := &treeClient{t: t, calls: make(chan func()), focus: focusHandler{vtbl: &focusHandlerVtbl}, structure: structureHandler{vtbl: &structureHandlerVtbl}, enabled: propertyHandler{vtbl: &propertyHandlerVtbl}}
	ready, stopped := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(stopped)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		coInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
		defer coUninitialize.Call()
		var automation *comObject
		if hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidUIAutomation)), uintptr(unsafe.Pointer(&automation))); failed(hr) {
			ready <- hresultError("CoCreateInstance(CUIAutomation)", hr)
			return
		}
		defer releaseAll(&c.condition, &c.window, &automation)
		if hr := automation.call(uiaElementFromHandle, hwnd, uintptr(unsafe.Pointer(&c.window))); failed(hr) || c.window == nil {
			ready <- hresultError("ElementFromHandle", hr)
			return
		}
		if hr := automation.call(uiaCreateTrueCondition, uintptr(unsafe.Pointer(&c.condition))); failed(hr) {
			ready <- hresultError("CreateTrueCondition", hr)
			return
		}
		if hr := automation.call(uiaAddFocusChangedEventHandler, 0, uintptr(unsafe.Pointer(&c.focus))); failed(hr) {
			ready <- hresultError("AddFocusChangedEventHandler", hr)
			return
		}
		if hr := automation.call(uiaAddStructureChangedEventHandler, c.window.ptr(), treeScopeSubtree, 0, uintptr(unsafe.Pointer(&c.structure))); failed(hr) {
			ready <- hresultError("AddStructureChangedEventHandler", hr)
			return
		}
		property := int32(propIsEnabled)
		if hr := automation.call(uiaAddPropertyChangedEventHandlerNativeArr, c.window.ptr(), treeScopeSubtree, 0,
			uintptr(unsafe.Pointer(&c.enabled)), uintptr(unsafe.Pointer(&property)), 1); failed(hr) {
			ready <- hresultError("AddPropertyChangedEventHandlerNativeArray", hr)
			return
		}
		ready <- nil
		for fn := range c.calls {
			fn()
		}
		automation.call(uiaRemoveAllEventHandlers)
	}()
	t.Cleanup(func() {
		close(c.calls)
		select {
		case <-stopped:
		case <-time.After(uiaClientSetup):
			t.Error("the client did not remove its handlers")
		}
	})
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(uiaClientSetup):
		t.Fatal("the client did not start listening")
	}
	return c
}

// do runs fn on the client's thread and waits for it.
func (c *treeClient) do(fn func()) {
	c.t.Helper()
	done := make(chan struct{})
	c.calls <- func() { defer close(done); fn() }
	select {
	case <-done:
	case <-time.After(uiaClientSetup):
		c.t.Fatal("the client's call did not return")
	}
}

// clientElement is one of the app's elements as the client reads it: its control type, name and flags in text, and the element, released as the test ends.
type clientElement struct {
	text string
	el   *comObject
}

// read returns the app's elements in the window, in tree order. The title bar's, which are the system's, are not among them.
func (c *treeClient) read() (out []clientElement) {
	c.t.Helper()
	c.do(func() {
		var all *comObject
		if hr := c.window.call(uiaElementFindAll, treeScopeDescendants, c.condition.ptr(), uintptr(unsafe.Pointer(&all))); failed(hr) || all == nil {
			return // the tree changed as it was read
		}
		defer releaseAll(&all)
		var n int32
		all.call(uiaArrayLength, uintptr(unsafe.Pointer(&n)))
		for i := range n {
			var e *comObject
			if failed(all.call(uiaArrayGetElement, uintptr(i), uintptr(unsafe.Pointer(&e)))) || e == nil {
				continue
			}
			c.t.Cleanup(func() { e.release() })
			if class, _ := clientProperty(e, propClassName); class != "NsgoView" {
				continue
			}
			control, _ := clientProperty(e, propControlType)
			name, _ := clientProperty(e, propName)
			text := fmt.Sprintf("%v %v", control, name)
			for _, f := range []struct {
				property uintptr
				name     string
			}{{propIsDialog, "dialog"}, {propHasKeyboardFocus, "focused"}, {propIsOffscreen, "offscreen"}} {
				if set, _ := clientProperty(e, f.property); set == true {
					text += " " + f.name
				}
			}
			if enabled, _ := clientProperty(e, propIsEnabled); enabled == false {
				text += " disabled"
			}
			out = append(out, clientElement{text, e})
		}
	})
	return out
}

// waitForTree waits until the app's elements are want and returns them.
func (c *treeClient) waitForTree(want ...string) []clientElement {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := c.read()
		var texts []string
		for _, e := range got {
			texts = append(texts, e.text)
		}
		if slices.Equal(texts, want) {
			return got
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the client reads %q, want %q", texts, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// invoke presses e through its Invoke pattern and returns the result.
func (c *treeClient) invoke(e clientElement) (hr uintptr) {
	c.t.Helper()
	c.do(func() {
		var unknown *comObject
		if hr = e.el.call(uiaElementGetCurrentPattern, patternInvoke, uintptr(unsafe.Pointer(&unknown))); failed(hr) {
			return
		}
		hr = eNoInterface
		if unknown == nil {
			return
		}
		defer releaseAll(&unknown)
		if invoke := unknown.query(&iidUIAutomationInvokePattern); invoke != nil {
			hr = invoke.call(uiaInvokePatternInvoke)
			invoke.release()
		}
	})
	return hr
}

// waitForFocus waits until the newest focus change the client heard since the last call is name's.
func (c *treeClient) waitForFocus(name string) {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		c.focus.mu.Lock()
		got := slices.Clone(c.focus.got)
		heard := len(got) > 0 && got[len(got)-1] == name
		if heard {
			c.focus.got = nil
		}
		c.focus.mu.Unlock()
		if heard {
			return
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("the client heard the focus go to %q, want %q last", got, name)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitForStructureChange waits for a structure change since the last take.
func (c *treeClient) waitForStructureChange() {
	c.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); c.structure.take() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			c.t.Fatal("the client heard no structure change")
		}
	}
}

// uiaAlertsApp shows alerts one after another on mod+n over a button and a field, and puts their answers in its title.
func uiaAlertsApp(title string, alerts ...core.AlertConfig) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		var answers []string
		cx.OnKeyWith("mod+n", core.KeyOptions{When: core.KeyAlways}, func() {
			for _, a := range alerts {
				cx.ShowAlert(a, func(i int) {
					answers = append(answers, fmt.Sprint(i))
					cx.SetTitle(title + "|" + strings.Join(answers, ","))
				})
			}
		})
		box := core.Style{Width: core.Pt(120), Height: core.Pt(24)}
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.View{TestID: "under", Role: core.RoleButton, Style: box, Label: "Under", OnPress: func(core.PressEvent) {}},
			core.Input{TestID: "field", Style: box, Placeholder: "Field"},
		}}
	}
}

// showUIAAlerts presses the key that shows uiaAlertsApp's alerts.
func showUIAAlerts(t *testing.T, hwnd uintptr) {
	t.Helper()
	onMain(t, hwnd, func(w *window) {
		for _, b := range w.keys {
			if b.Key == "mod+n" {
				w.engine.Dispatch(driver.Event{Kind: driver.EventKey, Count: b.ID})
			}
		}
	})
}

// TestUIAAlert reads an alert as Narrator does: while it shows, its title, message and buttons are the window's only elements, the keys that move between its buttons raise focus changes, and Invoke answers it as a click does. Once it closes, the views are back and the focus is on the one that had it, a button or a field.
func TestUIAAlert(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	const title = "nsgo-uia-alert"
	hwnd := startApp(t, title, uiaAlertsApp(title, core.AlertConfig{Title: "Delete file?", Message: "It cannot be undone.",
		Actions: []core.AlertAction{{Label: "Cancel", Role: core.AlertCancel}, {Label: "Delete", Role: core.AlertDefault}}}), 400, 300)
	c := startTreeClient(t, hwnd)
	for _, tc := range []struct {
		name, id string
		views    []string
		title    string
	}{
		{"Under", "under", []string{"50000 Under focused", "50004 Field"}, title + "|1"},
		{"Field", "field", []string{"50000 Under", "50004 Field focused"}, title + "|1,1"},
	} {
		onMain(t, hwnd, func(w *window) {
			for _, v := range w.views {
				if v != nil && !v.deleted && v.viewProps().TestID == tc.id {
					w.focusView(v)
				}
			}
		})
		c.waitForTree(tc.views...)
		c.waitForFocus(tc.name)
		c.structure.take()

		showUIAAlerts(t, hwnd)
		shown := c.waitForTree("50032 Delete file? dialog", "50020 It cannot be undone.", "50000 Cancel", "50000 Delete focused")
		c.waitForStructureChange()
		c.waitForFocus("Delete")
		for _, key := range []struct {
			vk   uintptr
			name string
		}{{vkTab, "Cancel"}, {vkRight, "Delete"}, {vkLeft, "Cancel"}, {vkTab, "Delete"}} {
			postMessageW.Call(hwnd, wmKeyDown, key.vk, 1)
			c.waitForFocus(key.name)
		}
		onMain(t, hwnd, func(w *window) {
			s := w.alert
			for i, r := range s.buttons {
				at := w.screenRect(driver.Bounds{Origin: driver.Point{X: driver.Points((r.left + r.right) / 2), Y: driver.Points((r.top + r.bottom) / 2)}})
				e := w.fromPoint(at.left, at.top)
				if e == nil {
					t.Errorf("no element at the button %s", s.labels[i])
					continue
				}
				var name variant
				uiaGetPropertyValue(&e.simple, propName, &name)
				if got := wideString(*(**uint16)(unsafe.Pointer(&name.val))); got != s.labels[i] {
					t.Errorf("the element at the button %s is %q", s.labels[i], got)
				}
				sysFreeString.Call(uintptr(name.val))
				var box uiaRect
				uiaBoundingRectangle(&e.fragment, &box)
				if want := float64(r.right-r.left) * w.scale; at.left < box.left || at.left > box.left+box.width || box.width < want-1 || box.width > want+1 {
					t.Errorf("the button %s is at %v on the screen, want %v wide around %v", s.labels[i], box, want, at.left)
				}
			}
			corner := w.screenRect(driver.Bounds{Origin: driver.Point{X: 3, Y: 3}})
			if w.fromPoint(corner.left, corner.top) != nil {
				t.Error("a view under the alert is at its point")
			}
		})

		if hr := c.invoke(shown[3]); failed(hr) {
			t.Fatal(hresultError("Invoke", hr))
		}
		waitForTitle(t, hwnd, tc.title, 5*time.Second)
		c.waitForTree(tc.views...)
		c.waitForStructureChange()
		c.waitForFocus(tc.name)
		c.do(func() {
			for _, e := range shown {
				if _, hr := clientProperty(e.el, propName); uint32(hr) != uiaElementGone {
					t.Errorf("the closed alert's %q answers %#x, want the element gone", e.text, uint32(hr))
				}
			}
		})
	}
}

// TestUIAAlertQueue answers alerts that show one after another through UI Automation: a client holding an alert's button cannot press the next alert with it. An action sheet and an alert with no actions, which has the system's OK and no title, are read as an alert is, and the window closes while one shows.
func TestUIAAlertQueue(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	const title = "nsgo-uia-alerts"
	hwnd := startApp(t, title, uiaAlertsApp(title,
		core.AlertConfig{Title: "First", Actions: []core.AlertAction{{Label: "One"}, {Label: "Two"}}},
		core.AlertConfig{Title: "Second", Sheet: true, Actions: []core.AlertAction{{Label: "Red"}, {Label: "Green"}, {Label: "Blue"}, {Label: "Cancel", Role: core.AlertCancel}}},
		core.AlertConfig{Message: "Saved."},
	), 400, 400)
	c := startTreeClient(t, hwnd)
	views := []string{"50000 Under", "50004 Field"}
	c.waitForTree(views...)
	showUIAAlerts(t, hwnd)

	first := c.waitForTree("50032 First dialog", "50000 One focused", "50000 Two")
	if hr := c.invoke(first[1]); failed(hr) {
		t.Fatal(hresultError("Invoke", hr))
	}
	c.invoke(first[2]) // the alert was answered, or is about to be
	second := c.waitForTree("50032 Second dialog", "50000 Red focused", "50000 Green", "50000 Blue", "50000 Cancel")
	waitForTitle(t, hwnd, title+"|0", 5*time.Second)
	if hr := c.invoke(first[2]); !failed(hr) {
		t.Error("the first alert's button still takes Invoke while the second shows")
	}
	c.do(func() {
		if hr := second[3].el.call(uiaElementSetFocus); failed(hr) {
			t.Error(hresultError("SetFocus", hr))
		}
	})
	c.waitForFocus("Blue")
	second = c.waitForTree("50032 Second dialog", "50000 Red", "50000 Green", "50000 Blue focused", "50000 Cancel")
	if hr := c.invoke(second[2]); failed(hr) {
		t.Fatal(hresultError("Invoke", hr))
	}
	waitForTitle(t, hwnd, title+"|0,1", 5*time.Second)

	var ok string
	for deadline := time.Now().Add(5 * time.Second); ok == ""; time.Sleep(20 * time.Millisecond) {
		onMain(t, hwnd, func(w *window) {
			if w.alert != nil {
				ok = w.alert.labels[0]
			}
		})
		if time.Now().After(deadline) {
			t.Fatal("the third alert did not show")
		}
	}
	third := c.waitForTree("50032 Saved. dialog", "50020 Saved.", "50000 "+ok+" focused")
	if hr := c.invoke(third[2]); failed(hr) {
		t.Fatal(hresultError("Invoke", hr))
	}
	waitForTitle(t, hwnd, title+"|0,1,-1", 5*time.Second)
	c.waitForTree(views...)
	showUIAAlerts(t, hwnd)
	c.waitForTree("50032 First dialog", "50000 One focused", "50000 Two")
}
