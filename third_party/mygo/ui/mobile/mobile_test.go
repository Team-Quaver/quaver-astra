package mobile

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func advance(tt *ui.Tester, d time.Duration) {
	for range int(d / (16 * time.Millisecond)) {
		tt.Advance(16 * time.Millisecond)
	}
}

// swipe moves a finger from one point to another in steps, a frame each,
// and lifts it after it rested.
func swipe(tt *ui.Tester, from, to ui.Point) {
	tt.FingerDown(from)
	const n = 8
	for i := 1; i <= n; i++ {
		f := float32(i) / n
		tt.FingerMove(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
		tt.Advance(16 * time.Millisecond)
	}
	advance(tt, 200*time.Millisecond) // at rest: no throw
	tt.FingerUp(to)
	advance(tt, 2*time.Second)
}

// A sheet comes up to its detent, its content takes taps, a finger drags
// it among its detents, and down and away closes it, as a tap outside it
// does.
func TestSheet(t *testing.T) {
	open := ui.NewSignal(true)
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		Sheet(open, SheetOptions{Detents: []float32{0.5, 1}}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content").OnClick(func() { clicks++ })
		})
	}, 400, 800)
	advance(tt, 2*time.Second)
	tt.FingerDown(ui.Point{X: 200, Y: 600})
	tt.FingerUp(ui.Point{X: 200, Y: 600})
	if clicks != 1 || !open.Peek() {
		t.Fatalf("a tap on its content: %d clicks, open %v", clicks, open.Peek())
	}
	// Up to the tall detent: its content shows near the top.
	swipe(tt, ui.Point{X: 200, Y: 450}, ui.Point{X: 200, Y: 60})
	tt.FingerDown(ui.Point{X: 200, Y: 100})
	tt.FingerUp(ui.Point{X: 200, Y: 100})
	if clicks != 2 || !open.Peek() {
		t.Fatalf("dragged up: a tap at 100 made %d clicks, open %v", clicks, open.Peek())
	}
	// Down and away.
	swipe(tt, ui.Point{X: 200, Y: 100}, ui.Point{X: 200, Y: 790})
	if open.Peek() {
		t.Fatal("dragged away, it stays open")
	}
	// Opened again, it comes up to its first detent; a tap outside closes it.
	open.Set(true)
	advance(tt, 2*time.Second)
	tt.FingerDown(ui.Point{X: 200, Y: 100})
	tt.FingerUp(ui.Point{X: 200, Y: 100})
	if open.Peek() {
		t.Error("a tap outside left it open")
	}
	advance(tt, 2*time.Second)
	if tt.FrameRequested() {
		t.Error("closed, it asks for frames")
	}
}

// A sheet whose detents follow a signal grows and shrinks with it while
// it shows, without going away and coming up again, and still goes down
// and away.
func TestSheetDetentsFollow(t *testing.T) {
	open := ui.NewSignal(true)
	tall := ui.NewSignal[float32](0.3)
	made := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		Sheet(open, SheetOptions{DetentsFunc: func() []float32 { return []float32{tall.Get()} }}, func() {
			made++
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 400, 800)
	advance(tt, 2*time.Second)
	at := func() float32 {
		r, ok := tt.Find("content")
		if !ok {
			t.Fatal("no content")
		}
		return r.Y
	}
	end := func() float32 { r, _ := tt.Find("content"); return r.Y + r.H }
	bottom := end()
	if y := at(); y < 800*0.7-30 || y > 800*0.7+30 {
		t.Fatalf("at 0.3 of the window, its content starts at %v", y)
	}
	tall.Set(0.6)
	advance(tt, 2*time.Second)
	if y := at(); y < 800*0.4-30 || y > 800*0.4+30 {
		t.Errorf("grown to 0.6, its content starts at %v", y)
	}
	if b := end(); b != bottom {
		t.Errorf("grown, its content ends at %v, not %v", b, bottom)
	}
	tall.Set(0.3)
	advance(tt, 2*time.Second)
	if y := at(); y < 800*0.7-30 || y > 800*0.7+30 {
		t.Errorf("back to 0.3, its content starts at %v", y)
	}
	if made != 1 || !open.Peek() {
		t.Errorf("its content made %d times, open %v", made, open.Peek())
	}
	tt.FingerDown(ui.Point{X: 200, Y: 100})
	tt.FingerUp(ui.Point{X: 200, Y: 100})
	if open.Peek() {
		t.Error("a tap outside left it open")
	}
}

// Escape, as Android's back, closes a sheet.
func TestSheetBack(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		Sheet(open, SheetOptions{}, func() {})
	}, 400, 800)
	advance(tt, time.Second)
	tt.Key(0, ui.KeyEscape)
	if open.Peek() {
		t.Error("Escape left it open")
	}
}

