package geometry

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// ParseSVGColor reads a hex color, rgb(), rgba(), hsl(), hsla(), oklab(),
// oklch(), a concrete color-mix(), a CSS color name or transparent. A
// malformed hex color is an error; anything else it does not read reports
// ok false.
func ParseSVGColor(v string) (c Color, ok bool, err error) {
	c, ok, err = parseColor(v, false)
	if err != nil || !ok || c.IsDeferred() {
		return 0, false, err
	}
	return c, true, nil
}

func parseColor(v string, allowCurrent bool) (c Color, ok bool, err error) {
	if len(v) > 0 && (v[0] <= ' ' || v[len(v)-1] <= ' ' || v[0] >= 0x80 || v[len(v)-1] >= 0x80) {
		v = strings.TrimSpace(v)
	}
	if len(v) == 0 {
		return 0, false, nil
	}
	if v[0] == '#' {
		c, err := parseSVGHex(v[1:])
		return c, err == nil, err
	}
	if allowCurrent && len(v) == len("currentColor") && equalFoldASCII(v, "currentcolor") {
		return CurrentColor, true, nil
	}
	if open := strings.IndexByte(v, '('); open > 0 && v[len(v)-1] == ')' {
		fn := trimSpaceFast(v[:open])
		body := v[open+1 : len(v)-1]
		if equalFoldASCII(fn, "color-mix") {
			return cssColorMix(body, allowCurrent)
		}
		var argsBuf [4]string
		n := splitCSSArgs(body, &argsBuf)
		if n < 3 || n > 4 {
			return 0, false, nil
		}
		args := argsBuf[:n]
		switch len(fn) {
		case 3:
			if equalFoldASCII(fn, "rgb") {
				return cssRGB(args)
			}
			if equalFoldASCII(fn, "hsl") {
				return cssHSL(args)
			}
		case 4:
			if equalFoldASCII(fn, "rgba") {
				return cssRGB(args)
			}
			if equalFoldASCII(fn, "hsla") {
				return cssHSL(args)
			}
		case 5:
			if equalFoldASCII(fn, "oklab") {
				return cssOklab(args, ColorSpaceOklab)
			}
			if equalFoldASCII(fn, "oklch") {
				return cssOklab(args, ColorSpaceOklch)
			}
		}
		return 0, false, nil
	}
	if c, ok := cssNamedColors[v]; ok {
		return c, true, nil
	}
	if len(v) <= 24 {
		var buf [24]byte
		hasUpper := false
		for i := range len(v) {
			ch := v[i]
			if ch >= 'A' && ch <= 'Z' {
				ch += 'a' - 'A'
				hasUpper = true
			}
			buf[i] = ch
		}
		if hasUpper {
			if c, ok := cssNamedColors[string(buf[:len(v)])]; ok {
				return c, true, nil
			}
		}
	}
	return 0, false, nil
}

func trimSpaceFast(s string) string {
	if len(s) > 0 && (s[0] <= ' ' || s[len(s)-1] <= ' ' || s[0] >= 0x80 || s[len(s)-1] >= 0x80) {
		return strings.TrimSpace(s)
	}
	return s
}

// equalFoldASCII reports whether s equals lowerASCII (which must be all lowercase ASCII)
// under ASCII case folding.
func equalFoldASCII(s, lowerASCII string) bool {
	if len(s) != len(lowerASCII) {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerASCII[i] {
			return false
		}
	}
	return true
}

func hasSuffixFoldASCII(s, lowerSuffix string) bool {
	if len(s) < len(lowerSuffix) {
		return false
	}
	return equalFoldASCII(s[len(s)-len(lowerSuffix):], lowerSuffix)
}

