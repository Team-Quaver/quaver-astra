package ui

import (
	"runtime"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// What a widget made outside this package needs of the engine beyond
// elements, styles and handlers: sizing its element's content itself,
// taking what input methods type, the clipboard's formats, opening links,
// and painting text of several colors. ui/richtext's editor is made of
// these.

// measureFunc sizes an element's content (Element.Measure).
type measureFunc func(maxW, maxH float32) (float32, float32)

func (f measureFunc) measureContent(maxW, maxH float32) (float32, float32) { return f(maxW, maxH) }

// Measure sizes the element's content with fn, in place of its children:
// fn returns the size of the content within maxW×maxH (1e30 for
// unbounded), to which the element's padding and border are added. It
// runs as the element lays out anew; call Relayout when what it measures
// changes. An element measured so has no other widget.
func (el Element) Measure(fn func(maxW, maxH float32) (w, h float32)) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).widget = measureFunc(fn)
		el.c.e.mark(id, dirtyLayout|dirtyPaint)
	}
	return el
}

// Relayout lays the element out anew in the next frame, and paints it:
// its Measure function measures again. In a List, the list places its
// rows again, and the rows below move if its height changed. An element
// with a Placer places its children again, without laying out what is
// around it: as it scrolls, or what it shows changes. Sized by its
// content, it is measured again when its ContentSize changed, and what
// is around it lays out, in the same frame.
func (el Element) Relayout() {
	if id := el.node(); id != 0 {
		e := el.c.e
		if x := e.ext[id]; x != nil {
			if p, ok := x.scroll.virt.(placesAlone); ok && p.placesAlone() {
				e.mark(id, dirtyWindow|dirtyPaint|dirtyAccess)
				return
			}
		}
		e.mark(id, dirtyLayout|dirtyPaint)
	}
}

// placesAlone is a virtual layout whose element places its children
// again without laying out what is around it (a Placer's). An interface,
// not the type, so that apps without Placers do not link them.
type placesAlone interface{ placesAlone() bool }

// TextClient is what an editor of its own, as a terminal's, gives its
// element (Element.TextClient) for input methods to type into it: the
// caret's paragraph alone. An editor whose input methods read, select
// and compose across all of its text, as ui/richtext's, is a
// TextInputClient.
type TextClient interface {
	// InsertText puts s in place of the selection, or, with replace, of
	// the runes from to to of the text TextInputState last gave.
	InsertText(s string, replace bool, from, to int)
	// Compose shows s as the text an input method composes at the caret,
	// its own caret caret runes in; with replace, in place of the runes
	// from to to of the text TextInputState gave. An empty s ends it.
	Compose(s string, caret int, replace bool, from, to int)
	// EndComposition drops what is composed, as the element loses the
	// focus.
	EndComposition()
	// TextInputState tells input methods where the caret is, in the
	// window, and the text around it.
	TextInputState() TextInputState
}

// TextInputState is what input methods read of an editor: the caret's
// box in the window, the text around it (its paragraph), and the
// selection in that text, in runes.
type TextInputState struct {
	Caret      Rect
	Text       string
	Start, End int
	Multiline  bool
}

// compositionRefuser is a TextClient that may refuse what an input
// method composes (Element.TextClient).
type compositionRefuser interface{ RefusesComposition() bool }

// textClient makes a TextClient the element's text editor.
type textClient struct{ tc TextClient }

func (c textClient) insert(s string, replace bool, from, to int) {
	c.tc.InsertText(s, replace, from, to)
}
func (c textClient) compose(s string, caret int, replace bool, from, to int) {
	c.tc.Compose(s, caret, replace, from, to)
}
func (c textClient) blur() { c.tc.EndComposition() }

// pointerOver asks the client for the cursor where the pointer is, if it
// tells one (PointerCursor).
func (c textClient) pointerOver(x, y float32) style.CursorShape {
	if pc, ok := c.tc.(interface {
		PointerCursor(x, y float32) style.CursorShape
	}); ok {
		return pc.PointerCursor(x, y)
	}
	return 0
}
func (c textClient) inputState() platform.TextInputState {
	s := c.tc.TextInputState()
	return platform.TextInputState{Active: true, Caret: rectF(s.Caret), Text: s.Text, Start: s.Start, End: s.End,
		Traits: platform.TextTraits{Multiline: s.Multiline}}
}

