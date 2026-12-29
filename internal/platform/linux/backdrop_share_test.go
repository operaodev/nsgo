//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestCopyBackdropSubRectSwizzlesBGRAToRGBA(t *testing.T) {
	const tw, th = 4, 3
	// Premultiplied BGRA source: pixel (x, y) has B=10*x+1, G=10*y+2, R=100+x+y*10, A=255.
	src := make([]byte, tw*th*4)
	for y := range th {
		for x := range tw {
			i := (y*tw + x) * 4
			src[i+0] = byte(10*x + 1)
			src[i+1] = byte(10*y + 2)
			src[i+2] = byte(100 + x + y*10)
			src[i+3] = 255
		}
	}
	var pic glPicture
	if !copyBackdropSubRect(&pic, src, tw, th, 1, 1, 2, 2) {
		t.Fatal("copyBackdropSubRect returned false for valid sub-rect")
	}
	if pic.w != 2 || pic.h != 2 || !pic.fresh {
		t.Fatalf("pic = (%dx%d, fresh=%v), want (2x2, fresh=true)", pic.w, pic.h, pic.fresh)
	}
	for row := range 2 {
		for col := range 2 {
			sx, sy := 1+col, 1+row
			got := pic.pix[(row*2+col)*4 : (row*2+col)*4+4]
			wantR := byte(100 + sx + sy*10)
			wantG := byte(10*sy + 2)
			wantB := byte(10*sx + 1)
			if got[0] != wantR || got[1] != wantG || got[2] != wantB || got[3] != 255 {
				t.Fatalf("pixel (%d,%d) = %v, want RGBA [%d %d %d 255]", col, row, got, wantR, wantG, wantB)
			}
		}
	}
	if copyBackdropSubRect(&pic, src, tw, th, 3, 1, 2, 2) {
		t.Fatal("expected out-of-bounds sub-rect to return false")
	}
}

