//go:build linux && !android

package linux

import (
	"math"
	"slices"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK 4.10+ added tree-navigation virtual functions to GtkAccessibleInterface:
// get_accessible_parent, get_first_accessible_child, get_next_accessible_sibling
// and get_bounds. GtkAtSpiContext walks those virtual functions directly on
// every AT-SPI child/parent/extents query whenever GtkATContext's custom parent
// pointer is unset.
//
// Note: we deliberately implement the GtkAccessibleInterface vtable slots on
// NsgoView and NsgoPassView rather than calling
// gtk_accessible_update_next_accessible_sibling, because GTK 4's
// gtk_accessible_update_next_accessible_sibling calls g_object_unref on the
// weak accessible_parent pointer returned by gtk_at_context_get_accessible_parent
// without holding a reference, prematurely disposing the parent widget.

const (
	ptrSize             = unsafe.Sizeof(uintptr(0))
	slotAccessGetParent = 4 * ptrSize
	slotAccessGetFirst  = 5 * ptrSize
	slotAccessGetNext   = 6 * ptrSize
	slotAccessGetBounds = 7 * ptrSize
)

var accessOrder struct {
	once                                     sync.Once
	ready                                    bool
	interfacePeek                            func(uintptr, uintptr) uintptr
	parentGetParent                          func(uintptr) uintptr
	parentGetFirstChild                      func(uintptr) uintptr
	parentGetNextSibling                     func(uintptr) uintptr
	parentGetBounds                          func(uintptr, *int32, *int32, *int32, *int32) int32
	cbInit, cbParent, cbFirst, cbNext, cbBox uintptr
}

func registerAccessOrderInterface(viewGType, passGType uintptr) {
	a := &accessOrder
	a.once.Do(func() {
		if gtkGetMinorVersion == nil || gtkGetMinorVersion() < 10 || gtkLib == 0 || gobjectLib == 0 {
			return
		}
		_, err1 := purego.Dlsym(gtkLib, "gtk_accessible_get_accessible_parent")
		_, err2 := purego.Dlsym(gtkLib, "gtk_accessible_get_first_accessible_child")
		_, err3 := purego.Dlsym(gtkLib, "gtk_accessible_get_next_accessible_sibling")
		_, err4 := purego.Dlsym(gtkLib, "gtk_accessible_get_bounds")
		symPeek, err5 := purego.Dlsym(gobjectLib, "g_type_interface_peek")
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
			return
		}
		purego.RegisterFunc(&a.interfacePeek, symPeek)

		widgetIface := a.interfacePeek(gTypeClassRef(gtkWidgetGetType()), gtkAccessibleGetType())
		if widgetIface == 0 {
			return
		}
		parentFn := *(*uintptr)(cPointer(widgetIface + slotAccessGetParent))
		firstFn := *(*uintptr)(cPointer(widgetIface + slotAccessGetFirst))
		nextFn := *(*uintptr)(cPointer(widgetIface + slotAccessGetNext))
		boundsFn := *(*uintptr)(cPointer(widgetIface + slotAccessGetBounds))
		if parentFn == 0 || firstFn == 0 || nextFn == 0 || boundsFn == 0 {
			return
		}
		purego.RegisterFunc(&a.parentGetParent, parentFn)
		purego.RegisterFunc(&a.parentGetFirstChild, firstFn)
		purego.RegisterFunc(&a.parentGetNextSibling, nextFn)
		purego.RegisterFunc(&a.parentGetBounds, boundsFn)

		a.cbParent = newCallback(accessGetParentCallback)
		a.cbFirst = newCallback(accessGetFirstChildCallback)
		a.cbNext = newCallback(accessGetNextSiblingCallback)
		a.cbBox = newCallback(accessGetBoundsCallback)
		a.cbInit = newCallback(accessOrderIfaceInit)
		info := gInterfaceInfo{init: a.cbInit}
		gTypeAddInterfaceStatic(viewGType, gtkAccessibleGetType(), &info)
		gTypeAddInterfaceStatic(passGType, gtkAccessibleGetType(), &info)
		a.ready = true
	})
}

func accessOrderIfaceInit(iface, _ uintptr) {
	setSlot(iface, slotAccessGetParent, accessOrder.cbParent)
	setSlot(iface, slotAccessGetFirst, accessOrder.cbFirst)
	setSlot(iface, slotAccessGetNext, accessOrder.cbNext)
	setSlot(iface, slotAccessGetBounds, accessOrder.cbBox)
}

func accessGetParentCallback(self uintptr) uintptr {
	if r, ok := lookupWidget(self); ok && r.w != nil {
		if parent := r.w.customAccessParents[self]; parent != 0 {
			if _, pok := lookupWidget(parent); pok {
				gObjectRef(parent)
				return parent
			}
		}
	}
	return accessOrder.parentGetParent(self)
}

func accessGetFirstChildCallback(self uintptr) uintptr {
	if r, ok := lookupWidget(self); ok && r.w != nil && r.v != nil {
		if r.scrollContent {
			if len(r.w.accessChains[r.v]) > 0 {
				return 0
			}
		} else if r.popup == nil {
			if chain := r.w.accessChains[r.v]; len(chain) > 0 && r.w.accessChainWidgets[r.v] == self {
				if _, cok := lookupWidget(chain[0]); cok {
					gObjectRef(chain[0])
					return chain[0]
				}
			}
		}
	}
	return accessOrder.parentGetFirstChild(self)
}

func accessGetNextSiblingCallback(self uintptr) uintptr {
	if r, ok := lookupWidget(self); ok && r.w != nil {
		if next, custom := r.w.customAccessNext[self]; custom {
			if next != 0 {
				gObjectRef(next)
			}
			return next
		}
	}
	return accessOrder.parentGetNextSibling(self)
}

