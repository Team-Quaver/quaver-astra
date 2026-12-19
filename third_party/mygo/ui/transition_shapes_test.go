package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// shapeTester shows a box labeled "box" whose style is a when on is false
// and b when it is true, with the transition linear.
func shapeTester(a, b style.Attr) (*Tester, nodeID, *Signal[bool]) {
	on := NewSignal(false)
	tt := NewTester(func() {
		Box().Label("box").Style(style.Dynamic(func() style.Attr {
			s := a
			if on.Get() {
				s = b
			}
			s = style.Of(s, style.Width(100), style.Height(40), Animate(linear))
			return s
		}))
	}, 200, 100)
	return tt, tt.find("box"), on
}

func near(a, b float32) bool { return a-b < 0.5 && b-a < 0.5 }

// Each corner's radius goes its own way, from a Radius to Corners and back.
func TestCornersTransition(t *testing.T) {
	tt, id, on := shapeTester(style.Radius(4), style.Radius(20, 4, 0, 12))
	on.Set(true)
	tt.Advance(64 * time.Millisecond) // halfway
	got := tt.e.paintStyle(id).radii()
	if want := [4]float32{12, 4, 2, 8}; !near(got[0], want[0]) || !near(got[1], want[1]) || !near(got[2], want[2]) || !near(got[3], want[3]) {
		t.Errorf("halfway, the corners are %v, want %v", got, want)
	}
	tt.Advance(time.Second)
	if got := tt.e.paintStyle(id).radii(); got != [4]float32{20, 4, 0, 12} {
		t.Errorf("at rest, the corners are %v", got)
	}
	on.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if st := tt.e.paintStyle(id); st.radii() != [4]float32{4, 4, 4, 4} {
		t.Errorf("back, the corners are %v", st.radii())
	}
}

// A list of shadows goes shadow by shadow to another, the shorter one
// lengthened with transparent shadows; an inner shadow where the other
// has an outer one changes at once.
func TestShadowsTransition(t *testing.T) {
	black := style.RGB(0, 0, 0)
	one := []style.BoxShadow{{Y: 2, Blur: 4, Color: black}}
	two := []style.BoxShadow{{Y: 10, Blur: 20, Color: black}, {Y: 4, Blur: 8, Color: black}}
	tt, id, on := shapeTester(style.Shadow(style.BoxShadow{}, one...), style.Shadow(style.BoxShadow{}, two...))
	on.Set(true)
	tt.Advance(64 * time.Millisecond)
	sh := tt.e.paintStyle(id).Shadows
	if sh == nil || len(*sh) != 2 {
		t.Fatalf("halfway, the shadows are %v", sh)
	}
	if s := (*sh)[0]; !near(s.Y, 6) || !near(s.Blur, 12) || s.Color != black {
		t.Errorf("halfway, the first shadow is %+v", s)
	}
	if s := (*sh)[1]; !near(s.Y, 2) || !near(s.Blur, 4) || s.Color.A < 120 || s.Color.A > 135 {
		t.Errorf("halfway, the shadow coming in is %+v", s)
	}
	tt.Advance(time.Second)
	if sh := tt.e.paintStyle(id).Shadows; sh == nil || !slices.Equal(*sh, two) {
		t.Errorf("at rest, the shadows are %v", sh)
	}

	inner := []style.BoxShadow{{Y: 2, Blur: 4, Color: black, Inset: true}}
	tt, id, on = shapeTester(style.Shadow(style.BoxShadow{}, one...), style.Shadow(style.BoxShadow{}, inner...))
	on.Set(true)
	tt.Frame()
	if sh := tt.e.paintStyle(id).Shadows; sh == nil || !(*sh)[0].Inset {
		t.Errorf("an outer shadow going inner does not change at once: %v", sh)
	}
}

// A ClipInset wipes the element in, from none or from another inset, and
// one in percent does not mix with one in DIPs.
func TestClipInsetTransition(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt, id, on := shapeTester(style.Of(style.Background(red), style.ClipInset(style.Inset{Right: 100, Percent: true})), style.Background(red))
	on.Set(true)
	tt.Advance(64 * time.Millisecond)
	ci := tt.e.paintStyle(id).ClipInset
	if !ci.Percent || !near(ci.Right, 50) {
		t.Errorf("halfway, the inset is %+v", ci)
	}
	if img := tt.Image(); !isColor(img.RGBAAt(25, 20), red) || !isBackground(img.RGBAAt(75, 20)) {
		t.Errorf("halfway, the wipe shows %v at the left, %v at the right", img.RGBAAt(25, 20), img.RGBAAt(75, 20))
	}
	tt.Advance(time.Second)
	if ci := tt.e.paintStyle(id).ClipInset; ci.IsSet() {
		t.Errorf("at rest, the inset is %+v", ci)
	}

	tt, id, on = shapeTester(style.ClipInset(style.Inset{Top: 10, Radius: 4}), style.ClipInset(style.Inset{Top: 30, Radius: 8}))
	on.Set(true)
	tt.Advance(64 * time.Millisecond)
	if ci := tt.e.paintStyle(id).ClipInset; !near(ci.Top, 20) || !near(ci.Radius, 6) || ci.Percent {
		t.Errorf("halfway, the inset is %+v", ci)
	}

	tt, id, on = shapeTester(style.ClipInset(style.Inset{Top: 10}), style.ClipInset(style.Inset{Top: 30, Percent: true}))
	on.Set(true)
	tt.Frame()
	if ci := tt.e.paintStyle(id).ClipInset; ci != (style.Inset{Top: 30, Percent: true}) {
		t.Errorf("from DIPs to percent, the inset is %+v at once", ci)
	}
}
