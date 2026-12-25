package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestTextAreaScrollbarDrag drags the thumb of a long text area's scroll
// bar and presses its track, as a scroll container's (issue #3196): the
// press scrolls the text, selects none of it and leaves the focus.
func TestTextAreaScrollbarDrag(t *testing.T) {
	var b strings.Builder
	for i := range 200 {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteByte('\n')
	}
	s := NewSignal(b.String())
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(300), style.Height(200))
	}, 400, 300)
	ed := editOf(t, tt, "area")
	r := box(t, tt, "area")
	tt.MoveTo(Point{r.X + 50, r.Y + 50})
	g := ed.ownBarGeometry(r)
	if !g.vertical || g.horizontal {
		t.Fatalf("the bars are %+v", g)
	}
	// The thumb, dragged 20 DIPs down, scrolls as far through the text as
	// along the track.
	tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.PressButton(Point{tx, ty}, 0, 1)
	if tt.e.barDrag.id != ed.id {
		t.Fatalf("a press on the thumb drags %v, want the text area %v", tt.e.barDrag.id, ed.id)
	}
	tt.MoveTo(Point{tx - 40, ty + 20})
	travel := g.vTrack.H - g.v.H
	if want := 20 * (g.contentH - g.viewH) / travel; !near(ed.scrollY, want) {
		t.Errorf("dragged 20 DIPs, scrolled to %v, want %v", ed.scrollY, want)
	}
	tt.ReleaseButton(Point{tx - 40, ty + 20}, 0)
	if tt.e.barDrag.id != 0 {
		t.Error("the drag goes on after the release")
	}
	if a, b := ed.sel(); a != b {
		t.Errorf("dragging the thumb selected %d-%d", a, b)
	}
	if tt.e.focused != 0 {
		t.Error("a press on the bar focused the text area")
	}
	// A press on the track below the thumb pages down.
	was := ed.scrollY
	g = ed.ownBarGeometry(r)
	at := Point{tx, g.v.Y + g.v.H + 10}
	tt.MoveTo(at)
	tt.PressButton(at, 0, 1)
	tt.ReleaseButton(at, 0)
	if ed.scrollY <= was {
		t.Errorf("a press on the track scrolled from %v to %v", was, ed.scrollY)
	}
	if a, b := ed.sel(); a != b || tt.e.focused != 0 {
		t.Errorf("a press on the track selected %d-%d, focused %v", a, b, tt.e.focused)
	}
	// Over the bar, the arrow, as over a scroll container's.
	tt.MoveTo(Point{tx, ty})
	if tt.e.cursor != style.CursorDefault {
		t.Errorf("over the bar the cursor is %v", tt.e.cursor)
	}
	// A press beside it, on the text, still places the caret.
	tt.Press(Point{r.X + 30, r.Y + 30}, 0)
	tt.Release(Point{r.X + 30, r.Y + 30})
	if tt.e.focused != ed.id {
		t.Error("a press on the text did not focus it")
	}
}

// TestTextAreaNoWrapScrollbarDrag drags the thumb of a NoWrap text area's
// scroll bar along its bottom, which scrolls the text sideways.
func TestTextAreaNoWrapScrollbarDrag(t *testing.T) {
	tt, _, ed := noWrapArea(t, noWrapURLs, true)
	r := box(t, tt, "area")
	tt.MoveTo(Point{r.X + 50, r.Y + 50})
	g := ed.ownBarGeometry(r)
	if !g.horizontal {
		t.Fatalf("the bars are %+v", g)
	}
	tx, ty := g.h.X+g.h.W/2, g.h.Y+g.h.H/2
	tt.PressButton(Point{tx, ty}, 0, 1)
	tt.MoveTo(Point{tx + 30, ty - 20})
	lo, _ := ed.extentX(ed.viewW)
	travel := g.hTrack.W - g.h.W
	if want := lo + 30*(g.contentW-g.viewW)/travel; !near(ed.scrollX, want) {
		t.Errorf("dragged 30 DIPs, scrolled sideways to %v, want %v", ed.scrollX, want)
	}
	tt.ReleaseButton(Point{tx + 30, ty - 20}, 0)
	if a, b := ed.sel(); a != b || tt.e.focused != 0 {
		t.Errorf("dragging the thumb selected %d-%d, focused %v", a, b, tt.e.focused)
	}
}

// TestTextAreaScrollbarsHidden hides a text area's bars, both or one, as
// a scroll container's: it paints none, a press where one was goes to the
// text, and the wheel still scrolls it. Shown again, they are back.
func TestTextAreaScrollbarsHidden(t *testing.T) {
	line := strings.Repeat("a long line ", 20) + "\n"
	value := NewSignal(strings.Repeat(line, 60))
	visible, horizontal, vertical := NewSignal(true), NewSignal(true), NewSignal(true)
	thumb := style.RGB(240, 20, 30)
	tt := NewTester(func() {
		th := *LightTheme()
		th.Scrollbar = thumb
		Current().SetTheme(&th)
		area := TextArea(value).Label("area").Style(style.Width(300), style.Height(200), style.NoWrap(true))
		Effect(func() { area.Scrollbars(visible.Get()) })
		Effect(func() { area.ScrollbarAxes(horizontal.Get(), vertical.Get()) })
	}, 400, 300)
	defer tt.Close()
	ed := editOf(t, tt, "area")
	r := box(t, tt, "area")
	g := ed.ownBarGeometry(r)
	if !g.vertical || !g.horizontal {
		t.Fatalf("the bars are %+v", g)
	}
	v := Point{g.v.X + g.v.W/2, g.v.Y + g.v.H/2}
	h := Point{g.h.X + g.h.W/2, g.h.Y + g.h.H/2}
	for _, c := range []struct {
		name                          string
		visible, horizontal, vertical bool
	}{
		{"shown", true, true, true},
		{"hidden", false, true, true},
		{"no horizontal", true, false, true},
		{"no vertical", true, true, false},
		{"shown again", true, true, true},
	} {
		visible.Set(c.visible)
		horizontal.Set(c.horizontal)
		vertical.Set(c.vertical)
		tt.Frame()
		img := tt.Image()
		for _, b := range []struct {
			name string
			at   Point
			want bool
		}{{"vertical", v, c.visible && c.vertical}, {"horizontal", h, c.visible && c.horizontal}} {
			px := img.RGBAAt(int(b.at.X), int(b.at.Y))
			if got := px.R == thumb.R && px.G == thumb.G && px.B == thumb.B; got != b.want {
				t.Errorf("%s: the %s bar paints: %v, want %v", c.name, b.name, got, b.want)
			}
			tt.MoveTo(b.at)
			tt.PressButton(b.at, 0, 1)
			if got := tt.e.barDrag.id == ed.id; got != b.want {
				t.Errorf("%s: a press on the %s bar drags it: %v, want %v", c.name, b.name, got, b.want)
			}
			tt.ReleaseButton(b.at, 0)
		}
	}
	visible.Set(false)
	tt.Frame()
	was := ed.scrollY
	tt.Scroll(Point{r.X + 50, r.Y + 50}, 0, 100)
	if ed.scrollY <= was {
		t.Errorf("with its bars hidden the wheel scrolled from %v to %v", was, ed.scrollY)
	}
}
