package vt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/base/terminal/internal/library"
)

func loadLibTB(tb testing.TB) {
	tb.Helper()
	if !Supported {
		tb.Skip("no libghostty-vt here")
	}
	path, err := library.Find()
	if err != nil {
		tb.Fatal(err)
	}
	if err := Load(path); err != nil {
		tb.Fatal(err)
	}
}

func BenchmarkRenderStateIteration(b *testing.B) {
	loadLibTB(b)

	term, err := NewTerminal(120, 36, Effects{})
	if err != nil {
		b.Fatal(err)
	}
	defer term.Free()

	var sb strings.Builder
	for i := range 36 {
		fg := 16 + (i*7)%216
		fmt.Fprintf(&sb, "\x1b[1;38;5;%dmrow-%02d\x1b[0m \x1b[38;2;%d;%d;%dm你好世界\x1b[0m plain ascii text for benchmarking render state row iteration\r\n",
			fg, i, (i*17)%256, (i*43)%256, (i*89)%256)
	}
	term.Write([]byte(sb.String()))

	rs, err := NewRenderState()
	if err != nil {
		b.Fatal(err)
	}
	defer rs.Free()
	if err := rs.Update(term); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	var sink uint64
	for b.Loop() {
		rs.Rows()
		for rs.NextRow() {
			id := rs.RowID()
			sink += id.bits[0]
			if rs.RowWrapped() {
				sink++
			}
			if rs.RowDirty() {
				sink++
			}
			cells := rs.RowCells()
			for x, c := range cells {
				sink += uint64(c.Codepoint)
				if c.Style != 0 {
					st := rs.CellStyle(x)
					if st.Bold {
						sink++
					}
				}
			}
		}
	}
	if sink == 0 {
		b.Fatal("unexpected zero sink")
	}
}

func BenchmarkStyleSGR(b *testing.B) {
	styles := []Style{
		{},
		{Bold: true, FG: Color{Kind: 1, Index: 196}},
		{
			Bold: true, Italic: true, Underline: UnderlineCurly,
			FG:             Color{Kind: 2, RGB: RGB{215, 119, 87}},
			BG:             Color{Kind: 2, RGB: RGB{30, 34, 42}},
			UnderlineColor: Color{Kind: 1, Index: 208},
		},
		{BG: Color{Kind: 1, Index: 236}},
	}
	b.ReportAllocs()
	var sink int
	for b.Loop() {
		for _, s := range styles {
			sink += len(s.SGR())
		}
	}
	if sink == 0 {
		b.Fatal("unexpected zero sink")
	}
}
