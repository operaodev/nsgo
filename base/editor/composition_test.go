package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCompositionPiecesAndClauseStyle(t *testing.T) {
	t.Run("empty clauses fallback", func(t *testing.T) {
		got := compositionPieces("zhongwen", nil)
		if len(got) != 1 || got[0].text != "zhongwen" || got[0].hasClause {
			t.Fatalf("fallback pieces = %+v", got)
		}
	})

	t.Run("multi-clause split with gaps and UTF-16 surrogate pairs", func(t *testing.T) {
		// "😀ab中文" has UTF-16 length 2 + 1 + 1 + 1 + 1 = 6.
		clauses := []core.CompositionClause{
			{Range: core.TextRange{Start: 2, End: 4}, Underline: core.CompositionUnderlineSolid, Thick: true},
			{Range: core.TextRange{Start: 5, End: 6}, Underline: core.CompositionUnderlineDotted},
		}
		got := compositionPieces("😀ab中文", clauses)
		if len(got) != 4 {
			t.Fatalf("got %d pieces, want 4: %+v", len(got), got)
		}
		if got[0].text != "😀" || got[0].hasClause {
			t.Fatalf("piece 0 = %+v, want unstyled emoji gap", got[0])
		}
		if got[1].text != "ab" || !got[1].hasClause || !got[1].clause.Thick {
			t.Fatalf("piece 1 = %+v, want thick clause on 'ab'", got[1])
		}
		if got[2].text != "中" || got[2].hasClause {
			t.Fatalf("piece 2 = %+v, want unstyled gap '中'", got[2])
		}
		if got[3].text != "文" || !got[3].hasClause || got[3].clause.Underline != core.CompositionUnderlineDotted {
			t.Fatalf("piece 3 = %+v, want dotted clause on '文'", got[3])
		}
	})

	t.Run("out-of-range clauses fall back to full composition", func(t *testing.T) {
		got := compositionPieces("ni", []core.CompositionClause{
			{Range: core.TextRange{Start: 5, End: 9}, Thick: true},
		})
		if len(got) != 1 || got[0].text != "ni" || got[0].hasClause {
			t.Fatalf("out-of-range fallback = %+v", got)
		}
	})

	t.Run("clause underline variants and colors", func(t *testing.T) {
		solid := clauseStyle(core.CompositionClause{
			Underline: core.CompositionUnderlineSolid,
			Thick:     true,
			Color:     core.RGB(0x112233),
			LineColor: core.RGB(0x0066cc),
		})
		if solid.TextDecoration != core.TextDecorationUnderline || solid.TextDecorationStyle != core.DecorationSolid ||
			solid.TextDecorationThickness != core.Pt(2) || solid.Color != core.RGB(0x112233) || solid.TextDecorationColor != core.RGB(0x0066cc) {
			t.Fatalf("thick solid clauseStyle = %+v", solid)
		}
		dashed := clauseStyle(core.CompositionClause{Underline: core.CompositionUnderlineDashed})
		if dashed.TextDecorationStyle != core.DecorationDashed || dashed.TextDecorationThickness != core.Pt(1) {
			t.Fatalf("dashed clauseStyle = %+v", dashed)
		}
		wavy := clauseStyle(core.CompositionClause{Underline: core.CompositionUnderlineWavy})
		if wavy.TextDecorationStyle != core.DecorationWavy || wavy.TextDecorationThickness != core.Pt(1) {
			t.Fatalf("wavy clauseStyle = %+v", wavy)
		}
		none := clauseStyle(core.CompositionClause{Underline: core.CompositionUnderlineNone, Background: core.RGBA(0x0066cc, 0.2)})
		if none.TextDecoration != core.TextDecorationNone || none.Background != core.RGBA(0x0066cc, 0.2) {
			t.Fatalf("none clauseStyle = %+v", none)
		}
	})
}