// TextClient makes the element an editor that input methods type into,
// through tc: it takes the focus, and the keys and the text typed while
// it has it (OnKey hears the keys). A tc with a method PointerCursor(x, y
// float32) Cursor tells the cursor where the pointer is over the element
// or what is in it, at (x, y) in the element's box, 0 for the element's
// own: a hand over a link. Over an element inside it that sets a cursor,
// that one shows. One with a method Command(name string, run
// bool) bool takes the commands of the Edit and Format menus while it has
// the focus ("copy", "paste", "bold", "alignCenter"…, as
// platform.SurfaceCommand names them), which on macOS take their keys
// before OnKey hears them: it reports whether the command acts now, for
// the menu to enable its item, and does it when run is set. One with a
// method KeyReleased(KeyEvent) bool hears the keys let go of while it has
// the focus, as a terminal reports them to programs that ask. One with a
// method RefusesComposition() bool is asked before an input method
// composes in it, and when it refuses, as a terminal the dead key of a
// key it sent as Alt, Compose is not called and the input method gives
// the composition up (macOS) rather than compose the next key with it.
// A method PrimarySelectionText() string supplies the selected text for the
// system PRIMARY selection, where available.
func (el Element) TextClient(tc TextClient) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.x(id).widget = textClient{tc}
		e.n(id).flags |= flagTextInput | flagFocusable | flagClickable
		if _, ok := tc.(keyReleaser); ok {
			e.hearReleases()
		}
		if _, ok := tc.(commander); ok {
			e.takeCommands()
		}
	}
	return el
}

// takeCommands has the focused editor take the menus' commands
// (commander).
func (e *engine) takeCommands() {
	if e.events[platform.SurfaceCommand] == nil {
		e.on(platform.SurfaceCommand, func(ev platform.SurfaceEvent) bool { return e.command(ev.Text, true) })
		e.on(platform.SurfaceCommandEnabled, func(ev platform.SurfaceEvent) bool { return e.command(ev.Text, false) })
	}
}

// readFocus has the binding, memo or effect running, if any, follow
// whether id has the focus, shows it or holds it: the node's signal is
// made as one first reads it, so that moving the focus wakes nothing in
// a window where none does.
func (e *engine) readFocus(id nodeID) {
	if !reactive.Tracking() {
		return
	}
	x := e.x(id)
	if x.more.focus == nil {
		x.moreOf().focus = reactive.NewSignal(0).OwnedWrite()
		e.wakeFocus = e.wakeFocusReaders
	}
	x.more.focus.Get()
}

// wakeFocusReaders wakes what read the focus of old and id, between
// which it moved, and of the elements around them it came into or left;
// with old == id, of id alone, whose ring showed or hid (focusVisible):
// the engine's wakeFocus once something read the focus.
func (e *engine) wakeFocusReaders(old, id nodeID) {
	wake := func(f nodeID) {
		if x := e.ext[f]; x != nil && x.more.focus != nil {
			x.more.focus.Notify()
		}
	}
	if old == id {
		wake(id)
		return
	}
	if old != 0 && e.n(old).flags&flagRemoved != 0 {
		old = 0
	}
	// Those around both hold it still.
	for f := old; f != 0; f = e.n(f).parent {
		if f == old || !e.within(id, f) {
			wake(f)
		}
	}
	for f := id; f != 0; f = e.n(f).parent {
		if f == id || !e.within(old, f) {
			wake(f)
		}
	}
}

// commander is a TextClient that takes the menus' commands.
type commander interface {
	Command(name string, run bool) bool
}

// commanderOf returns the TextClient of id when it takes the menus'
// commands, else nil.
func (e *engine) commanderOf(id nodeID) commander {
	x := e.ext[id]
	if id == 0 || x == nil {
		return nil
	}
	if sc := e.scopeOfText(id); sc != nil {
		return sc // a text of a Selectable container, which copies
	}
	if sc := x.selecting(); sc != nil {
		return sc // a Selectable container with a widget of its own
	}
	var cm commander
	switch ed := x.widget.(type) {
	case textClient:
		cm, _ = ed.tc.(commander)
	case *clientEditor:
		if ed.focused() {
			cm, _ = ed.c.(commander)
		}
	case commander:
		cm = ed
	}
	return cm
}

