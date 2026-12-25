package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const footnoteBackLabel = "Return to footnote reference"

func TestViewFootnoteReturn(t *testing.T) {
	gap := strings.Repeat("A paragraph between the references.\n\n", 16)
	source := "First.[^note]\n\n" + gap + "Second.[^note]\n\n" + gap + "[^note]: The note's text.\n"
	tt, _, shows, top := anchorView(t, source, &Options{})
	if err := tt.Click("[1]"); err != nil {
		t.Fatal(err)
	}
	returned := func(ref string) {
		t.Helper()
		if !shows("The note's text.") || !tt.Focused(footnoteBackLabel) {
			t.Fatal("opening the note did not reveal it and focus its return link")
		}
		tt.Key(0, ui.KeyEnter)
		if !shows(ref) || !tt.Focused("[1]") {
			t.Fatalf("the return link did not reveal and focus the reference at %q", ref)
		}
	}
	returned("First.[1]")
	tt.Key(0, ui.KeyTab)
	if !shows("Second.[1]") {
		t.Fatal("Tab did not reach the second reference")
	}
	tt.Key(0, ui.KeyEnter)
	if !shows("The note's text.") || !tt.Focused(footnoteBackLabel) {
		t.Fatal("opening the note from the second reference did not focus its return link")
	}
	// Leaving the return link open and following the first reference updates
	// the return target and refocuses the existing return link.
	top()
	if err := tt.Click("[1]"); err != nil {
		t.Fatal(err)
	}
	returned("First.[1]")
	tt.Key(0, ui.KeyTab)
	if !shows("Second.[1]") {
		t.Fatal("Tab did not reach the second reference")
	}
	tt.Key(0, ui.KeyEnter)
	returned("Second.[1]")
	if len(tt.OpenedURLs()) != 0 {
		t.Fatalf("footnote navigation opened %v", tt.OpenedURLs())
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestViewFootnoteReturnWithChangingSource(t *testing.T) {
	src := ui.NewSignal("First.[^note]\n\n[^note]: The note.\n\n")
	done := ui.NewSignal(false)
	o := Options{Reveal: &Reveal{Unit: AtOnce, Fade: -1}}
	tt := ui.NewTester(func() {
		Stream(src, done, &o)
	}, 400, 240)
	if err := tt.Click("[1]"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused(footnoteBackLabel) {
		t.Fatal("opening a note in a stream did not focus the return link")
	}
	src.Set(src.Peek() + "More text.")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleLink, footnoteBackLabel); !ok {
		t.Fatal("appending Markdown lost the open note's accessible return link")
	}
	if !tt.Focused(footnoteBackLabel) {
		t.Fatal("appending Markdown moved focus from its return link")
	}
	done.Set(true)
	tt.Frame()
	if !tt.Focused(footnoteBackLabel) {
		t.Fatal("finishing the stream lost the focused return link")
	}
	if err := tt.Click("The note."); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); strings.Contains(got, "↩") || !strings.Contains(got, "The note.") {
		t.Fatalf("copying selected text with an open note gave %q", got)
	}
	src.Set("Other.[^note]\n\n[^note]: Another document's note.\n")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleLink, footnoteBackLabel); ok {
		t.Fatal("the replacement document inherited a return link")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
