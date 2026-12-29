package vt

import (
	"slices"
	"unsafe"
)

// Values of the images of a render state (GhosttyRenderStateImageData), and the kind of a placement that is a run of placeholder cells (GhosttyRenderStateKittyPlacementKind).
const (
	rsImageID          = 2
	rsImageZ           = 5
	rsImageCol         = 6
	rsImageRow         = 7
	rsImageCols        = 8
	rsImageRows        = 9
	rsImageXOffset     = 10
	rsImageYOffset     = 11
	rsImageWidth       = 12
	rsImageHeight      = 13
	rsImageSourceX     = 14
	rsImageSourceY     = 15
	rsImageSourceW     = 16
	rsImageSourceH     = 17
	rsImagePlacementID = 18
	rsImageKind        = 19

	kindVirtual = 0
)

// Placements returns the placements of the screen that shows, as Terminal.Placements does, with those relative to a virtual placement, directly or through others, where its placeholder cells are: at the leftmost column and the topmost row of those in the viewport, as Kitty places them. With none in the viewport they do not show. The terminal must be as the last update of r found it.
func (r *RenderState) Placements(t *Terminal) []Placement {
	var out []Placement
	virtual, unplaced := false, false
	t.Placements(func(p Placement) {
		out = append(out, p)
		virtual = virtual || p.Virtual
		unplaced = unplaced || !p.Virtual && !p.Visible
	})
	if !virtual || !unplaced {
		return out
	}
	// The render state tells where a placement is but not the cells the program asked for, and gives one without an ID of its own the ID 0, so its images are matched to the placements by all that both tell. First come those whose place is known, which leaves the ones relative to a virtual placement, and those with an ID, which one without could be taken for.
	images := r.images()
	taken := make([]bool, len(out))
	for _, placed := range []bool{true, false} {
		for _, named := range []bool{true, false} {
			images = slices.DeleteFunc(images, func(image Placement) bool {
				if named != (image.ID != 0) {
					return false
				}
				for i := range out {
					p := &out[i]
					if taken[i] || p.Virtual || p.Visible != placed || named && p.ID != image.ID ||
						placed && (p.Col != image.Col || p.Row != image.Row) || !t.shows(p, &image) {
						continue
					}
					taken[i] = true
					p.Col, p.Row, p.Visible = image.Col, image.Row, true
					return true
				}
				return false
			})
		}
	}
	return out
}

// shows reports whether an image of a render state may be that of a placement, wherever they are.
func (t *Terminal) shows(p, image *Placement) bool {
	return image.ImageID == p.ImageID && image.Z == p.Z &&
		image.XOffset == min(p.XOffset, t.cellWidth-1) && image.YOffset == min(p.YOffset, t.cellHeight-1) &&
		image.Width == p.Width && image.Height == p.Height && image.Cols == p.Cols && image.Rows == p.Rows &&
		image.SrcX == p.SrcX && image.SrcY == p.SrcY && image.SrcW == p.SrcW && image.SrcH == p.SrcH
}

// images returns what the last update found of the placements that are no run of placeholder cells, their ID 0 where the program gave none.
func (r *RenderState) images() []Placement {
	var it uintptr
	if !ok(call(fnImageIteratorNew, 0, uintptr(unsafe.Pointer(&it)))) || it == 0 {
		return nil
	}
	defer call(fnImageIteratorFree, it)
	if !r.get(rsDataImageIterator, unsafe.Pointer(&it)) {
		return nil
	}
	get := func(data int) uint32 {
		var v uint32
		call(fnImageGet, it, uintptr(data), uintptr(unsafe.Pointer(&v)))
		return v
	}
	var out []Placement
	for cbool(call(fnImageIteratorNext, it)) {
		if get(rsImageKind) == kindVirtual {
			continue
		}
		out = append(out, Placement{
			ImageID: get(rsImageID), ID: get(rsImagePlacementID), Z: int32(get(rsImageZ)),
			Col: int(int32(get(rsImageCol))), Row: int(int32(get(rsImageRow))),
			XOffset: int(get(rsImageXOffset)), YOffset: int(get(rsImageYOffset)),
			Width: int(get(rsImageWidth)), Height: int(get(rsImageHeight)),
			Cols: int(get(rsImageCols)), Rows: int(get(rsImageRows)),
			SrcX: int(get(rsImageSourceX)), SrcY: int(get(rsImageSourceY)),
			SrcW: int(get(rsImageSourceW)), SrcH: int(get(rsImageSourceH)),
		})
	}
	return out
}