// A throw goes to the next page, one at a time; only the pages next to the
// one shown are made; a swipe moves the pages and lays out nothing.
func TestPageView(t *testing.T) {
	page := ui.NewSignal(0)
	made := map[int]int{}
	tt := ui.NewTester(func() {
		PageView(page, 5, func(i int) {
			made[i]++
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 400)
	if made[0] != 1 || made[1] != 1 || made[2] != 0 {
		t.Fatalf("made %v", made)
	}
	tt.FingerDown(ui.Point{X: 350, Y: 200})
	tt.FingerMove(ui.Point{X: 330, Y: 200})
	before := tt.Stats()
	tt.FingerMove(ui.Point{X: 250, Y: 200})
	s := tt.Stats()
	if d := s.Measured - before.Measured + s.Arranged - before.Arranged; d != 0 {
		t.Errorf("a swipe laid out %d nodes", d)
	}
	if d := s.Bindings - before.Bindings; d > 2 {
		t.Errorf("a swipe's move ran %d bindings", d)
	}
	tt.FingerMove(ui.Point{X: 100, Y: 200})
	advance(tt, 200*time.Millisecond)
	tt.FingerUp(ui.Point{X: 100, Y: 200})
	advance(tt, 2*time.Second)
	if page.Peek() != 1 {
		t.Fatalf("a swipe left: page %d", page.Peek())
	}
	if made[2] != 1 {
		t.Errorf("the page after the next not made: %v", made)
	}
	swipe(tt, ui.Point{X: 100, Y: 200}, ui.Point{X: 350, Y: 200})
	if page.Peek() != 0 {
		t.Errorf("a swipe right: page %d", page.Peek())
	}
	// A short move stays.
	swipe(tt, ui.Point{X: 300, Y: 200}, ui.Point{X: 250, Y: 200})
	if page.Peek() != 0 {
		t.Errorf("a short move: page %d", page.Peek())
	}
	page.Set(3)
	advance(tt, 2*time.Second)
	if page.Peek() != 3 || made[3] != 1 || made[4] != 1 {
		t.Errorf("set to 3: page %d, made %v", page.Peek(), made)
	}
}

// A wheel lands on the item it was spun to.
func TestWheel(t *testing.T) {
	v := ui.NewSignal(0)
	changes := 0
	tt := ui.NewTester(func() {
		Wheel(v, []string{"a", "b", "c", "d", "e", "f"})
		ui.Effect(func() { v.Get(); changes++ })
	}, 200, 180)
	changes = 0
	swipe(tt, ui.Point{X: 100, Y: 90}, ui.Point{X: 100, Y: 18})
	if v.Peek() != 2 || changes != 1 {
		t.Errorf("spun 72: item %d, %d changes", v.Peek(), changes)
	}
	// A tap on an item chooses it.
	tt.FingerDown(ui.Point{X: 100, Y: 108})
	tt.FingerUp(ui.Point{X: 100, Y: 108})
	if v.Peek() != 3 {
		t.Errorf("a tap below the choice: item %d", v.Peek())
	}
}

// A screen reader reads a wheel's item and where it is among them, and
// steps it with a slider's keys, which its swipes up and down send: the
// one that raises a slider, Right, or Left right to left, to the next
// item.
func TestWheelScreenReader(t *testing.T) {
	for _, d := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
		v := ui.NewSignal(2)
		tt := ui.NewTester(func() {
			Wheel(v, []string{"a", "b", "c", "d"}).Label("Size")
		}, 200, 180)
		tt.SetDirection(d)
		tt.Frame()
		read := func(want string, now float64) {
			t.Helper()
			n, ok := tt.AccessNamed("Size")
			if !ok || n.Value != want || n.Min != 0 || n.Max != 3 || n.Now != now {
				t.Errorf("%v: the wheel reads %q, %v of %v to %v; want %q, %v of 0 to 3", d, n.Value, n.Now, n.Min, n.Max, want, now)
			}
		}
		read("c", 2)
		next, prev := ui.KeyRight, ui.KeyLeft
		if d == ui.RightToLeft {
			next, prev = prev, next
		}
		tt.Key(0, ui.KeyTab)
		tt.Key(0, next)
		tt.Frame()
		if v.Peek() != 3 {
			t.Errorf("%v: stepped up from c: item %d", d, v.Peek())
		}
		read("d", 3)
		tt.Key(0, prev)
		tt.Key(0, prev)
		tt.Frame()
		if v.Peek() != 1 {
			t.Errorf("%v: stepped down twice from d: item %d", d, v.Peek())
		}
		read("b", 1)
	}
}

// The pointer spins a wheel as a finger does, and a click on an item
// chooses it.
func TestWheelPointer(t *testing.T) {
	v := ui.NewSignal(0)
	changes := 0
	tt := ui.NewTester(func() {
		Wheel(v, []string{"a", "b", "c", "d", "e", "f"})
		ui.Effect(func() { v.Get(); changes++ })
	}, 200, 180)
	// drag moves the pointer, pressed, in steps, and lets go at rest.
	drag := func(from, to float32) {
		changes = 0
		tt.PressButton(ui.Point{X: 100, Y: from}, 0, 1)
		for i := 1; i <= 8; i++ {
			tt.MoveTo(ui.Point{X: 100, Y: from + (to-from)*float32(i)/8})
			tt.Advance(16 * time.Millisecond)
		}
		advance(tt, 200*time.Millisecond)
		tt.ReleaseButton(ui.Point{X: 100, Y: to}, 0)
		advance(tt, 2*time.Second)
	}
	drag(90, 18)
	if v.Peek() != 2 || changes != 1 {
		t.Errorf("dragged up 72: item %d, %d changes", v.Peek(), changes)
	}
	drag(90, 126)
	if v.Peek() != 1 || changes != 1 {
		t.Errorf("dragged down 36: item %d, %d changes", v.Peek(), changes)
	}
	// Clicked, the item two below, though the hand shook.
	changes = 0
	at := ui.Point{X: 100, Y: 162}
	tt.PressButton(at, 0, 1)
	tt.MoveTo(ui.Point{X: 100, Y: 157})
	tt.Advance(16 * time.Millisecond)
	tt.ReleaseButton(ui.Point{X: 100, Y: 157}, 0)
	advance(tt, 2*time.Second)
	if v.Peek() != 3 || changes != 1 {
		t.Errorf("a click two below the choice: item %d, %d changes", v.Peek(), changes)
	}
	// The secondary button chooses nothing.
	tt.PressButton(ui.Point{X: 100, Y: 54}, 1, 1)
	tt.ReleaseButton(ui.Point{X: 100, Y: 54}, 1)
	if v.Peek() != 3 {
		t.Errorf("a secondary click: item %d", v.Peek())
	}
	// Letting go off the wheel cancels the click.
	tt.PressButton(ui.Point{X: 100, Y: 54}, 0, 1)
	tt.MoveTo(ui.Point{X: 250, Y: 54})
	tt.Advance(16 * time.Millisecond)
	tt.ReleaseButton(ui.Point{X: 250, Y: 54}, 0)
	advance(tt, 2*time.Second)
	if v.Peek() != 3 {
		t.Errorf("released off the wheel: item %d", v.Peek())
	}
}

// Swiped, a row shows its actions, whose tap runs and closes it; a finger
// going down the list scrolls the list.
func TestSwipeRow(t *testing.T) {
	var s SwipeState
	deleted, taps := 0, 0
	var list ui.Element
	tt := ui.NewTester(func() {
		list = ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true, OnTap: func() { deleted++ }}}},
				func() {
					ui.Box().Style(style.Height(60), style.Width(style.Fill)).OnClick(func() { taps++ })
				})
			ui.Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 300, 200)
	swipe(tt, ui.Point{X: 280, Y: 30}, ui.Point{X: 170, Y: 30})
	if !ui.Untrack(s.Open) {
		t.Fatal("swiped, it stays closed")
	}
	if taps != 0 {
		t.Errorf("a swipe tapped the content %d times", taps)
	}
	tt.FingerDown(ui.Point{X: 260, Y: 30})
	tt.FingerUp(ui.Point{X: 260, Y: 30})
	advance(tt, time.Second)
	if deleted != 1 || ui.Untrack(s.Open) {
		t.Errorf("tapping the action: %d deletes, open %v", deleted, ui.Untrack(s.Open))
	}
	// Down the list: it scrolls, and the row stays.
	tt.FingerDown(ui.Point{X: 150, Y: 150})
	tt.FingerMove(ui.Point{X: 151, Y: 130})
	tt.FingerMove(ui.Point{X: 151, Y: 100})
	if r := list.Bounds(); ui.Untrack(s.Open) || r.H == 0 {
		t.Errorf("down the list: open %v", ui.Untrack(s.Open))
	}
	tt.FingerUp(ui.Point{X: 151, Y: 100})
}

// A row that also drags what it stands for swipes under a finger, however
// slowly it goes: only one that holds it drags it (#4515).
func TestSwipeRowOfDragSource(t *testing.T) {
	for _, step := range []float32{4, 12, 30} {
		var row ui.Element
		drags := 0
		tt := ui.NewTester(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				SwipeRow(nil, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete"}}}, func() {
					row = ui.Box().Style(style.Height(60), style.Width(style.Fill)).OnClick(func() {}).Drag("row").
						OnDragging(func(on bool) {
							if on {
								drags++
							}
						})
				})
				ui.Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 300, 200)
		tt.FingerDown(ui.Point{X: 200, Y: 30})
		for d := step; d <= 60; d += step {
			tt.FingerMove(ui.Point{X: 200 - d, Y: 30})
		}
		tt.FingerUp(ui.Point{X: 140, Y: 30})
		advance(tt, 2*time.Second)
		if x := row.Bounds().X; x >= 0 || drags != 0 {
			t.Errorf("%v DIPs a move: the row rests at %v, dragged %d times", step, x, drags)
		}
		tt.Close()
	}
}

