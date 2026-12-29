package ui

import (
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TextInputRange is a half-open range of UTF-16 code units, the units of
// the system's text services: a client converts them at its edge.
type TextInputRange = platform.TextRange

// TextInputSelection is the selection told to input methods. Reversed
// puts its caret at Range.Start. A client may keep more carets of its own.
// Its method:
//
//	Caret() int  where the caret is: Range.Start if Reversed, else Range.End
type TextInputSelection = platform.TextSelection

// TextInputClient is a text a widget of its own keeps, which the
// system's input methods read, type into and compose in: it owns the
// text, the selection, what is being composed, and its history. Its
// methods run on the main thread, as event handlers: batched and
// untracked.
//
// Ranges count UTF-16 code units of the text, what is composed included.
// TextForRange clamps the range asked for and returns the one it read.
// BoundsForRange returns a box relative to the element, and the range it
// covers, or false for text out of view; IndexForPoint takes a point
// relative to the element. A nil range to replace is what is being
// composed, if anything is, else the selection. SetMarkedText's selected
// range is within the new marked text. ReplaceText commits what was
// composed; UnmarkText leaves the text as it is, no longer composed.
type TextInputClient interface {
	TextForRange(TextInputRange) (string, TextInputRange)
	Selection() TextInputSelection
	MarkedRange() (TextInputRange, bool)
	ReplaceText(*TextInputRange, string)
	SetMarkedText(*TextInputRange, string, TextInputRange)
	UnmarkText()
	BoundsForRange(TextInputRange) (Rect, TextInputRange, bool)
	IndexForPoint(Point) (int, bool)
}

// TextInputSelectionSetter is a TextInputClient whose selection
// on-screen keyboards can move, as iOS's space bar held down does.
type TextInputSelectionSetter interface {
	SetTextSelection(TextInputRange)
}

// TextInputOptions is a TextInputClient that tells input methods more of
// itself.
type TextInputOptions interface {
	// NoInputMethod keeps input methods out: keys type the characters
	// of the keyboard's layout and nothing is composed, as Vim's normal
	// mode wants.
	NoInputMethod() bool
	// ReadOnly says the text cannot be edited, only read and selected.
	ReadOnly() bool
}

// UTF16Len returns how many UTF-16 code units s has.
func UTF16Len(s string) int { return platform.UTF16Len(s) }

// UTF16ByteOffset converts an offset in UTF-16 code units of s to its
// byte, rounding inside a surrogate pair down and clamping to s.
func UTF16ByteOffset(s string, index int) int { return platform.UTF16ByteOffset(s, max(0, index)) }

// TextInputClient connects the element to the system's input methods,
// with client keeping its text: it takes the focus, and what is typed
// and composed goes to client while it has it. Pair it with OnKey for the
// keys, OnPointer for the pointer and Draw to paint, as a code editor
// does. A client with a method PointerCursor(x, y float32) Cursor hears
// the pointer move over the element unpressed, at (x, y) in its box, and
// tells the cursor to show there, 0 for the element's own; over an
// element inside it that sets a cursor, that one shows.
// Context.Modifiers tells the keys held. One with a method Command(name
// string, run bool) bool takes the commands of the Edit menu while it has
// the focus, as a TextClient's does. On systems with PRIMARY selection,
// the selected range is shared automatically. Implement PrimarySelectionText()
// string to supply multiple selections or return empty for private text.
func (el Element) TextInputClient(client TextInputClient) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).flags |= flagTextInput | flagFocusable | flagClickable
		e.x(id).widget = &clientEditor{e: e, id: id, gen: e.n(id).gen, c: client}
		middlePaste = (*engine).pastePrimary
		if _, ok := client.(commander); ok {
			e.takeCommands()
		}
	}
	return el
}

// clientEditor is a TextInputClient as the engine's textEditor, and as
// the platform's client, in window DIPs.
type clientEditor struct {
	e   *engine
	id  nodeID
	gen uint32
	c   TextInputClient
}

