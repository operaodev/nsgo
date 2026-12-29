package menutext

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestMatchEditBinding(t *testing.T) {
	keys := []driver.KeyBinding{
		{ID: 1, Key: "mod+z"},
		{ID: 2, Key: "mod+shift+z"},
		{ID: 3, Key: "ctrl+y"},
		{ID: 4, Key: "mod+c"},
		{ID: 5, Key: "mod+z mod+x", InText: true},
	}
	if id, ok := MatchEditBinding(keys, driver.MenuUndo, 0, false, false); !ok || id != 1 {
		t.Fatalf("MenuUndo unfocused = (%d, %v), want (1, true)", id, ok)
	}
	if id, ok := MatchEditBinding(keys, driver.MenuRedo, 0, false, false); !ok || id != 3 {
		t.Fatalf("MenuRedo unfocused = (%d, %v), want newest (3, true)", id, ok)
	}
	if id, ok := MatchEditBinding(keys[:2], driver.MenuRedo, 0, false, false); !ok || id != 2 {
		t.Fatalf("MenuRedo mod+shift+z = (%d, %v), want (2, true)", id, ok)
	}
	// Non-InText bindings yield while editing text; KeyAlways (InText) bindings fire.
	if id, ok := MatchEditBinding(keys, driver.MenuUndo, driver.KeyUseText, false, false); ok || id != 0 {
		t.Fatalf("MenuUndo while editing without InText = (%d, %v), want (0, false)", id, ok)
	}
	inText := append(keys, driver.KeyBinding{ID: 9, Key: "mod+z", InText: true})
	if id, ok := MatchEditBinding(inText, driver.MenuUndo, driver.KeyUseText, false, false); !ok || id != 9 {
		t.Fatalf("MenuUndo while editing with InText = (%d, %v), want (9, true)", id, ok)
	}
	// Unbound roles match nothing, and macOS writes its shortcuts with Command.
	if id, ok := MatchEditBinding(keys, driver.MenuPaste, 0, false, false); ok || id != 0 {
		t.Fatalf("MenuPaste unbound = (%d, %v), want (0, false)", id, ok)
	}
	if id, ok := MatchEditBinding([]driver.KeyBinding{{ID: 7, Key: "meta+z"}}, driver.MenuUndo, 0, false, true); !ok || id != 7 {
		t.Fatalf("MenuUndo meta+z on macOS = (%d, %v), want (7, true)", id, ok)
	}
	if id, ok := MatchEditBinding([]driver.KeyBinding{{ID: 7, Key: "ctrl+z"}}, driver.MenuUndo, 0, false, true); ok || id != 0 {
		t.Fatalf("MenuUndo ctrl+z on macOS = (%d, %v), want (0, false)", id, ok)
	}
	// Active IME composition suppresses key bindings.
	if id, ok := MatchEditBinding(inText, driver.MenuUndo, driver.KeyUseText, true, false); ok || id != 0 {
		t.Fatalf("MenuUndo while composing = (%d, %v), want (0, false)", id, ok)
	}
}

func TestValidateEditingRole(t *testing.T) {
	roles := []driver.MenuRole{
		driver.MenuUndo, driver.MenuRedo, driver.MenuCut, driver.MenuCopy,
		driver.MenuPaste, driver.MenuPasteAndMatchStyle, driver.MenuDelete, driver.MenuSelectAll,
	}

	// Unfocused: disabled without fallback, enabled with OnSelect fallback.
	for _, r := range roles {
		if ValidateEditingRole(r, false, EditState{}) {
			t.Errorf("unfocused %s without fallback enabled, want disabled", r.Label())
		}
		if !ValidateEditingRole(r, true, EditState{}) {
			t.Errorf("unfocused %s with fallback disabled, want enabled", r.Label())
		}
	}

	// Focused field claims editing roles: even with hasFallback, disabled actions stay disabled.
	emptyField := EditState{FieldFocused: true, FieldActions: driver.EditSelectAll}
	for _, r := range roles {
		want := r == driver.MenuSelectAll
		if got := ValidateEditingRole(r, true, emptyField); got != want {
			t.Errorf("empty-history focused field %s (with fallback) = %v, want %v", r.Label(), got, want)
		}
	}

	// Focused field with undo, clipboard, and selection (editable vs read-only vs masked).
	activeField := EditState{
		FieldFocused:   true,
		FieldActions:   driver.EditUndo | driver.EditCut | driver.EditCopy | driver.EditPaste | driver.EditSelectAll,
		FieldCanDelete: true,
	}
	for _, r := range roles {
		want := r != driver.MenuRedo
		if got := ValidateEditingRole(r, false, activeField); got != want {
			t.Errorf("active focused field %s = %v, want %v", r.Label(), got, want)
		}
	}

	readOnlySelected := EditState{
		FieldFocused: true,
		FieldActions: driver.EditCopy | driver.EditSelectAll,
	}
	for _, r := range roles {
		want := r == driver.MenuCopy || r == driver.MenuSelectAll
		if got := ValidateEditingRole(r, true, readOnlySelected); got != want {
			t.Errorf("read-only selected field %s = %v, want %v", r.Label(), got, want)
		}
	}

	// Read-only selection area without focused field: Select All always enabled; Copy only when text selected (or fallback).
	collapsedArea := EditState{HasSelectionArea: true}
	if !ValidateEditingRole(driver.MenuSelectAll, false, collapsedArea) {
		t.Error("SelectionArea collapsed: Select All disabled")
	}
	if ValidateEditingRole(driver.MenuCopy, false, collapsedArea) {
		t.Error("SelectionArea collapsed without fallback: Copy enabled")
	}
	if !ValidateEditingRole(driver.MenuCopy, true, collapsedArea) {
		t.Error("SelectionArea collapsed with fallback: Copy disabled")
	}
	selectedArea := EditState{HasSelectionArea: true, HasSelectedText: true}
	if !ValidateEditingRole(driver.MenuCopy, false, selectedArea) {
		t.Error("SelectionArea with selected text: Copy disabled")
	}
	if ValidateEditingRole(driver.MenuCut, false, selectedArea) {
		t.Error("SelectionArea with selected text: Cut enabled")
	}

	// Active key binding enables role even without a focused field or fallback.
	if !ValidateEditingRole(driver.MenuUndo, false, EditState{HasBinding: true}) {
		t.Error("HasBinding: Undo disabled")
	}
}
