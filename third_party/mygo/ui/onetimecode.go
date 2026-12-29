package ui

import (
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// codeHooks make a text input's editor a OneTimeCodeInput's: what it
// takes of what is typed, where its runes show, and its size. They are
// functions, set by OneTimeCodeInput, so that apps without one link none
// of it.
type codeHooks struct {
	// accept returns what of s the code takes in place of the runes from
	// a to b, and whether it takes any.
	accept func(a, b int, s string) (int, int, string, bool)
	// edited runs after an edit.
	edited func()
	// box returns the box rune i shows in, in the content box; past the
	// last box, a box of no width after it.
	box func(i int) Rect
	// index returns the box at x in the content box.
	index func(x float32) int
	// measure sizes the boxes.
	measure func(maxW, maxH float32) (float32, float32)
}

// codeStyle is the look of a OneTimeCodeInput: the room between its
// boxes, their corners and borders, and its digits. The element itself
// draws no background or border: each box does, in its colors.
var codeStyle = &lazyStyle{make: func() style.Attr {
	return style.Of(
		style.Gap(8), style.Radius(8), style.FontSize(20), style.Cursor(style.CursorText), style.NoShrink(true),
		style.BorderColor(style.Palette.Border),
		style.Hover(style.BorderColor(style.Palette.BorderStrong)),
		style.Invalid(style.BorderColor(style.Palette.Danger)),
		style.Disabled(style.Cursor(style.CursorDefault)),
	)
}}

// OneTimeCodeElement is a OneTimeCodeInput.
type OneTimeCodeElement struct {
	Element
	code *codeInput
}

// codeInput is the state of a OneTimeCodeInput.
type codeInput struct {
	e  *engine
	id nodeID
	ed *textEdit
	// n is how many boxes there are, and groups how many of them each
	// group holds, none for one group.
	n      int
	groups []int
	// take maps a rune typed to the one the code holds, and reports
	// whether it takes it; alnum says it is the letters and digits'.
	take  func(r rune) (rune, bool)
	alnum bool
	// complete runs as an edit fills the code (OnComplete); was is how
	// many runes it held before the edit, and whole says the edit put in
	// a code of its own.
	complete func(code string)
	pending  bool
	was      int
	whole    bool
	locale   string
	// glyphs are the characters laid out in glyphStyle, in the text
	// system's generation glyphGen, kept.
	glyphs     map[rune]*text.Layout
	glyphStyle text.Style
	glyphGen   uint64
}

// OneTimeCodeInput returns a field of boxes for a one-time code, as a
// sign-in, two-factor or email-verification screen asks for: six boxes
// of a digit each by default, editing value. The boxes are one text
// field: typing fills them from the left and moves to the next, Backspace
// deletes the character before the caret, the arrows move from box to
// box, and a click goes to a box. Typing over a box that holds a
// character replaces it. A paste fills them all, without spaces, dashes
// or other characters the code does not take; so does the system's
// autofill, as a code from a message on a phone (AutofillOneTimeCode),
// and a code as long as the field typed or pasted anywhere replaces the
// whole value. Input methods compose in the box at the caret.
//
// OnComplete runs as the last box fills. The boxes stay left to right in
// a right-to-left window, as codes are read. Name it with Label; while
// it has none, assistive technology reads it as "6-digit code", which it
// also reads while it is empty.
//
//	ui.OneTimeCodeInput(code).Label("Verification code").
//		OnComplete(func(code string) { verify(code) })
func OneTimeCodeInput(value *Signal[string]) *OneTimeCodeElement {
	c := cur()
	e := c.e
	el := c.add(kindBox).Role(RoleTextField)
	el.baseStyle(codeStyle.get())
	el.Direction(LeftToRight)
	el.FocusRing(false)
	ed := newTextEdit(e, el.id, value, nil, false)
	editMenu(el, ed)
	o := &codeInput{e: e, id: el.id, ed: ed, n: 6, take: digitRune}
	ed.maxLen = o.n
	ed.traits.Keyboard = KeyboardNumber
	ed.traits.Autofill = AutofillOneTimeCode
	ed.traits.Autocorrect = platform.AutocorrectOff
	ed.traits.Capitalize = CapitalizeNone
	ed.code = &codeHooks{accept: o.accept, edited: o.edited, box: o.box, index: o.index, measure: o.measure}
	x := e.x(el.id)
	x.moreOf().draw = o.draw
	x.moreOf().onTabIn = func(bool) {
		// At the end, as the code goes on from there.
		ed.setSelection(ed.n(), ed.n())
	}
	keys := ed.keys
	ed.keys = func(k KeyEvent) bool {
		if keys != nil && keys(k) {
			return true
		}
		return o.key(k)
	}
	Effect(func() {
		o.locale = c.Locale()
		o.named()
	})
	return &OneTimeCodeElement{Element: el, code: o}
}

// Length sets how many boxes the code has, and so how many characters it
// takes: 6 by default.
func (t *OneTimeCodeElement) Length(n int) *OneTimeCodeElement {
	o := t.code
	o.n, o.groups = max(n, 1), nil
	o.resized()
	return t
}

// Groups splits the boxes into groups of the sizes given, with a dash
// between each, as "123-456" for Groups(3, 3); the code is as long as
// they are together.
func (t *OneTimeCodeElement) Groups(sizes ...int) *OneTimeCodeElement {
	o := t.code
	o.n, o.groups = 0, nil
	for _, s := range sizes {
		if s > 0 {
			o.n += s
			o.groups = append(o.groups, s)
		}
	}
	if len(o.groups) < 2 {
		o.groups = nil
	}
	o.n = max(o.n, 1)
	o.resized()
	return t
}

// Alphanumeric has the code take letters as well as digits, as a code
// of "K7Q2PX": the on-screen keyboard of a phone shows letters.
func (t *OneTimeCodeElement) Alphanumeric() *OneTimeCodeElement {
	o := t.code
	o.take, o.alnum = alnumRune, true
	o.ed.traits.Keyboard = KeyboardDefault
	o.named()
	return t
}

// Accept has the code take the characters fn takes, in place of digits:
// fn returns the character the code holds for one typed, as a letter
// made upper case, and whether it takes it. Characters it does not take
// are left out of what is typed and pasted. Full-width digits and
// letters, as a Chinese or Japanese input method types them, come to fn
// as ASCII.
//
//	upper := func(r rune) (rune, bool) {
//		r = unicode.ToUpper(r)
//		return r, r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
//	}
//	ui.OneTimeCodeInput(code).Accept(upper)
func (t *OneTimeCodeElement) Accept(fn func(r rune) (rune, bool)) *OneTimeCodeElement {
	o := t.code
	o.take, o.alnum = fn, true
	o.ed.traits.Keyboard = KeyboardDefault
	o.named()
	return t
}

// Masked shows a dot in place of each character while v is true, as for
// a code as secret as a password: it copies nothing, and input methods
// and assistive technology read none of it. v is a bool, or a function,
// signal or memo giving one.
func (t *OneTimeCodeElement) Masked[V BoolValue](v V) *OneTimeCodeElement {
	t.code.ed.setPassword(v)
	return t
}

// Autofill sets what the system offers to fill the field with:
// AutofillOneTimeCode, a code from a message, by default. AutofillNone
// offers nothing, as for a PIN the user chose, which no message holds.
func (t *OneTimeCodeElement) Autofill(k AutofillKind) *OneTimeCodeElement {
	t.code.ed.traits.Autofill = k
	return t
}

// OnComplete runs fn with the code as an edit of the user's fills the
// last box: as typing or a paste fills it, and as a whole code is pasted
// or filled in again. A value the app sets does not run it.
func (t *OneTimeCodeElement) OnComplete(fn func(code string)) *OneTimeCodeElement {
	t.code.complete = fn
	return t
}

// OnSubmit runs fn when Enter is pressed in the field.
func (t *OneTimeCodeElement) OnSubmit(fn func()) *OneTimeCodeElement {
	t.code.ed.submit = fn
	return t
}

// resized lays the boxes out anew for a new number of them.
func (o *codeInput) resized() {
	o.ed.maxLen = o.n
	o.named()
	o.e.mark(o.id, dirtyLayout|dirtyPaint)
}

// named tells what the code is while it is empty, which names it while
// the app does not, and shows it while the app gave no placeholder.
func (o *codeInput) named() {
	if o.e.x(o.id).acc.placeholderBy != 0 {
		return
	}
	texts := l10n.In(o.locale)
	s := texts.CodeDigits(o.n)
	if o.alnum {
		s = texts.CodeCharacters(o.n)
	}
	o.ed.setPlaceholder(s)
}

// digitRune takes the digits.
func digitRune(r rune) (rune, bool) { return r, r >= '0' && r <= '9' }

// alnumRune takes the digits and the letters of ASCII.
func alnumRune(r rune) (rune, bool) {
	return r, r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// filter returns the runes of s the code takes, full-width ones as ASCII.
func (o *codeInput) filter(s string) []rune {
	var out []rune
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFF01 - '!'
		}
		if q, ok := o.take(r); ok {
			out = append(out, q)
		}
	}
	return out
}