// client returns the client while its element has the focus, and input
// methods may edit it.
func (a *clientEditor) client() TextInputClient {
	if !a.focused() || a.isReadOnly() {
		return nil
	}
	return a.c
}

// focusedClient returns the client while its element has the focus,
// read-only or not, for touch selection handles.
func (a *clientEditor) focusedClient() TextInputClient {
	if !a.focused() {
		return nil
	}
	return a.c
}

// isReadOnly reports whether the client cannot be edited.
func (a *clientEditor) isReadOnly() bool {
	if o, ok := a.c.(TextInputOptions); ok {
		var ro bool
		a.e.handle(func() { ro = o.ReadOnly() })
		return ro
	}
	if ro, ok := a.c.(interface{ isReadOnly() bool }); ok {
		return ro.isReadOnly()
	}
	return false
}

// focused reports whether the client's element has the focus, read-only
// or not: a read-only client still copies and selects all (commander).
func (a *clientEditor) focused() bool {
	e := a.e
	return !e.closed && e.focused == a.id && e.n(a.id).gen == a.gen && e.n(a.id).flags&(flagRemoved|flagDisabled) == 0
}

func (a *clientEditor) canPastePrimary(at Point) bool {
	e := a.e
	if e.closed || e.n(a.id).gen != a.gen || e.n(a.id).flags&(flagRemoved|flagDisabled) != 0 {
		return false
	}
	if o, ok := a.c.(TextInputOptions); ok && o.ReadOnly() {
		return false
	}
	// Only where the client shows the text cursor, if it tells one: not
	// over a code editor's gutter or scroll bars, a link or a check box.
	switch a.pointerOver(at.X, at.Y) {
	case 0, style.CursorText, style.CursorVerticalText:
	default:
		return false
	}
	_, ok := a.c.IndexForPoint(at)
	return ok
}

func (a *clientEditor) pastePrimary(at Point, text string) {
	e := a.e
	if e.closed || e.n(a.id).gen != a.gen || e.n(a.id).flags&(flagRemoved|flagDisabled) != 0 {
		return
	}
	if o, ok := a.c.(TextInputOptions); ok && o.ReadOnly() {
		return
	}
	if _, marked := a.c.MarkedRange(); marked {
		a.c.UnmarkText()
	}
	idx, ok := a.c.IndexForPoint(at)
	if !ok {
		return
	}
	r := TextInputRange{Start: idx, End: idx}
	a.c.ReplaceText(&r, text)
}

// pointerOver asks the client for the cursor where the pointer is, if it
// tells one (PointerCursor).
func (a *clientEditor) pointerOver(x, y float32) style.CursorShape {
	if pc, ok := a.c.(interface {
		PointerCursor(x, y float32) style.CursorShape
	}); ok {
		return pc.PointerCursor(x, y)
	}
	return 0
}

// viewer returns the element the client is a part of, as a diff viewer
// that of its sides (ui/editor), 0 for none: a context menu given to that
// one replaces the client's, as it does on an editor of its own.
func (a *clientEditor) viewer() nodeID {
	if v, ok := a.c.(interface{ Viewer() Element }); ok {
		return v.Viewer().node()
	}
	return 0
}

// The textEditor methods, for text typed as events (a Tester's Type, and
// platforms without clients). The surface's watchers already saw them.

func (a *clientEditor) insert(s string, replace bool, from, to int) {
	c := a.client()
	if c == nil {
		return
	}
	a.e.mark(a.id, dirtyAccess)
	if replace {
		r := TextInputRange{Start: from, End: to}
		c.ReplaceText(&r, s)
		return
	}
	c.ReplaceText(nil, s)
}