func TestKeepShareableBackdropsAndMultiStopState(t *testing.T) {
	// The views' widgets are made up, so GTK must not see them.
	areaError, widgetScale := gtkGLAreaGetError, gtkWidgetGetScaleFactor
	gtkGLAreaGetError = func(uintptr) uintptr { return 0 }
	gtkWidgetGetScaleFactor = func(uintptr) int32 { return 1 }
	t.Cleanup(func() { gtkGLAreaGetError, gtkWidgetGetScaleFactor = areaError, widgetScale })

	prog := &driver.ShaderProgram{}
	makeBackdropFX := func(ov float64) *effect {
		return &effect{
			shader: &driver.Shader{
				Program:  prog,
				Role:     driver.ShaderEffect,
				Pictures: driver.PictureBackdrop,
				Overflow: ov,
			},
			gl:    &glShaderView{area: 1},
			stale: true,
		}
	}

	rootStyle := driver.DefaultViewStyle
	root := &view{id: 1, widget: 100, style: &rootStyle, frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 300}}}

	wrap1 := &view{id: 2, widget: 101, parent: root, style: &rootStyle, frame: driver.Bounds{Origin: driver.Point{X: 10, Y: 20}, Size: driver.Size{Width: 60, Height: 40}}}
	host1 := &view{id: 3, widget: 102, parent: wrap1, style: &rootStyle, frame: driver.Bounds{Size: driver.Size{Width: 60, Height: 40}}, fx: makeBackdropFX(0)}
	host1.fx.host = host1
	wrap1.children = []*view{host1}

	wrap2 := &view{id: 4, widget: 103, parent: root, style: &rootStyle, frame: driver.Bounds{Origin: driver.Point{X: 80, Y: 20}, Size: driver.Size{Width: 60, Height: 40}}}
	host2 := &view{id: 5, widget: 104, parent: wrap2, style: &rootStyle, frame: driver.Bounds{Size: driver.Size{Width: 60, Height: 40}}, fx: makeBackdropFX(0)}
	host2.fx.host = host2
	wrap2.children = []*view{host2}

	// Far host exceeds 2x area slack relative to host1+host2.
	hostFar := &view{id: 6, widget: 105, parent: root, style: &rootStyle, frame: driver.Bounds{Origin: driver.Point{X: 320, Y: 240}, Size: driver.Size{Width: 40, Height: 40}}, fx: makeBackdropFX(0)}
	hostFar.fx.host = hostFar

	// Rotated host must not be a pure-translation backdrop candidate.
	rotStyle := driver.DefaultViewStyle
	rotStyle.Transform.Rotate = 30
	hostRot := &view{id: 7, widget: 106, parent: root, style: &rotStyle, frame: driver.Bounds{Origin: driver.Point{X: 150, Y: 20}, Size: driver.Size{Width: 60, Height: 40}}, fx: makeBackdropFX(0)}
	hostRot.fx.host = hostRot

	root.children = []*view{wrap1, wrap2, hostFar, hostRot}

	w := &window{
		surface: 999,
		root:    root.id,
		views:   []*view{nil, root, wrap1, host1, wrap2, host2, hostFar, hostRot},
		effects: map[*view]bool{host1: true, host2: true, hostFar: true, hostRot: true},
	}

	if _, _, ok := w.backdropHostCandidate(hostRot); ok {
		t.Fatal("rotated host should fall back to individual matrix-inverted capture")
	}
	_, rd1, ok1 := w.backdropHostCandidate(host1)
	_, rd2, ok2 := w.backdropHostCandidate(host2)
	_, rdFar, okFar := w.backdropHostCandidate(hostFar)
	if !ok1 || !ok2 || !okFar {
		t.Fatalf("expected pure-translation candidates: ok1=%v ok2=%v okFar=%v", ok1, ok2, okFar)
	}
	areas := []driver.BackdropArea{rd1.area, rd2.area, rdFar.area}
	clusters := driver.ClusterBackdrops(areas, 1, 4096)
	if len(clusters) != 1 || len(clusters[0]) != 2 || clusters[0][0] != 0 || clusters[0][1] != 1 {
		t.Fatalf("ClusterBackdrops = %v, want [[0 1]]", clusters)
	}
	kept := w.keepShareableBackdrops([]backdropReader{rd1, rd2})
	if len(kept) != 2 {
		t.Fatalf("keepShareableBackdrops kept %d readers, want 2", len(kept))
	}

	// Insert an intervening banner after wrap1 that overlaps host1, plus a third
	// non-overlapping host3 after host2: host1 must be pruned so it does not capture
	// the front banner, while {host2, host3} still share a cluster.
	banner := &view{id: 8, widget: 107, parent: root, style: &rootStyle, frame: driver.Bounds{Origin: driver.Point{X: 0, Y: 0}, Size: driver.Size{Width: 75, Height: 70}}}
	host3 := &view{id: 9, widget: 108, parent: root, style: &rootStyle, frame: driver.Bounds{Origin: driver.Point{X: 150, Y: 20}, Size: driver.Size{Width: 60, Height: 40}}, fx: makeBackdropFX(0)}
	host3.fx.host = host3
	root.children = []*view{wrap1, banner, wrap2, host3}
	w.views = append(w.views, banner, host3)
	w.effects[host3] = true

	_, rd1, _ = w.backdropHostCandidate(host1)
	_, rd2, _ = w.backdropHostCandidate(host2)
	_, rd3, ok3 := w.backdropHostCandidate(host3)
	if !ok3 {
		t.Fatal("expected host3 candidate")
	}
	keptWithBanner := w.keepShareableBackdrops([]backdropReader{rd1, rd2, rd3})
	if len(keptWithBanner) != 2 || keptWithBanner[0].host != host2 || keptWithBanner[1].host != host3 {
		t.Fatalf("keepShareableBackdrops with intervening banner = %v, want [host2, host3]", keptWithBanner)
	}

	// Verify multi-target hitBackdropStop stops wrapper branches independently and
	// marks backdropStopped only once the final target host is reached.
	w.backdropStop = host1
	w.backdropTargets = map[*view]bool{host1: true, host2: true}
	w.backdropSubtree = map[*view]int{root: 2, wrap1: 1, wrap2: 1}
	w.backdropStopped = false

	if !w.isBackdropAncestor(root) || !w.isBackdropAncestor(wrap1) || !w.isBackdropAncestor(wrap2) {
		t.Fatal("expected root, wrap1 and wrap2 to be backdrop ancestors initially")
	}
	hit, wrap1Done := w.hitBackdropStop(wrap1, host1)
	if !hit || !wrap1Done || w.backdropStopped {
		t.Fatalf("after host1: hit=%v wrap1Done=%v stopped=%v, want true true false", hit, wrap1Done, w.backdropStopped)
	}
	if w.isBackdropAncestor(wrap1) || !w.isBackdropAncestor(root) || !w.isBackdropAncestor(wrap2) {
		t.Fatal("wrap1 should be done while root and wrap2 still have unreached host2")
	}
	hit, wrap2Done := w.hitBackdropStop(wrap2, host2)
	if !hit || !wrap2Done || !w.backdropStopped {
		t.Fatalf("after host2: hit=%v wrap2Done=%v stopped=%v, want true true true", hit, wrap2Done, w.backdropStopped)
	}
}

