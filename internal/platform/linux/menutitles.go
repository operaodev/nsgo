//go:build linux && !android

package linux

import (
	"sync"

	"github.com/ebitengine/purego"
)

// With a menu of the bar open, GTK opens that of any title the pointer enters. GTK before 4.22 also says that the pointer entered a title as a menu closes, and not always the one under it, though the pointer has not moved: an arrow key's next menu closes at once for the one before, whose opening closes it again, without end (#6736). So GTK's own handlers of the titles are blocked while a menu of the bar shows, and NSGo opens the menu of a title the pointer did move to.

var (
	gtkEventControllerMotionGetType func() uintptr
	gdkDeviceGetSurfaceAtPosition   func(device uintptr, x, y *float64) uintptr
	gtkWidgetContains               func(widget uintptr, x, y float64) int32
	gSignalLookup                   func(name *byte, kind uintptr) uint32
	gSignalHandlersBlockMatched     func(instance uintptr, mask, signal, detail uint32, closure, fn, data uintptr) uint32
	gSignalHandlersUnblockMatched   func(instance uintptr, mask, signal, detail uint32, closure, fn, data uintptr) uint32
	bindMenuTitles                  = sync.OnceFunc(func() {
		purego.RegisterLibFunc(&gtkEventControllerMotionGetType, gtkLib, "gtk_event_controller_motion_get_type")
		purego.RegisterLibFunc(&gdkDeviceGetSurfaceAtPosition, gtkLib, "gdk_device_get_surface_at_position")
		purego.RegisterLibFunc(&gtkWidgetContains, gtkLib, "gtk_widget_contains")
		purego.RegisterLibFunc(&gSignalLookup, gobjectLib, "g_signal_lookup")
		purego.RegisterLibFunc(&gSignalHandlersBlockMatched, gobjectLib, "g_signal_handlers_block_matched")
		purego.RegisterLibFunc(&gSignalHandlersUnblockMatched, gobjectLib, "g_signal_handlers_unblock_matched")
	})
)

// watchBarTitle follows the pointer onto a title of the menu bar.
func (w *window) watchBarTitle(title uintptr) {
	key := cstr("nsgo-title-watched")
	if gObjectGetData(title, key) != 0 {
		return
	}
	gObjectSetData(title, key, 1)
	motion := gtkEventControllerMotionNew()
	gSignalConnect(motion, "enter", cbBarTitleMotion, w.handle)
	gSignalConnect(motion, "motion", cbBarTitleMotion, w.handle)
	gSignalConnect(motion, "leave", cbBarTitleLeave, w.handle)
	gtkWidgetAddController(title, motion)
}

// holdBarTitles blocks GTK's handlers of the pointer entering the bar's titles, or lets them run again.
func (w *window) holdBarTitles(hold bool) {
	const byIDAndData = 1<<0 | 1<<4 // G_SIGNAL_MATCH_ID | G_SIGNAL_MATCH_DATA: GTK's have no data, watchBarTitle's has
	kind := gtkEventControllerMotionGetType()
	enter := gSignalLookup(cstr("enter"), kind)
	if hold && !w.titlesHeld {
		// The bar may have come up under a resting pointer.
		w.pointerTitle = w.titleUnderPointer()
	}
	w.titlesHeld = hold
	key := cstr("nsgo-title-held")
	for title := gtkWidgetGetFirstChild(w.menuBar); title != 0; title = gtkWidgetGetNextSibling(title) {
		if (gObjectGetData(title, key) != 0) == hold {
			continue
		}
		gObjectSetData(title, key, uintptr(boolInt(hold)))
		controllers := gtkWidgetObserveControllers(title)
		for i := range gListModelGetNItems(controllers) {
			c := gListModelGetItem(controllers, i)
			if gTypeIsA(c, kind) != 0 {
				if hold {
					gSignalHandlersBlockMatched(c, byIDAndData, enter, 0, 0, 0, 0)
				} else {
					gSignalHandlersUnblockMatched(c, byIDAndData, enter, 0, 0, 0, 0)
				}
			}
			gObjectUnref(c)
		}
		gObjectUnref(controllers)
	}
}

// barTitleMotionCallback follows the pointer entering or moving over a title.
func barTitleMotionCallback(_ uintptr, _, _ float64, data uintptr) { windowOf(data).followTitle() }

// barTitleLeaveCallback follows the pointer leaving a title.
func barTitleLeaveCallback(_, data uintptr) { windowOf(data).followTitle() }

// followTitle opens the menu of the title the pointer has moved to while another of the bar shows. It asks where the pointer is, as GTK may name the wrong title.
func (w *window) followTitle() {
	if w == nil || w.closing.Load() || w.menuBar == 0 {
		return
	}
	title := w.titleUnderPointer()
	if title == w.pointerTitle {
		return
	}
	w.pointerTitle = title
	if title == 0 || !w.barMenuOpen() {
		return
	}
	if menu := titleMenu(title); menu != 0 && gtkWidgetGetVisible(menu) == 0 {
		gtkWidgetActivate(title)
	}
}

// titleMenu is the menu of a title of the bar.
func titleMenu(title uintptr) uintptr {
	popover := gtkPopoverGetType()
	for child := gtkWidgetGetFirstChild(title); child != 0; child = gtkWidgetGetNextSibling(child) {
		if gTypeIsA(child, popover) != 0 {
			return child
		}
	}
	return 0
}

// titleUnderPointer is the title of the bar the pointer is over now, 0 for none.
func (w *window) titleUnderPointer() uintptr {
	seat, surface := gdkDisplayGetDefaultSeat(gdkDisplayGetDefault()), gtkNativeGetSurface(w.win)
	if seat == 0 || surface == 0 {
		return 0
	}
	pointer := gdkSeatGetPointer(seat)
	if pointer == 0 {
		return 0
	}
	var x, y, dx, dy float64
	// An open menu is a surface of its own.
	if gdkDeviceGetSurfaceAtPosition(pointer, &x, &y) != surface {
		return 0
	}
	gtkNativeGetSurfaceTransform(w.win, &dx, &dy)
	at := graphenePoint{float32(x - dx), float32(y - dy)}
	for title := gtkWidgetGetFirstChild(w.menuBar); title != 0; title = gtkWidgetGetNextSibling(title) {
		var p graphenePoint
		if gtkWidgetComputePoint(w.win, title, &at, &p) != 0 && gtkWidgetContains(title, float64(p.x), float64(p.y)) != 0 {
			return title
		}
	}
	return 0
}
