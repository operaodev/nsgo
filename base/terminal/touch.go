package terminal

import (
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/vt"
	"github.com/nsgo-dev/nsgo/base/terminal/locales"
	"github.com/nsgo-dev/nsgo/core"
)

// Ref reaches a View's selection and clipboard, for the app's menus: a
// base.ContextMenu around the view opens at the pointer on desktops and,
// after a long press, as a sheet on touch screens, where the press first
// selects the word under the finger.
type Ref struct{ v *view }

// Selected reports whether text is selected; it is a signal, so a menu
// item's Disabled follows it.
func (r *Ref) Selected() bool { return r.v != nil && r.v.selected.Get() }

// SelectedText returns the selected text as Copy would put it on the clipboard: soft-wrapped lines joined and trailing spaces trimmed. It is "" without a selection. Call it from an event, as it is not a signal; Selected is.
func (r *Ref) SelectedText() string {
	if r.v == nil {
		return ""
	}
	return r.v.selectedText()
}

// Copy puts the selection on the clipboard.
func (r *Ref) Copy() {
	if r.v != nil {
		r.v.copy()
	}
}

// Paste pastes what the clipboard holds, bracketed as the program asks.
func (r *Ref) Paste() {
	if r.v != nil {
		r.v.paste()
	}
}

// PasteFromSelection pastes the primary selection, bracketed as the program
// asks. It is a no-op where the platform has no primary selection.
func (r *Ref) PasteFromSelection() {
	if r.v != nil {
		r.v.pasteFromSelection()
	}
}

// SelectAll selects the scrollback and the screen.
func (r *Ref) SelectAll() {
	if r.v != nil {
		r.v.selectAll()
	}
}

// ClearSelection lets go of the selection.
func (r *Ref) ClearSelection() {
	if v := r.v; v != nil && v.t != nil {
		v.t.mu.Lock()
		changed := v.setSelectionLocked(nil)
		needMain, needOverlay, selChanged, anySel := false, false, false, false
		if changed {
			needMain, needOverlay, selChanged, anySel = v.syncSelectionLocked()
		}
		v.t.mu.Unlock()
		v.finishSelectionUpdate(needMain, needOverlay, selChanged, anySel)
	}
}

// Focus gives the view the keyboard focus, which shows a software
// keyboard.
func (r *Ref) Focus() {
	if r.v != nil {
		r.v.sinkRef.Focus()
	}
}

// SetGridSize sets explicit grid dimensions in cells for the mounted view and
// applies them to its backing PTY. A zero or negative dimension returns that
// axis to automatic sizing from the view's pixel bounds.
func (r *Ref) SetGridSize(cols, rows int) {
	if r != nil && r.v != nil {
		r.v.gridSize.Set([2]int{clampGridDim(cols), clampGridDim(rows)})
	}
}

// ScrollToTop scrolls the mounted view's viewport to the top of the scrollback.
// It has no effect while the alternate screen is active.
func (r *Ref) ScrollToTop() {
	if r != nil && r.v != nil {
		r.v.scrollToTop()
	}
}

// ScrollToBottom scrolls the mounted view's viewport to the bottom (the active
// screen). It has no effect while the alternate screen is active.
func (r *Ref) ScrollToBottom() {
	if r != nil && r.v != nil {
		r.v.scrollToBottom()
	}
}

// ScrollLines scrolls the mounted view's viewport by lines rows (negative up
// into scrollback, positive down toward the active screen). It has no effect
// while the alternate screen is active.
func (r *Ref) ScrollLines(lines int) {
	if r != nil && r.v != nil {
		r.v.scrollLines(lines)
	}
}

// ScrollPages scrolls the mounted view's viewport by pages viewport heights
// (negative up into scrollback, positive down toward the active screen). It
// has no effect while the alternate screen is active.
func (r *Ref) ScrollPages(pages int) {
	if r != nil && r.v != nil {
		r.v.scrollPages(pages)
	}
}

// DefaultKeyBar is the keys the key bar shows when View.KeyBarKeys is
// nil: those a software keyboard lacks, Control and Alt applying to the
// next key.
var DefaultKeyBar = []string{"escape", "tab", "ctrl", "alt", "left", "up", "down", "right", "|", "~", "/", "-"}

// keepKeyboard keeps a software keyboard showing through taps on the
// view's scroll views, which by default dismiss it: the key bar's keys
// would go before their press ended.
var keepKeyboard = core.ScrollBehavior{KeyboardShouldPersistTaps: core.KeyboardTapsAlways}

