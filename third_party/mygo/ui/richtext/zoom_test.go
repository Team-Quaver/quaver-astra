package richtext

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A parent pose must not move a link's hit target or the caret rectangle
// an input method is given. Both are checked against the editor's own
// LocalToWindow, which applies the pose once. The unposed editor fixes the
// point; each pose is a new editor.
func TestScaledEditorLinkAndCaret(t *testing.T) {
	const prefix = "First line.\nSome moderately long text then "
	poses := []struct {
		name string
		attr s.Attr
	}{
		{"unposed", s.Attr{}},
		{"0.7", s.Scale(.7)},
		{"1.8", s.Scale(1.8)},
		{"rotated", s.Rotate(30)},
		{"translated", s.Of(s.X(24), s.Y(-16))},
	}
	var link, caret ui.Point
	for _, pose := range poses {
		doc := NewDocument(NewText(""))
		doc.Edit(func(e *Edit) {
			e.ReplaceString(0, 0, prefix, Attributes{})
			e.ReplaceString(len([]rune(prefix)), len([]rune(prefix)), "a link", Attributes{Link: "https://example.org"})
			n := doc.Text().Len()
			e.ReplaceString(n, n, " and the ending.\nSecond line", Attributes{})
		})
		var field ui.Element
		view := ui.NewTester(func() {
			ui.Box().Style(s.Width(390), s.Height(160), s.Margin(40, 0, 0, 35), s.Origin(0, 0), pose.attr).Children(func() {
				field = EditorBase(doc).AutoFocus()
			})
		}, 800, 400)

		doc.SetSelection(len([]rune(prefix))+3, len([]rune(prefix))+3)
		view.Frame()
		r, ok := doc.CaretRect()
		if !ok {
			t.Fatalf("%s: link caret is not in view", pose.name)
		}
		// CaretRect is the editor's own, from its top left: the point a
		// pose must keep hitting the same rune.
		if pose.name == "unposed" {
			link = ui.Point{X: r.X, Y: r.Y + r.H/2}
		}
		x, y := field.LocalToWindow(link.X, link.Y)
		view.MoveTo(ui.Point{X: x, Y: y})
		if got := view.Cursor(); got != s.CursorPointer {
			t.Errorf("%s: link hover cursor %v, want %v", pose.name, got, s.CursorPointer)
		}

		doc.SetSelection(doc.Text().Len()-4, doc.Text().Len()-4)
		view.Frame()
		r, ok = view.TextCaret()
		if !ok {
			t.Fatalf("%s: no system caret", pose.name)
		}
		// The caret's own point, not a corner of the box a rotation
		// bounds it with.
		if pose.name == "unposed" {
			caret.X, caret.Y, _ = field.WindowToLocal(r.X+r.W/2, r.Y+r.H/2)
		}
		x, y = field.LocalToWindow(caret.X, caret.Y)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if d := math.Hypot(float64(cx-x), float64(cy-y)); d > 1 {
			t.Errorf("%s: system caret (%.2f, %.2f), want (%.2f, %.2f)", pose.name, cx, cy, x, y)
		}
	}
}

// A press in a posed editor puts the caret at the rune under the pointer,
// a click on a link opens it, a drag selects to the rune it ends on, and a
// right-click outside the selection moves the caret there: the pointer
// reaches the editor where the pose shows it, and the editor hit-tests in
// the box the layout gave it.
func TestPosedEditorPointer(t *testing.T) {
	const prefix = "First line.\nSome moderately long text then "
	for i, attr := range []s.Attr{{}, s.Scale(.7), s.Scale(1.8), s.Rotate(30), s.Of(s.X(24), s.Y(-16))} {
		doc := NewDocument(NewText(prefix).
			Append("a link", Attributes{Link: "https://example.org"}).
			Append(" and the ending.\nSecond line", Attributes{}))
		var field ui.Element
		var opened []string
		view := ui.NewTester(func() {
			ui.Box().Style(s.Width(390), s.Height(160), s.Margin(40, 0, 0, 35), s.Origin(0, 0), attr).Children(func() {
				field = EditorBase(doc, EditorOptions{OnLink: func(url string) { opened = append(opened, url) }}).AutoFocus()
			})
		}, 800, 400)
		// at is the window's point of rune n, where the pose shows it.
		at := func(n int) ui.Point {
			doc.SetSelection(n, n)
			view.Frame()
			r, ok := doc.CaretRect()
			if !ok {
				t.Fatalf("pose %d: rune %d not in view", i, n)
			}
			x, y := field.LocalToWindow(r.X+1, r.Y+r.H/2)
			return ui.Point{X: x, Y: y}
		}
		link, end := len([]rune(prefix))+3, doc.Text().Len()-4
		p, q := at(link), at(end)
		doc.SetSelection(0, 0)
		view.Frame()
		view.ClickAt(p)
		if a, b := doc.Selection(); a != link || b != link {
			t.Errorf("pose %d: press put the selection at %d..%d, want %d", i, a, b, link)
		}
		if len(opened) != 1 {
			t.Errorf("pose %d: the click on the link opened %q", i, opened)
		}
		view.Drag(p, q)
		if a, b := doc.Selection(); a != link || b != end {
			t.Errorf("pose %d: the drag selected %d..%d, want %d..%d", i, a, b, link, end)
		}
		doc.SetSelection(0, 0)
		view.Frame()
		view.RightClickAt(q)
		if a, b := doc.Selection(); a != end || b != end {
			t.Errorf("pose %d: the right-click put the selection at %d..%d, want %d", i, a, b, end)
		}
		view.Close()
	}
}
