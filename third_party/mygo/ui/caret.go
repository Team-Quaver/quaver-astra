package ui

import "time"

// blinkInterval is how long a text input's caret shows, and then hides,
// as it blinks: AppKit's.
const blinkInterval = 530 * time.Millisecond

// blinkFor is how long the caret blinks after a key typed, a move of the
// caret or the focus coming: then it stays shown, and the window sleeps.
const blinkFor = 30 * time.Second

// caretBlink is the blinking of the caret of the text input with the
// focus: on says it shows, cancel stops the timer of its next turn. It
// blinks on the window's clock (Context.After's, as a Tester advances
// it), and only while the window has the keyboard: a window in the
// background, or hidden, asks for no frames to blink it.
type caretBlink struct {
	id     nodeID
	on     bool
	cancel func()
	since  time.Time // when it started blinking, for blinkFor
}

// restartBlink shows the caret of id, the input with the focus, for a
// whole blink from now, as after a key typed or a move of the caret.
func (e *engine) restartBlink(id nodeID) {
	b := &e.blink
	if id != e.focused {
		return
	}
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	if b.id != id || !b.on {
		b.id, b.on = id, true
		e.mark(id, dirtyPaint)
	}
	b.since = e.clock()
	if !e.unfocused {
		b.cancel = e.schedule(blinkInterval, e.blinkTurn)
	}
}

// stopBlink stops blinking the caret of id, which shows none now.
func (e *engine) stopBlink(id nodeID) {
	b := &e.blink
	if b.id != id {
		return
	}
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	b.id, b.on = 0, false
	e.mark(id, dirtyPaint)
}

// blinkTurn shows or hides the caret, and waits for the next turn, while
// its input has the focus in a window that has the keyboard.
func (e *engine) blinkTurn() {
	b := &e.blink
	b.cancel = nil
	if b.id == 0 || b.id != e.focused || e.unfocused || e.n(b.id).flags&flagRemoved != 0 {
		b.id, b.on = 0, false
		return
	}
	if e.clock().Sub(b.since) >= blinkFor {
		// It has blinked long enough: it stays shown, asking for no
		// frames until a key or a move starts it again.
		if !b.on {
			b.on = true
			e.mark(b.id, dirtyPaint)
		}
		return
	}
	b.on = !b.on
	e.mark(b.id, dirtyPaint)
	b.cancel = e.schedule(blinkInterval, e.blinkTurn)
}

// caretShown reports whether the caret of the input id shows now.
func (e *engine) caretShown(id nodeID) bool {
	return e.focused == id && !e.unfocused && (e.blink.id != id || e.blink.on)
}

// watchActive has the engine follow whether the window has the keyboard
// (unfocused), as text inputs and selectable texts hide their carets and
// selections without it: their constructors call it, so that apps
// without them link none of it.
func (e *engine) watchActive() {
	if e.activeFn == nil {
		e.activeFn = e.setKeyboard
	}
}

// setActive follows the window taking the keyboard, or losing it
// (unfocused is set).
func (e *engine) setKeyboard(on bool) {
	if e.focused == 0 {
		return
	}
	e.mark(e.focused, dirtyPaint)
	if sc, ok := e.ext[e.focused].widgetOf().(*selScope); ok {
		// The texts of a Selectable container paint its selection.
		sc.focus(on)
	} else if sc := e.scopeOfText(e.focused); sc != nil {
		sc.focus(on)
	}
	if on {
		// The caret of the input that blinked before, if it still has
		// the focus: an element with none, as a button or a read-only
		// input, wakes no frames to blink.
		if e.blink.id == e.focused {
			e.restartBlink(e.focused)
		}
	} else if b := &e.blink; b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
}
