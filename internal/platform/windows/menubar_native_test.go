//go:build windows

package windows

import (
	"fmt"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestMenuRoleValidationAndFallback verifies editing menu role validation on
// Windows (#5656, matching macOS #2018 and preserving key-binding routing #5484):
//   - Unfocused or non-editor focus enables OnSelect fallbacks and disables
//     role-only items unless an active key binding or SelectionArea handles them.
//   - A focused non-input view binding mod+z / mod+shift+z enables and runs
//     MenuUndo / MenuRedo from the Edit menu.
//   - A focused Input validates Undo/Redo against its history, Cut/Copy/Delete
//     against its selection and Readonly/Masked flags, and Paste against
//     clipboard availability, without falling back to OnSelect while focused.
func TestMenuRoleValidationAndFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	getItem := user32.NewProc("GetMenuItemInfoW")
	emptyClip := user32.NewProc("EmptyClipboard")
	openClip := user32.NewProc("OpenClipboard")
	closeClip := user32.NewProc("CloseClipboard")

	const title = "nsgo-win-menu-role-validate"
	var (
		fieldRef, roRef, maskRef, btnRef, canvasRef core.Ref
		scope                                       *core.Scope
	)
	app := func(cx *core.Scope) core.Node {
		scope = cx
		focused := core.NewSignal(cx, "ready")
		fallbackUndo := core.NewSignal(cx, 0)
		fallbackCut := core.NewSignal(cx, 0)
		canvasUndo := core.NewSignal(cx, 0)
		canvasRedo := core.NewSignal(cx, 0)
		bindActive := core.NewSignal(cx, false)

		cx.SetApplicationMenu([]core.MenuItem{{Label: "Edit", Items: []core.MenuItem{
			{Label: "UndoFallback", Role: core.MenuUndo, OnSelect: func() { fallbackUndo.Update(func(n int) int { return n + 1 }) }},
			{Label: "RedoPlain", Role: core.MenuRedo},
			{Label: "UndoPlain", Role: core.MenuUndo},
			{Label: "CutFallback", Role: core.MenuCut, OnSelect: func() { fallbackCut.Update(func(n int) int { return n + 1 }) }},
			{Label: "CopyPlain", Role: core.MenuCopy},
			{Label: "PastePlain", Role: core.MenuPaste},
			{Label: "PasteMatchPlain", Role: core.MenuPasteAndMatchStyle},
			{Label: "DeletePlain", Role: core.MenuDelete},
			{Label: "SelectAllPlain", Role: core.MenuSelectAll},
		}}})

		cx.OnKeyWith("mod+1", core.KeyOptions{When: core.KeyAlways}, func() {
			bindActive.Set(true)
			canvasRef.Focus()
		})
		cx.OnKeyWith("mod+2", core.KeyOptions{When: core.KeyAlways}, func() {
			bindActive.Set(false)
			btnRef.Focus()
		})

		cx.Effect(func() {
			cx.SetTitle(fmt.Sprintf("%s|%s|fb=%d,%d|cv=%d,%d",
				title, focused.Get(), fallbackUndo.Get(), fallbackCut.Get(), canvasUndo.Get(), canvasRedo.Get()))
		})

		return core.View{Style: core.Style{Width: driver.Pt(320), Height: driver.Pt(260), Background: driver.RGB(0xffffff)}, Children: []core.Node{
			core.Input{TestID: "field", Ref: &fieldRef, DefaultValue: "hello", Style: core.Style{Width: driver.Pt(240), Height: driver.Pt(28)},
				OnFocus: func() { focused.Set("field") }},
			core.Input{TestID: "readonly", Ref: &roRef, DefaultValue: "locked", Readonly: true, Style: core.Style{Width: driver.Pt(240), Height: driver.Pt(28)},
				OnFocus: func() { focused.Set("readonly") }},
			core.Input{TestID: "masked", Ref: &maskRef, DefaultValue: "secret", Masked: true, Style: core.Style{Width: driver.Pt(240), Height: driver.Pt(28)},
				OnFocus: func() { focused.Set("masked") }},
			core.View{TestID: "button", Ref: &btnRef, Style: core.Style{Width: driver.Pt(100), Height: driver.Pt(28)},
				OnFocus: func() { focused.Set("button") }, OnPress: func(core.PressEvent) {}},
			core.View{TestID: "canvas", Ref: &canvasRef, Focusable: func() bool { return true },
				Style:   core.Style{Width: driver.Pt(100), Height: driver.Pt(28)},
				OnFocus: func() { focused.Set("canvas") }},
			core.Show{When: bindActive.Get, Then: func(cx *core.Scope) core.Node {
				cx.OnKey("mod+z", func() { canvasUndo.Update(func(n int) int { return n + 1 }) })
				cx.OnKey("mod+shift+z", func() { canvasRedo.Update(func(n int) int { return n + 1 }) })
				return core.View{Style: core.Style{Width: driver.Pt(1), Height: driver.Pt(1)}}
			}},
			core.View{TestID: "sel-area", Selectable: true, Style: core.Style{Width: driver.Pt(240), Height: driver.Pt(30)}, Children: []core.Node{
				core.Text{TestID: "sel-text", Content: "Alpha Beta", Style: core.Style{FontSize: 14, Color: driver.RGB(0x000000)}},
			}},
		}}
	}

	hwnd := startApp(t, title, app, 340, 280)
	waitForTitle(t, hwnd, title+"|ready|fb=0,0|cv=0,0", 10*time.Second)

	// openAndQuery simulates Win32 sending WM_INITMENUPOPUP to the Edit submenu
	// and reads the actual HMENU MFS_GRAYED state of item idx (0-based in Edit).
	itemEnabled := func(idx int) bool {
		t.Helper()
		var enabled bool
		onMain(t, hwnd, func(w *window) {
			if w.chrome.bar == 0 || len(w.chrome.tree) == 0 {
				t.Fatal("menu bar not mounted")
			}
			editSub := w.chrome.tree[0].handle
			wndProc(hwnd, wmInitMenuPopup, editSub, 0)
			mi := menuItemInfo{fMask: miimState}
			mi.cbSize = uint32(unsafe.Sizeof(mi))
			if ok, _, _ := getItem.Call(editSub, uintptr(idx), 1, uintptr(unsafe.Pointer(&mi))); ok == 0 {
				t.Fatalf("GetMenuItemInfoW(%d) failed", idx)
			}
			enabled = mi.fState&mfsGrayed == 0
		})
		return enabled
	}

	chooseIdx := func(idx int) {
		t.Helper()
		onMain(t, hwnd, func(w *window) {
			editSub := w.chrome.tree[0].handle
			wndProc(hwnd, wmInitMenuPopup, editSub, 0)
			cmdID := w.chrome.tree[0].children[idx].commandID
			if !winMenuCommandDisabled(w.chrome.tree, cmdID) {
				postMessageW.Call(hwnd, wmCommand, uintptr(cmdID), 0)
			}
		})
	}

	clearSystemClipboard := func() {
		onMain(t, hwnd, func(*window) {
			if ok, _, _ := openClip.Call(hwnd); ok != 0 {
				emptyClip.Call()
				closeClip.Call()
			}
		})
	}

	const (
		idxUndoFallback = iota
		idxRedoPlain
		idxUndoPlain
		idxCutFallback
		idxCopyPlain
		idxPastePlain
		idxPasteMatchPlain
		idxDeletePlain
		idxSelectAllPlain
	)

	// 1. Button focused without editing bindings: fallback items enabled, plain role items disabled.
	scope.Post(btnRef.Focus)
	waitForTitle(t, hwnd, title+"|button|fb=0,0|cv=0,0", 5*time.Second)
	if !itemEnabled(idxUndoFallback) || !itemEnabled(idxCutFallback) {
		t.Fatal("with button focused, OnSelect fallback items should be enabled")
	}
	for _, idx := range []int{idxRedoPlain, idxUndoPlain, idxCopyPlain, idxPastePlain, idxPasteMatchPlain, idxDeletePlain, idxSelectAllPlain} {
		if itemEnabled(idx) {
			t.Errorf("with button focused, plain editing item %d should be disabled", idx)
		}
	}
	chooseIdx(idxUndoFallback)
	chooseIdx(idxCutFallback)
	waitForTitle(t, hwnd, title+"|button|fb=1,1|cv=0,0", 5*time.Second)

	// 2. Canvas focused with mod+z and mod+shift+z bindings (#5484): UndoPlain and RedoPlain enable and fire bindings.
	onMain(t, hwnd, func(w *window) {
		for _, b := range w.keys {
			if b.Key == "mod+1" {
				w.engine.Dispatch(driver.Event{Kind: driver.EventKey, Count: b.ID})
			}
		}
	})
	waitForTitle(t, hwnd, title+"|canvas|fb=1,1|cv=0,0", 5*time.Second)
	deadline := time.Now().Add(3 * time.Second)
	for {
		hasZ := false
		onMain(t, hwnd, func(w *window) {
			hasZ = slices.ContainsFunc(w.keys, func(b driver.KeyBinding) bool { return b.Key == "mod+z" })
		})
		if hasZ {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canvas mod+z binding did not mount")
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !itemEnabled(idxUndoPlain) || !itemEnabled(idxRedoPlain) {
		t.Fatal("with canvas mod+z/mod+shift+z bindings active, UndoPlain/RedoPlain should be enabled")
	}
	chooseIdx(idxUndoPlain)
	chooseIdx(idxRedoPlain)
	waitForTitle(t, hwnd, title+"|canvas|fb=1,1|cv=1,1", 5*time.Second)

	// Turn off canvas bindings before testing native Input fields.
	onMain(t, hwnd, func(w *window) {
		for _, b := range w.keys {
			if b.Key == "mod+2" {
				w.engine.Dispatch(driver.Event{Kind: driver.EventKey, Count: b.ID})
			}
		}
	})
	waitForTitle(t, hwnd, title+"|button|fb=1,1|cv=1,1", 5*time.Second)
	for {
		hasZ := false
		onMain(t, hwnd, func(w *window) {
			hasZ = slices.ContainsFunc(w.keys, func(b driver.KeyBinding) bool { return b.Key == "mod+z" })
		})
		if !hasZ {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canvas mod+z binding did not unmount")
		}
		time.Sleep(15 * time.Millisecond)
	}

	// 3. Editable Input focused with empty undo/redo stack, collapsed selection, empty clipboard.
	clearSystemClipboard()
	scope.Post(fieldRef.Focus)
	waitForTitle(t, hwnd, title+"|field|fb=1,1|cv=1,1", 5*time.Second)
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in != nil {
			in.selectRange(driver.TextRange{Start: 5, End: 5})
		}
	})
	for _, idx := range []int{idxUndoFallback, idxUndoPlain, idxRedoPlain, idxCutFallback, idxCopyPlain, idxPastePlain, idxPasteMatchPlain, idxDeletePlain} {
		if itemEnabled(idx) {
			t.Errorf("focused field (empty history, no selection, empty clipboard): item %d enabled, want disabled", idx)
		}
	}
	if !itemEnabled(idxSelectAllPlain) {
		t.Error("focused field with non-empty text: SelectAll should be enabled")
	}

	// Typing enables Undo; Redo stays disabled.
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in != nil {
			in.insert("!")
		}
	})
	if !itemEnabled(idxUndoFallback) || !itemEnabled(idxUndoPlain) || itemEnabled(idxRedoPlain) {
		t.Fatalf("after typing: UndoFallback=%v UndoPlain=%v RedoPlain=%v, want true/true/false",
			itemEnabled(idxUndoFallback), itemEnabled(idxUndoPlain), itemEnabled(idxRedoPlain))
	}

	// Undo disables Undo, enables Redo, and does NOT invoke OnSelect fallback.
	chooseIdx(idxUndoFallback)
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in == nil || in.model.text != "hello" {
			t.Fatalf("after Undo: field text = %v, want %q", in, "hello")
		}
	})
	if itemEnabled(idxUndoFallback) || !itemEnabled(idxRedoPlain) {
		t.Fatalf("after Undo: Undo=%v Redo=%v, want false/true", itemEnabled(idxUndoFallback), itemEnabled(idxRedoPlain))
	}
	chooseIdx(idxRedoPlain)
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in == nil || in.model.text != "hello!" {
			t.Fatalf("after Redo: field text = %v, want %q", in, "hello!")
		}
	})
	if !itemEnabled(idxUndoPlain) || itemEnabled(idxRedoPlain) {
		t.Fatalf("after Redo: Undo=%v Redo=%v, want true/false", itemEnabled(idxUndoPlain), itemEnabled(idxRedoPlain))
	}

	// Selecting text enables Cut, Copy, and Delete; clipboard write enables Paste and PasteAndMatchStyle.
	chooseIdx(idxSelectAllPlain)
	if !itemEnabled(idxCutFallback) || !itemEnabled(idxCopyPlain) || !itemEnabled(idxDeletePlain) {
		t.Fatalf("after SelectAll: Cut=%v Copy=%v Delete=%v, want all true",
			itemEnabled(idxCutFallback), itemEnabled(idxCopyPlain), itemEnabled(idxDeletePlain))
	}
	onMain(t, hwnd, func(w *window) { w.setClipboard("clip") })
	if !itemEnabled(idxPastePlain) || !itemEnabled(idxPasteMatchPlain) {
		t.Fatalf("with clipboard text: Paste=%v PasteMatch=%v, want true/true",
			itemEnabled(idxPastePlain), itemEnabled(idxPasteMatchPlain))
	}

	// 4. Readonly Input with selection: Copy enabled, Cut/Paste/Delete/Undo/Redo disabled.
	scope.Post(roRef.Focus)
	waitForTitle(t, hwnd, title+"|readonly|fb=1,1|cv=1,1", 5*time.Second)
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in != nil {
			in.selectRange(driver.TextRange{Start: 0, End: 3})
		}
	})
	if !itemEnabled(idxCopyPlain) {
		t.Error("readonly selected field: Copy should be enabled")
	}
	for _, idx := range []int{idxUndoFallback, idxRedoPlain, idxCutFallback, idxPastePlain, idxPasteMatchPlain, idxDeletePlain} {
		if itemEnabled(idx) {
			t.Errorf("readonly selected field: item %d should be disabled", idx)
		}
	}

	// 5. Masked Input with selection: Cut and Copy disabled, Delete and Paste enabled.
	scope.Post(maskRef.Focus)
	waitForTitle(t, hwnd, title+"|masked|fb=1,1|cv=1,1", 5*time.Second)
	onMain(t, hwnd, func(w *window) {
		if in := w.focusedField(); in != nil {
			in.selectRange(driver.TextRange{Start: 0, End: 3})
		}
	})
	if itemEnabled(idxCutFallback) || itemEnabled(idxCopyPlain) {
		t.Errorf("masked selected field: Cut=%v Copy=%v, want false/false", itemEnabled(idxCutFallback), itemEnabled(idxCopyPlain))
	}
	if !itemEnabled(idxDeletePlain) || !itemEnabled(idxPastePlain) {
		t.Errorf("masked selected field: Delete=%v Paste=%v, want true/true", itemEnabled(idxDeletePlain), itemEnabled(idxPastePlain))
	}

	// 6. Read-only SelectionArea without focused field: double-click word enables Copy and SelectAll.
	onMain(t, hwnd, func(w *window) {
		w.blurAll()
		for _, v := range w.views {
			if v != nil && v.viewProps().TestID == "sel-text" {
				b, _ := w.surfaceBounds(v)
				at := driver.Point{X: b.Origin.X + 8, Y: b.Origin.Y + b.Size.Height/2}
				w.selectPress(at, 2, false)
				w.selectUp()
				break
			}
		}
	})
	if !itemEnabled(idxCopyPlain) || !itemEnabled(idxSelectAllPlain) {
		t.Errorf("active SelectionArea with selected word: Copy=%v SelectAll=%v, want true/true",
			itemEnabled(idxCopyPlain), itemEnabled(idxSelectAllPlain))
	}
	if itemEnabled(idxDeletePlain) || itemEnabled(idxPastePlain) {
		t.Errorf("active SelectionArea: Delete=%v Paste=%v, want false/false",
			itemEnabled(idxDeletePlain), itemEnabled(idxPastePlain))
	}
	// Confirm fallback counts never incremented while native fields handled/claimed roles.
	waitForTitle(t, hwnd, title+"|masked|fb=1,1|cv=1,1", 2*time.Second)
}

