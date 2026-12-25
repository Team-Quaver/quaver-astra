package editor

import (
	"strings"
	"testing"
)

// Inlays that wrap a line out of view onto another row, or no longer do,
// change the height of the text at once, not once the line shows.
func TestInlaysOutOfViewWrap(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("value\n", 1000))
	ed := &ct.st.ed
	ct.st.SoftWrap = true
	ct.st.SetScrollY(float64(ed.view.lineHeight) * 900)
	ct.st.Refresh()
	ct.tt.Frame()
	ct.tt.Frame()
	before := ed.view.heights.total()
	// Neither in view nor the caret's, whose line is laid out anyway.
	const line = 500
	hint := []Inlay{{Offset: ed.view.text.LineEnd(line), Text: strings.Repeat(" hint", 40), Trailing: true}}
	ct.st.SetInlays(hint)
	ct.tt.Frame()
	rows := ed.view.heights.wraps.rows(line)
	if want := len(ed.view.line(line).rows); want < 2 || rows != want {
		t.Fatalf("the line with the hint counts %d rows, and has %d", rows, want)
	}
	if got, want := ed.view.heights.total()-before, float64(rows-1)*float64(ed.view.lineHeight); got != want {
		t.Fatalf("the text is %v higher with the hint, want %v", got, want)
	}
	ct.st.SetInlays(nil)
	ct.tt.Frame()
	if got := ed.view.heights.total(); got != before {
		t.Fatalf("the text is %v high without the hint, want %v", got, before)
	}
}
