package layout

import "testing"

func TestGridMultiSpanBatcherAndUnnamedGridNamedPlacement(t *testing.T) {
	// Multiple batches of spans (1, 2, 3) plus flexible track batch to exercise
	// gridItemBatcher.next across indexOffset advances.
	c1 := newLeaf(Style{Size: pxSize(40, 20)})
	c2 := newLeaf(Style{Size: pxSize(120, 20), GridColumn: Line[GridPlacement]{Start: GridLine(1), End: GridSpan(2)}})
	c3 := newLeaf(Style{Size: pxSize(210, 20), GridColumn: Line[GridPlacement]{Start: GridLine(1), End: GridSpan(3)}})
	c4 := newLeaf(Style{Size: pxSize(80, 20), GridColumn: Line[GridPlacement]{Start: GridLine(4), End: GridSpan(1)}})
	// Missing named line on a grid with zero named lines or areas (nil maps).
	c5 := newLeaf(Style{
		Size:       pxSize(50, 20),
		GridColumn: Line[GridPlacement]{Start: GridPlacement{Kind: PlacementLine, Name: "missing"}},
	})
	root := newNode(Style{
		Display: DisplayGrid,
		Size:    Size[Length]{Width: Px(500)},
		GridTemplateColumns: []GridTemplateComponent{
			{Track: Track(Auto)},
			{Track: Track(Auto)},
			{Track: Track(Auto)},
			{Track: Track(Fr(1))},
		},
		Gap: Size[Length]{Width: Px(10), Height: Px(10)},
	}, c1, c2, c3, c4, c5)

	computeLayout(root, definiteSpace(500))
	if got := c3.layout().Size.Width; got < 210 {
		t.Fatalf("span-3 item width = %v, want >= 210", got)
	}
	if got := c4.layout().Size.Width; got < 80 {
		t.Fatalf("flex-column item width = %v, want >= 80", got)
	}
	if got := c5.layout().Size.Width; got != 50 {
		t.Fatalf("missing-named-line item width = %v, want 50", got)
	}
}

func TestFlexAndBlockFastPathWithHiddenAndBubbledOof(t *testing.T) {
	for _, display := range []Display{DisplayFlex, DisplayBlock} {
		oof := newLeaf(Style{
			Position: PositionAbsolute,
			Inset:    Rect[Length]{Left: Px(7), Top: Px(9)},
			Size:     pxSize(20, 15),
		})
		inner := newNode(Style{Display: display, Size: pxSize(100, 40)}, oof)
		hidden := newLeaf(Style{Display: DisplayNone, Size: pxSize(50, 50)})
		root := newNode(Style{
			Display:  display,
			Position: PositionRelative,
			Size:     pxSize(200, 100),
		}, inner, hidden)

		computeLayout(root, definiteSpace(200))
		if got := oof.layout().Location; got != (Point[float32]{7, 9}) {
			t.Errorf("display %d: bubbled oof location = %v, want {7 9}", display, got)
		}
		if got := hidden.layout().Size; got != (Size[float32]{0, 0}) {
			t.Errorf("display %d: hidden size = %v, want {0 0}", display, got)
		}
		if len(root.state.Hoisted()) != 1 || root.state.Hoisted()[0] != Node(oof) {
			t.Errorf("display %d: hoisted = %v, want [oof]", display, root.state.Hoisted())
		}
	}
}

func TestStyleEqualPointerIdentityAndGridSlices(t *testing.T) {
	s := Style{
		Display: DisplayGrid,
		GridTemplateColumns: []GridTemplateComponent{
			{Track: Track(Fr(1))},
		},
	}
	if !s.Equal(&s) {
		t.Fatal("pointer-identical Style.Equal returned false")
	}
	other := s
	other.GridTemplateColumns = []GridTemplateComponent{{Track: Track(Fr(2))}}
	if s.Equal(&other) {
		t.Fatal("differing GridTemplateColumns compared equal")
	}
}

func TestAnswerInPackUnpackRoundTrip(t *testing.T) {
	inputs := []layoutInput{
		{},
		{
			knownDimensions:               Size[Opt]{Some(120.5), None},
			parentSize:                    Size[Opt]{Some(800), Some(600)},
			availableSpace:                Size[AvailableSpace]{Definite(400), MaxContentSpace},
			verticalMarginsAreCollapsible: Line[bool]{Start: true, End: false},
			knownDimensionsAreDefinite:    Size[bool]{Width: true, Height: false},
			runMode:                       computeSize,
			sizingMode:                    inherentSize,
			axis:                          requestHorizontal,
			ignoreSizeConstraints:         true,
		},
		{
			knownDimensions: Size[Opt]{None, Some(44)},
			availableSpace: Size[AvailableSpace]{
				Width:  AvailableSpace{Value: 300, Kind: SpaceDefinite, Fit: true, Max: Some(500)},
				Height: MinContentSpace,
			},
			verticalMarginsAreCollapsible: Line[bool]{Start: false, End: true},
			knownDimensionsAreDefinite:    Size[bool]{Width: false, Height: true},
			runMode:                       performLayout,
			sizingMode:                    contentSize,
			axis:                          requestBoth,
		},
	}
	for i, in := range inputs {
		got := packAnswerIn(&in).unpack()
		if got != in {
			t.Errorf("case %d: unpack(pack(%+v)) = %+v", i, in, got)
		}
	}
}

func TestTrackIntervalsInlineAndSpill(t *testing.T) {
	var ti trackIntervals
	if !ti.isEmpty() {
		t.Fatal("new trackIntervals should be empty")
	}
	ti.paint(0, 2, cellAutoPlaced)
	ti.paint(2, 4, cellAutoPlaced) // merges into [0,4)
	if len(ti.slice()) != 1 || ti.slice()[0] != (occupiedInterval{0, 4, cellAutoPlaced}) {
		t.Fatalf("after merge: %+v", ti.slice())
	}
	ti.paint(6, 8, cellAutoPlaced)
	ti.paint(10, 12, cellAutoPlaced)
	if len(ti.slice()) != 3 {
		t.Fatalf("after spill: len=%d, want 3", len(ti.slice()))
	}
	if ext, ok := ti.collisionExtent(5, 11); !ok || ext != 11 {
		t.Fatalf("collisionExtent(5,11) = (%d,%v), want (11,true)", ext, ok)
	}
	ti.paint(3, 11, cellAutoPlaced) // overlaps all 3 -> collapses back into 1 inline interval [0,12)
	if len(ti.slice()) != 1 || ti.slice()[0] != (occupiedInterval{0, 12, cellAutoPlaced}) {
		t.Fatalf("after overlap merge: %+v", ti.slice())
	}
	ti.reset()
	if !ti.isEmpty() {
		t.Fatal("reset trackIntervals should be empty")
	}
}
