package ui_test

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noteEditor is a text editor of a package outside ui, which keeps and
// draws its own text: what it tells assistive technology it tells with
// ui's public API alone.
type noteEditor struct {
	text     string
	sel      [2]int
	describe int // how many times assistive technology read its text
}

// accessText tells the editor's text, its selection, a bold word and a
// link, and where its two lines show.
func (ed *noteEditor) accessText(t *ui.AccessText) {
	ed.describe++
	t.Value = ed.text
	t.SelStart, t.SelEnd = ed.sel[0], ed.sel[1]
	t.Runs = append(t.Runs,
		ui.AccessTextRun{Start: 6, End: 10, Weight: style.Bold},
		ui.AccessTextRun{Start: 11, End: 15, Underline: true, Color: style.RGB(0, 0, 255), Link: "https://example.com"},
	)
	t.Lines = append(t.Lines,
		ui.AccessTextLine{Line: 0, Bounds: ui.Rect{X: 4, Y: 4, W: 192, H: 20}},
		ui.AccessTextLine{Line: 1, Bounds: ui.Rect{X: 4, Y: 24, W: 192, H: 20}},
	)
}

// TestCustomAccessibleWidget builds widgets of their own outside package
// ui, an editor and a dial, and checks what assistive technology reads
// of them: roles, names, values, states, ranges, the editor's text,
// selection, formats and lines, the children it adds, and what the view
// announces.
func TestCustomAccessibleWidget(t *testing.T) {
	ed := &noteEditor{text: "Hello bold\nlink", sel: [2]int{6, 10}}
	var field ui.Element
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Column().Style(style.Padding(10)).Children(func() {
			field = ui.Box().Style(style.Width(200), style.Height(60)).Focusable().
				Role(ui.RoleTextField).Label("Notes").Multiline(true).Placeholder("Write something").
				AccessText(ed.accessText).
				AccessChildren(func(add func(ui.AccessChild)) {
					add(ui.AccessChild{Key: 1, Role: ui.RoleInsertion, Label: "link", Description: "Added", Bounds: ui.Rect{X: 4, Y: 24, W: 40, H: 20}})
				})
			ui.Box().Style(style.Width(40), style.Height(40)).Focusable().
				Role(ui.RoleSlider).Label("Volume").Range(0, 10, 3.0).Step(1).Value("3 of 10").Orientation(ui.Vertical)
			ui.Button("Save").OnClick(func() { c.Announce("Saved") })
		})
	}, 300, 200)
	if ed.describe != 0 {
		t.Fatalf("the editor's text was described %d times with no assistive technology reading", ed.describe)
	}

	a, ok := tt.AccessByRole(ui.RoleTextField, "Notes")
	if !ok {
		t.Fatalf("no text field Notes in %+v", tt.AccessAll())
	}
	if a.Value != ed.text || a.SelStart != 6 || a.SelEnd != 10 || a.Placeholder != "Write something" || !a.Multiline || !a.Focusable {
		t.Errorf("the editor reads as %+v", a)
	}
	wantRuns := []ui.AccessTextRun{
		{Start: 6, End: 10, Weight: style.Bold},
		{Start: 11, End: 15, Underline: true, Color: style.RGB(0, 0, 255), Link: "https://example.com"},
	}
	if !slices.Equal(a.TextRuns, wantRuns) {
		t.Errorf("the editor's runs: %+v, want %+v", a.TextRuns, wantRuns)
	}
	box := a.UnclippedBounds
	wantLines := []ui.AccessTextLine{
		{Line: 0, Bounds: ui.Rect{X: box.X + 4, Y: box.Y + 4, W: 192, H: 20}},
		{Line: 1, Bounds: ui.Rect{X: box.X + 4, Y: box.Y + 24, W: 192, H: 20}},
	}
	if !slices.Equal(a.Lines, wantLines) {
		t.Errorf("the editor's lines: %+v, want %+v at %v", a.Lines, wantLines, box)
	}

	// The child it adds is read inside it, after it, as an element of its
	// own, in the editor's box.
	var names []string
	for _, n := range tt.AccessAll() {
		names = append(names, n.Name)
	}
	if i := slices.Index(names, "Notes"); i < 0 || i+1 >= len(names) || names[i+1] != "link" {
		t.Errorf("the elements read in order: %q, want link after Notes", names)
	}
	child, ok := tt.AccessByRole(ui.RoleInsertion, "link")
	if !ok || child.Description != "Added" || child.Bounds != (ui.Rect{X: box.X + 4, Y: box.Y + 24, W: 40, H: 20}) {
		t.Errorf("the added line reads as %+v, %v", child, ok)
	}
	if a.ID == 0 || a.ParentID != 0 || child.ID == 0 || child.ID == a.ID || child.ParentID != a.ID {
		t.Errorf("IDs: Notes=(%d, parent %d), link=(%d, parent %d)", a.ID, a.ParentID, child.ID, child.ParentID)
	}

	dial, ok := tt.AccessByRole(ui.RoleSlider, "Volume")
	if !ok || dial.Min != 0 || dial.Max != 10 || dial.Now != 3 || dial.Step != 1 || dial.Value != "3 of 10" || !dial.Vertical || !dial.Focusable {
		t.Errorf("the dial reads as %+v, %v", dial, ok)
	}

	// Emptied, the text reads as its placeholder, the selection and the
	// runs it gives cut to the text, and the node IDs stay the same.
	ed.text = ""
	field.Repaint()
	tt.Frame()
	a2, _ := tt.AccessByRole(ui.RoleTextField, "Notes")
	if a2.Value != "" || a2.SelStart != 0 || a2.SelEnd != 0 || len(a2.TextRuns) != 0 || a2.Placeholder != "Write something" {
		t.Errorf("emptied, the editor reads as %+v", a2)
	}
	if child2, ok := tt.AccessByRole(ui.RoleInsertion, "link"); !ok || a2.ID != a.ID || child2.ID != child.ID || child2.ParentID != a.ID {
		t.Errorf("IDs after repaint: Notes=%d (want %d), link=(%d, parent %d; want %d, parent %d)", a2.ID, a.ID, child2.ID, child2.ParentID, child.ID, a.ID)
	}

	tt.Click("Save")
	if got := tt.Announcements(); !slices.Contains(got, "Saved") {
		t.Errorf("announced %q, want Saved", got)
	}
}
