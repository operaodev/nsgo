package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

var (
	handleThumbActiveStyle = core.Style{Opacity: core.Alpha(0.9), Transform: core.Transform{ScaleY: 1}}
	handleThumbHoverStyle  = core.Style{Opacity: core.Alpha(0.4), Transform: core.Transform{ScaleY: 0.45}}
	handleThumbGroupStyle  = core.GroupStyle{
		Hover:  &handleThumbHoverStyle,
		Active: &handleThumbActiveStyle,
		Data:   []core.DataStyle{{Name: "dragging", Style: &handleThumbActiveStyle}, {Name: "pressed", Style: &handleThumbActiveStyle}},
	}
	handleThumbTouchStyle = core.Style{
		Height: core.Pt(44), Width: core.Pt(3), CornerRadius: 1.5, Opacity: core.Alpha(0.001),
		Transform:  core.Transform{ScaleY: 0.001},
		Transition: core.Transition{Duration: 150 * time.Millisecond, Easing: core.EaseOut},
		GroupStyle: &handleThumbGroupStyle,
	}
	handleThumbColorStyle = core.Style{Background: core.ColorTextMuted}
	handleLineStyle       = core.Style{Background: core.ColorBorder}
)

// HandleThumb is the thumb of a resize handle on touch screens (Touch), as gpui-component draws it: none at rest, so the hairlines stay quiet; a long solid pill while pressed or dragged. With a fine pointer or none, handles have none, the pointer's resize cursor showing where to drag.
func HandleThumb(cx *core.Scope) core.Style {
	if !Touch(cx) {
		return core.Style{}
	}
	return handleThumbTouchStyle
}

// HandleThumbColor is the thumb's color, for a ThumbStyleFunc: none where HandleThumb is none.
func HandleThumbColor(cx *core.Scope) func() core.Style {
	if !Touch(cx) {
		return nil
	}
	return func() core.Style { return handleThumbColorStyle }
}

// HandleLine is a handle's line, which stays as it is. It is a StyleFunc.
func HandleLine(*core.Scope) func() core.Style {
	return func() core.Style { return handleLineStyle }
}

// handleThumbStyled is HandleThumb with its muted fill on touch screens,
// without needing a ThumbStyleFunc closure.
func handleThumbStyled(cx *core.Scope) core.Style {
	if !Touch(cx) {
		return core.Style{}
	}
	s := handleThumbTouchStyle
	s.Background = core.ColorTextMuted
	return s
}

// ResizeHandle is base.ResizeHandle with ui's line.
type ResizeHandle base.ResizeHandle

// Render implements core.Node.
func (h ResizeHandle) Render(cx *core.Scope) core.Node {
	out := base.ResizeHandle(h)
	out.Style = mergeStyle(handleLineStyle, h.Style)
	out.ThumbStyle = mergeStyle(handleThumbStyled(cx), h.ThumbStyle)
	return out
}
