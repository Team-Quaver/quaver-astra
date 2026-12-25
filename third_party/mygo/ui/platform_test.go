package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// DragRegionAt tells a backend whether a finger landing would move the
// window, which Windows then leaves to the system's mouse (#1712): on a
// DragWindow handle, not on a button inside it, the content below, or a
// handle that scrolls, which the finger scrolls instead.
func TestDragRegionAt(t *testing.T) {
	closes := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Row().Style(style.Width(400), style.Height(40)).DragWindow().Children(func() {
				Box().Style(style.Width(300), style.Height(40))
				Button("Close").OnClick(func() { closes++ })
			})
			Row().Style(style.Align(style.Start)).Children(func() {
				ScrollView().Style(style.Width(100), style.Height(260), style.Grow(-1)).DragWindow().Children(func() {
					Box().Style(style.Width(100), style.Height(1000), style.NoShrink(true))
				})
				ScrollView().Style(style.Width(100), style.Height(260), style.Grow(-1)).DragWindow().Children(func() {
					Box().Style(style.Width(100), style.Height(100))
				})
				Box().Style(style.Width(200), style.Height(260))
			})
		})
	}, 400, 300)
	closeBox, _ := tt.Find("Close")
	for _, c := range []struct {
		name string
		p    Point
		want bool
	}{
		{"the title bar", Point{100, 20}, true},
		{"its button", closeBox.Center(), false},
		{"a sidebar that scrolls", Point{50, 150}, false},
		{"one with nothing to scroll", Point{150, 150}, true},
		{"the content", Point{300, 150}, false},
	} {
		if got := tt.DragRegionAt(c.p); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if tt.e.pressed != 0 || tt.WindowDrags() != 0 {
		t.Error("asking pressed an element, or moved the window")
	}
	// A press on the title bar moves the window; one on its button
	// clicks it.
	tt.ClickAt(Point{100, 20})
	tt.ClickAt(closeBox.Center())
	if tt.WindowDrags() != 1 || closes != 1 {
		t.Errorf("the window moved %d times, the button was clicked %d times", tt.WindowDrags(), closes)
	}
}

// SurfaceScrollsAt tells a native sheet host whether a vertical drag at p
// belongs to a scrollable or vertically draggable element of the content.
func TestSurfaceScrollsAt(t *testing.T) {
	refreshing := NewSignal(false)
	var list Element
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(400)).Children(func() {
			Box().Style(style.Width(300), style.Height(60), style.NoShrink(true))
			list = ScrollView().Style(style.Width(300), style.Height(140), style.NoShrink(true)).Children(func() {
				Box().Style(style.Width(300), style.Height(600), style.NoShrink(true))
			})
			ScrollView().Style(style.Width(300), style.Height(100), style.NoShrink(true)).
				PullToRefresh(refreshing, func() {}).Children(func() {
				Box().Style(style.Width(300), style.Height(400), style.NoShrink(true))
			})
			Box().Style(style.Width(300), style.Height(100), style.NoShrink(true)).
				DragAxis(style.Vertical).OnPointer(func(PointerEvent) {})
		})
	}, 300, 400)

	// Plain non-scrollable header: sheet drags in either direction.
	if tt.SurfaceScrollsAt(Point{150, 30}, 20) || tt.SurfaceScrollsAt(Point{150, 30}, -20) {
		t.Error("non-scrollable header claimed vertical drag")
	}
	// ScrollView at its top: dragging up scrolls content, dragging down lets sheet dismiss.
	if !tt.SurfaceScrollsAt(Point{150, 120}, -20) {
		t.Error("ScrollView at top did not claim upward drag")
	}
	if tt.SurfaceScrollsAt(Point{150, 120}, 20) {
		t.Error("ScrollView at top claimed downward drag")
	}
	// Scroll the list down; now dragging down also scrolls the list back up.
	list.ScrollTo(0, 80)
	tt.Frame()
	if !tt.SurfaceScrollsAt(Point{150, 120}, 20) {
		t.Error("scrolled ScrollView did not claim downward drag")
	}
	// PullToRefresh list at top claims downward drag.
	if !tt.SurfaceScrollsAt(Point{150, 240}, 20) {
		t.Error("PullToRefresh ScrollView did not claim downward drag")
	}
	// Explicit vertical draggable claims both directions.
	if !tt.SurfaceScrollsAt(Point{150, 350}, 20) || !tt.SurfaceScrollsAt(Point{150, 350}, -20) {
		t.Error("vertical draggable did not claim vertical drag")
	}
}

