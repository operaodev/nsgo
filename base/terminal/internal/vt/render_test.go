package vt

import (
	"fmt"
	"strings"
	"testing"
)

func TestStyleSGRAndAppendSGR(t *testing.T) {
	cases := []struct {
		name string
		s    Style
		want string
	}{
		{
			name: "default",
			s:    Style{},
			want: "\x1b[0m",
		},
		{
			name: "bold palette fg",
			s:    Style{Bold: true, FG: Color{Kind: 1, Index: 196}},
			want: "\x1b[0;1;38:5:196m",
		},
		{
			name: "single underline",
			s:    Style{Underline: UnderlineSingle},
			want: "\x1b[0;4m",
		},
		{
			name: "curly underline with color",
			s:    Style{Underline: UnderlineCurly, UnderlineColor: Color{Kind: 1, Index: 208}},
			want: "\x1b[0;4:3;58:5:208m",
		},
		{
			name: "all flags and rgb colors",
			s: Style{
				Bold:           true,
				Faint:          true,
				Italic:         true,
				Underline:      UnderlineDashed,
				Blink:          true,
				Inverse:        true,
				Invisible:      true,
				Strikethrough:  true,
				Overline:       true,
				FG:             Color{Kind: 2, RGB: RGB{1, 2, 3}},
				BG:             Color{Kind: 2, RGB: RGB{255, 128, 0}},
				UnderlineColor: Color{Kind: 2, RGB: RGB{10, 20, 30}},
			},
			want: "\x1b[0;1;2;3;4:5;5;7;8;9;53;38:2::1:2:3;48:2::255:128:0;58:2::10:20:30m",
		},
	}
	var buf [128]byte
	for _, tc := range cases {
		if got := tc.s.SGR(); got != tc.want {
			t.Errorf("%s: SGR() = %q, want %q", tc.name, got, tc.want)
		}
		if got := string(tc.s.AppendSGR(buf[:0])); got != tc.want {
			t.Errorf("%s: AppendSGR() = %q, want %q", tc.name, got, tc.want)
		}
	}

	if allocs := testing.AllocsPerRun(50, func() {
		_ = (Style{}).SGR()
	}); allocs != 0 {
		t.Errorf("Style{}.SGR() allocs = %v, want 0", allocs)
	}

	rich := cases[len(cases)-1].s
	dst := make([]byte, 0, 128)
	if allocs := testing.AllocsPerRun(50, func() {
		dst = rich.AppendSGR(dst[:0])
	}); allocs != 0 {
		t.Errorf("Style.AppendSGR() allocs = %v, want 0", allocs)
	}
}

func TestRenderStateScratchAndLazyRowCells(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(40, 6, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()

	term.Write([]byte("\x1b[?2027hplain row\r\n\x1b[1;38;5;196mstyled\x1b[0m 👍🏽\r\n" + strings.Repeat("w", 45)))

	rs, err := NewRenderState()
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Free()
	if err := rs.Update(term); err != nil {
		t.Fatal(err)
	}
	if cols, rows := rs.Size(); cols != 40 || rows != 6 {
		t.Fatalf("Size = %dx%d, want 40x6", cols, rows)
	}
	if rs.Dirty() == Clean {
		t.Fatal("Dirty = Clean after first update, want non-clean")
	}

	var wrapped, styledRows, graphemeRows int
	rs.Rows()
	for rs.NextRow() {
		if rs.RowWrapped() {
			wrapped++
		}
		cells := rs.RowCells()
		for x, c := range cells {
			if c.Style != 0 {
				st := rs.CellStyle(x)
				if st.Bold && st.FG.Kind == 1 && st.FG.Index == 196 {
					styledRows++
					break
				}
			}
		}
		for x, c := range cells {
			if c.Grapheme && string(rs.CellGraphemes(x, nil)) == "👍🏽" {
				graphemeRows++
				break
			}
		}
	}
	if wrapped != 1 {
		t.Errorf("wrapped rows = %d, want 1", wrapped)
	}
	if styledRows != 1 {
		t.Errorf("styled rows = %d, want 1", styledRows)
	}
	if graphemeRows != 1 {
		t.Errorf("grapheme rows = %d, want 1", graphemeRows)
	}
}

func TestTerminalModifyOtherKeysAndAppendTitle(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(80, 24, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()

	if term.ModifyOtherKeys() {
		t.Fatal("ModifyOtherKeys = true initially, want false")
	}
	term.Write([]byte("\x1b[>4;2m\x1b]2;first-title\x07"))
	if !term.ModifyOtherKeys() {
		t.Fatal("ModifyOtherKeys = false after CSI >4;2m, want true")
	}
	if got := string(term.AppendTitle(nil)); got != "first-title" {
		t.Fatalf("AppendTitle = %q, want %q", got, "first-title")
	}
	// Repeat call hits cached modeVersion and returns the same value.
	if !term.ModifyOtherKeys() {
		t.Fatal("ModifyOtherKeys cached = false, want true")
	}
	term.Write([]byte("\x1b[>4;1m\x1b]2;second\x07"))
	if term.ModifyOtherKeys() {
		t.Fatal("ModifyOtherKeys = true after CSI >4;1m, want false")
	}
	buf := []byte("prefix:")
	if got := string(term.AppendTitle(buf)); got != fmt.Sprintf("prefix:%s", "second") {
		t.Fatalf("AppendTitle = %q, want %q", got, "prefix:second")
	}
}
