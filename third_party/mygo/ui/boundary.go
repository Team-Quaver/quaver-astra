package ui

import (
	"fmt"
	"runtime/debug"
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// PanicError is the error an Errored's fallback gets for a panic, and an
// Async's when its fetch panicked: what the code panicked with, and the
// stack where it did. errors.Is and errors.As see through it to the value
// when that is an error.
type PanicError struct {
	// Value is what the code panicked with.
	Value any
	// Stack is the goroutine's stack where it panicked, as
	// runtime/debug.Stack writes it.
	Stack []byte
}

func (p *PanicError) Error() string { return fmt.Sprint(p.Value) }

// Unwrap returns Value when it is an error.
func (p *PanicError) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

// panicError makes a PanicError of what a deferred function recovered,
// before the stack unwinds.
func panicError(r any) error {
	if p, ok := r.(*PanicError); ok {
		return p
	}
	return &PanicError{Value: r, Stack: debug.Stack()}
}

// boundaryError is the error an Errored shows for what its boundary took:
// an Async's error as it is, a panic as a *PanicError.
func boundaryError(r any) error {
	if a, ok := r.(*reactive.AsyncError); ok {
		return a.Err
	}
	return panicError(r)
}

// sameError reports whether a and b are the same error, comparing
// identities, never panicking on values == does not compare.
func sameError(a, b error) (same bool) {
	defer func() {
		if recover() != nil {
			same = false
		}
	}()
	return a == b
}

// contentGroups makes, in a new group, a group for a boundary's content
// and one after it for its fallback.
func (c *Context) contentGroups() (content, fallback Element) {
	c.in(c.group().id, 0, func() {
		content, fallback = c.group(), c.group()
		c.e.n(content.id).grp |= groupBoundary
		c.e.n(fallback.id).grp |= groupBoundary
	})
	return content, fallback
}

// setHidden hides group id, or shows it again: hidden, what it holds
// takes no room, shows nothing and takes no input, and stays as it is.
func (e *engine) setHidden(id nodeID, on bool) {
	n := e.n(id)
	if (n.flags&flagHidden != 0) == on {
		return
	}
	if on {
		n.flags |= flagHidden
		if e.focused != 0 && e.within(e.focused, id) {
			e.setFocus(0, false)
		}
	} else {
		n.flags &^= flagHidden
	}
	e.moved++
	e.hitDirty = true
	e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	e.mark(id, dirtyLayout|dirtyPaint)
	e.syncLayers()
}

// mutable are the flags of a layer that take input, which a layer hidden
// with what it was opened from gives up (muteLayer).
const mutable = layerModal | layerOutside | layerSwallow | layerEscape | layerKeepFocus | layerNoInput

// syncLayers hides the layers opened from inside a hidden element, as a
// dialog of an Errored's content hidden behind its fallback, and shows
// them again with it: hidden, a layer shows nothing and takes no input,
// a modal one blocking nothing, and stays as it is. A layer opened from
// inside one hidden is hidden too.
func (e *engine) syncLayers() {
	if len(e.layers) == 0 {
		return
	}
	// Layers opened from inside layers: until nothing changes.
	for range len(e.layers) {
		changed := false
		for _, l := range e.layers {
			if l.open && !l.ghost && e.muteLayer(l, e.hiddenFrom(l)) {
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for _, l := range e.layers {
		if l.modal != 0 && l.open && !l.ghost && !l.muted {
			e.syncModal(l)
		}
	}
}

// modalHidden reports whether the element Modal made l modal by is
// hidden, itself or what it is in within the layer.
func (e *engine) modalHidden(l *layer) bool {
	if !e.alive(l.modal, l.modalGen) {
		return false
	}
	for id := l.modal; id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagHidden != 0 {
			return true
		}
		if id == l.root {
			break
		}
	}
	return false
}

// syncModal makes l modal while the element Modal made it modal by
// shows, and not while it hides: a hidden dialog keeps neither the focus
// nor the rest of the window to itself, and takes the focus as it shows,
// as one opening does.
func (e *engine) syncModal(l *layer) {
	hidden := e.modalHidden(l)
	if hidden == (l.flags&layerModal == 0) {
		return
	}
	e.restack = true
	e.mark(e.root, dirtyAccess)
	e.wake()
	if hidden {
		l.flags &^= layerModal
		return
	}
	l.flags |= layerModal
	if !e.within(e.focused, l.root) {
		to := e.firstFocusable(l.modal)
		if to == 0 {
			to = l.modal
		}
		e.setFocus(to, e.focusVisible)
	}
}

// hiddenFrom reports whether l was opened from inside a hidden element.
func (e *engine) hiddenFrom(l *layer) bool {
	if !e.alive(l.from, l.fromGen) {
		return false
	}
	for id := l.from; id != 0; id = e.n(id).parent {
		if e.hides(id) {
			// Inside a control a toolbar hid, it shows from the overflow
			// button.
			return e.overflowOf(id) == 0
		}
	}
	return false
}

// muteLayer hides l, or shows it again, and reports whether that changed
// it.
func (e *engine) muteLayer(l *layer, on bool) bool {
	if l.muted == on || l.root == 0 {
		return false
	}
	l.muted = on
	n := e.n(l.root)
	if on {
		l.mutedFlags = l.flags & mutable
		l.flags = l.flags&^mutable | layerNoInput
		n.flags |= flagHidden
		if e.focused != 0 && e.within(e.focused, l.root) {
			e.setFocus(0, false)
		}
	} else {
		l.flags = l.flags&^mutable | l.mutedFlags
		n.flags &^= flagHidden
	}
	e.mark(l.root, dirtyLayout|dirtyPaint|dirtyAccess)
	e.restack = true
	e.hitDirty = true
	e.wake()
	return true
}

// failure is what an Errored waits on: a binding, memo or effect of its
// content that failed, with its error.
type failure struct {
	n   reactive.Node
	err error
}

// Errored makes the elements of content, and shows those of fallback in
// their place while something in content fails: making its elements
// panicked, a binding, memo, effect or watch made in it panicked, however
// deep inside (in a Show's branch, a For's row, a component's child), or
// one of them read an Async whose fetch failed. fallback gets the error,
// a *PanicError for a panic and the fetch's error for an Async, and
// reset.
//
// Content stays behind the fallback, hidden and alive, and shows again
// by itself when what failed runs again without failing, as the signal a
// binding panicked on changes, or when it waits for an answer instead: an
// Async that failed waits as it fetches again (its key changed), and what
// read it with it, as for a first value, behind a Loading's fallback that
// has not shown its content. reset (for a button saying "Try again")
// retries by hand: what failed runs again, and an Async it read fetches
// again, once however many read it; when making content's elements
// panicked, which nothing runs again by itself, reset makes them anew.
// What is outside the boundary goes on as it was. A dialog or other layer
// opened from content hides with it.
//
// A panic of fallback itself goes to the Errored around this one. A
// failure that no Errored takes goes on as a panic, and stops the app.
//
// Errored takes the failures of the reactive graph, which runs the view's
// code at times the app does not choose. It does not take panics of
// event handlers (OnClick, OnKey…), of Draw and Measure functions, or of
// what Context.After and Context.Post run, which the app calls when it
// chose to and can recover itself: such a panic goes on.
func Errored(fallback func(err error, reset func()), content func()) {
	c := here()
	e := c.e
	cgEl, fgEl := c.contentGroups()
	cg, fg := cgEl.id, fgEl.id
	var (
		gone  bool
		owner *reactive.Owner
		// failures are what failed in content, in order; thrown is a
		// failure nothing runs again (a panic making content's
		// elements, an error thrown at the boundary), which only reset
		// ends.
		failures []failure
		thrown   error
		shown    error
		reset    func()
	)
	// ver changes as the error to show does, which the watch below
	// follows. The boundary writes it as the computations it is told of
	// run.
	ver := reactive.NewSignal(0).OwnedWrite()
	update := func() {
		err := thrown
		if err == nil && len(failures) > 0 {
			err = failures[0].err
		}
		if !sameError(err, shown) {
			shown = err
			ver.Set(ver.Peek() + 1)
		}
	}
	b := reactive.NewOwner()
	b.SetBoundary(reactive.Boundary{
		Fail: func(n reactive.Node, r any) {
			err := boundaryError(r)
			if n == (reactive.Node{}) {
				if thrown == nil {
					thrown = err
				}
			} else if i := slices.IndexFunc(failures, func(f failure) bool { return f.n == n }); i >= 0 {
				failures[i].err = err
			} else {
				failures = append(failures, failure{n, err})
			}
			update()
		},
		Recover: func(n reactive.Node) {
			failures = slices.DeleteFunc(failures, func(f failure) bool { return f.n == n })
			update()
		},
	})
	mount := func() {
		b.Run(func() {
			owner = reactive.NewOwner()
			owner.Run(func() {
				defer func() {
					if r := recover(); r != nil && thrown == nil {
						thrown = boundaryError(r)
					}
				}()
				c.in(cg, 0, content)
			})
		})
		if thrown != nil {
			// Made in vain: nothing runs a body again by itself.
			func() {
				defer owner.Dispose()
				e.clearGroup(cg)
			}()
		}
		update()
	}
	resetting := false
	reset = func() {
		if gone || resetting || shown == nil || !cgEl.Valid() {
			return
		}
		resetting = true
		defer func() { resetting = false }()
		if thrown == nil {
			// In one batch: a source they share asks again once, and
			// each runs once.
			nodes := make([]reactive.Node, len(failures))
			for i, f := range failures {
				nodes[i] = f.n
			}
			reactive.Retry(nodes...)
			return
		}
		thrown = nil
		failures = nil
		func() {
			defer owner.Dispose() // its failures go with it
			e.clearGroup(cg)
		}()
		mount()
	}
	mount()
	// A reset kept past the boundary does nothing once it went.
	reactive.OnCleanup(func() { gone = true })
	// Outside the boundary, as the fallback is: its failures go to the
	// boundary around.
	watchWhile(cgEl.Valid, ver.Get, func(int, int) {
		e.clearGroup(fg)
		if shown == nil {
			e.setHidden(cg, false)
			return
		}
		e.setHidden(cg, true)
		err := shown
		c.in(fg, 0, func() { fallback(err, reset) })
	}, func(a, b int) bool { return a == b })
}

// Loading makes the elements of content, and shows those of fallback in
// their place until content is ready: until every binding, watch, effect
// and Show, For or Dynamic condition made in it that read an Async before
// its first value has its value. Content is made once and stays alive
// behind the fallback, hidden; it shows as the last value it waits for
// lands.
//
// Once content showed, Loading never shows the fallback again: a fetch
// for a new key keeps the value before until the next lands, which
// IsPending tells, and a part made later that reads an Async not ready
// keeps what it showed until it is. A Loading inside content shows a
// fallback of its own for what is inside it. What reads an Async not
// ready with no Loading around waits as well, showing nothing of it.
func Loading(fallback func(), content func()) {
	c := here()
	e := c.e
	cgEl, fgEl := c.contentGroups()
	cg, fg := cgEl.id, fgEl.id
	waiting := map[reactive.Node]bool{}
	revealed := false
	count := reactive.NewSignal(0).OwnedWrite()
	b := reactive.NewOwner()
	b.SetBoundary(reactive.Boundary{
		Wait: func(n reactive.Node) {
			if !revealed {
				waiting[n] = true
				count.Set(len(waiting))
			}
		},
		Ready: func(n reactive.Node) {
			if !revealed {
				delete(waiting, n)
				count.Set(len(waiting))
			}
		},
	})
	b.Run(func() { c.in(cg, 0, content) })
	if len(waiting) == 0 {
		revealed = true
		return
	}
	watchWhile(cgEl.Valid, func() bool { return !revealed && count.Get() > 0 }, func(wait, _ bool) {
		if wait {
			// What a fallback that panicked made goes before it is made
			// again.
			e.clearGroup(fg)
			e.setHidden(cg, true)
			c.in(fg, 0, fallback)
			return
		}
		e.clearGroup(fg)
		e.setHidden(cg, false)
		revealed, waiting = true, nil
	}, func(a, b bool) bool { return a == b })
}
