package canvastest

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// The programs the shading sample draws with, which a backend's test
// compiles (shader.CompileFragment) and passes to Shading.
const (
	// SDFShader thresholds a signed distance field's red channel, read
	// smoothly from image0, at 0.5 less Outline, with an edge a pixel wide
	// whatever the scale: a glyph of SDF text in Color.
	SDFShader = `package main

var Color vec4
var Outline float

func dist(p vec2) float {
	q := p - 0.5
	i := floor(q)
	f := q - i
	a := image0At(i + vec2(0.5, 0.5)).r
	b := image0At(i + vec2(1.5, 0.5)).r
	c := image0At(i + vec2(0.5, 1.5)).r
	d := image0At(i + vec2(1.5, 1.5)).r
	return mix(mix(a, b, f.x), mix(c, d, f.x), f.y)
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := dist(dst.xy)
	w := max(fwidth(d), 0.001)
	k := smoothstep(0.5-Outline-w, 0.5-Outline+w, d)
	return vec4(Color.rgb*Color.a, Color.a) * k
}
`
	// SolidShader fills with Color.
	SolidShader = `package main

var Color vec4

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(Color.rgb*Color.a, Color.a)
}
`
	// UVShader goes from blue at the rectangle's left to red at its right.
	UVShader = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	u := pos.x / rectSize().x
	return vec4(u, 0, 1-u, 1)
}
`
)

// SparseShader draws green with SparseImages, red if the empty slot has
// a size, blue if it has color or alpha, and black if either image is lost.
const SparseShader = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	size := image1Size()
	if size.x != 0 || size.y != 0 {
		return vec4(1, 0, 0, 1)
	}
	blank := image1At(vec2(0.5, 0.5))
	if dot(blank, blank) != 0 {
		return vec4(0, 0, 1, 1)
	}
	frame := image0At(vec2(0.5, 0.5))
	aux := image2At(vec2(1.5, 0.5))
	return vec4(0, frame.a * aux.g, 0, 1)
}
`

// SparseImages leaves image1 unbound between two different pixel buffers.
func SparseImages() []driver.ImageSource {
	return []driver.ImageSource{{Pixels: Checkerboard(1, 1)}, {}, {Pixels: Checkerboard(2, 1)}}
}

// SDFDisc is a 32 by 32 signed distance field of a disc 10 texels in
// radius at its center, in its red channel: 0.5 on the edge, a texel
// adding 1/16 inside.
func SDFDisc() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			d := 10 - math.Hypot(float64(x)+0.5-16, float64(y)+0.5-16)
			v := uint8(math.Round(255 * min(max(0.5+d/16, 0), 1)))
			img.SetRGBA(x, y, color.RGBA{R: v, A: 255})
		}
	}
	return img
}

// ShadingPaints makes the shading sample's paints: SDFShader's in a
// straight color with an outline, SolidShader's in a straight color, and
// UVShader's.
type ShadingPaints struct {
	SDF   func(color [4]float64, outline float64) driver.ShaderPaint
	Solid func(color [4]float64) driver.ShaderPaint
	UV    func() driver.ShaderPaint
}

// Shading draws through programs compiled from SDFShader, SolidShader and
// UVShader (DrawShading).
func Shading(text driver.TextEngine, sdf, solid, uv *driver.ShaderProgram) *Sample {
	paint := func(p *driver.ShaderProgram, lanes ...float64) driver.ShaderPaint {
		return driver.NewShaderPaint(&driver.Shader{Program: p, Lanes: lanes})
	}
	d := driver.NewDrawing(text)
	DrawShading(d, ShadingPaints{
		SDF: func(c [4]float64, outline float64) driver.ShaderPaint {
			return paint(sdf, c[0], c[1], c[2], c[3], outline)
		},
		Solid: func(c [4]float64) driver.ShaderPaint { return paint(solid, c[0], c[1], c[2], c[3]) },
		UV:    func() driver.ShaderPaint { return paint(uv) },
	})
	return &Sample{Name: "shading", Width: ShadingWidth, Height: ShadingHeight, Drawing: d, Probes: ShadingProbes()}
}

// The shading sample's size in points.
const ShadingWidth, ShadingHeight = 300, 200

