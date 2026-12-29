package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textTester is a text input holding "hello world", 300 wide.
func textTester(t *testing.T) (*Tester, *Signal[string]) {
	t.Helper()
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextInput(v).Label("Note").Style(style.Width(300))
		})
	}, 400, 200)
	return tt, v
}

// selected returns the selection of the focused input, in runes.
func selected(tt *Tester) (int, int) {
	in := tt.TextInputState()
	return in.Start, in.End
}

// TestTouchTextHandles: a finger held on a word chooses it, with the
// system's edit menu over it; a finger on a handle drags its end, with
// the magnifier, and the menu shows again as it lifts; keys typed take
// the menu away.
func TestTouchTextHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	// On "world", past the middle.
	at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	if a, b := selected(tt); a != 6 || b != 11 {
		t.Fatalf("held on world: selected %d to %d", a, b)
	}
	menu, _ := tt.EditMenu()
	if !slices.Contains(menu, "copy") || !slices.Contains(menu, "cut") {
		t.Fatalf("the edit menu shows %q", menu)
	}
	f := tt.e.touch.(*fingers)
	_, start, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles show")
	}
	// iOS's knob at the end of the selection, below its line.
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("the end's knob shows %v, not the accent %v", knob, accent)
	}
	// The end handle, dragged back to before "world"'s second letter.
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("a finger landing leaves the edit menu")
	}
	to := Point{float32(start.X) + (float32(end.X-start.X))/5 + 1, from.Y}
	tt.FingerMove(Point{(from.X + to.X) / 2, from.Y})
	tt.FingerMove(to)
	if a, b := selected(tt); a != 6 || b >= 11 || b <= 6 {
		t.Errorf("the end dragged: selected %d to %d", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	if menu, _ := tt.EditMenu(); menu == nil {
		t.Error("no edit menu as the finger lifts off the handle")
	}
	tt.Type("X")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("typing leaves the edit menu")
	}
}

// TestTouchTextTapCaret: a tap places the caret; another on it shows the
// edit menu, and one more takes it away. On Android, the caret has a
// handle for a while.
func TestTouchTextTapCaret(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	tap := func(p Point) {
		t.Helper()
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	p := Point{r.X + r.W - 10, r.Y + r.H/2}
	tap(p)
	if a, b := selected(tt); a != 11 || b != 11 {
		t.Fatalf("a tap at the end: %d to %d", a, b)
	}
	f := tt.e.touch.(*fingers)
	if menu, _ := tt.EditMenu(); menu != nil || !f.caretHandle() {
		t.Errorf("a first tap: menu %q, caret handle %v", menu, f.caretHandle())
	}
	tap(p)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "paste") && !slices.Contains(menu, "selectAll") {
		t.Errorf("a tap on the caret shows %q", menu)
	}
	tap(p)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("a tap with the menu showing leaves %q", menu)
	}
	tt.Advance(5 * time.Second)
	if f.caretHandle() {
		t.Error("the caret's handle stays")
	}
}

// TestTouchTextZoom: zoomed, the system's edit menu and magnifier show
// where the text is in the window, and the input method's client tells
// the window's places, as the window's DIPs are the zoom's times the
// content's.
func TestTouchTextZoom(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	type told struct {
		menu, magnifier, finger Point
		bounds                  Rect
		index                   int
	}
	at := func(z float32) told {
		t.Helper()
		tt, _ := textTester(t)
		tt.SetZoom(z)
		r := box(t, tt, "Note") // in the window's DIPs
		win := func(p Point) Point { return Point{p.X * z, p.Y * z} }
		// Held on "world".
		p := Point{r.X + r.W*0.75 - 100*z, r.Y + r.H/2}
		tt.FingerDown(p)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(p)
		tt.Frame()
		if a, b := selected(tt); a != 6 || b != 11 {
			t.Fatalf("zoomed %v, held on world: selected %d to %d", z, a, b)
		}
		var w told
		_, w.menu = tt.EditMenu()
		c := tt.TextInputState().Client
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 6})
		if !ok {
			t.Fatalf("zoomed %v: no bounds", z)
		}
		w.bounds = Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
		w.index, _ = c.IndexForPoint(b.X+1, b.Y+b.H/2)
		f := tt.e.touch.(*fingers)
		_, _, end, _, _ := f.handles()
		from := win(Point{float32(end.X), float32(end.Y + end.H)})
		tt.FingerDown(from)
		w.finger = Point{from.X - 10*z, from.Y}
		tt.FingerMove(Point{from.X - 5*z, from.Y})
		tt.FingerMove(w.finger)
		w.magnifier, _ = tt.Magnifier()
		tt.FingerUp(w.finger)
		return w
	}
	a, b := at(1), at(2)
	if a.menu == (Point{}) || b.menu != (Point{2 * a.menu.X, 2 * a.menu.Y}) {
		t.Errorf("edit menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.magnifier != a.finger || b.magnifier != b.finger {
		t.Errorf("magnifier at %v under the finger at %v, %v under %v unzoomed", b.magnifier, b.finger, a.magnifier, a.finger)
	}
	if b.bounds != (Rect{2 * a.bounds.X, 2 * a.bounds.Y, 2 * a.bounds.W, 2 * a.bounds.H}) {
		t.Errorf("the client's bounds %v zoomed 2 times, %v unzoomed", b.bounds, a.bounds)
	}
	if a.index != 6 || b.index != 6 {
		t.Errorf("the client's index at the bounds: %d zoomed, %d unzoomed", b.index, a.index)
	}
}

// TestTouchPansSelectableText: a finger dragging over a text that can be
// selected, alone or in a Selectable container, pans what scrolls around
// it rather than selecting, also once it rested past the press delay, as
// before 1.0 (#3450); what the app gave OnPointer does too, unless it
// claims the drag (DragAxis, #4416).
func TestTouchPansSelectableText(t *testing.T) {
	long := strings.Repeat("A line of text to drag a finger over. ", 200)
	cases := []struct {
		name  string
		body  func()
		still bool
	}{
		{"text", func() { Text(long).Selectable() }, false},
		{"column", func() { Column().Children(func() { Text(long) }).Selectable() }, false},
		{"rich text", func() {
			RichText(func() { Text(long); Link("a link", "https://example.com") }).Selectable()
		}, false},
		{"rich text in a column", func() {
			Column().Children(func() { RichText(func() { Text(long) }) }).Selectable()
		}, false},
		{"OnPointer", func() { Text(long).Selectable().OnPointer(func(PointerEvent) {}) }, false},
		{"OnPointer with DragAxis", func() {
			Text(long).Selectable().OnPointer(func(PointerEvent) {}).DragAxis()
		}, true},
	}
	for _, c := range cases {
		for _, rest := range []time.Duration{0, 150 * time.Millisecond} {
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(c.body)
			}, 390, 760)
			tt.Frame()
			tt.FingerDown(Point{200, 500})
			tt.Advance(rest)
			for i := 1; i <= 20; i++ {
				tt.FingerMove(Point{200, 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(Point{200, 200})
			tt.Advance(16 * time.Millisecond)
			y, _ := scrollOf(tt, sv)
			if c.still && y != 0 {
				t.Errorf("%s, rested %v: scrolled %v, not following the finger", c.name, rest, y)
			} else if !c.still && y < 250 {
				t.Errorf("%s, rested %v: scrolled %v", c.name, rest, y)
			}
			tt.Close()
		}
	}
}

// TestTouchHoldSelectsWord: a finger held on a text that can be selected
// chooses the word under it, with the system's edit menu, as before 1.0.
func TestTouchHoldSelectsWord(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, name := range []string{"text", "column"} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				if name == "text" {
					Text("alpha beta gamma").Selectable()
				} else {
					Column().Children(func() { Text("alpha beta gamma") }).Selectable()
				}
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 390, 760)
		tt.Frame()
		r := box(t, tt, "alpha beta gamma")
		at := Point{r.X + r.W/2, r.Y + r.H/2} // on "beta"
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("%s: the edit menu shows %q", name, menu)
		}
		if !tt.Command("copy") || tt.Clipboard() != "beta" {
			t.Errorf("%s: held on beta, copied %q", name, tt.Clipboard())
		}
		tt.Close()
	}
}