// A DragWindow handle's double click goes to the window, which maximizes,
// unless the view takes it with OnWindowDoubleClick; a single press still
// moves the window either way.
func TestWindowDoubleClick(t *testing.T) {
	for _, takes := range []bool{false, true} {
		doubles := 0
		tt := NewTester(func() {
			h := Box().Style(style.Width(200), style.Height(100)).DragWindow()
			if takes {
				h.OnWindowDoubleClick(func() { doubles++ })
			}
		}, 200, 100)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 50, Clicks: 1})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 50})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 50, Clicks: 2})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 50})
		tt.Frame()
		want, wantWindow := 0, 1
		if takes {
			want, wantWindow = 1, 0
		}
		if doubles != want || tt.TitleBarDoubleClicks() != wantWindow || tt.WindowDrags() != 1 {
			t.Errorf("takes=%v: the view saw %d double clicks, the window %d, moves %d", takes, doubles, tt.TitleBarDoubleClicks(), tt.WindowDrags())
		}
	}
}

func TestWindowDragKeepsFocus(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(200), style.Height(30)).DragWindow()
			TextInput(NewSignal("")).Label("Command").Focus()
		})
	}, 200, 100)
	t.Cleanup(tt.Close)
	tt.SetFocused(false)
	tt.SetFocused(true)
	tt.ClickAt(Point{X: 50, Y: 15})
	if tt.WindowDrags() != 1 || !tt.Focused("Command") {
		t.Fatal("title-bar press should start a window drag and keep input focus")
	}
}

// The room the window controls take is a signal the view's title bar
// follows.
func TestTitleBar(t *testing.T) {
	tt := NewTester(func() {
		c := cur()
		bar := c.TitleBar()
		Row().DragWindow().Label("Title bar").Style(style.Dynamic(func() style.Attr {
			b := bar.Get()
			return style.Of(style.Height(max(b.Height, 32)), style.Width(style.Fill), style.Padding(0, b.Right, 0, b.Left))
		}))
	}, 400, 300)
	if r, _ := tt.Find("Title bar"); r.H != 32 {
		t.Errorf("the title bar is %v high, want 32", r.H)
	}
	tt.SetTitleBar(TitleBar{Height: 52, Left: 78, Bottom: 30})
	if r, _ := tt.Find("Title bar"); r.H != 52 {
		t.Errorf("under the controls the title bar is %v high, want 52", r.H)
	}
}

// The window learns where the view shows its maximize button, as it moves
// and once it goes.
func TestMaximizeButton(t *testing.T) {
	show := NewSignal(true)
	left := NewSignal(float32(300))
	tt := NewTester(func() {
		Show(show, func() {
			Button("□").MaximizeButton().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Left(style.Length(left.Get())), style.Top(4), style.Width(40), style.Height(24))
			}))
		})
	}, 400, 100)
	if r, _ := tt.Find("□"); tt.MaximizeButton() != r || r.X != 300 {
		t.Errorf("maximize button at %v, want %v", tt.MaximizeButton(), r)
	}
	left.Set(320)
	tt.Frame()
	if r := tt.MaximizeButton(); r.X != 320 {
		t.Errorf("moved, the maximize button is at %v", r)
	}
	show.Set(false)
	tt.Frame()
	if r := tt.MaximizeButton(); r != (Rect{}) {
		t.Errorf("gone, the maximize button is at %v", r)
	}
}

