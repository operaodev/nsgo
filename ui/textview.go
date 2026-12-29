package ui

import (
	"maps"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo/base/textview"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	textViewPartCount        = int(textview.PartSearchSelected) + 1
	maxTextViewStyleCacheLen = 32
)

type textViewStyleKey struct {
	palette Palette
	dark    bool
}

type textViewStyleEntry struct {
	table   [textViewPartCount]core.Style
	present [textViewPartCount]bool
	mapOnce sync.Once
	styles  textview.Styles
}

func (e *textViewStyleEntry) cloneStyles() textview.Styles {
	e.mapOnce.Do(func() {
		count := 0
		for _, ok := range e.present {
			if ok {
				count++
			}
		}
		m := make(textview.Styles, count)
		for i, ok := range e.present {
			if ok {
				m[textview.Part(i)] = e.table[i]
			}
		}
		e.styles = m
	})
	out := maps.Clone(e.styles)
	if act, ok := out[textview.PartCodeBlockAction]; ok && act.Hover != nil {
		hover := *act.Hover
		act.Hover = &hover
		out[textview.PartCodeBlockAction] = act
	}
	if tm, ok := out[textview.PartTaskMarker]; ok && len(tm.Shadows) > 0 {
		tm.Shadows = slices.Clone(tm.Shadows)
		out[textview.PartTaskMarker] = tm
	}
	return out
}

var (
	textViewStylesMu    sync.RWMutex
	textViewStylesCache = map[textViewStyleKey]*textViewStyleEntry{}
)

func cachedTextViewStyles(cx *core.Scope) *textViewStyleEntry {
	key := textViewStyleKey{
		palette: ColorsOf(cx).Now(),
		dark:    cx.Dark(),
	}
	textViewStylesMu.RLock()
	entry := textViewStylesCache[key]
	textViewStylesMu.RUnlock()
	if entry != nil {
		return entry
	}
	built := buildTextViewStyleEntry(key.palette, key.dark)
	textViewStylesMu.Lock()
	if existing := textViewStylesCache[key]; existing != nil {
		textViewStylesMu.Unlock()
		return existing
	}
	if len(textViewStylesCache) >= maxTextViewStyleCacheLen {
		clear(textViewStylesCache)
	}
	textViewStylesCache[key] = built
	textViewStylesMu.Unlock()
	return built
}

// TextView is textview.TextView in ui's type and colors: its headings, quotes and alerts, lists, code, tables, tasks with Checkbox's box and mark unless the app's TaskCheckbox draws the mark, and links, whose hint is LinkHint unless the app's LinkHint draws it. The app's StyleOf merges over ui's styles, and its Styles over both, as they do in base. Code is colored by the app's Highlighter, such as highlight.New's. What plugins draw in blocks, typeset display formulas and diagrams, sits on the code's background with its padding inside the scroll, so the scroll bar runs along the block's edge as a code block's does.
type TextView textview.TextView

// Render implements core.Node.
func (v TextView) Render(cx *core.Scope) core.Node {
	styles := core.NewMemo(cx, func() *textViewStyleEntry { return cachedTextViewStyles(cx) })
	out := textview.TextView(v)
	if out.LinkHint == nil {
		out.LinkHint = linkHint
	}
	if out.TaskCheckbox == nil {
		out.TaskCheckbox = taskCheckMark
	}
	if app := v.StyleOf; app != nil {
		out.StyleOf = func(p textview.Part) core.Style {
			var s core.Style
			if int(p) < textViewPartCount {
				s = styles.Get().table[p]
			}
			return s.Merge(app(p))
		}
	} else {
		out.StyleOf = func(p textview.Part) core.Style {
			if int(p) < textViewPartCount {
				return styles.Get().table[p]
			}
			return core.Style{}
		}
	}
	return out
}

// TextViewStyles are TextView's styles where cx is, by part, for a
// textview.TextView the app styles further. It reads the palette, so
// read it where Themed does.
func TextViewStyles(cx *core.Scope) textview.Styles {
	return cachedTextViewStyles(cx).cloneStyles()
}