// TestShaderBackdropsShareOneRender opens a window with two backdrop-reading
// effects side by side over a red and a blue half: they show their own part of
// what is behind them, together render it once each time it changes, and each
// once on its own as soon as they overlap.
func TestShaderBackdropsShareOneRender(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	prog := core.MustCompileWGSL(`
fn shade(uv: vec2f) -> vec4f {
	let b = sample_backdrop(uv);
	return vec4f(b.b, b.g, b.r, b.a);
}
`)
	title := "nsgo-native-" + t.Name()
	var scope *core.Scope
	var left *core.Signal[driver.Color]
	var second *core.Signal[driver.Points]
	app := func(cx *core.Scope) core.Node {
		scope = cx
		cx.SetTitle(title)
		left = core.NewSignal(cx, driver.RGB(0xff0000))
		second = core.NewSignal(cx, driver.Points(110))
		box := func(x, y, w, h driver.Points) core.Style {
			return core.Style{Position: core.Absolute, Left: driver.Pt(x), Top: driver.Pt(y), Width: driver.Pt(w), Height: driver.Pt(h)}
		}
		half := func(x driver.Points, c func() driver.Color) core.Node {
			return core.View{StyleFunc: func() core.Style {
				s := box(x, 0, 100, 100)
				s.Background = c()
				return s
			}}
		}
		return core.View{Style: core.Style{Width: driver.Pt(200), Height: driver.Pt(100)}, Children: []core.Node{
			half(0, left.Get),
			half(100, func() driver.Color { return driver.RGB(0x0000ff) }),
			core.View{Style: box(10, 10, 90, 80), Children: []core.Node{
				core.ShaderEffect{Program: prog, Style: box(10, 10, 80, 60)},
			}},
			core.ShaderEffect{Program: prog, StyleFunc: func() core.Style { return box(second.Get(), 20, 80, 60) }},
		}}
	}
	w := startTestWindow(t, app, Options{Title: title, Width: 200, Height: 100})
	waitForTitle(t, w, title)
	shows := func(what string, b, g, r byte) {
		t.Helper()
		near := func(x, y byte) bool { return absDiff(x, y) < 0x10 }
		waitPixels(t, w, what, func(p pixels) bool {
			first, other := p.at(60, 50), p.at(150, 50)
			return near(first[0], b) && near(first[1], g) && near(first[2], r) && near(other[2], 0xff) && near(other[0], 0)
		})
	}
	shows("the first effect blue over red, the second red over blue", 0xff, 0, 0)

	// renders has every effect read its backdrop again and counts the renders that takes.
	renders := func() uint64 {
		t.Helper()
		var before, n uint64
		time.Sleep(200 * time.Millisecond)
		w.onLoop(t, func() {
			before = w.backdropRenderCount
			w.staleEffects()
		})
		time.Sleep(400 * time.Millisecond)
		w.onLoop(t, func() { n = w.backdropRenderCount - before })
		return n
	}
	if n := renders(); n != 1 {
		t.Errorf("two effects side by side took %d backdrop renders, want 1", n)
	}
	scope.Post(func() { left.Set(driver.RGB(0x00ff00)) })
	shows("the first effect green over green", 0, 0xff, 0)
	scope.Post(func() { second.Set(80) })
	waitPixels(t, w, "the second effect over the first", func(p pixels) bool { px := p.at(90, 50); return px[1] > 0xf0 })
	if n := renders(); n != 2 {
		t.Errorf("two overlapping effects took %d backdrop renders, want 2", n)
	}
}
