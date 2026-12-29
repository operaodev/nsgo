package linux

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

const (
	x11AtomNameKDEBlurBehindRegion = "_KDE_NET_WM_BLUR_BEHIND_REGION"
	extBackgroundEffectCapBlur     = uint32(1)
)

// drawsPopupMaterial reports whether s asks for a system material behind a
// view in a popup shown past its window: a backdrop blur with a material other
// than BackdropUltraThin and no glass effect, matching macOS and Windows.
func drawsPopupMaterial(s *driver.ViewStyle) bool {
	if s == nil || s.Effects == nil || s.Glass != driver.GlassNone || s.Material == driver.BackdropUltraThin {
		return false
	}
	_, _, blur, _ := driver.SplitFilters(s.Effects.BackdropFilters)
	return blur > 0
}

// popupBlurBox is where a material view shows inside a popup's painter, in
// logical points, with its fitted corner radii.
type popupBlurBox struct {
	Left, Top, Width, Height float64
	Radii                    driver.Corners
}

// popupBlurRect is an integer rectangle in a popup surface's blur region:
// surface-local logical coordinates on Wayland, or physical X11 window pixels
// on X11.
type popupBlurRect struct {
	X, Y, Width, Height int32
}

// placePopupBlurBox maps a view of size with corner radii through world into
// its popup painter's logical points, scaling corner radii by world's 2D
// stretch and fitting them to the mapped bounds.
func placePopupBlurBox(world driver.Matrix3D, size driver.Size, radii driver.Corners) popupBlurBox {
	w, h := float64(size.Width), float64(size.Height)
	if w <= 0 || h <= 0 {
		return popupBlurBox{}
	}
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		x, y := world.Apply(c[0], c[1])
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return popupBlurBox{}
		}
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	bw, bh := x1-x0, y1-y0
	if bw <= 0 || bh <= 0 {
		return popupBlurBox{}
	}
	k := driver.Points(matrix2DStretch(world))
	scaled := driver.Corners{
		TopLeft:     max(radii.TopLeft*k, 0),
		TopRight:    max(radii.TopRight*k, 0),
		BottomRight: max(radii.BottomRight*k, 0),
		BottomLeft:  max(radii.BottomLeft*k, 0),
	}.Fit(driver.Size{Width: driver.Points(bw), Height: driver.Points(bh)})
	return popupBlurBox{
		Left:   x0,
		Top:    y0,
		Width:  bw,
		Height: bh,
		Radii:  scaled,
	}
}

func matrix2DStretch(m driver.Matrix3D) float64 {
	ox, oy := m.Apply(0, 0)
	xx, xy := m.Apply(1, 0)
	yx, yy := m.Apply(0, 1)
	sx := math.Hypot(xx-ox, xy-oy)
	sy := math.Hypot(yx-ox, yy-oy)
	if math.IsNaN(sx) || math.IsNaN(sy) || math.IsInf(sx, 0) || math.IsInf(sy, 0) {
		return 1
	}
	return (sx + sy) * 0.5
}

// clipPopupBlurBox intersects box with [clipLeft, clipLeft+clipWidth) by
// [clipTop, clipTop+clipHeight), clearing corner radii along any clipped edge.
func clipPopupBlurBox(box popupBlurBox, clipLeft, clipTop, clipWidth, clipHeight float64) popupBlurBox {
	if box.Width <= 0 || box.Height <= 0 || clipWidth <= 0 || clipHeight <= 0 {
		return popupBlurBox{}
	}
	x0 := max(box.Left, clipLeft)
	y0 := max(box.Top, clipTop)
	x1 := min(box.Left+box.Width, clipLeft+clipWidth)
	y1 := min(box.Top+box.Height, clipTop+clipHeight)
	w, h := x1-x0, y1-y0
	if w <= 0 || h <= 0 {
		return popupBlurBox{}
	}
	r := box.Radii
	const eps = 0.5
	if x0 > box.Left+eps {
		r.TopLeft, r.BottomLeft = 0, 0
	}
	if y0 > box.Top+eps {
		r.TopLeft, r.TopRight = 0, 0
	}
	if x1 < box.Left+box.Width-eps {
		r.TopRight, r.BottomRight = 0, 0
	}
	if y1 < box.Top+box.Height-eps {
		r.BottomLeft, r.BottomRight = 0, 0
	}
	r = r.Fit(driver.Size{Width: driver.Points(w), Height: driver.Points(h)})
	return popupBlurBox{Left: x0, Top: y0, Width: w, Height: h, Radii: r}
}

