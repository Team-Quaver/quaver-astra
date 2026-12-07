//go:build !js

package e2e

import (
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowTextBufferInputMethod composes in the second
// paragraph of a text area editing a TextBuffer, which lays out only the
// paragraphs in view.
func TestContentWindowTextBufferInputMethod(t *testing.T) {
	var frames atomic.Int32
	doc := ui.NewTextBuffer("first\ncafe")
	text := func() string { return onMain(doc.String) }
	w := newWindow(t, mygo.WindowOptions{Title: "Indexed input", Width: 400, Height: 200, Content: ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Draw(countFrames(&frames)).Children(func() {
			ui.TextAreaBuffer(doc).Style(style.Height(120)).Focus()
		})
	})})
	eventually(t, "a buffer frame", func() bool { return frames.Load() > 0 })
	if _, _, ok := inputClient(w); !ok {
		t.Skip("native input automation unavailable")
	}
	if !click(w, 300, 56) {
		t.Skip("click automation unavailable")
	}
	eventually(t, "buffer caret", func() bool { sel, text, _ := inputClient(w); return sel == [2]int{10, 0} && text == "first\ncafe" })
	composeOver(w, "e", 1, false, 9, 1)
	expected := "first\ncafe"
	if runtime.GOOS != "darwin" {
		expected = "first\ncaf"
	}
	eventually(t, "buffer preedit", func() bool { _, doc, _ := inputClient(w); return text() == "first\ncaf" && doc == expected })
	composeOver(w, "é", 1, true, -1, 0)
	eventually(t, "buffer commit", func() bool { return text() == "first\ncafé" })
}
