package ui

// MaxLength keeps the user from making the input's text longer than n,
// counted as HTML's maxlength counts it, in UTF-16 code units: text
// typed, pasted or committed by an input method is cut to what
// fits at the caret, and replacing a selection takes what fits in its
// place. A value the app sets is not cut. n <= 0 means no limit.
func (t *TextInputElement) MaxLength(n int) *TextInputElement {
	t.ed.maxLen = n
	return t
}

// MaxLength keeps the user from making the area's text longer than n,
// as TextInputElement.MaxLength does, a newline counting as one.
func (t *TextAreaElement) MaxLength(n int) *TextAreaElement {
	t.ed.maxLen = n
	return t
}

// OnPaste has fn see a paste into the input, by Cmd+V, Ctrl+V or the
// Edit menu's Paste, before it is inserted: text is the clipboard's
// text, empty when it holds none, as with an image, which fn reads with
// Context.Clipboard. fn reports whether it took the paste; a paste taken
// changes nothing, its selection and undo history included, as when a
// web page prevents a paste's default and attaches a file instead. With
// fn, Paste is on in the Edit menu whatever the clipboard holds.
func (t *TextInputElement) OnPaste(fn func(text string) bool) *TextInputElement {
	t.ed.onPaste = fn
	return t
}

// OnPaste has fn see a paste into the area before it is inserted, as
// TextInputElement.OnPaste does: a chat's composer attaches an image
// pasted, and inserts a link to it with SetTextSelection and the text it
// sets.
func (t *TextAreaElement) OnPaste(fn func(text string) bool) *TextAreaElement {
	t.ed.onPaste = fn
	return t
}

// fit returns what of s the user may put in place of the runes from a to
// b under MaxLength: as much as fits, in UTF-16 units, without splitting
// a surrogate pair, as a browser cuts a paste.
func (ed *textEdit) fit(a, b int, s string) string {
	d := ed.doc
	room := ed.maxLen - d.UTF16(d.Len()) + d.UTF16(ed.byteOf(b)) - d.UTF16(ed.byteOf(a))
	if room <= 0 {
		return ""
	}
	return s[:UTF16ByteOffset(s, room)]
}
