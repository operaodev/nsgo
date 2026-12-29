package menutext

import (
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// IsEditingRole reports whether role is one of the standard text-editing menu
// roles whose enabled state and dispatch follow the focused editor, web view,
// active text selection, or app fallback.
func IsEditingRole(role driver.MenuRole) bool {
	return role.EditsText() || role == driver.MenuPasteAndMatchStyle
}

// EditRoleBindings returns the normalized single-stroke key-binding spellings
// corresponding to an Edit menu role on macOS (mac == true) or Windows/Linux
// (mac == false).
func EditRoleBindings(role driver.MenuRole, mac bool) []string {
	if mac {
		switch role {
		case driver.MenuUndo:
			return []string{"mod+z", "meta+z"}
		case driver.MenuRedo:
			return []string{"mod+shift+z", "shift+meta+z"}
		case driver.MenuCut:
			return []string{"mod+x", "meta+x"}
		case driver.MenuCopy:
			return []string{"mod+c", "meta+c"}
		case driver.MenuPaste:
			return []string{"mod+v", "meta+v"}
		case driver.MenuSelectAll:
			return []string{"mod+a", "meta+a"}
		}
		return nil
	}
	switch role {
	case driver.MenuUndo:
		return []string{"mod+z", "ctrl+z"}
	case driver.MenuRedo:
		return []string{"ctrl+y", "mod+y", "mod+shift+z", "ctrl+shift+z"}
	case driver.MenuCut:
		return []string{"mod+x", "ctrl+x"}
	case driver.MenuCopy:
		return []string{"mod+c", "ctrl+c"}
	case driver.MenuPaste:
		return []string{"mod+v", "ctrl+v"}
	case driver.MenuSelectAll:
		return []string{"mod+a", "ctrl+a"}
	}
	return nil
}

// MatchEditBinding returns the newest active single-stroke key binding in keys
// that handles role for the current focus use when no IME composition is active.
func MatchEditBinding(keys []driver.KeyBinding, role driver.MenuRole, focus driver.KeyUse, composing, mac bool) (uint32, bool) {
	if composing || len(keys) == 0 {
		return 0, false
	}
	names := EditRoleBindings(role, mac)
	if len(names) == 0 {
		return 0, false
	}
	for _, b := range slices.Backward(keys) {
		if b.Key == "" || driver.IsMultiStrokeKey(b.Key) || !b.FiresOver(focus) {
			continue
		}
		if slices.Contains(names, b.Key) {
			return b.ID, true
		}
	}
	return 0, false
}

// EditState describes a window's focused editing state for validating editing
// menu roles when opening or showing a menu.
type EditState struct {
	// HasBinding is set when an active single-stroke key binding handles the role where the focus is, outside fields and web views.
	HasBinding bool
	// FieldFocused is set when a native text input owns keyboard focus.
	FieldFocused bool
	// FieldActions are the EditAction bits the focused text input can currently perform.
	FieldActions driver.EditAction
	// FieldCanDelete is set when the focused text input is editable and has a non-empty selection.
	FieldCanDelete bool
	// WebFocused is set when a hosted web view owns keyboard focus.
	WebFocused bool
	// HasSelectionArea is set when a read-only text selection area is active in the window.
	HasSelectionArea bool
	// HasSelectedText is set when that read-only text selection area has non-empty selected text.
	HasSelectedText bool
}

// ValidateEditingRole reports whether an enabled menu item of role (with
// hasFallback set when MenuItem.OnSelect is present) should be enabled for st.
func ValidateEditingRole(role driver.MenuRole, hasFallback bool, st EditState) bool {
	if !IsEditingRole(role) {
		return true
	}
	if st.FieldFocused {
		switch role {
		case driver.MenuUndo:
			return st.FieldActions&driver.EditUndo != 0
		case driver.MenuRedo:
			return st.FieldActions&driver.EditRedo != 0
		case driver.MenuCut:
			return st.FieldActions&driver.EditCut != 0
		case driver.MenuCopy:
			return st.FieldActions&driver.EditCopy != 0
		case driver.MenuPaste, driver.MenuPasteAndMatchStyle:
			return st.FieldActions&driver.EditPaste != 0
		case driver.MenuDelete:
			return st.FieldCanDelete
		case driver.MenuSelectAll:
			return st.FieldActions&driver.EditSelectAll != 0
		}
		return false
	}
	if st.WebFocused || st.HasBinding {
		return true
	}
	switch role {
	case driver.MenuCopy:
		if st.HasSelectedText {
			return true
		}
	case driver.MenuSelectAll:
		if st.HasSelectionArea {
			return true
		}
	}
	return hasFallback
}