func isCSSArgSep(c byte) bool {
	return c == ',' || c == '/' || c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// splitCSSArgs splits s on CSS color argument delimiters into out without
// allocating. Returns 5 if more than 4 tokens are present.
func splitCSSArgs(s string, out *[4]string) int {
	n := 0
	i := 0
	for i < len(s) {
		for i < len(s) && isCSSArgSep(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		if n == len(out) {
			return len(out) + 1
		}
		start := i
		for i < len(s) && !isCSSArgSep(s[i]) {
			i++
		}
		out[n] = s[start:i]
		n++
	}
	return n
}

func hexDigit(c byte) (uint32, bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0'), true
	case c >= 'a' && c <= 'f':
		return uint32(c - 'a' + 10), true
	case c >= 'A' && c <= 'F':
		return uint32(c - 'A' + 10), true
	default:
		return 0, false
	}
}

func parseSVGHex(h string) (Color, error) {
	switch len(h) {
	case 3:
		r, ok0 := hexDigit(h[0])
		g, ok1 := hexDigit(h[1])
		b, ok2 := hexDigit(h[2])
		if !(ok0 && ok1 && ok2) {
			return 0, fmt.Errorf("bad color %q", h)
		}
		return Color((r*0x11)<<24 | (g*0x11)<<16 | (b*0x11)<<8 | 0xff), nil
	case 4:
		r, ok0 := hexDigit(h[0])
		g, ok1 := hexDigit(h[1])
		b, ok2 := hexDigit(h[2])
		a, ok3 := hexDigit(h[3])
		if !(ok0 && ok1 && ok2 && ok3) {
			return 0, fmt.Errorf("bad color %q", h)
		}
		return Color((r*0x11)<<24 | (g*0x11)<<16 | (b*0x11)<<8 | (a * 0x11)), nil
	case 6:
		d0, ok0 := hexDigit(h[0])
		d1, ok1 := hexDigit(h[1])
		d2, ok2 := hexDigit(h[2])
		d3, ok3 := hexDigit(h[3])
		d4, ok4 := hexDigit(h[4])
		d5, ok5 := hexDigit(h[5])
		if !(ok0 && ok1 && ok2 && ok3 && ok4 && ok5) {
			return 0, fmt.Errorf("bad color %q", h)
		}
		return Color(d0<<28 | d1<<24 | d2<<20 | d3<<16 | d4<<12 | d5<<8 | 0xff), nil
	case 8:
		d0, ok0 := hexDigit(h[0])
		d1, ok1 := hexDigit(h[1])
		d2, ok2 := hexDigit(h[2])
		d3, ok3 := hexDigit(h[3])
		d4, ok4 := hexDigit(h[4])
		d5, ok5 := hexDigit(h[5])
		d6, ok6 := hexDigit(h[6])
		d7, ok7 := hexDigit(h[7])
		if !(ok0 && ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7) {
			return 0, fmt.Errorf("bad color %q", h)
		}
		return Color(d0<<28 | d1<<24 | d2<<20 | d3<<16 | d4<<12 | d5<<8 | d6<<4 | d7), nil
	default:
		return 0, fmt.Errorf("bad color %q", h)
	}
}

// parseFastUint parses a short unsigned ASCII decimal integer without strconv overhead.
func parseFastUint(s string) (uint64, bool) {
	if len(s) == 0 || len(s) > 9 {
		return 0, false
	}
	var v uint64
	for i := range len(s) {
		d := s[i] - '0'
		if d > 9 {
			return 0, false
		}
		v = v*10 + uint64(d)
	}
	return v, true
}

// cssChannel reads a channel: a number up to scale, or a percentage.
func cssChannel(v string, scale float64) (float64, bool) {
	pct := len(v) > 0 && v[len(v)-1] == '%'
	if pct {
		v = v[:len(v)-1]
	}
	var n float64
	if u, ok := parseFastUint(v); ok {
		n = float64(u)
	} else {
		var err error
		n, err = strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
	}
	if pct {
		n = n / 100 * scale
	}
	return min(max(n/scale, 0), 1), true
}

// cssAlpha reads the optional alpha argument at args[i].
func cssAlpha(args []string, i int) (float64, bool) {
	if len(args) <= i {
		return 1, true
	}
	return cssChannel(args[i], 1)
}

func cssRGB(args []string) (Color, bool, error) {
	if len(args) < 3 || len(args) > 4 {
		return 0, false, nil
	}
	var ch [4]float64
	for i := range 3 {
		n, ok := cssChannel(args[i], 255)
		if !ok {
			return 0, false, nil
		}
		ch[i] = n
	}
	a, ok := cssAlpha(args, 3)
	if !ok {
		return 0, false, nil
	}
	ch[3] = a
	return PackColor(ch), true, nil
}

var hslAngleUnits = [...]struct {
	suffix string
	turns  float64
}{
	{"deg", 1.0 / 360},
	{"grad", 1.0 / 400},
	{"rad", 1 / (2 * math.Pi)},
	{"turn", 1},
}

func cssHSL(args []string) (Color, bool, error) {
	if len(args) < 3 || len(args) > 4 {
		return 0, false, nil
	}
	hue := args[0]
	turns := 1.0 / 360
	for _, u := range hslAngleUnits {
		if hasSuffixFoldASCII(hue, u.suffix) {
			hue, turns = hue[:len(hue)-len(u.suffix)], u.turns
			break
		}
	}
	var h float64
	if u, ok := parseFastUint(hue); ok {
		h = float64(u)
	} else {
		var err error
		h, err = strconv.ParseFloat(hue, 64)
		if err != nil || h != h || math.IsInf(h, 0) {
			return 0, false, nil
		}
	}
	// Each float64 conversion here rounds a product before what is added to it, so arm64 fuses none into a multiply-add and the channels match amd64's (#6079).
	h = float64(h * turns)
	h -= math.Floor(h)
	s, ok1 := cssChannel(args[1], 100)
	l, ok2 := cssChannel(args[2], 100)
	a, ok3 := cssAlpha(args, 3)
	if !ok1 || !ok2 || !ok3 {
		return 0, false, nil
	}
	f := func(n float64) float64 {
		k := math.Mod(n+float64(h*12), 12)
		return l - float64(s*min(l, 1-l)*max(-1, min(k-3, 9-k, 1)))
	}
	return PackColor([4]float64{f(0), f(8), f(4), a}), true, nil
}

// PackColor packs red, green, blue and alpha channels from 0 to 1, clamped, into a Color.
func PackColor(ch [4]float64) Color {
	var c uint32
	for _, v := range ch {
		c = c<<8 | uint32(float64(min(max(v, 0), 1)*255)+0.5)
	}
	return Color(c)
}

// cssColorNames are CSS's named colors, each as " name:rrggbb".
const cssColorNames = " aliceblue:f0f8ff antiquewhite:faebd7 aqua:00ffff aquamarine:7fffd4" +
	" azure:f0ffff beige:f5f5dc bisque:ffe4c4 black:000000 blanchedalmond:ffebcd blue:0000ff" +
	" blueviolet:8a2be2 brown:a52a2a burlywood:deb887 cadetblue:5f9ea0 chartreuse:7fff00" +
	" chocolate:d2691e coral:ff7f50 cornflowerblue:6495ed cornsilk:fff8dc crimson:dc143c" +
	" cyan:00ffff darkblue:00008b darkcyan:008b8b darkgoldenrod:b8860b darkgray:a9a9a9" +
	" darkgreen:006400 darkgrey:a9a9a9 darkkhaki:bdb76b darkmagenta:8b008b darkolivegreen:556b2f" +
	" darkorange:ff8c00 darkorchid:9932cc darkred:8b0000 darksalmon:e9967a darkseagreen:8fbc8f" +
	" darkslateblue:483d8b darkslategray:2f4f4f darkslategrey:2f4f4f darkturquoise:00ced1" +
	" darkviolet:9400d3 deeppink:ff1493 deepskyblue:00bfff dimgray:696969 dimgrey:696969" +
	" dodgerblue:1e90ff firebrick:b22222 floralwhite:fffaf0 forestgreen:228b22 fuchsia:ff00ff" +
	" gainsboro:dcdcdc ghostwhite:f8f8ff gold:ffd700 goldenrod:daa520 gray:808080 green:008000" +
	" greenyellow:adff2f grey:808080 honeydew:f0fff0 hotpink:ff69b4 indianred:cd5c5c" +
	" indigo:4b0082 ivory:fffff0 khaki:f0e68c lavender:e6e6fa lavenderblush:fff0f5" +
	" lawngreen:7cfc00 lemonchiffon:fffacd lightblue:add8e6 lightcoral:f08080 lightcyan:e0ffff" +
	" lightgoldenrodyellow:fafad2 lightgray:d3d3d3 lightgreen:90ee90 lightgrey:d3d3d3" +
	" lightpink:ffb6c1 lightsalmon:ffa07a lightseagreen:20b2aa lightskyblue:87cefa" +
	" lightslategray:778899 lightslategrey:778899 lightsteelblue:b0c4de lightyellow:ffffe0" +
	" lime:00ff00 limegreen:32cd32 linen:faf0e6 magenta:ff00ff maroon:800000" +
	" mediumaquamarine:66cdaa mediumblue:0000cd mediumorchid:ba55d3 mediumpurple:9370db" +
	" mediumseagreen:3cb371 mediumslateblue:7b68ee mediumspringgreen:00fa9a" +
	" mediumturquoise:48d1cc mediumvioletred:c71585 midnightblue:191970 mintcream:f5fffa" +
	" mistyrose:ffe4e1 moccasin:ffe4b5 navajowhite:ffdead navy:000080 oldlace:fdf5e6" +
	" olive:808000 olivedrab:6b8e23 orange:ffa500 orangered:ff4500 orchid:da70d6" +
	" palegoldenrod:eee8aa palegreen:98fb98 paleturquoise:afeeee palevioletred:db7093" +
	" papayawhip:ffefd5 peachpuff:ffdab9 peru:cd853f pink:ffc0cb plum:dda0dd powderblue:b0e0e6" +
	" purple:800080 rebeccapurple:663399 red:ff0000 rosybrown:bc8f8f royalblue:4169e1" +
	" saddlebrown:8b4513 salmon:fa8072 sandybrown:f4a460 seagreen:2e8b57 seashell:fff5ee" +
	" sienna:a0522d silver:c0c0c0 skyblue:87ceeb slateblue:6a5acd slategray:708090" +
	" slategrey:708090 snow:fffafa springgreen:00ff7f steelblue:4682b4 tan:d2b48c teal:008080" +
	" thistle:d8bfd8 tomato:ff6347 turquoise:40e0d0 violet:ee82ee wheat:f5deb3 white:ffffff" +
	" whitesmoke:f5f5f5 yellow:ffff00 yellowgreen:9acd32"

// ParseColor reads a CSS color into a Color: hex, rgb(), rgba(), hsl(),
// hsla(), oklab(), oklch(), color-mix(), a CSS color name, transparent, or
// currentColor. Concrete colors return !c.IsDeferred(); expressions referencing
// currentColor return c.IsDeferred().
func ParseColor(s string) (Color, error) {
	c, ok, err := parseColor(s, true)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("driver: %q is no CSS color", s)
	}
	return c, nil
}

