package editor

import (
	"strings"
	"testing"
)

// Less orders positions by line, then by column.
func TestPosLess(t *testing.T) {
	for _, c := range []struct {
		p, q Pos
		want bool
	}{
		{Pos{0, 0}, Pos{1, 0}, true},
		{Pos{1, 2}, Pos{1, 5}, true},
		{Pos{1, 5}, Pos{1, 5}, false},
		{Pos{2, 0}, Pos{1, 9}, false},
	} {
		if got := c.p.Less(c.q); got != c.want {
			t.Errorf("%v.Less(%v) = %v, want %v", c.p, c.q, got, c.want)
		}
	}
}

// A snapshot keeps the buffer's version, which an edit moves on.
func TestSnapshotVersion(t *testing.T) {
	b := NewBuffer("ab")
	s := b.Snapshot()
	if s.Version() != 0 {
		t.Fatalf("a new buffer's version is %d", s.Version())
	}
	b.Edit(Edit{Start: 2, End: 2, Text: "c"})
	if s.Version() != 0 {
		t.Fatalf("the snapshot's version moved to %d", s.Version())
	}
	if v := b.Snapshot().Version(); v != 1 {
		t.Fatalf("the edited buffer's version is %d", v)
	}
}

// Line returns a line without its newline; Pos and Offset convert
// between bytes and a line and column.
func TestSnapshotLinePosOffset(t *testing.T) {
	b := NewBuffer("one\ntwo\nthree")
	s := b.Snapshot()
	if got := s.Line(1); got != "two" {
		t.Fatalf("line 1 is %q", got)
	}
	if got := s.Line(2); got != "three" {
		t.Fatalf("line 2 is %q", got)
	}
	if p := s.Pos(5); p != (Pos{Line: 1, Col: 1}) {
		t.Fatalf("byte 5 is %v", p)
	}
	// Offsets out of the text clamp to its bounds.
	if p := s.Pos(-3); p != (Pos{0, 0}) {
		t.Fatalf("byte -3 is %v", p)
	}
	if p := s.Pos(100); p != (Pos{2, 5}) {
		t.Fatalf("byte 100 is %v", p)
	}
	if off := s.Offset(Pos{1, 2}); off != 6 {
		t.Fatalf("%v is byte %d", Pos{1, 2}, off)
	}
	// A column past a line's end clamps to the line; a line past the
	// text's to the text's end.
	if off := s.Offset(Pos{1, 99}); off != 7 {
		t.Fatalf("a column past the line is byte %d", off)
	}
	if off := s.Offset(Pos{-1, 0}); off != 0 {
		t.Fatalf("a negative line is byte %d", off)
	}
	if off := s.Offset(Pos{99, 0}); off != 13 {
		t.Fatalf("a line past the text is byte %d", off)
	}
}

// Chunks calls fn with the bytes of a range, a piece at a time, and
// stops when fn does.
func TestSnapshotChunks(t *testing.T) {
	// Long enough for the rope to branch at its 4096-byte leaves.
	text := strings.Repeat("a", 5000) + "\nbc" + strings.Repeat("d", 5000)
	b := NewBuffer(text)
	s := b.Snapshot()
	var all strings.Builder
	count := 0
	s.Chunks(0, len(text), func(piece string) bool {
		count++
		all.WriteString(piece)
		return true
	})
	if count < 2 {
		t.Fatalf("fn was called %d times", count)
	}
	if all.String() != text {
		t.Fatalf("chunks made %d bytes, not %d", all.Len(), len(text))
	}
	// A middle range, cut at the rope's pieces, gives the middle text.
	var mid strings.Builder
	pieces := 0
	s.Chunks(4090, 4100, func(piece string) bool {
		pieces++
		mid.WriteString(piece)
		return true
	})
	if pieces < 2 {
		t.Fatalf("a range over two pieces was %d calls", pieces)
	}
	if mid.String() != "aaaaaaaaaa" {
		t.Fatalf("chunks made %q", mid.String())
	}
	// Returning false stops it at the first piece.
	calls := 0
	s.Chunks(0, len(text), func(piece string) bool {
		calls++
		return false
	})
	if calls != 1 {
		t.Fatalf("fn was called %d times", calls)
	}
}
