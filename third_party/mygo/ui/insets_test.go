package ui

import (
	"fmt"
	"testing"
	"time"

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
	if want := float32(1040 + 34); x.scroll.contentH != want {
		t.Errorf("the list scrolls over %v, want %v", x.scroll.contentH, want)
	}
	more.Set(true)
	tt.Frame()
	if list := box(t, tt, "list"); list.Y+list.H != 600 {
		t.Errorf("laid out anew, the list ends at %v", list.Y+list.H)
	}
	// Scrolled to its end, its last row comes out from under the inset.
	x.scrollOf().scrollY = x.scroll.contentH - tt.e.n(id).h
	tt.e.mark(id, dirtyPaint)
	tt.Frame()
	if r := box(t, tt, "last"); r.Y+r.H > 600-34+0.5 {
		t.Errorf("at the end, the last row ends at %v, under the inset", r.Y+r.H)
	}
	x.scrollOf().scrollY = x.scroll.contentH - tt.e.n(id).h - 34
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
	if want := float32(1060 + 148 + 34); x.scroll.contentH != want {
		t.Fatalf("contentH = %v, want %v", x.scroll.contentH, want)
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

	tt.SetInsets(0, 0, 0, 0) // the bars go
	tt.Frame()
	if first := box(t, tt, "first"); first.Y != 0 || x.scroll.contentH != 1140 {
		t.Fatalf("without insets, first child Y = %v in %v, want 0 in 1140", first.Y, x.scroll.contentH)
	}
}

// TestTitleScrollUnderLayers: the title bar follows the page alone, not a
// dialog or a menu over it, nor what scrolls in them.
func TestTitleScrollUnderLayers(t *testing.T) {
	dialog, popover := NewSignal(false), NewSignal(false)
	scroller := func(label string) Element {
		return ScrollView().Label(label).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(3000), style.NoShrink(true))
		})
	}
	tt := NewTester(func() {
		scroller("page")
		Dialog(dialog, func(panel Element) { scroller("dialog").Style(style.Height(300)) })
		at := Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(150), style.Width(100), style.Height(20))
		Popover(at, popover, func(panel Element) { scroller("popover").Style(style.Width(200), style.Height(300)) })
	}, 300, 600)
	h := &titleScrollHost{testHost: tt.h}
	tt.e.host = h
	tt.e.enableTouch()
	tt.SetInsets(148, 0, 34, 0)

	middle := Point{X: 150, Y: 300}
	tt.Scroll(middle, 0, 120)
	tt.Frame()
	last := func() float64 { return h.scrolls[len(h.scrolls)-1] }
	if last() != 120 {
		t.Fatalf("the page scrolled to 120, SetTitleScroll(%v)", last())
	}
	for name, open := range map[string]*Signal[bool]{"dialog": dialog, "popover": popover} {
		open.Set(true)
		tt.Advance(time.Second)
		if last() != 120 {
			t.Errorf("a %s open over the page: SetTitleScroll(%v)", name, last())
		}
		tt.Scroll(middle, 0, 50)
		tt.Frame()
		if y := tt.e.ext[tt.find(name)].scroll.scrollY; y != 50 {
			t.Fatalf("the %s scrolled to %v, want 50", name, y)
		}
		if last() != 120 {
			t.Errorf("a %s scrolled over the page: SetTitleScroll(%v)", name, last())
		}
		open.Set(false)
		tt.Advance(time.Second)
	}
	tt.Scroll(middle, 0, 30)
	tt.Frame()
	if last() != 150 {
		t.Errorf("the page scrolled on to 150, SetTitleScroll(%v)", last())
	}
}