// command has the focused editor take a menu's command: a TextClient, a
// TextInputClient, a text input's, or a text's that can be selected. One
// it does not take goes to the shortcuts of its key (commandKey), but
// from a text input the user can type in, which keeps them.
// Paste and Match Style is Paste to one that does not know it.
func (e *engine) command(name string, run bool) bool {
	cm := e.commanderOf(e.focused)
	if cm == nil {
		return e.commandKey(name, run, false)
	}
	took := false
	if run {
		e.handle(func() { took = cm.Command(name, true) })
	} else {
		took = cm.Command(name, false)
	}
	if !took && name == "pasteAndMatchStyle" {
		// An editor that knows Paste alone, having no styles to match,
		// pastes.
		return e.command("paste", run)
	}
	if !took {
		if ed, ok := cm.(*textEdit); !ok || ed.readOnly {
			return e.commandKey(name, run, true)
		}
	}
	return took
}

// commandKeys are the keys of the Edit menu's commands, and of the View
// menu's zoom, which native UI has no page for.
var commandKeys = map[string]KeyEvent{
	"copy": {Mods: Cmd, Key: KeyC}, "cut": {Mods: Cmd, Key: KeyX}, "paste": {Mods: Cmd, Key: KeyV},
	"selectAll": {Mods: Cmd, Key: KeyA}, "undo": {Mods: Cmd, Key: KeyZ}, "redo": {Mods: Cmd | Shift, Key: KeyZ},
	"zoomIn": {Mods: Cmd, Key: KeyEqual}, "zoomOut": {Mods: Cmd, Key: KeyMinus}, "resetZoom": {Mods: Cmd, Key: Key0},
}

// commandKey has an Edit menu's command that the focus does not take go
// to the shortcuts of its key, as before 1.0, and reports whether one
// takes it; with run unset, whether one would, for the menu to enable
// its item. On macOS the Edit menu takes Cmd+C, Cmd+V and the others
// before the window sees the key, so that a window's Cmd+C copying the
// rows of a list, or its Cmd+Z, would otherwise run only from a text
// input; elsewhere the key comes first, and the menu only after. Of an
// editor that declined the command (shortcuts), only the shortcuts hear
// the key: the editor's own keys already said no.
func (e *engine) commandKey(name string, run, shortcuts bool) bool {
	k, ok := commandKeys[name]
	if runtime.GOOS != "darwin" || !ok {
		return false
	}
	if run && !shortcuts {
		return e.key(k)
	}
	for i := len(e.shortcuts) - 1; i >= 0; i-- {
		if s := e.shortcuts[i]; s.key == k.Key && s.mods == k.Mods && !e.shortcutHeld(s.at) && s.takes() {
			if run {
				e.handle(s.fn)
			}
			return true
		}
	}
	return false
}

// Focused reports whether the element has the keyboard focus. It tracks
// it, in a binding, a memo or an effect, which run again as it changes:
//
//	ui.Text("Editing").Hidden(func() bool { return !input.Focused() })
func (el Element) Focused() bool {
	id := el.node()
	if id == 0 {
		return false
	}
	el.c.e.readFocus(id)
	return el.c.e.focused == id
}

// FocusWithin reports whether the element or one inside it has the
// keyboard focus. It tracks it, as Focused does.
func (el Element) FocusWithin() bool {
	id := el.node()
	if id == 0 {
		return false
	}
	e := el.c.e
	e.readFocus(id)
	for f := e.focused; f != 0; f = e.n(f).parent {
		if f == id {
			return true
		}
	}
	return false
}

// Clipboard is the system's clipboard, for widgets that copy and paste
// formats of their own beside text.
type Clipboard struct{ cb clipboard }

// dataClipboard is a clipboard that holds formats beside text: the
// system's, and a Tester's.
type dataClipboard interface {
	ReadData(formats []transfer.Format) (transfer.Data, error)
	WriteData(data transfer.Data, concealed bool, released func()) error
}

// Clipboard returns the window's clipboard.
func (c *Context) Clipboard() Clipboard { return Clipboard{c.e.host.clipboard()} }

// Text returns the text on the clipboard.
func (c Clipboard) Text() string {
	if c.cb == nil {
		return ""
	}
	return c.cb.ReadText()
}

// SetText puts s on the clipboard.
func (c Clipboard) SetText(s string) {
	if c.cb != nil {
		c.cb.WriteText(s)
	}
}

// Data returns what the clipboard holds in formats, as many of them as it
// has: all of them for none.
func (c Clipboard) Data(formats ...transfer.Format) transfer.Data {
	if d, ok := c.cb.(dataClipboard); ok {
		data, err := d.ReadData(formats)
		if err == nil {
			return data
		}
	}
	if s := c.Text(); s != "" {
		return transfer.TextData(s)
	}
	return transfer.Data{}
}

