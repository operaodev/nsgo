//go:build ios && !tvos && nsgotest

package ios

import (
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

func compactNavBehind(sp *splitView) uint32 {
	v := sp.compactNav.Send(sel("viewIfLoaded"))
	if v == 0 {
		return 0
	}
	bg := v.Send(sel("backgroundColor"))
	if bg == 0 {
		return 0
	}
	var c [4]float64
	bg.Send(sel("getRed:green:blue:alpha:"), &c[0], &c[1], &c[2], &c[3])
	var out uint32
	for _, part := range c {
		out = out<<8 | uint32(part*255+0.5)
	}
	return out
}

// CollapsedSplitBackdropFollowsColumn is a case of TestSplitViewCollapsesIntoOneStack: compactNav's backdrop takes the arriving column's color while the columns slide.
func CollapsedSplitBackdropFollowsColumn(t *testing.T) {
	apple.OnMainSync(func() {
		const (
			sidebarHex   = 0x182028
			contentHex   = 0x1f201f
			detailHex    = 0x2c343c
			recoloredHex = 0x485868
		)
		vp := driver.Bounds{Size: driver.Size{Width: 390, Height: 844}}

		host := objc.ID(apple.Class("UIView")).Send(selNew)
		defer host.Send(selRelease)
		s := &surface{
			native: host,
			navs:   map[*view]*navStack{},
		}
		makeView := func(id driver.NodeID, bg driver.Color) *view {
			native := objc.ID(apple.Class("UIView")).Send(selNew)
			st := driver.DefaultViewStyle
			st.Background = bg
			v := &view{
				surface: s,
				id:      id,
				kind:    driver.KindView,
				native:  native,
				frame:   vp,
				style:   &st,
				drawn:   &st,
				props:   &driver.ZeroViewProps,
			}
			for len(s.views) <= int(id) {
				s.views = append(s.views, nil)
			}
			s.views[id] = v
			return v
		}
		defer func() {
			for _, v := range s.views {
				if v != nil && v.native != 0 {
					v.native.Send(selRelease)
				}
			}
		}()

		// Column 0 (sidebar): unstyled box -> navStack -> screen with sidebarHex.
		sidebarBox := makeView(1, 0)
		sidebarStackView := makeView(2, 0)
		sidebarScreen := makeView(3, driver.RGB(sidebarHex))
		sidebarScreen.bar = &navBar{}
		sidebarBox.kids = []*view{sidebarStackView}
		s.navs[sidebarStackView] = &navStack{
			s:       s,
			view:    sidebarStackView,
			screens: []*view{sidebarScreen},
			shown:   sidebarScreen,
		}

		// Column 1 (content): styled column box (as ui.SplitView sets ContentStyle) with a transparent screen.
		contentBox := makeView(4, driver.RGB(contentHex))
		contentStackView := makeView(5, 0)
		contentScreen := makeView(6, driver.Transparent)
		contentScreen.bar = &navBar{}
		contentBox.kids = []*view{contentStackView}
		s.navs[contentStackView] = &navStack{
			s:       s,
			view:    contentStackView,
			screens: []*view{contentScreen},
			shown:   contentScreen,
		}

		// Column 2 (detail): unstyled box -> navStack -> unstyled screen -> covering child with detailHex.
		detailBox := makeView(7, 0)
		detailStackView := makeView(8, 0)
		detailScreen := makeView(9, 0)
		detailScreen.bar = &navBar{}
		detailChild := makeView(10, driver.RGB(detailHex))
		detailScreen.kids = []*view{detailChild}
		detailBox.kids = []*view{detailStackView}
		s.navs[detailStackView] = &navStack{
			s:       s,
			view:    detailStackView,
			screens: []*view{detailScreen},
			shown:   detailScreen,
		}

		cx := driver.NewNativeContext(func(string, any) {}, func(driver.Size) {})
		sp := newSplitView(s, cx).(*splitView)
		defer sp.Close()

		s.inBatch = true
		sp.SetProp("sidebar", driver.NodeID(1))
		sp.SetProp("content", driver.NodeID(4))
		sp.SetProp("detail", driver.NodeID(7))
		sp.SetProp("compact", true)
		s.inBatch = false
		sp.dirty = false

		// Any color of its own stands in for what UIKit may give compactNav.
		const own = 0x99887766
		sp.collapsed = true
		sp.compactNav.Send(sel("view")).Send(sel("setBackgroundColor:"), uiColor(driver.Color(own)))

		// Sliding to detail fills compactNav with detailChild's opaque color.
		sp.beginCompactSlide(2)
		sp.compactSyncing = false
		if got, want := compactNavBehind(sp), uint32(detailHex<<8|0xff); got != want {
			t.Fatalf("sliding to detail = %08x, want %08x", got, want)
		}

		// Mid-slide style/appearance change updates compactNav's backdrop dynamically via settleSplits.
		recolored := driver.DefaultViewStyle
		recolored.Background = driver.RGB(recoloredHex)
		detailChild.style = &recolored
		s.settleSplits()
		if got, want := compactNavBehind(sp), uint32(recoloredHex<<8|0xff); got != want {
			t.Fatalf("recolored mid-slide = %08x, want %08x", got, want)
		}

		// An older transition generation settling does not clear a newer slide.
		firstGen := sp.compactGen
		sp.beginCompactSlide(1)
		sp.compactSyncing = false
		sp.settleCompact(firstGen)
		if got, want := compactNavBehind(sp), uint32(contentHex<<8|0xff); got != want {
			t.Fatalf("sliding to styled content box after stale settle = %08x, want %08x", got, want)
		}

		// Sliding back to sidebar fills with sidebarScreen's background, and settling restores compactNav's own.
		sp.beginCompactSlide(0)
		sp.compactSyncing = false
		if got, want := compactNavBehind(sp), uint32(sidebarHex<<8|0xff); got != want {
			t.Fatalf("sliding to sidebar = %08x, want %08x", got, want)
		}
		sp.settleCompact(sp.compactGen)
		if got := compactNavBehind(sp); got != own {
			t.Fatalf("resting backdrop after settle = %08x, want %08x", got, uint32(own))
		}

		// A see-through column leaves compactNav's own background even while sliding.
		clearStyle := driver.DefaultViewStyle
		sidebarScreen.style = &clearStyle
		sp.beginCompactSlide(0)
		sp.compactSyncing = false
		if got := compactNavBehind(sp); got != own {
			t.Fatalf("sliding to see-through column = %08x, want %08x", got, uint32(own))
		}
		sp.restCompact()
	})
}
