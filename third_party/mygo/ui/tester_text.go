package ui

import (
	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// ClickCount presses and releases the pointer at p as the clicks-th click
// in a row: 2 for a double click, 3 for a triple click.
func (t *Tester) ClickCount(p Point, clicks int) {
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y)})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: clicks})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y)})
	t.Frame()
}

// Compose shows s as what an input method composes in the element with
// the focus, its caret caret runes in; Type commits it, an empty s gives
// it up. Keys pressed meanwhile without Ctrl or Super go to the input
// method, as each platform's filter of input methods has them. Nothing is
// composed while the element turned input methods off, as on the
// desktop.
func (t *Tester) Compose(s string, caret int) {
	if t.h.input.Active && t.h.input.NoInputMethod {
		return
	}
	t.e.event(platform.SurfaceEvent{Kind: platform.TextComposition, Text: s, Caret: caret})
	t.Frame()
}

// TextInputState returns what the window last told input methods of the
// text being edited.
func (t *Tester) TextInputState() platform.TextInputState { return t.h.input }

// TextInputActive reports whether the focused element takes text, typed
// or composed, and whether it turned input methods off (a read-only
// input, a TextInputClient's NoInputMethod), as the window tells the
// system.
func (t *Tester) TextInputActive() (active, noInputMethod bool) {
	return t.h.input.Active, t.h.input.NoInputMethod
}

// TextCaret returns where input methods compose, and whether one would:
// the caret of the focused text input, in the surface's coordinates,
// and not while it turned them off.
func (t *Tester) TextCaret() (Rect, bool) {
	c := t.h.input.Caret
	return Rect{X: float32(c.X), Y: float32(c.Y), W: float32(c.W), H: float32(c.H)}, t.h.input.Active && !t.h.input.NoInputMethod
}

// Clipboard returns the text on the Tester's clipboard.
func (t *Tester) Clipboard() string { return t.h.clip.text }

// SetClipboard puts s on the Tester's clipboard.
func (t *Tester) SetClipboard(s string) { t.h.clip.WriteText(s) }

// ClipboardData returns what the Tester's clipboard holds, in every
// format.
func (t *Tester) ClipboardData() transfer.Data {
	d, _ := t.h.clip.ReadData(nil)
	return d
}

// SetClipboardData puts data on the Tester's clipboard, as another app
// copying it.
func (t *Tester) SetClipboardData(d transfer.Data) { t.h.clip.WriteData(d, false, nil) }

// OpenedURLs returns the URLs that links opened, in order.
func (t *Tester) OpenedURLs() []string { return t.h.opened }

// openURL notes a URL a link opened.
func (h *testHost) openURL(url string) { h.opened = append(h.opened, url) }

// openFile notes the URL of a file opened in the system's application
// for it, as the inspector opens an element's source without an editor,
// and fails as FailOpenURL says.
func (h *testHost) openFile(url string, done func(error)) {
	h.opened = append(h.opened, url)
	if done != nil {
		done(h.openErr)
	}
}

// FailOpenURL makes opening a file in the system's application fail
// with err from now on, nil for none.
func (t *Tester) FailOpenURL(err error) { t.h.openErr = err }

// SetLocale sets the language of the window's interface, as a BCP 47 tag
// (Context.Locale), which text naming no language of its own is shaped
// in, as a window does when the system's changes: a new language makes
// the view anew, as a window's. The app's catalogs say their messages in
// it too (i18n.Locale), as they do in the language the app shows, until
// SetLocale("") or the next Tester. The text system is the Tester's own:
// the next Tester starts with none.
func (t *Tester) SetLocale(tag string) {
	t.h.lang = tag
	if tag == "" {
		i18nlink.TesterLocale.Store(nil)
	} else {
		i18nlink.TesterLocale.Store(&tag)
	}
	t.e.setLanguage(tag)
	if fn := t.e.localeChanged; fn != nil {
		t.e.handle(fn)
	}
	t.Frame()
}

func (h *testHost) locale() string { return h.lang }