type readOnlyTouchClient struct {
	primitiveClient
	readOnly bool
}

func (c *readOnlyTouchClient) NoInputMethod() bool { return false }
func (c *readOnlyTouchClient) ReadOnly() bool      { return c.readOnly }
func (c *readOnlyTouchClient) SetTextSelection(r TextInputRange) {
	c.selection = TextInputSelection{Range: r}
}
func (c *readOnlyTouchClient) Command(name string, run bool) bool {
	a, b := c.selection.Range.Start, c.selection.Range.End
	switch name {
	case "copy":
		return a != b
	case "selectAll":
		if run {
			c.selection = TextInputSelection{Range: TextInputRange{Start: 0, End: UTF16Len(c.text)}}
		}
		return len(c.text) > 0
	}
	return false
}

// TestTouchReadOnlyTextInputClientHandles: a read-only TextInputClient
// shows draggable selection handles for a selection while keeping input
// methods off and disallowing edits; a plain caret gets no handle.
func TestTouchReadOnlyTextInputClientHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	c := &readOnlyTouchClient{
		text:      "alpha beta gamma",
		selection: TextInputSelection{Range: TextInputRange{Start: 0, End: 5}},
		readOnly:  true,
	}
	tt := NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Label("ro").TextInputClient(c).OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerPress && ev.Clicks == 2 {
				c.selection = TextInputSelection{Range: TextInputRange{Start: 0, End: 5}}
			}
		})
	}, 300, 120)
	tt.Frame()
	r := box(t, tt, "ro")
	p := Point{r.X + 10, r.Y + 12}
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Frame()
	if active, _ := tt.TextInputActive(); active {
		t.Fatal("a read-only TextInputClient activated input methods")
	}
	if tt.TextInputState().Client != nil {
		t.Fatal("a read-only TextInputClient exposed a platform IME client")
	}
	f := tt.e.touch.(*fingers)
	_, start, end, sel, ok := f.handles()
	if !ok || sel.Start != 0 || sel.End != 5 {
		t.Fatalf("read-only client handles: ok=%v sel=%v", ok, sel)
	}
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("read-only client end knob shows %v, want accent %v", knob, accent)
	}
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on end handle, finger holds %d", f.tx.held)
	}
	to := Point{from.X + 40, from.Y}
	tt.FingerMove(to)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while dragging read-only client handle")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") || slices.Contains(menu, "cut") {
		t.Errorf("read-only edit menu shows %q", menu)
	}
	if c.selection.Range.End <= 5 {
		t.Errorf("dragging end handle left selection at %v", c.selection.Range)
	}
	tt.Type("NOPE")
	if c.text != "alpha beta gamma" {
		t.Errorf("read-only client was edited to %q", c.text)
	}
	_ = start

	// Android: a tap leaving a plain caret on a read-only client shows no caret handle.
	withOverscroll(t, overscrollStretch)
	c.selection = TextInputSelection{Range: TextInputRange{Start: 2, End: 2}}
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Advance(16 * time.Millisecond)
	if _, _, _, _, ok := f.handles(); ok {
		t.Error("read-only client caret showed a handle")
	}
}

// TestTouchStandaloneTextHoldDragAndHandles: standalone Text.Selectable()
// extends selection when held and dragged without lifting, shows draggable
// handles at its ends, hides them for mouse selections, and keeps the
// selection on FingerCancel.
func TestTouchStandaloneTextHoldDragAndHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const line = "alpha beta gamma delta"
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Text(line).Selectable()
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 390, 200)
	tt.Frame()
	p := textAt(t, tt, line, 1)   // "alpha"
	to := textAt(t, tt, line, 12) // "gamma"
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(to)
	tt.Advance(16 * time.Millisecond)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while hold-dragging standalone Text.Selectable()")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("magnifier remained after lift")
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("hold-dragging scrolled to %v", y)
	}
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("edit menu after hold-drag shows %q", menu)
	}
	if got := copied(tt); got != "alpha beta gamma" {
		t.Fatalf("hold-drag selected %q, want %q", got, "alpha beta gamma")
	}

	// Drag the end handle to "delta" and the start handle to "beta".
	f := tt.e.touch.(*fingers)
	endPos := textAt(t, tt, line, len("alpha beta gamma"))
	endHandle := Point{endPos.X, endPos.Y + 6}
	tt.FingerDown(endHandle)
	if f.tx.held != handleEnd {
		t.Fatalf("on standalone text end handle, finger holds %d", f.tx.held)
	}
	dragTo := textAt(t, tt, line, len(line))
	dragTo = Point{dragTo.X + 20, dragTo.Y + 12}
	tt.FingerMove(dragTo)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while dragging standalone text handle")
	}
	tt.FingerUp(dragTo)
	tt.Frame()
	if got := copied(tt); got != line {
		t.Fatalf("end handle drag selected %q, want %q", got, line)
	}

	startPos := textAt(t, tt, line, 0)
	startHandle := Point{startPos.X, startPos.Y - 6}
	tt.FingerDown(startHandle)
	if f.tx.held != handleStart {
		t.Fatalf("on standalone text start handle, finger holds %d", f.tx.held)
	}
	dragStart := textAt(t, tt, line, len("alpha "))
	dragStart.Y += 12
	tt.FingerMove(dragStart)
	tt.FingerUp(dragStart)
	tt.Frame()
	if got := copied(tt); got != "beta gamma delta" {
		t.Fatalf("start handle drag selected %q, want %q", got, "beta gamma delta")
	}

	// Dragging start past end stops one grapheme short of end.
	startPos = textAt(t, tt, line, len("alpha "))
	tt.FingerDown(Point{startPos.X, startPos.Y - 6})
	if f.tx.held != handleStart {
		t.Fatalf("re-grabbing start handle: finger holds %d", f.tx.held)
	}
	tt.FingerMove(Point{dragTo.X + 30, dragTo.Y})
	tt.FingerUp(Point{dragTo.X + 30, dragTo.Y})
	if got := copied(tt); got != "a" {
		t.Errorf("start dragged past end selected %q, want %q", got, "a")
	}

	// Mouse selection has no touch handles.
	selectBetween(t, tt, line, 0, line, 5)
	if got := copied(tt); got != "alpha" {
		t.Fatalf("mouse selected %q", got)
	}
	endPos = textAt(t, tt, line, 5)
	if h := f.handleAt(endPos.X, endPos.Y+6); h != handleNone {
		t.Errorf("mouse selection exposed handle %d", h)
	}

	// FingerCancel during hold-drag preserves the selection and hides the magnifier.
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(to)
	tt.FingerCancel()
	if _, ok := tt.Magnifier(); ok {
		t.Error("magnifier remained after FingerCancel")
	}
	if got := copied(tt); got != "alpha beta gamma" {
		t.Errorf("after FingerCancel copied %q, want %q", got, "alpha beta gamma")
	}
}

