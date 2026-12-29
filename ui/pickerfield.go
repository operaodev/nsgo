package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

var (
	pickerRootDefaultStyle = core.Style{Width: core.Pt(200), AlignSelf: core.AlignStart, Disabled: &disabledFadeStyle}
	invalidRimStyle        = core.Style{BorderColor: core.ColorDanger}
	disabledFadeStyle      = core.Style{Opacity: core.Alpha(disabledOpacity)}
	disabledFillStyle      = core.Style{Background: ColorInset, BorderColor: core.ColorBorder}
	disabledFieldWithBg    = core.Style{Opacity: core.Alpha(disabledOpacity), Background: ColorInset, BorderColor: core.ColorBorder}
	disabledFieldNoBg      = core.Style{Opacity: core.Alpha(disabledOpacity), BorderColor: core.ColorBorder}
	pickerFieldGroupStyle  = core.GroupStyle{
		Hover:       &surfaceHoverStyle,
		Active:      &surfacePressedStyle,
		AriaInvalid: &invalidRimStyle,
		Disabled:    &disabledFillStyle,
	}
	pickerFieldOpenBorderStyle   = core.Style{BorderColor: core.ColorAccent}
	pickerFieldClosedBorderStyle = core.Style{BorderColor: ColorFieldBorder}
	pickerTextColorStyle         = core.Style{Color: core.ColorText}
	pickerPlaceholderColorStyle  = core.Style{Color: ColorFaint}
	listGroupBaseStyle           = core.Style{
		FontSize:   TypeCaption.FontSize,
		LineHeight: TypeCaption.LineHeight,
		Padding:    core.Edges{Top: 6, Right: 8, Bottom: 3, Left: 8},
		Color:      core.ColorTextMuted,
	}
	emptyListStyle = core.Style{
		FontSize:   TypeBody.FontSize,
		LineHeight: TypeBody.LineHeight,
		Padding:    core.All(12),
		TextAlign:  core.TextAlignCenter,
		Color:      core.ColorTextMuted,
	}
	listRowPopupStyle = core.Style{
		Direction:      core.Row,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Gap:            6,
		MinHeight:      core.Pt(menuRowHeight),
		Padding:        core.Symmetric(0, 8),
		CornerRadius:   RadiusControl - 2,
		Color:          core.ColorText,
		Disabled:       Dimmed(),
		Hover:          &surfaceHoverStyle,
		Active:         &surfacePressedStyle,
		Focus:          &surfaceHoverStyle,
		Selected:       &listSelectedStyle,
	}
	listRowSheetStyle = core.Style{
		Direction:      core.Row,
		AlignItems:     core.AlignCenter,
		JustifyContent: core.JustifyCenter,
		Gap:            12,
		MinHeight:      core.Pt(sheetRowHeight),
		Padding:        core.Symmetric(0, 20),
		Color:          core.ColorText,
		Disabled:       Dimmed(),
		Active:         &surfacePressedStyle,
		Focus:          &surfaceHoverStyle,
		Selected:       &listSelectedStyle,
	}
)

// pickerStyle splits a picker's Style as an Input takes its own: the
// height, padding and type are the field's, merged over its look, and the
// rest lays out the view around it, 200 pt wide unless it says otherwise, which fades with all it holds while disabled unless s has a Disabled style.
func pickerStyle(s core.Style) (root, field core.Style) {
	if s.IsZero() {
		return pickerRootDefaultStyle, core.Style{}
	}
	field = core.Style{Height: s.Height, MinHeight: s.MinHeight, MaxHeight: s.MaxHeight, Padding: s.Padding, FontSize: s.FontSize, LineHeight: s.LineHeight}
	s.Padding, s.FontSize, s.LineHeight = core.Edges{}, 0, 0
	return mergeStyle(pickerRootDefaultStyle, s), field
}

// invalidRim is a field's rim while its Invalid holds, over the pointer's and the focus's.
func invalidRim() *core.Style { return &invalidRimStyle }

// disabledOpacity fades a field that takes no input, and what lies over it.
const disabledOpacity = 0.5

// disabledFade is the fade alone, for a view around a field and what lies over it: the field in it takes disabledFill, so that nothing fades twice.
func disabledFade() *core.Style { return &disabledFadeStyle }

// disabledFill is a disabled field's plain fill and rim.
func disabledFill() *core.Style { return &disabledFillStyle }

