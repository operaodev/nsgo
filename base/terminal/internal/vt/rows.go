package vt

import (
	"bytes"
	"unsafe"
)

// What a Mirror reads of a terminal besides its rows, which a render state
// reads.

const (
	rowDataWrap           = 1
	rowDataSemanticPrompt = 6

	dataKittyKeyboardFlags = 8
	dataScrollbackRows     = 15
)

// ScrollbackRows returns how many rows the scrollback holds.
func (t *Terminal) ScrollbackRows() int {
	t.scratch.usize = 0
	t.getOK(dataScrollbackRows, unsafe.Pointer(&t.scratch.usize))
	return int(t.scratch.usize)
}

// KittyKeyboardFlags returns the flags of the kitty keyboard protocol
// programs set.
func (t *Terminal) KittyKeyboardFlags() int {
	t.scratch.u8 = 0
	t.getOK(dataKittyKeyboardFlags, unsafe.Pointer(&t.scratch.u8))
	return int(t.scratch.u8)
}

// ModifyOtherKeys reports whether xterm's modifyOtherKeys mode 2 is on
// (CSI > 4 ; 2 m). The library tells it in no GhosttyTerminalData, but a
// key encoder takes it from the terminal with the other modes: without the
// Kitty keyboard protocol, Ctrl+P is CSI 27 ; 5 ; 112 ~ in mode 2, and ^P
// otherwise.
func (t *Terminal) ModifyOtherKeys() bool {
	if t.scratch.mokCached && t.scratch.mokVersion == t.modeVersion {
		return t.scratch.mokValue
	}
	e := t.scratch.mokEncoder
	if e == nil {
		var err error
		e, err = NewKeyEncoder()
		if err != nil {
			return false
		}
		t.scratch.mokEncoder = e
	}
	t.call2(fnKeyEncoderSetFromTerminal, e.h, t.h)
	t.scratch.u8 = 0
	t.call3(fnKeyEncoderSet, e.h, keyEncoderOptKittyFlags, uintptr(unsafe.Pointer(&t.scratch.u8)))
	b := e.Encode(KeyEvent{Action: KeyPress, Key: KeyP, Mods: ModCtrl, Text: "p", Unshifted: 'p'})
	v := bytes.HasPrefix(b, []byte("\x1b[27;"))
	t.scratch.mokVersion = t.modeVersion
	t.scratch.mokValue = v
	t.scratch.mokCached = true
	return v
}
