package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

var box40 = style.Of(style.Width(40), style.Height(40))

// TestPassThrough checks that the pointer goes through an element of
// PassThrough to what is under it, while one inside it still takes it,
// and that a binding of it lets the pointer through while it reports true.
func TestPassThrough(t *testing.T) {
	var under, inside, over int
	open := NewSignal(true)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { under++ })
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).PassThrough(true).OnClick(func() { t.Error("the element passing input through took a click") }).Children(func() {
				Box().Style(box40).Label("inside").OnClick(func() { inside++ })
			})
		})
	}, 300, 300)
	tt.ClickAt(Point{150, 150})
	if under != 1 {
		t.Fatalf("the element under took %d clicks", under)
	}
	if err := tt.Click("inside"); err != nil {
		t.Fatal(err)
	}
	if inside != 1 || under != 1 {
		t.Fatalf("the element inside took %d clicks, the one under %d", inside, under)
	}

	// Bound: it takes the pointer while open, and lets it through once
	// closed.
	tt = NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { under++ })
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).
				PassThrough(func() bool { return !open.Get() }).OnClick(func() { over++ })
		})
	}, 300, 300)
	tt.ClickAt(Point{150, 150})
	if over != 1 || under != 1 {
		t.Fatalf("open: the layer took %d clicks, the element under %d; want the layer's", over, under-1)
	}
	open.Set(false)
	tt.Frame()
	tt.ClickAt(Point{150, 150})
	if over != 1 || under != 2 {
		t.Fatalf("closed: the layer took %d clicks, the element under %d; want the one under's", over-1, under-1)
	}
}

// TestPassThroughMountedWarm checks that an element made passing the
// pointer through, over one whose tooltip shows at once as another just
// showed, hands the hover on as the frame lays it out, not in the body
// making it: the tooltip's write is not the body's.
func TestPassThroughMountedWarm(t *testing.T) {
	cover := style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(160), style.Height(30))
	blocks := NewSignal(true)
	tt := NewTester(func() {
		Box().Style(cover).Children(func() {
			Button("target").Tooltip("the target tooltip")
		})
		Show(blocks, func() {
			Button("cover").Style(cover).PassThrough(false)
		}, func() {
			Button("cover").Style(cover).PassThrough(true)
		})
		Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(50), style.Width(160), style.Height(30)).Children(func() {
			Button("warm source").Tooltip("the warm source tooltip")
		})
	}, 200, 120)
	tt.Hover("warm source")
	tt.Advance(2 * time.Second)
	tt.MoveTo(Point{X: 20, Y: 20})
	blocks.Set(false)
	tt.Frame()
	if !tt.HasText("the target tooltip") {
		t.Fatalf("once the cover passes the pointer through, the window shows %q", tt.Texts())
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("the hover moving is reported as the body's write: %v", w)
	}
}

// TestHitTest checks that an element takes the pointer where its HitTest
// says, and what is under it elsewhere: a ring's hole.
func TestHitTest(t *testing.T) {
	var ring, under int
	var hovered bool
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { under++ })
			Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Cursor(style.CursorPointer)).
				HitTest(func(x, y float32, r Rect) bool {
					dx, dy := x-(r.X+r.W/2), y-(r.Y+r.H/2)
					d := dx*dx + dy*dy
					return d <= 50*50 && d >= 30*30
				}).
				OnHover(func(on bool) { hovered = on }).
				OnClick(func() { ring++ })
		})
	}, 200, 200)
	tt.ClickAt(Point{50, 50}) // the hole
	if ring != 0 || under != 1 {
		t.Fatalf("a click in the hole: ring %d, under %d", ring, under)
	}
	tt.ClickAt(Point{50, 10}) // the ring
	if ring != 1 || under != 1 {
		t.Fatalf("a click on the ring: ring %d, under %d", ring, under)
	}
	tt.MoveTo(Point{50, 10})
	if !hovered || tt.Cursor() != style.CursorPointer {
		t.Errorf("over the ring: hovered %v, cursor %v", hovered, tt.Cursor())
	}
	tt.MoveTo(Point{50, 50})
	if hovered || tt.Cursor() == style.CursorPointer {
		t.Errorf("over the hole: hovered %v, cursor %v", hovered, tt.Cursor())
	}
}

