//go:build windows

package windows

import (
	"syscall"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/menutext"
)

var (
	msimg32                    = syscall.NewLazyDLL("msimg32.dll")
	alphaBlendProc             = msimg32.NewProc("AlphaBlend")
	menuGetWindowDC            = user32.NewProc("GetWindowDC")
	menuReleaseDC              = user32.NewProc("ReleaseDC")
	menuFillRect               = user32.NewProc("FillRect")
	getMenuBarInfoProc         = user32.NewProc("GetMenuBarInfo")
	getMenuStringWProc         = user32.NewProc("GetMenuStringW")
	systemParametersInfoForDpi = user32.NewProc("SystemParametersInfoForDpi")
	createSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	createFontIndirectW        = gdi32.NewProc("CreateFontIndirectW")
)

const (
	wmNCPaint         = 0x0085
	wmUAHDrawMenu     = 0x0091
	wmUAHDrawMenuItem = 0x0092
	wmInitMenu        = 0x0116
	wmInitMenuPopup   = 0x0117

	objidMenu             = 0xFFFFFFFD // OBJID_MENU (-3)
	spiGetNonClientMetric = 0x0029

	odsSelected = 0x0001
	odsGrayed   = 0x0002
	odsDisabled = 0x0004
	odsHotLight = 0x0040
	odsInactive = 0x0080
	odsNoAccel  = 0x0100

	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtRtlReading = 0x00020000
	dtHidePrefix = 0x00100000

	bkTransparent = 1
)

// drawItemStruct matches Win32 DRAWITEMSTRUCT on 32-bit and 64-bit Windows.
type drawItemStruct struct {
	ctlType    uint32
	ctlID      uint32
	itemID     uint32
	itemAction uint32
	itemState  uint32
	hwndItem   uintptr
	hDC        uintptr
	rcItem     rect
	itemData   uintptr
}

// uahMenu matches uxtheme's UAHMENU (lParam of WM_UAHDRAWMENU).
type uahMenu struct {
	hmenu   uintptr
	hdc     uintptr
	dwFlags uint32
}

// uahMenuItem matches uxtheme's UAHMENUITEM.
type uahMenuItem struct {
	iPosition int32
	umim      [8]uint32
	umpm      [5]uint32
}

// uahDrawMenuItem matches uxtheme's UAHDRAWMENUITEM (lParam of WM_UAHDRAWMENUITEM).
type uahDrawMenuItem struct {
	dis drawItemStruct
	um  uahMenu
	umi uahMenuItem
}

// menuBarInfo matches Win32 MENUBARINFO.
type menuBarInfo struct {
	cbSize   uint32
	rcBar    rect
	hMenu    uintptr
	hwndMenu uintptr
	flags    uint32
}

type logFontW struct {
	lfHeight         int32
	lfWidth          int32
	lfEscapement     int32
	lfOrientation    int32
	lfWeight         int32
	lfItalic         byte
	lfUnderline      byte
	lfStrikeOut      byte
	lfCharSet        byte
	lfOutPrecision   byte
	lfClipPrecision  byte
	lfQuality        byte
	lfPitchAndFamily byte
	lfFaceName       [32]uint16
}

type nonClientMetricsW struct {
	cbSize             uint32
	iBorderWidth       int32
	iScrollWidth       int32
	iScrollHeight      int32
	iCaptionWidth      int32
	iCaptionHeight     int32
	lfCaptionFont      logFontW
	iSmCaptionWidth    int32
	iSmCaptionHeight   int32
	lfSmCaptionFont    logFontW
	iMenuWidth         int32
	iMenuHeight        int32
	lfMenuFont         logFontW
	lfStatusFont       logFontW
	lfMessageFont      logFontW
	iPaddedBorderWidth int32
}

// editMenuBinding reports whether an app's key binding for an editing role's shortcut takes it where the focus is, outside editors, and runs it when fire.
func (w *window) editMenuBinding(role driver.MenuRole, fire bool) bool {
	id, ok := menutext.MatchEditBinding(w.keys, role, w.focusKeyUse(), false, false)
	if ok && fire && id != 0 && w.engine != nil {
		w.engine.Dispatch(driver.Event{Kind: driver.EventKey, Count: id})
	}
	return ok
}

