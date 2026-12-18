package ui

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo/internal/reactive"
)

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

// readWindowValue is readChanges for a value of the window that the app
// reads as a signal (Theme, Preferences, Zoom, Modifiers, Direction,
// PopoverMenuOpen): read by the app in a view's body, it is read once and
// never followed, and is reported as a signal read there is
// (UntrackedRead). Package ui's own reads, as its widgets are made, are
// not the app's.
func readWindowValue(s *changeSig) {
	if reactive.Tracking() {
		readChanges(s)
		return
	}
	if reactive.UntrackedRead != nil && reactive.InBody() && readByApp() {
		reactive.UntrackedRead()
	}
}

// readByApp reports whether what called the method of Context running
// is the app's: outside package ui, or in its tests.
func readByApp() bool {
	var pcs [8]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	getter := false
	for {
		f, more := frames.Next()
		if getter {
			return !strings.Contains(f.Function, "mygo/ui.") || strings.HasSuffix(f.File, "_test.go")
		}
		getter = strings.Contains(f.Function, "mygo/ui.(*Context).")
		if !more {
			return false
		}
	}
}