// TestOnPressOutside checks that a popover's panel hears presses outside
// it, not those on it, on what it holds, or the press that opened it, and
// that the press goes on to what is under the pointer.
func TestOnPressOutside(t *testing.T) {
	open := NewSignal(false)
	var outside, inside, other int
	tt := NewTester(func() {
		Row().Style(style.Gap(20), style.Align(style.Start)).Children(func() {
			menu := Button("Menu").OnClick(func() { open.Set(true) })
			Button("Other").OnClick(func() { other++ })
			Show(open.Get, func() {
				AttachTo(menu, Placement{}, func(Element) {
					Column().Label("panel").Style(style.Padding(10)).
						OnPressOutside(func() { outside++; open.Set(false) }).
						OnPressInside(func() { inside++ }).
						Children(func() { Button("Item") })
				})
			})
		})
	}, 400, 300)
	if err := tt.Click("Menu"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Item") || outside != 0 {
		t.Fatalf("the panel shows %v, outside %d: the press opening it is outside it", tt.HasText("Item"), outside)
	}
	if err := tt.Click("Item"); err != nil {
		t.Fatal(err)
	}
	r, _ := tt.Find("panel")
	tt.ClickAt(Point{r.X + 2, r.Y + 2})
	if outside != 0 || inside != 2 {
		t.Fatalf("presses on the panel: outside %d, inside %d", outside, inside)
	}
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	if outside != 1 || other != 1 || open.Peek() {
		t.Fatalf("a press outside: outside %d, the button under it %d, open %v", outside, other, open.Peek())
	}
}

// TestOnPressOutsideOfTheAnchor checks that presses on the element an
// overlay is attached to, or in an overlay attached to the element, are
// not outside it.
func TestOnPressOutsideOfTheAnchor(t *testing.T) {
	var outside int
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Align(style.Start)).Children(func() {
			Row().Label("bar").OnPressOutside(func() { outside++ }).Children(func() {
				b := Button("Tools")
				AttachTo(b, Placement{}, func(Element) { Button("Hammer") })
			})
			Button("Away")
		})
	}, 400, 300)
	for _, s := range []string{"Tools", "Hammer"} {
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	if outside != 0 {
		t.Fatalf("presses on the bar and its overlay: %d outside", outside)
	}
	if err := tt.Click("Away"); err != nil {
		t.Fatal(err)
	}
	if outside != 1 {
		t.Fatalf("a press away: %d outside", outside)
	}
}

// TestObserveInput checks that an element sees the keys, text and presses
// that come to it or to one inside it, the outermost first, before the
// focused element, and with X and Y in its own box.
func TestObserveInput(t *testing.T) {
	text := NewSignal("")
	var seen []string
	var at Point
	off := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).ObserveInput(func(ev InputEvent) {
			seen = append(seen, "outer")
		}).Children(func() {
			Column().Style(style.Padding(10)).Disabled(off.Get).ObserveInput(func(ev InputEvent) {
				switch ev.Kind {
				case InputKeyDown:
					seen = append(seen, fmt.Sprint("key ", ev.Key == KeyLeft))
				case InputText:
					seen = append(seen, "text "+ev.Text)
				case InputPointerDown:
					seen = append(seen, "down")
					at = Point{ev.X, ev.Y}
				case InputPointerUp:
					seen = append(seen, "up")
				}
			}).Children(func() {
				TextInput(text).Label("field").Style(style.Width(100))
			})
			Button("outside")
		})
	}, 400, 300)
	r, _ := tt.Find("field")
	tt.ClickAt(Point{r.X + 3, r.Y + 4})
	if want := []string{"outer", "down", "outer", "up"}; !slices.Equal(seen, want) {
		t.Fatalf("a click saw %q, want %q", seen, want)
	}
	if at != (Point{13, 14}) {
		t.Errorf("the press at %v in the observing element, want {13 14}", at)
	}
	seen = nil
	tt.Type("a")
	tt.Key(0, KeyLeft)
	// The outer element sees the key go up too.
	if want := []string{"outer", "text a", "outer", "key true", "outer"}; !slices.Equal(seen, want) {
		t.Fatalf("typing saw %q, want %q", seen, want)
	}
	if text.Peek() != "a" {
		t.Fatal("observing took the text")
	}
	// Input elsewhere, and in a disabled element, is not seen.
	seen = nil
	if err := tt.Click("outside"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"outer", "outer"}; !slices.Equal(seen, want) {
		t.Fatalf("a click on a sibling saw %q, want %q", seen, want)
	}
	seen = nil
	off.Set(true)
	tt.Frame()
	tt.ClickAt(Point{r.X + 3, r.Y + 4})
	if slices.Contains(seen, "down") {
		t.Errorf("a disabled element observed %q", seen)
	}
}

