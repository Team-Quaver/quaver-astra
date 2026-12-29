package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textEditor is a widget that input methods type into.
type textEditor interface {
	// insert replaces the selection, or the runes from to to, with s.
	insert(s string, replace bool, from, to int)
	// compose shows s as the text being composed, its caret at caret.
	compose(s string, caret int, replace bool, from, to int)
	inputState() platform.TextInputState
	// blur ends what is composed as the editor loses the focus.
	blur()
}

// textEvent types text into the focused editor.
func (e *engine) textEvent(ev platform.SurfaceEvent) {
	if ed := e.editor(); ed != nil {
		e.handle(func() { ed.insert(ev.Text, ev.Replace, ev.From, ev.To) })
	}
}

// compositionEvent shows what an input method composes in the focused
// editor, and reports whether it took it: the input method gives up one
// left (macOS), rather than compose the next key with it.
func (e *engine) compositionEvent(ev platform.SurfaceEvent) bool {
	ed := e.editor()
	if ed == nil || e.unfocused && ev.Text != "" {
		// No composition starts in a window without the keyboard,
		// where text still comes, as the Character Viewer's.
		return false
	}
	if c, ok := ed.(textClient); ok && ev.Text != "" {
		if r, ok := c.tc.(compositionRefuser); ok {
			var refused bool
			e.handle(func() { refused = r.RefusesComposition() })
			if refused {
				return false
			}
		}
	}
	e.handle(func() { ed.compose(ev.Text, ev.Caret, ev.Replace, ev.From, ev.To) })
	return true
}

func (e *engine) editor() textEditor {
	if e.focused == 0 {
		return nil
	}
	x := e.ext[e.focused]
	if x == nil {
		return nil
	}
	ed, _ := x.widget.(textEditor)
	return ed
}

// updateTextInput tells the input method where the focused editor is:
// nowhere while the window does not have the keyboard.
func (e *engine) updateTextInput() {
	ed := e.editor()
	if ed == nil || e.unfocused || e.spatial != nil && e.spatial.held() {
		if e.textInput != 0 {
			e.textInput = 0
			e.tellTextInput(platform.TextInputState{})
		}
		return
	}
	if e.textInput != e.focused {
		// The input took the focus: its caret shows, and blinks.
		e.textInput = e.focused
		if f, ok := ed.(interface{ focusIn() }); ok {
			f.focusIn()
		}
	}
	state := ed.inputState()
	if state.Active && e.touch != nil {
		state.ShowKeyboard += e.touch.keyboardShows()
	}
	e.tellTextInput(e.windowInput(state))
	e.updatePrimary(ed, state)
}

// tellTextInput gives the platform the input method's state when it
// changed: a frame that left it as it was asks the host for nothing, as
// IMM32's calls cost syscalls each on Windows.
func (e *engine) tellTextInput(t platform.TextInputState) {
	if e.sentInputSet && t == e.sentInput {
		return
	}
	e.sentInput, e.sentInputSet = t, true
	e.host.setTextInput(t)
}

// inputStyle is the look of text inputs and text areas.
var inputStyle = &lazyStyle{make: func() style.Attr {
	return style.Of(
		style.Padding(6, 10), style.MinHeight(28), style.MinWidth(80), themedRadius(6), style.Overflow(style.Clip),
		style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Cursor(style.CursorText),
		style.Hover(style.BorderColor(style.Palette.BorderStrong)),
		style.Focused(style.BorderColor(style.Palette.Accent)),
		style.Invalid(style.BorderColor(style.Palette.Danger)),
		style.Disabled(style.Cursor(style.CursorDefault)),
	)
}}

// TextInput returns a one-line text field editing value. It keeps the
// caret, the selection and its history of edits itself: typing sets
// value, and a value the app sets replaces the text and its history.
//
// Keys move the caret by characters, words (Option on macOS, Control
// elsewhere) and to the ends; Shift selects; Cmd+A, C, X, V, Z and
// Shift+Cmd+Z select all, copy, cut, paste, undo and redo, as the Edit
// menu's commands do while it has the focus. Its context menu has the
// editing commands of the platform's text fields; ContextMenu replaces
// it, and Menu.EditItems puts them in one's own. Input methods compose
// in it as in the system's text fields, reading the whole text and
// where each part of it shows; its caret blinks while the window has the
// keyboard.
func TextInput(value *Signal[string]) *TextInputElement {
	t := TextInputBase(value)
	t.baseStyle(inputStyle.get())
	return t
}

