//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// GTK can send enter before gtk_widget_has_focus becomes true. The
// editor is active before the first enter. After a blur the content
// reactivates it while handling SurfaceFocus.
func TestInputMethodRefocus(t *testing.T) {
	s, sink := keySurface(t)
	in, out := gtkIMContextFocusIn, gtkIMContextFocusOut
	reset, cursor, hasFocus := gtkIMContextReset, gtkIMContextSetCursorLoc, gtkWidgetHasFocus
	t.Cleanup(func() {
		gtkIMContextFocusIn, gtkIMContextFocusOut = in, out
		gtkIMContextReset, gtkIMContextSetCursorLoc, gtkWidgetHasFocus = reset, cursor, hasFocus
	})
	var calls []string
	gtkIMContextFocusIn = func(ptr) { calls = append(calls, "in") }
	gtkIMContextFocusOut = func(ptr) { calls = append(calls, "out") }
	gtkIMContextReset = func(ptr) {}
	gtkIMContextSetCursorLoc = func(ptr, *gdkRectangle) {}
	gtkWidgetHasFocus = func(ptr) bool { return false }

	editor := platform.TextInputState{Active: true}
	sink.taken = func(ev platform.SurfaceEvent) bool {
		switch ev.Kind {
		case platform.SurfaceFocus:
			s.SetTextInput(editor)
		case platform.SurfaceBlur:
			s.SetTextInput(platform.TextInputState{})
		}
		return false
	}
	s.SetTextInput(editor)
	if len(calls) != 0 {
		t.Fatal("input method took focus before the surface")
	}
	s.focusIn()
	s.focusOut()
	s.focusIn()
	if want := []string{"in", "out", "in"}; !slices.Equal(calls, want) {
		t.Fatalf("input method focus after refocus = %v, want %v", calls, want)
	}
	s.focusOut()
	editor.NoInputMethod = true
	s.focusIn()
	if want := []string{"in", "out", "in", "out"}; !slices.Equal(calls, want) {
		t.Fatalf("input method focus with NoInputMethod = %v, want %v", calls, want)
	}
}