// accept is what the code takes of s, typed, pasted, composed or filled
// in over the runes from a to b: the runes it takes, each over the box at
// the caret and those after it, or a whole code in place of the value.
func (o *codeInput) accept(a, b int, s string) (int, int, string, bool) {
	rs := o.filter(s)
	if len(rs) == 0 {
		return a, b, "", false
	}
	n := o.ed.n()
	o.pending, o.was, o.whole = true, n, false
	if len(rs) >= o.n {
		o.whole = true
		return 0, n, string(rs[:o.n]), true
	}
	if a == b {
		// Over what the boxes hold, the last when all are full.
		a = min(a, o.n-1)
		b = max(a, min(a+len(rs), n))
	}
	return a, b, string(rs), true
}

// edited runs OnComplete after an edit that filled the code.
func (o *codeInput) edited() {
	if !o.pending {
		return
	}
	o.pending = false
	n := o.ed.n()
	if o.complete != nil && n >= o.n && (o.was < o.n || o.whole) {
		s := o.ed.whole()
		o.complete(s[:runeOffset(s, o.n)])
	}
}

// key moves from box to box with the arrows: the box at the caret is
// the one typing fills, the last when the code is full.
func (o *codeInput) key(k KeyEvent) bool {
	ed := o.ed
	if ed.composing != "" || k.Mods != 0 || k.Key != KeyLeft && k.Key != KeyRight {
		return false
	}
	a, b := ed.sel()
	at := min(ed.caret, o.n-1)
	switch {
	case a != b && k.Key == KeyLeft:
		at = a
	case a != b:
		at = b
	case k.Key == KeyLeft:
		at = max(at-1, 0)
	default:
		at = min(at+1, ed.n())
	}
	ed.setSelection(at, at)
	return true
}

