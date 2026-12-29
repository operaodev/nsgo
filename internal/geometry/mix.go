package geometry

import (
	"math"

	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

// ColorSpace is where a gradient's colors mix between stops.
type ColorSpace uint8

const (
	// ColorSpaceOklab, the zero value, mixes perceptually, without the
	// grey middle sRGB gives complementary colors; Tailwind's gradients
	// mix in it.
	ColorSpaceOklab ColorSpace = iota
	// ColorSpaceSRGB mixes the channels, as CSS's gradients of plain
	// colors do.
	ColorSpaceSRGB
	ColorSpaceLinearSRGB
	// ColorSpaceOklch mixes lightness, chroma and hue, the hue the
	// shorter way round.
	ColorSpaceOklch
)

// BlendChannels mixes colors channel by channel, unpremultiplied, as
// platforms blend gradient stops.
const BlendChannels ColorSpace = 255

// MixColors returns the color t of the way from a to b, mixed in space
// with premultiplied alpha, as CSS's gradients and color-mix() mix.
// When either operand is a deferred color, the mix is deferred until resolution.
func MixColors(a, b Color, t float32, space ColorSpace) Color {
	if a.IsDeferred() || b.IsDeferred() {
		return makeDeferredColor(deferredColor{
			kind:        deferredMix,
			a:           a,
			b:           b,
			t:           canonicalFloat32(t),
			scale:       1,
			space:       space,
			usesPalette: ColorUsesPalette(a) || ColorUsesPalette(b),
			usesCurrent: ColorUsesCurrent(a) || ColorUsesCurrent(b),
		})
	}
	au, bu := uint32(a), uint32(b)
	f := float64(t)
	finite := f-f == 0
	if space == BlendChannels {
		if finite {
			if f == 0 || au == bu {
				return Color(au)
			}
			if f == 1 {
				return Color(bu)
			}
		}
		ar, ag, ab, aa := a.Components()
		br, bg, bb, ba := b.Components()
		return PackColor([4]float64{
			ar + float64((br-ar)*f),
			ag + float64((bg-ag)*f),
			ab + float64((bb-ab)*f),
			aa + float64((ba-aa)*f),
		})
	}
	aa8, ba8 := uint8(au), uint8(bu)
	aa, ba := float64(aa8)/255, float64(ba8)/255
	alpha := aa + float64((ba-aa)*f)
	if alpha <= 0 {
		return 0
	}
	if finite {
		if f == 0 {
			return Color(au)
		}
		if f == 1 {
			return Color(bu)
		}
		if aa8 == 0 {
			return Color(bu&^0xff | packChannel(alpha))
		}
		if ba8 == 0 || au>>8 == bu>>8 {
			return Color(au&^0xff | packChannel(alpha))
		}
	}
	opaque := finite && aa8 == 0xff && ba8 == 0xff
	if space == ColorSpaceSRGB && opaque {
		ar, ag, ab := float64(uint8(au>>24))/255, float64(uint8(au>>16))/255, float64(uint8(au>>8))/255
		br, bg, bb := float64(uint8(bu>>24))/255, float64(uint8(bu>>16))/255, float64(uint8(bu>>8))/255
		return PackColor([4]float64{
			ar + float64((br-ar)*f),
			ag + float64((bg-ag)*f),
			ab + float64((bb-ab)*f),
			1,
		})
	}
	x := toSpaceByte(uint8(au>>24), uint8(au>>16), uint8(au>>8), space)
	y := toSpaceByte(uint8(bu>>24), uint8(bu>>16), uint8(bu>>8), space)
	// A transparent end takes the other's color, so no grey creeps in.
	if aa8 == 0 {
		x = y
	}
	if ba8 == 0 {
		y = x
	}
	var m [3]float64
	if opaque {
		for i := range m {
			m[i] = x[i] + float64((y[i]-x[i])*f)
		}
	} else {
		for i := range m {
			xa := float64(x[i] * aa)
			m[i] = (xa + float64((float64(y[i]*ba)-xa)*f)) / alpha
		}
	}
	if space == ColorSpaceOklch {
		// Hues take the shorter way, without premultiplying.
		hx, hy := x[2], y[2]
		if d := hy - hx; d > 180 {
			hx += 360
		} else if d < -180 {
			hy += 360
		}
		m[2] = math.Mod(hx+float64((hy-hx)*f)+360, 360)
		if x[1] < 1e-4 {
			m[2] = y[2]
		} else if y[1] < 1e-4 {
			m[2] = x[2]
		}
	}
	r, g, bl := fromSpace(m, space)
	return PackColor([4]float64{r, g, bl, alpha})
}

// ColorMixer precomputes a pair of colors in a target ColorSpace so repeated
// Mix(t) samples (such as gradient bisection) avoid re-converting the endpoints.
// Mix produces bit-identical output to MixColors(a, b, t, space).
type ColorMixer struct {
	a, b     Color
	au, bu   uint32
	aa, da   float64
	x, d     [3]float64
	hx, hd   float64
	hueConst float64
	fixedRGB uint32
	space    ColorSpace
	mode     uint8
	constHue bool
}

const (
	mixModeGeneral uint8 = iota
	mixModeDeferred
	mixModeBlendChannels
	mixModeFixedRGB
	mixModeOpaque
)

// NewColorMixer precomputes the endpoint representation of a and b in space.
func NewColorMixer(a, b Color, space ColorSpace) ColorMixer {
	if a.IsDeferred() || b.IsDeferred() {
		return ColorMixer{a: a, b: b, space: space, mode: mixModeDeferred}
	}
	au, bu := uint32(a), uint32(b)
	if space == BlendChannels {
		ar, ag, ab, aa := a.Components()
		br, bg, bb, ba := b.Components()
		return ColorMixer{
			a: a, b: b, au: au, bu: bu,
			aa: aa, da: ba - aa,
			x:     [3]float64{ar, ag, ab},
			d:     [3]float64{br - ar, bg - ag, bb - ab},
			space: space,
			mode:  mixModeBlendChannels,
		}
	}
	aa8, ba8 := uint8(au), uint8(bu)
	aa, ba := float64(aa8)/255, float64(ba8)/255
	m := ColorMixer{
		a: a, b: b, au: au, bu: bu,
		aa: aa, da: ba - aa,
		space: space,
	}
	if aa8 == 0 || ba8 == 0 || au>>8 == bu>>8 {
		if aa8 == 0 {
			m.fixedRGB = bu &^ 0xff
		} else {
			m.fixedRGB = au &^ 0xff
		}
		m.mode = mixModeFixedRGB
		return m
	}
	x := toSpaceByte(uint8(au>>24), uint8(au>>16), uint8(au>>8), space)
	y := toSpaceByte(uint8(bu>>24), uint8(bu>>16), uint8(bu>>8), space)
	if aa8 == 0xff && ba8 == 0xff {
		m.mode = mixModeOpaque
		m.x = x
		m.d = [3]float64{y[0] - x[0], y[1] - x[1], y[2] - x[2]}
	} else {
		m.mode = mixModeGeneral
		for i := range 3 {
			xa := float64(x[i] * aa)
			m.x[i] = xa
			m.d[i] = float64(y[i]*ba) - xa
		}
	}
	if space == ColorSpaceOklch {
		if x[1] < 1e-4 {
			m.hueConst = y[2]
			m.constHue = true
		} else if y[1] < 1e-4 {
			m.hueConst = x[2]
			m.constHue = true
		} else {
			hx, hy := x[2], y[2]
			if d := hy - hx; d > 180 {
				hx += 360
			} else if d < -180 {
				hy += 360
			}
			m.hx = hx
			m.hd = hy - hx
		}
	}
	return m
}

// Mix returns the color t of the way from a to b in m's ColorSpace,
// bit-identical to MixColors(a, b, t, space).
func (m *ColorMixer) Mix(t float32) Color {
	if m.mode == mixModeDeferred {
		return MixColors(m.a, m.b, t, m.space)
	}
	f := float64(t)
	if f-f != 0 {
		return MixColors(m.a, m.b, t, m.space)
	}
	if m.mode == mixModeBlendChannels {
		if f == 0 || m.au == m.bu {
			return Color(m.au)
		}
		if f == 1 {
			return Color(m.bu)
		}
		return PackColor([4]float64{
			m.x[0] + float64(m.d[0]*f),
			m.x[1] + float64(m.d[1]*f),
			m.x[2] + float64(m.d[2]*f),
			m.aa + float64(m.da*f),
		})
	}
	alpha := m.aa + float64(m.da*f)
	if alpha <= 0 {
		return 0
	}
	if f == 0 {
		return Color(m.au)
	}
	if f == 1 {
		return Color(m.bu)
	}
	if m.mode == mixModeFixedRGB {
		return Color(m.fixedRGB | packChannel(alpha))
	}
	var c [3]float64
	if m.space == ColorSpaceOklch {
		if m.mode == mixModeOpaque {
			c[0] = m.x[0] + float64(m.d[0]*f)
			c[1] = m.x[1] + float64(m.d[1]*f)
		} else {
			c[0] = (m.x[0] + float64(m.d[0]*f)) / alpha
			c[1] = (m.x[1] + float64(m.d[1]*f)) / alpha
		}
		if m.constHue {
			c[2] = m.hueConst
		} else {
			c[2] = math.Mod(m.hx+float64(m.hd*f)+360, 360)
		}
	} else if m.mode == mixModeOpaque {
		if m.space == ColorSpaceSRGB {
			return PackColor([4]float64{
				m.x[0] + float64(m.d[0]*f),
				m.x[1] + float64(m.d[1]*f),
				m.x[2] + float64(m.d[2]*f),
				1,
			})
		}
		c[0] = m.x[0] + float64(m.d[0]*f)
		c[1] = m.x[1] + float64(m.d[1]*f)
		c[2] = m.x[2] + float64(m.d[2]*f)
	} else {
		c[0] = (m.x[0] + float64(m.d[0]*f)) / alpha
		c[1] = (m.x[1] + float64(m.d[1]*f)) / alpha
		c[2] = (m.x[2] + float64(m.d[2]*f)) / alpha
	}
	r, g, bl := fromSpace(c, m.space)
	return PackColor([4]float64{r, g, bl, alpha})
}

func packChannel(v float64) uint32 {
	return uint32(float64(min(max(v, 0), 1)*255) + 0.5)
}

// toSpaceByte converts 8-bit sRGB channels to space's coordinates using the
// precomputed 8-bit linearization table.
func toSpaceByte(r, g, b uint8, space ColorSpace) [3]float64 {
	switch space {
	case ColorSpaceSRGB:
		return [3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}
	case ColorSpaceLinearSRGB:
		return [3]float64{colorspace.LinearizeByte(r), colorspace.LinearizeByte(g), colorspace.LinearizeByte(b)}
	}
	lab := colorspace.OKLabFromLinear(colorspace.LinearizeByte(r), colorspace.LinearizeByte(g), colorspace.LinearizeByte(b))
	if space == ColorSpaceOklch {
		lch := lab.LCh()
		return [3]float64{lch.L, lch.C, lch.H}
	}
	return [3]float64{lab.L, lab.A, lab.B}
}

// fromSpace converts space's coordinates to sRGB channels, unclamped.
func fromSpace(c [3]float64, space ColorSpace) (r, g, b float64) {
	switch space {
	case ColorSpaceSRGB:
		return c[0], c[1], c[2]
	case ColorSpaceLinearSRGB:
		return colorspace.Delinearize(c[0]), colorspace.Delinearize(c[1]), colorspace.Delinearize(c[2])
	}
	lab := colorspace.Lab{L: c[0], A: c[1], B: c[2]}
	if space == ColorSpaceOklch {
		lab = colorspace.LCh{L: c[0], C: c[1], H: c[2]}.Lab()
	}
	rgb := lab.RGB()
	return rgb[0], rgb[1], rgb[2]
}