// TextInputBuffer returns a one-line text field editing buf, as TextInput
// edits a string: for a text the app keeps in a TextBuffer.
func TextInputBuffer(buf *TextBuffer) *TextInputElement {
	if buf == nil {
		panic("ui: TextInputBuffer of a nil TextBuffer")
	}
	t := TextInputBufferBase(buf)
	t.baseStyle(inputStyle.get())
	return t
}

// TextInputBufferBase is TextInputBase editing buf: a one-line text field
// without a look, for a text the app keeps in a TextBuffer.
func TextInputBufferBase(buf *TextBuffer) *TextInputElement {
	if buf == nil {
		panic("ui: TextInputBufferBase of a nil TextBuffer")
	}
	c := here()
	el := c.add(kindBox).baseStyle(style.Cursor(style.CursorText), style.Disabled(style.Cursor(style.CursorDefault))).Role(RoleTextField)
	ed := newTextEdit(c.e, el.id, nil, buf, false)
	editMenu(el, ed)
	return &TextInputElement{Element: el, ed: ed}
}

// editMenu gives a text input its context menu of editing commands.
func editMenu(el Element, ed *textEdit) {
	el.ContextMenu(func(m *Menu) { m.EditItems() })
	x := ed.e.x(ed.id)
	open := x.more.onMenu
	x.moreOf().onMenu = func(p Point, keys bool) {
		ed.menuAt(p, keys)
		open(p, keys)
	}
}

// TextInputElement is a TextInput.
type TextInputElement struct {
	Element
	ed *textEdit
}

// Placeholder shows v while the input is empty. Given a function, signal
// or memo, it follows it, as a placeholder in the app's language. The
// last call says what shows: an earlier one, as a SearchField's own
// Search, no longer does as its value changes.
//
//	ui.TextInput(name).Placeholder(func() string { return msgs().YourName() })
func (t *TextInputElement) Placeholder[V StringValue](v V) *TextInputElement {
	t.ed.bindPlaceholder(t.Element, v)
	return t
}

// OnSubmit runs fn when Enter is pressed in the input.
func (t *TextInputElement) OnSubmit(fn func()) *TextInputElement {
	t.ed.submit = fn
	return t
}

// OnTextKey has fn see a key pressed in the input before the input takes
// it, with the text typed before it in place, as AppKit's
// doCommandBySelector and a web page's keydown on a text field do: Enter
// that sends a message, Up that edits the last one, Tab that accepts a
// completion, Escape that cancels. fn reports whether it took the key;
// one taken changes nothing but what fn does: a text area inserts no
// newline, a one-line input does not submit, Tab does not move the
// focus. One left goes on as it would without fn.
//
// fn sees the keys that type no text: those with Cmd or Ctrl, and Enter,
// Tab, Escape, Backspace, Delete, Insert, the arrows and the other keys
// that move the caret. While an input method composes, its keys are its
// own. A chat's composer sends with Enter, and breaks the line with
// Shift+Enter:
//
//	ui.TextArea(draft).OnTextKey(func(k ui.TextKey) bool {
//		if k.Key != ui.KeyEnter || k.Mods != 0 {
//			return false
//		}
//		send(k.Text())
//		k.SetText("")
//		return true
//	})
func (t *TextInputElement) OnTextKey(fn func(TextKey) bool) *TextInputElement {
	t.ed.onTextKey = fn
	return t
}

// TextSelection returns the selection, as runes of the text from start
// to end, the caret where they are equal: as the app reads it to complete
// the word being typed. It reads no signal.
func (t *TextInputElement) TextSelection() (start, end int) { return t.ed.sel() }

// SetTextSelection selects the runes of the text from start to end, or
// puts the caret at start when they are equal, and scrolls it into view:
// the caret after a word the app completed.
func (t *TextInputElement) SetTextSelection(start, end int) *TextInputElement {
	t.ed.setSelection(start, end)
	return t
}