var oklabHueUnits = [...]struct {
	suffix string
	scale  float64
}{
	{"deg", 1},
	{"grad", 0.9},
	{"rad", 180 / math.Pi},
	{"turn", 360},
}

// cssOklab reads oklab(L a b [/ alpha]) or oklch(L C H [/ alpha]): L a
// number from 0 to 1 or a percentage, a and b or C numbers (a percentage
// of 0.4), H an angle (deg, rad, grad, turn), bare number, or none.
func cssOklab(args []string, space ColorSpace) (Color, bool, error) {
	if len(args) != 3 && len(args) != 4 {
		return 0, false, nil
	}
	parseComponent := func(raw string, pctScale float64) (float64, bool) {
		if equalFoldASCII(raw, "none") {
			return 0, true
		}
		num, pct := strings.CutSuffix(raw, "%")
		n, err := strconv.ParseFloat(num, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		if pct {
			n = n / 100 * pctScale
		}
		return n, !math.IsInf(n, 0) && !math.IsNaN(n)
	}
	parseHue := func(raw string) (float64, bool) {
		if equalFoldASCII(raw, "none") {
			return 0, true
		}
		scale := 1.0
		num := raw
		for _, u := range oklabHueUnits {
			if hasSuffixFoldASCII(raw, u.suffix) {
				num, scale = raw[:len(raw)-len(u.suffix)], u.scale
				break
			}
		}
		var n float64
		if u, ok := parseFastUint(num); ok {
			n = float64(u)
		} else {
			var err error
			n, err = strconv.ParseFloat(num, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return 0, false
			}
		}
		deg := n * scale
		return deg, !math.IsInf(deg, 0) && !math.IsNaN(deg)
	}
	var v [3]float64
	l, ok := parseComponent(args[0], 1)
	if !ok {
		return 0, false, nil
	}
	v[0] = l
	c, ok := parseComponent(args[1], 0.4)
	if !ok {
		return 0, false, nil
	}
	v[1] = c
	if space == ColorSpaceOklch {
		h, ok := parseHue(args[2])
		if !ok {
			return 0, false, nil
		}
		v[2] = h
	} else {
		b, ok := parseComponent(args[2], 0.4)
		if !ok {
			return 0, false, nil
		}
		v[2] = b
	}
	alpha := 1.0
	if len(args) == 4 {
		a, ok := cssChannel(args[3], 1)
		if !ok {
			return 0, false, nil
		}
		alpha = a
	}
	r, g, b := fromSpace(v, space)
	return PackColor([4]float64{min(max(r, 0), 1), min(max(g, 0), 1), min(max(b, 0), 1), min(max(alpha, 0), 1)}), true, nil
}

func parseColorMixSpace(s string) (ColorSpace, bool) {
	switch len(s) {
	case 3:
		if equalFoldASCII(s, "xyz") {
			return ColorSpaceLinearSRGB, true
		}
		if equalFoldASCII(s, "hsl") || equalFoldASCII(s, "hwb") {
			return ColorSpaceSRGB, true
		}
		if equalFoldASCII(s, "lab") {
			return ColorSpaceOklab, true
		}
		if equalFoldASCII(s, "lch") {
			return ColorSpaceOklch, true
		}
	case 4:
		if equalFoldASCII(s, "srgb") {
			return ColorSpaceSRGB, true
		}
	case 5:
		if equalFoldASCII(s, "oklab") {
			return ColorSpaceOklab, true
		}
		if equalFoldASCII(s, "oklch") {
			return ColorSpaceOklch, true
		}
	case 7:
		if equalFoldASCII(s, "xyz-d65") {
			return ColorSpaceLinearSRGB, true
		}
	case 11:
		if equalFoldASCII(s, "srgb-linear") {
			return ColorSpaceLinearSRGB, true
		}
	}
	return 0, false
}

// cssColorMix reads color-mix()'s arguments: "in <space>, <color> [p%],
// <color> [p%]", as CSS Color 5 mixes them.
func cssColorMix(args string, allowCurrent bool) (Color, bool, error) {
	var parts [3]string
	partCount := 0
	depth, start := 0, 0
	for i := range len(args) {
		switch args[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				if partCount >= 2 {
					return 0, false, nil
				}
				parts[partCount] = trimSpaceFast(args[start:i])
				partCount++
				start = i + 1
			}
		}
	}
	if partCount != 2 {
		return 0, false, nil
	}
	parts[2] = trimSpaceFast(args[start:])
	head := parts[0]
	if len(head) < 3 || !equalFoldASCII(head[:2], "in") || head[2] != ' ' {
		return 0, false, nil
	}
	rest := head[3:]
	i := 0
	for i < len(rest) && (rest[i] == ' ' || rest[i] == '\t' || rest[i] == '\n' || rest[i] == '\r') {
		i++
	}
	j := i
	for j < len(rest) && rest[j] != ' ' && rest[j] != '\t' && rest[j] != '\n' && rest[j] != '\r' {
		j++
	}
	if i == j {
		return 0, false, nil
	}
	sp, ok := parseColorMixSpace(rest[i:j])
	if !ok {
		return 0, false, nil
	}
	read := func(p string) (Color, float64, bool, bool) {
		pct, has := 0.0, false
		if idx := strings.LastIndexByte(p, ' '); idx > 0 && p[len(p)-1] == '%' {
			rawPct := p[idx+1 : len(p)-1]
			var n float64
			if u, ok := parseFastUint(rawPct); ok {
				n = float64(u)
			} else {
				var err error
				n, err = strconv.ParseFloat(rawPct, 64)
				if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
					return 0, 0, false, false
				}
			}
			if n < 0 || n > 100 {
				return 0, 0, false, false
			}
			pct, has, p = n/100, true, trimSpaceFast(p[:idx])
		}
		c, ok, err := parseColor(p, allowCurrent)
		if err != nil || !ok {
			return 0, 0, false, false
		}
		return c, pct, has, true
	}
	c1, p1, has1, ok1 := read(parts[1])
	c2, p2, has2, ok2 := read(parts[2])
	if !ok1 || !ok2 {
		return 0, false, nil
	}
	switch {
	case !has1 && !has2:
		p1, p2 = 0.5, 0.5
	case !has2:
		p2 = 1 - p1
	case !has1:
		p1 = 1 - p2
	}
	sum := p1 + p2
	if sum <= 0 {
		return 0, false, nil
	}
	t := canonicalFloat32(float32(p2 / sum))
	scale := canonicalFloat32(float32(min(sum, 1)))
	if c1.IsDeferred() || c2.IsDeferred() {
		return makeDeferredColor(deferredColor{
			kind:        deferredMix,
			a:           c1,
			b:           c2,
			t:           t,
			scale:       scale,
			space:       sp,
			usesPalette: ColorUsesPalette(c1) || ColorUsesPalette(c2),
			usesCurrent: ColorUsesCurrent(c1) || ColorUsesCurrent(c2),
		}), true, nil
	}
	return mixScaled(c1, c2, t, scale, sp), true, nil
}