// A row at rest builds no actions: nothing of the actions' color then sits
// behind the face, whose edges an over-scrolling list scales, and a line of
// that color shows through (#2931). Swiping builds them, the action's tap
// closes the row, and the actions go again once it rests closed.
func TestSwipeRowActionsOffRest(t *testing.T) {
	var s SwipeState
	deleted, taps := 0, 0
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true, OnTap: func() { deleted++ }}}},
				func() {
					ui.Box().Style(style.Height(60), style.Width(style.Fill)).OnClick(func() { taps++ })
				})
			ui.Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 300, 200)
	hasDelete := func() bool { return slices.Contains(tt.Texts(), "Delete") }
	if hasDelete() {
		t.Error("at rest, the row builds its actions")
	}
	swipe(tt, ui.Point{X: 280, Y: 30}, ui.Point{X: 170, Y: 30})
	if !ui.Untrack(s.Open) {
		t.Fatal("swiped, it stays closed")
	}
	if !hasDelete() {
		t.Error("open, the row does not build its actions")
	}
	tt.FingerDown(ui.Point{X: 260, Y: 30})
	tt.FingerUp(ui.Point{X: 260, Y: 30})
	advance(tt, time.Second)
	if deleted != 1 || ui.Untrack(s.Open) {
		t.Fatalf("tapping the action: %d deletes, open %v", deleted, ui.Untrack(s.Open))
	}
	if hasDelete() {
		t.Error("closed again, the row keeps its actions")
	}
	// A tap at rest reaches the content, not actions that are not there.
	tt.FingerDown(ui.Point{X: 260, Y: 30})
	tt.FingerUp(ui.Point{X: 260, Y: 30})
	advance(tt, time.Second)
	if taps == 0 || deleted != 1 {
		t.Errorf("a tap at rest: %d taps, %d deletes", taps, deleted)
	}
}

// Closing, a row's actions stay under the face as it slides back over
// them, as they did when they were always built: the edge it has not
// covered yet still shows them, until it is back.
func TestSwipeRowClosesOverActions(t *testing.T) {
	var s SwipeState
	tt := ui.NewTester(func() {
		SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}},
			func() { ui.Box().Style(style.Height(60), style.Width(style.Fill)) })
	}, 300, 200)
	at := func() color.RGBA {
		img := tt.Image()
		k := img.Bounds().Dx() / 300
		return img.RGBAAt(295*k, 30*k)
	}
	rest := at()
	swipe(tt, ui.Point{X: 280, Y: 30}, ui.Point{X: 170, Y: 30})
	action := at()
	if action == rest {
		t.Fatal("open, the row's edge does not show its action")
	}
	s.Close()
	tt.Advance(16 * time.Millisecond)
	tt.Advance(16 * time.Millisecond)
	if got := at(); got != action {
		t.Errorf("two frames into closing, the row's edge shows %v, not the action's %v", got, action)
	}
	advance(tt, time.Second)
	if got := at(); got != rest {
		t.Errorf("closed, the row's edge shows %v, not the face's %v", got, rest)
	}
	if slices.Contains(tt.Texts(), "Delete") {
		t.Error("closed, the row keeps its actions")
	}
}

// Two fingers pinch a Zoomable around the point between them, and a
// double tap zooms back.
func TestZoomable(t *testing.T) {
	z := ui.NewSignal(Zoom{})
	tt := ui.NewTester(func() {
		Zoomable(z, ZoomOptions{}, func() {}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	tt.Pinch(ui.Point{X: 100, Y: 100}, 2)
	if v := z.Peek(); v.Scale != 2 || v.X != 0 || v.Y != 0 {
		t.Errorf("pinched at the middle: %+v", v)
	}
	tt.Pinch(ui.Point{X: 100, Y: 100}, 10)
	if v := z.Peek(); v.Scale != 4 {
		t.Errorf("pinched past the most: %+v", v)
	}
}

// Pinched smaller than its box, a Zoomable's content stays in the middle,
// wherever the fingers are, and a drag leaves it there.
func TestZoomableSmaller(t *testing.T) {
	z := ui.NewSignal(Zoom{})
	tt := ui.NewTester(func() {
		Zoomable(z, ZoomOptions{Min: 0.5}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Label("photo")
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	for _, p := range []ui.Point{{X: 100, Y: 100}, {X: 30, Y: 170}} {
		z.Set(Zoom{})
		tt.Pinch(p, 0.5)
		tt.Frame()
		if r, _ := tt.Find("photo"); r != (ui.Rect{X: 50, Y: 50, W: 100, H: 100}) {
			t.Errorf("pinched to half at %v, it shows at %v", p, r)
		}
		swipe(tt, ui.Point{X: 100, Y: 100}, ui.Point{X: 150, Y: 100})
		if r, _ := tt.Find("photo"); r != (ui.Rect{X: 50, Y: 50, W: 100, H: 100}) {
			t.Errorf("dragged at half, it shows at %v", r)
		}
	}
}

// Zoomed at an edge, a Zoomable's content still covers its box once the
// phone turns, at once, and a drag goes on from where it shows.
func TestZoomableResized(t *testing.T) {
	for _, c := range []struct {
		name string
		zoom func(tt *ui.Tester)
		want ui.Rect
	}{
		{"pinched", func(tt *ui.Tester) { tt.Pinch(ui.Point{X: 0, Y: 200}, 4) }, ui.Rect{X: 0, Y: -1200, W: 1600, H: 3200}},
		{"double tapped", func(tt *ui.Tester) {
			tt.PressButton(ui.Point{X: 1, Y: 200}, 0, 2)
			tt.ReleaseButton(ui.Point{X: 1, Y: 200}, 0)
			tt.Advance(3 * time.Second)
		}, ui.Rect{X: 0, Y: -400, W: 800, H: 1600}},
	} {
		z := ui.NewSignal(Zoom{})
		tt := ui.NewTester(func() {
			Zoomable(z, ZoomOptions{}, func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Label("photo")
			}).Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 800, 400)
		c.zoom(tt)
		tt.Resize(400, 800)
		if r, _ := tt.Find("photo"); r != c.want {
			t.Errorf("%s, then turned, it shows at %v, want %v", c.name, r, c.want)
		}
		swipe(tt, ui.Point{X: 200, Y: 400}, ui.Point{X: 150, Y: 400})
		if r, _ := tt.Find("photo"); r.X != c.want.X-50 {
			t.Errorf("%s, turned and dragged by -50, it shows at %v", c.name, r)
		}
	}
}

// A double tap zooms around the finger, also where Max stops it before
// DoubleTap.
func TestZoomableDoubleTapMax(t *testing.T) {
	z := ui.NewSignal(Zoom{})
	tt := ui.NewTester(func() {
		Zoomable(z, ZoomOptions{Max: 1.5}, func() {}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	tt.PressButton(ui.Point{X: 80, Y: 100}, 0, 2)
	if v := z.Peek(); v != (Zoom{Scale: 1.5, X: 10}) {
		t.Errorf("double tapped at 80, 100: %+v, want 1.5 and 10 to the right", v)
	}
}

// The months a DatePicker shows are named in the window's language.
func TestDatePickerMonthNames(t *testing.T) {
	v := ui.NewSignal(time.Date(2024, time.March, 15, 9, 30, 0, 0, time.UTC))
	tt := ui.NewTester(func() {
		DatePicker(v)
	}, 400, 200)
	if !tt.HasText("March") || !tt.HasText("15") || !tt.HasText("2024") {
		t.Errorf("shows %q", tt.Texts())
	}
}

// A TimePicker has 12 hours and a wheel of AM and PM where the user's
// region writes times so, and 24 hours where it does not, as the region
// changes; spinning the AM and PM wheel moves the time by 12 hours.
func TestTimePickerHourCycle(t *testing.T) {
	v := ui.NewSignal(time.Date(2024, time.March, 15, 21, 5, 0, 0, time.UTC))
	tt := ui.NewTester(func() {
		TimePicker(v).Style(style.Width(style.Fill))
	}, 300, 200)
	tt.SetRegion(i18n.Region{Locale: "en-US", HourCycle: 12})
	tt.Frame()
	if !tt.HasText("PM") || !tt.HasText("9") || tt.HasText("21") {
		t.Fatalf("12 hours: %q", tt.Texts())
	}
	tt.Focus("AM/PM")
	tt.Key(0, ui.KeyUp)
	if h := v.Peek().Hour(); h != 9 {
		t.Errorf("AM chosen: hour %d", h)
	}
	tt.Focus("Hour")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	if h := v.Peek().Hour(); h != 0 {
		t.Errorf("12 AM chosen: hour %d", h)
	}
	tt.SetRegion(i18n.Region{Locale: "en-GB", HourCycle: 24})
	tt.Frame()
	if tt.HasText("AM") || !tt.HasText("00") {
		t.Errorf("24 hours: %q", tt.Texts())
	}
}

// DatePicker and TimePicker return their own *Element types embedding
// ui.Element, with chainable Style, Label and Disabled.
func TestPickerElements(t *testing.T) {
	initial := time.Date(2024, time.March, 15, 9, 30, 0, 0, time.UTC)
	date := ui.NewSignal(initial)
	clock := ui.NewSignal(initial)
	locked := ui.NewSignal(true)
	var dp *DatePickerElement
	var tp *TimePickerElement
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			dp = DatePicker(date).Style(style.Width(style.Fill)).Label("Birthday").Disabled(locked)
			tp = TimePicker(clock).Style(style.Width(style.Fill)).Label("Alarm").Disabled(locked)
		})
	}, 400, 400)
	if dp == nil || tp == nil {
		t.Fatalf("nil picker element: dp=%v tp=%v", dp, tp)
	}
	if _, ok := tt.AccessNamed("Birthday"); !ok {
		t.Errorf("DatePicker Label not exposed in accessibility tree")
	}
	if _, ok := tt.AccessNamed("Alarm"); !ok {
		t.Errorf("TimePicker Label not exposed in accessibility tree")
	}
	// Disabled propagates to the wheels inside the picker.
	tt.Focus("Day")
	tt.Key(0, ui.KeyDown)
	if !date.Peek().Equal(initial) {
		t.Errorf("disabled DatePicker changed to %v", date.Peek())
	}
	locked.Set(false)
	tt.Frame()
	tt.Focus("Day")
	tt.Key(0, ui.KeyDown)
	if date.Peek().Day() != 16 {
		t.Errorf("re-enabled DatePicker: day = %d, want 16", date.Peek().Day())
	}
}

// A sheet's content keeps clear of the home indicator, and a BottomBar
// draws its background down under it, hiding as the keyboard comes up.
func TestSafeAreaPadding(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Grow(1))
			BottomBar(ui.NewSignal(0), BarButton{Label: "Home"}).Label("bar")
		})
		Sheet(open, SheetOptions{Detents: []float32{0.5}}, func() {
			ui.Box().Label("content").Style(style.Width(style.Fill), style.Grow(1))
		})
	}, 400, 800)
	tt.SetInsets(0, 0, 34, 0)
	advance(tt, 2*time.Second)
	if r, _ := tt.Find("content"); r.Y+r.H != 800-34 {
		t.Errorf("the sheet's content ends at %v", r.Y+r.H)
	}
	open.Set(false)
	advance(tt, time.Second)
	if px := tt.Image().RGBAAt(5, 795); px == tt.Image().RGBAAt(5, 300) || px != tt.Image().RGBAAt(5, 770) {
		t.Errorf("under the bar, the home indicator's band shows %v, the window %v, the bar %v", px, tt.Image().RGBAAt(5, 300), tt.Image().RGBAAt(5, 770))
	}
	bar, _ := tt.Find("bar")
	if bar.Y+bar.H != 800-34 {
		t.Errorf("the bar ends at %v", bar.Y+bar.H)
	}
	tt.SetInsets(0, 0, 300, 0)
	tt.Frame()
	if _, ok := tt.Find("bar"); ok {
		t.Error("the bar shows over the keyboard")
	}
}