// validateEditingMenuRole reports whether an application or popup menu item of
// role (with hasFallback set when OnSelect is present) should be enabled now.
func (w *window) validateEditingMenuRole(role driver.MenuRole, hasFallback bool) bool {
	if !menutext.IsEditingRole(role) {
		return true
	}
	if w == nil {
		return hasFallback
	}
	var st menutext.EditState
	if in := w.focusedField(); in != nil {
		st.FieldFocused = true
		st.FieldActions = w.fieldEdits(in)
		st.FieldCanDelete = in.editable() && in.model.hasSelection()
	} else if w.focusedWeb() != nil {
		st.WebFocused = true
	} else {
		st.HasBinding = w.editMenuBinding(role, false)
		if sl := w.textSelection; sl != nil {
			st.HasSelectionArea = true
			st.HasSelectedText = !sl.Model.IsEmpty()
		}
	}
	return menutext.ValidateEditingRole(role, hasFallback, st)
}

func (w *window) menuEntryDisabled(e *driver.MenuEntry) bool {
	if e.Disabled {
		return true
	}
	if len(e.Items) == 0 && menutext.IsEditingRole(e.Role) {
		return !w.validateEditingMenuRole(e.Role, e.ID != 0)
	}
	return false
}

// initMenu refreshes the enabled state of top-level or dropdown menu items when
// Win32 sends WM_INITMENU or WM_INITMENUPOPUP right before displaying a menu.
func (w *window) initMenu(hmenu uintptr) {
	if w == nil || hmenu == 0 {
		return
	}
	ops := win32MenuOps{w}
	if w.chrome.bar != 0 {
		if matched, changed := validateWinMenuSubtree(ops, w.chrome.bar, w.chrome.tree, hmenu, w.validateEditingMenuRole); matched {
			if changed && hmenu == w.chrome.bar && w.hwnd != 0 {
				drawMenuBar.Call(w.hwnd)
			}
			return
		}
	}
	if w.popupHMenu != 0 {
		validateWinMenuSubtree(ops, w.popupHMenu, w.popupTree, hmenu, w.validateEditingMenuRole)
	}
}

// validateMenuBarNow refreshes all editing-role items across the window's live
// menu bar and its submenus.
func (w *window) validateMenuBarNow() {
	if w == nil || w.chrome.bar == 0 {
		return
	}
	if validateWinMenuAll(win32MenuOps{w}, w.chrome.bar, w.chrome.tree, w.validateEditingMenuRole) && w.hwnd != 0 {
		drawMenuBar.Call(w.hwnd)
	}
}

// blendsMenuBar reports whether the window currently shows a Win32 application
// menu bar below a blended default title bar (#5656).
func (w *window) blendsMenuBar() bool {
	return w != nil && w.chrome.bar != 0 && w.blendsCaption()
}

// freeMenuFont releases the font of the blended menu bar's labels.
func (w *window) freeMenuFont() {
	if w.chrome.menuFont != 0 {
		deleteObject.Call(w.chrome.menuFont)
		w.chrome.menuFont, w.chrome.menuFontDPI = 0, 0
	}
}

func (w *window) menuBarFont() uintptr {
	dpi := uint32(96)
	if w.hwnd != 0 {
		if d, _, _ := getDpiForWindow.Call(w.hwnd); d != 0 {
			dpi = uint32(d)
		} else if w.scale > 0 {
			dpi = uint32(w.scale * 96)
		}
	}
	if w.chrome.menuFont != 0 && w.chrome.menuFontDPI == dpi {
		return w.chrome.menuFont
	}
	var ncm nonClientMetricsW
	ncm.cbSize = uint32(unsafe.Sizeof(ncm))
	var ok uintptr
	if systemParametersInfoForDpi.Find() == nil {
		ok, _, _ = systemParametersInfoForDpi.Call(spiGetNonClientMetric, uintptr(ncm.cbSize), uintptr(unsafe.Pointer(&ncm)), 0, uintptr(dpi))
	} else {
		ok, _, _ = systemParametersInfoW.Call(spiGetNonClientMetric, uintptr(ncm.cbSize), uintptr(unsafe.Pointer(&ncm)), 0)
	}
	if ok == 0 {
		return 0
	}
	font, _, _ := createFontIndirectW.Call(uintptr(unsafe.Pointer(&ncm.lfMenuFont)))
	if font == 0 {
		return 0
	}
	if w.chrome.menuFont != 0 {
		deleteObject.Call(w.chrome.menuFont)
	}
	w.chrome.menuFont, w.chrome.menuFontDPI = font, dpi
	return font
}