// Formats lists the formats the clipboard holds without reading them, as
// a paste decides what to read.
func (c Clipboard) Formats() []transfer.Format {
	if f, ok := c.cb.(interface{ Formats() []transfer.Format }); ok {
		return f.Formats()
	}
	if c.Text() != "" {
		return []transfer.Format{transfer.Text}
	}
	return nil
}

// SetData puts data on the clipboard, in each of its formats.
func (c Clipboard) SetData(data transfer.Data) {
	if d, ok := c.cb.(dataClipboard); ok && d.WriteData(data, false, nil) == nil {
		return
	}
	if b, err := data.Read(transfer.Text); err == nil {
		c.SetText(string(b))
	}
}

// OpenURL opens url in the system's browser.
func (c *Context) OpenURL(url string) { c.e.openURL(url) }

// TextColored paints a text laid out with ShapeText at (x, y), each glyph
// in the color colorAt gives the rune it shows (its first, in a cluster),
// or in c where it gives none.
func (p *Painter) TextColored(l *TextLayout, x, y float32, c style.Color, colorAt func(rune int) (style.Color, bool)) {
	p.glyphs(l, x, y, c, colorAt)
}

// Decorate paints the underline (under) and the strikethrough (strike) of
// the runes from from to to of l, laid out at (x, y), in c.
func (p *Painter) Decorate(l *TextLayout, x, y float32, from, to int, c style.Color, under, strike bool) {
	p.decorate(l, x, y, from, to, c, under, strike)
}

// ShapeText lays text out in a style, wrapping at width (0 for none),
// outside any window, in the system's font unless the style names one:
// for what an app sizes before it shows, as a chip drawn in a rich text.
// The style's MaxLines or SingleLine cut it with "…", as a text's.
// Paint it with Painter.Text.
func ShapeText(s string, attrs style.Attr, width float32) *TextLayout {
	st := resolved(attrs)
	size := st.FontSize
	if size == 0 {
		size = defaultFontSize()
	}
	sys := text.Shared()
	return sys.Layout(shapeParams(sys, s, st, st.Font, size, width))
}

// ScrollEvent is the wheel or a touchpad scrolling over an element.
type ScrollEvent struct {
	// X and Y are where the pointer is, in the element's box.
	X, Y float32
	// DX and DY are how far it scrolls, in DIPs: a touchpad's moves, which
	// are Precise, or a wheel's lines or notches, as far apart as the
	// platform makes them (40 DIPs a line on macOS). Momentum marks the
	// scrolling a touchpad keeps on with after the fingers left it.
	DX, DY            float32
	Precise, Momentum bool
	// Phase is where the scroll is in the gesture of the fingers on a
	// touchpad, from ScrollBegan to ScrollEnded or ScrollCanceled, for a
	// view that follows the fingers and settles as they lift, as a
	// reader turning its pages. The momentum after the lift has none.
	Phase ScrollPhase
	Mods  Modifiers
}

// ScrollPhase is where a scroll is in the gesture of the fingers on a
// touchpad (ScrollEvent.Phase). macOS tells it, Windows of a precision
// touchpad, and Linux on Wayland; a wheel's scrolls have none, nor the
// momentum after the fingers left, nor what other platforms send, where
// a view tells the lift by the scrolls stopping.
type ScrollPhase uint8

const (
	// ScrollNoPhase is a scroll outside a touchpad's gesture: a wheel's,
	// the momentum after it, or one of a platform that does not tell.
	ScrollNoPhase = ScrollPhase(platform.ScrollNoPhase)
	// ScrollBegan is a gesture's first scroll, which may move nothing:
	// the fingers touched the touchpad (macOS), or began to scroll.
	ScrollBegan = ScrollPhase(platform.ScrollBegan)
	// ScrollMoved is the fingers moving.
	ScrollMoved = ScrollPhase(platform.ScrollMoved)
	// ScrollEnded is the fingers lifting, which moves nothing; Momentum
	// scrolls may follow.
	ScrollEnded = ScrollPhase(platform.ScrollEnded)
	// ScrollCanceled ends a gesture that did not complete, which moves
	// nothing: the fingers rested and lifted without scrolling (macOS),
	// or the system took them.
	ScrollCanceled = ScrollPhase(platform.ScrollCanceled)
)

// Distance returns how far the scroll goes in DIPs, as scroll containers
// move: DX and DY.
func (ev ScrollEvent) Distance() (dx, dy float32) { return ev.DX, ev.DY }

