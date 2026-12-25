package richtext

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TaskInset gives a task's text room past its list's indent, its box in
// that room's first em: the text starts there, a click on the box there
// checks the task, and a click in the indent before it doesn't. Zero
// keeps the text where a bullet's is, the box in the indent.
func TestTaskInsetSetsTheTasksText(t *testing.T) {
	for _, c := range []struct {
		inset float32
		want  float32 // the text's start
	}{
		{0, 20},
		{1.5, 20 + 15},
		{0.5, 30},
	} {
		doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "todo"}}, Style: ParagraphStyle{List: Tasks}}))
		th := Theme{Indent: 2, TaskInset: c.inset}
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				EditorBase(doc, EditorOptions{FontSize: 10, Theme: &th})
			})
		}, 300, 200)
		doc.SetSelection(0, 0)
		tt.Frame()
		caret, ok := doc.CaretRect()
		if !ok {
			t.Fatal("no caret")
		}
		if d := caret.X - c.want; d < -0.5 || d > 0.5 {
			t.Errorf("TaskInset %v: the task's text starts at %v, want %v", c.inset, caret.X, c.want)
		}
		if c.inset > 0 {
			y := caret.Y + caret.H/2
			tt.ClickAt(ui.Point{X: 10, Y: y}) // in the indent, before the box
			tt.Advance(time.Second)
			if doc.Text().ParagraphStyleAt(0).Checked {
				t.Error("a click in the indent before the box checked the task")
			}
			tt.ClickAt(ui.Point{X: caret.X + 1, Y: y})
			tt.Advance(time.Second)
			if doc.Text().ParagraphStyleAt(0).Checked {
				t.Error("clicking the text checked the task")
			}
			tt.ClickAt(ui.Point{X: 25, Y: y}) // the box's em
			tt.Advance(time.Second)
			if !doc.Text().ParagraphStyleAt(0).Checked {
				t.Error("a click on the box left the task unchecked")
			}
		}
		tt.Close()
	}
}
