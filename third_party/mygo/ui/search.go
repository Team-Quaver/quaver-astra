package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
)

// SearchField returns a field for searching, editing query: a magnifying
// glass, the text, and a button clearing it while it holds any, as
// Escape does then; an Escape in the empty field goes on to what holds
// it, as a dialog. It shows Search while empty, until Placeholder says
// otherwise, and assistive technology sees a search field; name it with
// Label. The clear button is no stop of Tab and leaves the focus in the
// field, as AppKit's.
//
//	ui.SearchField(app.query).Label("Search mail").OnSubmit(app.search)
func SearchField(query *Signal[string]) *TextInputElement {
	c := cur()
	input := TextInput(query)
	ed := input.ed
	ed.search = true
	input.baseStyle(inputStyle.get(), style.Padding(6, 26, 6, 28))
	input.Placeholder(l10n.Search)
	clear := func() {
		ed.replaceAll("")
	}
	ed.keys = func(k KeyEvent) bool {
		if k.Key != KeyEscape || k.Mods != 0 || ed.text == "" {
			return false
		}
		clear()
		return true
	}
	input.Children(func() {
		mark := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Justify(style.Center))
		magnifier(c)
		Show(func() bool { return query.Get() != "" }, func() {
			c.add(kindBox).baseStyle(mark, style.Right(6)).Children(func() {
				x := c.add(kindBox).baseStyle(
					style.Width(16), style.Height(16), style.Radius(8), style.Background(style.Palette.TextMuted.Alpha(0.5)), style.Cursor(style.CursorDefault),
					style.Hover(style.Background(style.Palette.TextMuted.Alpha(0.7))),
				).Role(RoleButton).Label(l10n.Clear).OnClick(clear)
				x.Draw(func(p *Painter, r Rect) { paintCross(p, r, 1.5, style.Palette.Background) })
			})
		})
	})
	return input
}

// magnifier draws the magnifying glass at the start of a search field,
// which pads its start for it (Pad(6, 26, 6, 28)).
func magnifier(c *Context) {
	mark := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Justify(style.Center))
	c.add(kindBox).baseStyle(mark, style.Left(8), style.TextColor(style.Palette.TextMuted)).Children(func() {
		glass := c.add(kindBox).baseStyle(style.Width(14), style.Height(14))
		id := glass.id
		glass.Draw(func(p *Painter, r Rect) {
			var path Path
			s := r.W / 14
			path.Circle(r.X+6*s, r.Y+6*s, 4.25*s)
			path.MoveTo(r.X+9.25*s, r.Y+9.25*s).LineTo(r.X+12.5*s, r.Y+12.5*s)
			p.StrokePath(&path, 1.5*s, c.e.textStyleOf(id).color)
		})
	})
}

// paintCross paints an x across the middle of r, as of a button clearing
// or taking out something.
func paintCross(p *Painter, r Rect, width float32, color style.Color) {
	k := r.W * 0.3
	var x Path
	x.MoveTo(r.X+k, r.Y+k).LineTo(r.X+r.W-k, r.Y+r.H-k).MoveTo(r.X+r.W-k, r.Y+k).LineTo(r.X+k, r.Y+r.H-k)
	p.StrokePath(&x, width, color)
}

// readListNow returns the items of a ListValue, tracked: an effect
// reading them runs again as they change.
func readListNow[T any, V ListValue[T]](v V) []T {
	switch x := any(v).(type) {
	case []T:
		return x
	case func() []T:
		return x()
	case *Signal[[]T]:
		return x.Get()
	case *Memo[[]T]:
		return x.Get()
	default:
		if get, ok := asyncRead(x).(func() []T); ok {
			return get()
		}
	}
	return nil
}

// matching returns the options containing query, ignoring case, those
// starting with it first.
func matching(options []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	var starts, contains []string
	for _, o := range options {
		switch l := strings.ToLower(o); {
		case strings.HasPrefix(l, q):
			starts = append(starts, o)
		case strings.Contains(l, q):
			contains = append(contains, o)
		}
	}
	return append(starts, contains...)
}

// Autocomplete returns a text input editing value, which suggests below
// it those of suggestions containing what was typed, those starting with
// it first, as a city among those known; unlike a Combobox's, the value
// is what was typed, which need not be one of them. Up and Down move
// among them and Enter takes one, as does a click; Enter on none is the
// input's OnSubmit, and Escape closes them. suggestions is a slice, or a
// function, signal or memo giving one, which the suggestions follow as it
// changes. Name it with Label. Nothing shows until something is typed,
// unless options say OpenOnClick.
//
//	ui.Autocomplete(app.city, cities).Label("City")
func Autocomplete[V ListValue[string]](value *Signal[string], suggestions V, options ...AutocompleteOptions) *TextInputElement {
	var o AutocompleteOptions
	if len(options) > 0 {
		o = options[0]
	}
	c := cur()
	input := TextInput(value)
	input.AutoComplete(AutoCompleteList)
	cb := newCombobox(c, value, input)
	cb.anchorTo(input.Element)
	cb.themedOptions(func() []string {
		v := cb.Filter()
		if strings.TrimSpace(v) == "" {
			if !o.OpenOnClick {
				return nil
			}
			return readListNow[string](suggestions)
		}
		all := readListNow[string](suggestions)
		var shown []string
		for _, s := range matching(all, v) {
			if !strings.EqualFold(s, v) {
				shown = append(shown, s)
			}
		}
		return shown
	})
	return input
}

