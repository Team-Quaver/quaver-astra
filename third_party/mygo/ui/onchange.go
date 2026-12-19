package ui

import "github.com/egoist/mygo/internal/reactive"

// OnChange runs fn after the user changes the value the element edits: a
// check box or a switch turned, a text typed, a slider moved, an option
// or a row chosen. It runs as the widget sets the signal it was given,
// in the handler of the user's input, and not as the app sets that
// signal itself, which an Effect or a Watch on the signal follow too: a
// document marked edited by the user's typing alone, not by loading it.
// Of two OnChange on one element, both run, the first given first.
//
//	ui.TextInput(title).OnChange(func() { app.dirty.Set(true) })
//
// A widget of the app's own tells its OnChange with SetChanged.
func (el Element) OnChange(fn func()) Element {
	if id := el.node(); id != 0 && fn != nil {
		e := el.c.e
		if e.onChange == nil {
			e.onChange = map[nodeID]func(){}
		}
		if prev := e.onChange[id]; prev != nil {
			then := fn
			fn = func() {
				prev()
				then()
			}
		} else {
			reactive.OnCleanup(func() { delete(e.onChange, id) })
		}
		e.onChange[id] = fn
	}
	return el
}

// SetChanged runs the element's OnChange, as the widgets do as the user
// changes their values: call it in a widget of your own, from the handler
// of the input that set the signal it edits.
//
//	knob.OnPointer(func(ev ui.PointerEvent) {
//		angle.Set(angleAt(ev.X, ev.Y))
//		knob.SetChanged()
//	})
func (el Element) SetChanged() Element {
	if id := el.node(); id != 0 {
		el.c.e.userChanged(id)
	}
	return el
}

// userChanged runs the OnChange of id, whose value the user changed.
func (e *engine) userChanged(id nodeID) {
	if fn := e.onChange[id]; fn != nil && e.n(id).flags&flagRemoved == 0 {
		fn()
	}
}

// setByUser sets sig to v as the user's edit of the widget id, running
// its OnChange when that changes the value.
func setByUser[T comparable](e *engine, id nodeID, sig *Signal[T], v T) {
	if sig.Peek() == v {
		return
	}
	sig.Set(v)
	e.userChanged(id)
}

// OnChange runs fn after the user changes the input's text, as
// Element.OnChange: typing, pasting, cutting, undoing, not the app
// setting its value or buffer.
func (t *TextInputElement) OnChange(fn func()) *TextInputElement {
	t.Element.OnChange(fn)
	return t
}

// OnChange runs fn after the user changes the text area's text, as
// Element.OnChange.
func (t *TextAreaElement) OnChange(fn func()) *TextAreaElement {
	t.Element.OnChange(fn)
	return t
}