// TestKeysDown checks that the keys held are known, as a game reads them,
// and come up as the window loses the keyboard.
func TestKeysDown(t *testing.T) {
	var c *Context
	var renders int
	tt := NewTester(func() {
		c = Current()
		Text(func() string {
			renders++
			if c.KeyDown(KeyW) {
				return "up"
			}
			return "still"
		})
	}, 200, 100)
	if c.KeyDown(KeyW) || len(c.KeysDown()) != 0 {
		t.Fatal("keys held at the start")
	}
	tt.KeyPress(0, KeyW)
	tt.KeyPress(Shift, KeyA)
	if !c.KeyDown(KeyW) || !c.KeyDown(KeyA) || !slices.Equal(c.KeysDown(), []Key{KeyW, KeyA}) {
		t.Fatalf("held %v", c.KeysDown())
	}
	if !tt.HasText("up") {
		t.Fatal("the text reading KeyDown did not follow it")
	}
	tt.KeyRelease(0, KeyW)
	if c.KeyDown(KeyW) || !tt.HasText("still") {
		t.Fatalf("W let go: held %v", c.KeysDown())
	}
	tt.SetFocused(false)
	if len(c.KeysDown()) != 0 {
		t.Fatalf("held %v without the keyboard", c.KeysDown())
	}
}

// TestShortcutRepeated checks that a shortcut's handler tells a key held
// down repeating from its first press.
func TestShortcutRepeated(t *testing.T) {
	var got []bool
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Shortcut(0, KeyJ, func() { got = append(got, c.ShortcutRepeated()) })
	}, 200, 100)
	tt.Key(0, KeyJ)
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyJ), Repeat: true})
	tt.Frame()
	if !slices.Equal(got, []bool{false, true}) {
		t.Fatalf("ShortcutRepeated said %v", got)
	}
	if c.ShortcutRepeated() {
		t.Error("ShortcutRepeated outside a handler")
	}
}

// TestOverlayShortcut checks that the overlay on top takes its key
// wherever the focus is, before the window's shortcuts.
func TestOverlayShortcut(t *testing.T) {
	first, second := NewSignal(true), NewSignal(true)
	var window int
	tt := NewTester(func() {
		Shortcut(0, KeyEscape, func() { window++ })
		Button("main")
		Show(first.Get, func() {
			Overlay(func() {
				Column().Label("first").OverlayShortcut(0, KeyEscape, func() { first.Set(false) }).Children(func() { Text("one") })
			})
		})
		Show(second.Get, func() {
			Overlay(func() {
				Column().Label("second").OverlayShortcut(0, KeyEscape, func() { second.Set(false) }).Children(func() { Text("two") })
			})
		})
	}, 300, 200)
	if err := tt.Focus("main"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEscape)
	if second.Peek() || !first.Peek() {
		t.Fatalf("Escape closed first %v second %v; want the one on top", !first.Peek(), !second.Peek())
	}
	tt.Key(0, KeyEscape)
	if first.Peek() || window != 0 {
		t.Fatalf("the second Escape: first open %v, the window's shortcut ran %d times", first.Peek(), window)
	}
	tt.Key(0, KeyEscape)
	if window != 1 {
		t.Fatalf("with no overlay, the window's shortcut ran %d times", window)
	}
}