// A window whose system leaves its corners square cuts its frames to the
// radius ContentCorners gives, which the frames clear to nothing beyond.
func TestContentCorners(t *testing.T) {
	radius := 10.0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 0, 0)))
	}, 100, 100)
	tt.e.corners = func() float64 { return radius }
	tt.e.wake()
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	img := tt.Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	if c := at(0, 0); c[3] != 0 {
		t.Errorf("the corner is %v: want nothing", c)
	}
	if c := at(50, 50); c != [4]uint8{255, 0, 0, 255} {
		t.Errorf("the middle is %v: want red", c)
	}
	if tt.scene().Background.A != 0 {
		t.Error("a rounded frame has an opaque background")
	}
	radius = 0
	tt.e.wake()
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	img = tt.Image()
	if c := at(0, 0); c[3] != 255 {
		t.Errorf("square again, the corner is %v", c)
	}
}

func TestFileDrops(t *testing.T) {
	var dropped []string
	var moves []Point
	over := false
	tt := NewTester(func() {
		Column().Style(fill).Children(func() {
			Box().Style(style.Width(200), style.Height(100)).
				OnFileDrop(func(files []string) { dropped = append(dropped, files...) }).
				OnFileDragOver(func(o bool) { over = o }).
				OnFileDragMove(func(at Point) { moves = append(moves, at) })
			Box().Style(style.Width(200), style.Height(100))
		})
	}, 300, 300)
	if tt.DragFiles(Point{50, 150}) || over {
		t.Error("files are taken outside of the drop zone")
	}
	if !tt.DragFiles(Point{50, 50}) || !over {
		t.Error("files are not taken over the drop zone")
	}
	tt.DragFiles(Point{50, 50}) // not moved: not told again
	tt.DragFiles(Point{120, 60})
	if !slices.Equal(moves, []Point{{50, 50}, {120, 60}}) {
		t.Errorf("moves %v, want (50,50) then (120,60)", moves)
	}
	tt.DragFilesOut()
	if over {
		t.Error("the zone shows files over it after they left")
	}
	if tt.DropFiles(Point{50, 150}, "/tmp/a") || dropped != nil {
		t.Error("files dropped outside of the zone reached it")
	}
	if !tt.DropFiles(Point{10, 10}, "/tmp/a", "/tmp/b") {
		t.Error("the zone did not take the dropped files")
	}
	if !slices.Equal(dropped, []string{"/tmp/a", "/tmp/b"}) || over {
		t.Errorf("dropped %q, over %v", dropped, over)
	}
	tt.Frame()
	if len(dropped) != 2 {
		t.Errorf("the files were dropped again: %q", dropped)
	}
}

// OnDragMove tells where a value dragged within the window is, as it comes
// over the element taking it and as it moves over it, not again while it
// rests, and none of a type the element does not take.
func TestValueDragMove(t *testing.T) {
	a := &card{"a"}
	var moves []Point
	var folderMoves int
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Button("Card").Style(style.Width(100), style.Height(40)).Drag(a)
			Box().Label("Timeline").Style(style.Width(200), style.Height(100)).
				OnDrop(func(*card, Point) {}).
				OnDragMove(func(v *card, at Point) { moves = append(moves, at) }).
				OnDragMove(func(*folder, Point) { folderMoves++ })
		})
	}, 300, 300)
	cardBox, _ := tt.Find("Card")
	tl, _ := tt.Find("Timeline")
	from := cardBox.Center()
	e := tt.e
	at := func(p Point) {
		e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y)})
		tt.Frame()
	}
	at(from)
	e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(from.X), Y: float64(from.Y), Clicks: 1})
	at(Point{260, from.Y}) // drags, not over the timeline
	p1, p2 := Point{tl.X + 20, tl.Y + 30}, Point{tl.X + 120, tl.Y + 30}
	at(p1)
	at(p1)
	at(p2)
	e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p2.X), Y: float64(p2.Y)})
	tt.Frame()
	if !slices.Equal(moves, []Point{p1, p2}) || folderMoves != 0 {
		t.Errorf("moves %v (folders %d), want %v then %v", moves, folderMoves, p1, p2)
	}
}