// TestTouchHoldDragTextInput: long-pressing and dragging without lifting on
// a TextInput or TextArea extends the selection by word with the magnifier.
func TestTouchHoldDragTextInput(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, readOnly := range []bool{false, true} {
		v := NewSignal("alpha beta gamma delta")
		tt := NewTester(func() {
			TextArea(v).ReadOnly(readOnly).Label("Area").Style(style.Width(300), style.Height(100))
		}, 340, 140)
		tt.Frame()
		r := box(t, tt, "Area")
		from := Point{r.X + 16, r.Y + 14} // "alpha"
		to := Point{r.X + 120, r.Y + 14}  // "gamma"
		tt.FingerDown(from)
		tt.Advance(600 * time.Millisecond)
		tt.FingerMove(to)
		if _, ok := tt.Magnifier(); !ok {
			t.Errorf("readOnly=%v: no magnifier while hold-dragging TextArea", readOnly)
		}
		tt.FingerUp(to)
		tt.Frame()
		if _, ok := tt.Magnifier(); ok {
			t.Errorf("readOnly=%v: magnifier stayed after lift", readOnly)
		}
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("readOnly=%v: edit menu shows %q", readOnly, menu)
		}
		got := copied(tt)
		if got == "alpha" || !strings.HasPrefix(got, "alpha ") {
			t.Errorf("readOnly=%v: hold-drag copied %q, want extended word selection", readOnly, got)
		}
		tt.Close()
	}
}

// TestTouchStandaloneTextClippedEnd: when one end of a standalone
// Text.Selectable() selection is scrolled or clipped out of view, only the
// visible end's handle shows and the edit menu anchors at the visible end.
func TestTouchStandaloneTextClippedEnd(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const long = "alpha beta gamma delta epsilon zeta"
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Overflow(style.Clip)).Children(func() {
			Text(long).Selectable().Style(style.NoWrap(true))
		})
	}, 300, 100)
	tt.Frame()
	p := textAt(t, tt, long, 1)
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Key(Cmd, KeyA)
	f := tt.e.touch.(*fingers)
	s, ok := f.ends()
	if !ok || !s.startShows || s.endShows || s.end.X <= 100 {
		t.Fatalf("clipped standalone text ends: ok=%v %+v", ok, s)
	}
	f.showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at != (Point{float32(s.start.X), float32(s.start.Y)}) {
		t.Errorf("edit menu shows %q at %v, want at visible start (%v, %v)", menu, at, s.start.X, s.start.Y)
	}
}

// hold holds a finger still at p, long enough to long-press.
func hold(tt *Tester, p Point) {
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
}

// TestTouchHoldExtendsSelection: a finger held on a word of a Selectable
// container, moved on without lifting, extends the selection from that
// word, as iOS's text does, rather than panning what holds it; moved back
// before the word, it keeps the word. It lifts with the edit menu.
func TestTouchHoldExtendsSelection(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const first, second = "Alpha beta", "Gamma delta"
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				Text(first)
				Text(second)
				Box().Style(style.Height(600), style.NoShrink(true))
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, first, 7))
	to := textAt(t, tt, second, 2)
	tt.FingerMove(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the finger selects")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("lifted: the edit menu shows %q", menu)
	}
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	// By words, as from a double click.
	if got := copied(tt); got != "beta\nGamma" {
		t.Errorf("held on beta and moved: copied %q", got)
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("the finger scrolled to %v", y)
	}
	// A tap first, away from the handles, which take a finger near them.
	p := textAt(t, tt, first, 0)
	tt.FingerDown(p)
	tt.FingerUp(p)
	hold(tt, textAt(t, tt, second, 8))
	to = textAt(t, tt, first, 1)
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "Alpha beta\nGamma delta" {
		t.Errorf("held on delta and moved back: copied %q", got)
	}
}

// TestTouchHoldSelectsNearEdge: a finger extending a Selectable
// container's selection near the bottom of its ScrollView scrolls it, as
// the mouse does, the selection following the lines coming in.
func TestTouchHoldSelectsNearEdge(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d here", i))
				}
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, "Line 01 here", 1))
	tt.FingerMove(Point{60, 195})
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); y <= 0 {
		t.Fatalf("held near the bottom edge: scrolled to %v", y)
	}
	tt.FingerUp(Point{60, 195})
	if got := copied(tt); !strings.HasPrefix(got, "Line 01 here\nLine 02") || strings.Count(got, "\n") < 8 {
		t.Errorf("selected while scrolling: %q", got)
	}
}

// TestTouchHoldSelectingCanceled: the system taking the finger away
// leaves the selection as it was, and the finger's moves select no more.
func TestTouchHoldSelectingCanceled(t *testing.T) {
	const first, second = "Alpha beta", "Gamma delta"
	var col Element
	tt := NewTester(func() {
		col = Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text(first)
			Text(second)
		})
	}, 300, 150)
	tt.Frame()
	hold(tt, textAt(t, tt, first, 7))
	tt.FingerMove(textAt(t, tt, second, 2))
	tt.FingerCancel()
	if col.Selecting() {
		t.Error("still selecting after the cancel")
	}
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays after the cancel")
	}
	if got := copied(tt); got != "beta\nGamma" {
		t.Errorf("canceled: copied %q", got)
	}
}

// pairTester is a Selectable column of two paragraphs, 300 by 150.
func pairTester() *Tester {
	return NewTester(func() {
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text("Alpha beta")
			Text("Gamma delta")
		})
	}, 300, 150)
}

// holdWord long-presses rune at of text s, and lifts the finger.
func holdWord(t *testing.T, tt *Tester, s string, at int) {
	t.Helper()
	p := textAt(t, tt, s, at)
	hold(tt, p)
	tt.FingerUp(p)
}

