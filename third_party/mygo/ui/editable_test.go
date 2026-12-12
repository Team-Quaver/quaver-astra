package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestEditableText(t *testing.T) {
	title := NewSignal("Untitled.md")
	changes := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			EditableText(title)
			Button("Other")
		})
		Watch(title.Get, func(_, _ string) { changes++ })
	}, 400, 300)
	changes = 0
	r, _ := tt.Find("Untitled.md")
	shown := tt.e.absRect(tt.e.n(tt.find("Untitled.md")).parent)
	tt.ClickCount(Point{r.X + 5, r.Y + 5}, 2)
	ed := editOfFocus(tt)
	if ed == nil {
		t.Fatal("a double click shows no input with the focus")
	}
	if a, b := ed.sel(); a != 0 || b != 8 {
		t.Fatalf("a double click selected %d to %d, not the name before .md", a, b)
	}
	if in := tt.e.absRect(ed.id); in.H != shown.H || in.Y != shown.Y || in.X != shown.X {
		t.Errorf("the input is at %+v, the text's box at %+v", in, shown)
	}
	tt.Type("Notes")
	if title.Peek() != "Untitled.md" {
		t.Fatalf("typing set the value: %q", title.Peek())
	}
	tt.Key(0, KeyTab)
	if title.Peek() != "Notes.md" || changes != 1 || tt.HasText("Untitled.md") {
		t.Fatalf("after Tab: %q (%d)", title.Peek(), changes)
	}
	if !tt.Focused("Other") {
		t.Error("Tab from the input did not go on to Other")
	}
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeyEnter)
	tt.Key(Cmd, KeyA)
	tt.Type("Plan")
	before := tt.Stats()
	tt.Key(0, KeyEnter)
	if title.Peek() != "Plan" || !tt.HasText("Plan") {
		t.Errorf("after Enter: %q", title.Peek())
	}
	if d := diff(tt.Stats(), before); d.Made > 3 {
		t.Errorf("ending an edit: %+v", d)
	}
	// Escape goes back, and the focus with it.
	tt.Key(0, KeyEnter)
	tt.Type("Nope")
	tt.Key(0, KeyEscape)
	if title.Peek() != "Plan" || !tt.HasText("Plan") || editOfFocus(tt) != nil {
		t.Errorf("after Escape: %q", title.Peek())
	}
	tt.Key(0, KeyEnter)
	if editOfFocus(tt) == nil {
		t.Error("Escape did not give the focus back to the text")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// editOfFocus returns the editor that has the focus, nil for none.
func editOfFocus(tt *Tester) *textEdit {
	ed, _ := tt.e.editor().(*textEdit)
	return ed
}

func TestEditableTextInRows(t *testing.T) {
	names := []*Signal[string]{}
	for i := range 20 {
		names = append(names, NewSignal(fmt.Sprintf("file%d.txt", i)))
	}
	sel := NewSignal(-1)
	var activated []int
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(20), self, func(i int, r ListRow) {
			EditableText(names[i])
			Text("kind")
		}).RowHeight(30).Select(sel).OnActivate(func(i int) { activated = append(activated, i) })
	}, 400, 400)
	// A click on a row not chosen chooses it, and the list keeps the
	// focus: the text takes none.
	tt.Click("file2.txt")
	if sel.Peek() != 2 || tt.e.focused != l.id {
		t.Fatalf("a click chose %d, focus on the list %v", sel.Peek(), tt.e.focused == l.id)
	}
	tt.Advance(time.Second)
	if editOfFocus(tt) != nil {
		t.Fatal("a click on a row not chosen edits it")
	}
	// F2 edits the text of the row chosen; Enter keeps it and gives the
	// focus back to the list.
	tt.Key(0, KeyF2)
	ed := editOfFocus(tt)
	if ed == nil {
		t.Fatal("F2 shows no input")
	}
	if a, b := ed.sel(); a != 0 || b != 5 {
		t.Errorf("F2 selected %d to %d", a, b)
	}
	tt.Type("notes")
	tt.Key(0, KeyEnter)
	if names[2].Peek() != "notes.txt" || tt.e.focused != l.id || len(activated) != 0 {
		t.Fatalf("after Enter: %q, focus on the list %v, activated %v", names[2].Peek(), tt.e.focused == l.id, activated)
	}
	// The keys move the rows again.
	tt.Key(0, KeyDown)
	if sel.Peek() != 3 {
		t.Errorf("Down after editing chose %d", sel.Peek())
	}
	// Enter: edits on macOS, activates elsewhere.
	tt.Key(0, KeyEnter)
	if macKeys {
		if editOfFocus(tt) == nil {
			t.Error("Enter on macOS shows no input")
		}
		tt.Key(0, KeyEscape)
		if names[3].Peek() != "file3.txt" || tt.e.focused != l.id {
			t.Errorf("Escape: %q", names[3].Peek())
		}
	} else if !slices.Equal(activated, []int{3}) || editOfFocus(tt) != nil {
		t.Errorf("Enter activated %v", activated)
	}
	// A click on the text of the row chosen edits it once a double click
	// could no longer come.
	tt.Click("file3.txt")
	if editOfFocus(tt) != nil {
		t.Fatal("edits at once")
	}
	tt.Advance(time.Second)
	if editOfFocus(tt) == nil {
		t.Fatal("a click on the text of the row chosen does not edit it")
	}
	tt.Key(0, KeyEscape)
	// A double click activates it, and does not edit.
	activated = nil
	r, _ := tt.Find("file3.txt")
	tt.ClickCount(Point{r.X + 5, r.Y + 5}, 2)
	tt.Advance(time.Second)
	if editOfFocus(tt) != nil || !slices.Equal(activated, []int{3}) {
		t.Errorf("a double click: editing %v, activated %v", editOfFocus(tt) != nil, activated)
	}
	// A click beside the text, on the row chosen, does not edit.
	b, _ := rowBox(l, 3)
	tt.ClickAt(Point{b.X + b.W - 5, b.Y + 5})
	tt.Advance(time.Second)
	if editOfFocus(tt) != nil {
		t.Error("a click beside the text edits it")
	}
}

