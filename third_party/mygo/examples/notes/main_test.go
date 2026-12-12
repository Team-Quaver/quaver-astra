package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// tester shows the app with the welcome note, without saving it.
func tester(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp([]*note{{ID: 1, Text: welcome()}})
	tt := ui.NewTester(a.view, 900, 640)
	if dir := os.Getenv("NOTES_PNG"); dir != "" {
		t.Cleanup(func() {
			tt.SetScale(2)
			f, err := os.Create(filepath.Join(dir, t.Name()+".png"))
			if err == nil {
				png.Encode(f, tt.Image())
				f.Close()
			}
		})
	}
	return a, tt
}

// The view runs without a window: a new note takes a title and a list
// typed with Markdown, and its title shows in the sidebar.
func TestNotes(t *testing.T) {
	a, tt := tester(t)
	if err := tt.Click("New"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("Note"); err != nil {
		t.Fatal(err)
	}
	for _, r := range "Shopping\n- milk" {
		if r == '\n' {
			tt.Key(0, ui.KeyEnter)
			continue
		}
		tt.Type(string(r))
	}
	n := a.current()
	if got := n.title(); got != "Shopping" {
		t.Errorf("title %q", got)
	}
	if md := n.document().Text().Markdown(); !strings.Contains(md, "# Shopping") || !strings.Contains(md, "- milk") {
		t.Errorf("Markdown %q", md)
	}
	if !tt.HasText("Shopping") || !tt.HasText("Welcome to Notes") {
		t.Errorf("the sidebar shows %q", tt.Texts())
	}
	// The welcome note is still there, and shows again when chosen.
	if err := tt.Click("Welcome to Notes"); err != nil {
		t.Fatal(err)
	}
	if got := a.current().ID; got != 1 {
		t.Errorf("chose note %d", got)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside bindings, at %v", u)
	}
}

// The paragraph style menu makes the paragraph of the caret a heading,
// and the toolbar's buttons format the selection.
func TestParagraphStyle(t *testing.T) {
	a, tt := tester(t)
	doc := a.current().document()
	doc.SetSelection(20, 20) // in the second paragraph
	tt.Frame()
	if err := tt.Click("Paragraph style"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Subheading"); err != nil {
		if err := tt.Click("Subheading"); err != nil {
			t.Fatal(err)
		}
	}
	if got := doc.Formatting().Paragraph.Heading; got != 3 {
		t.Errorf("heading %d after choosing Subheading, want 3", got)
	}
	doc.SetSelection(0, 7)
	tt.Frame()
	if err := tt.Click("I"); err != nil {
		t.Fatal(err)
	}
	if doc.Formatting().Italic != richtext.FormatOn {
		t.Errorf("the I button left %+v", doc.Formatting())
	}
}
