package windows

import "github.com/nsgo-dev/nsgo/internal/driver"

// Windows 11's caption colors, which earlier versions reject, and the value that gives one back to the system.
const (
	dwmwaCaptionColor = 35 // DWMWA_CAPTION_COLOR
	dwmwaTextColor    = 36 // DWMWA_TEXT_COLOR
	dwmColorDefault   = 0xffffffff
)

// captionLook is how DWM draws a window's title bar: whether in the dark mode, which picks its caption buttons' colors and, on Windows 10, its caption's, and the COLORREFs of its caption and title on Windows 11, dwmColorDefault for the system's.
type captionLook struct {
	dark          bool
	caption, text uint32
}

// captionLookFor is the title bar of a window shown dark or light that blends with background, the opaque color along the top of its content, or the system's in that appearance when it does not blend or background is 0.
func captionLookFor(blends bool, background driver.Color, dark bool) captionLook {
	if !blends || background&0xff != 0xff {
		return captionLook{dark: dark, caption: dwmColorDefault, text: dwmColorDefault}
	}
	l := captionLook{dark: background.Dark(), caption: colorToColorRef(background), text: 0x000000}
	if l.dark {
		l.text = 0xffffff
	}
	return l
}

// menuBarItemLook holds the Win32 COLORREFs for painting one top-level item of
// an application menu bar blended with background.
type menuBarItemLook struct {
	bg, text uint32
}

// menuBarItemLookFor computes the fill and label COLORREFs for a top-level item
// of a Win32 menu bar below a blended default title bar (#5656).
func menuBarItemLookFor(background driver.Color, hot, selected, disabled, inactive bool) menuBarItemLook {
	ink := driver.RGB(0x000000)
	if background.Dark() {
		ink = driver.RGB(0xffffff)
	}
	bg := background
	if !disabled {
		switch {
		case selected:
			bg = lerpOpaqueColor(background, ink, 0.16)
		case hot:
			bg = lerpOpaqueColor(background, ink, 0.10)
		}
	}
	fg := ink
	switch {
	case disabled:
		fg = lerpOpaqueColor(background, ink, 0.40)
	case inactive && !hot && !selected:
		fg = lerpOpaqueColor(background, ink, 0.60)
	}
	return menuBarItemLook{bg: colorToColorRef(bg), text: colorToColorRef(fg)}
}

func lerpOpaqueColor(a, b driver.Color, t float64) driver.Color {
	lerpByte := func(shift uint) uint32 {
		av := float64((uint32(a) >> shift) & 0xff)
		bv := float64((uint32(b) >> shift) & 0xff)
		v := int(av + (bv-av)*t + 0.5)
		return uint32(min(max(v, 0), 255))
	}
	return driver.Color(lerpByte(24)<<24 | lerpByte(16)<<16 | lerpByte(8)<<8 | 0xff)
}