func TestCompositionInlinePreeditOverExistingTextAndPlaceholder(t *testing.T) {
	caretColor := core.RGB(0xee1122)
	compColor := core.RGB(0x0055dd)
	var ref Ref
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Editor{
			Ref:         &ref,
			TestID:      "editor",
			Label:       "Code",
			AutoFocus:   true,
			Placeholder: "Write code...",
			Styles: Styles{
				Caret:       core.Style{Background: caretColor, Width: core.Pt(2)},
				Composition: core.Style{Color: compColor, TextDecoration: core.TextDecorationUnderline},
			},
			Style: core.Style{Width: core.Pt(400), Height: core.Pt(140)},
		}
	}, nsgotest.TextEngine(cjkTextEngine{}), nsgotest.Size(400, 140))
	app.Settle()

	if !app.Exists("text:Write code...") {
		t.Fatal("expected placeholder in empty editor")
	}

	// Composing in an empty editor hides the placeholder and shows preedit + caret.
	const field = "label:Code"
	app.Compose(field, "ni")
	app.Settle()

	if app.Exists("text:Write code...") {
		t.Fatal("placeholder remained visible during IME composition")
	}
	if !app.Exists("text:ni") {
		t.Fatalf("inline preedit 'ni' not rendered:\n%s", app.Dump())
	}
	if sp := app.SpanStyle("text:ni"); sp.Color != compColor || sp.Decoration&core.TextDecorationUnderline == 0 {
		t.Fatalf("preedit span style = %+v, want color %#x and underline", sp, compColor)
	}
	carets := findViewsByBg(app.Find("id:editor-text"), caretColor)
	if len(carets) != 1 {
		t.Fatalf("expected 1 visible inner composition caret, got %d", len(carets))
	}

	// Cancelling composition on empty editor restores placeholder cleanly.
	app.Compose(field, "")
	app.Settle()
	if got := ref.Value(); got != "" {
		t.Fatalf("cancelled composition mutated document to %q", got)
	}
	if !app.Exists("text:Write code...") {
		t.Fatal("placeholder did not reappear after cancelling composition")
	}

	// Insert surrounding code and compose inline mid-line without dropping surrounding text or line numbers.
	ref.SetValue("let  = 1\nreturn 0")
	ref.Focus()
	ref.SetSelections([]Selection{{Anchor: Position{0, 4}, Head: Position{0, 4}}})
	app.Settle()

	app.Compose(field, "変数")
	app.Settle()

	if got := ref.Value(); got != "let  = 1\nreturn 0" {
		t.Fatalf("active preedit prematurely mutated document value: %q", got)
	}
	if !app.Exists("text:let 変数 = 1") {
		t.Fatalf("active line did not render inline preedit in place:\n%s", app.Dump())
	}
	if !app.Exists(`text:"1"`) || !app.Exists(`text:"2"`) || !app.Exists("text:return 0") {
		t.Fatalf("line numbers or surrounding lines disturbed during composition:\n%s", app.Dump())
	}

	app.Commit(field, "名")
	app.Settle()
	if got := ref.Value(); got != "let 名 = 1\nreturn 0" {
		t.Fatalf("value after commit = %q, want %q", got, "let 名 = 1\nreturn 0")
	}
	if !app.Exists("text:let 名 = 1") {
		t.Fatalf("committed line not rendered cleanly:\n%s", app.Dump())
	}
	if sels := ref.Selections(); len(sels) != 1 || sels[0].Head != (Position{0, 5}) {
		t.Fatalf("caret after commit = %+v, want (0, 5)", sels)
	}
}

