package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// Link is text in the accent that goes somewhere when pressed, underlined
// under the pointer: base.Link's opening, by the system or by OnOpen. As
// the pointer rests on it, its hint (LinkHint) shows where it goes, under
// its Title, if any.
type Link struct {
	Text      string
	TextFunc  func() string
	Href      string
	Title     string
	TitleFunc func() string
	OpenWith  base.LinkOpenWith
	// LinkSchemes are additional URL schemes LinkOpenSystem opens beyond
	// http, https, mailto, tel, and the app's url_schemes.
	LinkSchemes []string
	// Current marks the link as the current page (core.AccessibilityCurrentPage) while it returns true.
	Current  func() bool
	Disabled func() bool
	// OnOpen hears it open its Href, before OnPress.
	OnOpen func(href string)
	// OnPress hears the press, with the modifier keys held.
	OnPress func(core.PressEvent)
	// OnFocusIn and OnFocusOut are base.Link's.
	OnFocusIn, OnFocusOut func()
	// Label is what assistive technology reads, Text when empty.
	Label     string
	LabelFunc func() string
	TestID    string
	// Style styles the link, including its text color; unset Color takes the accent.
	Style core.Style
}

var (
	linkHoverStyle = core.Style{TextDecoration: core.TextDecorationUnderline}
	linkGroupStyle = core.GroupStyle{Name: "link", Hover: &linkHoverStyle}
	linkTextStyle  = core.Style{
		FontSize:   TypeBody.FontSize,
		LineHeight: TypeBody.LineHeight,
		GroupStyle: &linkGroupStyle,
	}
	linkBaseStyle = core.Style{Group: "link", AlignSelf: core.AlignStart, CornerRadius: RadiusSmall, Color: core.ColorAccent, FocusVisible: FocusRing(2), Disabled: Dimmed()}
)

// Render implements core.Node.
func (l Link) Render(cx *core.Scope) core.Node {
	label, labelFunc := textBinding(l.Label, l.LabelFunc, l.Text, l.TextFunc)
	txt, txtFunc := textPair(l.Text, l.TextFunc)
	return base.Link{Href: l.Href, Title: l.Title, TitleFunc: l.TitleFunc, LinkHint: linkHint, OpenWith: l.OpenWith, LinkSchemes: l.LinkSchemes, Current: l.Current, Disabled: l.Disabled, OnOpen: l.OnOpen, OnPress: l.OnPress, OnFocusIn: l.OnFocusIn, OnFocusOut: l.OnFocusOut, Label: label, LabelFunc: labelFunc, TestID: l.TestID,
		Style:    mergeStyle(linkBaseStyle, l.Style),
		Children: []core.Node{core.Text{Content: txt, ContentFunc: txtFunc, Style: linkTextStyle}}}
}
