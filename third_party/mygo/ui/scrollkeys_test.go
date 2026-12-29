package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// rowsView is a scroll view of 1,000 rows 28 high in a window 300 high,
// tracked by s, beside a slider.
func rowsView(s *ScrollState, volume *Signal[float64]) func() {
	return func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().TrackScroll(s).Style(style.Padding(0), style.AlignSelf(style.Stretch)).Children(func() {
				for i := range 1000 {
					Text(fmt.Sprintf("Row %d", i)).Style(style.Height(28), style.NoShrink(true))
				}
			})
			Slider(volume, 0, 100).Label("Volume").Style(style.Width(100))
		})
	}
}

func TestKeyboardScrolling(t *testing.T) {
	s := NewScrollState()
	volume := NewSignal(40.0)
	tt := NewTester(rowsView(s, volume), 400, 300)
	h := s.MaxY()
	if h != 1000*28-300 {
		t.Fatalf("the rows reach %v", h)
	}
	// Without a focus, keys scroll what the pointer is over, although the
	// slider elsewhere takes arrow keys while it has the focus.
	r, _ := tt.Find("Row 1")
	tt.MoveTo(r.Center())
	tt.Key(0, KeyDown)
	if y := s.Y(); y != 40 {
		t.Fatalf("Down scrolled to %v", y)
	}
	// A page keeps a line of the last one in view.
	tt.Key(0, KeyPageDown)
	if y := s.Y(); y != 300 {
		t.Errorf("PageDown scrolled to %v, want 300", y)
	}
	tt.Key(0, KeySpace)
	if y := s.Y(); y != 560 {
		t.Errorf("Space scrolled to %v, want 560", y)
	}
	tt.Key(Shift, KeySpace)
	tt.Key(0, KeyPageUp)
	if y := s.Y(); y != 40 {
		t.Errorf("Shift+Space and PageUp scrolled to %v, want 40", y)
	}
	tt.Key(0, KeyEnd)
	if y := s.Y(); y != h {
		t.Errorf("End scrolled to %v, want %v", y, h)
	}
	if !tt.HasText("Row 999") {
		t.Error("the last row is not in view")
	}
	tt.Key(0, KeyHome)
	if y := s.Y(); y != 0 {
		t.Errorf("Home scrolled to %v", y)
	}
	// It does not scroll sideways, and Up at the top takes nothing.
	tt.Key(0, KeyRight)
	tt.Key(0, KeyUp)
	if s.X() != 0 || s.Y() != 0 {
		t.Errorf("Right and Up at the top scrolled to %v, %v", s.X(), s.Y())
	}

	// The focused slider takes the arrow keys.
	if err := tt.Focus("Volume"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	if v := volume.Peek(); v <= 40 {
		t.Errorf("the slider did not take Right: at %v", v)
	}
	if s.Y() != 0 {
		t.Errorf("Right on the slider scrolled to %v", s.Y())
	}
	// No container holds the focus: the keys the slider leaves scroll
	// what the pointer is over.
	tt.Key(Cmd, KeyEnd)
	if s.Y() != h {
		t.Errorf("Cmd+End with the focus outside scrolled to %v, want %v", s.Y(), h)
	}
}

// The keys scroll the container around the focus, sideways too, and
// leave a text input's keys alone.
func TestKeyboardScrollingAroundTheFocus(t *testing.T) {
	s := NewScrollState()
	draft := NewSignal("")
	clicks := 0
	tt := NewTester(func() {
		Box().TrackScroll(s).Style(style.Width(300), style.Height(200), style.Overflow(style.ScrollBoth)).Children(func() {
			Column().Style(style.Width(1000), style.Height(1000), style.NoShrink(true)).Children(func() {
				Button("Open").OnClick(func() { clicks++ })
				TextInput(draft).Label("Name").Style(style.Width(200))
			})
		})
	}, 400, 400)
	if err := tt.Focus("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	if s.X() != 40 || s.Y() != 40 {
		t.Errorf("Right and Down scrolled to %v, %v; want 40, 40", s.X(), s.Y())
	}
	tt.Key(0, KeyLeft)
	if s.X() != 0 {
		t.Errorf("Left scrolled to %v", s.X())
	}
	// Space presses the button rather than scrolling.
	tt.Key(0, KeySpace)
	if clicks != 1 || s.Y() != 40 {
		t.Errorf("Space: %d clicks, at %v", clicks, s.Y())
	}
	tt.Key(Cmd, KeyEnd)
	if s.Y() != 800 {
		t.Errorf("Cmd+End scrolled to %v, want 800", s.Y())
	}
	tt.Key(0, KeyHome)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []Key{KeyDown, KeyPageDown, KeyEnd, KeySpace} {
		tt.Key(0, k)
	}
	if s.X() != 0 || s.Y() != 0 {
		t.Errorf("the keys of a text input scrolled to %v, %v", s.X(), s.Y())
	}
}

// A focused link takes Enter alone, as in a web page (WAI-ARIA's link
// pattern): Space scrolls the container around it, as elsewhere, and a
// button still takes both.
func TestLinkTakesEnterAlone(t *testing.T) {
	s := NewScrollState()
	links, buttons := 0, 0
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Height(100)).Children(func() {
			Link("Docs", "").OnClick(func() { links++ })
			Button("Save").OnClick(func() { buttons++ })
			Box().Style(style.Width(300), style.Height(1000), style.NoShrink(true))
		})
	}, 300, 100)
	if err := tt.Focus("Docs"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeySpace)
	if links != 0 {
		t.Fatalf("Space on a focused link made %d clicks", links)
	}
	if s.Y() == 0 {
		t.Error("Space on a focused link does not scroll its container")
	}
	tt.Key(0, KeyEnter)
	if links != 1 {
		t.Fatalf("Enter on a focused link made %d clicks, want 1", links)
	}
	if err := tt.Focus("Save"); err != nil {
		t.Fatal(err)
	}
	y := s.Y()
	tt.Key(0, KeySpace)
	tt.Key(0, KeyEnter)
	if buttons != 2 || s.Y() != y {
		t.Errorf("a button took %d of Space and Enter, the view at %v from %v", buttons, s.Y(), y)
	}
}