func canonicalFloat32(v float32) float32 {
	if v == 0 || v != v {
		return 0
	}
	return v
}

// Built-in Palette role IDs (1..17) used internally for fast integer lookup
// without exposing a separate ColorRole type in the public API.
const (
	PaletteRoleBackground uint8 = iota + 1
	PaletteRoleSurface
	PaletteRoleSurfaceHover
	PaletteRoleSurfacePressed
	PaletteRoleBorder
	PaletteRoleText
	PaletteRoleTextMuted
	PaletteRoleAccent
	PaletteRoleAccentHover
	PaletteRoleAccentPressed
	PaletteRoleAccentText
	PaletteRoleDanger
	PaletteRoleWarning
	PaletteRoleSuccess
	PaletteRoleSelection
	PaletteRoleFocus
	PaletteRoleScrollbar
)

type paletteRoleSpec struct {
	role  uint8
	camel string
	kebab string
}

// paletteRoles is the single canonical table of NSGo's 17 built-in palette roles.
var paletteRoles = [...]paletteRoleSpec{
	{PaletteRoleBackground, "background", ""},
	{PaletteRoleSurface, "surface", ""},
	{PaletteRoleSurfaceHover, "surfaceHover", "surface-hover"},
	{PaletteRoleSurfacePressed, "surfacePressed", "surface-pressed"},
	{PaletteRoleBorder, "border", ""},
	{PaletteRoleText, "text", ""},
	{PaletteRoleTextMuted, "textMuted", "text-muted"},
	{PaletteRoleAccent, "accent", ""},
	{PaletteRoleAccentHover, "accentHover", "accent-hover"},
	{PaletteRoleAccentPressed, "accentPressed", "accent-pressed"},
	{PaletteRoleAccentText, "accentText", "accent-text"},
	{PaletteRoleDanger, "danger", ""},
	{PaletteRoleWarning, "warning", ""},
	{PaletteRoleSuccess, "success", ""},
	{PaletteRoleSelection, "selection", ""},
	{PaletteRoleFocus, "focus", ""},
	{PaletteRoleScrollbar, "scrollbar", ""},
}

