package layout

import "slices"

// Equal reports whether s and o are the same style, an empty list the
// same as none. It compares field by field: reflect.DeepEqual, which the
// core's restyle used, took a tenth of the web page's time in a fast
// scroll of a table's cells. TestStyleEqualSeesEveryField keeps it to
// every field.
func (s *Style) Equal(o *Style) bool {
	if s == o {
		return true
	}
	if !(s.Display == o.Display && s.ItemIsTable == o.ItemIsTable && s.ItemIsReplaced == o.ItemIsReplaced &&
		s.ItemIsCompressibleReplaced == o.ItemIsCompressibleReplaced && s.BoxSizing == o.BoxSizing &&
		s.Direction == o.Direction && s.Overflow == o.Overflow && s.ScrollbarWidth == o.ScrollbarWidth &&
		s.Contain == o.Contain && s.Position == o.Position && s.Inset == o.Inset &&
		s.Size == o.Size && s.MinSize == o.MinSize && s.MaxSize == o.MaxSize && s.AspectRatio == o.AspectRatio &&
		s.Margin == o.Margin && s.Padding == o.Padding && s.Border == o.Border &&
		s.AlignItems == o.AlignItems && s.JustifyItems == o.JustifyItems && s.AlignSelf == o.AlignSelf &&
		s.JustifySelf == o.JustifySelf && s.AlignContent == o.AlignContent && s.JustifyContent == o.JustifyContent &&
		s.Gap == o.Gap && s.TextAlign == o.TextAlign && s.FlexDirection == o.FlexDirection &&
		s.FlexWrap == o.FlexWrap && s.FlexBasis == o.FlexBasis && s.FlexGrow == o.FlexGrow && s.FlexShrink == o.FlexShrink &&
		s.GridAutoFlow == o.GridAutoFlow && s.GridRow == o.GridRow && s.GridColumn == o.GridColumn &&
		s.GridTemplateAreas.Rows == o.GridTemplateAreas.Rows && s.GridTemplateAreas.Columns == o.GridTemplateAreas.Columns) {
		return false
	}
	if len(s.GridTemplateRows) != len(o.GridTemplateRows) ||
		len(s.GridTemplateColumns) != len(o.GridTemplateColumns) ||
		len(s.GridTemplateRowNames) != len(o.GridTemplateRowNames) ||
		len(s.GridTemplateColumnNames) != len(o.GridTemplateColumnNames) ||
		len(s.GridTemplateAreas.Areas) != len(o.GridTemplateAreas.Areas) ||
		len(s.GridAutoRows) != len(o.GridAutoRows) ||
		len(s.GridAutoColumns) != len(o.GridAutoColumns) {
		return false
	}
	if len(s.GridTemplateRows) > 0 && !slices.EqualFunc(s.GridTemplateRows, o.GridTemplateRows, GridTemplateComponent.equal) {
		return false
	}
	if len(s.GridTemplateColumns) > 0 && !slices.EqualFunc(s.GridTemplateColumns, o.GridTemplateColumns, GridTemplateComponent.equal) {
		return false
	}
	if len(s.GridTemplateRowNames) > 0 && !namesEqual(s.GridTemplateRowNames, o.GridTemplateRowNames) {
		return false
	}
	if len(s.GridTemplateColumnNames) > 0 && !namesEqual(s.GridTemplateColumnNames, o.GridTemplateColumnNames) {
		return false
	}
	if len(s.GridTemplateAreas.Areas) > 0 && !slices.Equal(s.GridTemplateAreas.Areas, o.GridTemplateAreas.Areas) {
		return false
	}
	if len(s.GridAutoRows) > 0 && !slices.Equal(s.GridAutoRows, o.GridAutoRows) {
		return false
	}
	if len(s.GridAutoColumns) > 0 && !slices.Equal(s.GridAutoColumns, o.GridAutoColumns) {
		return false
	}
	return true
}

func (c GridTemplateComponent) equal(o GridTemplateComponent) bool {
	if c.Track != o.Track || (c.Repeat == nil) != (o.Repeat == nil) {
		return false
	}
	if c.Repeat == nil || c.Repeat == o.Repeat {
		return true
	}
	r, q := c.Repeat, o.Repeat
	return r.Count == q.Count && slices.Equal(r.Tracks, q.Tracks) && namesEqual(r.LineNames, q.LineNames)
}

// namesEqual compares groups of line names.
func namesEqual(a, b [][]string) bool { return slices.EqualFunc(a, b, slices.Equal) }
