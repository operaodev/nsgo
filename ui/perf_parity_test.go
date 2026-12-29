package ui

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestFinishOverParity(t *testing.T) {
	fin := Finish{
		Background:       core.RGB(0x112233),
		Gradients:        []core.Gradient{core.LinearGradient(90, core.RGB(0x000000), core.RGB(0xffffff))},
		Shadows:          []core.BoxShadow{Shadow(0, 2, 8, 0, Black(0.2))},
		Border:           core.RGB(0x445566),
		Backdrop:         []core.Filter{core.Blur(16)},
		BackdropMaterial: core.BackdropRegular,
	}
	cases := []core.Style{
		{},
		{Padding: core.All(8), CornerRadius: 12, Color: core.ColorText},
		{Background: core.RGB(0xabcdef), BorderColor: core.RGB(0x654321), Padding: core.All(4)},
		{
			Background:       core.ColorSurface,
			Gradients:        []core.Gradient{},
			Shadows:          []core.BoxShadow{},
			BorderColor:      core.ColorBorder,
			BackdropFilters:  []core.Filter{},
			BackdropMaterial: core.BackdropThin,
		},
	}
	for i, s := range cases {
		got := fin.Over(s)
		want := fin.Style().Merge(s)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("case %d: Over mismatch\ngot:  %+v\nwant: %+v", i, got, want)
		}
	}
}

func TestBadgeVariantTableParity(t *testing.T) {
	for _, v := range []BadgeVariant{BadgeNeutral, BadgeAccent, BadgeSuccess, BadgeWarn, BadgeDanger, BadgeVariant(99)} {
		tint, ok := v.tint()
		var wantBox core.Style
		var wantColor core.Color
		if ok {
			wantBox = core.Style{Background: Mix(core.ColorBackground, tint, 0.12), BorderColor: Mix(core.ColorBackground, tint, 0.3)}
			wantColor = Mix(tint, core.ColorText, 0.3)
		} else {
			wantBox = core.Style{Background: core.ColorSurface, BorderColor: core.ColorBorder}
			wantColor = core.ColorText
		}
		if got := v.boxStyle(); !reflect.DeepEqual(got, wantBox) {
			t.Fatalf("variant %d boxStyle = %+v, want %+v", v, got, wantBox)
		}
		if got := v.textColor(); got != wantColor {
			t.Fatalf("variant %d textColor = %v, want %v", v, got, wantColor)
		}
	}
}

func TestButtonLookTableParity(t *testing.T) {
	variants := []ButtonVariant{ButtonPrimary, ButtonSecondary, ButtonOutline, ButtonGhost, ButtonTinted, ButtonDanger, ButtonVariant(99)}
	for _, v := range variants {
		a := buttonLookFor(v)
		b := buttonLookFor(v)
		if a.group == nil || a.group != b.group {
			t.Fatalf("variant %d did not reuse cached GroupStyle pointer", v)
		}
		if a.group.Hover == nil || a.group.Active == nil || a.group.Expanded == nil {
			t.Fatalf("variant %d missing hover/active/expanded styles", v)
		}
	}
}

func TestTreeKeyIDParity(t *testing.T) {
	type customString string
	type customInt int
	type customStruct struct{ A int }
	ptr := new(int)
	keys := []any{
		"",
		"hello",
		0,
		42,
		-17,
		int64(9999999999),
		int32(-5),
		uint(7),
		uint64(1 << 40),
		uint32(123),
		customString("abc"),
		customInt(5),
		customStruct{A: 3},
		ptr,
	}
	for _, k := range keys {
		got := treeKeyID(k)
		want := fmt.Sprintf("%T:%v", k, k)
		if got != want {
			t.Fatalf("treeKeyID(%T %v) = %q, want %q", k, k, got, want)
		}
	}
}

func TestPickerHelpersReusePointers(t *testing.T) {
	if invalidRim() != invalidRim() {
		t.Fatal("invalidRim did not reuse cached pointer")
	}
	if disabledFade() != disabledFade() {
		t.Fatal("disabledFade did not reuse cached pointer")
	}
	if disabledFill() != disabledFill() {
		t.Fatal("disabledFill did not reuse cached pointer")
	}
	if disabledField(core.Style{}) != disabledField(core.Style{}) {
		t.Fatal("disabledField(zero) did not reuse cached pointer")
	}
	if disabledField(core.Style{Background: core.Transparent}) != disabledField(core.Style{Background: core.ColorSurface}) {
		t.Fatal("disabledField(with bg) did not reuse cached pointer")
	}
	if disabledField(core.Style{Background: core.Transparent}).Background != 0 {
		t.Fatal("disabledField(with bg) should keep Background == 0")
	}
	if disabledField(core.Style{}).Background != ColorInset {
		t.Fatal("disabledField(zero) should set Background == ColorInset")
	}

	rootZero, fieldZero := pickerStyle(core.Style{})
	if rootZero.Width != core.Pt(200) || !fieldZero.IsZero() {
		t.Fatalf("pickerStyle(zero) = (%+v, %+v)", rootZero, fieldZero)
	}
	in := core.Style{Width: core.Pt(150), Height: core.Pt(32), Padding: core.All(6), FontSize: 14}
	rootCustom, fieldCustom := pickerStyle(in)
	if rootCustom.Width != core.Pt(150) || rootCustom.FontSize != 0 || fieldCustom.Height != core.Pt(32) || fieldCustom.FontSize != 14 {
		t.Fatalf("pickerStyle(custom) = (%+v, %+v)", rootCustom, fieldCustom)
	}
}
