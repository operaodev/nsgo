package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Radio is one option of a RadioGroup, with Text or the app's Children
// beside its ring.
type Radio struct {
	// Ref and LabelledBy are the control view's, as a core.View's.
	Ref        *core.Ref
	LabelledBy []*core.Ref
	Invalid    func() bool
	Checked    func() bool
	Disabled   func() bool
	// OnChange receives true when the unchecked radio is pressed: check it
	// and uncheck the others.
	OnChange func(checked bool)
	Text     string
	TextFunc func() string
	// Children replace Text.
	Children []core.Node
	// Label is what assistive technology reads, Text when empty.
	Label     string
	LabelFunc func() string
	Hint      string
	HintFunc  func() string
	TestID    string
	Style     core.Style
	// OnFocusIn and OnFocusOut are base.Radio's.
	OnFocusIn, OnFocusOut func()
}

var (
	radioDotView = core.View{Style: core.Style{Width: core.Pt(iconSize * 3 / 8), Height: core.Pt(iconSize * 3 / 8), CornerRadius: RadiusFull,
		Display: core.DisplayNone, GroupStyle: &checkboxCheckGroup,
		Background: core.ColorAccentText,
	}}
	radioDotChildren = []core.Node{radioDotView}
	radioRingGroup   = core.GroupStyle{
		Name:        selectionGroup,
		Hover:       checkboxHover,
		Checked:     checkboxOn,
		AriaInvalid: &invalidRimStyle,
		Disabled:    &checkboxDisabledStyle,
	}
	radioRingStyle = core.Style{
		Width: core.Pt(iconSize), Height: core.Pt(iconSize), CornerRadius: RadiusFull, BorderWidth: 1, FlexShrink: core.NoShrink,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Transition: quick,
		BorderColor: ColorFieldBorder, Background: ColorField,
		GroupStyle: &radioRingGroup,
	}
)

// Render implements core.Node.
func (r Radio) Render(cx *core.Scope) core.Node {
	ring := core.View{
		Style:     radioRingStyle,
		StyleFunc: func() core.Style { return raisedShadowStyle(cx) },
		Children:  radioDotChildren,
	}
	label, labelFunc := textBinding(r.Label, r.LabelFunc, r.Text, r.TextFunc)
	lbl := selectionLabel(cx, r.Text, r.TextFunc, r.Children)
	children := make([]core.Node, 1, 1+len(lbl))
	children[0] = ring
	children = append(children, lbl...)
	return base.Radio{OnFocusIn: r.OnFocusIn, OnFocusOut: r.OnFocusOut, Ref: r.Ref, LabelledBy: r.LabelledBy, Invalid: r.Invalid, Checked: r.Checked, Disabled: r.Disabled, OnChange: r.OnChange,
		Style:    mergeStyle(selectionRowFocused, r.Style),
		Children: children, Label: label, LabelFunc: labelFunc, Hint: r.Hint, HintFunc: r.HintFunc, TestID: r.TestID}
}

// RadioGroup holds the Radios of one choice, stacked or in a row.
type RadioGroup struct {
	Horizontal bool
	Children   []core.Node
	// Label names the choice for assistive technology.
	Label     string
	LabelFunc func() string
	TestID    string
	Style     core.Style
}

// Render implements core.Node.
func (g RadioGroup) Render(*core.Scope) core.Node {
	s := core.Style{Gap: 4}
	if g.Horizontal {
		s = core.Style{Direction: core.Row, Wrap: core.Wrap, ColumnGap: 16, RowGap: 4}
	}
	return base.RadioGroup{Style: mergeStyle(s, g.Style), Children: g.Children, Label: g.Label, LabelFunc: g.LabelFunc, TestID: g.TestID}
}