// DrawShading draws an SDF disc from an atlas at 1x, 4x and turned, again
// with other uniforms, and rectangles shaded among other ops, under a
// clip, an alpha, an operator and transforms, which ShadingProbes check.
func DrawShading(d *driver.Drawing, p ShadingPaints) {
	disc := driver.ImageSource{Pixels: SDFDisc(), Size: driver.Size{Width: 32, Height: 32}}
	tile := driver.Bounds{Size: driver.Size{Width: 32, Height: 32}}
	d.SetShader(p.SDF([4]float64{1, 0, 0, 1}, 0))
	d.DrawAtlas(disc, []driver.AtlasSprite{{Rect: tile, Transform: driver.AtlasTransform{A: 1, D: 1, TX: 10, TY: 10}}})
	d.DrawAtlas(disc, []driver.AtlasSprite{{Rect: tile, Transform: driver.AtlasTransform{A: 4, D: 4, TX: 60, TY: 10}}})
	q := float32(2 * math.Sqrt2 / 2)
	d.DrawAtlas(disc, []driver.AtlasSprite{{Rect: tile, Transform: driver.AtlasTransform{A: q, B: q, C: -q, D: q, TX: 230, TY: 10}}})
	d.SetShader(p.SDF([4]float64{0, 1, 0, 1}, 0.2))
	d.DrawAtlas(disc, []driver.AtlasSprite{{Rect: tile, Transform: driver.AtlasTransform{A: 1, D: 1, TX: 10, TY: 60}}})
	d.ClearShader()

	bluePaint, redPaint, greenPaint := p.Solid([4]float64{0, 0, 1, 1}), p.Solid([4]float64{1, 0, 0, 1}), p.Solid([4]float64{0, 1, 0, 1})
	// Order: a fill over a shaded rectangle, and another over the fill.
	d.DrawShader(bluePaint, 10, 110, 40, 40)
	d.SetFillColor(driver.RGB(0xff0000)).FillRect(30, 110, 30, 40)
	d.DrawShader(greenPaint, 55, 110, 20, 40)
	// Clip.
	d.Save().BeginPath().Rect(100, 110, 20, 40).Clip()
	d.DrawShader(bluePaint, 90, 110, 40, 40)
	d.Restore()
	// Alpha.
	d.SetAlpha(0.5).DrawShader(redPaint, 140, 110, 30, 40).SetAlpha(1)
	// An operator: the shaded rectangle goes under the fill.
	d.SetFillColor(driver.RGB(0x0000ff)).FillRect(180, 110, 30, 40)
	d.SetComposite(driver.CompositeDestinationOver).DrawShader(redPaint, 195, 110, 30, 40)
	d.SetComposite(driver.CompositeSourceOver)
	// A turned square, a diamond.
	d.Save().Translate(270, 130).Rotate(math.Pi/4).DrawShader(greenPaint, -10, -10, 20, 20).Restore()
	// pos and rectSize in the rectangle's own points, stretched.
	d.Save().Translate(10, 160).Scale(2, 1).DrawShader(p.UV(), 0, 0, 50, 30).Restore()
}

// ShadingProbes are what DrawShading must show over white.
func ShadingProbes() []Probe {
	pink := func(c color.RGBA) bool { return c.R > 230 && c.G > 90 && c.G < 170 && c.B > 90 && c.B < 170 }
	return []Probe{
		pt(26, 26, "1x glyph's center", red), pt(26, 21, "1x glyph inside its edge", red),
		pt(26, 39, "1x glyph outside its edge", white),
		pt(124, 74, "4x glyph's center", red), pt(124, 74+37, "4x glyph two points inside its edge", red),
		pt(124, 74+43, "4x glyph two points outside its edge", white),
		pt(124+37, 74, "4x glyph's crisp side", red), pt(124-43, 74, "4x glyph's other side", white),
		pt(230, 55.25, "turned glyph's center", red), pt(230, 55.25+17, "turned glyph inside its edge", red),
		pt(230, 55.25+24, "turned glyph outside its edge", white),
		pt(26+11.5, 76, "outlined run reaches past the plain run's edge", green),
		pt(26+11.5, 26, "plain run's edge", white),
		pt(20, 130, "shaded rectangle", blue), pt(40, 130, "fill over the shaded rectangle", red),
		pt(65, 130, "shaded rectangle over the fill", green),
		pt(95, 130, "shaded outside the clip", white), pt(110, 130, "shaded inside the clip", blue),
		pt(125, 130, "shaded past the clip", white),
		pt(155, 130, "shaded at half alpha", pink),
		pt(200, 130, "shaded under the fill", blue), pt(220, 130, "shaded beside the fill", red),
		pt(282, 130, "turned square's corner", green), pt(279, 139, "turned square's side", white),
		pt(13, 175, "stretched rectangle's left", blue), pt(107, 175, "stretched rectangle's right", red),
	}
}