var (
	paletteRoleByCamel map[string]uint8
	paletteRoleByAny   map[string]uint8
	cssNamedColors     map[string]Color
)

const (
	deferredCurrentID  uint32 = 1
	deferredRoleBase   uint32 = 2
	deferredRoleCount  uint32 = 17
	deferredMaxBaseID  uint32 = math.MaxUint32 - 1
	deferredOpaqueBits uint32 = 0x3f800000 // math.Float32bits(1)

	deferredPageShift = 8
	deferredPageSize  = 1 << deferredPageShift
)

func packDeferredColor(id uint32, opacity float32) Color {
	if id == 0 {
		return 0
	}
	return Color(id)<<32 | Color(math.Float32bits(opacity))
}

func roleColor(role uint8) Color {
	return packDeferredColor(deferredRoleBase+uint32(role-PaletteRoleBackground), 1)
}

// CurrentColor is the CSS currentColor expression: the text color the view
// has (its own, else inherited, else its subtree's Palette.Text).
var CurrentColor = packDeferredColor(deferredCurrentID, 1)

// Built-in semantic theme colors resolved against the active Palette.
var (
	ColorBackground     = roleColor(PaletteRoleBackground)
	ColorSurface        = roleColor(PaletteRoleSurface)
	ColorSurfaceHover   = roleColor(PaletteRoleSurfaceHover)
	ColorSurfacePressed = roleColor(PaletteRoleSurfacePressed)
	ColorBorder         = roleColor(PaletteRoleBorder)
	ColorText           = roleColor(PaletteRoleText)
	ColorTextMuted      = roleColor(PaletteRoleTextMuted)
	ColorAccent         = roleColor(PaletteRoleAccent)
	ColorAccentHover    = roleColor(PaletteRoleAccentHover)
	ColorAccentPressed  = roleColor(PaletteRoleAccentPressed)
	ColorAccentText     = roleColor(PaletteRoleAccentText)
	ColorDanger         = roleColor(PaletteRoleDanger)
	ColorWarning        = roleColor(PaletteRoleWarning)
	ColorSuccess        = roleColor(PaletteRoleSuccess)
	ColorSelection      = roleColor(PaletteRoleSelection)
	ColorFocus          = roleColor(PaletteRoleFocus)
	ColorScrollbar      = roleColor(PaletteRoleScrollbar)
)

