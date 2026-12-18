package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestSafeArea: Context.SafeArea reads the window's insets as a signal,
// and a scroll container ending at the bottom of what they leave goes on
// under the inset there, its content scrolling as far again, while what
// what it holds lays out as before; it stays so as the view lays out
// anew, and the pointer reaches it under the inset.
func TestSafeArea(t *testing.T) {
	var safe Insets
	more := NewSignal(false)
	taps := 0
	tt := NewTester(func() {
		c := Current()
		Effect(func() { safe = c.SafeArea().Get() })
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("still").Style(style.Height(40), style.NoShrink(true))
			ScrollView().Label("list").Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
				Show(more, func() { Text("More") })
				Box().Label("last").Style(style.Height(40), style.NoShrink(true)).OnClick(func() { taps++ })
			})
		})
	}, 300, 600)
	tt.SetInsets(20, 0, 34, 0)
	tt.Frame()
	if safe != (Insets{20, 0, 34, 0}) {
		t.Errorf("SafeArea reads %+v", safe)
	}
	list := box(t, tt, "list")
	if end := list.Y + list.H; end != 600 {
		t.Errorf("the list ends at %v, not the window's bottom", end)
	}
	id := tt.find("list")
	x := tt.e.ext[id]
	if want := float32(1040 + 34); x.contentH != want {
		t.Errorf("the list scrolls over %v, want %v", x.contentH, want)
	}
	more.Set(true)
	tt.Frame()
	if list := box(t, tt, "list"); list.Y+list.H != 600 {
		t.Errorf("laid out anew, the list ends at %v", list.Y+list.H)
	}
	// Scrolled to its end, its last row comes out from under the inset.
	x.scrollY = x.contentH - tt.e.n(id).h
	tt.e.mark(id, dirtyPaint)
	tt.Frame()
	if r := box(t, tt, "last"); r.Y+r.H > 600-34+0.5 {
		t.Errorf("at the end, the last row ends at %v, under the inset", r.Y+r.H)
	}
	x.scrollY = x.contentH - tt.e.n(id).h - 34
	tt.e.mark(id, dirtyPaint)
	tt.Frame()
	tt.ClickAt(Point{X: 150, Y: 590})
	if taps != 1 {
		t.Errorf("a click under the inset tapped the last row there %d times", taps)
	}
	tt.SetInsets(20, 0, 0, 0)
	tt.Frame()
	if safe.Bottom != 0 {
		t.Errorf("SafeArea did not follow: %+v", safe)
	}
}

type titleScrollHost struct {
	*testHost
	scrolls []float64
}

func (h *titleScrollHost) TitleScrolls() bool { return true }

func (h *titleScrollHost) SetTitleScroll(y float64) {
	h.scrolls = append(h.scrolls, y)
}

func TestTitleScrollAndExtendUnderTop(t *testing.T) {
	more := NewSignal(false)
	tt := NewTester(func() {
		ScrollView().Label("list").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("first").Style(style.Height(60), style.NoShrink(true))
			Box().Style(style.Height(1000), style.NoShrink(true))
			Show(more, func() { Box().Style(style.Height(80), style.NoShrink(true)) })
		})
	}, 300, 600)
	h := &titleScrollHost{testHost: tt.h}
	tt.e.host = h
	tt.e.enableTouch()

	tt.SetInsets(148, 0, 34, 0)
	tt.Frame()

	list := box(t, tt, "list")
	if list.Y != 0 || list.H != 600 {
		t.Fatalf("list box = %+v, want Y=0 H=600", list)
	}
	first := box(t, tt, "first")
	if first.Y != 148 {
		t.Fatalf("first child starts at Y=%v, want 148 (under top inset)", first.Y)
	}
	id := tt.find("list")
	x := tt.e.ext[id]
	if want := float32(1060 + 148 + 34); x.contentH != want {
		t.Fatalf("contentH = %v, want %v", x.contentH, want)
	}
	if len(h.scrolls) == 0 || h.scrolls[len(h.scrolls)-1] != 0 {
		t.Fatalf("initial title scrolls = %v, want 0", h.scrolls)
	}

	tt.Scroll(Point{X: 150, Y: 300}, 0, 120)
	tt.Frame()
	if got := h.scrolls[len(h.scrolls)-1]; got != 120 {
		t.Fatalf("after scroll down, last SetTitleScroll = %v, want 120", got)
	}
	if first := box(t, tt, "first"); first.Y != 28 {
		t.Fatalf("after scroll 120, first child Y = %v, want 28 (under translucent bar)", first.Y)
	}

	more.Set(true)
	tt.Frame()
	if list := box(t, tt, "list"); list.Y != 0 || list.H != 600 {
		t.Fatalf("after relayout, list box = %+v, want Y=0 H=600", list)
	}

	tt.Scroll(Point{X: 150, Y: 300}, 0, -120)
	tt.Frame()
	if got := h.scrolls[len(h.scrolls)-1]; got != 0 {
		t.Fatalf("after scroll back to top, last SetTitleScroll = %v, want 0", got)
	}
}

// TestReserved: Context.Reserved reads what the system keeps of the
// window as a signal, which an equal report does not wake, and maps it to
// the content's DIPs as the content zooms.
func TestReserved(t *testing.T) {
	var got Reserved
	runs := 0
	tt := NewTester(func() {
		c := Current()
		Effect(func() { got = c.Reserved().Get(); runs++ })
		Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 669, 951)
	if runs != 1 || got.VerticalBar != 0 || got.Divisions != nil {
		t.Fatalf("before any report: %d runs, %+v", runs, got)
	}
	fold := Reserved{Divisions: []Rect{{0, 455.5, 669, 40}}, Occlusions: []Rect{{300, 10, 60, 30}}, VerticalBar: SideRight}
	tt.SetReserved(fold)
	if runs != 2 || !reservedEqual(got, fold) {
		t.Errorf("after a report: %d runs, %+v", runs, got)
	}
	tt.SetReserved(Reserved{Divisions: []Rect{{0, 455.5, 669, 40}}, Occlusions: []Rect{{300, 10, 60, 30}}, VerticalBar: SideRight})
	if runs != 2 {
		t.Errorf("an equal report ran the effect again")
	}
	tt.SetZoom(2)
	if want := (Rect{0, 227.75, 334.5, 20}); runs != 3 || len(got.Divisions) != 1 || got.Divisions[0] != want {
		t.Errorf("zoomed 2: %d runs, %+v, want the fold at %+v", runs, got.Divisions, want)
	}
	tt.SetReserved(Reserved{VerticalBar: SideLeft})
	if runs != 4 || got.Divisions != nil || got.VerticalBar != SideLeft {
		t.Errorf("the bar on the left: %d runs, %+v", runs, got)
	}
	tt.SetReserved(Reserved{})
	if runs != 5 || got.Divisions != nil || got.VerticalBar != 0 {
		t.Errorf("open flat: %d runs, %+v", runs, got)
	}
}
