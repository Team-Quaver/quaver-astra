package editor

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// A custom highlighter used only to verify that normal replay still tells
// it about every version, including a change of line endings alone.
type recordingSyntaxHighlighter struct {
	events []struct {
		old, new Snapshot
		changes  []Change
	}
}

func (h *recordingSyntaxHighlighter) Edit(old, new Snapshot, c []Change) {
	h.events = append(h.events, struct {
		old, new Snapshot
		changes  []Change
	}{old, new, slices.Clone(c)})
}
func (*recordingSyntaxHighlighter) Highlight(int, time.Duration) bool           { return true }
func (*recordingSyntaxHighlighter) Tokens(int, string, []Token) ([]Token, bool) { return nil, true }

func TestSyntaxLoggedReplayEndings(t *testing.T) {
	raw := "aa\nbb\ncc\ndd\n" + strings.Repeat("aa\nbb\ncc\ndd\n", 600)
	b := NewBuffer(raw)
	tok := TokenizerFunc(func(line string, state uint64, dst []Token) ([]Token, uint64) {
		if len(line) > 0 {
			dst = append(dst, Token{End: len(line), Kind: TokenKind(state % 4)})
		}
		return dst, state + uint64(len(line)+1)
	})
	b.SetLanguage(&Language{Name: "replay-test", Tokenizer: tok})
	h := b.highlighter().(*tokenHighlighter)
	if !h.Highlight(b.Snapshot().LineCount()-1, time.Hour) {
		t.Fatal("prime")
	}
	old := b.Snapshot()
	base := *h
	base.states = slices.Clone(h.states)
	bad := base
	bad.states = slices.Clone(base.states)
	// Change the first LF to CRLF plus more than 64 real insertions.
	// An accidental unfiltered ending-only splice would zero state 1.
	edits := []Edit{{Start: 2, End: 3, Text: "\r\n"}, {Start: 4, End: 4, Text: "\n"}}
	for i := 4; i < 400; i += 4 {
		at := old.LineStart(i) + 1
		edits = append(edits, Edit{Start: at, End: at, Text: "\n"})
	}
	b.EditWithLineEndings(edits...)
	next := b.Snapshot()
	entries, _, ok := b.entriesSince(old.version)
	if !ok || len(entries) != 1 || len(entries[0].changes) != len(edits)-1 || len(entries[0].changes) <= 64 {
		t.Fatal("filtered logged changes/dispatch threshold")
	}
	if next.LineEndingAt(0) != "\r\n" || !strings.HasPrefix(next.String(), "aa\nb\nb\ncc") {
		t.Fatal("endings")
	}
	base.Edit(old, next, publicChanges(entries[0].changes))
	got := b.highlighter().(*tokenHighlighter)
	if !slices.Equal(got.states, base.states) || got.frontier != base.frontier || got.confirmed != base.confirmed || got.dirty != base.dirty {
		t.Fatal("replay immediate mismatch")
	}
	if got.states[1] == 0 || got.frontier != 2 {
		t.Fatalf("ending-only changed state: %v frontier %d", got.states[:4], got.frontier)
	}
	// Negative control: put the filtered out ending-change back.
	bad.Edit(old, next, append([]Change{{OldStart: 2, OldEnd: 3, NewStart: 2, NewEnd: 3}}, publicChanges(entries[0].changes)...))
	if bad.states[1] != 0 || bad.frontier != 1 || slices.Equal(bad.states, got.states) {
		t.Fatal("negative control failed")
	}
	for _, last := range []int{1, 80, 200, next.LineCount() - 1} {
		base.Highlight(last, time.Hour)
		got.Highlight(last, time.Hour)
		for i := 0; i <= last; i++ {
			a, af := base.Tokens(i, next.Line(i), nil)
			z, zf := got.Tokens(i, next.Line(i), nil)
			if af != zf || !slices.Equal(a, z) {
				t.Fatalf("token line %d after %d", i, last)
			}
		}
	}
	// Undo then redo before the highlighter consumes the two versions.
	if !b.Undo() || !b.Redo() {
		t.Fatal("undo/redo")
	}
	entries, _, ok = b.entriesSince(next.version)
	if !ok || len(entries) != 2 {
		t.Fatal("catchup")
	}
	for _, e := range entries {
		n := Snapshot{t: e.text, version: e.version, ends: e.ends, restarts: e.restarts}
		base.Edit(next, n, publicChanges(e.changes))
		next = n
	}
	got = b.highlighter().(*tokenHighlighter)
	if !slices.Equal(got.states, base.states) || got.frontier != base.frontier || got.confirmed != base.confirmed || got.dirty != base.dirty {
		t.Fatal("catchup mismatch")
	}
}
func TestSyntaxCustomReplayEndings(t *testing.T) {
	b := NewBuffer("aa\nbb\ncc\ndd")
	rec := &recordingSyntaxHighlighter{}
	b.SetLanguage(&Language{Name: "custom-replay-test", Tokenizer: HighlighterFunc(func(Snapshot, func()) Highlighter { return rec })})
	b.highlighter()
	old := b.Snapshot()
	b.EditWithLineEndings(Edit{Start: 2, End: 3, Text: "\r\n"})
	b.Edit(Edit{Start: 4, End: 4, Text: "\n"})
	if !b.Undo() {
		t.Fatal("undo")
	}
	b.highlighter()
	if len(rec.events) != 3 {
		t.Fatalf("callback count %d", len(rec.events))
	}
	e := rec.events
	if e[0].old.version != old.version || len(e[0].changes) != 0 || e[0].new.LineEndingAt(0) != "\r\n" || e[0].new.String() != old.String() {
		t.Fatal("ending-only callback")
	}
	for i := 1; i < 3; i++ {
		if e[i].old.version != e[i-1].new.version || len(e[i].changes) != 1 {
			t.Fatal("version callback")
		}
	}
	if e[1].changes[0] != (Change{OldStart: 4, OldEnd: 4, NewStart: 4, NewEnd: 5}) {
		t.Fatalf("byte callback %+v", e[1].changes)
	}
}

// An ordinary same-line insertion must record one actual change and replay
// it through the same public callback semantics as a direct Edit.
func TestSyntaxSingleReplay(t *testing.T) {
	b := NewBuffer("ab\ncd\nef")
	tok := TokenizerFunc(func(line string, state uint64, dst []Token) ([]Token, uint64) {
		return dst, state + uint64(len(line)+1)
	})
	b.SetLanguage(&Language{Name: "single-replay", Tokenizer: tok})
	h := b.highlighter().(*tokenHighlighter)
	if !h.Highlight(b.Snapshot().LineCount()-1, time.Hour) {
		t.Fatal("prime")
	}
	old := b.Snapshot()
	expected := *h
	expected.states = slices.Clone(h.states)
	at := old.LineStart(1)
	b.Edit(Edit{Start: at, End: at, Text: " "})
	next := b.Snapshot()
	entries, _, ok := b.entriesSince(old.version)
	if !ok || len(entries) != 1 || len(entries[0].changes) != 1 || old.String() == next.String() {
		t.Fatal("expected one real edit")
	}
	expected.Edit(old, next, publicChanges(entries[0].changes))
	got := b.highlighter().(*tokenHighlighter)
	if got.text.version != next.version || got.frontier != expected.frontier || got.confirmed != expected.confirmed || got.dirty != expected.dirty || !slices.Equal(got.states, expected.states) {
		t.Fatal("single replay differs from Edit")
	}
}