// natural returns the size of a box as the font makes it: somewhat
// taller than a line, and nearly as wide.
func (o *codeInput) natural() (w, h float32) {
	_, _, lh := o.e.text.Metrics(o.e.textStyleOf(o.id).ts)
	h = round(lh * 1.75)
	return round(h * 0.9), h
}

// spacing returns the room between boxes and between groups, and how
// wide the boxes are together without their own widths.
func (o *codeInput) spacing() (gap, sep, room float32) {
	gap = o.e.style(o.id).Gap
	groups := max(len(o.groups)-1, 0)
	sep = 2*gap + max(gap, 8)
	return gap, sep, float32(o.n-1-groups)*gap + float32(groups)*sep
}

// content returns the element's content box, in the element.
func (o *codeInput) content() Rect {
	n := o.e.n(o.id)
	l, t, r, b := o.e.style(o.id).edges()
	return Rect{l, t, max(n.w-l-r, 0), max(n.h-t-b, 0)}
}

// box returns the box rune i shows in, in the content box. The boxes
// keep the width the font gives them, at the start of a field laid out
// wider, unless the field is given a width, or grows, which they fill.
func (o *codeInput) box(i int) Rect {
	c := o.content()
	gap, sep, room := o.spacing()
	bw := max((c.W-room)/float32(o.n), 0)
	x := float32(0)
	if st := o.e.style(o.id); st.Width == 0 && st.Grow == 0 {
		if w, _ := o.natural(); bw > w {
			bw = w
			if o.e.rtlAt(o.e.n(o.id).parent) {
				x = c.W - room - float32(o.n)*w
			}
		}
	}
	j := max(0, min(i, o.n-1))
	x += float32(j) * (bw + gap)
	for g, at := 0, 0; g < len(o.groups)-1; g++ {
		if at += o.groups[g]; j >= at {
			x += sep - gap
		}
	}
	if i >= o.n {
		return Rect{x + bw, 0, 0, c.H}
	}
	return Rect{x, 0, bw, c.H}
}