// A finger going down a sheet's list scrolled to its top drags the sheet
// down and away; down a list scrolled from its top, it scrolls the list,
// and the sheet stays.
func TestSheetListHandsOver(t *testing.T) {
	sheet := func() (*ui.Tester, *ui.Signal[bool], *ui.Element) {
		open := ui.NewSignal(true)
		content := new(ui.Element)
		tt := ui.NewTester(func() {
			Sheet(open, SheetOptions{Detents: []float32{0.5}}, func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
					*content = ui.Box().Style(style.Height(2000), style.NoShrink(true))
				})
			})
		}, 400, 800)
		advance(tt, 2*time.Second)
		return tt, open, content
	}
	tt, open, _ := sheet()
	swipe(tt, ui.Point{X: 200, Y: 500}, ui.Point{X: 200, Y: 790})
	advance(tt, 2*time.Second)
	if open.Peek() {
		t.Error("down the list at its top, the sheet stays")
	}

	tt, open, content := sheet()
	top := content.Bounds().Y
	swipe(tt, ui.Point{X: 200, Y: 700}, ui.Point{X: 200, Y: 550})
	advance(tt, 2*time.Second)
	scrolled := content.Bounds().Y
	if scrolled >= top {
		t.Fatalf("up the list, its content stays at %v", scrolled)
	}
	swipe(tt, ui.Point{X: 200, Y: 500}, ui.Point{X: 200, Y: 540})
	advance(tt, 2*time.Second)
	if !open.Peek() {
		t.Fatal("down a list scrolled from its top, the sheet closed")
	}
	if y := content.Bounds().Y; y <= scrolled {
		t.Errorf("down the list, its content stays at %v", y)
	}
}

// A drawer slides in from its start, the right right to left; Escape
// closes it, as a tap outside does; it sets no timer while closed, and
// leaves none as it goes.
func TestDrawer(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		open := ui.NewSignal(false)
		mounted := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			if rtl {
				root.Direction(ui.RightToLeft)
			}
			root.Children(func() {
				ui.Show(mounted, func() {
					Drawer(open, DrawerOptions{Width: 200}, func() {
						ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("menu")
					})
				})
			})
		}, 400, 600)
		if n := tt.Timers(); n != 0 {
			t.Fatalf("a closed drawer set %d timers", n)
		}
		open.Set(true)
		advance(tt, time.Second)
		r, ok := tt.Find("menu")
		if !ok {
			t.Fatal("no menu shows")
		}
		if left := r.X < 100; left == rtl {
			t.Errorf("right to left %v, the drawer is at %v", rtl, r)
		}
		tt.Key(0, ui.KeyEscape)
		if open.Peek() {
			t.Error("Escape left it open")
		}
		mounted.Set(false) // gone while it closes
		tt.Frame()
		if n := tt.Timers(); n != 0 {
			t.Errorf("the drawer left %d timers set", n)
		}
	}
}

// The window turned right to left after the drawer was made, as an app's
// language is chosen while it runs, the drawer comes in from the right; one
// open then goes over there.
func TestDrawerFollowsDirection(t *testing.T) {
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		Drawer(open, DrawerOptions{Width: 200}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("menu")
		})
	}, 400, 600)
	at := func(when string, want float32) {
		t.Helper()
		advance(tt, time.Second)
		if r, ok := tt.Find("menu"); !ok || abs(r.X-want) > 0.5 {
			t.Errorf("%s: the drawer shows %v at %v, want %v", when, ok, r.X, want)
		}
	}
	tt.SetDirection(ui.RightToLeft)
	open.Set(true)
	at("opened right to left", 200)
	tt.SetDirection(ui.LeftToRight)
	at("turned left to right while open", 0)
	// A finger drags it away to its new side.
	swipe(tt, ui.Point{X: 180, Y: 300}, ui.Point{X: 20, Y: 300})
	if open.Peek() {
		t.Error("dragged to the left, it stays open")
	}
}

// A sheet gone while it closes leaves no timer set.
func TestSheetCancelsTimers(t *testing.T) {
	open := ui.NewSignal(true)
	mounted := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(mounted, func() { Sheet(open, SheetOptions{}, func() {}) })
	}, 400, 800)
	advance(tt, time.Second)
	open.Set(false)
	tt.Frame()
	mounted.Set(false)
	tt.Frame()
	if n := tt.Timers(); n != 0 {
		t.Errorf("the sheet left %d timers set", n)
	}
}

