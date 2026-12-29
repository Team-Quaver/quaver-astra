package ui

import (
	"errors"
	"strings"

	accel "github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// KeyShortcut is a key with modifiers, as the user sets one in a
// ShortcutRecorder. The zero value is no shortcut.
//
// String writes it as a menu draws it, "⌘⇧K" on a Mac and "Ctrl+Shift+K"
// elsewhere; Accelerator as an accelerator, "Super+Shift+K", which
// ParseKeyShortcut reads back, to keep it in the app's settings, and
// which a mygo.MenuItem's Accelerator and mygo.GlobalShortcut take.
type KeyShortcut struct {
	Mods Modifiers
	Key  Key
}

// IsZero reports whether k is no shortcut.
func (k KeyShortcut) IsZero() bool { return k.Key == KeyUnknown }

// String writes k as a menu draws it: "⌘⇧K" on a Mac, "Ctrl+Shift+K"
// elsewhere, "" for no shortcut.
func (k KeyShortcut) String() string { return ShortcutText(k.Mods, k.Key) }

// Accelerator writes k as an accelerator, "Super+Shift+K", "" for no
// shortcut.
func (k KeyShortcut) Accelerator() string { return accelerator(k.Mods, k.Key) }

// ParseKeyShortcut reads an accelerator, as KeyShortcut.Accelerator
// writes one or a menu item takes one: "Super+Shift+K", "Ctrl+Alt+F5",
// "CmdOrCtrl+Comma", where CmdOrCtrl is Super on a Mac and Ctrl
// elsewhere. "" is no shortcut.
func ParseKeyShortcut(s string) (KeyShortcut, error) {
	if s == "" {
		return KeyShortcut{}, nil
	}
	goos := "linux"
	if Cmd == Super {
		goos = "darwin"
	}
	a, err := accel.Parse(s, goos)
	if err != nil {
		return KeyShortcut{}, err
	}
	var k KeyShortcut
	for _, m := range [...]struct {
		a accel.Modifiers
		m Modifiers
	}{{accel.Super, Super}, {accel.Ctrl, Ctrl}, {accel.Alt, Alt}, {accel.Shift, Shift}} {
		if a.Has(m.a) {
			k.Mods |= m.m
		}
	}
	for key := KeyEnter; key < 256; key++ {
		if n := keyName(key); n != "" && strings.EqualFold(n, a.Key) {
			k.Key = key
			return k, nil
		}
	}
	return KeyShortcut{}, errors.New("ui: no key " + a.Key + " in " + s)
}

// recordable reports whether k can be a shortcut: a function key, with
// modifiers or without, or a key with a modifier other than Shift, which
// alone types a character.
func (k KeyShortcut) recordable() bool {
	if keyName(k.Key) == "" {
		return false
	}
	return k.Key >= KeyF1 && k.Key <= KeyF12 || k.Mods&^Shift != 0
}

// modifiersText writes modifiers held as ShortcutText writes them before
// a key: "⌘⇧" on a Mac, "Ctrl+Shift+" elsewhere.
func modifiersText(m Modifiers) string {
	if m&(Super|Ctrl|Alt|Shift) == 0 {
		return ""
	}
	return strings.TrimSuffix(ShortcutText(m, KeyA), "A")
}

// ShortcutRecorderElement is a ShortcutRecorder: the field, which Style
// lays out and Disabled disables, with methods for its options.
type ShortcutRecorderElement struct {
	Element
	r *shortcutRecorder
}

// shortcutRecorder is the state of a ShortcutRecorder.
type shortcutRecorder struct {
	c *Context
	// row is the element the app is given, whose OnChange runs as the
	// user records or clears a shortcut.
	row   nodeID
	field Element
	value *Signal[KeyShortcut]
	// recording says it records the keys pressed; held are the modifiers
	// held meanwhile, and refused why the last shortcut pressed was not
	// taken, which the field shows until the next.
	recording *Signal[bool]
	held      *Signal[Modifiers]
	refused   *Signal[string]
	empty     *Signal[string]
	validate  func(KeyShortcut) error
	onRecord  func(bool)
}

// recorderWindow is what a window's shortcut recorders share: the one
// recording, which hears the modifiers held and the window losing the
// keyboard.
type recorderWindow struct {
	active *shortcutRecorder
}

// recorderLooks are the looks of shortcut recorders.
type recorderLooks struct{ row, field, clear style.Attr }

var recorderLooksMade *recorderLooks

func recorderLooksOf() *recorderLooks {
	return looks(&recorderLooksMade, func() *recorderLooks {
		return &recorderLooks{
			row: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.MinWidth(140), style.NoShrink(true),
				style.Disabled(style.Opacity(0.45))),
			// A text input's look, centering what it shows, with room
			// for the clear button at its end and as much at its start.
			field: style.Of(inputStyle.get(), style.Grow(1), style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center),
				style.Padding(6, 26), style.Cursor(style.CursorDefault), style.Disabled(style.Opacity(1))),
			clear: style.Of(style.Width(16), style.Height(16), style.Radius(8), style.Background(style.Palette.TextMuted.Alpha(0.5)), style.Cursor(style.CursorDefault),
				style.Hover(style.Background(style.Palette.TextMuted.Alpha(0.7)))),
		}
	})
}