func fillHDCColor(hdc uintptr, r *rect, colorRef uint32) {
	if hdc == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	brush, _, _ := createSolidBrush.Call(uintptr(colorRef))
	if brush == 0 {
		return
	}
	menuFillRect.Call(hdc, uintptr(unsafe.Pointer(r)), brush)
	deleteObject.Call(brush)
}

// menuBarWindowRect returns the menu bar's bounding rectangle in window-DC
// coordinates (relative to the outer window's top-left corner), extended down
// to the top of the client area so no 1px system border remains below it.
func (w *window) menuBarWindowRect() (barRect, borderRect rect, ok bool) {
	if w == nil || w.hwnd == 0 || getMenuBarInfoProc.Find() != nil {
		return rect{}, rect{}, false
	}
	var outer rect
	if r, _, _ := getWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&outer))); r == 0 {
		return rect{}, rect{}, false
	}
	mbi := menuBarInfo{cbSize: uint32(unsafe.Sizeof(menuBarInfo{}))}
	if r, _, _ := getMenuBarInfoProc.Call(w.hwnd, objidMenu, 0, uintptr(unsafe.Pointer(&mbi))); r == 0 {
		return rect{}, rect{}, false
	}
	barRect = rect{
		Left:   mbi.rcBar.Left - outer.Left,
		Top:    mbi.rcBar.Top - outer.Top,
		Right:  mbi.rcBar.Right - outer.Left,
		Bottom: mbi.rcBar.Bottom - outer.Top,
	}
	var client rect
	getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&client)))
	clientOrigin := point{}
	if r, _, _ := clientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&clientOrigin))); r != 0 {
		clientTop := clientOrigin.Y - outer.Top
		clientLeft := clientOrigin.X - outer.Left
		clientRight := clientLeft + client.Right
		if clientTop > barRect.Bottom {
			borderRect = rect{
				Left:   min(barRect.Left, clientLeft),
				Top:    barRect.Bottom,
				Right:  max(barRect.Right, clientRight),
				Bottom: clientTop,
			}
			barRect.Bottom = clientTop
		}
	}
	return barRect, borderRect, barRect.Right > barRect.Left && barRect.Bottom > barRect.Top
}

// uahDrawMenu handles WM_UAHDRAWMENU to paint the menu bar strip in the window's
// blended background color.
func (w *window) uahDrawMenu(lParam uintptr) (uintptr, bool) {
	if lParam == 0 || !w.blendsMenuBar() {
		return 0, false
	}
	um := *(**uahMenu)(unsafe.Pointer(&lParam))
	if um == nil || um.hdc == 0 {
		return 0, false
	}
	barRect, _, ok := w.menuBarWindowRect()
	if !ok {
		return 0, false
	}
	fillHDCColor(um.hdc, &barRect, colorToColorRef(w.chrome.background))
	return 1, true
}