// A sheet and a drawer that the app closes while a finger drags them go
// away, and opened again come back to where they rest.
func TestClosedWhileDragged(t *testing.T) {
	for _, drawer := range []bool{false, true} {
		open := ui.NewSignal(true)
		content := func() { ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content") }
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			if drawer {
				Drawer(open, DrawerOptions{}, content)
			} else {
				Sheet(open, SheetOptions{}, content)
			}
		}, 400, 800)
		advance(tt, 2*time.Second)
		rest, _ := tt.Find("content")
		from, to := ui.Point{X: 200, Y: 600}, ui.Point{X: 200, Y: 680}
		if drawer {
			to = ui.Point{X: 120, Y: 600}
		}
		tt.FingerDown(from)
		for i := 1; i <= 8; i++ {
			f := float32(i) / 8
			tt.FingerMove(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
			tt.Advance(16 * time.Millisecond)
		}
		if r, _ := tt.Find("content"); r == rest {
			t.Fatalf("drawer %v: the finger does not drag it", drawer)
		}
		open.Set(false)
		advance(tt, 2*time.Second)
		if _, ok := tt.Find("content"); ok {
			t.Errorf("drawer %v: closed, it stays", drawer)
		}
		tt.FingerUp(to)
		open.Set(true)
		advance(tt, 2*time.Second)
		if r, _ := tt.Find("content"); r != rest {
			t.Errorf("drawer %v: opened again, it rests at %v, not %v", drawer, r, rest)
		}
	}
}

// A sheet pulled up past its last detent, and a drawer pulled on past
// open, show their color at the window's edge they leave, not what is
// under them, and go back as the finger lifts.
func TestPulledPastShowsNoGap(t *testing.T) {
	red := style.RGB(255, 0, 0)
	page := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(red))
	}
	for _, tc := range []struct {
		name       string
		view       func(open *ui.Signal[bool])
		from, to   ui.Point
		edge, mine ui.Point // a point at the edge it leaves, and one in it at rest
	}{
		{"sheet", func(open *ui.Signal[bool]) {
			Sheet(open, SheetOptions{Detents: []float32{0.3, 0.6}}, func() {
				ui.Box().Style(style.Width(style.Fill), style.Grow(1))
			})
		}, ui.Point{X: 200, Y: 650}, ui.Point{X: 200, Y: 0}, ui.Point{X: 6, Y: 797}, ui.Point{X: 200, Y: 700}},
		{"drawer", func(open *ui.Signal[bool]) {
			Drawer(open, DrawerOptions{Width: 200}, func() {})
		}, ui.Point{X: 100, Y: 400}, ui.Point{X: 400, Y: 400}, ui.Point{X: 3, Y: 400}, ui.Point{X: 150, Y: 400}},
	} {
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			page()
			tc.view(open)
		}, 400, 800)
		advance(tt, 2*time.Second)
		rest := tt.Image().RGBAAt(int(tc.mine.X), int(tc.mine.Y))
		tt.FingerDown(tc.from)
		for i := 1; i <= 10; i++ {
			f := float32(i) / 10
			tt.FingerMove(ui.Point{X: tc.from.X + (tc.to.X-tc.from.X)*f, Y: tc.from.Y + (tc.to.Y-tc.from.Y)*f})
			tt.Advance(16 * time.Millisecond)
		}
		advance(tt, 200*time.Millisecond)
		if got := tt.Image().RGBAAt(int(tc.edge.X), int(tc.edge.Y)); got != rest {
			t.Errorf("%s pulled past: %v at the edge it left, its color %v", tc.name, got, rest)
		}
		tt.FingerUp(tc.to)
		advance(tt, 2*time.Second)
		if !open.Peek() || tt.Image().RGBAAt(int(tc.mine.X), int(tc.mine.Y)) != rest {
			t.Errorf("%s let go: open %v", tc.name, open.Peek())
		}
	}
}

// An action with an Icon shows it above its label, as Mail's swipe
// actions; one without keeps its label in the middle.
func TestSwipeRowActionIcon(t *testing.T) {
	var s SwipeState
	icon := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 4h16v16H4z"/></svg>`))
	archived := 0
	tt := ui.NewTester(func() {
		SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{
			{Label: "Archive", Icon: icon, OnTap: func() { archived++ }},
			{Label: "Delete", Destructive: true},
		}}, func() { ui.Box().Style(style.Height(60), style.Width(style.Fill)) })
	}, 300, 200)
	swipe(tt, ui.Point{X: 290, Y: 30}, ui.Point{X: 100, Y: 30})
	if !ui.Untrack(s.Open) {
		t.Fatal("swiped, it stays closed")
	}
	// The icon, white, is drawn above the middle of its action; the
	// action without one has only its color there.
	img := tt.Image()
	k := img.Bounds().Dx() / 300
	archive, _ := tt.Find("Archive")
	x := int(archive.X + archive.W/2)
	if c := img.RGBAAt(x*k, 20*k); c.R < 200 || c.G < 200 || c.B < 200 {
		t.Errorf("above the middle of an action with an icon: %v, not its white icon", c)
	}
	del, _ := tt.Find("Delete")
	if c := img.RGBAAt(int(del.X+del.W/2)*k, 20*k); c.G > 150 {
		t.Errorf("above the middle of an action without an icon: %v, not its color", c)
	}
	tt.Click("Archive")
	advance(tt, time.Second)
	if archived != 1 {
		t.Errorf("tapping the action with an icon: %d archives", archived)
	}
}

// Rounded actions are tiles a little in from the row's edges: the row's
// corner shows the page, the tile's middle its color.
func TestSwipeRowRounded(t *testing.T) {
	var s SwipeState
	tt := ui.NewTester(func() {
		SwipeRow(&s, SwipeOptions{Rounded: true, Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}},
			func() { ui.Box().Style(style.Height(60), style.Width(style.Fill)) })
	}, 300, 200)
	swipe(tt, ui.Point{X: 280, Y: 30}, ui.Point{X: 170, Y: 30})
	if !ui.Untrack(s.Open) {
		t.Fatal("swiped, it stays closed")
	}
	img := tt.Image()
	k := img.Bounds().Dx() / 300
	// The tile's color above its label, whose glyphs its middle may show.
	tile, _ := tt.Find("Delete")
	corner, middle := img.RGBAAt(298*k, 1*k), img.RGBAAt(int(tile.X+tile.W/2)*k, int(tile.Y+4)*k)
	if corner == middle {
		t.Errorf("the row's corner shows the tile's color %v", middle)
	}
	if middle.R < 150 || middle.G > 150 {
		t.Errorf("the tile's middle is %v, not its Danger color", middle)
	}
	// The tile stands apart from the face as from the row's edge.
	face := 300 + ui.Untrack(s.offset().Get)
	if gap, edge := tile.X-face, 300-(tile.X+tile.W); gap < swipeTileInset-0.5 || gap > edge+0.5 || gap < edge-0.5 {
		t.Errorf("the tile %v: %v from the face, %v from the row's edge", tile, gap, edge)
	}
}

