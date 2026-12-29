//go:build js && wasm

package harmonyos

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestTextRunsKeepBackgroundInsets(t *testing.T) {
	txt := "before 😀 after"
	style := driver.TextStyle{Font: driver.Font{Size: 18, Weight: 400}, Color: driver.RGB(0)}
	data := textRunsJSON(&driver.TextContent{Text: txt, Style: style,
		Spans: []driver.TextSpan{{Start: 7, End: 11, Style: style,
			Background: driver.TextBackground{Color: driver.RGB(0xffcc00), Radius: 4,
				Top: driver.Pct(62), Bottom: driver.Pt(2)}}}}, "")
	var runs []struct {
		T string
		B *struct {
			C       string
			R, T, B float32
			TP, BP  bool
		}
	}
	if err := json.Unmarshal([]byte(data), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[0].B != nil || runs[2].B != nil || runs[1].B == nil {
		t.Fatalf("background runs = %s, want only the emoji highlighted", data)
	}
	bg := runs[1].B
	if runs[1].T != "😀" || bg.C != "rgba(255,204,0,1)" || bg.R != 4 || bg.T != 62 || !bg.TP || bg.B != 2 || bg.BP {
		t.Fatalf("background = %s, want radius 4, top 62%% and bottom 2 points", data)
	}
}

// TestTextDrawsNoAttachmentRunes keeps the rune an inline view stands on out of what ArkUI draws, which would show it as a box, in a plain text and in a text's runs alike.
func TestTextDrawsNoAttachmentRunes(t *testing.T) {
	text := "an icon " + string(driver.AttachmentRune) + " inline"
	if got := drawnText(text); got != "an icon  inline" {
		t.Errorf("drawn text %q, want the rune left out", got)
	}
	runs := textRunsJSON(&driver.TextContent{Text: text,
		Spans: []driver.TextSpan{{Start: 0, End: 3}, {Start: 3, End: len(text), Style: driver.TextStyle{Color: 0xff0000ff}}}}, "")
	if runs == "" || strings.ContainsRune(runs, driver.AttachmentRune) {
		t.Errorf("runs %s, want them without the attachment rune", runs)
	}
}

func TestTextRunsCarryDecorationStylesAndUpgradePlainZigzag(t *testing.T) {
	base := driver.TextStyle{Font: driver.Font{Size: 16, Weight: 400}, Color: driver.RGB(0x112233)}

	// Plain non-zigzag single-decoration text stays on imperative Text (runs == "").
	plainWavy := base
	plainWavy.Decoration = driver.TextDecorationUnderline
	plainWavy.DecorationStyle = driver.DecorationWavy
	if got := textRunsJSON(&driver.TextContent{Text: "hello", Style: plainWavy}, ""); got != "" {
		t.Fatalf("plain wavy textRunsJSON = %s, want empty so typeNode Text draws it natively", got)
	}

	// Plain DecorationZigzag text upgrades to SpanTextView so Canvas draws the 45° zigzag.
	plainZig := base
	plainZig.Decoration = driver.TextDecorationUnderline
	plainZig.DecorationStyle = driver.DecorationZigzag
	plainZig.DecorationColor = driver.RGB(0xe11d48)
	plainZig.DecorationThickness = 0.75
	plainZig.UnderlineOffset = driver.Pt(3)
	zigJSON := textRunsJSON(&driver.TextContent{Text: "diag", Style: plainZig}, "")
	if zigJSON == "" {
		t.Fatal("plain DecorationZigzag textRunsJSON returned empty, want SpanTextView run")
	}
	var zigRuns []textRun
	if err := json.Unmarshal([]byte(zigJSON), &zigRuns); err != nil {
		t.Fatal(err)
	}
	if len(zigRuns) != 1 || zigRuns[0].D != 1 || zigRuns[0].DS != int(driver.DecorationZigzag) ||
		zigRuns[0].DC != "rgba(225,29,72,1)" || zigRuns[0].DT != 0.75 || zigRuns[0].UO == nil || *zigRuns[0].UO != 3 {
		t.Fatalf("plain zigzag run = %+v", zigRuns)
	}

	// Rich spans carry per-span decoration styles and omit decorations on hidden spans.
	wavySpan := base
	wavySpan.Decoration = driver.TextDecorationUnderline | driver.TextDecorationLineThrough
	wavySpan.DecorationStyle = driver.DecorationDashed
	richJSON := textRunsJSON(&driver.TextContent{
		Text:  "ab cd ef",
		Style: base,
		Spans: []driver.TextSpan{
			{Start: 0, End: 2, Style: plainZig},
			{Start: 3, End: 5, Style: wavySpan},
			{Start: 6, End: 8, Style: plainZig, Hidden: true},
		},
	}, "")
	var richRuns []textRun
	if err := json.Unmarshal([]byte(richJSON), &richRuns); err != nil {
		t.Fatal(err)
	}
	if len(richRuns) != 5 {
		t.Fatalf("rich runs = %+v, want 5 runs", richRuns)
	}
	if richRuns[0].D != 1 || richRuns[0].DS != int(driver.DecorationZigzag) {
		t.Errorf("span 0 decoration = (%d, %d)", richRuns[0].D, richRuns[0].DS)
	}
	if richRuns[2].D != 3 || richRuns[2].DS != int(driver.DecorationDashed) || richRuns[2].DC != "rgba(17,34,51,1)" {
		t.Errorf("span 1 decoration = %+v, want underline+strikethrough dashed with text color", richRuns[2])
	}
	if richRuns[4].D != 0 {
		t.Errorf("hidden span kept decoration %d, want 0", richRuns[4].D)
	}
}
