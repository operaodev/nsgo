package editor

import (
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base/internal/syntax"
	"github.com/nsgo-dev/nsgo/core"
)

var nextIMEID atomic.Uint64

// rowComp describes an active IME composition showing inline at byte offset at
// on a display row.
type rowComp struct {
	at   int
	text string
}

// compPiece is a styled slice of an IME preedit string split at clause boundaries.
type compPiece struct {
	text      string
	hasClause bool
	clause    core.CompositionClause
}

// compositionPieces splits comp into pieces styled by clauses (in UTF-16 units
// of comp). Gaps between clauses take the base composition style, and an empty
// or out-of-range clause list falls back to one piece over comp.
func compositionPieces(comp string, clauses []core.CompositionClause) []compPiece {
	if len(clauses) == 0 {
		return []compPiece{{text: comp}}
	}
	n16 := utf16Len(comp)
	out := make([]compPiece, 0, len(clauses))
	at := 0
	for _, c := range clauses {
		from := min(max(c.Range.Start, at), n16)
		to := min(max(c.Range.End, 0), n16)
		if from >= to {
			continue
		}
		if from > at {
			out = append(out, compPiece{text: comp[byteCol(comp, at):byteCol(comp, from)]})
		}
		out = append(out, compPiece{
			text:      comp[byteCol(comp, from):byteCol(comp, to)],
			hasClause: true,
			clause:    c,
		})
		at = to
	}
	if len(out) == 0 {
		return []compPiece{{text: comp}}
	}
	if at < n16 {
		out = append(out, compPiece{text: comp[byteCol(comp, at):]})
	}
	return out
}

// clauseStyle turns a CompositionClause into span text styling overlaid on the
// editor's base composition style.
func clauseStyle(c core.CompositionClause) core.Style {
	var st core.Style
	switch c.Underline {
	case core.CompositionUnderlineNone:
		st.TextDecoration = core.TextDecorationNone
	case core.CompositionUnderlineDotted:
		st.TextDecoration = core.TextDecorationUnderline
		st.TextDecorationStyle = core.DecorationDotted
	case core.CompositionUnderlineDashed:
		st.TextDecoration = core.TextDecorationUnderline
		st.TextDecorationStyle = core.DecorationDashed
	case core.CompositionUnderlineWavy:
		st.TextDecoration = core.TextDecorationUnderline
		st.TextDecorationStyle = core.DecorationWavy
	default:
		st.TextDecoration = core.TextDecorationUnderline
		st.TextDecorationStyle = core.DecorationSolid
	}
	if c.Underline != core.CompositionUnderlineNone {
		if c.Thick {
			st.TextDecorationThickness = core.Pt(2)
		} else {
			st.TextDecorationThickness = core.Pt(1)
		}
	}
	if c.Color != 0 {
		st.Color = c.Color
	}
	if c.Background != 0 {
		st.Background = c.Background
	}
	if c.LineColor != 0 {
		st.TextDecorationColor = c.LineColor
	}
	return st
}

