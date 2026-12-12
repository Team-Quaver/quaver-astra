package markdown

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestClickFocusesTheText: as before 1.0, a click on a Markdown view's
// text gives the focus to that text, which assistive technology reads,
// and a heading is read as a heading of its level.
func TestClickFocusesTheText(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(10)).Children(func() {
			ui.Button("Before")
			View("## Title\n\nSome words in a paragraph.\n\n- one\n- two\n", nil)
		})
	}, 500, 400)
	for _, s := range []string{"Title", "Some words in a paragraph.", "one"} {
		tt.Click("Before")
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
		focused := ""
		for _, a := range tt.AccessAll() {
			if a.Focused {
				focused = a.Name
			}
		}
		if focused != s {
			t.Errorf("a click on %q focuses %q", s, focused)
		}
	}
	a, ok := tt.AccessByRole(ui.RoleHeading, "Title")
	if !ok || a.Level != 2 {
		t.Errorf("the heading: %v, level %d", ok, a.Level)
	}
}
