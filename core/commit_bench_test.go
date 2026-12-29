package core

import (
	"fmt"
	"image"
	"testing"
	"time"
)

func benchTreeChecked(b *testing.B, size Size, checkCommits bool, app func(cx *Scope) Node) *Tree {
	b.Helper()
	root := NewRoot(RootOptions{
		CheckCommits: checkCommits,
		Post:         func(func()) {},
		Clock:        NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	b.Cleanup(root.Dispose)
	tree := NewTree(root, ApproxTextEngine{})
	tree.Resize(size, Geometry{})
	tree.Mount(app)
	tree.Commit()
	return tree
}

// BenchmarkCommitImageSpriteTick benchmarks a high-frequency core.Image
// StyleFunc tick (sprite-sheet frame clip animation shifting Left: Pct(...)).
func BenchmarkCommitImageSpriteTick(b *testing.B) {
	var frame *Signal[int]
	sprite := image.NewRGBA(image.Rect(0, 0, 256, 32))
	src := ImageSource{Pixels: sprite, Frozen: true, Size: Size{Width: 256, Height: 32}}
	tree := benchTreeChecked(b, Size{Width: 400, Height: 300}, false, func(cx *Scope) Node {
		frame = NewSignal(cx, 0)
		return View{
			Style: Style{Width: Pt(32), Height: Pt(32), Overflow: Hidden},
			Children: []Node{
				Image{
					Source: src,
					Style:  Style{Position: Absolute, Top: Pt(0), Width: Pt(256), Height: Pt(32)},
					StyleFunc: func() Style {
						return Style{Left: Pct(-float32(frame.Get()%8) * 100)}
					},
				},
			},
		}
	})
	commitEach(b, tree, func(i int) { frame.Set(i + 1) })
}

// BenchmarkCommitImageSourceTick benchmarks a high-frequency core.Image
// SourceFunc tick bumping ImageSource.Version (as video / canvas frame ticks do).
func BenchmarkCommitImageSourceTick(b *testing.B) {
	var ver *Signal[uint64]
	pix := image.NewRGBA(image.Rect(0, 0, 16, 16))
	tree := benchTreeChecked(b, Size{Width: 400, Height: 300}, false, func(cx *Scope) Node {
		ver = NewSignal(cx, uint64(1))
		return View{
			Style: Style{Width: Pt(160), Height: Pt(120)},
			Children: []Node{
				Image{
					Style: Style{Width: Pt(160), Height: Pt(120)},
					SourceFunc: func() ImageSource {
						return ImageSource{
							Pixels:  pix,
							Frozen:  true,
							Version: ver.Get(),
							Size:    Size{Width: 160, Height: 120},
						}
					},
				},
			},
		}
	})
	commitEach(b, tree, func(i int) { ver.Set(uint64(i + 2)) })
}

// BenchmarkCommitIncrementalTree400 benchmarks incremental commits on a ~400-node
// mixed UI tree (View, Text, Image, Scroll, Canvas) updating a small subset of nodes.
func BenchmarkCommitIncrementalTree400(b *testing.B) {
	iconPix := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iconSrc := ImageSource{Pixels: iconPix, Frozen: true, Size: Size{Width: 16, Height: 16}}

	buildTree := func(b *testing.B) (*Tree, *Scope, *Signal[int], *Signal[int], *Signal[uint64], *Signal[int]) {
		var root *Scope
		var textTick, styleTick, canvasTick *Signal[int]
		var imgVer *Signal[uint64]
		tree := benchTreeChecked(b, Size{Width: 960, Height: 720}, false, func(cx *Scope) Node {
			root = cx
			textTick = NewSignal(cx, 0)
			styleTick = NewSignal(cx, 0)
			imgVer = NewSignal(cx, uint64(1))
			canvasTick = NewSignal(cx, 0)

			// 80 rows * 5 nodes/row ~= 400 nodes across View, Text, Image, Canvas inside Scroll.
			rows := make([]Node, 80)
			for i := range rows {
				idx := i
				var label Node
				if idx < 4 {
					label = Text{
						ContentFunc: func() string { return fmt.Sprintf("item %d (%d)", idx, textTick.Get()) },
						Style:       Style{FontSize: 13},
					}
				} else {
					label = Text{Content: fmt.Sprintf("item %d", idx), Style: Style{FontSize: 13}}
				}
				var badge Node
				if idx < 2 {
					badge = View{
						Style: Style{Width: Pt(14), Height: Pt(14), CornerRadius: 4},
						StyleFunc: func() Style {
							return Style{Background: RGB(uint32(0x224466 + (styleTick.Get()+idx)%64))}
						},
					}
				} else {
					badge = View{Style: Style{Width: Pt(14), Height: Pt(14), CornerRadius: 4, Background: RGB(0x224466)}}
				}
				var thumb Node
				if idx == 0 {
					thumb = Image{
						Style: Style{Width: Pt(16), Height: Pt(16)},
						SourceFunc: func() ImageSource {
							return ImageSource{Pixels: iconPix, Frozen: true, Version: imgVer.Get(), Size: Size{Width: 16, Height: 16}}
						},
					}
				} else {
					thumb = Image{Source: iconSrc, Style: Style{Width: Pt(16), Height: Pt(16)}}
				}
				var spark Node
				if idx == 0 {
					spark = Canvas{
						Style: Style{Width: Pt(40), Height: Pt(16)},
						Draw: func(d *Drawing, sz Size) {
							v := float32(canvasTick.Get()%12 + 2)
							d.SetFillColor(RGB(0x3366ff)).FillRect(0, float32(sz.Height)-v, float32(sz.Width), v)
						},
					}
				} else {
					spark = Canvas{
						Style: Style{Width: Pt(40), Height: Pt(16)},
						Draw: func(d *Drawing, sz Size) {
							d.SetFillColor(RGB(0x8899aa)).FillRect(0, 0, float32(sz.Width), float32(sz.Height))
						},
					}
				}
				rows[i] = View{
					Style:    Style{Direction: Row, AlignItems: AlignCenter, Height: Pt(28), Padding: All(4), Gap: 8},
					Children: []Node{badge, thumb, label, spark},
				}
			}
			return Scroll{
				Style:    Style{FlexGrow: 1},
				Children: rows,
			}
		})
		return tree, root, textTick, styleTick, imgVer, canvasTick
	}

	b.Run("Mixed8Nodes", func(b *testing.B) {
		tree, root, textTick, styleTick, imgVer, canvasTick := buildTree(b)
		commitEach(b, tree, func(i int) {
			root.Batch(func() {
				textTick.Set(i + 1)
				styleTick.Set(i + 1)
				imgVer.Set(uint64(i + 2))
				canvasTick.Set(i + 1)
			})
		})
	})

	b.Run("SingleStyleNode", func(b *testing.B) {
		tree, _, _, styleTick, _, _ := buildTree(b)
		commitEach(b, tree, func(i int) {
			styleTick.Set(i + 1)
		})
	})

	b.Run("SingleImageNode", func(b *testing.B) {
		tree, _, _, _, imgVer, _ := buildTree(b)
		commitEach(b, tree, func(i int) {
			imgVer.Set(uint64(i + 2))
		})
	})
}

// BenchmarkCommitCleanSubtreeEmitParts benchmarks emitParts on clean nodes
// across mixed kinds (View, Text, Image, Scroll, Canvas) when a sibling header
// changes height by 1px, shifting child frames without modifying their own parts.
func BenchmarkCommitCleanSubtreeEmitParts(b *testing.B) {
	var spacerH *Signal[Points]
	iconPix := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iconSrc := ImageSource{Pixels: iconPix, Frozen: true, Size: Size{Width: 16, Height: 16}}

	tree := benchTreeChecked(b, Size{Width: 800, Height: 2400}, false, func(cx *Scope) Node {
		spacerH = NewSignal(cx, Points(10))
		kids := make([]Node, 0, 101)
		kids = append(kids, View{
			StyleFunc: func() Style { return Style{Height: Pt(spacerH.Get())} },
		})
		for i := range 20 {
			kids = append(kids,
				View{Style: Style{Height: Pt(16), Background: RGB(0x223344), CornerRadius: 4}},
				Text{Content: fmt.Sprintf("clean text %d", i), Style: Style{Height: Pt(16), FontSize: 12}},
				Image{Source: iconSrc, Style: Style{Width: Pt(16), Height: Pt(16)}},
				Scroll{Style: Style{Height: Pt(16)}, Children: []Node{
					View{Style: Style{Height: Pt(32)}},
				}},
				Canvas{
					Style: Style{Width: Pt(32), Height: Pt(16)},
					Draw: func(d *Drawing, sz Size) {
						d.SetFillColor(RGB(0x445566)).FillRect(0, 0, float32(sz.Width), float32(sz.Height))
					},
				},
			)
		}
		return View{Style: Style{Width: Pt(800)}, Children: kids}
	})

	commitEach(b, tree, func(i int) {
		spacerH.Set(Points(10 + (i % 2)))
	})
}

// BenchmarkCommitCheckCommit300 benchmarks commit with CheckCommits enabled
// (as nsgotest / -tags nsgocheck runs) on a 300-node mixed tree.
func BenchmarkCommitCheckCommit300(b *testing.B) {
	iconPix := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iconSrc := ImageSource{Pixels: iconPix, Frozen: true, Size: Size{Width: 16, Height: 16}}

	for _, layoutChange := range []bool{false, true} {
		name := "NoLayout"
		if layoutChange {
			name = "WithLayout"
		}
		b.Run(name, func(b *testing.B) {
			var tick *Signal[int]
			tree := benchTreeChecked(b, Size{Width: 800, Height: 1200}, true, func(cx *Scope) Node {
				tick = NewSignal(cx, 0)
				rows := make([]Node, 60)
				for i := range rows {
					var first Node
					if i == 0 {
						if layoutChange {
							first = View{
								StyleFunc: func() Style {
									return Style{Width: Pt(Points(20 + tick.Get()%10)), Height: Pt(20), Background: RGB(0x3366ff)}
								},
							}
						} else {
							first = View{
								Style: Style{Width: Pt(20), Height: Pt(20)},
								StyleFunc: func() Style {
									return Style{Background: RGB(uint32(0x336600 + tick.Get()%256))}
								},
							}
						}
					} else {
						first = View{Style: Style{Width: Pt(20), Height: Pt(20), Background: RGB(0x3366ff)}}
					}
					rows[i] = View{
						Style: Style{Direction: Row, Height: Pt(24), Padding: All(2), Gap: 6},
						Children: []Node{
							first,
							Image{Source: iconSrc, Style: Style{Width: Pt(16), Height: Pt(16)}},
							Text{Content: fmt.Sprintf("row %d", i), Style: Style{FontSize: 13}},
							Canvas{
								Style: Style{Width: Pt(24), Height: Pt(16)},
								Draw: func(d *Drawing, sz Size) {
									d.SetFillColor(RGB(0x556677)).FillRect(0, 0, float32(sz.Width), float32(sz.Height))
								},
							},
						},
					}
				}
				return Scroll{Style: Style{FlexGrow: 1}, Children: rows}
			})
			commitEach(b, tree, func(i int) { tick.Set(i + 1) })
		})
	}
}

// BenchmarkCommitGradientEffectsTree200 benchmarks steady-state updates on a
// 200-card tree where cards share Oklab gradients, box shadows, and conditional
// StyleFuncs.
func BenchmarkCommitGradientEffectsTree200(b *testing.B) {
	var selected *Signal[int]
	var pulse *Signal[int]
	cardGrad := LinearGradient(135, ColorAccent.WithAlpha(0.14), Transparent)
	cardShadow := []BoxShadow{{Offset: Point{Y: 2}, Blur: 8, Color: RGBA(0, 0.12)}}
	tree := benchTreeChecked(b, Size{Width: 800, Height: 1200}, false, func(cx *Scope) Node {
		selected = NewSignal(cx, 0)
		pulse = NewSignal(cx, 0)
		cards := make([]Node, 200)
		for i := range cards {
			idx := i
			cards[i] = View{
				Style: Style{
					Height:       Pt(40),
					CornerRadius: 8,
					Gradients:    []Gradient{cardGrad},
					Shadows:      cardShadow,
					Padding:      All(8),
				},
				StyleFunc: func() Style {
					if selected.Get() == idx {
						return Style{BorderWidth: 1, BorderColor: ColorAccent}
					}
					if idx < 20 && pulse.Get()&1 == 1 {
						return Style{Opacity: Alpha(0.95)}
					}
					return Style{}
				},
				Children: []Node{
					Text{Content: fmt.Sprintf("card %d", idx), Style: Style{FontSize: 13}},
				},
			}
		}
		return Scroll{Style: Style{FlexGrow: 1}, Children: cards}
	})
	commitEach(b, tree, func(i int) {
		selected.Set(i % 20)
		pulse.Set(i)
	})
}
