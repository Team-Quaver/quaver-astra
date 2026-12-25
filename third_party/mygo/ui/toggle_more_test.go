package ui

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestSegmentedBaseFillEqually: SegmentedBase's segments sharing their
// group's width equally take the clicks in their shares, and a disabled
// one takes none.
func TestSegmentedBaseFillEqually(t *testing.T) {
	view := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			seg := SegmentedBase(view)
			seg.Group.Label("View").Style(style.Width(style.Fill), style.Padding(3)).Children(func() {
				for i, label := range []string{"Grid", "List", "Columns view"} {
					seg.Segment().Label(label).Disabled(i == 2).Style(style.Width(0), style.Grow(1), style.Padding(4, 10)).
						Children(func() { Text(label).Style(style.MaxLines(1)) })
				}
			})
		})
	}, 420, 200)
	tt.UseScreenReader()
	var segs []platform.RectF
	for _, l := range []string{"Grid", "List", "Columns view"} {
		segs = append(segs, accessNode(t, tt.accessTree(), platform.RoleRadio, l).Bounds)
	}
	if math.Abs(segs[0].W-segs[2].W) > 0.5 || math.Abs(segs[0].W-124.67) > 1 {
		t.Fatalf("the segments are %v, %v and %v wide", segs[0].W, segs[1].W, segs[2].W)
	}
	tt.ClickAt(Point{float32(segs[2].X + segs[2].W/2), float32(segs[2].Y + segs[2].H/2)})
	if view.Peek() != 0 {
		t.Errorf("a click on the disabled segment chose %d", view.Peek())
	}
	tt.ClickAt(Point{float32(segs[1].X + segs[1].W - 4), float32(segs[1].Y + segs[1].H/2)})
	if view.Peek() != 1 {
		t.Errorf("a click near the end of List's share chose %d", view.Peek())
	}
}

// TestSegmentedFillEqually: a Segmented with FillEqually spans its
// parent, its segments sharing it equally, their labels centered and cut
// with an ellipsis where the share is too narrow; clicks, keys and
// assistive technology work as without it.
func TestSegmentedFillEqually(t *testing.T) {
	view := NewSignal(0)
	even := NewSignal(true)
	changes := 0
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			Show(even, func() {
				Segmented(view, "Light", "Dark", "System settings").FillEqually().Label("Appearance")
			}, func() {
				Segmented(view, "Light", "Dark", "System settings").Label("Appearance")
			})
		})
		Watch(view.Get, func(_, _ int) { changes++ })
	}, 520, 200)
	changes = 0
	bounds := func(role platform.AccessRole, labels ...string) []platform.RectF {
		t.Helper()
		tt.UseScreenReader()
		var rs []platform.RectF
		for _, l := range labels {
			rs = append(rs, accessNode(t, tt.accessTree(), role, l).Bounds)
		}
		return rs
	}
	segs := bounds(platform.RoleRadio, "Light", "Dark", "System settings")
	track := bounds(platform.RoleRadioGroup, "Appearance")[0]
	if track.X != 20 || track.W != 480 {
		t.Fatalf("the track is %+v, not across the column", track)
	}
	for i, r := range segs {
		if math.Abs(r.W-segs[0].W) > 0.5 {
			t.Errorf("segment %d is %v wide, the first %v", i, r.W, segs[0].W)
		}
	}
	if end := segs[2].X + segs[2].W; track.X+track.W-end > 4 {
		t.Errorf("the last segment ends at %v, the track at %v", end, track.X+track.W)
	}
	dark := box(t, tt, "Dark")
	if mid := float64(dark.X + dark.W/2); math.Abs(mid-(segs[1].X+segs[1].W/2)) > 1 {
		t.Errorf("Dark's label is centered at %v in %+v", mid, segs[1])
	}
	tt.ClickAt(Point{float32(segs[1].X + segs[1].W - 6), float32(segs[1].Y + segs[1].H/2)})
	if view.Peek() != 1 || changes != 1 {
		t.Fatalf("a click near the end of Dark's share: view %d, %d changes", view.Peek(), changes)
	}
	tt.Key(0, KeyRight)
	if view.Peek() != 2 || !tt.Focused("System settings") {
		t.Errorf("Right chose %d", view.Peek())
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleRadio, "System settings"); n.States&platform.AccessChecked == 0 {
		t.Errorf("System settings reads %+v", n)
	}
	// Without it, the segments are as wide as their labels.
	even.Set(false)
	tt.Frame()
	segs = bounds(platform.RoleRadio, "Light", "Dark", "System settings")
	if segs[2].W <= segs[1].W+20 {
		t.Errorf("without FillEqually, the segments are %v and %v wide", segs[1].W, segs[2].W)
	}
	// In a narrow parent the shares stay equal, and a label longer than
	// its share ends with an ellipsis, within its segment.
	even.Set(true)
	tt.Resize(180, 200)
	segs = bounds(platform.RoleRadio, "Light", "Dark", "System settings")
	label := shownText(t, tt, "System settings")
	if math.Abs(segs[0].W-segs[2].W) > 0.5 || float64(label.X+label.W) > segs[2].X+segs[2].W+0.5 {
		t.Errorf("in a narrow track the segments are %v, %v and %v wide, the long label %+v", segs[0].W, segs[1].W, segs[2].W, label)
	}
}

