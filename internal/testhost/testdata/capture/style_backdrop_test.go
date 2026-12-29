package capture_test

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Shader effects side by side that read their backdrop share one picture of what is behind them on Android and Linux (#5411): each still shows its own part of it, follows it as it changes, and leaves out what lies over it.
func TestStyleShaderBackdropsSideBySide(t *testing.T) {
	if target := nsgotest.Target(); !strings.HasPrefix(target, "android") && !strings.HasPrefix(target, "linux") {
		t.Skip("holds the backdrops Android and Linux share")
	}
	swap := core.MustCompileWGSL(`
fn shade(uv: vec2f) -> vec4f {
	let b = sample_backdrop(uv);
	return vec4f(b.b, b.g, b.r, b.a);
}
`)
	var scope *core.Scope
	var left, right *core.Signal[core.Color]
	var cover *core.Signal[core.Points]
	at := func(x, y, w, h core.Points) core.Style {
		return core.Style{Position: core.Absolute, Left: core.Pt(x), Top: core.Pt(y), Width: core.Pt(w), Height: core.Pt(h)}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		left, right, cover = core.NewSignal(cx, styleRed), core.NewSignal(cx, styleBlue), core.NewSignal(cx, core.Points(160))
		fill := func(x, w core.Points, c *core.Signal[core.Color]) core.Node {
			return core.View{StyleFunc: func() core.Style {
				s := at(x, 0, w, 100)
				s.Background = c.Get()
				return s
			}}
		}
		reader := func(x, y core.Points) core.Node { return core.ShaderEffect{Program: swap, Style: at(x, y, 50, 40)} }
		return core.View{Style: core.Style{FlexGrow: 1, Background: core.RGB(0xffffff)}, Children: []core.Node{
			core.View{Style: at(40, 40, 180, 100), Children: []core.Node{
				fill(0, 60, left),
				fill(60, 120, right),
				// One reader is in a view of its own, half over each color.
				core.View{Style: at(20, 10, 60, 60), Children: []core.Node{reader(10, 10)}},
				core.View{StyleFunc: func() core.Style {
					s := at(cover.Get(), 25, 10, 20)
					s.Background = core.RGB(0x00ff00)
					return s
				}},
				reader(90, 20),
			}},
		}}
	}, nsgotest.Size(styleW, styleH))
	green := color.RGBA{0, 255, 0, 255}
	check := func(what string, change func(), left, right color.RGBA, coverAt float64) {
		t.Helper()
		var width core.Points
		app.Post(func() {
			change()
			width = scope.Env().Window().Width
		})
		app.Settle()
		// A capture reaches the shader a frame or two after the views it pictures.
		time.Sleep(500 * time.Millisecond)
		img := captureWindow(t, app, scope)
		s := stylePixels{img, float64(img.Bounds().Dx()) / float64(width)}
		s.want(t, what+": the first reader's left", 40, 50, left)
		s.want(t, what+": the first reader's right", 75, 55, right)
		s.want(t, what+": the second reader", 130, 50, right)
		s.want(t, what+": the green view", coverAt+5, 35, green)
	}
	check("at first", func() {}, pxBlue, pxRed, 160)
	check("the backdrop changed", func() { left.Set(styleBlue); right.Set(styleRed) }, pxRed, pxBlue, 160)
	// Over the first reader and behind the second, it shows in the second's picture alone.
	check("green over the first", func() { cover.Set(65) }, pxRed, pxBlue, 65)
	check("green behind the second", func() { cover.Set(100) }, pxRed, pxBlue, 100)
	check("green beside them again", func() { cover.Set(160) }, pxRed, pxBlue, 160)
}