func TestCompositionReplacesActiveSelectionAndGroupsUndo(t *testing.T) {
	selColor := core.RGB(0x2266cc)
	caretColor := core.RGB(0xee1122)
	const field = "label:Code"

	t.Run("compose over multi-line selection, update preedit, commit and single undo/redo", func(t *testing.T) {
		var ref Ref
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Editor{
				Ref:          &ref,
				TestID:       "editor",
				Label:        "Code",
				AutoFocus:    true,
				DefaultValue: "keep hello\nworld tail",
				Styles: Styles{
					Selection: core.Style{Background: selColor},
					Caret:     core.Style{Background: caretColor},
				},
				Style: core.Style{Width: core.Pt(400), Height: core.Pt(140)},
			}
		}, nsgotest.TextEngine(cjkTextEngine{}), nsgotest.Size(400, 140))
		app.Settle()

		// Select "hello\nworld" from (0, 5) to (1, 5).
		origSel := Selection{Anchor: Position{0, 5}, Head: Position{1, 5}}
		ref.SetSelections([]Selection{origSel})
		app.Settle()
		if len(findViewsByBg(app.Find("id:editor-text"), selColor)) == 0 {
			t.Fatal("expected active selection highlight before composition")
		}

		app.Compose(field, "ni")
		app.Settle()

		if len(findViewsByBg(app.Find("id:editor-text"), selColor)) != 0 {
			t.Fatal("document selection highlight remained visible during composition")
		}
		if !app.Exists("text:keep ni tail") {
			t.Fatalf("expected replaced selection with inline preedit 'keep ni tail':\n%s", app.Dump())
		}
		if len(findViewsByBg(app.Find("id:editor-text"), caretColor)) != 1 {
			t.Fatal("expected inner composition caret while composing over selection")
		}

		// Subsequent preedit update must not double-delete surrounding text.
		app.Compose(field, "nihao")
		app.Settle()
		if !app.Exists("text:keep nihao tail") {
			t.Fatalf("updated preedit missing:\n%s", app.Dump())
		}

		app.Commit(field, "你好")
		app.Settle()
		if got := ref.Value(); got != "keep 你好 tail" {
			t.Fatalf("after commit value = %q, want %q", got, "keep 你好 tail")
		}

		// A single Undo restores both the deleted selection and its selection range.
		ref.Run(Undo)
		app.Settle()
		if got := ref.Value(); got != "keep hello\nworld tail" {
			t.Fatalf("after single Undo value = %q, want %q", got, "keep hello\nworld tail")
		}
		if sels := ref.Selections(); len(sels) != 1 || sels[0] != origSel {
			t.Fatalf("after single Undo selections = %+v, want [%+v]", sels, origSel)
		}

		// Redo reapplies both the deletion and the committed text in one step.
		ref.Run(Redo)
		app.Settle()
		if got := ref.Value(); got != "keep 你好 tail" {
			t.Fatalf("after Redo value = %q, want %q", got, "keep 你好 tail")
		}
	})

	t.Run("cancel composition over selection leaves clean state and single undo", func(t *testing.T) {
		var ref Ref
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Editor{
				Ref:          &ref,
				TestID:       "editor",
				Label:        "Code",
				AutoFocus:    true,
				DefaultValue: "hello world",
				Styles:       Styles{Caret: core.Style{Background: caretColor}},
				Style:        core.Style{Width: core.Pt(400), Height: core.Pt(120)},
			}
		}, nsgotest.Size(400, 120))
		app.Settle()

		ref.SetSelections([]Selection{{Anchor: Position{0, 6}, Head: Position{0, 11}}})
		app.Settle()

		app.Compose(field, "ni")
		app.Settle()
		app.Compose(field, "")
		app.Settle()

		if got := ref.Value(); got != "hello " {
			t.Fatalf("after cancelled composition over selection value = %q, want %q", got, "hello ")
		}
		if len(findViewsByBg(app.Find("id:editor-text"), caretColor)) != 1 {
			t.Fatal("caret not restored after cancelling composition")
		}
		ref.Run(Undo)
		app.Settle()
		if got := ref.Value(); got != "hello world" {
			t.Fatalf("Undo after cancelled composition gave %q, want %q", got, "hello world")
		}
	})
}