// ShortcutRecorder returns a field recording a keyboard shortcut into
// value, as an app's settings set the shortcut of a command: a click, or
// Enter or Space while it has the focus, starts recording, and the next
// key pressed with a modifier other than Shift, or a function key, is
// the shortcut. While it records, the field shows the modifiers held,
// Escape stops without a change, Backspace or Delete clears the
// shortcut, and Tab moves on; the keys pressed reach neither the app's
// menus nor its shortcuts. A shortcut an item of the window's menus has
// is refused, saying which, as are those Validate refuses. It shows
// Record Shortcut while value holds none, until Placeholder says
// otherwise, and a button clearing it while it holds one. OnChange runs
// as the user records a shortcut or clears one. Name it with Label.
//
//	toggle := ui.NewSignal(ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeySpace})
//	ui.ShortcutRecorder(toggle).Label("Show launcher")
func ShortcutRecorder(value *Signal[KeyShortcut]) *ShortcutRecorderElement {
	c := cur()
	e := c.e
	lk := recorderLooksOf()
	r := &shortcutRecorder{c: c, value: value, recording: NewSignal(false), held: NewSignal(Modifiers(0)),
		refused: NewSignal(""), empty: NewSignal(l10n.RecordShortcut()).OwnedWrite()} // Placeholder sets it in the view
	w, _ := e.recorder.(*recorderWindow)
	if w == nil {
		w = &recorderWindow{}
		e.recorder = w
		e.watch(func(ev *platform.SurfaceEvent) {
			a := w.active
			if a == nil {
				return
			}
			switch ev.Kind {
			case platform.ModifiersChanged, platform.RawKeyPressed, platform.RawKeyReleased, platform.KeyReleased:
				a.held.Set(Modifiers(ev.Mods) & (Super | Ctrl | Alt | Shift))
			case platform.SurfaceBlur:
				// Recording ends as the window loses the keyboard, as
				// another window comes in front.
				a.stop()
			}
		})
	}
	row := c.add(kindBox).baseStyle(lk.row)
	r.row = row.id
	el := &ShortcutRecorderElement{Element: row, r: r}
	e.x(row.id).accOf().setPlaceholder = r.empty.Set
	shown := func() string {
		if r.recording.Get() {
			if s := r.refused.Get(); s != "" {
				return s
			}
			if m := r.held.Get(); m != 0 {
				return modifiersText(m)
			}
			return l10n.PressShortcut()
		}
		if v := value.Get(); !v.IsZero() {
			return v.String()
		}
		return r.empty.Get()
	}
	row.Children(func() {
		field := c.add(kindBox).baseStyle(lk.field).Style(
			style.Background(func() style.Color {
				if r.recording.Get() {
					return style.Palette.Accent.Alpha(0.08)
				}
				return style.Palette.Surface
			}),
		).Focusable().Role(RoleButton)
		r.field = field
		field.Value(func() string {
			if r.recording.Get() {
				return shown()
			}
			return value.Get().String()
		})
		field.OnClick(r.start)
		field.OnFocus(func(in bool) {
			if !in {
				r.stop()
			}
		})
		field.OnKey(r.key)
		field.Children(func() {
			Text(shown).Style(style.SingleLine(true),
				style.TextColor(func() style.Color {
					switch {
					case r.recording.Get() && r.refused.Get() != "":
						return style.Palette.Danger
					case r.recording.Get() || value.Get().IsZero():
						return style.Palette.TextMuted
					}
					return style.Palette.Text
				})).TooltipTruncated()
		})
		// The button clearing the shortcut, or ending the recording,
		// over the field's end: no stop of Tab, as a search field's.
		Show(func() bool { return r.recording.Get() || !value.Get().IsZero() }, func() {
			mark := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.InsetEnd(6), style.Justify(style.Center))
			c.add(kindBox).baseStyle(mark).Children(func() {
				x := c.add(kindBox).baseStyle(lk.clear).Role(RoleButton).
					Label(func() string {
						if r.recording.Get() {
							return l10n.Cancel()
						}
						return l10n.Clear()
					}).
					OnClick(func() {
						if r.recording.Peek() {
							r.stop()
							return
						}
						setByUser(e, row.id, value, KeyShortcut{})
					})
				x.Draw(func(p *Painter, rect Rect) { paintCross(p, rect, 1.5, style.Palette.Background) })
			})
		})
	})
	OnCleanup(r.stop)
	return el
}

