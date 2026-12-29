//go:build !race

package vt

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// These zero-allocation assertions live behind !race because purego.SyscallN
// pools syscallArgs in a sync.Pool, which intentionally drops pooled values
// under -race to expose data races.

func TestRenderStateIterationZeroAllocs(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("browser wasm FFI marshals through JS")
	}
	loadLib(t)
	term, err := NewTerminal(120, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()

	var sb strings.Builder
	sb.WriteString("\x1b[?2027h")
	for i := range 24 {
		fmt.Fprintf(&sb, "\x1b[1;38;5;%dmr%02d\x1b[0m \x1b[38;2;%d;%d;%dm你好👍🏽\x1b[0m plain text\r\n",
			16+(i*7)%216, i, (i*11)%256, (i*31)%256, (i*61)%256)
	}
	term.Write([]byte(sb.String()))

	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Free()
	if err := rs.Update(term); err != nil {
		t.Fatal(err)
	}

	var runeBuf [16]rune
	walk := func() {
		_ = rs.Dirty()
		_, _ = rs.Size()
		_ = rs.Colors()
		_ = rs.Cursor()
		rs.Rows()
		for rs.NextRow() {
			_ = rs.RowID()
			_ = rs.RowWrapped()
			_ = rs.RowDirty()
			_ = rs.RowPrompt()
			_, _, _ = rs.RowSelection()
			cells := rs.RowCells()
			for x, c := range cells {
				if c.Style != 0 {
					_ = rs.CellStyle(x)
				}
				if c.Grapheme {
					_ = rs.CellGraphemes(x, runeBuf[:0])
				}
			}
		}
	}
	// Warm up r.raw slice capacity and purego's sync.Pool.
	walk()

	if allocs := testing.AllocsPerRun(20, walk); allocs != 0 {
		t.Errorf("RenderState iteration allocs = %v, want 0", allocs)
	}
}

func TestTerminalHotQueriesZeroAllocs(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("browser wasm FFI marshals through JS")
	}
	loadLib(t)
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	term.Write([]byte("\x1b]2;window-title\x07hello\r\n"))

	// Warm up ModifyOtherKeys encoder and purego's sync.Pool.
	_ = term.ModifyOtherKeys()
	titleBuf := make([]byte, 0, 64)

	allocs := testing.AllocsPerRun(20, func() {
		_, _ = term.Size()
		_, _ = term.Cursor()
		_ = term.AltScreen()
		_ = term.ScrollbackRows()
		_ = term.AtBottom()
		_ = term.Scrollbar()
		_ = term.Mode(ModeCursorKeys)
		_ = term.Mode(ModeSyncOutput)
		_ = term.MouseTracking()
		_ = term.KittyKeyboardFlags()
		_ = term.ModifyOtherKeys()
		_ = term.Colors(false)
		_ = term.Colors(true)
		_ = term.CursorAtPrompt()
		titleBuf = term.AppendTitle(titleBuf[:0])
	})
	if allocs != 0 {
		t.Errorf("Terminal hot queries allocs = %v, want 0", allocs)
	}
	if string(titleBuf) != "window-title" {
		t.Errorf("AppendTitle = %q, want %q", string(titleBuf), "window-title")
	}
}