func TestEditableTextPassesClicks(t *testing.T) {
	title := NewSignal("Card")
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			Box().Style(style.Padding(12)).OnClick(func() { clicks++ }).Children(func() {
				EditableText(title)
			})
		})
	}, 400, 300)
	tt.Click("Card")
	if clicks != 1 || !tt.Focused("Card") {
		t.Errorf("a click on the text: the card heard %d, the text focused %v", clicks, tt.Focused("Card"))
	}
}

// Outside a list, an EditableText leaves a click to the element around it
// that takes clicks, as a card choosing what it names, while it takes the
// focus, for Enter to edit it, and a double click edits it, its first
// click the card's.
func TestEditableTextLeavesClicksToItsContainer(t *testing.T) {
	name := NewSignal("Notes")
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(12), style.Align(style.Start)).OnClick(func() { clicks++ }).Children(func() {
			EditableText(name)
			Text("3 files")
		})
	}, 400, 300)
	tt.Click("3 files")
	if clicks != 1 {
		t.Fatalf("a click on the card's other text: the card heard %d clicks, want 1", clicks)
	}
	tt.Advance(time.Second)
	tt.Click("Notes")
	if clicks != 2 {
		t.Fatalf("a click on the name: the card heard %d clicks, want 2", clicks)
	}
	tt.Key(0, KeyEnter)
	tt.Key(Cmd, KeyA)
	tt.Type("Plan")
	tt.Key(0, KeyEnter)
	if name.Peek() != "Plan" {
		t.Fatalf("a click on the name, then Enter: the name is %q, want it edited", name.Peek())
	}
	tt.Advance(time.Second)
	r := textBox(tt, "Plan")
	tt.ClickCount(Point{r.X + 5, r.Y + 5}, 1)
	tt.ClickCount(Point{r.X + 5, r.Y + 5}, 2)
	tt.Key(Cmd, KeyA)
	tt.Type("Ideas")
	tt.Key(0, KeyEnter)
	if name.Peek() != "Ideas" || clicks != 3 {
		t.Errorf("a double click on the name: the name is %q, the card heard %d clicks; want it edited, and the first click the card's", name.Peek(), clicks)
	}
}

// With nothing around it that takes clicks, an EditableText keeps its own
// click.
func TestEditableTextKeepsItsClickAlone(t *testing.T) {
	name := NewSignal("Notes")
	clicks := 0
	tt := NewTester(func() {
		EditableText(name).OnClick(func() { clicks++ })
	}, 400, 300)
	tt.Click("Notes")
	if clicks != 1 {
		t.Fatalf("a click on an EditableText alone: it heard %d clicks, want 1", clicks)
	}
}
