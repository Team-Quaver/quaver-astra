package ui

import "github.com/egoist/mygo/style"

// textAreaStyle is the look of a TextArea: a text input's, with room for
// a few lines.
var textAreaStyle = &lazyStyle{make: func() style.Attr { return style.Of(inputStyle.get(), style.MinHeight(80), style.MinWidth(160)) }}

// TextArea returns a field editing value over many lines, which wraps
// them at its width. It is a line high for each paragraph of its text,
// three lines at least, and its MinHeight; the text it wraps past that
// scrolls, keeping the caret in view, as does all of it past a Height or
// a MaxHeight. s.NoWrap keeps each line whole instead, as a list of URLs
// or a log wants: the text scrolls sideways too, by a touchpad, Shift and
// the wheel, or the caret, with a scroll bar along the bottom.
//
// It edits as a TextInput does, and more: Enter starts a new line, Up and
// Down move by lines as they wrap, Page Up and Page Down by what shows,
// Home and End to the ends of the line (Cmd+Left and Cmd+Right on macOS
// too), and Cmd+Up and Cmd+Down (Ctrl+Home and Ctrl+End elsewhere) to the
// ends of the text. A double press selects a word, a triple press a
// paragraph, and dragging after them goes on by words or paragraphs;
// dragging past its edges scrolls the text along.
// Cmd+Enter runs OnSubmit.
//
// A key typed lays out again the paragraph it changes alone. A text area
// given a height lays out the paragraphs in view and the caret's: the
// heights of the others are estimated until they show, and those far
// from the view give their layouts up, so that a text of many paragraphs
// opens, scrolls and is typed in as fast as a short one.
func TextArea(value *Signal[string]) *TextAreaElement {
	t := TextAreaBase(value)
	t.baseStyle(textAreaStyle.get())
	return t
}

// TextAreaBuffer returns a text area editing buf, as TextArea edits a
// string: for a long text the app keeps in a TextBuffer, which no edit
// copies whole. Give it a height: it lays out the paragraphs in view.
func TextAreaBuffer(buf *TextBuffer) *TextAreaElement {
	if buf == nil {
		panic("ui: TextAreaBuffer of a nil TextBuffer")
	}
	t := TextAreaBufferBase(buf)
	t.baseStyle(textAreaStyle.get())
	return t
}

// TextAreaBufferBase is TextAreaBase editing buf: a text area without a
// look, for a long text the app keeps in a TextBuffer.
func TextAreaBufferBase(buf *TextBuffer) *TextAreaElement {
	if buf == nil {
		panic("ui: TextAreaBufferBase of a nil TextBuffer")
	}
	c := here()
	el := c.add(kindBox).baseStyle(style.Cursor(style.CursorText), style.Disabled(style.Cursor(style.CursorDefault))).Role(RoleTextField)
	ed := newTextEdit(c.e, el.id, nil, buf, true)
	editMenu(el, ed)
	return &TextAreaElement{Element: el, ed: ed}
}

// TextAreaElement is a TextArea.
type TextAreaElement struct {
	Element
	ed *textEdit
}

// Composing reports whether an input method composes text in the area,
// as TextInputElement.Composing does for an input.
func (t *TextAreaElement) Composing() bool { return t.ed.isComposing() }

// Lines makes the text area as high as its text, wrapped at its width,
// from min lines up to max, past which it scrolls, as a message field
// grows with what is typed: ui.TextArea(draft).Lines(1, 8). Its
// Height, MinHeight and MaxHeight still bound it, the theme's MinHeight
// too: s.MinHeight(0) lets it be one line high. A max of 0 or less takes
// the bounds away.
func (t *TextAreaElement) Lines(min, max int) *TextAreaElement {
	ed := t.ed
	if !ed.alive() {
		return t
	}
	if max <= 0 {
		min, max = 0, 0
	}
	ed.lines = [2]int{min, max}
	ed.e.mark(ed.id, dirtyLayout)
	return t
}

// Placeholder shows v while the text area is empty, following it as
// TextInputElement.Placeholder does.
func (t *TextAreaElement) Placeholder[V StringValue](v V) *TextAreaElement {
	t.ed.bindPlaceholder(t.Element, v)
	return t
}

// OnSubmit runs fn when Cmd+Enter is pressed in the text area.
func (t *TextAreaElement) OnSubmit(fn func()) *TextAreaElement {
	t.ed.submit = fn
	return t
}

// OnTextKey has fn see a key pressed in the text area before it takes it,
// as TextInputElement.OnTextKey.
func (t *TextAreaElement) OnTextKey(fn func(TextKey) bool) *TextAreaElement {
	t.ed.onTextKey = fn
	return t
}

// TextSelection returns the selection, as TextInputElement.TextSelection.
func (t *TextAreaElement) TextSelection() (start, end int) { return t.ed.sel() }

// SetTextSelection selects the runes of the text from start to end, as
// TextInputElement.SetTextSelection.
func (t *TextAreaElement) SetTextSelection(start, end int) *TextAreaElement {
	t.ed.setSelection(start, end)
	return t
}

// ReplaceText puts s in place of the runes of the text from start to
// end, as an edit of the app's, a step of undo of its own, as
// TextInputElement.ReplaceText.
func (t *TextAreaElement) ReplaceText(start, end int, s string) *TextAreaElement {
	t.ed.replaceText(start, end, s)
	return t
}

// ReadOnly keeps the text from being changed while on is true: it can
// still be selected, copied and scrolled. It takes a bool, or a
// function, signal or memo giving one.
func (t *TextAreaElement) ReadOnly[V BoolValue](v V) *TextAreaElement {
	t.ed.setReadOnly(v)
	return t
}

// InputMethod sets whether the system's input methods compose text in
// the area while on is true, as they do by default, as
// TextInputElement.InputMethod.
func (t *TextAreaElement) InputMethod[V BoolValue](on V) *TextAreaElement {
	t.ed.setInputMethod(on)
	return t
}