// AutocompleteOptions are how an Autocomplete shows its suggestions. The
// zero options show them only as the user types.
type AutocompleteOptions struct {
	// OpenOnClick shows all the suggestions as the field is clicked, or
	// Down or Up is pressed, and as what was typed is taken out, as
	// Base UI's Autocomplete with openOnInputClick and an input's
	// datalist in browsers: for a field taking free text whose user picks
	// among values they may not know, as a filter or an ID. None is
	// highlighted for a click, the first or the last for Down or Up, and
	// typing then shows those containing what was typed, as without it.
	OpenOnClick bool
}

// TokenFieldElement is a TokenField: the field, which Style lays out and
// Disabled disables, with methods for its input.
type TokenFieldElement struct {
	Element
	input *TextInputElement
	text  *Signal[string]
	// given says that the app matches the suggestions itself (Query).
	given *Signal[bool]
}

// Label names the field's input, which assistive technology sees.
func (t *TokenFieldElement) Label(s string) *TokenFieldElement {
	t.input.Label(s)
	return t
}

// Tooltip shows v by the field, as Element.Tooltip does, and describes
// its input with it to assistive technology: the field's box is no node
// of its own.
func (t *TokenFieldElement) Tooltip[V StringValue](v V) *TokenFieldElement {
	t.Element.Tooltip(v)
	t.input.Description(v)
	return t
}

// Placeholder shows v in the input while it is empty, following it as
// TextInputElement.Placeholder does.
func (t *TokenFieldElement) Placeholder[V StringValue](v V) *TokenFieldElement {
	t.input.Placeholder(v)
	return t
}

// Focus gives the input the keyboard focus.
func (t *TokenFieldElement) Focus() { t.input.Focus() }

// AutoFocus gives the field's input the keyboard focus as the frame that
// first shows it lays out, as Element.AutoFocus does.
func (t *TokenFieldElement) AutoFocus(options ...FocusOptions) *TokenFieldElement {
	t.input.AutoFocus(options...)
	return t
}

// Query binds q to the text being typed in the field's input, for an app
// that looks suggestions up as the user types, as a mail's recipients in
// an address book: q follows typing, and what an input method composes
// comes as it is committed, as a text input's value does; adding a token
// clears it, and setting q sets the text. The app looks up what q holds,
// after a pause in typing if it likes (Context.After), and passes what it
// found as the field's suggestions, a signal or a function: the field
// shows them as given, in their order, leaving out only those already
// tokens, rather than those containing the text, so that a lookup folding
// accents finds Émile for "emile". With Query, assistive technology sees
// a combo box whose suggestions complete what was typed, even while there
// are none to show.
//
//	to := ui.TokenField(app.to, app.found).Label("To").Query(app.query)
func (t *TokenFieldElement) Query(q *Signal[string]) *TokenFieldElement {
	text := t.text
	if v := q.Peek(); v != text.Peek() {
		t.input.ed.replaceAll(v)
		t.input.ed.hist = textHistory{}
	}
	Watch(text.Get, func(v, _ string) { q.Set(v) })
	Watch(q.Get, func(v, _ string) {
		if v != text.Peek() {
			text.Set(v)
		}
	})
	t.input.Role(RoleComboBox)
	t.input.AutoComplete(AutoCompleteList)
	t.given.Set(true)
	return t
}

// tokenLooks are the looks of token fields.
type tokenLooks struct{ field, chip, remove, input style.Attr }

var tokenLooksMade *tokenLooks

func tokenLooksOf() *tokenLooks {
	return looks(&tokenLooksMade, func() *tokenLooks {
		return &tokenLooks{
			field: style.Of(inputStyle.get(),
				style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Wrap(true), style.Padding(3, 4), style.Cursor(style.CursorText)),
			chip: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Padding(1, 4, 1, 8), style.NoShrink(true),
				themedRadius(4), style.Background(style.Palette.SurfacePressed), style.NoWrap(true),
			),
			remove: style.Of(
				style.Width(14), style.Height(14), style.Radius(4), style.TextColor(style.Palette.TextMuted), style.Cursor(style.CursorDefault),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			),
			input: style.Of(style.Grow(1), style.MinWidth(80), style.MinHeight(20), style.Padding(1, 2), style.Overflow(style.Clip), style.Cursor(style.CursorText), style.Disabled(style.Cursor(style.CursorDefault))),
		}
	})
}