var (
	deferredMu       sync.Mutex
	deferredMap      = map[deferredColor]uint32{}
	deferredSnapSize int
	deferredMisses   int
	deferredReadMap  atomic.Pointer[map[deferredColor]uint32]
	deferredPages    atomic.Pointer[[]*[deferredPageSize]deferredColor]
	deferredLen      atomic.Uint32
)

func init() {
	cssNamedColors = make(map[string]Color, 152)
	cssNamedColors["transparent"] = 0
	for entry := range strings.FieldsSeq(cssColorNames) {
		if name, hex, ok := strings.Cut(entry, ":"); ok {
			if c, err := parseSVGHex(hex); err == nil {
				cssNamedColors[name] = c
			}
		}
	}

	paletteRoleByCamel = make(map[string]uint8, len(paletteRoles))
	paletteRoleByAny = make(map[string]uint8, len(paletteRoles)*2)
	for _, r := range paletteRoles {
		paletteRoleByCamel[r.camel] = r.role
		paletteRoleByAny[r.camel] = r.role
		if r.kebab != "" {
			paletteRoleByAny[r.kebab] = r.role
		}
	}

	page0 := new([deferredPageSize]deferredColor)
	page0[deferredCurrentID] = deferredColor{kind: deferredCurrent, usesCurrent: true}
	deferredMap[page0[deferredCurrentID]] = deferredCurrentID
	for _, r := range paletteRoles {
		id := deferredRoleBase + uint32(r.role-PaletteRoleBackground)
		e := deferredColor{kind: deferredRole, role: r.role, usesPalette: true}
		page0[id] = e
		deferredMap[e] = id
	}
	pages := []*[deferredPageSize]deferredColor{page0}
	deferredPages.Store(&pages)
	deferredLen.Store(deferredRoleBase + deferredRoleCount)
	snap := maps.Clone(deferredMap)
	deferredSnapSize = len(snap)
	deferredReadMap.Store(&snap)
}

