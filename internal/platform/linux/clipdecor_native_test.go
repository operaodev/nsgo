//go:build linux && !android

package linux

import (
	"image"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestClipKeepsOuterDecoration checks that a view that clips draws its own shadows and outline outside its box, as CSS does, while its content stays inside its corners. Hard shadows put the samples far from soft edges.
func TestClipKeepsOuterDecoration(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	const (
		left, top     = 40, 40
		width, height = 120, 80
	)
	child := func() core.Node {
		return core.View{Style: core.Style{Width: driver.Pt(180), Height: driver.Pt(140), FlexShrink: core.NoShrink, Background: driver.RGB(0xffff00)}}
	}
	yellow := image.NewRGBA(image.Rect(0, 0, 1, 1))
	yellow.Pix = []byte{255, 255, 0, 255}
	kinds := []struct {
		name string
		node func(core.Style) core.Node
	}{
		{"view", func(s core.Style) core.Node { return core.View{Style: s, Children: []core.Node{child()}} }},
		// GTK's picking enters a view that holds an editor.
		{"view with an editor", func(s core.Style) core.Node {
			return core.View{Style: s, Children: []core.Node{child(), core.Input{Style: core.Style{Position: core.Absolute,
				Left: driver.Pt(20), Top: driver.Pt(55), Width: driver.Pt(80), Height: driver.Pt(20)}}}}
		}},
		{"view with a blending child", func(s core.Style) core.Node {
			return core.View{Style: s, Children: []core.Node{child(), core.View{Style: core.Style{Position: core.Absolute,
				Left: driver.Pt(20), Top: driver.Pt(55), Width: driver.Pt(20), Height: driver.Pt(20),
				Background: driver.RGB(0x808080), BlendMode: core.BlendMultiply}}}}
		}},
		{"scroll", func(s core.Style) core.Node {
			return core.Scroll{Style: s, HideIndicator: true, Children: []core.Node{child()}}
		}},
		{"canvas", func(s core.Style) core.Node {
			return core.Canvas{Style: s, Draw: func(d *core.Drawing, _ core.Size) {
				d.SetFillColor(core.RGB(0xffff00)).FillRect(-40, -40, 200, 160)
			}}
		}},
		{"image", func(s core.Style) core.Node {
			return core.Image{Style: s, Source: core.ImageSource{Pixels: yellow}, ResizeMode: core.Stretch}
		}},
	}
	curves := []struct {
		name  string
		style func(*core.Style)
	}{
		{"round", func(*core.Style) {}},
		{"shaped", func(s *core.Style) {
			s.CornerRadii = core.Corners{TopLeft: 24, TopRight: 12, BottomRight: 32, BottomLeft: 8}
		}},
		{"continuous", func(s *core.Style) { s.BorderCurve = core.BorderCurveContinuous }},
	}
	for _, kind := range kinds {
		for _, curve := range curves {
			t.Run(kind.name+"/"+curve.name, func(t *testing.T) {
				title := "nsgo-native-" + t.Name()
				w := startTestWindow(t, func(cx *core.Scope) core.Node {
					cx.SetTitle(title)
					s := core.Style{Position: core.Absolute, Left: driver.Pt(left), Top: driver.Pt(top), Width: driver.Pt(width), Height: driver.Pt(height),
						Overflow: core.Hidden, Background: driver.RGB(0x0000ff), CornerRadius: 24,
						Shadows:      []core.BoxShadow{{Spread: 12, Color: driver.RGB(0xff0000)}},
						OutlineWidth: 4, OutlineOffset: 2, OutlineColor: driver.RGB(0x00ff00)}
					curve.style(&s)
					return core.View{Style: core.Style{FlexGrow: 1, Background: driver.RGB(0xffffff)}, Children: []core.Node{kind.node(s)}}
				}, Options{Title: title, Width: 200, Height: 160})
				waitForTitle(t, w, title)
				at := func(p pixels, x, y int) uint32 {
					c := p.at(left+x, top+y)
					return uint32(c[2])<<16 | uint32(c[1])<<8 | uint32(c[0])
				}
				p := waitPixels(t, w, "the clipped content", func(p pixels) bool { return at(p, 60, 40) == 0xffff00 })
				for _, c := range []struct {
					what string
					x, y int
					want uint32
				}{
					{"shadow left of the box", -9, 40, 0xff0000},
					{"shadow above the box", 60, -9, 0xff0000},
					{"shadow over what the content would reach right of the box", 129, 40, 0xff0000},
					{"shadow over what the content would reach below the box", 60, 89, 0xff0000},
					{"outline", -4, 40, 0x00ff00},
					{"shadow in the box's corner", 1, 1, 0xff0000},
					{"page past the shadow", -15, 40, 0xffffff},
				} {
					if got := at(p, c.x, c.y); got != c.want {
						t.Errorf("%s, at %d, %d = #%06x, want #%06x", c.what, c.x, c.y, got, c.want)
					}
				}
			})
		}
	}
}
