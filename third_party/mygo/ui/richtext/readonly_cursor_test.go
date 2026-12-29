package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Text only read shows an arrow, and a hand over its links; text written
// shows the I-beam.
func TestReadOnlyCursor(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		doc := NewDocument(ParseMarkdown("Some words to read\n\n[a link](https://example.com)\n"))
		tt := ui.NewTester(func() { Editor(doc, EditorOptions{ReadOnly: readOnly}) }, 300, 200)
		tt.Frame()
		if _, ok := findCursor(tt, style.CursorText); ok == readOnly {
			t.Errorf("read-only %v: an I-beam shows: %v", readOnly, ok)
		}
		if _, ok := findCursor(tt, style.CursorPointer); !ok {
			t.Errorf("read-only %v: no hand over the link", readOnly)
		}
		tt.Close()
	}
}