// Right to left, the window's direction or an element's own, a row's
// Trailing actions are on the left and its Leading ones on the right, each
// from its edge in as left to right: a finger going right shows Trailing.
// One open as the window turns shows the same actions, on their new side.
func TestSwipeRowRightToLeft(t *testing.T) {
	for _, whole := range []bool{true, false} {
		for _, rounded := range []bool{false, true} {
			var s SwipeState
			ran := ""
			action := func(label string) SwipeAction {
				return SwipeAction{Label: label, OnTap: func() { ran += label }}
			}
			tt := ui.NewTester(func() {
				el := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
				if !whole {
					el.Direction(ui.RightToLeft)
				}
				el.Children(func() {
					SwipeRow(&s, SwipeOptions{Rounded: rounded, Leading: []SwipeAction{action("Pin")}, Trailing: []SwipeAction{action("Archive"), action("Delete")}},
						func() { ui.Box().Style(style.Height(60), style.Width(style.Fill)).Label("face") })
				})
			}, 400, 200)
			if whole {
				tt.SetDirection(ui.RightToLeft)
			}
			// where returns the middles of the face and of an action.
			where := func(label string) (face, x float32) {
				f, _ := tt.Find("face")
				a, ok := tt.Find(label)
				if !ok {
					t.Errorf("whole %v, rounded %v: %s does not show", whole, rounded, label)
				}
				return f.X + f.W/2, a.X + a.W/2
			}
			room := float32(0)
			if rounded {
				room = swipeTileInset
			}
			left, right := ui.Point{X: 100, Y: 30}, ui.Point{X: 300, Y: 30}
			swipe(tt, left, right)
			face, del := where("Delete")
			_, archive := where("Archive")
			if want := 200 + 2*swipeActionWidth + room; abs(face-want) > 1 || del >= archive || archive > 2*swipeActionWidth {
				t.Errorf("whole %v, rounded %v: swiped right, the face is at %v (want %v), Archive at %v, Delete at %v", whole, rounded, face, want, archive, del)
			}
			if whole {
				tt.SetDirection(ui.LeftToRight)
				advance(tt, time.Second)
				if face, del := where("Delete"); face >= 200 || del < 400-swipeActionWidth {
					t.Errorf("rounded %v: turned left to right while open, the face is at %v, Delete at %v", rounded, face, del)
				}
				tt.SetDirection(ui.RightToLeft)
				advance(tt, time.Second)
			}
			tt.Click("Delete")
			advance(tt, time.Second)
			if ran != "Delete" || ui.Untrack(s.Open) {
				t.Errorf("whole %v, rounded %v: tapping Delete ran %q, open %v", whole, rounded, ran, ui.Untrack(s.Open))
			}
			swipe(tt, right, left)
			if face, pin := where("Pin"); abs(face-(200-swipeActionWidth-room)) > 1 || pin < 400-swipeActionWidth {
				t.Errorf("whole %v, rounded %v: swiped left, the face is at %v, Pin at %v", whole, rounded, face, pin)
			}
		}
	}
}

// Right to left, a closing row's actions go toward their edge, the left.
func TestSwipeRowClosesOverActionsRightToLeft(t *testing.T) {
	var s SwipeState
	tt := ui.NewTester(func() {
		SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}},
			func() { ui.Box().Style(style.Height(60), style.Width(style.Fill)) })
	}, 300, 200)
	tt.SetDirection(ui.RightToLeft)
	at := func() color.RGBA {
		img := tt.Image()
		k := img.Bounds().Dx() / 300
		return img.RGBAAt(5*k, 30*k)
	}
	rest := at()
	swipe(tt, ui.Point{X: 20, Y: 30}, ui.Point{X: 130, Y: 30})
	action := at()
	if action == rest {
		t.Fatal("open, the row's left edge does not show its action")
	}
	s.Close()
	tt.Advance(16 * time.Millisecond)
	tt.Advance(16 * time.Millisecond)
	if got := at(); got != action {
		t.Errorf("two frames into closing, the row's left edge shows %v, not the action's %v", got, action)
	}
	advance(tt, time.Second)
	if got := at(); got != rest {
		t.Errorf("closed, the row's left edge shows %v, not the face's %v", got, rest)
	}
}

// A theme or signal read inside a SwipeRow's content (as Rating reads the
// theme) does not remake the row; only its own direction does, while
// bindings inside content still follow their signals.
func TestSwipeRowContentUntracked(t *testing.T) {
	builds := 0
	label := ui.NewSignal("first")
	rating := ui.NewSignal(3)
	tt := ui.NewTester(func() {
		SwipeRow(nil, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
			builds++
			ui.Row().Style(style.Height(60), style.Width(style.Fill)).Children(func() {
				ui.Rating(rating, 5)
				ui.Text(label)
			})
		})
	}, 400, 200)
	tt.Frame()
	if builds != 1 {
		t.Fatalf("initial builds = %d, want 1", builds)
	}
	tt.SetDark(true)
	label.Set("second")
	tt.Frame()
	if builds != 1 {
		t.Errorf("after dark mode and label update: builds = %d, want 1", builds)
	}
	if !tt.HasText("second") {
		t.Errorf("label binding did not update: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %q", u)
	}
	tt.SetDirection(ui.RightToLeft)
	if builds != 2 {
		t.Errorf("after direction change: builds = %d, want 2", builds)
	}
}

// flick moves a finger from one point to another in a few frames and
// lifts it at once, throwing what it moved.
func flick(tt *ui.Tester, from, to ui.Point) {
	tt.FingerDown(from)
	const n = 3
	for i := 1; i <= n; i++ {
		f := float32(i) / n
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
	}
	tt.FingerUp(to)
	advance(tt, 2*time.Second)
}

// A page turns thrown as ViewPager's does: past 25 DIPs at 400 DIPs a
// second or more, the way it was thrown; a quick throw shorter than that
// turns none.
func TestPageViewThrow(t *testing.T) {
	page := ui.NewSignal(1)
	tt := ui.NewTester(func() {
		PageView(page, 5, func(i int) {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 400)
	// A quarter of the way, quickly.
	flick(tt, ui.Point{X: 300, Y: 200}, ui.Point{X: 200, Y: 200})
	if page.Peek() != 2 {
		t.Fatalf("thrown 100 DIPs left: page %d, want 2", page.Peek())
	}
	flick(tt, ui.Point{X: 200, Y: 200}, ui.Point{X: 300, Y: 200})
	if page.Peek() != 1 {
		t.Fatalf("thrown 100 DIPs right: page %d, want 1", page.Peek())
	}
	// Short of the fling distance, however quick.
	tt.FingerDown(ui.Point{X: 300, Y: 200})
	tt.FingerMove(ui.Point{X: 290, Y: 200})
	tt.Advance(time.Millisecond)
	tt.FingerMove(ui.Point{X: 278, Y: 200})
	tt.FingerUp(ui.Point{X: 278, Y: 200})
	advance(tt, 2*time.Second)
	if page.Peek() != 1 {
		t.Errorf("thrown 22 DIPs: page %d, want 1", page.Peek())
	}
}

// A slightly diagonal drag on a page's list scrolls the list: the
// pager claims only a horizontal drag past the paging slop, two to one.
func TestPageViewDiagonalScrollsList(t *testing.T) {
	page := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		PageView(page, 3, func(i int) {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(2000), style.NoShrink(true)).Label("list")
			})
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 400)
	at := func() (float32, float32) {
		r, ok := tt.Find("list")
		if !ok {
			t.Fatal("no list")
		}
		return r.X, r.Y
	}
	x0, y0 := at()
	// 12 DIPs straight left: short of the 16 DIP paging slop (twice the
	// 8 DIP touch slop), the pager does not claim it.
	tt.FingerDown(ui.Point{X: 350, Y: 350})
	tt.FingerMove(ui.Point{X: 338, Y: 350})
	tt.Advance(16 * time.Millisecond)
	if x, _ := at(); x != x0 {
		t.Errorf("a 12 DIP move claimed the pager: list at %v, want %v", x, x0)
	}
	tt.FingerUp(ui.Point{X: 338, Y: 350})
	advance(tt, time.Second)
	// 60 left and 30 up: horizontal-ish, but not two to one, so the
	// list scrolls and the page stays.
	tt.FingerDown(ui.Point{X: 350, Y: 350})
	for i := 1; i <= 8; i++ {
		f := float32(i) / 8
		tt.FingerMove(ui.Point{X: 350 - 60*f, Y: 350 - 30*f})
		tt.Advance(16 * time.Millisecond)
	}
	advance(tt, 200*time.Millisecond)
	if _, y := at(); y >= y0 {
		t.Errorf("a diagonal drag left the list at %v, want it scrolled from %v", y, y0)
	}
	tt.FingerUp(ui.Point{X: 290, Y: 320})
	advance(tt, time.Second)
	if page.Peek() != 0 {
		t.Errorf("a diagonal drag flipped to page %d", page.Peek())
	}
}

// A flick flips a page only past 25 DIPs of travel at over 400 DIPs a
// second, as ViewPager's minimum fling distance and velocity say: a
// fast flick that barely travelled stays.
func TestPageViewFlickNeedsTravel(t *testing.T) {
	page := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		PageView(page, 3, func(i int) {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 100, 200)
	flick := func(to float32) {
		tt.FingerDown(ui.Point{X: 90, Y: 100})
		for range 3 {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 90, Y: 100})
		}
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: to, Y: 100})
		tt.FingerUp(ui.Point{X: to, Y: 100})
		advance(tt, time.Second)
	}
	flick(70) // 20 DIPs of travel, over 400 DIPs a second
	if page.Peek() != 0 {
		t.Fatalf("a flick of 20 DIPs flipped to page %d", page.Peek())
	}
	flick(60) // 30 DIPs of travel, over 400 DIPs a second
	if page.Peek() != 1 {
		t.Errorf("a flick of 30 DIPs stayed on page %d", page.Peek())
	}
}