// PaletteRoleByName returns the built-in palette role ID for a lower-camel-case
// role name, or 0 when name is not one of the 17 built-in roles.
func PaletteRoleByName(name string) uint8 {
	return paletteRoleByCamel[name]
}

// PaletteRoleNames returns the canonical lower-camel-case names of the 17
// built-in palette roles.
func PaletteRoleNames() []string {
	names := make([]string, len(paletteRoles))
	for i, r := range paletteRoles {
		names[i] = r.camel
	}
	return names
}

func makeDeferredColor(e deferredColor) Color {
	if m := deferredReadMap.Load(); m != nil {
		if id, ok := (*m)[e]; ok {
			return packDeferredColor(id, 1)
		}
	}
	deferredMu.Lock()
	defer deferredMu.Unlock()
	if id, ok := deferredMap[e]; ok {
		deferredMisses++
		if deferredMisses >= len(deferredMap) {
			snap := maps.Clone(deferredMap)
			deferredSnapSize = len(snap)
			deferredMisses = 0
			deferredReadMap.Store(&snap)
		}
		return packDeferredColor(id, 1)
	}
	id := deferredLen.Load()
	if id > deferredMaxBaseID {
		return 0
	}
	pageIdx := int(id >> deferredPageShift)
	slot := id & (deferredPageSize - 1)
	pages := *deferredPages.Load()
	if pageIdx >= len(pages) {
		page := new([deferredPageSize]deferredColor)
		page[slot] = e
		next := append(pages, page)
		deferredPages.Store(&next)
	} else {
		pages[pageIdx][slot] = e
	}
	deferredLen.Store(id + 1)
	deferredMap[e] = id
	if len(deferredMap) <= 64 || len(deferredMap) >= deferredSnapSize*2 {
		snap := maps.Clone(deferredMap)
		deferredSnapSize = len(snap)
		deferredMisses = 0
		deferredReadMap.Store(&snap)
	}
	return packDeferredColor(id, 1)
}

func deferredValue(id uint32) deferredColor {
	if id == 0 || id >= deferredLen.Load() {
		return deferredColor{}
	}
	pages := *deferredPages.Load()
	return pages[id>>deferredPageShift][id&(deferredPageSize-1)]
}

// ThemeColor returns a semantic Color that resolves name against the
// active Palette: built-in palette roles (camelCase or kebab-case, such as
// "surface", "textMuted", or "text-muted") resolve via a fast integer switch,
// and custom Palette.Colors entries (such as ui's "inset" or shadcn tokens
// like "card", "muted-foreground", "destructive") resolve by name.
func ThemeColor(name string) Color {
	if name == "" {
		return 0
	}
	if r := paletteRoleByAny[name]; r != 0 {
		return roleColor(r)
	}
	return makeDeferredColor(deferredColor{
		kind:        deferredRole,
		name:        name,
		usesPalette: true,
	})
}