// scopeEnds returns the ends of the selection a finger edits.
func scopeEnds(t *testing.T, tt *Tester) selEnds {
	t.Helper()
	s, ok := tt.e.touch.(*fingers).ends()
	if !ok {
		t.Fatal("no handles show")
	}
	return s
}

// TestTouchHandleSelecting: Selecting is true while a finger holds a
// handle of the selection, of a Selectable container and of a Selectable
// text alone, until the finger lifts or the system takes it away, and an
// effect follows it.
func TestTouchHandleSelecting(t *testing.T) {
	for _, c := range []struct {
		name string
		view func() Element
	}{
		{"container", func() Element {
			return Column().Selectable().Style(style.Padding(12)).Children(func() { Text("Alpha beta gamma") })
		}},
		{"text alone", func() Element { return Text("Alpha beta gamma").Selectable().Style(style.Padding(12)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			withOverscroll(t, overscrollBounce)
			var el Element
			var seen []bool
			tt := NewTester(func() {
				el = c.view()
				Effect(func() { seen = append(seen, el.Selecting()) })
			}, 300, 150)
			tt.Frame()
			holdWord(t, tt, "Alpha beta gamma", 7)
			for _, cancel := range []bool{false, true} {
				s := scopeEnds(t, tt)
				seen = nil
				tt.FingerDown(Point{float32(s.end.X), float32(s.end.Y + s.end.H)})
				if !el.Selecting() {
					t.Errorf("cancel %v: not selecting as the finger takes the handle", cancel)
				}
				to := textAt(t, tt, "Alpha beta gamma", 14)
				to.Y += 12
				tt.FingerMove(to)
				if !el.Selecting() {
					t.Errorf("cancel %v: not selecting as the handle moves", cancel)
				}
				if cancel {
					tt.FingerCancel()
				} else {
					tt.FingerUp(to)
				}
				if el.Selecting() {
					t.Errorf("cancel %v: still selecting after the finger went", cancel)
				}
				if len(seen) == 0 || !seen[0] || seen[len(seen)-1] {
					t.Errorf("cancel %v: the effect saw %v", cancel, seen)
				}
			}
		})
	}
}

// TestTouchHandleSelectingDropped: Selecting is false once the text whose
// handle a finger holds goes, before the finger lifts.
func TestTouchHandleSelectingDropped(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	shown := NewSignal(true)
	var doc Element
	tt := NewTester(func() {
		doc = Column().Selectable().Style(style.Padding(12)).Children(func() {
			Show(shown, func() { Text("Alpha beta") })
			Text("Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	s := scopeEnds(t, tt)
	from := Point{float32(s.end.X), float32(s.end.Y + s.end.H)}
	tt.FingerDown(from)
	if !doc.Selecting() {
		t.Fatal("not selecting as the finger takes the handle")
	}
	shown.Set(false)
	tt.Frame()
	if doc.Selecting() || len(doc.SelectedTexts()) != 0 {
		t.Errorf("the text went: selecting %v, selected %+v", doc.Selecting(), doc.SelectedTexts())
	}
	tt.FingerUp(from)
	if doc.Selecting() {
		t.Error("selecting after the finger lifted")
	}
}

// TestTouchScopeHandles: a Selectable container's selection that a finger
// chose has handles at its ends, which drag them across its paragraphs;
// a tap leaves a caret, without them.
func TestTouchScopeHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	s := scopeEnds(t, tt)
	if !s.startShows || !s.endShows || s.caret {
		t.Fatalf("held on beta: %+v", s)
	}
	f := tt.e.touch.(*fingers)
	from := Point{float32(s.end.X), float32(s.end.Y + s.end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := textAt(t, tt, "Gamma delta", 11)
	to = Point{to.X + 20, to.Y + 12}
	tt.FingerMove(to)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("the handle let go: the edit menu shows %q", menu)
	}
	if got := copied(tt); got != "beta\nGamma delta" {
		t.Fatalf("the end dragged: copied %q", got)
	}
	s = scopeEnds(t, tt)
	from = Point{float32(s.start.X), float32(s.start.Y)}
	tt.FingerDown(from)
	if f.tx.held != handleStart {
		t.Fatalf("on the start's handle, the finger holds %d", f.tx.held)
	}
	to = textAt(t, tt, "Alpha beta", 0)
	to = Point{to.X - 10, to.Y + 12}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "Alpha beta\nGamma delta" {
		t.Fatalf("the start dragged: copied %q", got)
	}
	p := textAt(t, tt, "Gamma delta", 3)
	tt.FingerDown(p)
	tt.FingerUp(p)
	if _, ok := f.ends(); ok {
		t.Error("handles after a tap")
	}
}

// TestTouchScopeHandleStopsShort: a container's handle dragged past the
// other end stops a grapheme short of it, as an input's does.
func TestTouchScopeHandleStopsShort(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Gamma delta", 8)
	f := tt.e.touch.(*fingers)
	s := scopeEnds(t, tt)
	tt.FingerDown(Point{float32(s.end.X), float32(s.end.Y + s.end.H)})
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := textAt(t, tt, "Alpha beta", 2)
	to.Y += 12
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "d" {
		t.Errorf("the end dragged before the start: copied %q", got)
	}
	holdWord(t, tt, "Gamma delta", 1)
	s = scopeEnds(t, tt)
	tt.FingerDown(Point{float32(s.start.X), float32(s.start.Y)})
	if f.tx.held != handleStart {
		t.Fatalf("on the start's handle, the finger holds %d", f.tx.held)
	}
	to = textAt(t, tt, "Gamma delta", 11)
	to = Point{to.X + 20, to.Y + 12}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "a" {
		t.Errorf("the start dragged past the end: copied %q", got)
	}
}

// TestTouchScopeMouseNoHandles: a selection the mouse makes in a
// Selectable container has no handles, though a finger's had.
func TestTouchScopeMouseNoHandles(t *testing.T) {
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	scopeEnds(t, tt)
	selectBetween(t, tt, "Alpha beta", 0, "Gamma delta", 5)
	if got := copied(tt); got != "Alpha beta\nGamma" {
		t.Fatalf("the mouse selected %q", got)
	}
	if _, ok := tt.e.touch.(*fingers).ends(); ok {
		t.Error("the mouse's selection has handles")
	}
}

// TestTouchScopeShownEnd: an end of a container's selection scrolled or
// clipped out of what holds it has no handle, and the edit menu shows
// over the end that does, in the window.
func TestTouchScopeShownEnd(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d here", i))
				}
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, "Line 01 here", 1))
	to := textAt(t, tt, "Line 05 here", 4)
	tt.FingerMove(to)
	tt.FingerUp(to)
	sv.ScrollTo(0, 80)
	tt.Frame()
	s := scopeEnds(t, tt)
	if s.startShows || !s.endShows || s.start.Y >= 0 {
		t.Fatalf("scrolled: %+v", s)
	}
	tt.e.touch.(*fingers).showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at != (Point{float32(s.end.X), float32(s.end.Y)}) {
		t.Errorf("the menu shows %q at %v, not over the end at %v,%v", menu, at, s.end.X, s.end.Y)
	}
	// A text area's selection from above the window shows the menu at its
	// top.
	v := NewSignal(strings.Repeat("A line of a text area\n", 40))
	tt = NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			TextArea(v).Label("Area").Style(style.Width(style.Fill), style.Height(1200), style.NoShrink(true))
		})
	}, 300, 200)
	tt.Frame()
	at := Point{40, 60}
	hold(tt, at)
	tt.FingerUp(at)
	tt.Command("selectAll")
	sv.ScrollTo(0, 100)
	tt.Frame()
	tt.e.touch.(*fingers).showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at.Y != 0 {
		t.Errorf("the menu over a selection from above shows %q at %v", menu, at)
	}
	// Sideways, in a box narrower than its line.
	const long = "Alpha beta gamma delta epsilon zeta"
	tt = NewTester(func() {
		Box().Style(style.Width(120), style.Overflow(style.Clip)).Children(func() {
			Column().Selectable().Style(style.Padding(12)).Children(func() {
				Text(long).Style(style.NoWrap(true))
			})
		})
	}, 300, 150)
	tt.Frame()
	holdWord(t, tt, long, 1)
	tt.Key(Cmd, KeyA)
	s = scopeEnds(t, tt)
	if !s.startShows || s.endShows || s.end.X <= 120 {
		t.Errorf("clipped at its end: %+v", s)
	}
}

