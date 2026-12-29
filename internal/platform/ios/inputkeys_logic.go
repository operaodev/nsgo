package ios

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// This file builds on every system so unit tests verify iOS/iPadOS/tvOS
// hardware keyboard naming and focused-input key passthrough on any host.

// iosHIDKeyNames maps UIKeyboardHIDUsage codes to the key names core.NormalizeKey uses.
var iosHIDKeyNames = map[int]string{
	40: "enter", 88: "enter", 41: "escape", 43: "tab", 44: "space", 42: "backspace", 76: "delete",
	82: "up", 81: "down", 80: "left", 79: "right", 74: "home", 77: "end", 75: "pageup", 78: "pagedown",
	73: "insert", 70: "printscreen",
	58: "f1", 59: "f2", 60: "f3", 61: "f4", 62: "f5", 63: "f6", 64: "f7", 65: "f8", 66: "f9",
	67: "f10", 68: "f11", 69: "f12",
	104: "f13", 105: "f14", 106: "f15", 107: "f16", 108: "f17", 109: "f18",
	110: "f19", 111: "f20", 112: "f21", 113: "f22", 114: "f23", 115: "f24",
	87: "+", // UIKeyboardHIDUsageKeypadPlus
}

// iosModifierUsages maps UIKeyboardHIDUsage modifier codes to the names
// core.NormalizeKey gives a modifier pressed alone.
var iosModifierUsages = map[int]string{
	224: "ctrl", 228: "ctrl", 225: "shift", 229: "shift", 226: "alt", 230: "alt", 227: "meta", 231: "meta",
}

// iosHIDUsageByName maps normalized special key names back to their primary
// USB HID keyboard usage codes.
var iosHIDUsageByName = map[string]int{
	"enter": 40, "escape": 41, "backspace": 42, "tab": 43, "space": 44, "delete": 76,
	"up": 82, "down": 81, "left": 80, "right": 79, "home": 74, "end": 77, "pageup": 75, "pagedown": 78, "insert": 73, "printscreen": 70,
	"f1": 58, "f2": 59, "f3": 60, "f4": 61, "f5": 62, "f6": 63,
	"f7": 64, "f8": 65, "f9": 66, "f10": 67, "f11": 68, "f12": 69,
	"f13": 104, "f14": 105, "f15": 106, "f16": 107, "f17": 108, "f18": 109,
	"f19": 110, "f20": 111, "f21": 112, "f22": 113, "f23": 114, "f24": 115,
}

// iosKeyName names a UIKey or UIKeyCommand input as driver.NormalizeKey does,
// without modifiers, including a modifier pressed alone, or "" for none.
func iosKeyName(hidKeyCode int, charsIgnoringModifiers string) string {
	if name, ok := iosModifierUsages[hidKeyCode]; ok {
		return name
	}
	if name, ok := iosHIDKeyNames[hidKeyCode]; ok {
		return name
	}
	if name := iosCommandInputKeyName(charsIgnoringModifiers); name != "" {
		return name
	}
	return strings.ToLower(charsIgnoringModifiers)
}

// iosCommandInputKeyName maps UIKit special input strings ("\t", "UIKeyInputF5",
// or Apple's NSF1FunctionKey..NSF24FunctionKey private-use runes) to normalized names.
func iosCommandInputKeyName(input string) string {
	switch input {
	case "\r", "\n":
		return "enter"
	case "\t":
		return "tab"
	case " ":
		return "space"
	case "\b":
		return "backspace"
	case "UIKeyInputEscape":
		return "escape"
	case "UIKeyInputUpArrow":
		return "up"
	case "UIKeyInputDownArrow":
		return "down"
	case "UIKeyInputLeftArrow":
		return "left"
	case "UIKeyInputRightArrow":
		return "right"
	case "UIKeyInputHome":
		return "home"
	case "UIKeyInputEnd":
		return "end"
	case "UIKeyInputPageUp":
		return "pageup"
	case "UIKeyInputPageDown":
		return "pagedown"
	case "UIKeyInputDelete":
		return "delete"
	}
	if rest, ok := strings.CutPrefix(input, "UIKeyInputF"); ok && rest != "" && rest[0] != '0' {
		if n, err := strconv.Atoi(rest); err == nil && n >= 1 && n <= 24 {
			return "f" + strconv.Itoa(n)
		}
	}
	if r, size := utf8.DecodeRuneInString(input); size == len(input) && r >= 0xF704 && r <= 0xF71B {
		return "f" + strconv.Itoa(int(r-0xF704)+1)
	}
	return ""
}

// iosAncestorHearsKeys walks ancestors above start and reports whether any live
// ancestor has EventKeyDown in its event mask (which core sets for both
// View.OnKeyDown and View.OnKeyUp).
func iosAncestorHearsKeys[T comparable](start, zero T, step func(T) (parent T, mask driver.EventMask, alive bool)) bool {
	if start == zero || step == nil {
		return false
	}
	cur := start
	for range 4096 {
		parent, mask, alive := step(cur)
		if parent == zero {
			return false
		}
		if alive && mask.Has(driver.EventKeyDown) {
			return true
		}
		cur = parent
	}
	return false
}

// iosFieldPassesKey reports whether a focused UIKit text editor passes a
// hardware key to the views around it (driver.InputPassesKey): F1–F24, and Tab
// or Shift+Tab on a single-line field, only when no markedTextRange composition
// is active and at least one live ancestor listens for keys.
func iosFieldPassesKey(name string, mods driver.Modifiers, multiline, hasMarkedText, ancestorHearsKeys bool) bool {
	return ancestorHearsKeys && driver.InputPassesKey(name, mods, multiline, hasMarkedText)
}