type card struct{ name string }

type folder struct{ name string }

// A value dragged from an element goes to the innermost element taking
// its type under the pointer as it is let go; a press that drags is no
// click; one let go over nothing taking it is missed; Escape gives up.
func TestValueDrag(t *testing.T) {
	a := &card{"a"}
	var dropped []string
	var overs []string
	var missed []Point
	clicks := 0
	var dragging []bool
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Button("Card").Style(style.Width(100), style.Height(40)).
				OnClick(func() { clicks++ }).
				Drag(a).
				OnDragMissed(func(p Point) { missed = append(missed, p) }).
				OnDragging(func(on bool) { dragging = append(dragging, on) })
			Box().Label("Inbox").Style(style.Width(200), style.Height(100)).
				OnDrop(func(v *card, at Point) { dropped = append(dropped, "inbox "+v.name) }).
				OnDragOver(func(v *card, over bool) {
					overs = append(overs, map[bool]string{true: "in", false: "out"}[over])
				}).
				Children(func() {
					Box().Label("Folders").Style(style.Width(100), style.Height(50)).
						OnDrop(func(v *folder, at Point) { dropped = append(dropped, "folders") })
				})
			Box().Style(style.Width(200), style.Height(100))
		})
	}, 300, 300)
	cardBox, _ := tt.Find("Card")
	inbox, _ := tt.Find("Inbox")
	from := cardBox.Center()
	to := Point{inbox.X + 150, inbox.Y + 50}
	tt.Drag(from, to)
	if !slices.Equal(dropped, []string{"inbox a"}) || clicks != 0 {
		t.Errorf("dropped %q, clicks %d", dropped, clicks)
	}
	if !slices.Equal(overs, []string{"in", "out"}) || !slices.Equal(dragging, []bool{true, false}) {
		t.Errorf("over %q, dragging %v", overs, dragging)
	}
	// Over the folders, which take another type, the inbox around them
	// takes it.
	dropped = nil
	tt.Drag(from, Point{inbox.X + 10, inbox.Y + 10})
	if !slices.Equal(dropped, []string{"inbox a"}) {
		t.Errorf("over an element taking another type: dropped %q", dropped)
	}
	// Let go over nothing taking it.
	dropped = nil
	tt.Drag(from, Point{100, 290})
	if dropped != nil || len(missed) != 1 || missed[0] != (Point{100, 290}) {
		t.Errorf("missed: dropped %q, missed %v", dropped, missed)
	}
	// Escape gives up: nothing dropped, nothing missed.
	e := tt.e
	e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(from.X), Y: float64(from.Y)})
	e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(from.X), Y: float64(from.Y), Clicks: 1})
	e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(to.X), Y: float64(to.Y)})
	tt.Frame()
	if !hasCopy(tt, to) {
		t.Error("no copy of the card follows the pointer")
	}
	tt.Key(0, KeyEscape)
	e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(to.X), Y: float64(to.Y)})
	tt.Frame()
	if dropped != nil || len(missed) != 1 || clicks != 0 {
		t.Errorf("after Escape: dropped %q, missed %v, clicks %d", dropped, missed, clicks)
	}
	if hasCopy(tt, to) {
		t.Error("the copy stays after the drag")
	}
	// A plain click still clicks.
	tt.ClickAt(from)
	if clicks != 1 {
		t.Errorf("a click on the card: %d clicks", clicks)
	}
}

// hasCopy reports whether the last frame painted a button's fill around
// p, translucent, as the copy a drag shows.
func hasCopy(tt *Tester, p Point) bool {
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpFill && op.Opacity > 0 && op.Opacity < 1 {
			r := op.Rect
			if float32(r.X) <= p.X && p.X <= float32(r.X+r.W) && float32(r.Y) <= p.Y && p.Y <= float32(r.Y+r.H) {
				return true
			}
		}
	}
	return false
}