func accessGetBoundsCallback(self uintptr, x, y, width, height *int32) int32 {
	if r, ok := lookupWidget(self); ok && r.w != nil && r.v != nil && !r.scrollContent && r.popup == nil {
		if p := r.v.parent; p != nil && p.scrollContent != 0 && r.w.customAccessParents[self] == p.widget &&
			gtkWidgetGetParent(self) == p.scrollContent {
			if gtkWidgetGetRealized(self) == 0 {
				return 0
			}
			var rect grapheneRect
			if gtkWidgetComputeBounds(self, p.widget, &rect) == 0 {
				*x, *y, *width, *height = 0, 0, 0, 0
				return 1
			}
			ix := int32(math.Floor(float64(rect.x)))
			iy := int32(math.Floor(float64(rect.y)))
			iw := int32(math.Ceil(float64(rect.x+rect.w))) - ix
			ih := int32(math.Ceil(float64(rect.y+rect.h))) - iy
			*x, *y, *width, *height = ix, iy, iw, ih
			return 1
		}
	}
	return accessOrder.parentGetBounds(self, x, y, width, height)
}

// clearCustomAccessParent removes widget from any active accessible sibling
// chain before it is unparented or destroyed.
func (w *window) clearCustomAccessParent(widget uintptr) {
	if w == nil || widget == 0 {
		return
	}
	next, hadNext := w.customAccessNext[widget]
	_, hadParent := w.customAccessParents[widget]
	if !hadNext && !hadParent {
		return
	}
	delete(w.customAccessParents, widget)
	delete(w.customAccessNext, widget)
	for k, v := range w.customAccessNext {
		if v == widget {
			if hadNext {
				w.customAccessNext[k] = next
			} else {
				w.customAccessNext[k] = 0
			}
		}
	}
	for p, chain := range w.accessChains {
		if idx := slices.Index(chain, widget); idx >= 0 {
			chain = slices.Delete(chain, idx, idx+1)
			if len(chain) == 0 {
				delete(w.accessChains, p)
				delete(w.accessChainWidgets, p)
			} else {
				w.accessChains[p] = chain
			}
		}
	}
}

// dropAccessOrder clears any custom accessible child chain owned by p.
func (w *window) dropAccessOrder(p *view) {
	if w == nil || p == nil || len(w.accessChains) == 0 {
		return
	}
	chain, ok := w.accessChains[p]
	if !ok {
		return
	}
	parentWidget := w.accessChainWidgets[p]
	delete(w.accessChains, p)
	delete(w.accessChainWidgets, p)
	for _, wid := range chain {
		if w.customAccessParents[wid] == parentWidget {
			delete(w.customAccessParents, wid)
			delete(w.customAccessNext, wid)
		}
	}
}

// syncAccessOrders reconciles the GTK accessible sibling chains for every view
// with an active or recently cleared ItemTreeOrder.
func (w *window) syncAccessOrders() {
	if w == nil || !accessOrder.ready || (len(w.treeOrders) == 0 && len(w.accessChains) == 0) {
		return
	}
	for p := range w.accessChains {
		if len(w.treeOrders[p]) == 0 || p.deleted || p.dying || p.widget == 0 {
			w.dropAccessOrder(p)
		}
	}
	for p := range w.treeOrders {
		w.syncAccessOrder(p)
	}
}

// syncAccessOrder reconciles p's accessible child chain to match p.treeChildren().
func (w *window) syncAccessOrder(p *view) {
	if w == nil || !accessOrder.ready || p == nil {
		return
	}
	if p.deleted || p.dying || p.widget == 0 || len(w.treeOrders[p]) == 0 {
		w.dropAccessOrder(p)
		return
	}
	if _, ok := lookupWidget(p.widget); !ok {
		return
	}
	ordered := p.treeChildren()
	if p.scrollContent == 0 && slices.Equal(ordered, p.children) {
		w.dropAccessOrder(p)
		return
	}

	var want []uintptr
	for _, child := range ordered {
		if child == nil || child.deleted || child.dying || child.widget == 0 {
			continue
		}
		if _, ok := lookupWidget(child.widget); !ok {
			continue
		}
		parent := gtkWidgetGetParent(child.widget)
		if parent == p.widget || (p.scrollContent != 0 && parent == p.scrollContent) {
			want = append(want, child.widget)
		}
	}
	if len(want) == 0 {
		w.dropAccessOrder(p)
		return
	}

	// Preserve any trailing non-NsgoView overlay widget (such as a shader effect GLArea).
	var tailNonView uintptr
	seenView := false
	for c := gtkWidgetGetFirstChild(p.widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		if _, ok := lookupWidget(c); ok {
			seenView = true
			continue
		}
		if seenView {
			tailNonView = c
			break
		}
	}

	prev := w.accessChains[p]
	prevParent := w.accessChainWidgets[p]
	for _, wid := range prev {
		if prevParent != p.widget || !slices.Contains(want, wid) {
			if w.customAccessParents[wid] == prevParent {
				delete(w.customAccessParents, wid)
				delete(w.customAccessNext, wid)
			}
		}
	}
	if w.customAccessParents == nil {
		w.customAccessParents = map[uintptr]uintptr{}
		w.customAccessNext = map[uintptr]uintptr{}
	}
	for i, wid := range want {
		w.customAccessParents[wid] = p.widget
		next := tailNonView
		if i+1 < len(want) {
			next = want[i+1]
		}
		w.customAccessNext[wid] = next
	}
	if w.accessChains == nil {
		w.accessChains = map[*view][]uintptr{}
		w.accessChainWidgets = map[*view]uintptr{}
	}
	w.accessChains[p] = want
	w.accessChainWidgets[p] = p.widget
}