// TokenField returns a field of tokens, as of tags or the recipients of a
// mail: tokens shows as chips, each with a button taking it out, before
// an input where Enter or a comma adds what was typed, and Backspace in
// it while empty takes out the last. The suggestions containing what was
// typed show below it, those starting with it first, leaving out those
// already tokens: Up and Down move among them, and Enter or a click adds
// one. suggestions is a slice, or a function, signal or memo giving one;
// with none (a nil slice) it suggests nothing, and assistive technology
// sees a text field rather than a combo box. Label names its input;
// Query binds what is being typed, for suggestions the app looks up as
// the user types.
//
//	ui.TokenField(app.tags, allTags).Label("Tags")
//
// The chips wrap onto more lines as they fill the field, the input
// taking the room left on the last line, or a line of its own.
func TokenField[V ListValue[string]](tokens *Signal[[]string], suggestions V) *TokenFieldElement {
	c := cur()
	e := c.e
	l := tokenLooksOf()
	// Query, called as the field is made, writes these.
	text := NewSignal("").OwnedWrite()
	given := NewSignal(false).OwnedWrite()
	field := c.add(kindBox).baseStyle(l.field)
	t := &TokenFieldElement{Element: field, text: text, given: given}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !slices.Contains(tokens.Peek(), s) {
			tokens.Set(append(slices.Clip(tokens.Peek()), s))
			e.userChanged(field.id)
		}
	}
	remove := func(tok string) {
		if at := slices.Index(tokens.Peek(), tok); at >= 0 {
			tokens.Set(slices.Delete(slices.Clone(tokens.Peek()), at, at+1))
			e.userChanged(field.id)
		}
	}
	var input *TextInputElement
	field.Children(func() {
		For(tokens, func(s string) string { return s }, func(tok string) {
			c.add(kindBox).baseStyle(l.chip).Children(func() {
				Text(tok)
				x := c.add(kindBox).baseStyle(l.remove).Role(RoleButton).Label(func() string { return l10n.RemoveToken(tok) }).OnClick(func() { remove(tok) })
				e.x(x.id).keepFocus = true
				id := x.id
				x.Draw(func(p *Painter, r Rect) { paintCross(p, r, 1.25, e.textStyleOf(id).color) })
			})
		})
		input = TextInput(text)
		input.baseStyle(l.input)
	})
	t.input = input
	ed := input.ed
	e.x(field.id).setPlaceholder = ed.setPlaceholder
	if list, ok := any(suggestions).([]string); !ok || len(list) > 0 {
		input.Role(RoleComboBox)
		input.AutoComplete(AutoCompleteList)
	}
	clearText := func() { ed.replaceAll("") }
	cb := newCombobox(c, text, input)
	cb.anchorTo(field)
	if list, ok := any(suggestions).([]string); ok && len(list) == 0 {
		input.Role(RoleTextField)
	}
	cb.chose = func(v string) {
		add(v)
		cb.setText("")
	}
	ed.keys = func(k KeyEvent) bool {
		if cb.key(k) {
			return true
		}
		switch {
		case k.Mods != 0:
		case k.Key == KeyEnter && ed.composing == "":
			if strings.TrimSpace(ed.text) == "" {
				return false
			}
			add(ed.text)
			clearText()
			return true
		case k.Key == KeyBackspace && ed.text == "" && ed.composing == "":
			if n := len(tokens.Peek()); n > 0 {
				remove(tokens.Peek()[n-1])
			}
			return true
		}
		return false
	}
	// A comma adds what is before it.
	Watch(text.Get, func(v, _ string) {
		if !strings.Contains(v, ",") {
			return
		}
		parts := strings.Split(v, ",")
		for _, p := range parts[:len(parts)-1] {
			add(p)
		}
		ed.replaceAll(parts[len(parts)-1])
	})
	cb.themedOptions(func() []string {
		v := cb.Filter()
		if strings.TrimSpace(v) == "" {
			return nil
		}
		all := readListNow[string](suggestions)
		have := tokens.Get()
		if !given.Get() {
			all = matching(all, v)
		}
		var shown []string
		for _, o := range all {
			if !slices.Contains(have, o) {
				shown = append(shown, o)
			}
		}
		return shown
	})
	// The field shows the focus of its input, and a press in it beside
	// the chips gives the input the focus.
	input.OnFocus(func(in bool) {
		e.setState(field.id, stateFocused, in)
		if !in {
			cb.Close()
		}
	})
	field.OnClick(func() { e.setFocus(input.id, false) })
	// The press only focuses the input, which assistive technology
	// reaches itself: the box is no group of its own, with no name.
	field.Role(RoleNone)
	e.x(field.id).keepFocus = true
	return t
}