func TestCompositionInnerCaretClausesAndCompositionBox(t *testing.T) {
	// Under cjkTextEngine at FontSize 13:
	// ASCII = 7.8pt, CJK = 13.0pt, non-BMP emoji = 14.95pt.
	const (
		asciiW = 7.8
		cjkW   = 13.0
		emojiW = 14.95
	)
	caretColor := core.RGB(0xee1122)
	selColor := core.RGB(0x2266cc)
	matchColor := core.RGB(0xddaa00)
	bracketColor := core.RGB(0x33aa55)

	var ref Ref
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Editor{
			Ref:             &ref,
			TestID:          "editor",
			Label:           "Code",
			AutoFocus:       true,
			DefaultValue:    "(前)",
			FontSize:        13,
			LineHeight:      20,
			NoLineNumbers:   true,
			NoFolding:       true,
			ShowWhitespaces: true,
			Search:          func() Search { return Search{Query: ")"} },
			Decorations: func() []Decoration {
				return []Decoration{
					{Range: Range{Start: Position{0, 2}, End: Position{0, 2}}, Inlay: "B", InlaySide: InlayBefore},
					{Range: Range{Start: Position{0, 2}, End: Position{0, 2}}, Inlay: "A", InlaySide: InlayAfter},
				}
			},
			Styles: Styles{
				Caret:           core.Style{Background: caretColor, Width: core.Pt(2)},
				Selection:       core.Style{Background: selColor},
				SearchMatch:     core.Style{Background: matchColor},
				MatchingBracket: core.Style{Background: bracketColor},
				Composition:     core.Style{TextDecoration: core.TextDecorationUnderline},
			},
			Style: core.Style{Width: core.Pt(500), Height: core.Pt(140)},
		}
	}, nsgotest.TextEngine(cjkTextEngine{}), nsgotest.Size(500, 140))
	app.Settle()

	// Place caret at Position{0, 2}: after "(前", right between InlayBefore("B")
	// and InlayAfter("A"), before ")".
	ref.SetSelections([]Selection{{Anchor: Position{0, 2}, Head: Position{0, 2}}})
	app.Settle()

	initialCB, ok := ref.CaretBounds()
	if !ok {
		t.Fatal("initial CaretBounds not ready")
	}
	preeditStartX := float64(initialCB.Frame.Origin.X)
	// '('(7.8) + '前'(13.0) + InlayBefore("B" laid out at ceil(7.8)=8pt -> 2 cols = 15.6) + pad(4) = 40.4.
	if math.Abs(preeditStartX-(pad+asciiW+cjkW+2*asciiW)) > 0.5 {
		t.Fatalf("initial caret X = %v, want %v", preeditStartX, pad+asciiW+cjkW+2*asciiW)
	}
	initialMatches := findViewsByBg(app.Find("id:editor-text"), matchColor)
	if len(initialMatches) != 1 {
		t.Fatalf("expected 1 initial search match on ')', got %d", len(initialMatches))
	}
	initialCloseX := float64(initialMatches[0].Frame.Origin.X)

	// Preedit "a中😀b" has UTF-16 offsets:
	// 0 -> +0
	// 1 ('a') -> +7.8
	// 2 ('中') -> +7.8 + 13.0 = +20.8
	// 4 ('😀', surrogate pair) -> +20.8 + 14.95 = +35.75
	// 5 ('b') -> +35.75 + 7.8 = +43.55
	const preedit = "a中😀b"
	clauses := []core.CompositionClause{
		{Range: core.TextRange{Start: 0, End: 2}, Underline: core.CompositionUnderlineSolid, Thick: true, LineColor: core.RGB(0x0066cc)},
		{Range: core.TextRange{Start: 2, End: 4}, Underline: core.CompositionUnderlineDotted},
		{Range: core.TextRange{Start: 4, End: 5}, Underline: core.CompositionUnderlineSolid},
	}

	stops := []struct {
		name   string
		hasSel bool
		offset int
		wantDX float64
	}{
		{"default end (!HasSelection)", false, 0, asciiW + cjkW + emojiW + asciiW},
		{"end (5)", true, 5, asciiW + cjkW + emojiW + asciiW},
		{"after emoji (4)", true, 4, asciiW + cjkW + emojiW},
		{"after CJK (2)", true, 2, asciiW + cjkW},
		{"after ASCII (1)", true, 1, asciiW},
		{"start (0)", true, 0, 0},
	}

	for _, st := range stops {
		app.Post(func() {
			ref.e.setComposition(core.Composition{
				Composing:    true,
				Text:         preedit,
				Selection:    core.TextRange{Start: st.offset, End: st.offset},
				HasSelection: st.hasSel,
				Clauses:      clauses,
			})
		})
		app.Settle()

		wantX := preeditStartX + st.wantDX
		cb, ok := ref.CaretBounds()
		if !ok {
			t.Fatalf("%s: CaretBounds not ready", st.name)
		}
		if math.Abs(float64(cb.Frame.Origin.X)-wantX) > 0.5 {
			t.Fatalf("%s: CaretBounds.X = %v, want %v", st.name, cb.Frame.Origin.X, wantX)
		}

		carets := findViewsByBg(app.Find("id:editor-text"), caretColor)
		if len(carets) != 1 {
			t.Fatalf("%s: expected 1 caret view, got %d", st.name, len(carets))
		}
		if math.Abs(float64(carets[0].Frame.Origin.X)-wantX) > 0.5 {
			t.Fatalf("%s: mounted caret X = %v, want %v", st.name, carets[0].Frame.Origin.X, wantX)
		}

		sink := app.Find("label:Code")
		if math.Abs(float64(sink.Frame.Origin.X)-wantX) > 0.5 {
			t.Fatalf("%s: sink X = %v, want %v", st.name, sink.Frame.Origin.X, wantX)
		}
		wantBox := core.Bounds{Size: core.Size{Width: 2, Height: 20}}
		if sink.Input.CompositionBox != wantBox {
			t.Fatalf("%s: sink CompositionBox = %+v, want %+v", st.name, sink.Input.CompositionBox, wantBox)
		}
	}

	// Verify multi-clause spans rendered on row 0.
	var spans []core.Span
	app.Post(func() { spans = ref.e.rowSpans(0) })
	app.Settle()
	var foundThick, foundDotted, foundThin bool
	for _, sp := range spans {
		switch sp.Content {
		case "a中":
			foundThick = sp.Style.TextDecoration == core.TextDecorationUnderline &&
				sp.Style.TextDecorationStyle == core.DecorationSolid &&
				sp.Style.TextDecorationThickness == core.Pt(2) &&
				sp.Style.TextDecorationColor == core.RGB(0x0066cc)
		case "😀":
			foundDotted = sp.Style.TextDecoration == core.TextDecorationUnderline &&
				sp.Style.TextDecorationStyle == core.DecorationDotted &&
				sp.Style.TextDecorationThickness == core.Pt(1)
		case "b":
			foundThin = sp.Style.TextDecoration == core.TextDecorationUnderline &&
				sp.Style.TextDecorationStyle == core.DecorationSolid &&
				sp.Style.TextDecorationThickness == core.Pt(1)
		}
	}
	if !foundThick || !foundDotted || !foundThin {
		t.Fatalf("clause spans mismatch (thick=%v dotted=%v thin=%v): %+v", foundThick, foundDotted, foundThin, spans)
	}

	// Verify search match on ')' after preedit + InlayAfter shifted right by preedit's full width.
	wantCloseX := initialCloseX + (asciiW + cjkW + emojiW + asciiW)
	matches := findViewsByBg(app.Find("id:editor-text"), matchColor)
	if len(matches) != 1 || math.Abs(float64(matches[0].Frame.Origin.X)-wantCloseX) > 0.5 {
		t.Fatalf("search match on ')' X = %+v, want %v", matches, wantCloseX)
	}

	// Non-empty inner composition selection [1..4] ("中😀") highlights that clause and updates CompositionBox width.
	app.Post(func() {
		ref.e.setComposition(core.Composition{
			Composing:    true,
			Text:         preedit,
			Selection:    core.TextRange{Start: 1, End: 4},
			HasSelection: true,
			Clauses:      clauses,
		})
	})
	app.Settle()

	if carets := findViewsByBg(app.Find("id:editor-text"), caretColor); len(carets) != 0 {
		t.Fatalf("expected collapsed caret bar hidden during non-empty inner selection, got %d", len(carets))
	}
	selViews := findViewsByBg(app.Find("id:editor-text"), selColor)
	wantSelX := preeditStartX + asciiW
	wantSelW := cjkW + emojiW
	if len(selViews) != 1 ||
		math.Abs(float64(selViews[0].Frame.Origin.X)-wantSelX) > 0.5 ||
		math.Abs(float64(selViews[0].Frame.Size.Width)-wantSelW) > 0.5 {
		t.Fatalf("inner composition selection box = %+v, want X=%v W=%v", selViews, wantSelX, wantSelW)
	}
	sink := app.Find("label:Code")
	if math.Abs(float64(sink.Frame.Origin.X)-wantSelX) > 0.5 {
		t.Fatalf("sink X during inner clause selection = %v, want %v", sink.Frame.Origin.X, wantSelX)
	}
	if math.Abs(float64(sink.Input.CompositionBox.Size.Width)-wantSelW) > 0.5 || sink.Input.CompositionBox.Size.Height != 20 {
		t.Fatalf("CompositionBox during inner clause selection = %+v, want W=%v H=20", sink.Input.CompositionBox, wantSelW)
	}

	// Clause-only update (same text and inner selection) updates spans in place.
	switched := []core.CompositionClause{
		{Range: core.TextRange{Start: 0, End: 5}, Underline: core.CompositionUnderlineWavy, LineColor: core.RGB(0xcc3300)},
	}
	app.Post(func() {
		ref.e.setComposition(core.Composition{
			Composing:    true,
			Text:         preedit,
			Selection:    core.TextRange{Start: 5, End: 5},
			HasSelection: true,
			Clauses:      switched,
		})
	})
	app.Settle()
	if st := app.SpanStyle("text:a中😀b"); st.DecorationStyle != core.DecorationWavy || st.DecorationColor != core.RGB(0xcc3300) {
		t.Fatalf("clause-only update span style = %+v", st)
	}

	// Ending composition restores ')' position and normal caret.
	app.Post(func() {
		ref.e.inComposition = false
		ref.e.setComposition(core.Composition{})
	})
	app.Settle()
	matches = findViewsByBg(app.Find("id:editor-text"), matchColor)
	if len(matches) != 1 || math.Abs(float64(matches[0].Frame.Origin.X)-initialCloseX) > 0.5 {
		t.Fatalf("search match after composition end = %+v, want X=%v", matches, initialCloseX)
	}
	if len(findViewsByBg(app.Find("id:editor-text"), caretColor)) != 1 {
		t.Fatal("normal caret not restored after composition ended")
	}
}

