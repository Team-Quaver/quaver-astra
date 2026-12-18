package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// renameDelay is how long after a click on the text of a chosen row
// editing starts, unless a second click makes it a double click.
const renameDelay = 500 * time.Millisecond

// rowEditor is an EditableText in a row of a collection: start shows its
// input, and text is its node, which a click on a chosen row must hit.
type rowEditor struct {
	start func() bool
	text  nodeID
}

// rowEditHost is a collection whose rows hold EditableTexts: addEditor
// keeps row's, which the function it returns lets go of; editDone gives
// the focus back to the collection as editing ends.
type rowEditHost interface {
	addEditor(row nodeID, ed *rowEditor) func()
	editDone()
}

// rowEditHostOf returns the collection whose row holds id, and the row.
func (e *engine) rowEditHostOf(id nodeID) (rowEditHost, nodeID) {
	for ; id != 0; id = e.n(id).parent {
		p := e.n(id).parent
		if p == 0 || e.n(p).flags&flagVirtual == 0 {
			continue
		}
		if x := e.ext[p]; x != nil {
			if h, ok := x.widget.(rowEditHost); ok {
				return h, id
			}
		}
		return nil, 0
	}
	return nil, 0
}

// editableLooks are the looks of an EditableText: its text, and the input
// in its place while it is edited, of the same size.
type editableLooks struct{ box, text, input style.Attr }

var editableLooksMade *editableLooks

func editableLooksOf() *editableLooks {
	return looks(&editableLooksMade, func() *editableLooks {
		edge := style.Of(style.Padding(2, 4), style.BorderWidth(1), style.Radius(4), style.Grow(1), style.MinHeight(22))
		return &editableLooks{
			box:  style.Of(style.Direction(style.Horizontal), style.Align(style.Center)),
			text: style.Of(edge, style.BorderColor(style.Transparent)),
			input: style.Of(edge,
				style.MinWidth(80), style.Overflow(style.Clip), style.Cursor(style.CursorText),
				style.Background(style.Palette.Background), style.BorderColor(style.Palette.Accent)),
		}
	})
}

// EditableText shows value as a text that the user edits in place, as a
// file's name in Finder: a double click on it, or Enter while it has the
// focus, shows a text input of it in its place, with the text before its
// extension selected. Enter keeps what was typed, as moving the focus
// away does, and Escape goes back; value changes only as editing ends.
// It takes the focus, as Tab and a click give it, and a click on it goes
// on to a card around it that takes clicks, which chooses what the text
// names.
//
// In a List's, Table's or Tree's rows the list keeps the focus and the
// text takes none: Enter on macOS, and F2, edit the text of the row
// chosen, while Enter elsewhere and a double click activate the row
// (OnActivate); a click on the text of a row already chosen edits it once
// a second click would no longer make a double click.
//
//	ui.EditableText(doc.title)
func EditableText(value *Signal[string]) Element {
	c := cur()
	e := c.e
	l := editableLooksOf()
	editing := NewSignal(false)
	el := c.add(kindBox).baseStyle(l.box)
	id := el.id
	host, row := e.rowEditHostOf(id)
	start := func() bool {
		if editing.Peek() || e.disabledIn(id, 0) {
			return false
		}
		editing.Set(true)
		return true
	}
	if host != nil {
		reactive.OnCleanup(host.addEditor(row, &rowEditor{start: start, text: id}))
	} else {
		// editPress is a double click's second press, which edits: the
		// card hears none of it.
		editPress := false
		el.OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				editPress = true
				start()
				return
			}
			if editPress {
				if ev.Kind == PointerRelease || ev.Kind == PointerCancel {
					editPress = false
				}
				return
			}
			// A click goes on to a card around it that takes clicks.
			card := e.n(id).parent
			for card != 0 && e.n(card).flags&flagClickable == 0 {
				card = e.n(card).parent
			}
			if card == 0 || e.disabledIn(card, 0) {
				return
			}
			e.pointerTo(card, ev.Kind, ev.Window, ev.Button, ev.Clicks)
			if ev.Kind == PointerRelease && ev.Button == 0 && e.absRect(id).Contains(e.unpose(id, ev.Window)) {
				if x := e.ext[card]; x != nil && x.onClick != nil {
					x.onClick()
				}
			}
		})
	}
	el.Children(func() {
		Show(editing, func() {
			draft := NewSignal(value.Peek())
			input := TextInput(draft)
			input.baseStyle(l.input)
			ed := input.ed
			// done ends editing, keeping what was typed or not; back gives
			// the focus back to the text.
			done := func(keep, back bool) {
				if !editing.Peek() {
					return
				}
				if keep {
					setByUser(e, id, value, draft.Peek())
				}
				editing.Set(false)
				switch {
				case !back:
				case host != nil:
					host.editDone()
				default:
					e.setFocus(id, true)
				}
			}
			input.OnSubmit(func() { done(true, true) })
			ed.keys = func(k KeyEvent) bool {
				if k.Key == KeyEscape && k.Mods == 0 {
					done(false, true)
					return true
				}
				return false
			}
			// The focus went elsewhere: what was typed stays.
			input.OnFocus(func(in bool) {
				if !in {
					done(true, false)
				}
			})
			// The name before its extension, as Finder selects.
			end := ed.n()
			if dot := strings.LastIndexByte(ed.text, '.'); dot > 0 {
				end = len([]rune(ed.text[:dot]))
			}
			ed.anchor, ed.caret = 0, end
			e.setFocus(input.id, true)
		}, func() {
			c.add(kindBox).baseStyle(l.text).Children(func() {
				Text(value).Style(style.SingleLine(true))
			})
		})
	})
	if host == nil {
		el.Focusable().OnKey(func(k KeyEvent) bool {
			return k.Key == KeyEnter && k.Mods == 0 && start()
		})
	}
	return el
}
