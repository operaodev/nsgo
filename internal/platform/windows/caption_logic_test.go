package windows

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// A blending caption takes the content's color, a title and buttons that read on it whatever the window's appearance, and the system's colors otherwise (#2852).
func TestCaptionLookFor(t *testing.T) {
	system := func(dark bool) captionLook {
		return captionLook{dark: dark, caption: dwmColorDefault, text: dwmColorDefault}
	}
	for _, c := range []struct {
		name       string
		blends     bool
		background driver.Color
		dark       bool
		want       captionLook
	}{
		{"dark content, light appearance", true, driver.RGB(0x1e2030), false, captionLook{dark: true, caption: 0x30201e, text: 0xffffff}},
		{"light content, dark appearance", true, driver.RGB(0xf3f3f3), true, captionLook{dark: false, caption: 0xf3f3f3, text: 0x000000}},
		{"unknown color", true, 0, true, system(true)},
		{"translucent color", true, driver.RGBA(0x1e2030, 0.5), false, system(false)},
		{"system style", false, driver.RGB(0x1e2030), false, system(false)},
	} {
		if got := captionLookFor(c.blends, c.background, c.dark); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// A blended menu bar shares the title bar's background color and draws readable contrasting item text (#5656).
func TestMenuBarItemLookFor(t *testing.T) {
	dark := driver.RGB(0x1e2030)
	light := driver.RGB(0xf3f3f3)

	normalDark := menuBarItemLookFor(dark, false, false, false, false)
	if normalDark.bg != 0x30201e || normalDark.text != 0xffffff {
		t.Fatalf("dark normal = %+v, want bg 0x30201e text 0xffffff", normalDark)
	}
	normalLight := menuBarItemLookFor(light, false, false, false, false)
	if normalLight.bg != 0xf3f3f3 || normalLight.text != 0x000000 {
		t.Fatalf("light normal = %+v, want bg 0xf3f3f3 text 0x000000", normalLight)
	}

	hotDark := menuBarItemLookFor(dark, true, false, false, false)
	selDark := menuBarItemLookFor(dark, true, true, false, false)
	if hotDark.bg == normalDark.bg || selDark.bg == hotDark.bg || selDark.text != 0xffffff {
		t.Errorf("dark hover/selected = hot %+v sel %+v, want distinct highlighted fills with white text", hotDark, selDark)
	}

	disabledDark := menuBarItemLookFor(dark, true, false, true, false)
	if disabledDark.bg != normalDark.bg || disabledDark.text == normalDark.text || disabledDark.text == normalDark.bg {
		t.Errorf("dark disabled = %+v, want unhighlighted fill and dimmed text", disabledDark)
	}

	inactiveLight := menuBarItemLookFor(light, false, false, false, true)
	if inactiveLight.bg != normalLight.bg || inactiveLight.text == normalLight.text || inactiveLight.text == normalLight.bg {
		t.Errorf("light inactive = %+v, want base fill and dimmed text", inactiveLight)
	}
}
