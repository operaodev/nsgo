package imageframes

import (
	"image"
	"image/draw"
)

// Disposal is what becomes of a frame's rectangle before the next frame draws.
type Disposal uint8

const (
	// Keep leaves the frame.
	Keep Disposal = iota
	// Clear makes its rectangle transparent, as browsers do whatever background color the file names.
	Clear
	// Restore brings back what the canvas held before the frame.
	Restore
)

// Picture is what one frame draws.
type Picture struct {
	Image image.Image
	// At is where Image's top left goes on the canvas.
	At image.Point
	// Replace overwrites what Image covers, alpha included, instead of blending over it.
	Replace bool
	Dispose Disposal
}

// Canvas composites an animation's frames in premultiplied RGBA. It starts transparent.
type Canvas struct {
	*image.RGBA
	saved []byte
}

// NewCanvas returns a transparent canvas of w by h pixels.
func NewCanvas(w, h int) *Canvas {
	return &Canvas{RGBA: image.NewRGBA(image.Rect(0, 0, w, h))}
}

// Draw draws p, clipped to the canvas, calls show while it shows, and disposes of it.
func (c *Canvas) Draw(p Picture, show func()) {
	if p.Dispose == Restore {
		c.saved = append(c.saved[:0], c.Pix...)
	}
	b := p.Image.Bounds()
	r := b.Sub(b.Min).Add(p.At).Intersect(c.Rect)
	op := draw.Over
	if p.Replace {
		op = draw.Src
	}
	draw.Draw(c.RGBA, r, p.Image, b.Min.Add(r.Min.Sub(p.At)), op)
	show()
	switch p.Dispose {
	case Clear:
		draw.Draw(c.RGBA, r, image.Transparent, image.Point{}, draw.Src)
	case Restore:
		copy(c.Pix, c.saved)
	}
}