// start starts recording, giving the field the focus.
func (r *shortcutRecorder) start() {
	if r.recording.Peek() {
		return
	}
	e := r.c.e
	w := e.recorder.(*recorderWindow)
	if w.active != nil {
		w.active.stop()
	}
	w.active = r
	r.refused.Set("")
	r.held.Set(e.mods & (Super | Ctrl | Alt | Shift))
	r.recording.Set(true)
	r.field.Focus()
	if h, ok := e.host.(keyCaptureHost); ok {
		h.captureKeys(true)
	}
	r.c.Announce(l10n.PressShortcut())
	if r.onRecord != nil {
		r.onRecord(true)
	}
}

// stop ends recording, if it records.
func (r *shortcutRecorder) stop() {
	if !r.recording.Peek() {
		return
	}
	e := r.c.e
	if w := e.recorder.(*recorderWindow); w.active == r {
		w.active = nil
		if h, ok := e.host.(keyCaptureHost); ok {
			h.captureKeys(false)
		}
	}
	r.recording.Set(false)
	r.held.Set(0)
	r.refused.Set("")
	if r.onRecord != nil {
		r.onRecord(false)
	}
}

// key takes the keys pressed while the field records.
func (r *shortcutRecorder) key(k KeyEvent) bool {
	if !r.recording.Peek() {
		return false
	}
	switch {
	case k.Key == KeyUnknown:
		// A modifier, or a key no shortcut can name.
		return true
	case k.Key == KeyTab && k.Mods&^Shift == 0:
		// The focus moves on, which ends the recording.
		return false
	case k.Key == KeyEscape && k.Mods == 0:
		r.stop()
		return true
	case (k.Key == KeyBackspace || k.Key == KeyDelete) && k.Mods == 0:
		setByUser(r.c.e, r.row, r.value, KeyShortcut{})
		r.stop()
		return true
	}
	s := KeyShortcut{Mods: k.Mods & (Super | Ctrl | Alt | Shift), Key: k.Key}
	if !s.recordable() {
		// Typing keys with Shift at most, as K or Shift+K, type; they
		// make no shortcut.
		return true
	}
	if s != r.value.Peek() {
		if why := r.refuse(s); why != "" {
			r.refused.Set(why)
			r.c.Announce(why)
			return true
		}
		setByUser(r.c.e, r.row, r.value, s)
	}
	r.stop()
	r.c.Announce(s.String())
	return true
}

