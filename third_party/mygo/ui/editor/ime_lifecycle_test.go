package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Switching buffers, undoing, running edit/selection commands, or
// clicking elsewhere while an IME composition is active must clear
// markedActive so regular keyboard input keeps working and later IME
// commits do not overwrite stale ranges.
func TestIMECompositionClearedOnActions(t *testing.T) {
	t.Run("buffer switch clears markedActive so keys work in new buffer", func(t *testing.T) {
		ct := newEditorTest(t, "", "first|")
		defer ct.tt.Close()
		ed := &ct.st.ed

		ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		ct.tt.Frame()
		if !ct.st.Composing() {
			t.Fatal("editor is not composing after SetMarkedText")
		}

		// Switch the mounted editor to a second buffer while composing.
		ct.st.Buffer = NewBuffer("second")
		ct.tt.Frame()
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("composition survived buffer switch: Composing=%v markedActive=%v", ct.st.Composing(), ed.markedActive)
		}

		// Regular non-modifier keys (Enter, Backspace, arrows) must work.
		ct.st.Select(6, 6)
		ct.tt.Frame()
		ct.key(0, ui.KeyEnter)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "second\n" {
			t.Fatalf("Enter dead after buffer switch during IME: got %q, want %q", got, "second\n")
		}
		ct.key(0, ui.KeyBackspace)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "second" {
			t.Fatalf("Backspace dead after buffer switch during IME: got %q, want %q", got, "second")
		}
	})

	t.Run("undo while composing clears markedActive and restores keys", func(t *testing.T) {
		ct := newEditorTest(t, "", "hello |")
		defer ct.tt.Close()
		ed := &ct.st.ed

		ed.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
		ct.tt.Frame()

		ct.key(ui.Cmd, ui.KeyZ)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "hello " {
			t.Fatalf("after Cmd+Z: got %q, want %q", got, "hello ")
		}
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("markedActive stayed set after Undo: Composing=%v markedActive=%v", ct.st.Composing(), ed.markedActive)
		}

		ct.key(0, ui.KeyBackspace)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "hello" {
			t.Fatalf("Backspace dead after Undo during IME: got %q, want %q", got, "hello")
		}
	})

	t.Run("selectAll, cut, and paste while composing clear markedActive", func(t *testing.T) {
		ct := newEditorTest(t, "", "hello |")
		defer ct.tt.Close()
		ed := &ct.st.ed

		// SelectAll while composing.
		ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		ct.tt.Frame()
		ct.key(ui.Cmd, ui.KeyA)
		ct.tt.Frame()
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("markedActive stayed set after SelectAll: markedActive=%v", ed.markedActive)
		}
		ct.key(0, ui.KeyBackspace)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "" {
			t.Fatalf("Backspace after Cmd+A during IME left %q, want empty", got)
		}

		// Paste while composing.
		ct.tt.SetClipboard("world")
		ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		ct.tt.Frame()
		ct.key(ui.Cmd, ui.KeyV)
		ct.tt.Frame()
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("markedActive stayed set after Paste: markedActive=%v", ed.markedActive)
		}
		ct.key(0, ui.KeyEnter)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "niworld\n" {
			t.Fatalf("Enter after Paste during IME left %q, want %q", got, "niworld\n")
		}

		// Cut while composing (caret on line 2 cuts line 2 and its preceding newline).
		ed.SetMarkedText(nil, "hao", ui.TextInputRange{Start: 3, End: 3})
		ct.tt.Frame()
		ct.key(ui.Cmd, ui.KeyX)
		ct.tt.Frame()
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("markedActive stayed set after Cut: markedActive=%v", ed.markedActive)
		}
		if got := ct.st.Buffer.String(); got != "niworld" {
			t.Fatalf("buffer after Cut = %q, want %q", got, "niworld")
		}
		ct.key(0, ui.KeyEnter)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "niworld\n" {
			t.Fatalf("Enter after Cut during IME left %q, want %q", got, "niworld\n")
		}
	})

	t.Run("clicking elsewhere while composing clears markedActive and moves target", func(t *testing.T) {
		ct := newEditorTest(t, "", "first |\nsecond")
		defer ct.tt.Close()
		ed := &ct.st.ed

		ed.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		ct.tt.Frame()

		// Click on line 2 ("second").
		cr, ok := ed.caretRect(len("first ni\nsec"))
		if !ok {
			t.Fatal("could not locate caret rect on line 2")
		}
		ct.tt.ClickAt(ed.textX+cr.X-ed.scrollX, float32(float64(cr.Y)-ed.scrollY)+cr.H/2)
		ct.tt.Frame()
		if ct.st.Composing() || ed.markedActive {
			t.Fatalf("markedActive stayed set after click: markedActive=%v", ed.markedActive)
		}

		// Next commit inserts at the clicked position on line 2, not line 1's old marked range.
		ed.ReplaceText(nil, "X")
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "first ni\nsecXond" {
			t.Fatalf("ReplaceText after click overwrote stale range: got %q, want %q", got, "first ni\nsecXond")
		}
	})
}

// SetMarkedText with reversed selected ranges or CRLF line breaks keeps
// ed.marked within exact buffer bounds and does not corrupt surrounding text.
func TestIMESetMarkedTextRangeAndCRLF(t *testing.T) {
	t.Run("reversed selected range keeps marked range exact", func(t *testing.T) {
		ct := newEditorTest(t, "", "abc|def")
		defer ct.tt.Close()
		ed := &ct.st.ed

		// Reversed selected range: Start > End inside "nihao".
		ed.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 2})
		ct.tt.Frame()
		start, end, ok := ct.st.MarkedRange()
		if !ok || start != 3 || end != 8 {
			t.Fatalf("MarkedRange = (%d, %d, %v), want (3, 8, true)", start, end, ok)
		}

		// Subsequent commit replaces only the composed range, never "abc" before it.
		ed.ReplaceText(nil, "你好")
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "abc你好def" {
			t.Fatalf("after commit with reversed selected: got %q, want %q", got, "abc你好def")
		}
	})

	t.Run("reversed selected at buffer start is never negative", func(t *testing.T) {
		ct := newEditorTest(t, "", "|xyz")
		defer ct.tt.Close()
		ed := &ct.st.ed

		ed.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 0})
		ct.tt.Frame()
		start, end, ok := ct.st.MarkedRange()
		if !ok || start != 0 || end != 5 {
			t.Fatalf("MarkedRange = (%d, %d, %v), want (0, 5, true)", start, end, ok)
		}
		ed.ReplaceText(nil, "ok")
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "okxyz" {
			t.Fatalf("after commit: got %q, want %q", got, "okxyz")
		}
	})

	t.Run("CRLF in SetMarkedText matches normalized buffer length", func(t *testing.T) {
		ct := newEditorTest(t, "", "hi|end")
		defer ct.tt.Close()
		ed := &ct.st.ed

		ed.SetMarkedText(nil, "a\r\nb", ui.TextInputRange{Start: 3, End: 3})
		ct.tt.Frame()
		start, end, ok := ct.st.MarkedRange()
		if !ok || start != 2 || end != 5 {
			t.Fatalf("MarkedRange for CRLF = (%d, %d, %v), want (2, 5, true)", start, end, ok)
		}
		ed.ReplaceText(nil, "Z")
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "hiZend" {
			t.Fatalf("after commit following CRLF preedit: got %q, want %q", got, "hiZend")
		}
	})
}