// A source of data starts the system's drag, with a picture of itself;
// an element taking data of a format gets it read in that format.
func TestDataDrag(t *testing.T) {
	var results []transfer.Result
	var got []string
	var offers []bool
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Box().Label("Source").Style(style.Width(100), style.Height(50), style.Background(style.RGB(0, 0, 255))).
				DragData(transfer.TextData("hello"), transfer.DragOptions{Done: func(r transfer.Result) { results = append(results, r) }})
			Box().Label("Target").Style(style.Width(200), style.Height(100)).
				OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.Text}}, func(d transfer.Drop) {
					b, _ := d.Data.Read(transfer.Text)
					got = append(got, string(b))
				}).
				OnDataDragOver(func(o transfer.Offer, over bool) { offers = append(offers, over) })
		})
	}, 300, 300)
	if !slices.Contains(tt.h.plat.formats, transfer.Text) {
		t.Errorf("the window takes %v, not text", tt.h.plat.formats)
	}
	tt.Drag(Point{20, 20}, Point{40, 40})
	d := tt.DataDrag()
	if d == nil {
		t.Fatal("the system's drag did not start")
	}
	if s, _ := d.Data.Read(transfer.Text); string(s) != "hello" || d.Options.Preview == nil {
		t.Errorf("dragging %q, preview %v", s, d.Options.Preview != nil)
	}
	tt.FinishDataDrag(transfer.Result{Operation: transfer.Copy})
	if len(results) != 1 || results[0].Operation != transfer.Copy || tt.DataDrag() != nil {
		t.Errorf("results %+v", results)
	}
	target, _ := tt.Find("Target")
	if op := tt.DropData(target.Center(), transfer.TextData("from elsewhere"), transfer.Copy|transfer.Move); op != transfer.Copy {
		t.Errorf("dropping text: operation %v", op)
	}
	if !slices.Equal(got, []string{"from elsewhere"}) || !slices.Equal(offers, []bool{true, false}) {
		t.Errorf("got %q, offers %v", got, offers)
	}
	if op := tt.DropData(Point{20, 290}, transfer.TextData("nowhere"), transfer.Copy); op != transfer.None {
		t.Errorf("dropped outside the target: %v", op)
	}
	// Escape gives the system's drag up.
	tt.Drag(Point{20, 20}, Point{40, 40})
	tt.Key(0, KeyEscape)
	if len(results) != 2 || !results[1].Escaped {
		t.Errorf("escaped: results %+v", results)
	}
}

// Fingers land on the innermost element hearing them, which hears each
// until it lifts.
func TestTouches(t *testing.T) {
	var got []Touch
	tt := NewTester(func() {
		Column().Style(fill).Children(func() {
			Box().Style(style.Width(200), style.Height(100)).OnTouch(func(t Touch) { got = append(got, t) })
		})
	}, 300, 300)
	tt.Touch(7, TouchBegan, Point{10, 10})
	tt.Touch(7, TouchMoved, Point{250, 250})
	tt.Touch(8, TouchBegan, Point{250, 250})
	tt.Touch(7, TouchEnded, Point{250, 250})
	if len(got) != 3 || got[0].Phase != TouchBegan || got[1].Phase != TouchMoved || got[1].X != 250 || got[1].StartX != 10 ||
		got[2].Phase != TouchEnded || got[2].ID != 7 {
		t.Errorf("touches %+v", got)
	}
}