func TestCompositionSoftWrapAndHorizontalScroll(t *testing.T) {
	const field = "label:Code"
	caretColor := core.RGB(0xee1122)

	t.Run("soft wrap wraps long preedit onto continuation row and unwraps on cancel", func(t *testing.T) {
		var ref Ref
		// Width 130pt minus pad*2 = 122pt -> 122 / 7.8 = 15 columns per row.
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Editor{
				Ref:           &ref,
				TestID:        "editor",
				Label:         "Code",
				AutoFocus:     true,
				SoftWrap:      true,
				NoLineNumbers: true,
				NoFolding:     true,
				FontSize:      13,
				LineHeight:    20,
				DefaultValue:  "hello world",
				Styles:        Styles{Caret: core.Style{Background: caretColor}},
				Style:         core.Style{Width: core.Pt(130), Height: core.Pt(120)},
			}
		}, nsgotest.TextEngine(cjkTextEngine{}), nsgotest.Size(130, 120))
		app.Settle()

		ref.SetSelections([]Selection{{Anchor: Position{0, 11}, Head: Position{0, 11}}})
		app.Settle()
		before, _ := ref.CaretBounds()
		if before.Frame.Origin.Y != 0 {
			t.Fatalf("initial caret Y = %v, want 0", before.Frame.Origin.Y)
		}

		// Composing 8 ASCII chars at col 11 overflows 15 cols, wrapping onto row 1 (Y=20).
		app.Compose(field, "nihongo!")
		app.Settle()

		during, _ := ref.CaretBounds()
		if during.Frame.Origin.Y != 20 {
			t.Fatalf("wrapped preedit caret Y = %v, want 20", during.Frame.Origin.Y)
		}
		sink := app.Find(field)
		if sink.Frame.Origin.Y != 20 {
			t.Fatalf("sink Y on wrapped preedit = %v, want 20", sink.Frame.Origin.Y)
		}

		// Cancelling composition unwraps back to row 0 (Y=0).
		app.Compose(field, "")
		app.Settle()
		after, _ := ref.CaretBounds()
		if after.Frame.Origin.Y != 0 {
			t.Fatalf("caret Y after cancel = %v, want 0", after.Frame.Origin.Y)
		}
	})

	t.Run("horizontal scroll follows long preedit and resets width cleanly on cancel", func(t *testing.T) {
		var ref Ref
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Editor{
				Ref:           &ref,
				TestID:        "editor",
				Label:         "Code",
				AutoFocus:     true,
				NoLineNumbers: true,
				NoFolding:     true,
				FontSize:      13,
				LineHeight:    20,
				DefaultValue:  "ab",
				Styles:        Styles{Caret: core.Style{Background: caretColor}},
				Style:         core.Style{Width: core.Pt(120), Height: core.Pt(100)},
			}
		}, nsgotest.TextEngine(cjkTextEngine{}), nsgotest.Size(120, 100))
		app.Settle()

		ref.SetSelections([]Selection{{Anchor: Position{0, 2}, Head: Position{0, 2}}})
		app.Settle()
		initialW := app.Find("id:editor-text").Frame.Size.Width

		// Compose a long CJK preedit wider than the 120pt viewport.
		longPreedit := strings.Repeat("漢", 15)
		app.Compose(field, longPreedit)
		app.Settle()

		compW := app.Find("id:editor-text").Frame.Size.Width
		if compW <= initialW {
			t.Fatalf("content width during long preedit = %v, want > %v", compW, initialW)
		}
		if ref.ScrollOffset().X <= 0 {
			t.Fatalf("horizontal scroll offset = %v, want > 0 to reveal inner caret", ref.ScrollOffset().X)
		}

		// Moving inner composition caret back to start (0) reveals the start horizontally.
		app.Post(func() {
			ref.e.setComposition(core.Composition{
				Composing:    true,
				Text:         longPreedit,
				Selection:    core.TextRange{Start: 0, End: 0},
				HasSelection: true,
			})
		})
		app.Settle()
		if ref.ScrollOffset().X != 0 {
			t.Fatalf("scroll X after moving inner caret to 0 = %v, want 0", ref.ScrollOffset().X)
		}

		// Cancelling composition restores the original box width without stale widestPx.
		app.Compose(field, "")
		app.Settle()
		if gotW := app.Find("id:editor-text").Frame.Size.Width; gotW != initialW {
			t.Fatalf("content width after cancel = %v, want restored %v", gotW, initialW)
		}
	})
}