func buildTextViewStyleEntry(c Palette, dark bool) *textViewStyleEntry {
	e := &textViewStyleEntry{}
	set := func(p textview.Part, s core.Style) {
		e.table[p] = s
		e.present[p] = true
	}
	semibold := core.Style{FontWeight: Semibold}
	code := TypeCode.Merge(core.Style{Background: c.Inset, CornerRadius: RadiusSmall, Color: c.Code})
	alert := func(color core.Color) core.Style {
		return core.Style{BorderColors: core.EdgeColors{Left: color}, Color: c.Text}
	}
	size := func(s core.Style, by core.Points) core.Style {
		s.FontSize += by
		s.LineHeight += by + by/3
		return s
	}

	set(textview.PartRoot, TypeBody.Merge(core.Style{Color: c.Text, Gap: 12, SelectionColor: c.Selection}))
	set(textview.PartParagraph, core.Style{})
	set(textview.PartHeading, semibold.Merge(core.Style{Color: c.Text, Margin: core.Edges{Top: 8}}))
	set(textview.PartHeading1, size(TypeHeading, 4))
	set(textview.PartHeading2, TypeHeading)
	set(textview.PartHeading3, TypeTitle)
	set(textview.PartHeading4, size(TypeLabel, 1).Merge(semibold))
	set(textview.PartHeading5, TypeLabel.Merge(semibold))
	set(textview.PartHeading6, TypeLabel.Merge(semibold).Merge(core.Style{Color: c.Muted}))

	set(textview.PartBlockquote, core.Style{Gap: 8, Padding: core.Edges{Left: 12}, Borders: core.Edges{Left: 3},
		BorderColors: core.EdgeColors{Left: c.Border}, Color: c.Muted})
	set(textview.PartAlert, core.Style{Gap: 4, Padding: core.Symmetric(8, 12), Background: c.Inset, Borders: core.Edges{Left: 3},
		CornerRadii: core.Corners{TopRight: RadiusSmall, BottomRight: RadiusSmall}})
	set(textview.PartAlertNote, alert(c.Info))
	set(textview.PartAlertTip, alert(c.Up))
	set(textview.PartAlertImportant, alert(c.Accent))
	set(textview.PartAlertWarning, alert(c.Warn))
	set(textview.PartAlertCaution, alert(c.Danger))
	set(textview.PartAlertTitle, TypeLabel)
	set(textview.PartAlertContent, core.Style{Gap: 8})

	set(textview.PartList, core.Style{Gap: 4})
	set(textview.PartListItem, core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 8})
	set(textview.PartListMarker, core.Style{Color: c.Muted, MinWidth: core.Pt(TypeBody.FontSize)})
	// Its type is the check's where the app draws a textview.TextView in these styles.
	set(textview.PartTaskMarker, checkboxFaceFor(dark).Merge(core.Style{Margin: core.Edges{Top: (TypeBody.LineHeight - iconSize) / 2},
		FontSize: TypeCaption.FontSize, LineHeight: TypeCaption.FontSize}))
	set(textview.PartTaskMarkerChecked, *checkboxOn)
	set(textview.PartListItemContent, core.Style{Gap: 4, FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})
	set(textview.PartTaskDone, core.Style{Color: c.Muted, TextDecoration: core.TextDecorationLineThrough})

	set(textview.PartCodeBlock, core.Style{Background: c.Inset, CornerRadius: RadiusInset, BorderWidth: 1, BorderColor: c.Line})
	set(textview.PartCodeBlockHeader, core.Style{Direction: core.Row, Gap: 4, Padding: core.All(4), Top: core.Pt(0), Right: core.Pt(0)})
	set(textview.PartCodeBlockAction, TypeCaption.Merge(core.Style{Padding: core.Symmetric(2, 8), CornerRadius: RadiusSmall,
		Background: c.Raised, BorderWidth: 1, BorderColor: c.Border, Color: c.Muted,
		Hover: &core.Style{Color: c.Text}}))
	set(textview.PartCodeBlockScroll, core.Style{Padding: core.Symmetric(12, 16)})
	set(textview.PartCodeBlockCode, TypeCode.Merge(core.Style{Color: c.Code}))
	set(textview.PartCode, code)
	set(textview.PartKeyboard, code.Merge(core.Style{Background: c.Raised}))

	set(textview.PartStrong, semibold)
	set(textview.PartEmphasis, core.Style{FontStyle: core.FontStyleItalic})
	set(textview.PartStrikethrough, core.Style{TextDecoration: core.TextDecorationLineThrough})
	set(textview.PartUnderline, core.Style{TextDecoration: core.TextDecorationUnderline})
	set(textview.PartMark, core.Style{Background: c.Selection})
	set(textview.PartSpoiler, core.Style{Background: c.Muted.Over(c.Surface), CornerRadius: RadiusSmall})
	// A search's matches, the selected one stronger, as a browser's find marks them.
	set(textview.PartSearch, core.Style{Background: c.Warn.Faded(0.3)})
	set(textview.PartSearchSelected, core.Style{Background: c.Warn.Faded(0.7)})
	set(textview.PartSuperscript, core.Style{FontSize: TypeCaption.FontSize, VerticalAlign: core.VerticalAlignSuper})
	set(textview.PartSubscript, core.Style{FontSize: TypeCaption.FontSize, VerticalAlign: core.VerticalAlignSub})
	set(textview.PartSmall, core.Style{FontSize: TypeCaption.FontSize})
	set(textview.PartLink, core.Style{Color: c.Accent, TextDecoration: core.TextDecorationUnderline, TextDecorationColor: c.Accent.Faded(0.4)})
	set(textview.PartImage, core.Style{CornerRadius: RadiusControl})

	set(textview.PartTable, core.Style{BorderWidth: 1, BorderColor: c.Border, CornerRadius: RadiusControl, Overflow: core.Hidden})
	set(textview.PartTableRow, core.Style{Borders: core.Edges{Top: 1}, BorderColors: core.EdgeColors{Top: c.Line}})
	set(textview.PartTableHead, core.Style{Background: c.Inset, Borders: core.Edges{Top: core.Zero}})
	set(textview.PartTableCell, core.Style{Padding: core.Symmetric(8, 12)})
	set(textview.PartTableHeaderCell, semibold)
	set(textview.PartTableActions, core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 4})

	set(textview.PartRule, core.Style{Height: core.Pt(1), Background: c.Line, Margin: core.Symmetric(8, 0)})
	set(textview.PartMath, TypeCode)
	set(textview.PartMathBlock, TypeCode.Merge(core.Style{Padding: core.All(12), Background: c.Inset, CornerRadius: RadiusControl}))
	set(textview.PartDrawing, core.Style{Background: c.Inset, CornerRadius: RadiusControl})
	set(textview.PartDrawingScroll, core.Style{Padding: core.All(12)})

	set(textview.PartDetails, core.Style{Gap: 8, Padding: core.Symmetric(8, 12), BorderWidth: 1, BorderColor: c.Border, CornerRadius: RadiusControl})
	set(textview.PartSummary, TypeLabel.Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}))
	set(textview.PartSummaryMarker, core.Style{Color: c.Muted})

	set(textview.PartFootnotes, TypeCaption.Merge(core.Style{Gap: 4, Padding: core.Edges{Top: 12}, Borders: core.Edges{Top: 1},
		BorderColors: core.EdgeColors{Top: c.Line}, Color: c.Muted}))
	set(textview.PartFootnote, core.Style{Direction: core.Row, Gap: 8})
	set(textview.PartFootnoteLabel, core.Style{Color: c.Muted})
	set(textview.PartFootnoteReference, core.Style{Color: c.Accent, FontSize: TypeCaption.FontSize, VerticalAlign: core.VerticalAlignSuper})

	return e
}