// TestEndClearOfBottomInset: scrolled to its end, what goes on under the
// inset at the bottom shows its last row above it, however it got there,
// and no more than that once the inset changes, as the keyboard goes.
func TestEndClearOfBottomInset(t *testing.T) {
	var items []int
	for i := range 60 {
		items = append(items, i)
	}
	id := func(i int) int { return i }
	for _, kind := range []string{"scroll view", "list", "list of fixed rows", "grid"} {
		rows := map[int]Element{}
		var list *ListElement[int, int]
		pad := float32(0) // what the container and its cells pad below the last row
		header := NewSignal(true)
		tt := NewTester(func() {
			Show(header.Get, func() { Box().Style(style.Height(100), style.NoShrink(true)) })
			fill := style.Of(style.Width(style.Fill), style.Grow(1), style.Height(0))
			row := func(i int, _ ListRow) { rows[i] = Box().Style(style.Height(20), style.NoShrink(true)) }
			switch kind {
			case "scroll view":
				ScrollView().Style(fill).Children(func() {
					for i := range items {
						row(i, ListRow{})
					}
				})
			case "grid":
				GridView(items, id, row).CellSize(100, 32).Style(fill)
				pad = 8 + 6
			default:
				list = List(items, id, row).Style(fill)
				if kind == "list of fixed rows" {
					list.RowHeight(20)
				}
			}
		}, 300, 800)
		over := Point{X: 150, Y: 400}
		check := func(what string, inset float32) {
			t.Helper()
			tt.Frame()
			tt.Frame()
			h := tt.e.height
			if r := rows[59].Bounds(); abs32(r.Y+r.H+pad-(h-inset)) > 0.6 {
				t.Errorf("%s, %s: the last row ends at %v, not %v", kind, what, r.Y+r.H, h-inset-pad)
			}
		}
		tt.SetInsets(20, 0, 34, 0)
		tt.Frame()
		tt.Scroll(over, 0, 10000)
		check("scrolled to the end", 34)
		tt.Scroll(over, 0, -30)
		tt.Frame()
		tt.Scroll(over, 0, 10000)
		check("scrolled there again", 34)
		if list != nil {
			tt.Scroll(over, 0, -10000)
			tt.Frame()
			list.ScrollTo(59, style.End)
			check("ScrollTo", 34)
			tt.Scroll(over, 0, -10000)
			tt.Frame()
			list.ScrollToEnd()
			check("ScrollToEnd", 34)
		}
		for _, inset := range []float32{300, 0, 34} { // the keyboard comes, and goes
			tt.SetInsets(20, 0, inset, 0)
			tt.Frame()
			tt.Scroll(over, 0, 10000)
			check(fmt.Sprint("the inset now ", inset), inset)
		}
		tt.SetInsets(20, 0, 100, 0)
		tt.Frame()
		tt.Resize(300, 900) // as much higher as the inset
		tt.Frame()
		tt.Scroll(over, 0, 10000)
		check("the window higher", 100)
		header.Set(false) // as high as the inset too
		tt.Frame()
		tt.Scroll(over, 0, 10000)
		check("the header gone", 100)
	}
}

// TestListFillsBottomInset: a list's rows go on under the inset at the
// bottom as it lays out, not once it scrolls.
func TestListFillsBottomInset(t *testing.T) {
	var items []int
	for i := range 1000 {
		items = append(items, i)
	}
	rows := map[int]Element{}
	tt := NewTester(func() {
		List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			rows[i] = Box().Style(style.Height(20))
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 800)
	tt.SetInsets(20, 0, 300, 0)
	tt.Frame()
	if r := rows[38]; !r.Valid() || r.Bounds().Y != 780 {
		t.Errorf("no row at the bottom of the window: valid %v, at %v", r.Valid(), r.Bounds())
	}
}

// TestScrollIntoViewClearOfInsets: what scrolls into view under a bar the
// content goes on under, or under the keyboard, shows clear of them,
// aligned within what they leave.
func TestScrollIntoViewClearOfInsets(t *testing.T) {
	const top, bottom = 148, 300
	for _, list := range []bool{false, true} {
		for _, bar := range []bool{false, true} {
			if list && bar {
				continue // a list does not go on under the bar
			}
			for _, align := range []style.Alignment{0, style.Start, style.Center, style.End} {
				for _, from := range []float32{0, 380} { // the row under the keyboard, or the bar
					var items []int
					for i := range 60 {
						items = append(items, i)
					}
					var row Element
					tt := NewTester(func() {
						fill := style.Of(style.Width(style.Fill), style.Height(style.Fill))
						if list {
							List(items, func(i int) int { return i }, func(i int, _ ListRow) {
								el := Box().Style(style.Height(20))
								if i == 18 {
									row = el
								}
							}).Label("view").Style(fill)
							return
						}
						ScrollView().Label("view").Style(fill).Children(func() {
							for i := range items {
								el := Box().Style(style.Height(20), style.NoShrink(true))
								if i == 18 {
									row = el
								}
							}
						})
					}, 300, 800)
					if bar {
						tt.e.host = &titleScrollHost{testHost: tt.h}
						tt.e.enableTouch()
					}
					tt.SetInsets(top, 0, bottom, 0)
					tt.Frame()
					tt.Scroll(Point{X: 150, Y: 400}, 0, from)
					tt.Frame()
					row.ScrollIntoView(ScrollIntoViewOptions{Align: align})
					tt.Frame()
					want := float32(800 - bottom - 20) // at the bottom of what shows
					switch {
					case align == style.Start, align == 0 && from > 0:
						want = top
					case align == style.Center:
						want = top + (800-top-bottom)/2 - 10
					}
					if y := row.Bounds().Y; abs32(y-want) > 0.6 {
						t.Errorf("list %v, under a bar %v, align %v from %v: the row shows at %v, not %v", list, bar, align, from, y, want)
					}
				}
			}
		}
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
