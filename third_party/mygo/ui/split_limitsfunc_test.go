package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// fifth limits the first pane to a fifth of the room.
func fifth(room float32) SplitLimits { return SplitLimits{FirstMax: room / 5} }

// LimitsFunc limits the panes by the room, from the frame that lays the
// split out, as the divider moves and for assistive technology.
func TestSplitLimitsFunc(t *testing.T) {
	size := NewSignal[float32](300)
	var sp *SplitElement
	tt := splitTester(Split, size, "a", "b", false, 500, 300, func(s *SplitElement) { sp = s.LimitsFunc(fifth) })
	if a, b := splitPanes(t, tt); a.W != 100 || b.X != 101 {
		t.Fatalf("panes %v and %v, want the first 100 wide", a, b)
	}
	tt.Resize(1000, 300)
	tt.Frame()
	if a, _ := splitPanes(t, tt); a.W != 200 {
		t.Errorf("the first pane is %v wide in 1000, want 200", a.W)
	}
	if size.Peek() != 300 {
		t.Errorf("the limits changed the size to %v", size.Peek())
	}
	if n := accessNode(t, tt.accessTree(), RoleSplitter, "Divider"); n.Now != 200 || n.Max != 200 {
		t.Errorf("the divider is told at %v of at most %v, want 200 of 200", n.Now, n.Max)
	}
	tt.Drag(Point{200.5, 150}, Point{600, 150})
	tt.Frame()
	if a, _ := splitPanes(t, tt); a.W != 200 || size.Peek() != 200 {
		t.Errorf("dragged past the maximum: %v wide, size %v, want 200", a.W, size.Peek())
	}

	// The last call decides.
	for _, c := range []struct {
		what string
		set  func()
		want float32
	}{
		{"Limits", func() { sp.Limits(SplitLimits{FirstMax: 150}) }, 150},
		{"LimitsFunc", func() { sp.LimitsFunc(fifth) }, 200},
		{"another LimitsFunc", func() { sp.LimitsFunc(func(room float32) SplitLimits { return SplitLimits{FirstMax: room / 10} }) }, 100},
		{"Limits again", func() { sp.Limits(SplitLimits{FirstMax: 150}) }, 150},
		{"a nil LimitsFunc", func() { sp.LimitsFunc(nil) }, 300},
	} {
		size.Set(300)
		c.set()
		tt.Frame()
		if a, _ := splitPanes(t, tt); a.W != c.want {
			t.Errorf("%s: the first pane is %v wide, want %v", c.what, a.W, c.want)
		}
	}
}

// The room is the split's inside its padding, along it, in every kind of
// split, and the limits name the panes by position with Second.
func TestSplitLimitsFuncKinds(t *testing.T) {
	for _, c := range []struct {
		name         string
		make         func(*Signal[float32], func(), func()) *SplitElement
		size         float32
		opt          func(*SplitElement)
		rtl          bool
		room, aw, ah float32
	}{
		{"vertical", SplitVertical, 300, nil, false, 400, 500, 80},
		{"percent", SplitPercent, 75, nil, false, 500, 100, 400},
		{"vertical percent", SplitVerticalPercent, 75, nil, false, 400, 500, 80},
		{"second", Split, 60, func(s *SplitElement) { s.Second() }, false, 500, 100, 400},
		{"right to left", Split, 300, nil, true, 500, 100, 400},
		{"padding", Split, 300, func(s *SplitElement) { s.Style(style.Padding(50)) }, false, 400, 80, 300},
	} {
		var room float32
		tt := splitTester(c.make, NewSignal(c.size), "a", "b", c.rtl, 500, 400, func(s *SplitElement) {
			s.LimitsFunc(func(r float32) SplitLimits { room = r; return fifth(r) })
			if c.opt != nil {
				c.opt(s)
			}
		})
		a, _ := splitPanes(t, tt)
		if room != c.room || a.W != c.aw || a.H != c.ah {
			t.Errorf("%s: room %v, the first pane %v×%v, want room %v and %v×%v", c.name, room, a.W, a.H, c.room, c.aw, c.ah)
		}
	}
}

// A nested split's limits follow its own room in the frame the outer one
// changes it, and limits that depend on a signal follow it through an
// Effect.
func TestSplitLimitsFuncNested(t *testing.T) {
	columns := NewSignal[float32](1)
	tt := NewTester(func() {
		sp := Split(NewSignal[float32](900), pane("outer"), func() {
			Split(NewSignal[float32](900), pane("a"), pane("b")).LimitsFunc(func(room float32) SplitLimits {
				return SplitLimits{FirstMax: room / 2}
			}).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		Effect(func() {
			n := columns.Get()
			sp.LimitsFunc(func(room float32) SplitLimits { return SplitLimits{FirstMax: room / 2, SecondMin: n * 200} })
		})
	}, 1001, 300)
	tt.Frame()
	check := func(what string, outer, inner float32) {
		t.Helper()
		if o, a := box(t, tt, "outer"), box(t, tt, "a"); o.W != outer || a.W != inner {
			t.Errorf("%s: the outer split's first pane is %v wide and the inner's %v, want %v and %v", what, o.W, a.W, outer, inner)
		}
	}
	check("one column", 500.5, 249.75)
	columns.Set(4)
	tt.Frame()
	check("four columns", 200, 400)
	tt.Resize(1101, 300)
	tt.Frame()
	check("more room", 300, 400)
}
