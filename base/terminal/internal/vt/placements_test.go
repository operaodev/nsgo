package vt

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// placementScreen is a terminal of 20 by 6 cells of 10 by 20 pixels, with what it answers.
type placementScreen struct {
	*testing.T
	term    *Terminal
	rs      *RenderState
	replies strings.Builder
}

func newPlacementScreen(t *testing.T) *placementScreen {
	loadLib(t)
	s := &placementScreen{T: t}
	var err error
	if s.term, err = NewTerminal(20, 6, Effects{WritePTY: func(p []byte) { s.replies.Write(p) }}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.term.Free)
	if err := s.term.Resize(20, 6, 10, 20); err != nil {
		t.Fatal(err)
	}
	s.term.SetImageLimit(1 << 20)
	if s.rs, err = NewRenderState(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.rs.Free)
	pixels := base64.StdEncoding.EncodeToString(make([]byte, 4*4*4))
	for id := 1; id <= 4; id++ {
		s.write("\x1b_Ga=t,f=32,s=4,v=4,i=%d,q=2;%s\x1b\\", id, pixels)
	}
	return s
}

func (s *placementScreen) write(format string, args ...any) {
	s.term.Write(fmt.Appendf(nil, format, args...))
}

// graphics sends a graphics command without a payload.
func (s *placementScreen) graphics(ctrl string) { s.write("\x1b_G%s\x1b\\", ctrl) }

// placeholders writes n cells of a row of image 1 at column x and row y.
func (s *placementScreen) placeholders(x, y, row, n int) {
	s.write("\x1b[%d;%dH\x1b[38;5;1m", y+1, x+1)
	for col := range n {
		s.write("%c%c%c", ImagePlaceholder, ImageDiacritics[row], ImageDiacritics[col])
	}
	s.write("\x1b[0m")
}