// Press presses the primary button at p with mods held, and Release
// releases it at p: a drag between them moves the pointer with MoveTo.
func (t *Tester) Press(p Point, mods Modifiers) {
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(mods)})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1, Mods: platform.Modifiers(mods)})
	t.Frame()
}

func (t *Tester) Release(p Point) {
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.e.mods)})
	t.Frame()
}

// Cursor returns the pointer's shape the window shows.
func (t *Tester) Cursor() style.CursorShape { return t.h.cursor }

// Command performs a command of the Edit or Format menu ("copy", "bold"…)
// as the menu bar does, and reports whether the element with the focus
// took it.
func (t *Tester) Command(name string) bool {
	took := t.e.event(platform.SurfaceEvent{Kind: platform.SurfaceCommand, Text: name})
	t.Frame()
	return took
}

// Wheel scrolls by (dx, dy) at p as the platform tells it, with mods:
// precise as a touchpad, else in lines (40 DIPs a line, as on macOS).
func (t *Tester) Wheel(p Point, dx, dy float32, precise bool, mods Modifiers) {
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: float64(p.X), Y: float64(p.Y), DX: float64(dx), DY: float64(dy),
		Precise: precise, Mods: platform.Modifiers(mods)})
	t.Frame()
}

// KeyUp lets go of key, with mods held.
func (t *Tester) KeyUp(mods Modifiers, key Key) {
	t.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
	t.Frame()
}

// SetDark shows the window as the system shows dark apps, or light ones:
// in the dark or light theme it follows the appearance with
// (Context.SetThemes), unless the view set its own theme.
func (t *Tester) SetDark(dark bool) {
	e := t.e
	e.systemDark = dark
	if !e.themeSet {
		light, darkT := lightTheme, darkTheme
		if e.themes[0] != nil {
			light, darkT = e.themes[0], e.themes[1]
		}
		th := light
		if dark {
			th = darkT
		}
		if e.themes[0] == nil {
			// The default themes follow the desktop's settings
			// (SetPreferences), as a window's do.
			th = e.followed(th)
		}
		e.setTheme(th)
	}
	t.Frame()
}

// KeyPress presses key, by its place on the keyboard too (KeyEvent.Physical),
// with mods, and holds it until KeyRelease, as a player holds a key that
// walks.
func (t *Tester) KeyPress(mods Modifiers, key Key) {
	t.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods)})
	t.Frame()
}

// KeyRepeat sends key's auto-repeat with mods, as a key KeyPress holds
// sends it until KeyRelease (KeyEvent.Repeat, Context.ShortcutRepeated).
func (t *Tester) KeyRepeat(mods Modifiers, key Key) {
	t.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods), Repeat: true})
	t.Frame()
}

// KeyRelease lets go of key, by its place on the keyboard too.
func (t *Tester) KeyRelease(mods Modifiers, key Key) {
	t.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(key), PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods)})
	t.Frame()
}

// CodeDown presses a key that only its place on the keyboard names
// (KeyEvent.Code), as a modifier on its own or Caps Lock, and reports
// whether the content took it: mods are the modifiers held with it, its
// own among them.
func (t *Tester) CodeDown(mods Modifiers, code KeyCode) bool {
	// As the platforms send it: the modifiers held change first.
	t.e.event(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: platform.Modifiers(mods)})
	return t.send(platform.SurfaceEvent{Kind: platform.RawKeyPressed, Code: platform.KeyCode(code), Mods: platform.Modifiers(mods)})
}

// CodeUp lets go of a key CodeDown pressed, and reports whether the
// content took it: mods are the modifiers still held.
func (t *Tester) CodeUp(mods Modifiers, code KeyCode) bool {
	// As the platforms send it: the modifiers held change first.
	t.e.event(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: platform.Modifiers(mods)})
	return t.send(platform.SurfaceEvent{Kind: platform.RawKeyReleased, Code: platform.KeyCode(code), Mods: platform.Modifiers(mods)})
}