// An action sheet of more actions than it has the room for scrolls to the
// last, its Cancel staying in the window, and a tap on what is clear
// around its groups, as one outside it, closes it and chooses nothing.
func TestActionSheet(t *testing.T) {
	defer SetLook(Automatic)
	for _, l := range []Look{Cupertino, Material} {
		SetLook(l)
		open, chosen := ui.NewSignal(true), -1
		sheet := func(n int) *ui.Tester {
			open, chosen = ui.NewSignal(true), -1
			var actions []Action
			for i := range n {
				actions = append(actions, Action{Label: string(rune('a' + i)), OnTap: func() { chosen = i }})
			}
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
				ActionSheet(open, ActionSheetOptions{Title: "Title", Cancel: "Back"}, actions...)
			}, 400, 800)
			advance(tt, 2*time.Second)
			return tt
		}
		tap := func(tt *ui.Tester, p ui.Point) {
			tt.FingerDown(p)
			tt.FingerUp(p)
			advance(tt, 2*time.Second)
		}

		tt := sheet(20)
		for range 4 {
			flick(tt, ui.Point{X: 200, Y: 700}, ui.Point{X: 200, Y: 500})
			advance(tt, 2*time.Second)
		}
		if !open.Peek() {
			t.Fatalf("look %d: up its actions, the sheet closed", l)
		}
		if err := tt.Click("t"); err != nil || chosen != 19 || open.Peek() {
			t.Errorf("look %d: the last of 20 actions: %v, chose %d, open %v", l, err, chosen, open.Peek())
		}
		if l == Material {
			continue
		}
		tt = sheet(20)
		if err := tt.Click("Back"); err != nil || open.Peek() || chosen != -1 {
			t.Errorf("Cancel under 20 actions: %v, chose %d, open %v", err, chosen, open.Peek())
		}

		tt = sheet(2)
		for _, a := range tt.AccessAll()[2:] {
			if a.Name == "" && a.Role == ui.RoleGroup {
				t.Errorf("assistive technology reads a group without a name at %v", a.Bounds)
			}
		}
		title, _ := tt.Find("a")
		tap(tt, ui.Point{X: 200, Y: title.Y - 10})
		if !open.Peek() {
			t.Error("a tap on its title closed it")
		}
		tap(tt, ui.Point{X: 200, Y: title.Y - 150})
		if open.Peek() || chosen != -1 {
			t.Errorf("a tap over its groups: chose %d, open %v", chosen, open.Peek())
		}
	}
}

// A keyboard chooses from an action sheet, as a tablet's or a page's in a
// browser: opened with it, the sheet has the focus on its first action,
// Tab goes on to the others, passing over one disabled, and to its Cancel,
// and Enter and Space choose, the focus going back to what opened it.
func TestActionSheetKeyboard(t *testing.T) {
	defer SetLook(Automatic)
	for _, l := range []Look{Cupertino, Material} {
		SetLook(l)
		open, chosen := ui.NewSignal(false), ""
		tt := ui.NewTester(func() {
			ui.Button("More").OnClick(func() { open.Set(true) })
			ActionSheet(open, ActionSheetOptions{Title: "Title", Cancel: "Back"},
				Action{Label: "Share", OnTap: func() { chosen = "Share" }},
				Action{Label: "Move", Disabled: true, OnTap: func() { chosen = "Move" }},
				Action{Label: "Delete", Destructive: true, OnTap: func() { chosen = "Delete" }})
		}, 400, 800)
		// choose opens the sheet from the keyboard, goes to want with so
		// many tabs, and presses key there.
		choose := func(tabs int, want string, key ui.Key) {
			t.Helper()
			chosen = ""
			if err := tt.Focus("More"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyEnter)
			advance(tt, 2*time.Second)
			for range tabs {
				tt.Key(0, ui.KeyTab)
			}
			if !open.Peek() || !tt.Focused(want) {
				t.Errorf("look %d: %d tabs into the sheet, %q does not have the focus (open %v)", l, tabs, want, open.Peek())
			}
			tt.Key(0, key)
			advance(tt, 2*time.Second)
			if open.Peek() || !tt.Focused("More") {
				t.Errorf("look %d: %q chosen: open %v, the focus back %v", l, want, open.Peek(), tt.Focused("More"))
			}
		}
		if choose(0, "Share", ui.KeyEnter); chosen != "Share" {
			t.Errorf("look %d: Enter chose %q", l, chosen)
		}
		if choose(1, "Delete", ui.KeySpace); chosen != "Delete" {
			t.Errorf("look %d: Space chose %q", l, chosen)
		}
		if l == Cupertino {
			if choose(2, "Back", ui.KeyEnter); chosen != "" {
				t.Errorf("Cancel chose %q", chosen)
			}
		}
	}
}

// A keyboard goes to a BottomBar's destinations as to one stop of Tab, at
// the one chosen: the arrows go among them, and Enter and Space choose.
func TestBottomBarKeyboard(t *testing.T) {
	at := ui.NewSignal(1)
	tt := ui.NewTester(func() {
		ui.Button("Before")
		BottomBar(at, BarButton{Label: "Home"}, BarButton{Label: "Search"}, BarButton{Label: "Settings"})
		ui.Button("After")
	}, 400, 800)
	step := func(key ui.Key, focused string, chosen int) {
		t.Helper()
		tt.Key(0, key)
		if !tt.Focused(focused) || at.Peek() != chosen {
			t.Errorf("%v: %q has the focus %v, destination %d; want %d", key, focused, tt.Focused(focused), at.Peek(), chosen)
		}
	}
	step(ui.KeyTab, "Before", 1)
	step(ui.KeyTab, "Search", 1)
	step(ui.KeyRight, "Settings", 1)
	step(ui.KeyEnter, "Settings", 2)
	step(ui.KeyRight, "Home", 2)
	step(ui.KeySpace, "Home", 0)
	step(ui.KeyTab, "After", 0)
}