// ColorWithAlpha returns c with its alpha channel set to a (0 to 1). When c
// is a semantic or currentColor expression, the operation is deferred until
// c resolves.
func ColorWithAlpha(c Color, a float32) Color {
	if a <= 0 || a != a {
		a = 0
	} else if a > 1 {
		a = 1
	}
	if !c.IsDeferred() {
		return Color(uint32(c)&^0xff | uint32(float32(a*255)+0.5))
	}
	return makeDeferredColor(deferredColor{
		kind:        deferredSetAlpha,
		a:           c,
		t:           canonicalFloat32(a),
		usesPalette: ColorUsesPalette(c),
		usesCurrent: ColorUsesCurrent(c),
	})
}

// ColorLookup resolves semantic palette roles against an active Palette.
type ColorLookup interface {
	LookupColorRole(role uint8, name string) Color
}

type deferredColorKind uint8

const (
	deferredCurrent deferredColorKind = iota + 1
	deferredRole
	deferredMix
	deferredSetAlpha
	deferredOver
)

type deferredColor struct {
	kind        deferredColorKind
	role        uint8
	usesPalette bool
	usesCurrent bool
	name        string
	a, b        Color
	t           float32
	scale       float32
	space       ColorSpace
}

// ColorUsesPalette reports whether c carries a deferred expression that
// depends on the active theme Palette.
func ColorUsesPalette(c Color) bool {
	id := uint32(c >> 32)
	if id >= deferredRoleBase && id < deferredRoleBase+deferredRoleCount {
		return true
	}
	return id > deferredCurrentID && deferredValue(id).usesPalette
}

// ColorUsesCurrent reports whether c carries a deferred expression that depends on the text color, currentColor.
func ColorUsesCurrent(c Color) bool {
	id := uint32(c >> 32)
	if id == deferredCurrentID {
		return true
	}
	if id == 0 || (id >= deferredRoleBase && id < deferredRoleBase+deferredRoleCount) {
		return false
	}
	return deferredValue(id).usesCurrent
}

func fadeDeferredColor(c Color, alpha float32) Color {
	id := uint32(c >> 32)
	if id == 0 || alpha >= 1 {
		return c
	}
	op := math.Float32frombits(uint32(c))
	if alpha <= 0 || alpha != alpha {
		op = 0
	} else {
		op *= alpha
		if op == 0 {
			op = 0
		}
	}
	return packDeferredColor(id, op)
}

// ResolveColor evaluates c against text color current and palette lookup pal
// and returns the literal 32-bit RGBA Color. Concrete colors are returned
// unchanged.
func ResolveColor(c, current Color, pal ColorLookup) Color {
	id := uint32(c >> 32)
	if id == 0 {
		return c
	}
	var out Color
	if id == deferredCurrentID {
		out = current
	} else if id >= deferredRoleBase && id < deferredRoleBase+deferredRoleCount {
		if pal != nil {
			out = pal.LookupColorRole(uint8(id-deferredRoleBase+uint32(PaletteRoleBackground)), "")
		}
	} else {
		v := deferredValue(id)
		switch v.kind {
		case deferredCurrent:
			out = current
		case deferredRole:
			if pal != nil {
				out = pal.LookupColorRole(v.role, v.name)
			}
		case deferredMix:
			a, b := ResolveColor(v.a, current, pal), ResolveColor(v.b, current, pal)
			out = mixScaled(a, b, v.t, v.scale, v.space)
		case deferredSetAlpha:
			a := ResolveColor(v.a, current, pal)
			out = Color(uint32(a)&^0xff | uint32(float32(v.t*255)+0.5))
		case deferredOver:
			a, b := ResolveColor(v.a, current, pal), ResolveColor(v.b, current, pal)
			out = a.Over(b)
		default:
			return 0
		}
	}
	if uint32(c) == deferredOpaqueBits {
		return out
	}
	return fadeColor(out, math.Float32frombits(uint32(c)))
}

func mixScaled(a, b Color, t, scale float32, space ColorSpace) Color {
	c := MixColors(a, b, t, space)
	if scale >= 1 {
		return c
	}
	r, g, bl, al := c.Components()
	return PackColor([4]float64{r, g, bl, al * float64(scale)})
}

func fadeColor(c Color, a float32) Color {
	if a >= 1 {
		return c
	}
	if a <= 0 || a != a {
		return Color(uint32(c) &^ 0xff)
	}
	alpha := float32(float32(c&0xff) * a)
	return Color(uint32(c)&^0xff | uint32(alpha+0.5))
}