// shown returns the placements that show, but for virtual ones, as "image@column,row".
func (s *placementScreen) shown() string {
	s.Helper()
	if err := s.rs.Update(s.term); err != nil {
		s.Fatal(err)
	}
	var out []string
	for _, p := range s.rs.Placements(s.term) {
		if !p.Virtual && p.Visible {
			out = append(out, fmt.Sprintf("%d@%d,%d", p.ImageID, p.Col, p.Row))
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (s *placementScreen) want(what, want string) {
	s.Helper()
	if got := s.shown(); got != want {
		s.Errorf("%s: shown %q, want %q", what, got, want)
	}
}

// Placements relative to a virtual one are where the leftmost and the topmost of its placeholder cells are, and go with them.
func TestPlacementsRelativeToVirtual(t *testing.T) {
	s := newPlacementScreen(t)
	s.graphics("a=p,U=1,i=1,p=1,c=2,r=2,q=2")
	s.graphics("a=p,i=2,p=5,P=1,Q=1,H=2,V=1,c=3,r=1,X=4,Y=19,x=1,y=1,w=2,h=3,z=7,q=2")
	s.want("without placeholder cells", "")

	s.placeholders(3, 1, 0, 2)
	s.placeholders(3, 2, 1, 2)
	s.want("with them", "2@5,2")
	i := slices.IndexFunc(s.rs.Placements(s.term), func(p Placement) bool { return p.ImageID == 2 })
	p := s.rs.Placements(s.term)[i]
	want := Placement{
		ImageID: 2, ID: 5, Col: 5, Row: 2, Visible: true, XOffset: 4, YOffset: 19, Width: 26, Height: 1, Cols: 3, Rows: 1,
		SrcX: 1, SrcY: 1, SrcW: 2, SrcH: 3, Z: 7, ParamCols: 3, ParamRows: 1, ParamSrcX: 1, ParamSrcY: 1, ParamSrcW: 2, ParamSrcH: 3,
	}
	if p != want {
		t.Errorf("placement %+v, want %+v", p, want)
	}

	// Offsets stay within a cell that became smaller.
	if err := s.term.Resize(20, 6, 10, 15); err != nil {
		t.Fatal(err)
	}
	s.want("smaller cells", "2@5,2")

	// The column of one cell and the row of another.
	s.placeholders(8, 0, 0, 1)
	s.want("cells apart", "2@5,1")
	s.write("\x1b[H\x1b[2J")
	s.want("cells erased", "")
	s.placeholders(0, 4, 0, 2)
	s.want("cells written elsewhere", "2@2,5")
}

func TestPlacementsRelativeChain(t *testing.T) {
	s := newPlacementScreen(t)
	s.graphics("a=p,U=1,i=1,p=1,c=2,r=1,q=2")
	s.graphics("a=p,i=2,p=1,P=1,Q=1,H=3,V=2,c=1,r=1,q=2")
	s.graphics("a=p,i=3,p=1,P=2,Q=1,H=-1,V=-1,c=1,r=1,q=2")
	s.placeholders(4, 1, 0, 2)
	s.want("chain", "2@7,3 3@6,2")

	// One placed again with its ID moves those relative to it.
	s.graphics("a=p,i=2,p=1,P=1,Q=1,H=5,V=2,c=1,r=1,q=2")
	s.want("the middle moved", "2@9,3 3@8,2")

	// Neither a cycle, nor a missing parent, nor a virtual placement relative to another is taken.
	s.graphics("a=p,i=2,p=1,P=3,Q=1,c=1,r=1")
	s.graphics("a=p,i=4,p=1,P=9,Q=1,c=1,r=1")
	s.graphics("a=p,i=4,p=1,U=1,P=1,Q=1,c=1,r=1")
	for _, code := range []string{"ECYCLE", "ENOPARENT", "EINVAL"} {
		if !strings.Contains(s.replies.String(), code) {
			t.Errorf("no %s among %q", code, s.replies.String())
		}
	}
	s.want("after those", "2@9,3 3@8,2")

	// What is relative to a placement goes with it.
	s.graphics("a=d,d=i,i=2,p=1,q=2")
	s.want("the middle deleted", "")
}

func TestPlacementsRelativeDeleted(t *testing.T) {
	for _, test := range []struct{ name, ctrl, want string }{
		{"child", "a=d,d=i,i=2,p=1,q=2", "3@5,2"},
		{"virtual placement", "a=d,d=i,i=1,p=1,q=2", ""},
		{"virtual image", "a=d,d=I,i=1,q=2", ""},
		{"z", "a=d,d=z,z=4,q=2", "2@4,1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := newPlacementScreen(t)
			s.graphics("a=p,U=1,i=1,p=1,c=2,r=1,q=2")
			s.graphics("a=p,i=2,p=1,P=1,Q=1,H=1,c=1,r=1,q=2")
			s.graphics("a=p,i=3,p=1,P=1,Q=1,H=2,V=1,c=1,r=1,z=4,q=2")
			s.placeholders(3, 1, 0, 2)
			s.want("before", "2@4,1 3@5,2")
			s.graphics(test.ctrl)
			s.want("after", test.want)
		})
	}
}

// Placements hang over the edges of the screen, and go with the cells they are relative to once none of those are in the viewport.
func TestPlacementsRelativeScrolled(t *testing.T) {
	s := newPlacementScreen(t)
	s.graphics("a=p,U=1,i=1,p=1,c=2,r=2,q=2")
	s.graphics("a=p,i=2,p=1,P=1,Q=1,H=-2,V=-1,c=3,r=3,q=2")
	s.graphics("a=p,i=3,p=1,P=1,Q=1,H=-4,c=1,r=1,q=2") // never shows
	s.placeholders(1, 1, 0, 2)
	s.placeholders(1, 2, 1, 2)
	s.want("over the left edge", "2@-1,0")
	s.write("\x1b[6;1H\n")
	s.want("over the top edge", "2@-1,-1")
	s.write("\n")
	s.want("the first row of cells scrolled off", "2@-1,-1")
	s.write("\n")
	s.want("all scrolled off", "")
	s.term.ScrollToRow(0)
	s.want("scrolled back", "2@-1,0")
}

// Placements without an ID of their own are told apart, by where those are that are not relative to a virtual one, and by what they show.
func TestPlacementsRelativeWithoutID(t *testing.T) {
	s := newPlacementScreen(t)
	s.graphics("a=p,U=1,i=1,p=1,c=2,r=1,q=2")
	s.placeholders(3, 1, 0, 2)
	s.write("\x1b[1;11H")
	s.graphics("a=p,i=2,c=1,r=1,C=1,q=2")
	s.graphics("a=p,i=2,P=1,Q=1,H=1,c=1,r=1,q=2")
	s.graphics("a=p,i=2,P=1,Q=1,H=7,V=-1,c=1,r=1,q=2") // where the first is
	s.graphics("a=p,i=2,P=1,Q=1,V=2,X=3,q=2")
	s.graphics("a=p,i=2,P=1,Q=1,V=3,X=6,q=2")
	s.want("unnamed", "2@10,0 2@10,0 2@3,3 2@3,4 2@4,1")
	for _, p := range s.rs.Placements(s.term) {
		if p.ParamCols == 0 && !p.Virtual && p.XOffset != 3*(p.Row-2) {
			t.Errorf("the placement offset by %d is on row %d", p.XOffset, p.Row)
		}
	}
}