// TestBlendedMenuBarPaintsBackgroundAndContrastingText verifies that a Win32
// application menu bar below a blended default title bar paints the blended
// background across the full bar (including the 1px client-top border) and
// draws readable contrasting label text, while TitleBarSystem falls back to the
// system menu bar (#5656).
func TestBlendedMenuBarPaintsBackgroundAndContrastingText(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	const title = "nsgo-win-blended-menubar"
	isThemeActive := syscall.NewLazyDLL("uxtheme.dll").NewProc("IsThemeActive")
	redrawWindow := user32.NewProc("RedrawWindow")
	darkBg := driver.RGB(0x1e2030)
	lightBg := driver.RGB(0xf3f3f3)

	var scope *core.Scope
	bgSig := (*core.Signal[driver.Color])(nil)
	app := func(cx *core.Scope) core.Node {
		scope = cx
		cx.SetAppearance(core.AppearanceLight)
		bg := core.NewSignal(cx, darkBg)
		bgSig = bg
		cx.SetApplicationMenu([]core.MenuItem{
			{Label: "File", Items: []core.MenuItem{{Label: "New", OnSelect: func() {}}}},
			{Label: "Edit", Items: []core.MenuItem{{Role: core.MenuCopy}}},
		})
		cx.Effect(func() {
			cx.SetTitle(fmt.Sprintf("%s|%08x", title, uint32(bg.Get())))
		})
		return core.View{StyleFunc: func() core.Style {
			return core.Style{Width: driver.Pt(320), Height: driver.Pt(180), Background: bg.Get()}
		}}
	}

	hwnd := startApp(t, title, app, 320, 180)
	waitForTitle(t, hwnd, fmt.Sprintf("%s|%08x", title, uint32(darkBg)), 10*time.Second)

	deadline := time.Now().Add(5 * time.Second)
	for {
		ready := false
		onMain(t, hwnd, func(w *window) {
			ready = w.blendsMenuBar() && w.chrome.background == darkBg
		})
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("window did not enter blended menu bar state")
		}
		time.Sleep(15 * time.Millisecond)
	}

	// checkUAHPaint renders the live menu bar and its first item into a 32-bit
	// top-down DIB through WM_UAHDRAWMENU and WM_UAHDRAWMENUITEM and inspects
	// every background pixel and text ink pixel.
	checkUAHPaint := func(wantBg driver.Color, wantDarkBg bool) {
		t.Helper()
		onMain(t, hwnd, func(w *window) {
			if !w.blendsMenuBar() {
				t.Fatalf("blendsMenuBar() = false for %08x", uint32(wantBg))
			}
			barRect, _, ok := w.menuBarWindowRect()
			if !ok {
				t.Fatal("menuBarWindowRect() failed")
			}
			itemMbi := menuBarInfo{cbSize: uint32(unsafe.Sizeof(menuBarInfo{}))}
			if r, _, _ := getMenuBarInfoProc.Call(hwnd, objidMenu, 1, uintptr(unsafe.Pointer(&itemMbi))); r == 0 {
				t.Fatal("GetMenuBarInfo(item 1) failed")
			}
			var outer rect
			getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&outer)))
			itemRect := rect{
				Left:   itemMbi.rcBar.Left - outer.Left,
				Top:    itemMbi.rcBar.Top - outer.Top,
				Right:  itemMbi.rcBar.Right - outer.Left,
				Bottom: itemMbi.rcBar.Bottom - outer.Top,
			}

			dcW := int(barRect.Right + 8)
			dcH := int(barRect.Bottom + 8)
			memDC, _, _ := createCompatibleDC.Call(0)
			if memDC == 0 {
				t.Fatal("CreateCompatibleDC failed")
			}
			defer deleteDC.Call(memDC)

			bi := bitmapInfo{
				Width:    int32(dcW),
				Height:   -int32(dcH),
				Planes:   1,
				BitCount: 32,
			}
			bi.Size = uint32(unsafe.Sizeof(bi)) - 4
			var bits unsafe.Pointer
			dib, _, _ := createDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
			if dib == 0 || bits == nil {
				t.Fatal("CreateDIBSection failed")
			}
			defer deleteObject.Call(dib)
			oldBmp, _, _ := selectObject.Call(memDC, dib)
			defer selectObject.Call(memDC, oldBmp)

			// Seed the DIB with magenta (0xff00ff) so any unpainted gap in the menu bar is obvious.
			pix := unsafe.Slice((*byte)(bits), dcW*dcH*4)
			for i := 0; i < len(pix); i += 4 {
				pix[i], pix[i+1], pix[i+2], pix[i+3] = 0xff, 0x00, 0xff, 0xff
			}

			um := uahMenu{hmenu: w.chrome.bar, hdc: memDC}
			if r := wndProc(hwnd, wmUAHDrawMenu, 0, uintptr(unsafe.Pointer(&um))); r != 1 {
				t.Fatalf("WM_UAHDRAWMENU returned %d, want 1", r)
			}

			wantR := byte((uint32(wantBg) >> 24) & 0xff)
			wantG := byte((uint32(wantBg) >> 16) & 0xff)
			wantB := byte((uint32(wantBg) >> 8) & 0xff)

			// Every pixel across the entire barRect (including empty trailing strip and bottom border row) must match wantBg.
			for y := int(barRect.Top); y < int(barRect.Bottom); y++ {
				for x := int(barRect.Left); x < int(barRect.Right); x++ {
					off := (y*dcW + x) * 4
					b, g, r := pix[off], pix[off+1], pix[off+2]
					if r != wantR || g != wantG || b != wantB {
						t.Fatalf("unblended menu bar pixel at (%d,%d) = #%02x%02x%02x, want #%02x%02x%02x",
							x, y, r, g, b, wantR, wantG, wantB)
					}
				}
			}

			// Now draw the "File" item via WM_UAHDRAWMENUITEM and check contrasting ink pixels.
			udmi := uahDrawMenuItem{
				dis: drawItemStruct{
					hDC:    memDC,
					rcItem: itemRect,
				},
				um:  um,
				umi: uahMenuItem{iPosition: 0},
			}
			if r := wndProc(hwnd, wmUAHDrawMenuItem, 0, uintptr(unsafe.Pointer(&udmi))); r != 1 {
				t.Fatalf("WM_UAHDRAWMENUITEM returned %d, want 1", r)
			}

			bgLum := 0.2126*float64(wantR) + 0.7152*float64(wantG) + 0.0722*float64(wantB)
			inkPixels := 0
			for y := int(itemRect.Top); y < int(itemRect.Bottom); y++ {
				for x := int(itemRect.Left); x < int(itemRect.Right); x++ {
					off := (y*dcW + x) * 4
					b, g, r := pix[off], pix[off+1], pix[off+2]
					if r == wantR && g == wantG && b == wantB {
						continue
					}
					lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
					// An inactive window's label is dimmer, and still reads.
					if wantDarkBg && lum > bgLum+110 || !wantDarkBg && lum < bgLum-110 {
						inkPixels++
					}
				}
			}
			if inkPixels < 15 {
				t.Fatalf("menu item painted only %d contrasting ink pixels on #%02x%02x%02x", inkPixels, wantR, wantG, wantB)
			}

			// What Windows itself paints in the window, whose theme sends the same messages: the bar down to the content, and labels that read.
			if active, _, _ := isThemeActive.Call(); active == 0 {
				t.Log("the session has no theme, so Windows draws the menu bar without asking")
				return
			}
			clear(pix)
			redrawWindow.Call(hwnd, 0, 0, 0x0001|0x0100|0x0400) // RDW_INVALIDATE | RDW_UPDATENOW | RDW_FRAME
			drawMenuBar.Call(hwnd)
			windowDC, _, _ := menuGetWindowDC.Call(hwnd)
			if windowDC == 0 {
				t.Fatal("GetWindowDC failed")
			}
			defer menuReleaseDC.Call(hwnd, windowDC)
			bitBlt.Call(memDC, 0, 0, uintptr(dcW), uintptr(dcH), windowDC, 0, 0, 0x00CC0020) // SRCCOPY
			background, ink, total := 0, 0, 0
			for y := int(barRect.Top); y < int(barRect.Bottom); y++ {
				for x := int(barRect.Left); x < int(barRect.Right); x++ {
					off := (y*dcW + x) * 4
					b, g, r := pix[off], pix[off+1], pix[off+2]
					total++
					lum := 0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)
					switch {
					case r == wantR && g == wantG && b == wantB:
						background++
					case wantDarkBg && lum > bgLum+110 || !wantDarkBg && lum < bgLum-110:
						ink++
					}
				}
			}
			if background < total*8/10 || ink < 15 {
				t.Errorf("Windows painted %d of the menu bar's %d pixels in the content's color and %d of readable labels", background, total, ink)
			}
		})
	}

	// Dark blended background under light appearance -> dark bar + light text.
	checkUAHPaint(darkBg, true)

	// Switch to light blended background under dark appearance -> light bar + dark text.
	scope.Post(func() {
		scope.SetAppearance(core.AppearanceDark)
		bgSig.Set(lightBg)
	})
	waitForTitle(t, hwnd, fmt.Sprintf("%s|%08x", title, uint32(lightBg)), 5*time.Second)
	for {
		ready := false
		onMain(t, hwnd, func(w *window) { ready = w.chrome.background == lightBg })
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background did not update to lightBg")
		}
		time.Sleep(15 * time.Millisecond)
	}
	checkUAHPaint(lightBg, false)

	// Switching to TitleBarSystem stops menu bar blending and lets Win32 draw its own strip.
	onMain(t, hwnd, func(w *window) {
		w.windowCommand(&driver.WindowCommand{Action: driver.WindowSetTitleBar, TitleBar: driver.TitleBarSystem})
		if w.blendsMenuBar() {
			t.Error("TitleBarSystem still reports blendsMenuBar() = true")
		}
		um := uahMenu{hmenu: w.chrome.bar, hdc: 1}
		if _, ok := w.uahDrawMenu(uintptr(unsafe.Pointer(&um))); ok {
			t.Error("uahDrawMenu handled TitleBarSystem window")
		}
	})
}
