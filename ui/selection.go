package ui

import "github.com/nsgo-dev/nsgo/core"

// The selection controls style base's parts by the states the control
// reports: its indicator through PartStates, its marks and label through
// a GroupStyle under the control's group.
const selectionGroup = "selection"

var (
	selectionRowDisabledStyle = core.Style{Cursor: core.CursorDefault}
	selectionLabelDisabled    = core.Style{Color: ColorFaint}
	selectionLabelGroup       = core.GroupStyle{Name: selectionGroup, Disabled: &selectionLabelDisabled}
	selectionLabelStyle       = core.Style{
		FontSize:   TypeBody.FontSize,
		LineHeight: TypeBody.LineHeight,
		FlexShrink: core.Shrink(1),
		Color:      core.ColorText,
		GroupStyle: &selectionLabelGroup,
	}
	selectionRowFocused = core.Style{
		Direction:    core.Row,
		AlignItems:   core.AlignCenter,
		Gap:          8,
		MinHeight:    core.Pt(24),
		CornerRadius: RadiusSmall,
		Group:        selectionGroup,
		Disabled:     &selectionRowDisabledStyle,
		FocusVisible: FocusRing(2),
	}
)

// selectionRow is a selection control's row: its part, then its label,
// all of it pressable.
var selectionRow = core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinHeight: core.Pt(24),
	CornerRadius: RadiusSmall, Group: selectionGroup, Disabled: &selectionRowDisabledStyle}

// selectionLabel is a selection control's label: the app's children, or
// its text, faint while the control is disabled.
func selectionLabel(_ *core.Scope, content string, contentFunc func() string, children []core.Node) []core.Node {
	if children != nil {
		return children
	}
	if content == "" && contentFunc == nil {
		return nil
	}
	if contentFunc != nil {
		content = ""
	}
	return []core.Node{core.Text{Content: content, ContentFunc: contentFunc, Style: selectionLabelStyle}}
}