// ReplaceText puts s in place of the runes of the text from start to
// end, as an edit of the app's, a step of undo of its own: Undo brings
// back the text the user had, and Redo s again. A command that writes a
// message replaces all of it, from 0 to math.MaxInt; a completion, the
// word before the caret; an OnPaste that reads an image, the selection
// with a link to it. The offsets are kept within the text, as
// SetTextSelection's. Setting the value instead takes the new text into
// the last step, which suits a reformat of what the user typed, not a
// text that replaces it. As a paste does, it puts the caret after s, and
// a one-line input takes line breaks as spaces; MaxLength does not cut
// it, as it does not cut a value the app sets. It does nothing when the
// runes are s already.
func (t *TextInputElement) ReplaceText(start, end int, s string) *TextInputElement {
	t.ed.replaceText(start, end, s)
	return t
}

// Composing reports whether an input method composes text in the input,
// as Pinyin before a candidate is chosen: its value holds the text once
// composed, or once the focus leaves, which commits it as it is before
// the element's OnFocus(false) and the OnClick of a button that took the
// focus run. Keys typed meanwhile are the input method's, as Enter
// choosing a candidate: they submit nothing and press no shortcut. A
// binding, memo or effect reading it runs again as composing starts or
// ends.
func (t *TextInputElement) Composing() bool { return t.ed.isComposing() }

// isComposing reports whether an input method composes, tracked.
func (ed *textEdit) isComposing() bool {
	readChanges(&ed.composeSig)
	return ed.composing != ""
}

// ReadOnly keeps the text from being changed while on is true: it can
// still be selected and copied. It takes a bool, or a function, signal or
// memo giving one.
func (t *TextInputElement) ReadOnly[V BoolValue](v V) *TextInputElement {
	t.ed.setReadOnly(v)
	return t
}

// InputMethod sets whether the system's input methods compose text in
// the input while on is true, as they do by default. Turned off, keys
// type the characters of the keyboard's layout and nothing is composed,
// as a field that a security key types a one-time code into wants with
// a Chinese input method on; turning it off while composing drops what
// was composed. It takes a bool, or a function, signal or memo giving
// one. Browsers, which cannot turn input methods off, and iOS and
// Android ignore it: input methods compose there still.
func (t *TextInputElement) InputMethod[V BoolValue](on V) *TextInputElement {
	t.ed.setInputMethod(on)
	return t
}

// setInputMethod binds whether input methods compose in the input
// (InputMethod). Turned off, what was composing is dropped, as the
// backends drop marked text, and a frame tells the platform.
func (ed *textEdit) setInputMethod[V BoolValue](v V) {
	bindBool(v, func(on bool) {
		if !ed.alive() || ed.noInputMethod == !on {
			return
		}
		ed.noInputMethod = !on
		if !on && ed.composing != "" {
			ed.setComposing("")
			ed.composeAt, ed.composeSel = 0, TextInputRange{}
			if !ed.txStep {
				// Given up having changed nothing: no step.
				ed.tx = false
			}
			ed.changed()
			return
		}
		ed.e.mark(ed.id, dirtyPaint)
	})
}

// Password hides what the input holds while v is true: it shows a bullet
// for each character, copies and cuts nothing, tells input methods and
// assistive technology none of its text (which sees a password field)
// and moves by words over all of it. v is a bool, or a function, signal
// or memo giving one, as a field's eye button shows the text again:
//
//	show := ui.NewSignal(false)
//	ui.TextInput(pin).Password(func() bool { return !show.Get() }).Label("Password")
//	ui.Toggle(show, "Show")
//
// A text area takes no Password: only one line hides its text, as on
// every platform.
func (t *TextInputElement) Password[V BoolValue](v V) *TextInputElement {
	if !t.ed.multi {
		t.ed.setPassword(v)
	}
	return t
}

// setPassword binds whether the text shows as bullets, kept from being
// copied and read (Password).
func (ed *textEdit) setPassword[V BoolValue](v V) {
	bindBool(v, func(on bool) {
		if !ed.alive() {
			return
		}
		if ed.password == on {
			return
		}
		ed.password = on
		ed.setComposing("")
		for k := range ed.paras {
			// Bullets in place of the text, or the text again.
			ed.paras[k].ok = false
		}
		ed.changed()
	})
}

