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
	corner, middle := img.RGBAAt(298*k, 1*k), img.RGBAAt(260*k, 30*k)
	if corner == middle {
		t.Errorf("the row's corner shows the tile's color %v", middle)
	}
	if middle.R < 150 || middle.G > 150 {
		t.Errorf("the tile's middle is %v, not its Danger color", middle)
	}
	// The tile stands apart from the face as from the row's edge.
	tile, _ := tt.Find("Delete")
	face := 300 + ui.Untrack(s.offset().Get)
	if gap, edge := tile.X-face, 300-(tile.X+tile.W); gap < swipeTileInset-0.5 || gap > edge+0.5 || gap < edge-0.5 {
		t.Errorf("the tile %v: %v from the face, %v from the row's edge", tile, gap, edge)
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