// disabledField is a field's look while its Disabled holds: faded, in a plain fill and rim. A fill own, the app's style, sets stays, so a Transparent one keeps the field without its box.
func disabledField(own core.Style) *core.Style {
	if own.Background != 0 {
		return &disabledFieldNoBg
	}
	return &disabledFieldWithBg
}

// pickerField is the look of what opens a list or a calendar: a field as
// tall as an Input with text, an optional leading part, and a mark at its end, with
// own, the field's part of the picker's Style (pickerStyle), over it. Its
// rim takes the accent while open says so, and the danger color while the control it is in is invalid, and it takes a plain fill while that is disabled, faded by the view around it.
func pickerField(cx *core.Scope, own core.Style, leading, text core.Node, mark func() *core.SVG, open func() bool) core.Node {
	markIcon := glyph(mark, iconSize-2)
	markIcon.Style.Color = core.ColorTextMuted
	var children []core.Node
	if leading != nil {
		children = []core.Node{leading, text, markIcon}
	} else {
		children = []core.Node{text, markIcon}
	}
	baseStyle := core.Style{
		Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(fieldHeight(cx)),
		Padding: core.Edges{Left: 10, Right: 8}, CornerRadius: RadiusControl, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
		Background: core.ColorSurface,
		GroupStyle: &pickerFieldGroupStyle,
		Transition: quick,
	}
	return core.View{Style: mergeStyle(baseStyle, own),
		StyleFunc: func() core.Style {
			if open() {
				return pickerFieldOpenBorderStyle
			}
			return pickerFieldClosedBorderStyle
		},
		Children: children}
}

// pickerText is a field's words: value, else placeholder in the faint
// color, in the body's type unless own, the field's part of the picker's
// Style, sets another.
func pickerText(_ *core.Scope, own core.Style, value func() string, placeholder string, placeholderFunc func() string) core.Text {
	st := core.Style{
		FontSize:   TypeBody.FontSize,
		LineHeight: TypeBody.LineHeight,
		FlexGrow:   1,
		FlexShrink: core.Shrink(1),
	}
	if own.FontSize != 0 {
		st.FontSize = own.FontSize
	}
	if own.LineHeight != 0 {
		st.LineHeight = own.LineHeight
	}
	return core.Text{MaxLines: 1, Style: st,
		ContentFunc: func() string {
			if v := value(); v != "" {
				return v
			}
			return textValue(placeholder, placeholderFunc)
		},
		StyleFunc: func() core.Style {
			if value() != "" {
				return pickerTextColorStyle
			}
			return pickerPlaceholderColorStyle
		}}
}

// pickerSurface is a dropdown's panel, or a sheet's with what goes behind
// it. Unlike a menu opened from an icon button, it imposes no fixed floor so
// narrow or FitContent triggers can size their popup to their rows or PopupStyle.
func pickerSurface(cx *core.Scope, p base.Presentation) (func() core.Style, core.Style) {
	return popupSurface(cx, p == base.PresentSheet, core.Length{})
}

// listRowStyle is a dropdown's row: as a menu's, with the row the keys or
// the pointer are on lit by its Focus style and a chosen one by Selected.
func listRowStyle(p base.Presentation) core.Style {
	if p == base.PresentSheet {
		return listRowSheetStyle
	}
	return listRowPopupStyle
}

// listGroupStyle is a dropdown's section header.
func listGroupStyle() core.Style {
	return listGroupBaseStyle
}

// clearMark is what clears a field.
func clearMark(_ *core.Scope) core.Node {
	return core.Icon{SVGFunc: lucide.X, Style: core.Style{Width: core.Pt(iconSize - 2), Height: core.Pt(iconSize - 2), Color: core.ColorTextMuted}}
}

// clearStyle places a field's clear button over its end, before its mark.
var clearStyle = core.Style{Position: core.Absolute, Top: core.Pt(0), Bottom: core.Pt(0), Right: core.Pt(26), Width: core.Pt(20),
	AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}

// searchField is a list's search field: ui's Input.
func searchField(in core.Input) core.Node {
	in.Style = in.Style.Merge(core.Style{Margin: core.Edges{Bottom: 4}})
	return Input(in)
}

// emptyList is what a list shows while nothing matches.
func emptyList(_ *core.Scope, text string) core.Text {
	return core.Text{Content: text, Style: emptyListStyle}
}
