package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// recordClicks has an element note the count of clicks of its presses,
// and of its releases in ups.
func recordClicks(downs, ups *[]int) func(PointerEvent) {
	return func(ev PointerEvent) {
		switch ev.Kind {
		case PointerPress:
			*downs = append(*downs, ev.Clicks)
		case PointerRelease:
			if ups != nil {
				*ups = append(*ups, ev.Clicks)
			}
		}
	}
}

// An element hears the count of clicks with a press and its release, and
// each button counts its own.
func TestHandlerClickCount(t *testing.T) {
	var clicks []int
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerPress || ev.Kind == PointerRelease {
				clicks = append(clicks, ev.Clicks)
			}
		})
	}, 100, 100)
	p := Point{50, 50}
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	tt.RightClickAt(p)
	tt.ClickCount(p, 1)
	if want := []int{1, 1, 2, 2, 1, 1, 1, 1}; !slices.Equal(clicks, want) {
		t.Fatalf("presses and releases heard clicks %v, want %v", clicks, want)
	}
}

// A release carries its press's count, though another button went down
// meanwhile.
func TestReleaseCarriesPressCount(t *testing.T) {
	var downs, ups []int
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).OnPointer(recordClicks(&downs, &ups))
	}, 100, 100)
	p := Point{50, 50}
	tt.ClickCount(p, 1)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 50, Clicks: 2})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 50, Button: 1, Clicks: 1})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 50})
	if want := []int{1, 2}; !slices.Equal(ups, want) {
		t.Fatalf("releases heard clicks %v, want %v", ups, want)
	}
}

// A click that puts another element under the pointer does not make the
// next click, on it, a double click, though the system counts two.
func TestClickOnNewElementIsNotDouble(t *testing.T) {
	opened := NewSignal(false)
	var rowClicks []int
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Children(func() {
			Show(func() bool { return !opened.Get() }, func() {
				Button("Open").Style(style.Width(100), style.Height(40)).OnClick(func() { opened.Set(true) })
			})
			Show(opened.Get, func() {
				Box().Style(style.Width(100), style.Height(40)).OnPointer(recordClicks(&rowClicks, nil))
			})
		})
	}, 200, 100)
	tt.ClickCount(Point{50, 20}, 1)
	if !opened.Peek() {
		t.Fatal("the click did not open")
	}
	tt.ClickCount(Point{50, 20}, 2)
	if !slices.Equal(rowClicks, []int{1}) {
		t.Fatalf("the first click on the new element counted %v", rowClicks)
	}
}

// The system's count, as macOS's, starts over on another element than
// the last press's: a click then a click on its neighbor is no double
// click, and the release carries the count its press got.
func TestBackendCountPerElement(t *testing.T) {
	var a, b, aUp, bUp []int
	tt := NewTester(func() {
		Row().Children(func() {
			Box().Style(style.Width(50), style.Height(50)).OnPointer(recordClicks(&a, &aUp))
			Box().Style(style.Width(50), style.Height(50)).OnPointer(recordClicks(&b, &bUp))
		})
	}, 100, 50)
	for i, x := range []float32{25, 75, 75, 75, 25} {
		tt.ClickCount(Point{x, 25}, i+1)
	}
	if !slices.Equal(a, []int{1, 1}) || !slices.Equal(b, []int{1, 2, 3}) {
		t.Fatalf("the left box heard clicks %v and the right %v, want [1 1] and [1 2 3]", a, b)
	}
	if !slices.Equal(aUp, a) || !slices.Equal(bUp, b) {
		t.Errorf("the releases carried %v and %v", aUp, bUp)
	}
}

// Two elements taking presses in one focusable element count apart: the
// element pressed is the innermost that takes the press.
func TestBackendCountPerHandlerInFocusable(t *testing.T) {
	var a, b []int
	tt := NewTester(func() {
		Row().Focusable().Label("Grid").Children(func() {
			Box().Style(style.Width(50), style.Height(50)).OnPointer(recordClicks(&a, nil))
			Box().Style(style.Width(50), style.Height(50)).OnPointer(recordClicks(&b, nil))
		})
	}, 100, 50)
	for i, x := range []float32{25, 75, 75} {
		tt.ClickCount(Point{x, 25}, i+1)
	}
	if !slices.Equal(a, []int{1}) || !slices.Equal(b, []int{1, 2}) {
		t.Fatalf("the left box heard clicks %v and the right %v, want [1] and [1 2]", a, b)
	}
}

// barTrack returns, in the window, a point on the vertical track of the
// scroll container sc below its thumb, and one on the content beside it.
func barTrack(tt *Tester, sc Element) (bar, content Point) {
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	y := g.v.Y + g.v.H + 20
	return Point{g.vTrack.X + g.vTrack.W/2, y}, Point{g.vTrack.X - 1, y}
}

// A press the scroll bar takes is of no element: a click on the content,
// one on the bar beside it, and one on the content again make no double
// click.
func TestScrollbarPressStartsOver(t *testing.T) {
	var clicks []int
	var sc Element
	tt := NewTester(func() {
		sc = ScrollView().Style(style.Width(300), style.Height(200)).Children(func() {
			Box().Style(style.Width(300), style.Height(2000), style.NoShrink(true)).OnPointer(recordClicks(&clicks, nil))
		})
	}, 300, 200)
	tt.MoveTo(Point{150, 100})
	bar, content := barTrack(tt, sc)
	tt.MoveTo(content)
	tt.ClickCount(content, 1)
	tt.ClickCount(bar, 2)
	tt.ClickCount(content, 3)
	if !slices.Equal(clicks, []int{1, 1}) {
		t.Fatalf("the content heard clicks %v, want [1 1]", clicks)
	}
}

