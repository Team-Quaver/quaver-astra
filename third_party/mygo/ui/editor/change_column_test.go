package editor

import (
	"bytes"
	"testing"
)

// Neither the text nor the line numbers move as the base arrives: with no
// change to mark, the editor paints the same before and after.
func TestChangeColumnKeepsTheEditorStill(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntwo\n")
	st := ct.st
	st.ChangeColumn = true
	st.Refresh()
	ct.tt.Frame()
	textX, before := st.TextX(), ct.tt.Image()
	st.DiffBase = NewBuffer(st.Buffer.String())
	st.Refresh()
	ct.tt.Frame()
	if got := st.TextX(); got != textX {
		t.Errorf("the text moved from %v to %v", textX, got)
	}
	if !bytes.Equal(before.Pix, ct.tt.Image().Pix) {
		t.Error("the editor paints differently once the base arrived")
	}
}