// popupBlurRects converts boxes (in painter logical points) into integer
// surface rectangles offset by (offsetX, offsetY) and multiplied by scale (1 on
// Wayland, the surface's integer scale factor on X11). Rounded boxes decompose
// into merged horizontal bands so corners do not frost square ears past the
// view's border radius.
func popupBlurRects(boxes []popupBlurBox, offsetX, offsetY, scale float64) []popupBlurRect {
	if len(boxes) == 0 || scale <= 0 {
		return nil
	}
	var out []popupBlurRect
	appendBand := func(r popupBlurRect) {
		if r.Width <= 0 || r.Height <= 0 {
			return
		}
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.X == r.X && last.Width == r.Width && last.Y+last.Height == r.Y {
				last.Height += r.Height
				return
			}
		}
		out = append(out, r)
	}

	for _, b := range boxes {
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		x0 := int32(math.Round((offsetX + b.Left) * scale))
		y0 := int32(math.Round((offsetY + b.Top) * scale))
		x1 := int32(math.Round((offsetX + b.Left + b.Width) * scale))
		y1 := int32(math.Round((offsetY + b.Top + b.Height) * scale))
		w, h := x1-x0, y1-y0
		if w <= 0 || h <= 0 {
			continue
		}
		corners := driver.Corners{
			TopLeft:     b.Radii.TopLeft * driver.Points(scale),
			TopRight:    b.Radii.TopRight * driver.Points(scale),
			BottomRight: b.Radii.BottomRight * driver.Points(scale),
			BottomLeft:  b.Radii.BottomLeft * driver.Points(scale),
		}.Fit(driver.Size{Width: driver.Points(w), Height: driver.Points(h)})
		tl := float64(corners.TopLeft)
		tr := float64(corners.TopRight)
		br := float64(corners.BottomRight)
		bl := float64(corners.BottomLeft)
		if max(tl, tr, br, bl) <= 1 {
			appendBand(popupBlurRect{X: x0, Y: y0, Width: w, Height: h})
			continue
		}
		topRows := min(int32(math.Ceil(max(tl, tr))), h)
		botRows := min(int32(math.Ceil(max(bl, br))), h-topRows)
		for dy := range topRows {
			yc := float64(dy) + 0.5
			left, right := x0, x1
			if tl > 0 && yc < tl {
				d := tl - yc
				left += int32(math.Round(tl - math.Sqrt(max(0, tl*tl-d*d))))
			}
			if tr > 0 && yc < tr {
				d := tr - yc
				right -= int32(math.Round(tr - math.Sqrt(max(0, tr*tr-d*d))))
			}
			if right > left {
				appendBand(popupBlurRect{X: left, Y: y0 + dy, Width: right - left, Height: 1})
			}
		}
		if midH := h - topRows - botRows; midH > 0 {
			appendBand(popupBlurRect{X: x0, Y: y0 + topRows, Width: w, Height: midH})
		}
		for i := range botRows {
			dy := h - botRows + i
			yb := float64(h-1-dy) + 0.5
			left, right := x0, x1
			if bl > 0 && yb < bl {
				d := bl - yb
				left += int32(math.Round(bl - math.Sqrt(max(0, bl*bl-d*d))))
			}
			if br > 0 && yb < br {
				d := br - yb
				right -= int32(math.Round(br - math.Sqrt(max(0, br*br-d*d))))
			}
			if right > left {
				appendBand(popupBlurRect{X: left, Y: y0 + dy, Width: right - left, Height: 1})
			}
		}
	}
	return out
}

// x11BlurBehindCardinals packs rects as [x, y, width, height, ...] C unsigned
// longs for XChangeProperty format-32 CARDINAL writes.
func x11BlurBehindCardinals(rects []popupBlurRect) []uintptr {
	if len(rects) == 0 {
		return nil
	}
	out := make([]uintptr, 0, len(rects)*4)
	for _, r := range rects {
		out = append(out,
			uintptr(uint32(r.X)),
			uintptr(uint32(r.Y)),
			uintptr(uint32(r.Width)),
			uintptr(uint32(r.Height)),
		)
	}
	return out
}

// popupBlurWidgetCSS builds the GTK 4.24+ CSS rule for a helper blur widget
// inside NsgoPopupPainter so GTK's own ext_background_effect_manager_v1
// integration forwards the material view's rounded blur box to the compositor.
func popupBlurWidgetCSS(radii driver.Corners) string {
	return fmt.Sprintf(
		".nsgo-popup-blur { background: none; backdrop-filter: blur(24px); border-radius: %dpx %dpx %dpx %dpx; }\n",
		int(math.Round(float64(radii.TopLeft))),
		int(math.Round(float64(radii.TopRight))),
		int(math.Round(float64(radii.BottomRight))),
		int(math.Round(float64(radii.BottomLeft))),
	)
}