func TestCompositionPreservedOnUnrelatedEditAndEndedOnOverlappingEdit(t *testing.T) {
	const field = "label:Code"
	var ref Ref
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Editor{
			Ref:          &ref,
			Label:        "Code",
			AutoFocus:    true,
			DefaultValue: "first\nsecond",
			Style:        core.Style{Width: core.Pt(400), Height: core.Pt(160)},
		}
	}, nsgotest.Size(400, 160))
	app.Settle()

	ref.SetSelections([]Selection{{Anchor: Position{1, 6}, Head: Position{1, 6}}})
	app.Settle()

	app.Compose(field, "ni")
	app.Settle()

	// Unrelated external edit on line 0 preserves active composition on line 1.
	app.Post(func() {
		ref.EditOutsideHistory([]Edit{{Range: Range{Start: Position{0, 0}, End: Position{0, 0}}, Text: "// "}})
	})
	app.Settle()

	if !app.Exists("text:secondni") {
		t.Fatalf("unrelated EditOutsideHistory dropped inline preedit:\n%s", app.Dump())
	}
	app.Commit(field, "你")
	app.Settle()
	if got := ref.Value(); got != "// first\nsecond你" {
		t.Fatalf("commit after unrelated edit = %q, want %q", got, "// first\nsecond你")
	}

	// Overlapping edit across the composing caret aborts the stale composition cleanly.
	app.Compose(field, "hao")
	app.Settle()
	app.Post(func() {
		ref.EditOutsideHistory([]Edit{{Range: Range{Start: Position{1, 0}, End: Position{1, 7}}, Text: "replaced"}})
	})
	app.Settle()
	if v := app.Find(field); v.Composing != "" {
		t.Fatalf("overlapping edit left field composing %q", v.Composing)
	}
	if got := ref.Value(); got != "// first\nreplaced" {
		t.Fatalf("document after overlapping edit = %q, want %q", got, "// first\nreplaced")
	}
}
