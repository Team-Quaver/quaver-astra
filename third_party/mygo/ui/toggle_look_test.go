package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// The toggles that mark their state in a box or a dot (Checkbox,
// CheckboxState, CheckboxGroup, Radio) and Switch look as they did before
// 1.0.

// toggleMarks are the toggles marking their state in a box or a dot, each
// on, without a label where it can have none.
var toggleMarks = []struct {
	name string
	view func()
}{
	{"Checkbox", func() { Checkbox(NewSignal(true), "") }},
	{"CheckboxState", func() { CheckboxState(NewSignal(CheckMixed), "") }},
	{"CheckboxGroup", func() { CheckboxGroup("All", func() { Checkbox(NewSignal(true), "") }) }},
	{"Radio", func() { Radio(NewSignal(1), 1, "") }},
}

// marks returns the fills of tt's scene 16 DIPs wide and high: the boxes
// and dots.
func marks(tt *Tester) []scene.Op {
	var ms []scene.Op
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpFill && op.Rect.W == 16 && op.Rect.H == 16 {
			ms = append(ms, op)
		}
	}
	return ms
}

// A box or a dot that is on is a fill in the accent, without a border: a
// border in the accent showed darker over the fill while it was disabled,
// at half its opacity, and rounded its edge otherwise.
func TestToggleOnHasNoBorder(t *testing.T) {
	for _, k := range toggleMarks {
		for _, disabled := range []bool{false, true} {
			tt := NewTester(func() { Column().Disabled(disabled).Children(k.view) }, 200, 100)
			tt.Frame()
			accent := sceneColor(tt.e.theme.Resolve(tt.e.theme.Accent))
			ms := marks(tt)
			if len(ms) == 0 {
				t.Fatalf("%s, disabled %v: no box: %+v", k.name, disabled, tt.scene().Ops)
			}
			for _, op := range ms {
				if op.Color != accent || op.Border != [4]float32{} {
					t.Errorf("%s, disabled %v: the mark that is on is %v with a border %v of %v, want %v without one",
						k.name, disabled, op.Color, op.Border, op.BorderColor, accent)
				}
			}
		}
	}
}

// The box or the dot of a toggle takes the accent on its border as the
// pointer comes over the toggle, its label too, not only over the box.
func TestToggleMarkLightsUpOverItsLabel(t *testing.T) {
	for _, k := range []struct {
		name string
		view func()
	}{
		{"Checkbox", func() { Checkbox(NewSignal(false), "Mail") }},
		{"CheckboxState", func() { CheckboxState(NewSignal(CheckOff), "Mail") }},
		{"CheckboxGroup", func() { CheckboxGroup("Mail", func() {}) }},
		{"Radio", func() { Radio(NewSignal(0), 1, "Mail") }},
	} {
		tt := NewTester(k.view, 200, 100)
		tt.Frame()
		r, ok := tt.Find("Mail")
		if !ok {
			t.Fatalf("%s: no label", k.name)
		}
		tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
		tt.Frame()
		accent := sceneColor(tt.e.theme.Resolve(tt.e.theme.Accent))
		ms := marks(tt)
		if len(ms) != 1 || ms[0].BorderColor != accent {
			t.Errorf("%s: over the label, the box is %+v, want its border in the accent %v", k.name, ms, accent)
		}
		// Disabled, it does not.
		tt = NewTester(func() { Column().Disabled(true).Children(k.view) }, 200, 100)
		tt.Frame()
		tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
		tt.Frame()
		if ms := marks(tt); len(ms) != 1 || ms[0].BorderColor == accent {
			t.Errorf("%s: disabled, over the label, the box is %+v, want its border not in the accent", k.name, ms)
		}
	}
}

// A toggle with the keyboard focus rings its box, its dot or its track,
// not its row with its label, as wide as the window.
func TestToggleRingsItsMark(t *testing.T) {
	for _, k := range []struct {
		name string
		view func()
		w, h float32
	}{
		{"Checkbox", func() { Checkbox(NewSignal(true), "Mail") }, 16, 16},
		{"CheckboxState", func() { CheckboxState(NewSignal(CheckOff), "Mail") }, 16, 16},
		{"CheckboxGroup", func() { CheckboxGroup("Mail", func() {}) }, 16, 16},
		{"Radio", func() { Radio(NewSignal(1), 1, "Mail") }, 16, 16},
		{"Switch", func() { Switch(NewSignal(true), "Wi-Fi") }, 36, 20},
		{"Switch without a label", func() { Switch(NewSignal(false), "") }, 36, 20},
	} {
		tt := NewTester(func() {
			k.view()
			Button("Next")
		}, 300, 100)
		tt.Frame()
		tt.Key(0, KeyTab)
		tt.Frame()
		focus := sceneColor(tt.e.theme.Resolve(tt.e.theme.Focus))
		d := tt.e.ringOutset(0)
		var rings []scene.Rect
		for _, op := range tt.scene().Ops {
			if op.Kind == scene.OpFill && op.Border != [4]float32{} && op.BorderColor == focus {
				rings = append(rings, op.Rect)
			}
		}
		if len(rings) != 1 || rings[0].W != k.w+2*d || rings[0].H != k.h+2*d {
			t.Errorf("%s: rings %+v, want one %v×%v, around its %v×%v mark", k.name, rings, k.w+2*d, k.h+2*d, k.w, k.h)
			continue
		}
		// It goes as the focus does, to the button.
		tt.Key(0, KeyTab)
		tt.Frame()
		for _, op := range tt.scene().Ops {
			if op.Kind == scene.OpFill && op.Border != [4]float32{} && op.BorderColor == focus && op.Rect == rings[0] {
				t.Errorf("%s: its ring is left as the focus goes: %+v", k.name, op.Rect)
			}
		}
	}
}

// A switch without a label is as large as its track, as a Switch was
// before it took one: a click beside it does not turn it.
func TestSwitchAloneIsItsTrack(t *testing.T) {
	on := NewSignal(false)
	var sw Element
	tt := NewTester(func() {
		Column().Children(func() { sw = Switch(on, "") })
	}, 300, 100)
	tt.Frame()
	if b := sw.Bounds(); b.W != 36 || b.H != 20 {
		t.Fatalf("a switch without a label is %v, want 36×20", b)
	}
	tt.ClickAt(Point{200, 10})
	tt.Frame()
	if on.Get() {
		t.Fatal("a click beside the switch turned it on")
	}
	tt.ClickAt(Point{18, 10})
	tt.Frame()
	if !on.Get() {
		t.Fatal("a click on the switch did not turn it on")
	}
}
