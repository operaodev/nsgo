package web

import "github.com/nsgo-dev/nsgo/internal/driver"

// This file builds on every system so tests can check a menu's colors and
// placement without a browser.

// popupMargin is the least room, in CSS pixels, between a menu and the window's edges.
const popupMargin = 4

// popupHighlight is the background of the row the pointer or the keyboard is on, which alertPalette's ink and muted text stay readable over.
func popupHighlight(dark bool) string {
	if dark {
		return "#343b44"
	}
	return "#eaeef2"
}

// popupPlace returns where a menu size long starts along one axis of a window room long: at from when it fits after it, else ending at before, and never past an edge it could stay within.
func popupPlace(from, before, size, room float64) float64 {
	at := from
	if from+size > room-popupMargin {
		at = before - size
	}
	return max(min(at, room-popupMargin-size), popupMargin)
}

// popupEntries returns entries without the separators at either end and the repeated ones, as native menus leave them out.
func popupEntries(entries []driver.MenuEntry) []driver.MenuEntry {
	var out []driver.MenuEntry
	pending := false
	for _, e := range entries {
		if e.Separator {
			pending = len(out) > 0
			continue
		}
		if pending {
			out = append(out, driver.MenuEntry{Separator: true})
			pending = false
		}
		out = append(out, e)
	}
	return out
}

// popupPath returns the indexes of the entries from the menu down to the one that reports id, in popupEntries' order at each level, or nil when none does or a disabled one is on the way.
func popupPath(entries []driver.MenuEntry, id uint32) []int {
	for i, e := range popupEntries(entries) {
		if e.Disabled || e.Separator {
			continue
		}
		if len(e.Items) == 0 {
			if e.ID == id {
				return []int{i}
			}
			continue
		}
		if path := popupPath(e.Items, id); path != nil {
			return append([]int{i}, path...)
		}
	}
	return nil
}
