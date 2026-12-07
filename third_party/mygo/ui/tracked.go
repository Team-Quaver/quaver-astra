package ui

import "github.com/egoist/mygo/internal/reactive"

// changeSig is a signal a getter of Context reads, so that a binding, memo
// or effect reading the getter runs again when what it returns changes:
// made on the first read, so that a window none reads it in pays nothing
// for it, and counting the changes.
type changeSig = *reactive.Signal[int]

// readChanges reads the signal at *s, made first, in a binding, memo or
// effect: elsewhere, as in a view's body, the getter is read once, as its
// value now.
func readChanges(s *changeSig) {
	if !reactive.Tracking() {
		return
	}
	if *s == nil {
		*s = reactive.NewSignal(0)
	}
	(*s).Get()
}

// changed tells those that read s that what it stands for changed.
func (e *engine) changed(s changeSig) {
	if s != nil {
		e.handle(func() { s.Set(s.Peek() + 1) })
	}
}