// TestTabsAreOneTabStop: Tab stops once at the tabs, at the one chosen,
// as the app chose it too.
func TestTabsAreOneTabStop(t *testing.T) {
	tab := NewSignal(1)
	labels := []string{"Before", "One", "Two", "Three", "After"}
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			Button("Before")
			Tabs(tab, "One", "Two", "Three")
			Button("After")
		})
	}, 400, 200)
	if got := tabs(tt, 0, 3, labels...); !slices.Equal(got, []string{"Before", "Two", "After"}) {
		t.Errorf("Tab went %q", got)
	}
	tab.Set(2) // as another control would
	tt.Frame()
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Three" {
		t.Errorf("Shift+Tab back into the tabs went to %q, not to the one chosen", got[0])
	}
}

// TestToolbarEntersAtItsFirst: Tab into a toolbar goes to its first
// control, not to a toggle that is on.
func TestToolbarEntersAtItsFirst(t *testing.T) {
	bold := NewSignal(true)
	tt := NewTester(func() {
		Toolbar(func() {
			Button("Cut")
			Toggle(bold, "Bold")
		})
	}, 400, 100)
	tt.Key(0, KeyTab)
	if !tt.Focused("Cut") {
		t.Error("Tab went to the toggle that is on, not to the first control")
	}
}

// TestToolbarEntersWhereItWasLeft: a radio group in a toolbar is part of
// it: Shift+Tab back into the toolbar goes where it was left, whatever
// the group chose since.
func TestToolbarEntersWhereItWasLeft(t *testing.T) {
	view := NewSignal(0)
	labels := []string{"Cut", "List", "Grid", "After"}
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			Toolbar(func() {
				Button("Cut")
				Segmented(view, "List", "Grid").Label("View")
			})
			Button("After")
		})
	}, 400, 200)
	tt.Click("Cut")
	tabs(tt, 0, 1, labels...)
	view.Set(1)
	tt.Frame()
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Cut" {
		t.Errorf("Shift+Tab back into the toolbar went to %q", got[0])
	}
}

// TestPrimarySplitButtonLook: a primary split button's segments are a
// primary button's color, a line between them, in an inactive window as
// well.
func TestPrimarySplitButtonLook(t *testing.T) {
	var s SplitButtonParts
	tt := NewTester(func() {
		Row().Style(style.Padding(20), style.Gap(8)).Children(func() {
			PrimaryButton("Prime").Label("prime")
			s = PrimarySplitButton("Run")
		})
	}, 300, 80)
	look := func() (prime, button, arrow, line color.RGBA) {
		p, b, a := box(t, tt, "prime"), s.Button.Bounds(), s.Arrow.Bounds()
		mid := b.Y + b.H/2
		prime = pixel(tt, Point{p.X + 4, mid})
		line = prime
		for x := b.X + b.W - 1; x <= a.X+1; x++ {
			if px := pixel(tt, Point{x, mid}); px != prime {
				line = px
				break
			}
		}
		return prime, pixel(tt, Point{b.X + 4, mid}), pixel(tt, Point{a.X + 3, mid}), line
	}
	prime, button, arrow, line := look()
	if button != prime || arrow != prime || line == prime {
		t.Errorf("a primary button shows %v; a primary split button %v and %v, its line %v", prime, button, arrow, line)
	}
	tt.SetWindowActive(false)
	inactive, button, arrow, _ := look()
	if inactive == prime || button != inactive || arrow != inactive {
		t.Errorf("inactive, a primary button shows %v; a primary split button %v and %v", inactive, button, arrow)
	}
}

// TestSplitButtonMetrics: a split button is as high as a button, its
// segments inset by a pixel with a pixel between them, the arrow first
// right to left; a primary one is as high as a primary button, in an
// inactive window too.
func TestSplitButtonMetrics(t *testing.T) {
	rtl := NewSignal(false)
	var split, primary SplitButtonParts
	tt := NewTester(func() {
		DynamicOn(rtl.Get, func(r bool) {
			row := Row()
			if r {
				row.Direction(RightToLeft)
			}
			row.Style(style.Padding(20), style.Gap(8)).Children(func() {
				Button("Plain").Label("plain")
				split = SplitButton("Split")
				PrimaryButton("Prime").Label("prime")
				primary = PrimarySplitButton("Prime")
			})
		})
	}, 600, 100)
	plain, g := box(t, tt, "plain"), split.Group.Bounds()
	if g.H != plain.H {
		t.Errorf("a split button is %v high, a button %v", g.H, plain.H)
	}
	button, arrow := split.Button.Bounds(), split.Arrow.Bounds()
	if button.X != g.X+1 || button.Y != g.Y+1 || button.H != g.H-2 || arrow.X+arrow.W != g.X+g.W-1 || arrow.X != button.X+button.W+1 {
		t.Errorf("segments %v and %v in a split button %v", button, arrow, g)
	}
	active := primary.Group.Bounds()
	if prime := box(t, tt, "prime"); active.H != prime.H {
		t.Errorf("a primary split button is %v high, a primary button %v", active.H, prime.H)
	}
	tt.SetWindowActive(false)
	inactive := primary.Group.Bounds()
	if prime := box(t, tt, "prime"); inactive.H != prime.H || inactive.W != active.W {
		t.Errorf("in an inactive window, a primary split button is %v, %v active, a primary button %v", inactive, active, prime)
	}
	rtl.Set(true)
	tt.SetWindowActive(true)
	tt.Frame()
	g, button, arrow = split.Group.Bounds(), split.Button.Bounds(), split.Arrow.Bounds()
	if arrow.X != g.X+1 || button.X != arrow.X+arrow.W+1 || button.X+button.W != g.X+g.W-1 {
		t.Errorf("right to left, segments %v and %v in a split button %v", button, arrow, g)
	}
}
