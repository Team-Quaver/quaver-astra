package editor

import (
	"strings"
	"testing"
)

// The rows after a wrapped line's first start as far in as the line, at
// the left edge, or a level deeper, as WrapIndent says (#3650), and
// changing it wraps the lines again.
func TestCodeEditorWrapIndent(t *testing.T) {
	long := strings.Repeat("word ", 60)
	ct := newEditorTest(t, "", "        "+long+"\n\t\t"+long+"\n")
	ct.st.SoftWrap = true
	ct.st.TabSize = 4
	v := &ct.st.ed.view
	space := v.widths.width(" ")
	for _, c := range []struct {
		mode    WrapIndent
		columns float32
	}{
		{WrapIndentSame, 8}, {WrapIndentNone, 0}, {WrapIndentDeeper, 12}, {WrapIndentSame, 8},
	} {
		ct.st.WrapIndent = c.mode
		ct.tt.Frame()
		for line := range 2 {
			rows := v.line(line).rows
			if len(rows) < 2 {
				t.Fatalf("mode %d: line %d is not wrapped", c.mode, line)
			}
			if rows[0].indent != 0 {
				t.Errorf("mode %d: line %d: first row indented %v", c.mode, line, rows[0].indent)
			}
			for i, r := range rows[1:] {
				if r.indent != c.columns*space {
					t.Errorf("mode %d: line %d: row %d indented %v, want %v", c.mode, line, i+1, r.indent, c.columns*space)
				}
			}
		}
		checkRowsFit(t, v)
	}
}
