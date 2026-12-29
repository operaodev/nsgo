package android

import (
	"errors"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// extClipboard's operations, kept in sync with Protocol.java's CLIPBOARD_* constants.
const (
	// clipboardSet puts the text on the clipboard, marked sensitive (ClipDescription.EXTRA_IS_SENSITIVE) when its flag is set.
	clipboardSet byte = 1
	// clipboardClear empties the clipboard if it still holds the text the runtime last put there, unchanged since.
	clipboardClear byte = 2
)

// writeClipboard is extClipboard's payload without a reply request: the operation, whether the text is sensitive and has HTML, the text, and its HTML when it has one, which a runtime built before it leaves unread.
func writeClipboard(w *writer, op byte, text, html string, sensitive bool) {
	writeClipboardWithReply(w, op, text, html, sensitive, 0, 0)
}

// writeClipboardWithReply encodes extClipboard, appending the requesting surface and count with flag bit 2 when a clipboardSet asks for a msgClipboardReply outcome.
func writeClipboardWithReply(w *writer, op byte, text, html string, sensitive bool, surface, count uint32) {
	reply := op == clipboardSet && count != 0
	w.byte(op)
	w.flags(sensitive, html != "", reply)
	w.str(text)
	if html != "" {
		w.str(html)
	}
	if reply {
		w.u32(surface)
		w.u32(count)
	}
}

// readClipboardReply decodes a msgClipboardReply payload: the surface, the request count and the error string ("" when written).
func readClipboardReply(r *reader) (uint32, driver.Event) {
	surface, count, failure := r.u32(), r.u32(), r.str()
	var err error
	if failure != "" {
		err = errors.New(failure)
	}
	return surface, driver.Event{
		Kind:  driver.EventClipboard,
		Count: count,
		Data:  driver.ClipboardResult{Err: err},
	}
}