// A hidden scroll bar takes no press: one on its track before the
// pointer showed it, as the first click into a window, goes to the row
// under it. Once the pointer moving shows the bar, a press there pages,
// and once the pointer leaves and it hides again, a press goes to the row
// again.
func TestHiddenScrollbarPassesPress(t *testing.T) {
	var sc Element
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sc = ScrollView().Style(style.Width(100), style.Height(200), style.NoShrink(true)).Children(func() {
				Box().Style(style.Width(100), style.Height(800), style.NoShrink(true)).OnClick(func() { clicks++ })
			})
		})
	}, 200, 200)
	scrollY := func() float32 { _, y := tt.e.scrollOffset(tt.e.x(sc.node())); return y }
	// The track's place, with the bar shown, then hidden again.
	tt.MoveTo(Point{50, 50})
	bar, _ := barTrack(tt, sc)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerLeave})
	tt.Frame()
	press := func() {
		// As the first click into a window: no move before it.
		tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(bar.X), Y: float64(bar.Y), Clicks: 1})
		tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(bar.X), Y: float64(bar.Y)})
		tt.Frame()
	}
	press()
	if clicks != 1 || scrollY() != 0 {
		t.Fatalf("a press on the hidden track made %d clicks and scrolled to %v, want 1 and 0", clicks, scrollY())
	}
	tt.MoveTo(bar)
	if !tt.e.barsShown(sc.node(), tt.e.ext[sc.node()]) {
		t.Fatal("the bar does not show with the pointer moving over the container")
	}
	press()
	if clicks != 1 || scrollY() == 0 {
		t.Fatalf("a press on the track showing made %d clicks and scrolled to %v, want 1 and down a page", clicks, scrollY())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.PointerLeave})
	tt.Frame()
	scrolled := scrollY()
	press()
	if clicks != 2 || scrollY() != scrolled {
		t.Fatalf("a press on the track hidden again made %d clicks and scrolled from %v to %v, want 2 and no scrolling", clicks, scrolled, scrollY())
	}
}

// A release that comes while an element handles its press, through a
// main loop run nested, as GTK's clipboard waits do, ends the press: the
// element hears it after the press, and is clicked.
func TestReleaseDuringPress(t *testing.T) {
	var events []PointerEventKind
	clicked := 0
	var tt *Tester
	tt = NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).OnClick(func() { clicked++ }).OnPointer(func(ev PointerEvent) {
			events = append(events, ev.Kind)
			if ev.Kind == PointerPress {
				tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 50})
			}
		})
	}, 100, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 50, Clicks: 1})
	tt.Frame()
	if tt.e.pressed != 0 {
		t.Error("the press outlived its release")
	}
	if want := []PointerEventKind{PointerPress, PointerRelease}; !slices.Equal(events, want) {
		t.Errorf("the element heard %v, want %v", events, want)
	}
	if clicked != 1 {
		t.Errorf("the element was clicked %d times, want 1", clicked)
	}
}

// A release that comes with moves before a frame, and the window losing
// the focus before the next frame, click the element once: the release
// ended the press, and the blur ends no other.
func TestBlurAfterReleaseOfDrag(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).OnClick(func() { clicks++ })
	}, 100, 100)
	tt.Press(Point{20, 50}, 0)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 50})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 40, Y: 50})
	tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
	tt.Frame()
	if tt.e.pressed != 0 || clicks != 1 {
		t.Errorf("let go, then the window lost the focus: still pressed %v, %d clicks, want 1", tt.e.pressed != 0, clicks)
	}
}

// Enter on an element just released, before a frame, clicks it again:
// it hears both clicks.
func TestEnterAfterReleaseOfDrag(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Focusable().OnClick(func() { clicks++ })
	}, 100, 100)
	shift := platform.Modifiers(Shift)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 50, Mods: shift, Clicks: 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 50, Mods: shift})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 30, Y: 50, Mods: shift})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEnter)})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(KeyEnter)})
	tt.Frame()
	if clicks != 2 {
		t.Errorf("Shift-clicked, then Enter before a frame: %d clicks, want 2", clicks)
	}
}

// A press that moves what it pressed into another container, as a
// Command-click on a link in a terminal opening a side panel beside it,
// makes the element anew there: the release of that press, whose element
// went, reaches no element, and the next click on the element moved is a
// press and a release of its own.
func TestPressOfElementGoneReleases(t *testing.T) {
	split := NewSignal(false)
	var heard []PointerEventKind
	element := func() {
		Box().Style(style.Width(100), style.Height(100)).OnPointer(func(ev PointerEvent) {
			heard = append(heard, ev.Kind)
			if ev.Kind == PointerPress {
				split.Set(true)
			}
		})
	}
	tt := NewTester(func() {
		Row().Children(func() {
			Show(func() bool { return !split.Get() }, element)
			Show(split.Get, func() {
				Column().Children(element)
			})
		})
	}, 200, 100)
	tt.Press(Point{50, 50}, 0)
	tt.Release(Point{50, 50})
	if !split.Peek() || !slices.Equal(heard, []PointerEventKind{PointerPress}) || tt.e.pressed != 0 {
		t.Fatalf("pressed and released: split %v, heard %v, still pressed %v", split.Peek(), heard, tt.e.pressed != 0)
	}
	heard = nil
	tt.ClickAt(Point{50, 50})
	if !slices.Equal(heard, []PointerEventKind{PointerPress, PointerRelease}) {
		t.Errorf("the next click on the element moved: heard %v", heard)
	}
}