// Right to left, as the window turns and in an element given the
// direction, a PageView shows its page, the next on its left, and a
// finger going right turns to it.
func TestPageViewRightToLeft(t *testing.T) {
	for _, whole := range []bool{true, false} {
		page := ui.NewSignal(0)
		tt := ui.NewTester(func() {
			el := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
			if !whole {
				el.Direction(ui.RightToLeft)
			}
			el.Children(func() {
				PageView(page, 4, func(i int) {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Label(string(rune('a' + i)))
				})
			})
		}, 400, 300)
		if whole {
			tt.SetDirection(ui.RightToLeft)
		}
		at := func(i int) float32 {
			r, ok := tt.Find(string(rune('a' + i)))
			if !ok {
				t.Fatalf("whole %v: page %d is not made", whole, i)
			}
			return r.X
		}
		for p := range 4 {
			page.Set(p)
			advance(tt, time.Second)
			if x := at(p); abs(x) > 0.5 {
				t.Errorf("whole %v: page %d shows at %v", whole, p, x)
			}
			if p < 3 {
				if x := at(p + 1); abs(x+400) > 0.5 {
					t.Errorf("whole %v: page %d, after the one shown, is at %v", whole, p+1, x)
				}
			}
		}
		left, right := ui.Point{X: 100, Y: 150}, ui.Point{X: 300, Y: 150}
		page.Set(1)
		advance(tt, time.Second)
		flick(tt, left, right)
		if p := page.Peek(); p != 2 {
			t.Errorf("whole %v: thrown to the right from page 1: page %d", whole, p)
		}
		flick(tt, right, left)
		if p := page.Peek(); p != 1 {
			t.Errorf("whole %v: thrown to the left from page 2: page %d", whole, p)
		}
		// Past the first page it follows less far, and comes back.
		page.Set(0)
		advance(tt, time.Second)
		tt.FingerDown(right)
		for x := right.X; x >= left.X; x -= 20 {
			tt.FingerMove(ui.Point{X: x, Y: 150})
			tt.Advance(16 * time.Millisecond)
		}
		if x := at(0); x < -80 || x > -20 {
			t.Errorf("whole %v: pulled 200 past the first page, it is at %v", whole, x)
		}
		tt.FingerUp(left)
		advance(tt, time.Second)
		if x := at(0); page.Peek() != 0 || abs(x) > 0.5 {
			t.Errorf("whole %v: let go past the first page: page %d at %v", whole, page.Peek(), x)
		}
	}
}

// A PageView whose pages give an element a direction of its own (as media
// controls kept left to right in a right-to-left window) builds its pages
// once and lays that element out in its own direction.
func TestPageViewChildDirection(t *testing.T) {
	page := ui.NewSignal(0)
	builds := 0
	tt := ui.NewTester(func() {
		PageView(page, 2, func(i int) {
			builds++
			if builds > 20 {
				return
			}
			if i == 0 {
				ui.Row().Direction(ui.LeftToRight).Style(style.Width(200), style.Height(40)).Children(func() {
					ui.Box().Label("play").Style(style.Width(40), style.Height(20))
					ui.Box().Label("next").Style(style.Width(40), style.Height(20))
				})
			} else {
				ui.Box().Label("p1").Style(style.Width(style.Fill), style.Height(style.Fill))
			}
		})
	}, 400, 300)
	tt.Frame()
	if builds != 2 {
		t.Fatalf("ltr: built %d pages, want 2", builds)
	}
	tt.SetDirection(ui.RightToLeft)
	if builds != 4 {
		t.Fatalf("after rtl: built %d pages, want 4", builds)
	}
	play, ok1 := tt.Find("play")
	next, ok2 := tt.Find("next")
	if !ok1 || !ok2 {
		t.Fatalf("controls missing: play=%v next=%v", ok1, ok2)
	}
	if play.X >= next.X {
		t.Errorf("ltr controls in rtl PageView: play at %v, next at %v; want play left of next", play.X, next.X)
	}
}

// Right to left, a Switch that is on has its knob on the left, as
// UISwitch's.
func TestSwitchRightToLeft(t *testing.T) {
	on := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() { Switch(on, "Wi-Fi") })
		ui.Row().Direction(ui.RightToLeft).Style(style.Width(style.Fill)).Children(func() { Switch(on, "Bluetooth") })
	}, 200, 120)
	// knob says which end of the switch the knob's white is at.
	knob := func(label string) string {
		advance(tt, time.Second)
		r, _ := tt.Find(label)
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 200
		white := func(x float32) bool {
			r, g, b, _ := img.At(int(x*scale), int((r.Y+r.H/2)*scale)).RGBA()
			return r>>8 == 255 && g>>8 == 255 && b>>8 == 255
		}
		switch l, e := white(r.X+r.H/2), white(r.X+r.W-r.H/2); {
		case l && !e:
			return "left"
		case e && !l:
			return "right"
		}
		return "?"
	}
	for _, want := range []struct {
		d       ui.Direction
		off, on string
	}{{ui.LeftToRight, "left", "right"}, {ui.RightToLeft, "right", "left"}} {
		tt.SetDirection(want.d)
		on.Set(false)
		off, given := knob("Wi-Fi"), knob("Bluetooth")
		on.Set(true)
		if turned := knob("Wi-Fi"); off != want.off || turned != want.on {
			t.Errorf("%v: the knob is on the %s off and the %s on", want.d, off, turned)
		}
		if turned := knob("Bluetooth"); given != "right" || turned != "left" {
			t.Errorf("%v around one given right to left: its knob is on the %s off and the %s on", want.d, given, turned)
		}
	}
}

// Material rows add an Ink OnPointer listener for press ripples without
// claiming drags: swiping a SwipeRow or dismissing a Sheet starting on one
// still drags the container, while a Slider inside a SwipeRow keeps its
// horizontal drag.
func TestMaterialInkDoesNotBlockSwipes(t *testing.T) {
	prev := Current()
	SetLook(Material)
	defer SetLook(prev)

	t.Run("SwipeRow over ListRow", func(t *testing.T) {
		var s SwipeState
		tt := ui.NewTester(func() {
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
					ListRow(RowOptions{Title: "Item"}).OnClick(func() {})
				})
				ui.Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 300, 200)
		swipe(tt, ui.Point{X: 280, Y: 25}, ui.Point{X: 160, Y: 25})
		if !ui.Untrack(s.Open) {
			t.Errorf("Material SwipeRow over ListRow stayed closed")
		}
	})

	t.Run("Sheet over ListRow", func(t *testing.T) {
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			Sheet(open, SheetOptions{Detents: []float32{0.5}}, func() {
				ListRow(RowOptions{Title: "Item"}).OnClick(func() {})
			})
		}, 400, 800)
		advance(tt, 2*time.Second)
		swipe(tt, ui.Point{X: 200, Y: 440}, ui.Point{X: 200, Y: 790})
		if open.Peek() {
			t.Errorf("Material Sheet over ListRow stayed open")
		}
	})

	t.Run("Slider inside SwipeRow", func(t *testing.T) {
		var s SwipeState
		val := ui.NewSignal(0.0)
		tt := ui.NewTester(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
				ui.Box().Style(style.Padding(10)).Children(func() {
					ui.Slider(val, 0, 100).Style(style.Width(260))
				})
			})
		}, 300, 100)
		tt.FingerDown(ui.Point{X: 200, Y: 20})
		tt.FingerMove(ui.Point{X: 80, Y: 20})
		tt.FingerUp(ui.Point{X: 80, Y: 20})
		advance(tt, time.Second)
		if ui.Untrack(s.Open) || val.Peek() >= 40 {
			t.Errorf("Slider inside SwipeRow: open %v, val %v", ui.Untrack(s.Open), val.Peek())
		}
	})
}