// CheckShading returns the probes a capture fails, the sample drawn on
// white with its top left corner at origin in points and scale pixels a
// point.
func CheckShading(img image.Image, origin driver.Point, scale float32) []string {
	var failed []string
	b := img.Bounds()
	for _, p := range ShadingProbes() {
		x := b.Min.X + int((float32(origin.X)+float32(p.X))*scale)
		y := b.Min.Y + int((float32(origin.Y)+float32(p.Y))*scale)
		if c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA); !p.OK(c) {
			failed = append(failed, p.What+": "+colorString(c))
		}
	}
	return failed
}

// The programs the offscreen shading sample draws with, which a backend's
// test compiles and passes to ShadingOffscreen.
const (
	// TurnShader draws image0 over the rectangle with its channels turned:
	// red to blue, green to red and blue to green.
	TurnShader = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return image0At(pos / rectSize() * image0Size()).gbra
}
`
	// MaskShader draws image1 as TurnShader does, where image0 is opaque.
	MaskShader = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	return image1At(at*image1Size()).gbra * image0At(at*image0Size()).a
}
`
)

// ShadingOffscreen draws an offscreen image through programs compiled from
// TurnShader and MaskShader, as the image an op draws and as one a shader
// reads. The image is red at its left, green at its top right and clear at
// its bottom right.
func ShadingOffscreen(text driver.TextEngine, turn, mask *driver.ShaderProgram) *Sample {
	const side = 40
	size := driver.Size{Width: side, Height: side}
	offscreen := func(id, version uint64, draw func(d *driver.Drawing)) driver.ImageSource {
		d := driver.NewDrawing(text)
		draw(d)
		off := &driver.OffscreenCanvas{ID: id, Version: version, Size: size, Scale: 2, Drawing: d}
		return driver.ImageSource{Offscreen: off, Size: size, Version: version}
	}
	corners := func(d *driver.Drawing) {
		d.SetFillColor(driver.RGB(0xff0000)).FillRect(0, 0, side/2, side)
		d.SetFillColor(driver.RGB(0x00ff00)).FillRect(side/2, 0, side/2, side/2)
	}
	paint := func(p *driver.ShaderProgram, images ...driver.ImageSource) driver.ShaderPaint {
		return driver.NewShaderPaint(&driver.Shader{Program: p, Images: images})
	}
	src := offscreen(1, 1, corners)
	// Two versions of one image, which a backend that keeps the last lets go
	// of in turn.
	before := offscreen(2, 1, func(d *driver.Drawing) { d.FillRect(0, 0, side, side) })
	after := offscreen(2, 2, corners)
	nested := offscreen(3, 1, func(d *driver.Drawing) { d.SetShader(paint(turn)).DrawImage(src, 0, 0) })

	d := driver.NewDrawing(text)
	var probes []Probe
	shows := func(x, y float64, what string, left, topRight func(color.RGBA) bool) {
		probes = append(probes, pt(x+10, y+10, what+", top left", left), pt(x+10, y+30, what+", bottom left", left),
			pt(x+30, y+10, what+", top right", topRight), pt(x+30, y+30, what+", bottom right", white))
	}
	d.DrawImage(src, 10, 10)
	shows(10, 10, "unshaded", red, green)
	d.Save().SetShader(paint(turn)).DrawImage(src, 60, 10).Restore()
	shows(60, 10, "shaded", blue, red)
	d.DrawShader(paint(turn, src), 110, 10, side, side)
	shows(110, 10, "read by a rectangle's shader", blue, red)
	d.Save().SetShader(paint(mask, after)).DrawImage(before, 160, 10).Restore()
	shows(160, 10, "read by an image's shader", blue, red)
	d.DrawImage(nested, 10, 60)
	shows(10, 60, "shaded inside another", blue, red)
	d.Save().SetShader(paint(turn)).DrawImage(nested, 60, 60).Restore()
	shows(60, 60, "shaded again", green, blue)
	tile := driver.Bounds{Origin: driver.Point{X: side / 2}, Size: driver.Size{Width: side / 2, Height: side / 2}}
	d.Save().SetShader(paint(turn)).DrawAtlas(src, []driver.AtlasSprite{{Rect: tile, Transform: driver.AtlasTransform{A: 2, D: 2, TX: 110, TY: 60}}}).Restore()
	probes = append(probes, pt(112, 62, "atlas tile's corner", red), pt(148, 98, "atlas tile's far corner", red))
	return &Sample{Name: "shading-offscreen", Width: 210, Height: 110, Drawing: d, Probes: probes}
}