func (a *clientEditor) compose(s string, caret int, replace bool, from, to int) {
	c := a.client()
	if c == nil {
		return
	}
	a.e.mark(a.id, dirtyAccess)
	n := UTF16Len(s)
	sel := TextInputRange{Start: max(0, min(caret, n)), End: max(0, min(caret, n))}
	if replace {
		r := TextInputRange{Start: from, End: to}
		c.SetMarkedText(&r, s, sel)
		return
	}
	c.SetMarkedText(nil, s, sel)
}

func (a *clientEditor) blur() { a.finishComposition() }

// finishComposition keeps what is composed as the client's text, reporting
// whether a composition was active.
func (a *clientEditor) finishComposition() bool {
	if a.e.n(a.id).gen != a.gen {
		return false
	}
	if _, marked := a.c.MarkedRange(); !marked {
		return false
	}
	a.e.handle(a.c.UnmarkText)
	a.e.mark(a.id, dirtyAccess)
	a.e.wake()
	return true
}

func (a *clientEditor) inputState() platform.TextInputState {
	st := platform.TextInputState{Active: true, Client: a, Traits: platform.TextTraits{Multiline: true}}
	if o, ok := a.c.(TextInputOptions); ok {
		st.NoInputMethod = o.NoInputMethod()
		if o.ReadOnly() {
			return platform.TextInputState{}
		}
	}
	sel := a.c.Selection()
	if b, _, ok := a.c.BoundsForRange(TextInputRange{Start: sel.Caret(), End: sel.Caret()}); ok {
		r := a.e.absRect(a.id)
		st.Caret = rectF(a.e.posedRect(a.id, Rect{r.X + b.X, r.Y + b.Y, max(b.W, 1), b.H}))
	}
	return st
}

// changed shows what the client changed: the text input's state follows,
// from the layout of what changed (settle).
func (a *clientEditor) changed() {
	a.e.mark(a.id, dirtyAccess)
	a.e.wake()
	a.settle()
	a.e.updateTextInput()
}

// describe tells assistive technology the client's text, selection (in
// runes, converted from the client's UTF-16 code units) and read-only
// state while assistive technology is reading the window. An element
// that describes its own text (Element.AccessText), as ui/editor slices
// a very large text to the lines in view, keeps only the read-only
// state.
func (a *clientEditor) describe(an *platform.AccessNode) {
	if a.c == nil || a.e.n(a.id).gen != a.gen {
		return
	}
	if x := a.e.ext[a.id]; x != nil && x.acc.access != nil {
		readOnly := false
		if o, ok := a.c.(TextInputOptions); ok {
			a.e.handle(func() { readOnly = o.ReadOnly() })
		}
		if readOnly {
			an.States |= platform.AccessReadOnly
		}
		return
	}
	const maxInt = int(^uint(0) >> 1)
	var (
		text     string
		got      TextInputRange
		sel      TextInputSelection
		readOnly bool
	)
	a.e.handle(func() {
		text, got = a.c.TextForRange(TextInputRange{Start: 0, End: maxInt})
		sel = a.c.Selection()
		if o, ok := a.c.(TextInputOptions); ok {
			readOnly = o.ReadOnly()
		}
	})
	an.Value = text
	got = platform.NormalizeTextRange(got)
	r := platform.NormalizeTextRange(sel.Range)
	startOff := UTF16ByteOffset(text, r.Start-got.Start)
	endOff := UTF16ByteOffset(text, r.End-got.Start)
	an.SelStart = utf8.RuneCountInString(text[:startOff])
	an.SelEnd = an.SelStart + utf8.RuneCountInString(text[startOff:endOff])
	if readOnly {
		an.States |= platform.AccessReadOnly
	}
}

// The platform's client methods, in window DIPs.

func (a *clientEditor) TextForRange(r platform.TextRange) (string, platform.TextRange) {
	if c := a.client(); c != nil {
		var s string
		var got TextInputRange
		a.e.handle(func() { s, got = c.TextForRange(platform.NormalizeTextRange(r)) })
		return s, got
	}
	return "", platform.TextRange{}
}