func sanitizeCompText(s string) string {
	if strings.IndexAny(s, "\r\n") < 0 {
		return s
	}
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// innerCaretUTF16 returns the active composition caret offset in UTF-16 units
// of the sanitized preedit text, defaulting to the end when HasSelection is false.
func (e *ed) innerCaretUTF16() int {
	comp := e.composing.GetUntracked()
	if comp == "" {
		return 0
	}
	n16 := utf16Len(comp)
	if !e.imeHasSel {
		return n16
	}
	return min(max(e.imeSel.End, 0), n16)
}

// innerSelectionUTF16 returns the non-empty selected range [start, end] in
// UTF-16 units of the active preedit text, or ok=false when collapsed/unset.
func (e *ed) innerSelectionUTF16() (start, end int, ok bool) {
	comp := e.composing.GetUntracked()
	if comp == "" || !e.imeHasSel || e.imeSel.Start == e.imeSel.End {
		return 0, 0, false
	}
	n16 := utf16Len(comp)
	a := min(max(min(e.imeSel.Start, e.imeSel.End), 0), n16)
	b := min(max(max(e.imeSel.Start, e.imeSel.End), 0), n16)
	if a >= b {
		return 0, 0, false
	}
	return a, b, true
}

// compPrefixMetrics measures the prefix of comp up to u16 raw UTF-16 code units
// starting at display column startCol: its column span, fallback pixel width,
// and rendered UTF-16 length (with tabs expanded to spaces).
func compPrefixMetrics(comp string, startCol, tab int, cw, ww float32, u16 int) (cols int, px float32, renderedUnits int) {
	if comp == "" || u16 <= 0 {
		return 0, 0, 0
	}
	tab = max(tab, 1)
	col := startCol
	rawU := 0
	for i := 0; i < len(comp); {
		if rawU >= u16 {
			break
		}
		if b := comp[i]; b < utf8.RuneSelf {
			if b == '\t' {
				w := tab - col%tab
				col += w
				px += float32(w) * cw
				renderedUnits += w
			} else {
				col++
				px += cw
				renderedUnits++
			}
			rawU++
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(comp[i:])
		rl := utf16RuneLen(r)
		if rawU+rl > u16 {
			break
		}
		if wide(r) {
			col += 2
			px += ww
		} else {
			col++
			px += cw
		}
		renderedUnits += rl
		rawU += rl
		i += sz
	}
	return col - startCol, px, renderedUnits
}

// rowCompOn returns the active composition on display row row, or zero when
// row does not own the active composition.
func (e *ed) rowCompOn(row int, d dispRow, l string) rowComp {
	comp := e.composing.GetUntracked()
	if comp == "" || d.block != nil {
		return rowComp{}
	}
	h := e.st.r().clamp(e.st.primary().head)
	if d.line != h.line {
		return rowComp{}
	}
	rowEnd := min(d.end, len(l))
	start := min(max(d.start, 0), rowEnd)
	if h.col < start || h.col > rowEnd || (h.col == rowEnd && !e.ownsEnd(row)) {
		return rowComp{}
	}
	return rowComp{at: h.col, text: comp}
}

// layoutInlaysIn returns line's inlays together with a synthetic column span
// for any active IME composition on line, so soft-wrap breaks rows cleanly
// around inline preedit text without mutating Decoration.Inlay lists.
func (e *ed) layoutInlaysIn(line int) []inlay {
	base := e.inlaysIn(line)
	comp := e.composing.GetUntracked()
	if comp == "" {
		return base
	}
	h := e.st.r().clamp(e.st.primary().head)
	if line != h.line {
		return base
	}
	cw, ww := e.lineCharW(line), e.lineWideW(line)
	_, px, _ := compPrefixMetrics(comp, 0, e.st.tab, cw, ww, math.MaxInt)
	cols := max(int(math.Ceil(float64(px/max(cw, 1)-0.01))), 1)
	synth := inlay{at: h.col, before: true, cols: cols}
	if len(base) == 0 {
		return []inlay{synth}
	}
	out := make([]inlay, 0, len(base)+1)
	inserted := false
	for _, in := range base {
		if !inserted && (in.at > h.col || (in.at == h.col && !in.before)) {
			out = append(out, synth)
			inserted = true
		}
		out = append(out, in)
	}
	if !inserted {
		out = append(out, synth)
	}
	return out
}

// compLinePx returns the estimated or laid-out pixel width of the line holding
// an active composition, or 0 while no composition is active.
func (e *ed) compLinePx() float32 {
	comp := e.composing.GetUntracked()
	if comp == "" {
		return 0
	}
	h := e.st.r().clamp(e.st.primary().head)
	cw, ww := e.lineCharW(h.line), e.lineWideW(h.line)
	_, linePx := lineMeasure(e.st.line(h.line), e.st.tab, cw, ww)
	_, compPx, _ := compPrefixMetrics(comp, 0, e.st.tab, cw, ww, math.MaxInt)
	est := linePx + compPx + float32(e.inlaySum(h.line))*cw
	return max(est, e.compLaidPx)
}

// syncCompWrap updates soft-wrap display rows for the given lines when
// composition text appears, grows, shrinks or ends. It reports whether the
// display row count changed.
func (e *ed) syncCompWrap(lines ...int) bool {
	if !e.softWrap() || e.st.disp == nil || e.st.disp.identity {
		return false
	}
	r := e.st.r()
	changed := false
	prev := -1
	for _, line := range lines {
		if line < 0 || line >= r.lines() || line == prev {
			continue
		}
		prev = line
		re := e.st.disp.patchSingleLine(r, line, e.st.wrap, e.st.tab, e.st.lineWrap, e.st.lineInlays, e.st.wideCols)
		if !re.empty() {
			changed = true
			if !e.uniform && e.tops != nil {
				var hbuf [16]float32
				newH := hbuf[:0]
				if re.newCount > len(hbuf) {
					newH = make([]float32, 0, re.newCount)
				}
				for i := range re.newCount {
					newH = append(newH, e.dispRowHeight(re.atRow+i, r))
				}
				e.tops.splice(re.atRow, re.oldCount, newH)
				if e.tops.count() != e.st.disp.count() {
					e.rebuildGeometry()
				}
			}
		}
	}
	return changed
}

// setComposition updates the editor's active IME preedit text, inner caret or
// selection, and clause styles, deleting any non-empty selection on start so
// the replacement and final commit group into a single undo step.
func (e *ed) setComposition(c core.Composition) {
	text := ""
	if c.Composing {
		text = sanitizeCompText(c.Text)
	}
	prevText := e.composing.GetUntracked()
	prevLine := e.st.r().clamp(e.st.primary().head).line
	prevBoxW := float32(0)
	if !e.softWrap() {
		prevBoxW = core.Untracked(e.cx, e.boxWidth)
	}
	starts := !e.inComposition && c.Composing
	moves := text != prevText || (text != "" && (c.HasSelection != e.imeHasSel || c.Selection != e.imeSel))

	if c.Composing {
		e.inComposition = true
		if starts {
			e.imeID = nextIMEID.Add(1)
		}
	}

	e.composing.Set(text)
	e.compLaidPx = 0
	if text == "" {
		e.imeSel = core.TextRange{}
		e.imeHasSel = false
		e.imeClauses = nil
	} else {
		e.imeSel = c.Selection
		e.imeHasSel = c.HasSelection
		e.imeClauses = slices.Clone(c.Clauses)
	}

	if starts && text != "" {
		e.hideInline()
		e.touchSel = nil
		e.clearTouchInteraction()
		if !e.readOnly() && e.st.hasNonEmptySelection() {
			e.st.buf.open = false
			e.st.buf.activeCompID = e.imeID
			changes := e.st.deleteSelections()
			e.st.buf.activeCompID = 0
			if len(changes) > 0 {
				e.changed(changes, true)
			}
		}
	}

	curHead := e.st.r().clamp(e.st.primary().head)
	curLine := curHead.line
	rowsChanged := e.syncCompWrap(prevLine, curLine)
	widthChanged := false
	if !e.softWrap() {
		nextBoxW := core.Untracked(e.cx, e.boxWidth)
		widthChanged = math.Abs(float64(nextBoxW-prevBoxW)) > 0.5
	}

	e.cx.Batch(func() {
		e.imeRev.Update(inc)
		if rowsChanged || widthChanged {
			e.textRev.Update(inc)
		} else {
			e.bumpLineRowRevs(curLine)
			if prevLine != curLine {
				e.bumpLineRowRevs(prevLine)
			}
		}
	})

	if moves && text != "" {
		e.reveal(curHead, false)
	}
}

// endCompositionForApp aborts an active IME composition when programmatic edits
// or cursor jumps replace the context around the caret.
func (e *ed) endCompositionForApp() {
	if !e.inComposition && e.composing.GetUntracked() == "" {
		return
	}
	prevLine := e.st.r().clamp(e.st.primary().head).line
	e.resettingComposition = true
	e.inComposition = false
	e.composing.Set("")
	e.imeSel = core.TextRange{}
	e.imeHasSel = false
	e.imeClauses = nil
	e.imeID = 0
	e.compLaidPx = 0
	rowsChanged := e.syncCompWrap(prevLine)
	e.cx.Batch(func() {
		e.imeRev.Update(inc)
		if rowsChanged || !e.softWrap() {
			e.textRev.Update(inc)
		} else {
			e.bumpLineRowRevs(prevLine)
		}
	})
	e.sinkRef.CommitComposition()
}

// compContextStyle computes the surrounding syntax/lineSpan/decoration text
// style strictly spanning at on line, merged under the Composition part.
func (e *ed) compContextStyle(line, at int, l string, toks []tok) (core.Style, string) {
	palette := syntax.Palette(e.cx)
	var style core.Style
	var class string
	for _, t := range toks {
		if t.Start < at && at < t.End {
			style = palette[t.Kind]
			break
		}
	}
	if e.p.LineSpans != nil {
		for _, sp := range e.p.LineSpans(line, l) {
			a, b := max(sp.Start, 0), min(sp.End, len(l))
			if a < at && at < b {
				style = merge(style, sp.Style)
				class = joinClasses(class, sp.Class)
			}
		}
	}
	e.visitLineMarks(line, func(m *mark) {
		if m.deco == nil || m.deco.Block || m.deco.Inlay != "" {
			return
		}
		ms := 0
		if m.from.line == line {
			ms = m.from.col
		}
		me := len(l)
		if m.to.line == line {
			me = m.to.col
		}
		if ms < at && at < me {
			if k := syntax.KindNamed(string(m.deco.Token)); k != syntax.Plain {
				style = palette[k]
			}
			style = merge(style, m.deco.Style)
			class = joinClasses(class, m.deco.Class)
		}
	})
	style = merge(style, core.Style{TextDecoration: core.TextDecorationUnderline}, e.styles().Composition)
	class = joinClasses(class, e.p.Classes.Composition)
	return style, class
}

// compOffsetX returns the X coordinate in the rows' box (including pad) of
// UTF-16 offset u16 inside rc.text on display row row.
func (e *ed) compOffsetX(row int, d dispRow, l string, shapes []shape, inlays []inlay, rc rowComp, u16 int) float32 {
	end := min(d.end, len(l))
	start := min(max(d.start, 0), end)
	cw := e.lineCharW(d.line)
	if rowIsRenderedASCIIComp(l, start, end, shapes, rc) {
		base := colOfComp(l, shapes, inlays, rc, 0, e.st.tab, start, edgeStart)
		return pad + float32(colOfComp(l, shapes, inlays, rc, u16, e.st.tab, rc.at, edgeCaret)-base)*cw
	}
	owns := e.ownsEnd(row)
	if ref := e.mountedRowRef(row, d, l); ref != nil {
		u := rowUTF16Comp(l, d, shapes, inlays, rc, u16, e.st.tab, owns, rc.at, edgeCaret)
		if box, ok := ref.TextCaretBox(u, false); ok {
			return pad + float32(box.Origin.X)
		}
	}
	return pad + rowWidthFallbackComp(l, d, shapes, inlays, rc, u16, e.st.tab, owns, rc.at, edgeCaret, cw, e.lineWideW(d.line))
}

// compSelectionRects returns the selection highlight rect(s) for a non-empty
// inner composition selection [Start, End] when the composing row is in [s, end).
func (e *ed) compSelectionRects(s, end int, out []rect) []rect {
	u0, u1, ok := e.innerSelectionUTF16()
	if !ok || e.st.disp.count() == 0 {
		return out
	}
	r := e.st.r()
	h := r.clamp(e.st.primary().head)
	row := e.st.disp.rowOf(h)
	if row < s || row >= end {
		return out
	}
	d := e.st.disp.row(row, r)
	if d.block != nil || !e.st.disp.visibleLine(d.line) {
		return out
	}
	l := r.line(d.line)
	rc := e.rowCompOn(row, d, l)
	if rc.text == "" {
		return out
	}
	shapes, inlays := e.shapesIn(d.line), e.inlaysIn(d.line)
	y, rh := e.rowTop(row), e.rowHeight(row)
	style, class := &e.styles().Selection, e.p.Classes.Selection
	rowEnd := min(d.end, len(l))
	start := min(max(d.start, 0), rowEnd)
	if !rowIsRenderedASCIIComp(l, start, rowEnd, shapes, rc) {
		owns := e.ownsEnd(row)
		if ref := e.mountedRowRef(row, d, l); ref != nil {
			ru0 := rowUTF16Comp(l, d, shapes, inlays, rc, u0, e.st.tab, owns, rc.at, edgeCaret)
			ru1 := rowUTF16Comp(l, d, shapes, inlays, rc, u1, e.st.tab, owns, rc.at, edgeCaret)
			if ru1 > ru0 {
				if boxes := ref.TextRangeBoxes(ru0, ru1); len(boxes) > 0 {
					for _, bx := range boxes {
						if rw := float32(bx.Size.Width); rw > 0 {
							out = append(out, rect{pad + float32(bx.Origin.X), y, rw, rh, style, class})
						}
					}
					return out
				}
			}
		}
	}
	x0 := e.compOffsetX(row, d, l, shapes, inlays, rc, u0)
	x1 := e.compOffsetX(row, d, l, shapes, inlays, rc, u1)
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if x1 > x0 {
		out = append(out, rect{x0, y, x1 - x0, rh, style, class})
	}
	return out
}

// compAnchorOnRow returns the horizontal position and width (in the rows' box)
// of the active IME candidate anchor on row: the selected inner range when
// non-empty, or the inner composition / document caret otherwise.
func (e *ed) compAnchorOnRow(row int, h pos) (x, w float32) {
	caretW := float32(1)
	if cw, ok := e.styles().Caret.Width.Points(); ok && cw > 1 {
		caretW = float32(cw)
	}
	if u0, u1, ok := e.innerSelectionUTF16(); ok {
		r := e.st.r()
		d := e.st.disp.row(row, r)
		if d.block == nil {
			l := r.line(d.line)
			if rc := e.rowCompOn(row, d, l); rc.text != "" {
				shapes, inlays := e.shapesIn(d.line), e.inlaysIn(d.line)
				x0 := e.compOffsetX(row, d, l, shapes, inlays, rc, u0)
				x1 := e.compOffsetX(row, d, l, shapes, inlays, rc, u1)
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				return x0, max(x1-x0, caretW)
			}
		}
	}
	return e.xOf(h), caretW
}

// sinkAnchor computes the sink Input's clamped frame in the editor and its
// CompositionBox in the sink's own local points (tracked).
func (e *ed) sinkAnchor() (left, top, height float32, compBox core.Bounds) {
	e.selRev.Get()
	e.textRev.Get()
	e.marksRev.Get()
	e.geoRev.Get()
	e.imeRev.Get()
	e.composing.Get()
	if e.st.disp.count() == 0 {
		h := max(e.lh, 1)
		return 0, 0, h, core.Bounds{Size: core.Size{Width: 1, Height: core.Points(h)}}
	}
	h := e.st.r().clamp(e.st.primary().head)
	row := e.st.disp.rowOf(h)
	rh := max(e.rowHeight(row), 1)
	anchorX, anchorW := e.compAnchorOnRow(row, h)
	sx := float32(e.scrollX.Get())
	if e.softWrap() {
		sx = 0
	}
	sy := float32(e.scrollY.Get())
	vp := e.viewport.Get()
	rawX := e.gutterWidth() + anchorX - sx
	rawY := e.rowTop(row) - sy
	left = max(min(rawX, float32(vp.Width)-2), 0)
	top = max(min(rawY, float32(vp.Height)-rh), 0)
	offsetX, offsetY := float32(0), float32(0)
	if vp.Width > 0 {
		offsetX = rawX - left
	}
	if vp.Height > 0 {
		offsetY = rawY - top
	}
	compBox = core.Bounds{
		Origin: core.Point{X: core.Points(offsetX), Y: core.Points(offsetY)},
		Size:   core.Size{Width: core.Points(max(anchorW, 1)), Height: core.Points(rh)},
	}
	return left, top, rh, compBox
}
