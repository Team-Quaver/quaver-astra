package editor

import (
	"testing"

	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/ui"
)

// A split diff has one find bar, which counts and steps through the matches
// of both sides.
func TestDiffSplitFindSearchesBothSides(t *testing.T) {
	d := &DiffState{Old: NewBuffer("needle old\nsame\n"), New: NewBuffer("new\nsame needle\nneedle\n"), Layout: DiffSplit, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	// On the new side, with "needle" as the query.
	tt.ClickAt(700, d.eds[1].view.lineHeight/2)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("needle")
	tt.Frame()
	tt.Frame()
	finds := 0
	for _, n := range uihook.AccessTree(tt.Tester).Nodes {
		if n.Role == ui.RoleGroup && n.Label == "Find" {
			finds++
		}
	}
	if finds != 1 {
		t.Fatalf("%d find bars, want one", finds)
	}
	count := func() (int, int) {
		f := &d.eds[1].find
		return f.together()
	}
	total, first := count()
	if total != 3 {
		t.Fatalf("counted %d matches, want 3 (old %v, new %v)", total, d.eds[0].find.matches, d.eds[1].find.matches)
	}
	if !tt.HasText(d.eds[1].find.status(d.eds[1].texts)) {
		t.Fatalf("the bar does not say %q: %v", d.eds[1].find.status(d.eds[1].texts), tt.Texts())
	}
	seen := map[int]bool{first: true}
	for range 2 {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		_, at := count()
		seen[at] = true
	}
	if len(seen) != 3 {
		t.Fatalf("stepping visited %v, want every match of both sides", seen)
	}
	// The current match is lit on one side alone.
	if d.eds[0].find.ownsCurrent() == d.eds[1].find.ownsCurrent() {
		t.Fatal("both sides, or neither, hold the current match")
	}
	// Escape closes the one search.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if d.eds[0].find.open || d.eds[1].find.open {
		t.Fatalf("still open: old %v, new %v", d.eds[0].find.open, d.eds[1].find.open)
	}
}

// Cmd+F on the old side opens the one bar, and Escape there closes it.
func TestDiffSplitFindFromTheOldSide(t *testing.T) {
	d := &DiffState{Old: NewBuffer("alpha\nbeta\n"), New: NewBuffer("alpha\ngamma\n"), Layout: DiffSplit, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	tt.ClickAt(200, d.eds[0].view.lineHeight/2)
	tt.Frame()
	if d.ActiveSide() != DiffOld {
		t.Fatal("the old side is not active")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	if !d.eds[1].find.open || d.eds[1].find.query != "alpha" {
		t.Fatalf("the new side's bar: open %v, query %q", d.eds[1].find.open, d.eds[1].find.query)
	}
	if !d.eds[1].parts.findOpen.Peek() || d.eds[0].parts.findOpen.Peek() {
		t.Fatal("the bar is not the new side's alone")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("beta")
	tt.Frame()
	tt.Frame()
	if q := d.eds[0].find.query; q != "beta" || len(d.eds[0].find.matches) != 1 {
		t.Fatalf("the old side follows %q, %v", q, d.eds[0].find.matches)
	}
}

// Find Next with the keyboard on the old side steps the one search from
// its caret: the bar counts the match it reaches, which alone is lit as
// the current one, and Escape there closes the search on both sides.
func TestDiffSplitFindNextFromTheOldSide(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a needle\nb needle\n"), New: NewBuffer("needle c\nb needle\n"), Layout: DiffSplit, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	tt.ClickAt(700, d.eds[1].view.lineHeight/2)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("needle")
	tt.Frame()
	if total, _ := d.eds[1].find.together(); total != 4 {
		t.Fatalf("counted %d matches, want 4", total)
	}
	// The keyboard on the old side, its caret at its start.
	tt.ClickAt(200, d.eds[0].view.lineHeight/2)
	d.eds[0].setSels([]sel{d.eds[0].newSel(0, 0)}, revealNone)
	for _, want := range []int{0, 1, 2} {
		// Find Next, as its key does (Cmd+G on macOS, F3 elsewhere).
		d.Run(FindNext)
		tt.Frame()
		if _, at := d.eds[1].find.together(); at != want {
			t.Fatalf("Find Next on the old side: the bar is at match %d, want %d", at, want)
		}
		if old := want < 2; d.eds[0].find.ownsCurrent() != old || d.eds[1].find.ownsCurrent() == old {
			t.Fatalf("match %d: lit as current on the old side %v, the new %v", want, d.eds[0].find.ownsCurrent(), d.eds[1].find.ownsCurrent())
		}
	}
	if d.ActiveSide() != DiffOld {
		t.Fatal("the old side lost the keyboard")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if d.eds[0].find.open || d.eds[1].find.open {
		t.Fatalf("Escape on the old side left the search open: old %v, new %v", d.eds[0].find.open, d.eds[1].find.open)
	}
}

// Replace with the current match on the old side, which is read-only,
// replaces nothing and goes on to the next match.
func TestDiffSplitReplaceSkipsTheOldSide(t *testing.T) {
	d := &DiffState{Old: NewBuffer("needle\nold\n"), New: NewBuffer("needle x\nnew\n"), Layout: DiffSplit, Editable: true, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 1200, 400)
	tt.Frame()
	tt.Frame()
	tt.ClickAt(700, d.eds[1].view.lineHeight/2)
	d.Find("needle")
	tt.Frame()
	f := &d.eds[1].find
	// On the new side's match, its text selected; then on to the old side's.
	for f.onPeer {
		f.step(&d.eds[1], 1)
	}
	f.step(&d.eds[1], 1)
	if !f.onPeer || d.eds[1].selectedText() != "needle" {
		t.Fatalf("not on the old side's match with the new side's selected: onPeer %v, new side selects %q", f.onPeer, d.eds[1].selectedText())
	}
	f.replace = "pin"
	f.replaceOne(&d.eds[1])
	tt.Frame()
	if got := d.New.String(); got != "needle x\nnew\n" {
		t.Fatalf("Replace on the old side's match changed the new text to %q", got)
	}
	if f.onPeer {
		t.Fatal("Replace did not go on to the next match")
	}
}