// The keys scroll a virtual list under the pointer that does not have the
// focus, by its rows' heights.
func TestKeyboardScrollingList(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, textRow).RowHeight(20).Style(style.Padding(0))
	}, 300, 400)
	tt.MoveTo(Point{100, 100})
	off := func() float64 { o, _, _ := l.v.bar(); return o }
	tt.Key(0, KeyDown)
	if o := off(); o != 40 {
		t.Fatalf("Down scrolled the list to %v, want 40", o)
	}
	tt.Key(0, KeyPageDown)
	if o := off(); o != 400 {
		t.Errorf("PageDown scrolled the list to %v, want 400", o)
	}
	tt.Key(0, KeyEnd)
	if !tt.HasText("Row 999") {
		t.Errorf("End: the last row is not in view, at %v", off())
	}
	tt.Key(0, KeyHome)
	if o := off(); o != 0 || !tt.HasText("Row 0") {
		t.Errorf("Home scrolled the list to %v", o)
	}
}

// Assistive technology scrolls by a page what is around an element, the
// innermost container that can go that way, and hears whether one did
// (platform.AccessScrollDown).
func TestAccessibilityScrollsByPage(t *testing.T) {
	outer, inner := NewScrollState(), NewScrollState()
	tt := NewTester(func() {
		Column().TrackScroll(outer).Style(style.Width(300), style.Height(400), style.Overflow(style.Scroll)).Children(func() {
			Box().TrackScroll(inner).Style(style.Width(300), style.Height(200), style.NoShrink(true), style.Overflow(style.ScrollBoth)).Children(func() {
				Column().Style(style.Width(400), style.Height(300), style.NoShrink(true)).Children(func() {
					Button("Open")
				})
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 400, 400)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	id := accessHaving(t, tt.h.access, RoleButton, "Open").ID
	for i, step := range []struct {
		action         platform.AccessActionKind
		did            bool
		x, y, outsideY float64
	}{
		{platform.AccessScrollUp, false, 0, 0, 0},
		{platform.AccessScrollLeft, false, 0, 0, 0},
		{platform.AccessScrollRight, true, 100, 0, 0},
		{platform.AccessScrollRight, false, 100, 0, 0},
		{platform.AccessScrollLeft, true, 0, 0, 0},
		{platform.AccessScrollDown, true, 0, 100, 0}, // to its end
		{platform.AccessScrollDown, true, 0, 100, 360},
		{platform.AccessScrollUp, true, 0, 0, 360},
		{platform.AccessScrollUp, true, 0, 0, 0},
	} {
		did := tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: id, Action: step.action})
		tt.Frame()
		if x, y, o := float64(inner.X()), float64(inner.Y()), float64(outer.Y()); did != step.did || x != step.x || y != step.y || o != step.outsideY {
			t.Errorf("step %d: %v at %v, %v in %v; want %+v", i, did, x, y, o, step)
		}
	}
}

// A list goes on by a page from any of its rows, as from the last one
// made, below its edge, which assistive technology has gone on to.
func TestAccessibilityScrollsListByPage(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, textRow).RowHeight(20).Style(style.Padding(0))
	}, 300, 400)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	off := func() float64 { o, _, _ := l.v.bar(); return o }
	row := func() uint64 {
		var last platform.AccessNode
		for _, n := range tt.h.access.Nodes {
			if n.Role == RoleListItem {
				last = n
			}
		}
		return last.ID
	}
	for i, want := range []float64{360, 720} {
		if did := tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: row(), Action: platform.AccessScrollDown}); !did || off() != want {
			t.Fatalf("page %d down: %v, at %v, want %v", i+1, did, off(), want)
		}
	}
	for _, want := range []bool{true, true, false} {
		if did := tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: row(), Action: platform.AccessScrollUp}); did != want {
			t.Errorf("up: %v at %v, want %v", did, off(), want)
		}
	}
}