func (a *clientEditor) Selection() platform.TextSelection {
	return a.selectionOf(a.client())
}

func (a *clientEditor) selectionOf(c TextInputClient) platform.TextSelection {
	if c != nil {
		var s TextInputSelection
		a.e.handle(func() { s = c.Selection() })
		s.Range = platform.NormalizeTextRange(s.Range)
		return s
	}
	return platform.TextSelection{}
}

func (a *clientEditor) MarkedRange() (platform.TextRange, bool) {
	if c := a.client(); c != nil {
		var r TextInputRange
		var ok bool
		a.e.handle(func() { r, ok = c.MarkedRange() })
		return platform.NormalizeTextRange(r), ok
	}
	return platform.TextRange{}, false
}

func (a *clientEditor) ReplaceText(r *platform.TextRange, s string) {
	// ReplaceText commits what was composed: the composition ends first,
	// as the platforms' events end it.
	if c := a.client(); c != nil && observeClientEdit(a, InputCompose, "", 0, true) && observeClientEdit(a, InputText, s, 0, false) {
		a.e.handle(func() { c.ReplaceText(r, s) })
		a.changed()
	}
}

func (a *clientEditor) SetMarkedText(r *platform.TextRange, s string, selected platform.TextRange) {
	if c := a.client(); c != nil && observeClientEdit(a, InputCompose, s, selected.End, s == "" && r == nil) {
		a.e.handle(func() { c.SetMarkedText(r, s, selected) })
		a.changed()
	}
}

func (a *clientEditor) UnmarkText() {
	if c := a.client(); c != nil && observeClientEdit(a, InputCompose, "", 0, true) {
		a.e.handle(c.UnmarkText)
		a.changed()
	}
}

// observeClientEdit sees what the native text client is about to apply, and
// reports whether the client can still take it after the observers.
func observeClientEdit(a *clientEditor, kind InputKind, s string, caret int, needsMark bool) bool {
	st, _ := a.e.inputs.(*inputState)
	if st == nil || st.observing == 0 {
		return true
	}
	if ro, ok := a.c.(interface{ isReadOnly() bool }); ok && ro.isReadOnly() {
		return true
	}
	if needsMark {
		// A client may still have a zero-length mark after the input
		// method emptied it. Its end has already been seen.
		if r, ok := a.MarkedRange(); !ok || r.Start == r.End {
			return true
		}
	}
	st.observeText(a.id, InputEvent{Kind: kind, Text: s, Caret: utf8.RuneCountInString(s[:UTF16ByteOffset(s, caret)])})
	return a.client() != nil
}

// BoundsForRange and IndexForPoint are in the window's DIPs, which the
// content's zoom scales (Context.SetZoom).
func (a *clientEditor) BoundsForRange(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	b, got, ok := a.bounds(r)
	return a.e.toWindow(b), got, ok
}

func (a *clientEditor) IndexForPoint(x, y float64) (int, bool) {
	if a.e.zoomed() {
		z := float64(a.e.zoom.z)
		x, y = x/z, y/z
	}
	return a.index(x, y)
}

// settle lays out what changed since the last frame before the platform
// is told or asks where the text is. An input method asks where it
// composes as soon as it marked text, before the frame that lays the
// marked text out: an element whose size follows its text, as a field
// that widens as it is typed in, would answer from the box it had before,
// the caret outside it, and the input method would put its candidates at
// the screen's corner. The state the edit's changed tells the platform
// (its Caret, which phones' hosts read) comes from that layout too.
func (a *clientEditor) settle() {
	e := a.e
	if e.inFrame || e.closed || e.closing || e.laidW <= 0 || e.laidH <= 0 || !e.needsLayout() {
		return
	}
	defer e.ctx.enter()()
	e.layout()
}

