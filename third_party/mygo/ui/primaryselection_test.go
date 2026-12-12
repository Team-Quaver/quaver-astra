package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

type primaryTestHost struct {
	*testHost
	offers  []string
	current string
}

func (h *primaryTestHost) primarySelection() primarySelectionSurface { return h }

func (h *primaryTestHost) SetPrimarySelection(text string) {
	h.offers = append(h.offers, text)
	h.current = text
}

func (h *primaryTestHost) ReadPrimarySelection() string {
	return h.current
}

func middleClickAt(tt *Tester, p Point) {
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y)})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Button: 2, Clicks: 1})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Button: 2})
	tt.Frame()
}

func TestPrimarySelectionTextInput(t *testing.T) {
	var password = NewSignal(false)
	tt := NewTester(func() {
		TextInput(NewSignal("a世🙂")).Password(password).Label("field").AutoFocus()
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.SetClipboard("clipboard")
	tt.Key(Cmd, KeyA)
	tt.Frame()
	tt.Frame()
	if !slices.Equal(h.offers, []string{"a世🙂"}) {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	if got := tt.Clipboard(); got != "clipboard" {
		t.Fatalf("selection changed CLIPBOARD to %q", got)
	}
	password.Set(true)
	tt.Frame()
	tt.Key(Cmd, KeyA)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"a世🙂", ""}) {
		t.Fatalf("PRIMARY offers after masking the input = %q", h.offers)
	}
}

func TestPrimarySelectionSelectableText(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(20), style.Gap(12)).Children(func() {
			Text("First")
			Text("Second")
		})
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.SetClipboard("clipboard")
	selectBetween(t, tt, "First", 2, "Second", 3)
	if n := len(h.offers); n == 0 || h.offers[n-1] != "rst\nSec" {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	if got := tt.Clipboard(); got != "clipboard" {
		t.Fatalf("selection changed CLIPBOARD to %q", got)
	}
}

// countingPrimaryClient is a terminal-like TextClient whose selection
// only it knows, and whose caret moves as it scrolls.
type countingPrimaryClient struct {
	fakeTextClient
	selected string
	caretY   float32
	reads    int
}

func (c *countingPrimaryClient) TextInputState() TextInputState {
	return TextInputState{Caret: Rect{Y: c.caretY, W: 1, H: 10}}
}

func (c *countingPrimaryClient) PrimarySelectionText() string {
	c.reads++
	return c.selected
}

func TestPrimarySelectionReadOnlyAfterChange(t *testing.T) {
	c := &countingPrimaryClient{selected: "first"}
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).TextClient(c).AutoFocus()
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.Key(0, KeyRight)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"first"}) {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	// Frames that scroll the caret but select nothing read no text: a
	// large selection is not copied out each frame.
	reads := c.reads
	for i := range 10 {
		c.caretY = float32(i)
		tt.e.wake()
		tt.Frame()
	}
	if c.reads != reads {
		t.Fatalf("frames without an event read the selection %d times", c.reads-reads)
	}
	// A key may select: the next frame reads and offers it.
	c.selected = "second"
	tt.Key(Shift, KeyRight)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"first", "second"}) {
		t.Fatalf("PRIMARY offers after a key = %q", h.offers)
	}
}