// TestModal checks that an overlay's element of Modal takes the focus,
// keeps Tab and the pointer, and hides what is behind it from assistive
// technology, and the focus comes back as it goes.
func TestModal(t *testing.T) {
	open := NewSignal(false)
	var behind int
	tt := NewTester(func() {
		Button("Open").OnClick(func() { open.Set(true) })
		Button("Behind").OnClick(func() { behind++ })
		Show(open.Get, func() {
			Overlay(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Modal().Children(func() {
					Button("OK").OnClick(func() { open.Set(false) })
					Button("Cancel")
				})
			})
		})
	}, 300, 200)
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("OK") {
		t.Fatal("the modal did not take the focus")
	}
	if got := tabs(tt, 0, 3, "Open", "Behind", "OK", "Cancel"); !slices.Equal(got, []string{"Cancel", "OK", "Cancel"}) {
		t.Fatalf("Tab went %q out of the modal", got)
	}
	r, _ := tt.Find("Behind")
	tt.ClickAt(Point{r.X + 2, r.Y + 2})
	if behind != 0 {
		t.Fatal("a click reached the button behind the modal")
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Behind" {
			t.Fatal("assistive technology sees what is behind the modal")
		}
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("Open") {
		t.Fatal("the focus did not come back as the modal went")
	}
}

// TestPointerDevice checks that pointer events tell the device and how
// hard a pen presses.
func TestPointerDevice(t *testing.T) {
	var got []PointerEvent
	tt := NewTester(func() {
		Box().Style(box40).Label("pad").OnPointer(func(ev PointerEvent) { got = append(got, ev) })
	}, 100, 100)
	tt.ClickAt(Point{10, 10})
	if len(got) == 0 || got[0].Pointer != PointerMouse || got[0].Pressure != 0.5 {
		t.Fatalf("a mouse press: %+v; want PointerMouse at 0.5", got)
	}
	got = nil
	tt.UsePointer(PointerPen, 0.8)
	tt.Press(Point{10, 10}, 0)
	tt.Release(Point{10, 10})
	if len(got) < 2 || got[0].Pointer != PointerPen || got[0].Pressure != 0.8 || got[len(got)-1].Pressure != 0 {
		t.Fatalf("a pen press: %+v; want PointerPen at 0.8, then 0 as it lifts", got)
	}
	// A real in-contact zero-pressure sample must survive when PressureKnown is set,
	// while an unknown zero while down still defaults to Pointer Events' 0.5.
	got = nil
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 10, Y: 10, Button: 0, Clicks: 1, Pointer: platform.PointerPen, Pressure: 0, PressureKnown: true})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 12, Y: 10, Pointer: platform.PointerPen, Pressure: 0, PressureKnown: true})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 14, Y: 10, Pointer: platform.PointerPen, Pressure: 0})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 14, Y: 10, Button: 0, Clicks: 1, Pointer: platform.PointerPen, Pressure: 0, PressureKnown: true})
	if len(got) < 3 || got[0].Pressure != 0 || got[1].Pressure != 0 || got[2].Pressure != 0.5 {
		t.Fatalf("zero-pressure pen: %+v; want press=0, known move=0, unknown move=0.5", got)
	}
}