// keyBar is the bar of keys over a software keyboard, while the view has
// the focus on a touch screen.
func (v *view) keyBar() core.Node {
	p := &v.p
	names := p.KeyBarKeys
	if names == nil {
		names = DefaultKeyBar
	}
	return core.Show{When: func() bool {
		return !p.NoKeyBar && !p.ReadOnly && v.focused.Get() && !v.cx.Env().Desktop()
	}, Then: func(cx *core.Scope) core.Node {
		m := locales.For(cx)
		var keys []core.Node
		for _, name := range names {
			text, label := keyCap(m, name)
			var pressed func() bool
			switch name {
			case "ctrl":
				pressed = v.ctrlOn.Get
			case "alt":
				pressed = v.altOn.Get
			}
			on := pressed
			if on == nil {
				on = func() bool { return false }
			}
			keys = append(keys, core.View{
				Role: core.RoleButton, Label: label, NoFocus: true, Pressed: pressed, TestID: v.testID("key-" + name),
				ClassFunc: func() string {
					if on() {
						return strings.TrimSpace(p.KeyClass + " " + p.KeyOnClass)
					}
					return p.KeyClass
				},
				StyleFunc: func() core.Style {
					s := merge(p.KeyStyle, p.KeyStyleFunc)
					if on() {
						s = s.Merge(merge(p.KeyOnStyle, p.KeyOnStyleFunc))
					}
					return s
				},
				OnPress:  func(core.PressEvent) { v.barKey(name) },
				Children: []core.Node{core.Text{Content: text}},
			})
		}
		return core.Scroll{Horizontal: true, HideIndicator: true, Behavior: keepKeyboard, Class: p.KeyBarClass, Style: p.KeyBarStyle, StyleFunc: p.KeyBarStyleFunc,
			Children: []core.Node{core.View{Style: core.Style{Direction: core.Row}, Children: keys}}}
	}}
}

// testID is a part's test ID: the view's, a dash and the part's, none
// without the view's.
func (v *view) testID(part string) string {
	if v.p.TestID == "" {
		return ""
	}
	return v.p.TestID + "-" + part
}

// merge is a part's style with its StyleFunc's over it.
func merge(s core.Style, fn func() core.Style) core.Style {
	if fn == nil {
		return s
	}
	return s.Merge(fn())
}

// keyCap is what a key of the bar shows and says.
func keyCap(m locales.Messages, name string) (text, label string) {
	switch name {
	case "escape":
		return m.KeyEscape(), m.KeyEscape()
	case "tab":
		return m.KeyTab(), m.KeyTab()
	case "ctrl":
		return m.KeyControl(), m.KeyControl()
	case "alt":
		return m.KeyAlt(), m.KeyAlt()
	case "left":
		return "←", m.KeyLeft()
	case "right":
		return "→", m.KeyRight()
	case "up":
		return "↑", m.KeyUp()
	case "down":
		return "↓", m.KeyDown()
	case "home":
		return m.KeyHome(), m.KeyHome()
	case "end":
		return m.KeyEnd(), m.KeyEnd()
	case "pageup":
		return "⇞", m.KeyPageUp()
	case "pagedown":
		return "⇟", m.KeyPageDown()
	}
	return name, name
}

// barKey presses a key of the bar: Control and Alt latch for the next
// key, which takes them; a character types as if typed.
func (v *view) barKey(name string) {
	switch name {
	case "ctrl":
		v.ctrlOn.Set(!v.ctrlOn.GetUntracked())
		return
	case "alt":
		v.altOn.Set(!v.altOn.GetUntracked())
		return
	}
	if _, ok := keys[name]; ok && len(name) > 1 {
		v.key(v.latched() + name)
		return
	}
	v.typed(name)
}

// latched returns the modifiers Control and Alt latched for the next key,
// as core names them, and lets go of them.
func (v *view) latched() string {
	var mods string
	if v.ctrlOn.GetUntracked() {
		mods += "ctrl+"
		v.ctrlOn.Set(false)
	}
	if v.altOn.GetUntracked() {
		mods += "alt+"
		v.altOn.Set(false)
	}
	return mods
}

// linkTap is a finger's press on a link, which opens it as a tap: ended says the finger lifted on the link, pressed that the platform took the touch for a press. Either comes first, and a tap that only stops a gliding scroll view is no press.
type linkTap struct {
	link           Link
	ended, pressed bool
}

