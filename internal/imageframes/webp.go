package imageframes

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"time"

	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"

	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

var errWebP = errors.New("invalid WebP")

// RIFFChunk is a chunk of a RIFF container.
type RIFFChunk struct {
	ID   string
	Data []byte
}

// NextRIFFChunk reads the chunk at pos and returns where the next one starts; ok is false when the data ends first.
func NextRIFFChunk(data []byte, pos int) (c RIFFChunk, next int, ok bool) {
	b := data[pos:]
	if len(b) < 8 {
		return c, pos, false
	}
	n := binary.LittleEndian.Uint32(b[4:])
	if uint64(n) > uint64(len(b)-8) {
		return c, pos, false
	}
	end := 8 + int(n)
	c = RIFFChunk{ID: string(b[:4]), Data: b[8:end]}
	// A chunk of odd length is padded, which some encoders leave out of the last one.
	return c, pos + min(end+int(n&1), len(b)), true
}

// WebPFrame is an ANMF chunk, or the picture of a still WebP: its place and its encoded picture, VP8L alone or VP8 with or without ALPH.
type WebPFrame struct {
	Rect            image.Rectangle
	Delay           time.Duration
	Replace         bool
	Dispose         Disposal
	ALPH, VP8, VP8L []byte
}

// ParseWebPFrame reads the data of an ANMF chunk.
func ParseWebPFrame(b []byte) (WebPFrame, error) {
	f, err := parseWebPFrameHeader(b)
	if err == nil {
		f.readPicture(b[16:])
	}
	return f, err
}

func parseWebPFrameHeader(b []byte) (WebPFrame, error) {
	if len(b) < 16 {
		return WebPFrame{}, errWebP
	}
	at := image.Pt(2*le24(b), 2*le24(b[3:]))
	f := WebPFrame{
		Rect:    image.Rectangle{Min: at, Max: at.Add(image.Pt(1+le24(b[6:]), 1+le24(b[9:])))},
		Delay:   time.Duration(le24(b[12:])) * time.Millisecond,
		Replace: b[15]&0x02 != 0,
	}
	if b[15]&0x01 != 0 {
		f.Dispose = Clear
	}
	return f, nil
}

func (f *WebPFrame) readPicture(b []byte) {
	for pos := 0; ; {
		c, next, ok := NextRIFFChunk(b, pos)
		if !ok {
			return
		}
		switch c.ID {
		case "ALPH":
			f.ALPH = c.Data
		case "VP8 ":
			f.VP8 = c.Data
		case "VP8L":
			f.VP8L = c.Data
		}
		pos = next
	}
}

func le24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

// WebPCanvas returns the size and flags of a VP8X chunk's data, at least 10 bytes.
func WebPCanvas(b []byte) (w, h int, animated bool) {
	return 1 + le24(b[4:]), 1 + le24(b[7:]), b[0]&0x02 != 0
}

func (a *Animation) parseWebP(maxPixels int64) error {
	size := uint64(binary.LittleEndian.Uint32(a.data[4:])) + 8
	if size > uint64(len(a.data)) {
		return ErrCut
	}
	file := a.data[:max(size, 12)]
	var animated, extended bool
	pictureEnd := 12 // where a still image's picture, the first, ends
	for pos := 12; pos < len(file); {
		c, next, ok := NextRIFFChunk(file, pos)
		if !ok {
			return ErrCut
		}
		start := pos + 8
		switch {
		case c.ID == "VP8X" && pos == 12:
			if len(c.Data) < 10 {
				return errWebP
			}
			var w, h int
			w, h, animated = WebPCanvas(c.Data)
			if err := a.setSize(w, h, maxPixels); err != nil {
				return err
			}
			extended = true
		case (c.ID == "VP8 " || c.ID == "VP8L") && pictureEnd == 12:
			pictureEnd = next
		case c.ID == "ANIM" && animated && len(c.Data) >= 6:
			a.Plays = int(binary.LittleEndian.Uint16(c.Data[4:]))
		case c.ID == "ANMF" && animated:
			f, err := parseWebPFrameHeader(c.Data)
			if err != nil {
				return err
			}
			if !f.Rect.In(image.Rect(0, 0, a.Width, a.Height)) {
				return fmt.Errorf("%w: frame %d leaves the canvas", errWebP, len(a.frames))
			}
			a.frames = append(a.frames, frame{start: start, end: start + len(c.Data), delay: f.Delay, replace: f.Replace, dispose: f.Dispose})
		}
		pos = next
	}
	if animated {
		if len(a.frames) == 0 {
			return fmt.Errorf("%w: an animation without frames", errWebP)
		}
		a.decode = func(f frame) (Picture, error) {
			w, err := ParseWebPFrame(a.data[f.start:f.end])
			if err != nil {
				return Picture{}, err
			}
			m, err := w.decode()
			return Picture{Image: m, At: w.Rect.Min}, err
		}
		return nil
	}
	var still WebPFrame
	still.readPicture(file[12:pictureEnd])
	w, h, err := still.size()
	if err != nil {
		return err
	}
	if extended && (w != a.Width || h != a.Height) {
		return fmt.Errorf("%w: a %d×%d picture in a %d×%d canvas", errWebP, w, h, a.Width, a.Height)
	}
	if err := a.setSize(w, h, maxPixels); err != nil {
		return err
	}
	still.Rect = image.Rect(0, 0, w, h)
	a.frames = []frame{{replace: true}}
	a.decode = func(frame) (Picture, error) {
		m, err := still.decode()
		return Picture{Image: m}, err
	}
	return nil
}