// TestTouchReadOnlyHandles: a word held in a read-only text area has
// handles, as in an editable one, which drag its ends; the text does not
// change, and input methods still see none of it.
func TestTouchReadOnlyHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const text = "hello big world\nsecond line here"
	v := NewSignal(text)
	tt := NewTester(func() {
		TextArea(v).ReadOnly(true).Label("Area").Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 120)
	tt.Frame()
	r := box(t, tt, "Area")
	at := Point{r.X + 20, r.Y + 14}
	hold(tt, at)
	tt.FingerUp(at)
	f := tt.e.touch.(*fingers)
	_, _, end, sel, ok := f.handles()
	if !ok || sel.Start != 0 || sel.End != 5 {
		t.Fatalf("held on hello: handles %v, selected %v", ok, sel)
	}
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := Point{from.X + 250, from.Y + 40}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != text {
		t.Errorf("the end dragged to the end: copied %q", got)
	}
	if v.Peek() != text {
		t.Errorf("the read-only text changed to %q", v.Peek())
	}
	if active, _ := tt.TextInputActive(); active {
		t.Error("a read-only text area is open to input methods")
	}
}

// TestTouchReadOnlyCaretNoHandle: a tap on a read-only text area leaves
// a caret without the handle an editable one's has on Android.
func TestTouchReadOnlyCaretNoHandle(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, readOnly := range []bool{false, true} {
		v := NewSignal("hello big world")
		tt := NewTester(func() {
			TextArea(v).ReadOnly(readOnly).Label("Area").Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 300, 120)
		tt.Frame()
		r := box(t, tt, "Area")
		at := Point{r.X + 30, r.Y + 14}
		tt.FingerDown(at)
		tt.FingerUp(at)
		if s, ok := tt.e.touch.(*fingers).ends(); ok == readOnly || ok && !s.caret {
			t.Errorf("read-only %v: a tap leaves %+v, handles %v", readOnly, s, ok)
		}
		tt.Close()
	}
}

// TestTouchTextTapShowsKeyboard: tapping an already-focused editable text
// input, text area, password field or TextInputClient increments
// TextInputState.ShowKeyboard so mobile hosts re-open a dismissed soft
// keyboard; first focus, mouse clicks and read-only inputs do not, and
// TimeInput's own ShowKeyboard counter is preserved.
func TestTouchTextTapShowsKeyboard(t *testing.T) {
	tap := func(t *testing.T, tt *Tester, p Point) {
		t.Helper()
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}

	t.Run("TextInput", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			kind overscroll
		}{
			{"iOS", overscrollBounce},
			{"Android", overscrollStretch},
		} {
			t.Run(tc.name, func(t *testing.T) {
				withOverscroll(t, tc.kind)
				tt, _ := textTester(t)
				defer tt.Close()
				r := box(t, tt, "Note")
				// Near the right edge of the 300px field, well away from the
				// caret handle at the end of "hello world".
				p := Point{r.X + r.W - 10, r.Y + r.H/2}
				tap(t, tt, p)
				if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 0 {
					t.Fatalf("first tap focusing input: Active=%v ShowKeyboard=%d, want true and 0", in.Active, in.ShowKeyboard)
				}
				tap(t, tt, p)
				if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
					t.Fatalf("second tap on focused input: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
				}
				tap(t, tt, p)
				if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 2 {
					t.Fatalf("third tap on focused input: Active=%v ShowKeyboard=%d, want true and 2", in.Active, in.ShowKeyboard)
				}
				// A mouse click on the already-focused input does not request the on-screen keyboard.
				tt.Click("Note")
				if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 2 {
					t.Fatalf("mouse click on focused input: Active=%v ShowKeyboard=%d, want true and 2", in.Active, in.ShowKeyboard)
				}
			})
		}
	})

	t.Run("TextArea", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		v := NewSignal("hello world\nsecond line")
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				TextArea(v).Label("Area").Style(style.Width(300), style.Height(100))
			})
		}, 400, 200)
		defer tt.Close()
		r := box(t, tt, "Area")
		p := Point{r.X + r.W - 10, r.Y + 14}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 0 {
			t.Fatalf("first tap on TextArea: Active=%v ShowKeyboard=%d, want true and 0", in.Active, in.ShowKeyboard)
		}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("second tap on TextArea: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}
	})

	t.Run("Password", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		v := NewSignal("secret")
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				TextInput(v).Password(true).Label("Secret").Style(style.Width(300))
			})
		}, 400, 200)
		defer tt.Close()
		r := box(t, tt, "Secret")
		p := Point{r.X + r.W - 10, r.Y + r.H/2}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || !in.Traits.Secure || in.ShowKeyboard != 0 {
			t.Fatalf("first tap on password input: Active=%v Secure=%v ShowKeyboard=%d", in.Active, in.Traits.Secure, in.ShowKeyboard)
		}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("second tap on password input: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}
	})

	t.Run("TextInputClient", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		c := &readOnlyTouchClient{
			text:     "alpha beta",
			readOnly: false,
		}
		tt := NewTester(func() {
			Box().Style(style.Width(250), style.Height(80)).Label("ed").TextInputClient(c)
		}, 300, 120)
		defer tt.Close()
		r := box(t, tt, "ed")
		p := Point{r.X + 180, r.Y + 40}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 0 {
			t.Fatalf("first tap on TextInputClient: Active=%v ShowKeyboard=%d, want true and 0", in.Active, in.ShowKeyboard)
		}
		tap(t, tt, p)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("second tap on TextInputClient: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}
	})

	t.Run("ReadOnly", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		editVal := NewSignal("hello")
		roVal := NewSignal("locked")
		roAreaVal := NewSignal("locked area")
		roClient := &readOnlyTouchClient{
			text:     "locked client",
			readOnly: true,
		}
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(8), style.Align(style.Start)).Children(func() {
				TextInput(editVal).Label("Edit").Style(style.Width(240))
				TextInput(roVal).ReadOnly(true).Label("ROInput").Style(style.Width(240))
				TextArea(roAreaVal).ReadOnly(true).Label("ROArea").Style(style.Width(240), style.Height(50))
				Box().Style(style.Width(240), style.Height(30)).Label("ROClient").TextInputClient(roClient)
			})
		}, 300, 260)
		defer tt.Close()

		// First bump the window's keyboardShows via the editable input so we
		// also verify inactive/read-only states never inherit a non-zero count.
		editBox := box(t, tt, "Edit")
		editP := Point{editBox.X + editBox.W - 10, editBox.Y + editBox.H/2}
		tap(t, tt, editP)
		tap(t, tt, editP)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("editable input before read-only check: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}

		for _, label := range []string{"ROInput", "ROArea", "ROClient"} {
			rb := box(t, tt, label)
			rp := Point{rb.X + rb.W - 10, rb.Y + rb.H/2}
			tap(t, tt, rp)
			tap(t, tt, rp)
			if in := tt.TextInputState(); in.Active || in.ShowKeyboard != 0 {
				t.Errorf("%s after retap: Active=%v ShowKeyboard=%d, want false and 0", label, in.Active, in.ShowKeyboard)
			}
		}

		// Returning focus to the editable input keeps the prior count (not bumped
		// by tapping read-only inputs or by initial focus), and another tap bumps it.
		tap(t, tt, editP)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("refocusing editable input: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}
		tap(t, tt, editP)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 2 {
			t.Fatalf("retapping editable input: Active=%v ShowKeyboard=%d, want true and 2", in.Active, in.ShowKeyboard)
		}
	})

	t.Run("TimeInput", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		note := NewSignal("hello")
		alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
		tt := NewTester(func() {
			Column().Style(style.Padding(12), style.Gap(12), style.Align(style.Start)).Children(func() {
				TextInput(note).Label("Note").Style(style.Width(240))
				TimeInput(alarm).Label("Alarm")
			})
		}, 320, 160)
		defer tt.Close()
		tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})

		noteBox := box(t, tt, "Note")
		noteP := Point{noteBox.X + noteBox.W - 10, noteBox.Y + noteBox.H/2}
		tap(t, tt, noteP)
		tap(t, tt, noteP)
		if in := tt.TextInputState(); !in.Active || in.ShowKeyboard != 1 {
			t.Fatalf("Note retap: Active=%v ShowKeyboard=%d, want true and 1", in.Active, in.ShowKeyboard)
		}

		hr, ok := tt.Find("7")
		if !ok {
			t.Fatalf("no %q among %q", "7", shownTexts(tt))
		}
		tap(t, tt, hr.Center())
		first := tt.TextInputState()
		if !first.Active || first.Traits.Keyboard != KeyboardNumber || first.ShowKeyboard == 0 {
			t.Fatalf("first tap on TimeInput hours: %+v", first)
		}
		tap(t, tt, hr.Center())
		second := tt.TextInputState()
		if !second.Active || second.ShowKeyboard <= first.ShowKeyboard {
			t.Fatalf("second tap on TimeInput hours: ShowKeyboard=%d, want > %d", second.ShowKeyboard, first.ShowKeyboard)
		}
	})
}

