//go:build !race

package core

import (
	"fmt"
	"image"
	"testing"
)

// TestCommitAllocationRegressions guards against reintroducing per-commit heap
// escapes in emitParts (ImageConfig, ScrollConfig, clean subtree shifts, and
// CheckCommits verification passes). Excluded under -race because sync.Pool
// intentionally drops entries under the race detector.
func TestCommitAllocationRegressions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping alloc checks in short mode")
	}
	iconPix := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iconSrc := ImageSource{Pixels: iconPix, Frozen: true, Size: Size{Width: 16, Height: 16}}

	t.Run("ImageSpriteTickCommitShared", func(t *testing.T) {
		var frame *Signal[int]
		_, tree := newPerfTestTree(t, Size{Width: 400, Height: 300}, false, func(cx *Scope) Node {
			frame = NewSignal(cx, 0)
			return View{
				Style: Style{Width: Pt(32), Height: Pt(32), Overflow: Hidden},
				Children: []Node{
					Image{
						Source: iconSrc,
						Style:  Style{Position: Absolute, Top: Pt(0), Width: Pt(128), Height: Pt(32)},
						StyleFunc: func() Style {
							return Style{Left: Pct(-float32(frame.Get()%4) * 100)}
						},
					},
				},
			}
		})
		for i := range 8 {
			frame.Set(i + 1)
			tree.CommitShared()
		}
		step := 10
		allocs := testing.AllocsPerRun(50, func() {
			step++
			frame.Set(step)
			tree.CommitShared()
		})
		if allocs > 0 {
			t.Fatalf("ImageSpriteTick CommitShared allocs/op = %.1f, want 0", allocs)
		}
	})

	t.Run("CleanSubtreeMixedShiftCommitShared", func(t *testing.T) {
		var spacerH *Signal[Points]
		_, tree := newPerfTestTree(t, Size{Width: 800, Height: 2400}, false, func(cx *Scope) Node {
			spacerH = NewSignal(cx, Points(10))
			kids := make([]Node, 0, 51)
			kids = append(kids, View{StyleFunc: func() Style { return Style{Height: Pt(spacerH.Get())} }})
			for i := range 10 {
				kids = append(kids,
					View{Style: Style{Height: Pt(16), Background: RGB(0x223344)}},
					Text{Content: fmt.Sprintf("t%d", i), Style: Style{Height: Pt(16), FontSize: 12}},
					Image{Source: iconSrc, Style: Style{Width: Pt(16), Height: Pt(16)}},
					Scroll{Style: Style{Height: Pt(16)}, Children: []Node{View{Style: Style{Height: Pt(32)}}}},
					Canvas{Style: Style{Width: Pt(32), Height: Pt(16)}, Draw: func(d *Drawing, sz Size) {
						d.SetFillColor(RGB(0x445566)).FillRect(0, 0, float32(sz.Width), float32(sz.Height))
					}},
				)
			}
			return View{Style: Style{Width: Pt(800)}, Children: kids}
		})
		for i := range 4 {
			spacerH.Set(Points(10 + i%2))
			tree.CommitShared()
		}
		step := 0
		allocs := testing.AllocsPerRun(30, func() {
			step++
			spacerH.Set(Points(10 + step%2))
			tree.CommitShared()
		})
		if allocs > 1 {
			t.Fatalf("CleanSubtreeMixedShift CommitShared allocs/op = %.1f, want <= 1", allocs)
		}
	})

	t.Run("CheckCommitsMixedTreeNoImageScrollHeapEscapes", func(t *testing.T) {
		var tick *Signal[int]
		_, tree := newPerfTestTree(t, Size{Width: 800, Height: 1200}, true, func(cx *Scope) Node {
			tick = NewSignal(cx, 0)
			rows := make([]Node, 40)
			for i := range rows {
				var first Node
				if i == 0 {
					first = View{
						Style: Style{Width: Pt(20), Height: Pt(20)},
						StyleFunc: func() Style {
							return Style{Background: RGB(uint32(0x336600 + tick.Get()%256))}
						},
					}
				} else {
					first = View{Style: Style{Width: Pt(20), Height: Pt(20), Background: RGB(0x3366ff)}}
				}
				rows[i] = View{
					Style: Style{Direction: Row, Height: Pt(24)},
					Children: []Node{
						first,
						Image{Source: iconSrc, Style: Style{Width: Pt(16), Height: Pt(16)}},
						Text{Content: fmt.Sprintf("row %d", i), Style: Style{FontSize: 13}},
					},
				}
			}
			return Scroll{Style: Style{FlexGrow: 1}, Children: rows}
		})
		for i := range 4 {
			tick.Set(i + 1)
			tree.Commit()
		}
		step := 10
		allocs := testing.AllocsPerRun(20, func() {
			step++
			tick.Set(step)
			tree.Commit()
		})
		if allocs > 5 {
			t.Fatalf("CheckCommits mixed tree allocs/op = %.1f, want <= 5 (was 44+ before escape fix)", allocs)
		}
	})
}
