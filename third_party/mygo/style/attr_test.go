package style

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
)

// Later attributes win over earlier ones, inside bundles and bundles of
// bundles as in a list: a bundle is its attributes in their places.
func TestLaterWins(t *testing.T) {
	r := Resolve(Width(10), Width(20))
	if w := r.Width(); w != 20 {
		t.Errorf("Width(10), Width(20): width %v, want 20", w)
	}
	inner := Of(Gap(4), Width(30))
	r = Resolve(Of(Width(10), Of(inner, TextColor(RGB(1, 2, 3)))), FontSize(12))
	if r.Width() != 30 || r.Gap() != 4 || r.TextColor() != RGB(1, 2, 3) || r.FontSize() != 12 {
		t.Errorf("nested bundles: width %v, gap %v, color %v, size %v", r.Width(), r.Gap(), r.TextColor(), r.FontSize())
	}
	r = Resolve(Of(inner, Width(5)))
	if r.Width() != 5 || r.Gap() != 4 {
		t.Errorf("a bundle then a width: width %v, gap %v; want 5 and 4", r.Width(), r.Gap())
	}
	// Padding's sides over Padding, and Padding over its sides.
	if p := Resolve(Padding(8), PaddingLeft(2)).Padding(); p.Left != 2 || p.Top != 8 {
		t.Errorf("Padding(8), PaddingLeft(2): %+v", p)
	}
	if p := Resolve(PaddingLeft(2), Padding(8)).Padding(); p.Left != 8 {
		t.Errorf("PaddingLeft(2), Padding(8): %+v", p)
	}
}

// Zero means zero: an attribute of zero sets it, over what was set before
// it, and an untyped constant converts.
func TestExplicitZero(t *testing.T) {
	r := Resolve(Of(Width(10), Gap(8), Italic(true), Radius(6), Padding(4)), Width(0), Gap(0), Italic(false), Radius(0), Padding(0))
	if w := r.Width(); w != Px(0) {
		t.Errorf("Width(0) over 10: %v, want a length of zero", w)
	}
	if r.Gap() != 0 || r.Italic() || r.Radius() != 0 {
		t.Errorf("zeros over values: gap %v, italic %v, radius %v", r.Gap(), r.Italic(), r.Radius())
	}
	if p := r.Padding(); !p.IsSet() || p.Top != 0 {
		t.Errorf("Padding(0): %+v, want set edges of 0", p)
	}
	// The zero Attr is no attribute.
	if Resolve(Width(10), Attr{}).Width() != 10 {
		t.Error("the zero Attr changed the width")
	}
}

// The attributes of a state, Enter or Exit are properties: a state in
// one panics, as an attribute that changes does in it or in When.
func TestNestingPanics(t *testing.T) {
	w := reactive.NewSignal[float32](0)
	on := reactive.NewSignal(false)
	for _, c := range []struct {
		name, msg string
		f         func() Attr
	}{
		{"state in a state", "s.Pressed inside s.Hover", func() Attr { return Hover(Pressed(Opacity(0.5))) }},
		{"Exit in a bundle in a state", "a bundle with states", func() Attr { return Focused(Of(Width(1), Exit(Opacity(0)))) }},
		{"a bundle with states in a state", "a bundle with states", func() Attr { return Hover(Of(Width(1), Pressed(Width(2)))) }},
		{"a signal in a state", "inside s.Hover", func() Attr { return Hover(Width(w)) }},
		{"When in Enter", "inside s.Enter", func() Attr { return Enter(When(on, Opacity(0))) }},
		{"When in When", "inside s.When", func() Attr { return When(on, When(on, Width(1))) }},
		{"a signal in When", "inside s.When", func() Attr { return When(on, Width(w)) }},
		{"a signal and more values", "and more values", func() Attr { return Padding(func() float32 { return 1 }, 4) }},
		{"Resolve of a signal", "not a constant", func() Attr { Resolve(Width(w)); return Attr{} }},
		{"Resolve of a bundle that changes", "attributes that change", func() Attr { Resolve(Of(Gap(1), Width(w))); return Attr{} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("no panic")
				}
				if msg, _ := r.(string); !strings.Contains(msg, c.msg) {
					t.Fatalf("panic %q, want one saying %q", r, c.msg)
				}
			}()
			c.f()
		})
	}
	// What a state may hold, and what When may: no panic.
	_ = Of(Hover(Opacity(0.8), Of(Width(2))), When(on, Hover(Width(4))), Width(w), Enter(Opacity(0), Y(8)))
}

// Constant attributes allocate nothing: a property, a state of constants
// made once, the attributes given in a call. Shadow and Pose hold their
// value by pointer, one allocation each.
func TestConstantsDoNotAllocate(t *testing.T) {
	hover := Hover(Background(RGB(1, 2, 3)))
	var sink Attr
	if n := testing.AllocsPerRun(100, func() {
		sink = Width(10)
		sink = Padding(4, 8)
		sink = Background(Palette.Surface)
		sink = Font("Inter")
		sink = FontWeight(Bold)
		sink = Radius(6)
		sink = hover
	}); n != 0 {
		t.Errorf("constant attributes allocated %v times", n)
	}
	if n := testing.AllocsPerRun(100, func() {
		sink = Shadow(BoxShadow{Y: 2, Blur: 8, Color: RGBA(0, 0, 0, 0.2)})
		sink = Pose(Transform{X: 4, Scale: 1})
	}); n != 1 {
		// A shadow given before is taken from the lists kept (shadowCache).
		t.Errorf("Shadow and Pose allocated %v times, want once, Pose's", n)
	}
	_ = sink
	if n := testing.AllocsPerRun(100, func() { _ = Resolve(Width(10), Gap(4), hover) }); n != 0 {
		t.Errorf("Resolve allocated %v times", n)
	}
}
