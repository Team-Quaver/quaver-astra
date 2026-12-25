package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// countedPlacer counts how often the editor is laid out.
type countedPlacer struct {
	*editor
	n int
}

func (p *countedPlacer) Place(w, h float32) {
	p.n++
	p.editor.Place(w, h)
}

// TestReadingStateLaysNothingOut reads the editor from outside, as a
// minimap of the app's does while it draws: nothing changed, so the editor
// isn't laid out again, while an edit of the buffer that reading finds
// first still shows.
func TestReadingStateLaysNothingOut(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("one two\n", 50))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	placed := &countedPlacer{editor: &st.ed}
	st.ed.root.Placer(placed)
	// Not tt.Frame, which refreshes the State.
	for range 3 {
		tt.Tester.Frame()
	}
	for _, c := range []struct {
		name string
		read func()
	}{
		{"nothing", func() {}},
		{"Selections", func() { st.Selections() }},
		{"Selection", func() { st.Selection() }},
		{"Cursor", func() { st.Cursor() }},
		{"CursorPos", func() { st.CursorPos() }},
		{"SelectedText", func() { st.SelectedText() }},
		{"LineTop", func() { st.LineTop(20) }},
		{"Rect", func() { st.Rect(3) }},
		{"OffsetAt", func() { st.OffsetAt(ui.Point{X: 100, Y: 10}) }},
		{"FindMatches", func() { st.FindMatches() }},
		{"Blocks", func() { st.Blocks() }},
		{"LineStyles", func() { st.LineStyles() }},
		{"Version", func() { st.Version() }},
	} {
		placed.n = 0
		c.read()
		tt.Tester.Frame()
		if placed.n != 0 {
			t.Errorf("reading %s laid the editor out %d times", c.name, placed.n)
		}
	}

	placed.n = 0
	st.Buffer.Edit(Edit{Text: "new\n"})
	if got := st.LineTop(1); got <= 0 {
		t.Errorf("line 1 at %v", got)
	}
	tt.Tester.Frame()
	if placed.n == 0 {
		t.Error("an edit read before the frame isn't laid out")
	}
}

// TestSetFindQueryShows sets the query while the find bar is open: its
// matches show in the next frame, without another call of the State.
func TestSetFindQueryShows(t *testing.T) {
	st := &State{Buffer: NewBuffer("cat dog dog\n")}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	st.Find("cat")
	tt.Frame()
	placed := &countedPlacer{editor: &st.ed}
	st.ed.root.Placer(placed)
	for range 3 {
		tt.Tester.Frame()
	}
	placed.n = 0
	st.SetFindQuery(FindQuery{Text: "dog"})
	if n, _ := st.FindMatches(); n != 2 {
		t.Errorf("%d matches, want 2", n)
	}
	tt.Tester.Frame()
	if placed.n == 0 {
		t.Error("the new query's matches aren't laid out")
	}
}
