package chart

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RuleX is a vertical line at x along the plot, centered on it.
func TestRuleX(t *testing.T) {
	var bx ui.Rect
	tt := ui.NewTester(func() {
		Plot(Axes{}, func(area ui.Element) {
			RuleX(0.5, 4).Label("rule")
		}).Style(style.Width(400), style.Height(200))
	}, 400, 200)
	tt.Frame()
	if b, ok := tt.Find("rule"); !ok {
		t.Fatal("no rule")
	} else {
		bx = b
	}
	// Centered on x = 0.5 of a 400-wide plot, 4 wide: 198 to 202.
	if bx.W != 4 || bx.X != 198 {
		t.Errorf("rule at %v, want {198 _ 4 _}", bx)
	}
	if bx.H <= 0 {
		t.Errorf("rule height %v", bx.H)
	}
}

// abs is the magnitude, of either sign.
func TestAbs(t *testing.T) {
	if abs(-2.5) != 2.5 || abs(2.5) != 2.5 || abs(0) != 0 {
		t.Errorf("abs(-2.5)=%v abs(2.5)=%v abs(0)=%v", abs(-2.5), abs(2.5), abs(0))
	}
}

// Mid is the angle halfway through a slice, where its label goes.
func TestSliceMid(t *testing.T) {
	if got := (Slice{Start: math.Pi / 2, End: math.Pi}).Mid(); got != 3*math.Pi/4 {
		t.Errorf("mid = %v, want %v", got, 3*math.Pi/4)
	}
	if got := (Slice{}).Mid(); got != 0 {
		t.Errorf("mid = %v, want 0", got)
	}
}

// Span and Invert map times onto the plot and back.
func TestTimeSpanInvert(t *testing.T) {
	from := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	s := NewTime(from, to)
	sp := s.Span(from.Add(6*time.Hour), from.Add(18*time.Hour))
	if sp.Lo != 0.25 || sp.Hi != 0.75 {
		t.Errorf("span = %+v, want {0.25 0.75}", sp)
	}
	for _, f := range []float32{0, 0.25, 0.5, 1} {
		got := s.Invert(f)
		want := from.Add(time.Duration(float64(f) * float64(to.Sub(from))))
		if !got.Equal(want) {
			t.Errorf("invert %v = %v, want %v", f, got, want)
		}
	}
	// Back again.
	if at := s.At(s.Invert(0.25)); at != 0.25 {
		t.Errorf("At(Invert(0.25)) = %v", at)
	}
}