// size reads the size of the frame's picture from its header.
func (f *WebPFrame) size() (w, h int, err error) {
	switch {
	case f.VP8L != nil:
		c, err := vp8l.DecodeConfig(bytes.NewReader(f.VP8L))
		return c.Width, c.Height, err
	case f.VP8 != nil:
		d := vp8.NewDecoder()
		d.Init(bytes.NewReader(f.VP8), len(f.VP8))
		h, err := d.DecodeFrameHeader()
		return h.Width, h.Height, err
	}
	return 0, 0, fmt.Errorf("%w: a frame without a picture", errWebP)
}

// decode decodes the frame's picture, checking that its size is Rect's before allocating its pixels. It expands lossy VP8's video-range planes for Go's full-range YCbCr conversion.
func (f *WebPFrame) decode() (image.Image, error) {
	w, h, err := f.size()
	if err != nil {
		return nil, err
	}
	if w != f.Rect.Dx() || h != f.Rect.Dy() {
		return nil, fmt.Errorf("%w: a %v frame holds a %d×%d picture", errWebP, f.Rect.Size(), w, h)
	}
	if f.VP8L != nil {
		return vp8l.Decode(bytes.NewReader(f.VP8L))
	}
	d := vp8.NewDecoder()
	d.Init(bytes.NewReader(f.VP8), len(f.VP8))
	if _, err := d.DecodeFrameHeader(); err != nil {
		return nil, err
	}
	m, err := d.DecodeFrame()
	if err != nil {
		return nil, err
	}
	colorspace.ExpandVideoRange(m)
	if f.ALPH == nil {
		return m, nil
	}
	alpha, err := decodeAlpha(f.ALPH, w, h)
	if err != nil {
		return nil, err
	}
	return &image.NYCbCrA{YCbCr: *m, A: alpha, AStride: w}, nil
}

// decodeAlpha decodes the data of an ALPH chunk: a byte of flags, then the alpha of w by h pixels, raw or as the green of a VP8L picture without its header.
func decodeAlpha(b []byte, w, h int) ([]byte, error) {
	if len(b) == 0 {
		return nil, errWebP
	}
	flags, b := b[0], b[1:]
	var alpha []byte
	switch flags & 3 {
	case 0:
		if len(b) < w*h {
			return nil, fmt.Errorf("%w: not enough alpha", errWebP)
		}
		alpha = bytes.Clone(b[:w*h])
	case 1:
		// A VP8L header is a signature, 14 bits of width and of height, each less one, and four bits unused here. VP8's sizes fit them.
		header := binary.LittleEndian.AppendUint32([]byte{0x2f}, uint32(w-1)|uint32(h-1)<<14)
		m, err := vp8l.Decode(bytes.NewReader(append(header, b...)))
		if err != nil {
			return nil, err
		}
		pix := m.(*image.NRGBA).Pix
		alpha = make([]byte, w*h)
		for i := range alpha {
			alpha[i] = pix[4*i+1]
		}
	default:
		return nil, errWebP
	}
	unfilterAlpha(alpha, w, flags>>2&3)
	return alpha, nil
}

// unfilterAlpha adds to each byte its prediction from those left of it and above. Every filter predicts the first row from the left and the first column from above.
func unfilterAlpha(alpha []byte, w int, filter byte) {
	if filter == 0 {
		return
	}
	for i := 1; i < w; i++ {
		alpha[i] += alpha[i-1]
	}
	for y := w; y < len(alpha); y += w {
		row, above := alpha[y:y+w], alpha[y-w:y]
		row[0] += above[0]
		for x := 1; x < w; x++ {
			switch filter {
			case 1:
				row[x] += row[x-1]
			case 2:
				row[x] += above[x]
			case 3:
				row[x] += uint8(min(max(int(row[x-1])+int(above[x])-int(above[x-1]), 0), 255))
			}
		}
	}
}