func TestTouchKeepFocusDoesNotShowKeyboard(t *testing.T) {
	for _, name := range []string{"TextInput", "Password", "TextInputClient"} {
		t.Run(name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			val := NewSignal("draft")
			client := &readOnlyTouchClient{text: "draft"}
			var focused bool
			var clicks int
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ScrollView().KeyboardDismiss().Style(style.Width(style.Fill), style.Height(180)).Children(func() {
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(style.Fill), style.Height(60))
					})
					field := style.Of(style.Width(style.Fill), style.Height(40))
					onFocus := func(f bool) { focused = f }
					if name == "TextInputClient" {
						Box().TextInputClient(client).OnFocus(onFocus).Style(field).Children(func() {
							Box().Style(style.Width(style.Fill), style.Height(style.Fill))
						})
					} else {
						TextInput(val).Password(name == "Password").OnFocus(onFocus).Style(field)
					}
				})
			}, 320, 240)
			defer tt.Close()

			tap := func(p Point) {
				tt.FingerDown(p)
				tt.FingerUp(p)
				tt.Advance(16 * time.Millisecond)
			}
			field := Point{300, 200} // Away from the caret handle after "draft".
			tap(field)
			before := tt.TextInputState()
			if !focused || !before.Active || before.ShowKeyboard != 0 {
				t.Fatalf("first tap: focused=%v active=%v shows=%d", focused, before.Active, before.ShowKeyboard)
			}
			tap(Point{160, 30})
			if in := tt.TextInputState(); clicks != 1 || !focused || !in.Active || in.ShowKeyboard != before.ShowKeyboard {
				t.Fatalf("Pin: clicks=%d focused=%v active=%v shows=%d, want 1 true true %d", clicks, focused, in.Active, in.ShowKeyboard, before.ShowKeyboard)
			}
			tap(field)
			if in := tt.TextInputState(); !focused || !in.Active || in.ShowKeyboard != before.ShowKeyboard+1 {
				t.Fatalf("field retap: focused=%v active=%v shows=%d, want true true %d", focused, in.Active, in.ShowKeyboard, before.ShowKeyboard+1)
			}
		})
	}
}

func TestTouchEmbeddedKeepFocusDoesNotShowKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	client := &readOnlyTouchClient{text: "draft"}
	clicks := 0
	tt := NewTester(func() {
		Box().Label("Composer").TextInputClient(client).Style(style.Width(320), style.Height(160)).Children(func() {
			Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(80), style.Height(40))
		})
	}, 360, 200)
	defer tt.Close()

	field := box(t, tt, "Composer").Center()
	tt.FingerDown(field)
	tt.FingerUp(field)
	if in := tt.TextInputState(); !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
		t.Fatalf("first tap: focused=%v active=%v shows=%d", tt.Focused("Composer"), in.Active, in.ShowKeyboard)
	}
	pin := box(t, tt, "Pin").Center()
	tt.FingerDown(pin)
	tt.FingerUp(pin)
	if in := tt.TextInputState(); clicks != 1 || !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
		t.Fatalf("Pin: clicks=%d focused=%v active=%v shows=%d, want 1 true true 0", clicks, tt.Focused("Composer"), in.Active, in.ShowKeyboard)
	}
}

