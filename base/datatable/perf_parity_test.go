package datatable

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestCellSignParity(t *testing.T) {
	refCellSign := func(text string) int {
		text = strings.TrimSpace(text)
		switch {
		case text == "":
			return 0
		case text[0] == '+':
			return 1
		case text[0] == '-' || strings.HasPrefix(text, "−"):
			return -1
		}
		if v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSuffix(text, "%"), ",", ""), 64); err == nil {
			switch {
			case v > 0:
				return 1
			case v < 0:
				return -1
			}
		}
		return 0
	}

	samples := []string{
		"", "   ", "\t\n", "+0", "+12.5%", "-0", "-5.25%", "−4.2%",
		"0", "0.00", "0.00%", "0,000.00", "1,234.56", "1,234.56%",
		".5", "0.0001", ".", "1.2.3", "1e5", "1e-5", "0e10", "1e-400",
		"Instrument-001", "NaN", "Inf", "+Inf", "-Inf",
		"  \u00a0+5 ", "  \u00a012.3 ",
		"0." + strings.Repeat("0", 80) + "1",
	}
	for _, s := range samples {
		got := cellSign(s)
		want := refCellSign(s)
		if got != want {
			t.Errorf("cellSign(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestFormatNumberAndRowsWriteToParity(t *testing.T) {
	vals := []float64{
		0, math.Copysign(0, -1), 1, -1, 42, -42, 99, 100, 123456789,
		1e15, -1e15, 1e16, -1e16, 12.5, -0.125, math.NaN(), math.Inf(1), math.Inf(-1),
	}
	rows := NewRows(len(vals)).Numbers("n", vals)
	col := rows.columns["n"]
	var scratch [64]byte
	for i, v := range vals {
		want := ""
		if !math.IsNaN(v) {
			want = strconv.FormatFloat(v, 'f', -1, 64)
		}
		if got := rows.Text(i, "n"); got != want {
			t.Errorf("Rows.Text(%d) for %v = %q, want %q", i, v, got, want)
		}
		var b strings.Builder
		col.writeTo(&b, i, scratch[:0])
		if got := b.String(); got != want {
			t.Errorf("writeTo(%d) for %v = %q, want %q", i, v, got, want)
		}
	}
}

func TestDumpAndSelectionTextDataParity(t *testing.T) {
	rowsData := NewRows(5).
		Texts("a", []string{"r0", "r1", "r2", "r3", "r4"}).
		Numbers("b", []float64{10, 20.5, math.NaN(), -0.0, 1000}).
		Bools("c", []bool{true, false, true, false, true})
	defs := []Column{
		{Key: "a", Title: "A", Width: 100},
		{Key: "b", Title: "B", Width: 100},
		{Key: "c", Title: "C", Width: 100},
	}
	specs := make([]columnSpec, len(defs))
	for i, d := range defs {
		specs[i] = d.spec()
	}
	makeTbl := func(useData bool) *dataTable {
		cx := core.NewRoot(core.RootOptions{})
		p := DataTable{
			MultiSelect: true,
			DataStart:   func() int { return 2 },
			RowCount:    func() int { return 8 },
		}
		if useData {
			p.Data = func() *Rows { return rowsData }
		} else {
			p.Text = func(row, col int) string {
				return rowsData.Text(row-2, defs[col].Key)
			}
		}
		return &dataTable{
			p: p, cx: cx,
			st: &tableState{
				columns:    newTableColumns(specs),
				defs:       defs,
				loadMoreAt: -1,
				anchorRow:  -1,
			},
			layoutRev: core.NewSignal(cx, 0),
			dataRev:   core.NewSignal(cx, 0),
		}
	}

	dtData := makeTbl(true)
	dtText := makeTbl(false)
	if got, want := dtData.dump(0, 8), dtText.dump(0, 8); !reflect.DeepEqual(got, want) {
		t.Fatalf("dump mismatch:\n got=%#v\nwant=%#v", got, want)
	}

	// Multi-select
	dtData.st.selectedRows = rangeSelection(1, 6, 8)
	dtText.st.selectedRows = rangeSelection(1, 6, 8)
	g, gok := dtData.selectionText()
	w, wok := dtText.selectionText()
	if g != w || gok != wok {
		t.Fatalf("multi selectionText mismatch:\n got=(%q,%v)\nwant=(%q,%v)", g, gok, w, wok)
	}

	// Single row, single col, cell range
	dtData.p.MultiSelect = false
	dtText.p.MultiSelect = false
	for _, sel := range []tableSel{
		{kind: selRow, row: 3},
		{kind: selColumn, col: 1},
		{kind: selCell, row: 3, col: 1},
		cellRange(1, 0, 6, 2),
	} {
		dtData.st.sel = sel
		dtText.st.sel = sel
		g, gok := dtData.selectionText()
		w, wok := dtText.selectionText()
		if g != w || gok != wok {
			t.Fatalf("sel %+v mismatch:\n got=(%q,%v)\nwant=(%q,%v)", sel, g, gok, w, wok)
		}
	}
}