// bounds is BoundsForRange in the content's DIPs, where the poses of the
// element and its ancestors show the range.
func (a *clientEditor) bounds(r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	return a.boundsOf(a.client(), r)
}

func (a *clientEditor) boundsOf(c TextInputClient, r platform.TextRange) (platform.RectF, platform.TextRange, bool) {
	if c != nil {
		a.settle()
		var b Rect
		var got TextInputRange
		var ok bool
		a.e.handle(func() { b, got, ok = c.BoundsForRange(r) })
		box := a.e.absRect(a.id)
		return rectF(a.e.posedRect(a.id, Rect{box.X + b.X, box.Y + b.Y, b.W, b.H})), got, ok
	}
	return platform.RectF{}, platform.TextRange{}, false
}

// index is IndexForPoint in the content's DIPs, under the poses of the
// element and its ancestors: none where a pose collapses it.
func (a *clientEditor) index(x, y float64) (int, bool) {
	return a.indexOf(a.client(), x, y)
}

func (a *clientEditor) indexOf(c TextInputClient, x, y float64) (int, bool) {
	if c != nil {
		a.settle()
		p, shows := a.e.unposed(a.id, Point{float32(x), float32(y)})
		if !shows {
			return 0, false
		}
		x, y = float64(p.X), float64(p.Y)
		box := a.e.absRect(a.id)
		var i int
		var ok bool
		a.e.handle(func() { i, ok = c.IndexForPoint(Point{float32(x) - box.X, float32(y) - box.Y}) })
		return i, ok
	}
	return 0, false
}

// SetTextSelection moves the selection of a client that can, as an
// on-screen keyboard's cursor does.
func (a *clientEditor) SetTextSelection(r platform.TextRange) {
	a.setSelectionOf(a.client(), r)
}

func (a *clientEditor) setSelectionOf(c TextInputClient, r platform.TextRange) bool {
	if c != nil {
		if set, ok := c.(TextInputSelectionSetter); ok {
			a.e.handle(func() { set.SetTextSelection(platform.NormalizeTextRange(r)) })
			a.changed()
			return true
		}
	}
	return false
}

// accessEdit does what assistive technology asks of the client's text,
// as of a text input's: replace what it was told of it (AccessSetValue),
// type over the selection (AccessInsertText), or select a range of it
// (AccessSelectText) where the client moves its selection.
func (a *clientEditor) accessEdit(ev platform.SurfaceEvent) {
	c := a.client()
	if c == nil {
		return
	}
	switch ev.Action {
	case platform.AccessSetValue:
		if _, marked := c.MarkedRange(); marked {
			// AccessText tells the text without what is composed.
			c.UnmarkText()
		}
		value, start := a.told()
		text, r := c.TextForRange(TextInputRange{Start: start, End: start + UTF16Len(value)})
		if start == 0 && (value == "" || text != value) {
			// It tells something else than its text, or nothing.
			_, r = c.TextForRange(TextInputRange{End: int(^uint(0) >> 1)})
		}
		c.ReplaceText(&r, ev.Text)
	case platform.AccessInsertText:
		c.ReplaceText(nil, ev.Text)
	case platform.AccessSelectText:
		set, ok := c.(TextInputSelectionSetter)
		if !ok {
			return
		}
		value, start := a.told()
		unit := func(i int) int { return start + UTF16Len(value[:runeOffset(value, max(0, i))]) }
		set.SetTextSelection(TextInputRange{Start: unit(ev.From), End: unit(ev.To)})
	}
	a.changed()
}

// told returns the text assistive technology is told of the client's, all
// of it or the part AccessText tells, and where it starts in the
// client's, in UTF-16 code units.
func (a *clientEditor) told() (value string, start int) {
	var an platform.AccessNode
	a.describe(&an)
	if x := a.e.ext[a.id]; x != nil && x.acc.access != nil {
		x.acc.access(&an)
	}
	return an.Value, an.ValueStart
}
