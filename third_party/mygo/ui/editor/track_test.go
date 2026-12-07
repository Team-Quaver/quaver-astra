package editor

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A binding reading the State's caret and version, and a diff's stats,
// follows the edits and the caret: an app's status bar.
func TestBindingsFollowTheEditor(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	d := &DiffState{Old: NewBuffer("one\ntwo\n"), New: st.Buffer}
	runs := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				runs++
				st.Version()
				p := st.CursorPos()
				added, deleted := d.Stats()
				return fmt.Sprintf("Ln %d, Col %d +%d -%d modified %v", p.Line+1, p.Col+1, added, deleted, st.Buffer.Modified())
			})
		})
	}, 500, 300)
	if !tt.HasText("Ln 1, Col 1 +0 -0 modified false") {
		t.Fatalf("the status shows %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 200, Y: 5})
	tt.Type("x")
	if !tt.HasText("Ln 1, Col 5 +1 -1 modified true") {
		t.Fatalf("after typing, the status shows %q", tt.Texts())
	}
	before := runs
	// Painting, blinking and scrolling do not run it.
	tt.Advance(2 * blinkInterval)
	if runs != before {
		t.Fatalf("the status ran %d times as the caret blinked", runs-before)
	}
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("Ln 2, Col 4 +1 -1 modified true") {
		t.Fatalf("after moving down, the status shows %q", tt.Texts())
	}
}