func TestPrimarySelectionMiddleClickPasteTextInput(t *testing.T) {
	val := NewSignal("ab")
	ro := NewSignal(false)
	var in Element
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(10)).Children(func() {
			Button("Other").Label("other")
			in = TextInput(val).ReadOnly(ro).Label("field").Style(style.Width(200))
		})
	}, 300, 140)
	h := &primaryTestHost{testHost: tt.h, current: "世🙂"}
	tt.e.host = h
	tt.SetClipboard("clipboard")
	tt.Click("other")

	b := in.Bounds()
	// Middle-clicking an unfocused input focuses it and inserts PRIMARY at
	// the clicked position without changing the regular clipboard.
	middleClickAt(tt, Point{X: b.X + b.W - 8, Y: b.Y + b.H/2})
	if !in.Focused() {
		t.Fatal("middle click did not focus the input")
	}
	if got := val.Peek(); got != "ab世🙂" {
		t.Fatalf("value after middle click = %q, want %q", got, "ab世🙂")
	}
	if got := tt.Clipboard(); got != "clipboard" {
		t.Fatalf("middle click changed CLIPBOARD to %q", got)
	}

	// Selecting in the same input publishes PRIMARY; middle-clicking at the
	// start reads PRIMARY before collapsing the selection and inserts it.
	tt.Key(Cmd, KeyA)
	tt.Frame()
	if h.current != "ab世🙂" {
		t.Fatalf("PRIMARY after SelectAll = %q", h.current)
	}
	middleClickAt(tt, Point{X: b.X + 2, Y: b.Y + b.H/2})
	if got := val.Peek(); got != "ab世🙂ab世🙂" {
		t.Fatalf("value after self middle click = %q, want %q", got, "ab世🙂ab世🙂")
	}

	// Empty PRIMARY does nothing and does not steal focus.
	tt.Click("other")
	h.current = ""
	middleClickAt(tt, Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if in.Focused() {
		t.Fatal("middle click with empty PRIMARY focused the input")
	}
	if got := val.Peek(); got != "ab世🙂ab世🙂" {
		t.Fatalf("value changed with empty PRIMARY: %q", got)
	}

	// Read-only inputs ignore middle-click paste.
	ro.Set(true)
	tt.Frame()
	h.current = "nope"
	middleClickAt(tt, Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if got := val.Peek(); got != "ab世🙂ab世🙂" {
		t.Fatalf("read-only input pasted PRIMARY: %q", got)
	}
}

func TestPrimarySelectionMiddleClickOnPaste(t *testing.T) {
	val := NewSignal("hi")
	var seen []string
	intercept := true
	var in Element
	tt := NewTester(func() {
		in = TextInput(val).OnPaste(func(s string) bool {
			seen = append(seen, s)
			return intercept
		}).Style(style.Width(200))
	}, 300, 80)
	h := &primaryTestHost{testHost: tt.h, current: "X"}
	tt.e.host = h

	b := in.Bounds()
	middleClickAt(tt, Point{X: b.X + b.W - 8, Y: b.Y + b.H/2})
	if !slices.Equal(seen, []string{"X"}) || val.Peek() != "hi" {
		t.Fatalf("intercepted OnPaste: seen=%q val=%q", seen, val.Peek())
	}
	intercept = false
	middleClickAt(tt, Point{X: b.X + b.W - 8, Y: b.Y + b.H/2})
	if !slices.Equal(seen, []string{"X", "X"}) || val.Peek() != "hiX" {
		t.Fatalf("pass-through OnPaste: seen=%q val=%q", seen, val.Peek())
	}
}

type primaryPasteClient struct {
	text     string
	readOnly bool
	hitOK    bool
	hitIndex int
	marked   bool
	unmarked int
	cursor   style.CursorShape
}

func (c *primaryPasteClient) PointerCursor(x, y float32) style.CursorShape { return c.cursor }

func (c *primaryPasteClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	return c.text, TextInputRange{Start: 0, End: UTF16Len(c.text)}
}
func (c *primaryPasteClient) Selection() TextInputSelection { return TextInputSelection{} }
func (c *primaryPasteClient) MarkedRange() (TextInputRange, bool) {
	if c.marked {
		return TextInputRange{Start: 0, End: 1}, true
	}
	return TextInputRange{}, false
}
func (c *primaryPasteClient) ReplaceText(r *TextInputRange, s string) {
	a, b := 0, len(c.text)
	if r != nil {
		a, b = UTF16ByteOffset(c.text, r.Start), UTF16ByteOffset(c.text, r.End)
	}
	c.text = c.text[:a] + s + c.text[b:]
}
func (c *primaryPasteClient) SetMarkedText(*TextInputRange, string, TextInputRange) {}
func (c *primaryPasteClient) UnmarkText()                                           { c.marked = false; c.unmarked++ }
func (c *primaryPasteClient) BoundsForRange(TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{}, TextInputRange{}, false
}
func (c *primaryPasteClient) IndexForPoint(Point) (int, bool) { return c.hitIndex, c.hitOK }
func (c *primaryPasteClient) NoInputMethod() bool             { return false }
func (c *primaryPasteClient) ReadOnly() bool                  { return c.readOnly }

func TestPrimarySelectionMiddleClickPasteTextInputClient(t *testing.T) {
	c := &primaryPasteClient{text: "ab", hitOK: true, hitIndex: 1, marked: true}
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(120), style.Height(40)).TextInputClient(c)
	}, 200, 100)
	h := &primaryTestHost{testHost: tt.h, current: "XY"}
	tt.e.host = h

	b := el.Bounds()
	middleClickAt(tt, Point{X: b.X + 20, Y: b.Y + 20})
	if !el.Focused() {
		t.Fatal("middle click did not focus the TextInputClient")
	}
	if c.unmarked != 1 || c.text != "aXYb" {
		t.Fatalf("after middle click: unmarked=%d text=%q, want 1 and %q", c.unmarked, c.text, "aXYb")
	}

	// IndexForPoint returning false skips paste.
	c.hitOK = false
	middleClickAt(tt, Point{X: b.X + 20, Y: b.Y + 20})
	if c.text != "aXYb" {
		t.Fatalf("pasted when IndexForPoint returned false: %q", c.text)
	}

	// Where the client shows no text cursor (a gutter, a scroll bar, a
	// link) a middle click pastes nothing.
	c.hitOK = true
	for _, shape := range []style.CursorShape{style.CursorDefault, style.CursorPointer} {
		c.cursor = shape
		middleClickAt(tt, Point{X: b.X + 20, Y: b.Y + 20})
		if c.text != "aXYb" {
			t.Fatalf("pasted under cursor %v: %q", shape, c.text)
		}
	}
	c.cursor = style.CursorText
	middleClickAt(tt, Point{X: b.X + 20, Y: b.Y + 20})
	if c.text != "aXYXYb" {
		t.Fatalf("under the I-beam: %q, want %q", c.text, "aXYXYb")
	}

	// ReadOnly skips paste.
	c.readOnly = true
	middleClickAt(tt, Point{X: b.X + 20, Y: b.Y + 20})
	if c.text != "aXYXYb" {
		t.Fatalf("pasted into read-only TextInputClient: %q", c.text)
	}
}