func TestTouchDecorationAllowsKeyboardRequest(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	val := NewSignal("hello world")
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(50)).Children(func() {
			TextInput(val).Label("Note").Style(style.Width(300), style.Height(50))
			Box().Label("Decoration").Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Width(150), style.Height(50))
		})
	}, 350, 140)
	defer tt.Close()

	r := box(t, tt, "Note")
	start := Point{r.X + 11, r.Y + r.H/2}
	tt.FingerDown(start)
	tt.FingerUp(start)
	before := tt.TextInputState()
	if !tt.Focused("Note") || !before.Active || before.ShowKeyboard != 0 {
		t.Fatalf("first tap: focused=%v active=%v shows=%d", tt.Focused("Note"), before.Active, before.ShowKeyboard)
	}
	covered := box(t, tt, "Decoration").Center()
	tt.FingerDown(covered)
	tt.FingerUp(covered)
	after := tt.TextInputState()
	if !tt.Focused("Note") || !after.Active || after.Start == before.Start || after.ShowKeyboard != before.ShowKeyboard+1 {
		t.Fatalf("through decoration: focused=%v active=%v caret=%d -> %d shows=%d -> %d", tt.Focused("Note"), after.Active, before.Start, after.Start, before.ShowKeyboard, after.ShowKeyboard)
	}
}

// TestTouchQueuedTapsKeyboardShows: mobile hosts may deliver multiple touch
// sequences in one batch before a frame or timer runs. Each completed tap
// must evaluate its own keyboard request independently, matching separate
// frames across direct taps, ScrollView fast taps, password fields,
// embedded KeepFocus buttons, and non-interactive decorations.
func TestTouchQueuedTapsKeyboardShows(t *testing.T) {
	tapRaw := func(tt *Tester, p Point, at float64) {
		x, y := float64(p.X), float64(p.Y)
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Touch: true, Pointer: platform.PointerTouch, Time: at * 1000})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1, Touch: true, Pointer: platform.PointerTouch, TouchTime: at, Time: at * 1000})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: x, Y: y, Clicks: 1, Touch: true, Pointer: platform.PointerTouch, TouchTime: at + 0.04, Time: (at + 0.04) * 1000})
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	}

	t.Run("TextInput", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		for _, tc := range []struct {
			name                   string
			buttonFirst, sameBatch bool
		}{
			{"field-then-pin/separate", false, false},
			{"pin-then-field/separate", true, false},
			{"field-then-pin/queued", false, true},
			{"pin-then-field/queued", true, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				clicks := 0
				value := NewSignal("draft")
				tt := NewTester(func() {
					Column().Style(style.Width(320), style.Gap(18)).Children(func() {
						TextInput(value).Label("Composer").Style(style.Width(300), style.Height(50))
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
					})
				}, 340, 200)
				defer tt.Close()

				r := box(t, tt, "Composer")
				start := Point{r.X + 10, r.Y + r.H/2}
				tt.FingerDown(start)
				tt.FingerUp(start)
				if in := tt.TextInputState(); !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
					t.Fatalf("initial focus: focused=%v active=%v shows=%d", tt.Focused("Composer"), in.Active, in.ShowKeyboard)
				}
				a, b := Point{r.X + 240, r.Y + r.H/2}, box(t, tt, "Pin").Center()
				if tc.buttonFirst {
					a, b = b, a
				}
				tapRaw(tt, a, 10)
				if !tc.sameBatch {
					tt.Frame()
				}
				tapRaw(tt, b, 10.1)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Composer") || !in.Active || in.Start != 5 || in.ShowKeyboard != 1 {
					t.Fatalf("got clicks=%d focused=%v active=%v caret=%d shows=%d, want 1 true true 5 1",
						clicks, tt.Focused("Composer"), in.Active, in.Start, in.ShowKeyboard)
				}
			})
		}

		for _, sameBatch := range []bool{false, true} {
			mode := "separate"
			if sameBatch {
				mode = "queued"
			}
			t.Run("initial-focus-then-retap/"+mode, func(t *testing.T) {
				value := NewSignal("draft")
				tt := NewTester(func() {
					TextInput(value).Label("Composer").Style(style.Width(300), style.Height(50))
				}, 340, 120)
				defer tt.Close()
				tt.e.enableTouch()

				r := box(t, tt, "Composer")
				tapRaw(tt, Point{r.X + 10, r.Y + r.H/2}, 10)
				if !sameBatch {
					tt.Frame()
				}
				tapRaw(tt, Point{r.X + 240, r.Y + r.H/2}, 10.1)
				tt.Frame()

				in := tt.TextInputState()
				if !tt.Focused("Composer") || !in.Active || in.Start != 5 || in.ShowKeyboard != 1 {
					t.Fatalf("got focused=%v active=%v caret=%d shows=%d, want true true 5 1",
						tt.Focused("Composer"), in.Active, in.Start, in.ShowKeyboard)
				}
			})

			t.Run("field-then-pin-then-field/"+mode, func(t *testing.T) {
				clicks := 0
				value := NewSignal("draft")
				tt := NewTester(func() {
					Column().Style(style.Width(320), style.Gap(18)).Children(func() {
						TextInput(value).Label("Composer").Style(style.Width(300), style.Height(50))
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
					})
				}, 340, 200)
				defer tt.Close()

				r := box(t, tt, "Composer")
				start := Point{r.X + 10, r.Y + r.H/2}
				tt.FingerDown(start)
				tt.FingerUp(start)

				field := Point{r.X + 240, r.Y + r.H/2}
				pin := box(t, tt, "Pin").Center()
				tapRaw(tt, field, 10)
				if !sameBatch {
					tt.Frame()
				}
				tapRaw(tt, pin, 10.1)
				if !sameBatch {
					tt.Frame()
				}
				tapRaw(tt, field, 10.2)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 2 {
					t.Fatalf("got clicks=%d focused=%v active=%v shows=%d, want 1 true true 2",
						clicks, tt.Focused("Composer"), in.Active, in.ShowKeyboard)
				}
			})
		}
	})

	t.Run("ScrollViewFastTap", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		for _, tc := range []struct {
			name        string
			buttonFirst bool
		}{
			{"field-then-pin", false},
			{"pin-then-field", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				clicks := 0
				value := NewSignal("draft")
				tt := NewTester(func() {
					ScrollView().Style(style.Width(320), style.Height(160)).Children(func() {
						Column().Style(style.Width(300), style.Gap(16)).Children(func() {
							TextInput(value).Label("Composer").Style(style.Width(300), style.Height(44))
							Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(44))
							Box().Style(style.Height(400), style.NoShrink(true))
						})
					})
				}, 340, 200)
				defer tt.Close()

				r := box(t, tt, "Composer")
				start := Point{r.X + 10, r.Y + r.H/2}
				tt.FingerDown(start)
				tt.FingerUp(start)
				if in := tt.TextInputState(); !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
					t.Fatalf("initial focus: focused=%v active=%v shows=%d", tt.Focused("Composer"), in.Active, in.ShowKeyboard)
				}
				a, b := Point{r.X + 240, r.Y + r.H/2}, box(t, tt, "Pin").Center()
				if tc.buttonFirst {
					a, b = b, a
				}
				tapRaw(tt, a, 10)
				tapRaw(tt, b, 10.05)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Composer") || !in.Active || in.Start != 5 || in.ShowKeyboard != 1 {
					t.Fatalf("got clicks=%d focused=%v active=%v caret=%d shows=%d, want 1 true true 5 1",
						clicks, tt.Focused("Composer"), in.Active, in.Start, in.ShowKeyboard)
				}
			})
		}
	})

	t.Run("Password", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		for _, tc := range []struct {
			name        string
			buttonFirst bool
		}{
			{"field-then-pin", false},
			{"pin-then-field", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				clicks := 0
				value := NewSignal("secret")
				tt := NewTester(func() {
					Column().Style(style.Width(320), style.Gap(18)).Children(func() {
						TextInput(value).Password(true).Label("Secret").Style(style.Width(300), style.Height(50))
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
					})
				}, 340, 200)
				defer tt.Close()

				r := box(t, tt, "Secret")
				start := Point{r.X + 10, r.Y + r.H/2}
				tt.FingerDown(start)
				tt.FingerUp(start)
				a, b := Point{r.X + 240, r.Y + r.H/2}, box(t, tt, "Pin").Center()
				if tc.buttonFirst {
					a, b = b, a
				}
				tapRaw(tt, a, 10)
				tapRaw(tt, b, 10.1)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Secret") || !in.Active || in.ShowKeyboard != 1 {
					t.Fatalf("got clicks=%d focused=%v active=%v shows=%d, want 1 true true 1",
						clicks, tt.Focused("Secret"), in.Active, in.ShowKeyboard)
				}
			})
		}
	})

	t.Run("EmbeddedKeepFocus", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		for _, tc := range []struct {
			name        string
			buttonFirst bool
		}{
			{"field-then-pin", false},
			{"pin-then-field", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				clicks := 0
				client := &readOnlyTouchClient{text: "draft"}
				tt := NewTester(func() {
					Box().Label("Composer").TextInputClient(client).Style(style.Width(320), style.Height(160)).Children(func() {
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(80), style.Height(40))
					})
				}, 360, 200)
				defer tt.Close()

				r := box(t, tt, "Composer")
				field := Point{r.X + 240, r.Y + 110}
				tt.FingerDown(field)
				tt.FingerUp(field)
				a, b := field, box(t, tt, "Pin").Center()
				if tc.buttonFirst {
					a, b = b, a
				}
				tapRaw(tt, a, 10)
				tapRaw(tt, b, 10.1)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 1 {
					t.Fatalf("got clicks=%d focused=%v active=%v shows=%d, want 1 true true 1",
						clicks, tt.Focused("Composer"), in.Active, in.ShowKeyboard)
				}
			})
		}
	})

	t.Run("Decoration", func(t *testing.T) {
		withOverscroll(t, overscrollStretch)
		for _, tc := range []struct {
			name        string
			buttonFirst bool
		}{
			{"decoration-then-pin", false},
			{"pin-then-decoration", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				clicks := 0
				val := NewSignal("hello world")
				tt := NewTester(func() {
					Column().Style(style.Width(320), style.Gap(18)).Children(func() {
						Box().Style(style.Width(300), style.Height(50)).Children(func() {
							TextInput(val).Label("Note").Style(style.Width(300), style.Height(50))
							Box().Label("Decoration").Style(style.Position(style.Absolute), style.Right(0), style.Top(0), style.Width(150), style.Height(50))
						})
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
					})
				}, 350, 200)
				defer tt.Close()

				r := box(t, tt, "Note")
				start := Point{r.X + 11, r.Y + r.H/2}
				tt.FingerDown(start)
				tt.FingerUp(start)
				a, b := box(t, tt, "Decoration").Center(), box(t, tt, "Pin").Center()
				if tc.buttonFirst {
					a, b = b, a
				}
				tapRaw(tt, a, 10)
				tapRaw(tt, b, 10.1)
				tt.Frame()

				in := tt.TextInputState()
				if clicks != 1 || !tt.Focused("Note") || !in.Active || in.Start == 0 || in.ShowKeyboard != 1 {
					t.Fatalf("got clicks=%d focused=%v active=%v caret=%d shows=%d, want 1 true true >0 1",
						clicks, tt.Focused("Note"), in.Active, in.Start, in.ShowKeyboard)
				}
			})
		}
	})
}

