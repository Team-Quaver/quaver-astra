package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

func TestFindBar(t *testing.T) {
	open, query, current := NewSignal(false), NewSignal(""), NewSignal(0)
	text := "the cat sat on the mat with the hat"
	count := func() int {
		if q := query.Get(); q != "" {
			return strings.Count(text, q)
		}
		return 0
	}
	var moves *int
	tt := NewTester(func() {
		moves = changes(current)
		Column().Style(style.Grow(1)).Children(func() {
			Shortcut(Cmd, KeyF, func() { open.Set(true) })
			FindBar(open, query, count, current)
			Text(text)
		})
	}, 600, 300)
	tt.Key(Cmd, KeyF)
	if !open.Peek() || !focusedRole(tt, RoleTextField, "Find") {
		t.Fatalf("Cmd+F: open %v, the field focused %v", open.Peek(), focusedRole(tt, RoleTextField, "Find"))
	}
	tt.Type("the")
	if !tt.HasText("1 of 3") {
		t.Fatalf("typed: %q", tt.Texts())
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEnter)
	if current.Peek() != 2 || !tt.HasText("3 of 3") {
		t.Fatalf("Enter twice: %d", current.Peek())
	}
	tt.Key(0, KeyEnter)
	if current.Peek() != 0 {
		t.Fatalf("round the end: %d", current.Peek())
	}
	tt.Key(Shift, KeyEnter)
	if current.Peek() != 2 || *moves != 4 {
		t.Fatalf("Shift+Enter: %d (%d moves)", current.Peek(), *moves)
	}
	if macKeys {
		tt.Key(Cmd, KeyG)
	} else {
		// From the field, which leaves function keys to shortcuts.
		tt.Key(0, KeyF3)
	}
	if current.Peek() != 0 {
		t.Errorf("the next match's shortcut: %d", current.Peek())
	}
	if macKeys {
		tt.Key(Shift|Cmd, KeyG)
	} else {
		tt.Key(Shift, KeyF3)
	}
	if current.Peek() != 2 {
		t.Errorf("the previous match's shortcut: %d", current.Peek())
	}
	tt.Click("Next")
	if current.Peek() != 0 {
		t.Errorf("Next: %d", current.Peek())
	}
	// Fewer matches keep the current one among them.
	current.Set(2)
	query.Set("the c")
	tt.Frame()
	if current.Peek() != 0 || !tt.HasText("1 of 1") {
		t.Errorf("one match: %d, %q", current.Peek(), tt.Texts())
	}
	tt.Click("Find")
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the bar open")
	}
	// Opened again, it focuses the field with what was found before chosen.
	tt.Key(Cmd, KeyF)
	tt.Type("x")
	if query.Peek() != "x" {
		t.Errorf("typed over the last query: %q", query.Peek())
	}
	tt.Type("yz")
	if !tt.HasText("No matches") {
		t.Errorf("no matches: %q", tt.Texts())
	}
	tree := accessOn(tt)
	accessNode(t, tree, RoleStatus, "No matches")
	accessNode(t, tree, RoleToolbar, "Find")
	if n := accessNode(t, tree, RoleButton, "Next"); n.States&platform.AccessDisabled == 0 {
		t.Errorf("Next with no matches: %+v", n)
	}
	tt.Click("Done")
	if open.Peek() {
		t.Error("Done left the bar open")
	}
}