// index returns the box at x, the nearest outside them.
func (o *codeInput) index(x float32) int {
	for j := range o.n {
		if b := o.box(j); x < b.X+b.W {
			return j
		}
	}
	return o.n - 1
}

// measure sizes the boxes from the font.
func (o *codeInput) measure(maxW, maxH float32) (float32, float32) {
	w, h := o.natural()
	_, _, room := o.spacing()
	return float32(o.n)*w + room, h
}

// glyph returns the layout of r in the style ts, kept.
func (o *codeInput) glyph(r rune, ts text.Style) *text.Layout {
	if gen := o.e.text.Generation(); ts != o.glyphStyle || gen != o.glyphGen || o.glyphs == nil {
		o.glyphs, o.glyphStyle, o.glyphGen = map[rune]*text.Layout{}, ts, gen
	}
	l := o.glyphs[r]
	if l == nil {
		if len(o.glyphs) > 64 {
			clear(o.glyphs)
		}
		l = o.e.text.Layout(text.Params{Text: string(r), Style: ts, NoWrap: true})
		o.glyphs[r] = l
	}
	return l
}

// draw paints the boxes, what they hold, the box at the caret and the
// caret.
func (o *codeInput) draw(p *Painter, r Rect) {
	e, ed := o.e, o.ed
	st := e.style(o.id)
	ts := e.textStyleOf(o.id)
	c := o.content()
	c.X, c.Y = c.X+r.X, c.Y+r.Y
	focused := e.showsSelection(o.id)
	invalid := e.n(o.id).state&stateInvalid != 0
	a, b := ed.sel()
	active := -1
	if focused && a == b {
		active = min(ed.caret, o.n-1)
	}
	accent := style.Palette.Accent
	if invalid {
		accent = style.Palette.Danger
	}
	runes := []rune(ed.whole())
	comp := []rune(ed.composing)
	caretAt := ed.caret
	radius := min(st.Radius, c.H/2)
	_, _, lh := e.text.Metrics(ts.ts)
	for j := range o.n {
		bx := o.box(j)
		bx.X, bx.Y = bx.X+c.X, bx.Y+c.Y
		selected := focused && a != b && j >= a && j < b
		p.Fill(bx, style.Palette.Surface, radius)
		if selected {
			p.Fill(bx, ts.selectionColor(), radius)
		}
		switch {
		case j == active || selected:
			p.Border(bx, accent, 2, radius)
		default:
			p.Border(bx, st.BorderColor, 1, radius)
		}
		if j == active && e.focused == o.id && e.focusVisible {
			p.FocusRing(bx, radius)
		}
		ch, composed := rune(0), false
		switch {
		case len(comp) > 0 && j >= caretAt && j < caretAt+len(comp):
			ch, composed = comp[j-caretAt], true
		case j < len(runes):
			ch = runes[j]
		}
		cx, cy := bx.X+bx.W/2, bx.Y+bx.H/2
		switch {
		case ch == 0:
			if j == active && e.caretShown(o.id) && len(comp) == 0 {
				// The caret, on whole device pixels, in the empty box
				// typing fills.
				caretColor := style.Palette.Text
				if ts.caret.IsSet() {
					caretColor = ts.caret
				}
				sc := p.scale
				w := max(round(ts.caretWidth()*sc), 1) / sc
				p.Fill(Rect{round(cx*sc)/sc - w/2, round((cy-lh/2)*sc) / sc, w, lh}, caretColor, 0)
			}
		case ed.password && !composed:
			d := max(lh*0.35, 4)
			p.Fill(Rect{cx - d/2, cy - d/2, d, d}, ts.color, d/2)
		default:
			l := o.glyph(ch, ts.ts)
			x, y := cx-l.Width/2, cy-l.Height/2
			p.Text(l, x, y, ts.color)
			if composed {
				p.Fill(Rect{x, y + l.Height - 1.5, l.Width, 1}, ts.color, 0)
			}
		}
	}
	// A dash between groups.
	for g, at := 0, 0; g < len(o.groups)-1; g++ {
		at += o.groups[g]
		left, right := o.box(at-1), o.box(at)
		mid := c.X + (left.X+left.W+right.X)/2
		w := max(st.Gap, 8)
		p.Fill(Rect{mid - w/2, c.Y + c.H/2 - 1, w, 2}, style.Palette.TextMuted, 1)
	}
}