// touch follows a lone finger that goes down on a link, as no key can be held to open one. Another finger, or a scroll taking the touch, lets go of the link.
func (v *view) touch(e core.TouchEvent) {
	switch e.Phase {
	case core.TouchStart:
		v.linkTap = linkTap{}
		if len(e.Touches) == 1 && v.fingerlike(e.Touches[0].Pointer) {
			v.linkTap.link = v.tappableLink(e.Touches[0].Position)
		}
	case core.TouchEnd:
		if v.linkTap.link.URL == "" || len(e.Touches) != 1 {
			return
		}
		if v.tappableLink(e.Touches[0].Position) != v.linkTap.link {
			v.linkTap = linkTap{}
			return
		}
		v.linkTap.ended = true
		v.openTapped()
	case core.TouchCancel:
		v.linkTap = linkTap{}
	}
}

// fingerlike reports whether pointer presses as a finger does: a pen too, but on desktops, where it is a mouse.
func (v *view) fingerlike(pointer core.PointerKind) bool {
	return pointer == core.PointerTouch || pointer == core.PointerPen && !core.Untracked(v.cx, v.cx.Env().Desktop)
}

// tappableLink returns the link a tap at p opens: a program's hyperlink or a URL, but no path found in the text, or a tap meant for the keyboard would open whichever file a listing names there.
func (v *view) tappableLink(p core.Point) Link {
	t := v.t
	if t == nil || v.cellW <= 0 || v.cellH <= 0 {
		return Link{}
	}
	col, row, _, _ := v.cellAt(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.term == nil {
		return Link{}
	}
	l := v.linkAt(col, row)
	if l.found {
		return Link{}
	}
	return l.target()
}

// tapping reports whether a press by pointer is that of a finger on a link, letting go of one whose touch never became a press once the mouse presses.
func (v *view) tapping(pointer core.PointerKind) bool {
	if pointer == core.PointerMouse {
		v.linkTap = linkTap{}
	}
	return v.linkTap.link.URL != ""
}

// openTapped opens the link a finger pressed once its touch was a tap.
func (v *view) openTapped() {
	if tap := v.linkTap; tap.ended && tap.pressed {
		v.linkTap = linkTap{}
		v.openLink(tap.link)
	}
}

// longPress selects the word under a finger, as a double click does.
func (v *view) longPress(e core.PressEvent) {
	t := v.t
	if t == nil || v.cx.Env().Desktop() {
		return
	}
	if v.linkTap.link.URL != "" {
		// No tap on the link after all: it takes the focus pressDown left.
		v.linkTap = linkTap{}
		v.focusSink()
	}
	needMain, needOverlay, selChanged, anySel := false, false, false, false
	t.mu.Lock()
	if t.term != nil && v.ensureGesture() {
		col, row, px, py := v.cellAt(e.Position)
		if ref, ok := t.term.CellAt(col, row); ok {
			now := uint64(time.Now().UnixNano())
			v.gesture.Reset(t.term)
			v.gesture.Press(t.term, ref, px, py, now)
			changed := false
			if s, ok := v.gesture.Press(t.term, ref, px, py, now+1); ok {
				changed = v.setSelectionLocked(&s)
			}
			v.gesture.Release(t.term, &ref)
			if changed {
				needMain, needOverlay, selChanged, anySel = v.syncSelectionLocked()
			}
		}
	}
	t.mu.Unlock()
	v.finishSelectionUpdate(needMain, needOverlay, selChanged, anySel)
	if anySel {
		v.copySelectionOnSelect()
	}
}

// ensureGesture makes the selection gesture; t.mu is held.
func (v *view) ensureGesture() bool {
	if v.gesture == nil {
		g, err := vt.NewGesture(uint64(500*time.Millisecond), 5*float64(v.ratio))
		if err != nil {
			return false
		}
		v.gesture = g
	}
	return true
}

// paste offers the clipboard snapshot to Kitty programs, or pastes text.
func (v *view) paste() {
	if v.clipboard != nil && !v.p.ReadOnly {
		v.clipboard.pasteClipboard()
	}
}

// pasteFromSelection pastes the primary selection into the program.
func (v *view) pasteFromSelection() {
	if v.clipboard != nil && !v.p.ReadOnly {
		v.clipboard.pasteSelection()
	}
}

// keyboardOverlap is how far a software keyboard covers the view's bottom,
// which the grid leaves to it.
func (v *view) keyboardOverlap() core.Points {
	env := v.cx.Env()
	kb := env.KeyboardHeight()
	b := v.bounds.Get()
	if kb <= 0 || b.Size.Height <= 0 {
		return 0
	}
	bottom := b.Origin.Y + b.Size.Height
	return min(max(bottom-(env.Window().Height-kb), 0), b.Size.Height)
}