// TestOpenURLThen checks that what came of opening a URL comes to done.
func TestOpenURLThen(t *testing.T) {
	var c *Context
	tt := NewTester(func() { c = Current() }, 100, 100)
	var errs []error
	c.OpenURLThen("https://example.com", func(err error) { errs = append(errs, err) })
	tt.Frame()
	boom := errors.New("no browser")
	tt.FailOpenURL(boom)
	c.OpenURLThen("https://example.org", func(err error) { errs = append(errs, err) })
	tt.Frame()
	if len(errs) != 2 || errs[0] != nil || errs[1] != boom {
		t.Fatalf("done got %v", errs)
	}
	if !slices.Equal(tt.OpenedURLs(), []string{"https://example.com", "https://example.org"}) {
		t.Errorf("opened %q", tt.OpenedURLs())
	}
}

// TestWriteClipboardThen checks that a write of the clipboard tells done
// whether the text got there.
func TestWriteClipboardThen(t *testing.T) {
	var c *Context
	tt := NewTester(func() { c = Current() }, 100, 100)
	var errs []error
	c.WriteClipboardThen("one", func(err error) { errs = append(errs, err) })
	tt.Frame()
	if len(errs) != 1 || errs[0] != nil || tt.Clipboard() != "one" {
		t.Fatalf("a write: %v, the clipboard %q", errs, tt.Clipboard())
	}
	boom := errors.New("refused")
	tt.FailClipboard(boom)
	c.WriteClipboardThen("two", func(err error) { errs = append(errs, err) })
	tt.Frame()
	if len(errs) != 2 || errs[1] != boom || tt.Clipboard() != "one" {
		t.Fatalf("a refused write: %v, the clipboard %q", errs, tt.Clipboard())
	}
}

// TestNewTesterWith checks that the options hold from the first frame.
func TestNewTesterWith(t *testing.T) {
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	var dark, reduce bool
	var at time.Time
	NewTesterWith(func() {
		c := Current()
		dark, reduce, at = c.Theme().Dark, c.e.reduceMotion, c.Now()
	}, 100, 100, TesterOptions{Dark: true, ReduceMotion: true, Now: now})
	if !dark || !reduce || !at.Equal(now) {
		t.Fatalf("the first frame: dark %v, reduce motion %v, now %v", dark, reduce, at)
	}
	// Less motion asked for in the Preferences holds too, as
	// SetPreferences sets it.
	var prefs Preferences
	NewTesterWith(func() {
		c := Current()
		prefs, reduce = c.Preferences(), c.e.reduceMotion
	}, 100, 100, TesterOptions{Preferences: Preferences{ReduceMotion: true}})
	if !prefs.ReduceMotion || !reduce {
		t.Fatalf("Preferences{ReduceMotion: true}: the first frame's Preferences().ReduceMotion %v, reduce motion %v", prefs.ReduceMotion, reduce)
	}
}

// TestBlurCancelsThePress checks that the window losing the keyboard
// mid-press ends the press, canceled, as the button is let go of in
// another window and its release never comes here: the element is no
// longer pressed, and its release, back, is no click.
func TestBlurCancelsThePress(t *testing.T) {
	var kinds []PointerEventKind
	var clicks int
	tt := NewTester(func() {
		Box().Style(box40).Label("Target").OnClick(func() { clicks++ }).
			OnPointer(func(ev PointerEvent) { kinds = append(kinds, ev.Kind) })
	}, 100, 100)
	tt.Press(Point{X: 10, Y: 10}, 0)
	tt.MoveTo(Point{X: 20, Y: 20})
	if tt.e.pressed == 0 {
		t.Fatal("not pressed")
	}
	tt.SetFocused(false)
	if n := len(kinds); n == 0 || kinds[n-1] != PointerCancel {
		t.Fatalf("events %v, want the press canceled last", kinds)
	}
	if tt.e.pressed != 0 {
		t.Error("still pressed after the window lost the keyboard")
	}
	tt.SetFocused(true)
	kinds = nil
	tt.MoveTo(Point{X: 30, Y: 30})
	tt.Release(Point{X: 30, Y: 30})
	if slices.Contains(kinds, PointerRelease) {
		t.Errorf("events after the blur %v: the press went on", kinds)
	}
	if clicks != 0 {
		t.Errorf("%d clicks of a canceled press", clicks)
	}
}