// Search tells assistive technology that the input is for searching, as
// ARIA's searchbox, for a field of your own drawn with its own icon and
// clear button; SearchField is one already.
func (t *TextInputElement) Search() *TextInputElement {
	if !t.ed.alive() {
		return t
	}
	t.ed.search = true
	t.ed.e.mark(t.ed.id, dirtyAccess)
	return t
}

// AutoComplete is what the suggestions of a text input complete as the
// user types, which assistive technology tells with the field, as ARIA's
// aria-autocomplete. Its method:
//
//	String() string  the value of aria-autocomplete it is, "" for AutoCompleteNone
type AutoComplete = platform.AccessAutoComplete

// The kinds of AutoComplete.
const (
	// AutoCompleteNone suggests nothing.
	AutoCompleteNone = platform.AutoCompleteNone
	// AutoCompleteInline completes the text in place: the rest of the
	// value the input guesses is inserted after the caret, selected.
	AutoCompleteInline = platform.AutoCompleteInline
	// AutoCompleteList shows a popup of the values that complete what was
	// typed, as the options of a Combobox or an Autocomplete.
	AutoCompleteList = platform.AutoCompleteList
	// AutoCompleteBoth shows the popup, and completes the text in place
	// with the option the arrows are on.
	AutoCompleteBoth = platform.AutoCompleteBoth
)

// AutoComplete tells assistive technology what the suggestions of an
// input of your own complete as the user types: AutoCompleteList for a
// popup of the values matching what was typed, which screen readers
// announce with the field so that the user knows to look there. It only
// tells it: the view shows the suggestions itself. Combobox,
// Autocomplete and TokenField tell AutoCompleteList themselves.
func (t *TextInputElement) AutoComplete(kind AutoComplete) *TextInputElement {
	if !t.ed.alive() {
		return t
	}
	t.ed.complete = kind
	t.ed.e.mark(t.ed.id, dirtyAccess)
	return t
}

// bindPlaceholder shows v in el's empty input, following it.
func (ed *textEdit) bindPlaceholder[V StringValue](el Element, v V) {
	bindLastPlaceholder(el, v, ed.setPlaceholder)
}

// bindLastPlaceholder binds v to set, el's placeholder, until a later
// call binds another: the last Placeholder call says what shows, as the
// last Label call names an element, so that an earlier one's binding, as
// a search field's own Search, writes nothing as the language changes.
func bindLastPlaceholder[V StringValue](el Element, v V, set func(string)) {
	id := el.node()
	if id == 0 {
		return
	}
	e := el.c.e
	x := e.x(id)
	x.accOf().placeholderBy++
	by := x.acc.placeholderBy
	bindString(v, func(s string) {
		if el.node() != 0 && e.x(id).acc.placeholderBy == by {
			set(s)
		}
	})
}

// setPlaceholder shows s in the empty input, and names it.
func (ed *textEdit) setPlaceholder(s string) {
	// The name the last placeholder gave, not one the app gave, follows.
	if x := ed.e.x(ed.id); !x.named {
		x.label = s
	}
	ed.placeholder = s
	bits := dirtyPaint | dirtyAccess
	if !ed.multi {
		bits |= dirtyLayout // its line may be taller (measureContent)
	}
	ed.e.mark(ed.id, bits)
}

// isReadOnly reports whether the text cannot be changed, which leaves the
// Edit menu's commands it declines to the shortcuts (commandShortcut).
func (ed *textEdit) isReadOnly() bool { return ed.readOnly }

// setReadOnly binds whether the text can be changed.
func (ed *textEdit) setReadOnly[V BoolValue](v V) {
	bindBool(v, func(on bool) {
		if !ed.alive() {
			return
		}
		if ed.readOnly == on {
			return
		}
		ed.readOnly = on
		ed.e.mark(ed.id, dirtyPaint|dirtyAccess)
		// A read-only input shows no caret, and wakes no frames to
		// blink one; one editable again blinks, if it has the focus.
		if on {
			ed.e.stopBlink(ed.id)
		} else {
			ed.blink()
		}
	})
}