// OnScroll runs fn as the wheel, a touchpad or a finger scrolls over the
// element or what is inside it, before the scroll containers around it:
// fn reports whether it took the scroll, which otherwise goes on to them.
// For a widget that scrolls what it draws itself, as a terminal its
// scrollback.
func (el Element) OnScroll(fn func(ScrollEvent) bool) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		x := e.x(id)
		x.scrollOf().appScroll = true
		e.hitDirty = true
		x.scrollOf().onScroll = func(dx, dy float32) bool {
			ev := e.wheel
			r := e.absRect(id)
			ev.X -= r.X
			ev.Y -= r.Y
			return fn(ev)
		}
	}
	return el
}

// keyReleaser is a TextClient that hears the keys let go of while it has
// the focus (KeyReleased).
type keyReleaser interface {
	KeyReleased(KeyEvent) bool
}

// hearReleases has the engine pass the keys let go of to keyReleased,
// those no shortcut can name (KeyEvent) too.
func (e *engine) hearReleases() {
	if e.events[platform.KeyReleased] == nil {
		released := func(ev platform.SurfaceEvent) bool {
			return e.keyReleased(KeyEvent{Key: Key(ev.Key), Code: KeyCode(ev.Code), Physical: Key(ev.PhysicalKey), Mods: Modifiers(ev.Mods)})
		}
		e.on(platform.KeyReleased, released)
		e.on(platform.RawKeyReleased, released)
	}
}

// keyReleased tells the element with the focus, or the innermost around
// it that hears them, of a key let go of: its OnKeyUp, or its
// TextClient.
func (e *engine) keyReleased(k KeyEvent) bool {
	took := false
	e.chain(e.focused, func(a nodeID) bool {
		if fn := e.keyUps[a]; fn != nil {
			e.handle(func() { took = fn(k) })
			return took
		}
		if x := e.ext[a]; x != nil && a == e.focused {
			if c, ok := x.widget.(textClient); ok {
				if r, ok := c.tc.(keyReleaser); ok {
					e.handle(func() { took = r.KeyReleased(k) })
					return took
				}
			}
		}
		return false
	})
	return took
}

// OnKeyUp runs fn with the keys let go of while the element or one inside
// it has the focus, as a game hears a key held and let go of: fn reports
// whether it took the key. The platform lets go of the keys held as the
// window loses the keyboard.
func (el Element) OnKeyUp(fn func(KeyEvent) bool) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if e.keyUps == nil {
			e.keyUps = map[nodeID]func(KeyEvent) bool{}
		}
		e.keyUps[id] = fn
		reactive.OnCleanup(func() { delete(e.keyUps, id) })
		e.hearReleases()
	}
	return el
}

// Modifiers returns the modifier keys held, as of the last input event:
// for a PointerCursor or an OnPointerMove that shows otherwise with them,
// which hear them change while the pointer rests. A binding, memo or
// effect reading them runs again when they change. The window lets go of
// them as it loses the keyboard.
//
// While an OnClick runs, they are those its click was made with: held as
// the pointer went down on the element, none for a click by the keyboard
// or by assistive technology. A click with Shift or Cmd can do something
// else, as extending a choice:
//
//	row.OnClick(func() {
//		if ui.Current().Modifiers()&ui.Shift != 0 {
//			app.extendTo(item)
//			return
//		}
//		app.choose(item)
//	})
func (c *Context) Modifiers() Modifiers {
	readWindowValue(&c.e.modsSig)
	if c.e.clicking {
		return c.e.clickMods
	}
	return c.e.mods
}

// setMods notes the modifier keys an input event says are held.
//
//go:noinline
func (e *engine) setMods(m Modifiers) {
	if m != e.mods {
		e.mods = m
		e.changed(e.modsSig)
	}
}

// OnMenuPress runs fn as a press of the secondary button, or a
// Control-click on macOS, opens the context menu of the element or of one
// around it, before the menu is made, with where the press was in the
// window (as PointerEvent.Window): an editor puts its caret there unless
// the press is in its selection, so that the menu's commands act where
// the user clicked. The menu key and Shift+F10 open the menu without it.
func (el Element) OnMenuPress(fn func(at Point)) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		x := e.x(id)
		prev := x.more.menuPress
		x.moreOf().menuPress = func(target nodeID) {
			if prev != nil {
				prev(target)
			}
			fn(e.pointer)
		}
	}
	return el
}
