package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Input is the platform's text field with base.Input's fields, styled as a text box as tall as a default Button (28 pt, or 44 in the touch form of SetAdapt) with 13 pt text, or Multiline growing from three lines: its rim darker under the pointer and the accent while focused, and the danger color while Invalid holds, which an AriaInvalid style replaces. It fades while Disabled holds, which a Disabled style replaces. Its Style and then its StyleFunc merge over that look, so the focus and hover rims stay while neither sets BorderColor or Hover. Its Padding replaces ui's 10 points a side, and core.Zero takes it away.
type Input base.Input

var (
	inputHoverStyle = core.Style{BorderColor: Mix(ColorFieldBorder, core.ColorText, 0.25)}
	inputBaseStyle  = core.Style{
		PlaceholderColor: ColorFaint,
		SelectionColor:   core.ColorSelection,
		CaretColor:       core.ColorAccent,
		Color:            core.ColorText,
		Background:       ColorField,
		BorderWidth:      1,
		BorderColor:      ColorFieldBorder,
		CornerRadius:     RadiusControl,
		Hover:            &inputHoverStyle,
		AriaInvalid:      &invalidRimStyle,
		Disabled:         &disabledFieldWithBg,
	}
	inputFocusedBaseStyle = core.Style{
		PlaceholderColor: ColorFaint,
		SelectionColor:   core.ColorSelection,
		CaretColor:       core.ColorAccent,
		Color:            core.ColorText,
		Background:       ColorField,
		BorderWidth:      1,
		BorderColor:      core.ColorAccent,
		CornerRadius:     RadiusControl,
		AriaInvalid:      &invalidRimStyle,
		Disabled:         &disabledFieldWithBg,
	}
	inputMultilineMinHeight = core.Pt(ButtonHeight + 2*TypeBody.LineHeight)
)

// Render implements core.Node.
func (f Input) Render(cx *core.Scope) core.Node {
	in := base.Input(f)
	focused := core.NewSignal(cx, false)
	onFocus, onBlur := in.OnFocus, in.OnBlur
	in.OnFocus = func() {
		focused.Set(true)
		if onFocus != nil {
			onFocus()
		}
	}
	in.OnBlur = func() {
		focused.Set(false)
		if onBlur != nil {
			onBlur()
		}
	}
	shape := core.Style{Height: core.Pt(fieldHeight(cx)), Padding: core.Symmetric(0, 10), FontSize: 13}
	if in.Multiline {
		// A multiline field's three-line floor is in the look below, where the caller's height can drop it: a minimum would outgrow a smaller height.
		shape = core.Style{Padding: core.Symmetric(6, 10), TextAlignVertical: core.TextAlignVerticalTop, FontSize: 13}
	}
	// The caller's style goes over the look's colors as well as its shape: the core merges a dynamic style over a static one, so a static color would otherwise lose to the look's.
	static, own := in.Style, in.StyleFunc
	hasStatic := !static.IsZero()
	if hasStatic {
		in.Style = shape.Merge(static)
	} else {
		in.Style = shape
	}
	if !hasStatic && own == nil {
		multiline := in.Multiline
		in.StyleFunc = func() core.Style {
			s := inputBaseStyle
			if focused.Get() {
				s = inputFocusedBaseStyle
			}
			if multiline {
				s.MinHeight = inputMultilineMinHeight
			}
			return s
		}
	} else {
		multiline := in.Multiline
		in.StyleFunc = func() core.Style {
			mine := static
			if own != nil {
				mine = mergeStyle(mine, own())
			}
			s := inputBaseStyle
			if focused.Get() {
				s = inputFocusedBaseStyle
			}
			s.Disabled = disabledField(mine)
			s = mergeStyle(s, mine)
			if multiline && s.Height == (core.Length{}) && s.MinHeight == (core.Length{}) {
				s.MinHeight = inputMultilineMinHeight
			}
			return s
		}
	}
	return in
}