// refuse returns why s cannot be the shortcut, "" when it can: an item of
// the window's menus has it, or Validate refuses it.
func (r *shortcutRecorder) refuse(s KeyShortcut) string {
	if h, ok := r.c.e.host.(keyCaptureHost); ok {
		if item, ok := h.menuItemOf(s); ok {
			return l10n.ShortcutUsedByMenu(item)
		}
	}
	if r.validate != nil {
		if err := r.validate(s); err != nil {
			return err.Error()
		}
	}
	return ""
}

// keyCaptureHost is the side of a window's host that gives a shortcut
// recorder the keys pressed before the menus, and finds the items of the
// menus by their shortcuts.
type keyCaptureHost interface {
	captureKeys(on bool)
	menuItemOf(s KeyShortcut) (string, bool)
}

func (h *windowHost) captureKeys(on bool) {
	if s, ok := h.conn.Surface.(platform.KeyCaptureSurface); ok {
		s.CaptureKeys(on)
	}
}

func (h *windowHost) menuItemOf(s KeyShortcut) (string, bool) {
	m, ok := h.conn.Menus.(surface.MenuShortcuts)
	if !ok {
		return "", false
	}
	window, app := m.Menus()
	if item, ok := menuItemOf(window, s); ok {
		return item, true
	}
	return menuItemOf(app, s)
}

// menuItemOf returns the label of the visible item of m, or of its
// submenus, whose accelerator is s.
func menuItemOf(m *platform.Menu, s KeyShortcut) (string, bool) {
	if m == nil {
		return "", false
	}
	for _, it := range m.Items {
		if !it.Visible || it.Type == platform.MenuItemSeparator {
			continue
		}
		if it.Accelerator != "" {
			if k, err := ParseKeyShortcut(it.Accelerator); err == nil && k == s {
				return it.Label, true
			}
		}
		if item, ok := menuItemOf(it.Submenu, s); ok {
			return item, true
		}
	}
	return "", false
}

// Label names the field, which assistive technology reads before the
// shortcut it holds.
func (t *ShortcutRecorderElement) Label(s string) *ShortcutRecorderElement {
	t.r.field.Label(s)
	return t
}

// Placeholder shows s in place of Record Shortcut while the field holds no
// shortcut.
func (t *ShortcutRecorderElement) Placeholder(s string) *ShortcutRecorderElement {
	t.r.empty.Set(s)
	return t
}

// Validate has fn decide whether a shortcut pressed can be the value: an
// error refuses it, and the field shows its message and goes on
// recording, as a shortcut another command of the app has.
//
//	rec.Validate(func(k ui.KeyShortcut) error {
//		if cmd := app.commandOf(k); cmd != "" {
//			return fmt.Errorf("Used by %s", cmd)
//		}
//		return nil
//	})
func (t *ShortcutRecorderElement) Validate(fn func(KeyShortcut) error) *ShortcutRecorderElement {
	t.r.validate = fn
	return t
}

// OnRecording runs fn with true as the field starts recording and false
// as it stops. An app pauses its global shortcuts meanwhile, which the
// system would run before the window gets the keys, so that the user can
// record the shortcut a global one has.
func (t *ShortcutRecorderElement) OnRecording(fn func(recording bool)) *ShortcutRecorderElement {
	t.r.onRecord = fn
	return t
}

// Record starts recording, giving the field the focus, as a button
// beside it saying Change does.
func (t *ShortcutRecorderElement) Record() { t.r.start() }

// Recording reports whether the field records, tracked: a binding or an
// effect reading it runs again as it starts or stops.
func (t *ShortcutRecorderElement) Recording() bool { return t.r.recording.Get() }

// Focus gives the field the keyboard focus.
func (t *ShortcutRecorderElement) Focus() { t.r.field.Focus() }
