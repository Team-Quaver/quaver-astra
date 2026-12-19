package terminal

import (
	"image"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fill is the style of views filling the window.
var fill = style.Of(style.Width(style.Fill), style.Height(style.Fill))

// show shows the terminal filling the window, with the focus.
func show(term *Terminal) ui.Element {
	el := View(term).Style(fill)
	el.Focus()
	return el
}

// tester drives a window of native UI as the terminal's tests do: points
// as two numbers, keys pressed and let go of.
type tester struct {
	*ui.Tester
	c    *ui.Context
	mods ui.Modifiers
}

// newTester makes view in a window of w×h DIPs, and the frames that
// show what it shows: the terminal reads its size in the first, and
// shows its rows from the next.
func newTester(view func(), w, h float32) *tester {
	tt := &tester{}
	tt.Tester = ui.NewTester(func() {
		c := ui.Current()
		tt.c = c
		view()
	}, w, h)
	tt.Frame()
	tt.Frame()
	return tt
}

// Frame makes a frame, and the next: the terminal refreshes before a
// frame from what the last one saw.
func (t *tester) Frame() {
	t.Tester.Frame()
	t.Tester.Frame()
}

func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

func (t *tester) Press(x, y float32)   { t.Tester.Press(pt(x, y), t.mods); t.Frame() }
func (t *tester) Release(x, y float32) { t.Tester.Release(pt(x, y)); t.Frame() }
func (t *tester) Move(x, y float32)    { t.Tester.MoveTo(pt(x, y)); t.Frame() }
func (t *tester) ClickAt(x, y float32) { t.ClickAtWith(t.mods, x, y) }
func (t *tester) ClickAtWith(mods ui.Modifiers, x, y float32) {
	t.Tester.Press(pt(x, y), mods)
	t.Tester.Release(pt(x, y))
	t.Frame()
}
func (t *tester) RightClickAt(x, y float32) { t.Tester.RightClickAt(pt(x, y)); t.Frame() }

// Wheel scrolls as a mouse's wheel, in lines of 40 DIPs; Scroll as a
// touchpad.
func (t *tester) Wheel(x, y, dx, dy float32) {
	t.Tester.MoveTo(pt(x, y))
	t.Tester.Wheel(pt(x, y), dx, dy, false, t.mods)
	t.Frame()
}
func (t *tester) Scroll(x, y, dx, dy float32) {
	t.Tester.MoveTo(pt(x, y))
	t.Tester.Wheel(pt(x, y), dx, dy, true, t.mods)
	t.Frame()
}

// HoldModifiers holds mods down from now on.
func (t *tester) HoldModifiers(mods ui.Modifiers) {
	t.mods = mods
	t.Tester.HoldModifiers(mods)
	t.Frame()
}

// Key presses key and lets go of it.
func (t *tester) Key(mods ui.Modifiers, key ui.Key) {
	t.Tester.Key(mods, key)
	t.Frame()
}

// TypeKey presses key, which types text, and lets go of it.
func (t *tester) TypeKey(mods ui.Modifiers, key ui.Key, text string) {
	t.Tester.KeyPress(mods, key)
	t.Tester.Type(text)
	t.Tester.KeyRelease(mods, key)
	t.Frame()
}

func (t *tester) Type(s string)               { t.Tester.Type(s); t.Frame() }
func (t *tester) Compose(s string, caret int) { t.Tester.Compose(s, caret); t.Frame() }
func (t *tester) Command(name string) bool    { took := t.Tester.Command(name); t.Frame(); return took }
func (t *tester) Advance(d time.Duration)     { t.Tester.Advance(d); t.Frame() }
func (t *tester) ChooseMenuItem(path ...string) error {
	err := t.Tester.ChooseMenuItem(path...)
	t.Frame()
	return err
}

// SetDark shows the window in the dark theme, or the light one.
func (t *tester) SetDark(dark bool) {
	if dark {
		t.c.SetTheme(ui.DarkTheme())
	} else {
		t.c.SetTheme(ui.LightTheme())
	}
	t.Frame()
}

// TextCaret is where input methods compose.
func (t *tester) TextCaret() (ui.Rect, bool) {
	s := t.TextInputState()
	return ui.Rect{X: float32(s.Caret.X), Y: float32(s.Caret.Y), W: float32(s.Caret.W), H: float32(s.Caret.H)}, s.Active
}

// DropFiles drops files at (x, y).
func (t *tester) DropFiles(x, y float32, paths ...string) bool {
	took := t.Tester.DropFiles(pt(x, y), paths...)
	t.Frame()
	return took
}

func (t *tester) Image() *image.RGBA { return t.Tester.Image() }

// SetScale shows the window on a display of s pixels a DIP.
func (t *tester) SetScale(s float32) { t.Tester.SetScale(s); t.Frame() }

// SetLocale shows the window in the language tag names.
func (t *tester) SetLocale(tag string) { t.Tester.SetLocale(tag); t.Frame() }