// An element shows the system's glass where the surface draws it, as a
// hole it places the glass under.
func TestNativeGlass(t *testing.T) {
	for _, on := range []bool{false, true} {
		var supported bool
		tt := newTesterWith(func(h *testHost) { h.plat.glass = on }, func() {
			c := cur()
			supported = c.NativeGlassSupported()
			Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(20), style.Width(100), style.Height(50), style.Radius(12)).
				NativeGlass(NativeGlassSpec{Style: 1})
		}, 200, 100)
		g := tt.h.plat.glassPlaced
		holes := 0
		for _, op := range tt.scene().Ops {
			if op.Kind == scene.OpHole {
				holes++
			}
		}
		if !on {
			if len(g) != 0 || holes != 0 {
				t.Errorf("without the system's glass: placed %+v, %d holes", g, holes)
			}
			continue
		}
		if !supported || len(g) != 1 || g[0].Frame != (platform.RectF{X: 10, Y: 20, W: 100, H: 50}) || g[0].CornerRadius != 12 || g[0].Style != 1 || holes != 1 {
			t.Errorf("with the system's glass: supported %v, placed %+v, %d holes", supported, g, holes)
		}
	}
}

// Files and data dragged in from other apps near an edge of a scroll
// container, or past it, scroll it a step a frame, faster nearer, as a
// value dragged in the window does; the drop target under them follows,
// and leaving or dropping stops it.
func TestDragInScrollsNearEdges(t *testing.T) {
	s := NewScrollState()
	var over []int
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Padding(0)).Children(func() {
			for i := range 50 {
				Box().Style(style.Height(40), style.NoShrink(true)).
					OnFileDrop(func([]string) {}).
					OnFileDragOver(func(on bool) {
						if on {
							over = append(over, i)
						}
					}).
					OnDataDrop(transfer.DropOptions{Formats: []transfer.Format{transfer.Text}}, func(transfer.Drop) {})
			}
		})
	}, 200, 200)
	// In the middle, nothing scrolls.
	tt.DragFiles(Point{100, 100})
	tt.Advance(100 * time.Millisecond)
	if s.Y() != 0 {
		t.Fatalf("files in the middle scrolled to %v", s.Y())
	}
	// Near the bottom, it scrolls down, and the target follows.
	tt.DragFiles(Point{100, 195})
	tt.Advance(100 * time.Millisecond)
	y := s.Y()
	if y <= 0 {
		t.Fatal("files near the bottom did not scroll")
	}
	if last := over[len(over)-1]; last <= 4 {
		t.Errorf("the target under the files is box %d at %v", last, y)
	}
	// Leaving stops it.
	tt.DragFilesOut()
	tt.Advance(100 * time.Millisecond)
	if s.Y() != y {
		t.Errorf("files gone, it scrolled on to %v from %v", s.Y(), y)
	}
	// Data near the top scrolls up, to the top, and dropping stops it.
	tt.DragData(Point{100, 2}, transfer.TextData("hello"), transfer.Copy)
	tt.Advance(2 * time.Second)
	if s.Y() != 0 {
		t.Errorf("data near the top scrolled to %v", s.Y())
	}
	tt.DragData(Point{100, 198}, transfer.TextData("hello"), transfer.Copy)
	tt.Advance(50 * time.Millisecond)
	tt.DropData(Point{100, 198}, transfer.TextData("hello"), transfer.Copy)
	y = s.Y()
	tt.Advance(100 * time.Millisecond)
	if y <= 0 || s.Y() != y {
		t.Errorf("dropped at %v, it scrolled on to %v", y, s.Y())
	}
	if tt.FrameRequested() {
		t.Error("a frame is asked for once the drop ended the drag")
	}
}

func TestNativeGlassUpdatesPlacement(t *testing.T) {
	var el Element
	tt := newTesterWith(func(h *testHost) { h.plat.glass = true }, func() {
		el = Box().Style(style.Width(80), style.Height(40)).NativeGlass(NativeGlassSpec{})
	}, 160, 100)
	defer tt.Close()
	el.NativeGlass(NativeGlassSpec{Style: 1, Tint: style.RGB(42, 20, 10)})
	tt.Frame()
	g := tt.h.plat.glassPlaced
	if len(g) != 1 || g[0].Style != 1 || g[0].Tint == nil || g[0].Tint.R != 42 {
		t.Fatalf("glass placements: %+v", g)
	}
}