// TestTouchQueuedCancelDoesNotShowKeyboard: tapping a KeepFocus button
// followed by a canceled press on the focused editor must not request the
// keyboard, even when both arrive before a frame or timer runs.
func TestTouchQueuedCancelDoesNotShowKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, tc := range []struct {
		name     string
		queued   bool
		password bool
		inScroll bool
	}{
		{"separate", false, false, false},
		{"queued", true, false, false},
		{"queued-password", true, true, false},
		{"queued-scrollview", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := NewSignal("draft")
			clicks := 0
			tt := NewTester(func() {
				body := func() {
					Column().Style(style.Width(300), style.Gap(18)).Children(func() {
						TextInput(text).Password(tc.password).Label("Composer").Style(style.Width(300), style.Height(50))
						Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
						if tc.inScroll {
							Box().Style(style.Height(400), style.NoShrink(true))
						}
					})
				}
				if tc.inScroll {
					ScrollView().Style(style.Width(320), style.Height(160)).Children(body)
				} else {
					body()
				}
			}, 340, 200)
			defer tt.Close()

			r := box(t, tt, "Composer")
			p := Point{r.X + 10, r.Y + r.H/2}
			tt.FingerDown(p)
			tt.FingerUp(p)
			if in := tt.TextInputState(); !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
				t.Fatalf("initial focus: focused=%v active=%v shows=%d", tt.Focused("Composer"), in.Active, in.ShowKeyboard)
			}

			btn := box(t, tt, "Pin").Center()
			tt.FingerDown(btn)
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(btn.X), Y: float64(btn.Y), Clicks: 1, Touch: true, Pointer: platform.PointerTouch})
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
			if !tc.queued {
				tt.Frame()
			}
			tt.FingerDown(Point{r.X + 240, r.Y + r.H/2})
			tt.FingerCancel()

			in := tt.TextInputState()
			if clicks != 1 || !tt.Focused("Composer") || !in.Active || in.ShowKeyboard != 0 {
				t.Fatalf("got clicks=%d focused=%v active=%v shows=%d, want 1 true true 0",
					clicks, tt.Focused("Composer"), in.Active, in.ShowKeyboard)
			}
		})
	}
}