// uahDrawMenuItem handles WM_UAHDRAWMENUITEM to paint one top-level menu bar
// item over the blended background with a contrasting foreground color.
func (w *window) uahDrawMenuItem(lParam uintptr) (uintptr, bool) {
	if lParam == 0 || !w.blendsMenuBar() {
		return 0, false
	}
	udmi := *(**uahDrawMenuItem)(unsafe.Pointer(&lParam))
	if udmi == nil || udmi.dis.hDC == 0 || udmi.um.hmenu == 0 {
		return 0, false
	}
	state := udmi.dis.itemState
	hot := state&odsHotLight != 0
	selected := state&odsSelected != 0
	disabled := state&(odsGrayed|odsDisabled) != 0
	inactive := state&odsInactive != 0 || w.chrome.inactive
	look := menuBarItemLookFor(w.chrome.background, hot, selected, disabled, inactive)

	rc := udmi.dis.rcItem
	fillHDCColor(udmi.dis.hDC, &rc, look.bg)

	pos := int(udmi.umi.iPosition)
	textRect := rc
	if pos >= 0 && pos < len(w.chrome.tree) && w.chrome.tree[pos].bitmap != 0 {
		bmp := w.chrome.tree[pos].bitmap
		// The item's own bitmap is tinted for the appearance, which the background may contradict.
		if icon, dark := w.chrome.tree[pos].icon, w.chrome.background.Dark(); icon.IsTemplate() && dark != w.shownDark() {
			if fn, ok := winMenuIcons.Get(); ok {
				if tinted := fn(w, icon, dark); tinted != 0 {
					bmp = tinted
					defer deleteObject.Call(tinted)
				}
			}
		}
		size := int32(w.menuIconSize())
		if size > 0 && alphaBlendProc.Find() == nil {
			memDC, _, _ := createCompatibleDC.Call(udmi.dis.hDC)
			if memDC != 0 {
				oldBmp, _, _ := selectObject.Call(memDC, bmp)
				pad := w.px(6)
				ix := rc.Left + pad
				if w.rtl {
					ix = rc.Right - pad - size
					textRect.Right = ix - w.px(4)
				} else {
					textRect.Left = ix + size + w.px(4)
				}
				iy := rc.Top + (rc.Bottom-rc.Top-size)/2
				// BLENDFUNCTION{AC_SRC_OVER(0), 0, 255, AC_SRC_ALPHA(1)} = 0x01ff0000
				alphaBlendProc.Call(udmi.dis.hDC, uintptr(ix), uintptr(iy), uintptr(size), uintptr(size),
					memDC, 0, 0, uintptr(size), uintptr(size), 0x01ff0000)
				selectObject.Call(memDC, oldBmp)
				deleteDC.Call(memDC)
			}
		}
	}

	var buf [256]uint16
	n, _, _ := getMenuStringWProc.Call(udmi.um.hmenu, uintptr(uint32(pos)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), mfByPosition)
	if n > 0 {
		var oldFont uintptr
		if font := w.menuBarFont(); font != 0 {
			oldFont, _, _ = selectObject.Call(udmi.dis.hDC, font)
		}
		oldMode, _, _ := setBkMode.Call(udmi.dis.hDC, bkTransparent)
		oldColor, _, _ := setTextColor.Call(udmi.dis.hDC, uintptr(look.text))
		flags := uintptr(dtCenter | dtSingleLine | dtVCenter)
		if state&odsNoAccel != 0 {
			flags |= dtHidePrefix
		}
		if w.rtl {
			flags |= dtRtlReading
		}
		drawTextW.Call(udmi.dis.hDC, uintptr(unsafe.Pointer(&buf[0])), n, uintptr(unsafe.Pointer(&textRect)), flags)
		setTextColor.Call(udmi.dis.hDC, oldColor)
		setBkMode.Call(udmi.dis.hDC, oldMode)
		if oldFont != 0 {
			selectObject.Call(udmi.dis.hDC, oldFont)
		}
	}
	return 1, true
}

// paintMenuBarBottomBorder paints the non-client separator line DefWindowProc
// draws between the bottom of the menu bar and the top of the client area.
func (w *window) paintMenuBarBottomBorder() {
	if !w.blendsMenuBar() {
		return
	}
	_, borderRect, ok := w.menuBarWindowRect()
	if !ok || borderRect.Bottom <= borderRect.Top || borderRect.Right <= borderRect.Left {
		return
	}
	dc, _, _ := menuGetWindowDC.Call(w.hwnd)
	if dc == 0 {
		return
	}
	defer menuReleaseDC.Call(w.hwnd, dc)
	fillHDCColor(dc, &borderRect, colorToColorRef(w.chrome.background))
}
