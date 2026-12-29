package editor

import (
	"errors"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui"
)

// written returns what b's WriteTo writes.
func written(t *testing.T, b *Buffer) string {
	t.Helper()
	var out strings.Builder
	if _, err := b.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// checkEnds checks that b keeps an ending for each of its line breaks,
// and counts them right.
func checkEnds(t *testing.T, b *Buffer) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	codes := b.ends.codes.String()
	if len(codes) != b.text.LineCount()-1 {
		t.Fatalf("%d line ending codes for %d line breaks", len(codes), b.text.LineCount()-1)
	}
	if b.ends.crlf != strings.Count(codes, "c") || b.ends.cr != strings.Count(codes, "r") {
		t.Fatalf("counts %d, %d of %q", b.ends.crlf, b.ends.cr, codes)
	}
	if strings.Trim(codes, "ncr") != "" || strings.Contains(b.text.String(), "\r") {
		t.Fatalf("codes %q, text %q", codes, b.text.String())
	}
	kinds := 0
	for _, c := range "ncr" {
		if strings.ContainsRune(codes, c) {
			kinds++
		}
	}
	if b.ends.mixed() != (kinds > 1) {
		t.Fatalf("mixed %v for codes %q", b.ends.mixed(), codes)
	}
}

// checkReads checks that what b writes reads back as b's text: the same
// lines, written the same.
func checkReads(t *testing.T, b *Buffer) {
	t.Helper()
	w := written(t, b)
	r := NewBuffer(w)
	if r.LineCount() != b.LineCount() || r.String() != b.String() || written(t, r) != w {
		t.Fatalf("%q, %d lines, writes %q, which reads as %q, %d lines", b.String(), b.LineCount(), w, r.String(), r.LineCount())
	}
}

// A text opened and saved is written as it was read, whatever its line
// endings, and a lone \r breaks a line.
func TestLineEndsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		in, text, ending string
	}{
		// The issue's three.
		{"first line\nsecond line\r\nthird line\n", "first line\nsecond line\nthird line\n", "\n"},
		{"first line\rsecond line\rthird line\r", "first line\nsecond line\nthird line\n", "\r"},
		{"first line\r\nsecond line\rthird line\r\n", "first line\nsecond line\nthird line\n", "\r\n"},
		{"", "", "\n"},
		{"one line", "one line", "\n"},
		{"a\nb\nc", "a\nb\nc", "\n"},
		{"a\r\nb\r\nc\r\n", "a\nb\nc\n", "\r\n"},
		{"a\r\r\n\n\rb", "a\n\n\n\nb", "\r"},
		{"\n\r", "\n\n", "\n"},
		{"\r\n\n", "\n\n", "\r\n"},
		{"\r", "\n", "\r"},
	} {
		b := NewBuffer(tc.in)
		checkEnds(t, b)
		if got := written(t, b); got != tc.in {
			t.Errorf("NewBuffer(%q) writes %q", tc.in, got)
		}
		if b.String() != tc.text || b.LineCount() != strings.Count(tc.text, "\n")+1 || b.LineEnding() != tc.ending {
			t.Errorf("NewBuffer(%q): text %q, %d lines, ending %q", tc.in, b.String(), b.LineCount(), b.LineEnding())
		}
		b.Reset(tc.in)
		if got := written(t, b); got != tc.in || b.Modified() {
			t.Errorf("Reset(%q) writes %q, modified %v", tc.in, got, b.Modified())
		}
	}
}

// Editing a line changes no other line's ending.
func TestLineEndsEditMixed(t *testing.T) {
	b := NewBuffer("first line\nsecond line\r\nthird line\n")
	b.Edit(Edit{Start: 0, End: 5, Text: "edited"})
	if got := written(t, b); got != "edited line\nsecond line\r\nthird line\n" {
		t.Fatalf("written %q", got)
	}
	b = NewBuffer("first line\r\nsecond line\rthird line\n")
	at := b.Offset(Pos{1, 0})
	b.Edit(Edit{Start: at, End: at + 6, Text: "2nd"})
	if got := written(t, b); got != "first line\r\n2nd line\rthird line\n" {
		t.Fatalf("written %q", got)
	}
	if !b.Undo() || written(t, b) != "first line\r\nsecond line\rthird line\n" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", written(t, b), b.Modified())
	}
}

// A line broken in two ends both halves as it ended; the last line, which
// has no ending, follows the line before it.
func TestLineEndsBreak(t *testing.T) {
	b := NewBuffer("ab\r\ncd\nef\rgh")
	b.Edit(Edit{Start: 1, End: 1, Text: "\n"})           // a|b
	b.Edit(Edit{Start: b.Offset(Pos{2, 1}), Text: "\n"}) // c|d
	b.Edit(Edit{Start: b.Offset(Pos{4, 1}), Text: "\n"}) // e|f
	b.Edit(Edit{Start: b.Offset(Pos{6, 1}), Text: "\n"}) // g|h
	if got, want := written(t, b), "a\r\nb\r\nc\nd\ne\rf\rg\rh"; got != want {
		t.Fatalf("written %q, want %q", got, want)
	}
	checkEnds(t, b)
	// A text with no line break takes the break as written.
	b = NewBuffer("ab")
	b.Edit(Edit{Start: 1, End: 1, Text: "\r\n"})
	if got := written(t, b); got != "a\r\nb" {
		t.Fatalf("written %q", got)
	}
}

// Enter in the editor breaks the line with the line's ending.
func TestLineEndsEnter(t *testing.T) {
	ct := newEditorTest(t, "", "")
	b := NewBuffer("one\r\ntwo\nthree")
	ct.st.Buffer = b
	ct.tt.Frame()
	ct.st.Select(1, 1)
	ct.tt.Frame()
	ct.key(0, ui.KeyEnter)
	ct.st.Select(6, 6) // t|wo
	ct.tt.Frame()
	ct.key(0, ui.KeyEnter)
	if got, want := written(t, b), "o\r\nne\r\nt\nwo\nthree"; got != want {
		t.Fatalf("written %q, want %q", got, want)
	}
	ct.run(Undo)
	ct.run(Undo)
	if got := written(t, b); got != "one\r\ntwo\nthree" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", got, b.Modified())
	}
}

// Deleting a line break keeps the break after it, which ends the line
// left; deleting whole lines leaves the others' endings.
func TestLineEndsDeleteBreak(t *testing.T) {
	b := NewBuffer("a\r\nb\nc\rd")
	b.Edit(Edit{Start: 1, End: 2}) // a's break: ab ends as b did
	if got := written(t, b); got != "ab\nc\rd" {
		t.Fatalf("written %q", got)
	}
	b.Edit(Edit{Start: 2, End: 3}) // b's: abc ends as c did
	if got := written(t, b); got != "abc\rd" {
		t.Fatalf("written %q", got)
	}
	b = NewBuffer("a\r\nb\nc\rd")
	b.Edit(Edit{Start: b.Offset(Pos{1, 0}), End: b.Offset(Pos{2, 0})}) // line b
	if got := written(t, b); got != "a\r\nc\rd" {
		t.Fatalf("written %q", got)
	}
	b.Undo()
	if got := written(t, b); got != "a\r\nb\nc\rd" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", got, b.Modified())
	}
}

// Line breaks pasted take the endings of those they replace, then the
// ending of the line they go in, whatever they were written with.
func TestLineEndsPaste(t *testing.T) {
	b := NewBuffer("a\r\nb\nc\rd")
	b.Edit(Edit{Start: 0, End: 0, Text: "x\ry\r\nz\n"}) // in line a
	if got := written(t, b); got != "x\r\ny\r\nz\r\na\r\nb\nc\rd" {
		t.Fatalf("written %q", got)
	}
	b = NewBuffer("a\r\nb\nc\rd")
	// Lines a to c, two breaks, replaced with three lines, three breaks.
	b.Edit(Edit{Start: 0, End: b.Offset(Pos{2, 1}), Text: "1\r\n2\r\n3\r\n4"})
	if got := written(t, b); got != "1\r\n2\n3\r4\rd" {
		t.Fatalf("written %q", got)
	}
	b.Undo()
	if got := written(t, b); got != "a\r\nb\nc\rd" {
		t.Fatalf("after undo %q", got)
	}
	b.Redo()
	if got := written(t, b); got != "1\r\n2\n3\r4\rd" {
		t.Fatalf("after redo %q", got)
	}
}

func TestEditWithLineEndings(t *testing.T) {
	const original = "first\r\nbeta\nalpha\rkeep\ntrailer"
	b := NewBuffer(original)
	s := b.Snapshot()
	for i, want := range []string{"\r\n", "\n", "\r", "\n", "", ""} {
		if got := s.LineEndingAt(i); got != want {
			t.Errorf("line %d ending %q, want %q", i, got, want)
		}
	}
	if got := s.LineEndingAt(-1); got != "" {
		t.Errorf("line -1 ending %q", got)
	}
	// Apply an unsorted batch. Whole lines include their own breaks.
	b.EditWithLineEndings(
		Edit{Start: s.LineStart(1), End: s.LineStart(3),
			Text: s.Line(2) + s.LineEndingAt(2) + s.Line(1) + s.LineEndingAt(1)},
		Edit{Start: 0, End: s.LineStart(1), Text: "first\n"},
	)
	const edited = "first\nalpha\rbeta\nkeep\ntrailer"
	if got := written(t, b); got != edited || !b.Modified() {
		t.Fatalf("after editing %q, modified %v", got, b.Modified())
	}
	if s.LineEndingAt(0) != "\r\n" || s.LineEndingAt(2) != "\r" {
		t.Fatal("the previous snapshot's endings changed")
	}
	if !b.Undo() || written(t, b) != original || b.Modified() {
		t.Fatalf("after undo %q, modified %v", written(t, b), b.Modified())
	}
	if !b.Redo() || written(t, b) != edited {
		t.Fatalf("after redo %q", written(t, b))
	}
	checkReads(t, b)
}

func TestEditWithLineEndingsKeepsTextPositions(t *testing.T) {
	const marked = "o|ne\n[two]\nthree"
	ct := newEditorTest(t, "go", marked)
	b := ct.st.Buffer
	original, version := b.String(), b.Version()
	edit := Edit{Start: 0, End: len("one\ntwo\n"), Text: "one\r\ntwo\r\n"}
	b.EditWithLineEndings(edit)
	if got := written(t, b); got != "one\r\ntwo\r\nthree" || b.String() != original || !b.Modified() {
		t.Fatalf("written %q, text %q, modified %v", got, b.String(), b.Modified())
	}
	entries, current, ok := b.entriesSince(version)
	if !ok || current != version+1 || len(entries) != 1 || len(entries[0].changes) != 0 {
		t.Fatalf("line endings should advance the version without text changes: %v, %d, %v", entries, current, ok)
	}
	ct.tt.Frame()
	ct.want(marked)
	b.EditWithLineEndings(edit)
	if b.Version() != current {
		t.Fatal("an identical edit advanced the version")
	}
	if !b.Undo() || written(t, b) != original || b.Modified() {
		t.Fatalf("after undo %q, modified %v", written(t, b), b.Modified())
	}
	ct.tt.Frame()
	ct.want(marked)
	if !b.Redo() || written(t, b) != "one\r\ntwo\r\nthree" {
		t.Fatalf("after redo %q", written(t, b))
	}
	ct.tt.Frame()
	ct.want(marked)
}

func TestEditWithLineEndingsKeepsEmptyLine(t *testing.T) {
	const original = "a\r\n\nb"
	b := NewBuffer(original)
	b.EditWithLineEndings(Edit{Start: 1, End: 2, Text: "\r"})
	if got := written(t, b); got != "a\r\r\nb" {
		t.Fatalf("written %q, want both breaks kept", got)
	}
	checkReads(t, b)
	if !b.Undo() || written(t, b) != original {
		t.Fatalf("after undo %q", written(t, b))
	}
	if !b.Redo() || written(t, b) != "a\r\r\nb" {
		t.Fatalf("after redo %q", written(t, b))
	}
	checkReads(t, b)
	version := b.Version()
	b.EditWithLineEndings(Edit{Start: 2, End: 3, Text: "\n"})
	if b.Version() != version || written(t, b) != "a\r\r\nb" {
		t.Fatalf("normalizing back to the same endings changed the buffer: %q", written(t, b))
	}

	// Separate replacements keep CR and LF distinct when swapping a
	// CR-terminated line with an empty LF line.
	b = NewBuffer("\nb\rc")
	b.EditWithLineEndings(
		Edit{Start: 0, End: 1, Text: "b\r"},
		Edit{Start: 1, End: 3, Text: "\n"},
	)
	if got := written(t, b); got != "b\r\r\nc" {
		t.Fatalf("after swapping %q, want both breaks kept", got)
	}
	checkReads(t, b)
	if !b.Undo() || written(t, b) != "\nb\rc" {
		t.Fatalf("after undoing swap %q", written(t, b))
	}
	if !b.Redo() || written(t, b) != "b\r\r\nc" {
		t.Fatalf("after redoing swap %q", written(t, b))
	}
	checkReads(t, b)
}

func TestEditWithLineEndingsTransactAndRemoteEdit(t *testing.T) {
	b := NewBuffer("a\nb\r\nc\n")
	b.Transact(func() {
		b.EditWithLineEndings(Edit{Start: 0, End: 2, Text: "a\r\n"})
		b.EditWithLineEndings(Edit{Start: 4, End: 6, Text: "last\r"})
	})
	b.EditRemote(Edit{Start: 0, Text: "prefix\n"})
	const edited = "prefix\r\na\r\nb\r\nlast\r"
	if got := written(t, b); got != edited {
		t.Fatalf("after editing %q, want %q", got, edited)
	}
	if !b.Undo() || b.CanUndo() || written(t, b) != "prefix\r\na\nb\r\nc\n" {
		t.Fatalf("after undo %q", written(t, b))
	}
	if !b.Redo() || written(t, b) != edited {
		t.Fatalf("after redo %q", written(t, b))
	}
}

// SetLineEnding converts every line, and the lines undo and redo make.
func TestLineEndsConvert(t *testing.T) {
	b := NewBuffer("a\r\nb\nc\rd")
	b.Edit(Edit{Start: 1, End: 2}) // a's break
	b.SetLineEnding("\r\n")
	if got := written(t, b); got != "ab\r\nc\r\nd" || !b.Modified() || b.LineEnding() != "\r\n" {
		t.Fatalf("written %q, modified %v, ending %q", got, b.Modified(), b.LineEnding())
	}
	b.Undo()
	if got := written(t, b); got != "a\r\nb\r\nc\r\nd" {
		t.Fatalf("after undo %q", got)
	}
	b.MarkSaved()
	if b.Modified() {
		t.Fatal("modified after MarkSaved")
	}
	checkEnds(t, b)
}

// MixedLineEndings tells a text whose line breaks all end alike from one
// whose breaks mix endings, as edits, SetLineEnding and undo change them.
func TestLineEndsMixed(t *testing.T) {
	for _, tc := range []struct {
		in     string
		mixed  bool
		ending string
	}{
		{"", false, "\n"},
		{"one line", false, "\n"},
		{"a\n", false, "\n"},
		{"a\nb\nc", false, "\n"},
		{"a\r\nb\r\nc\r\n", false, "\r\n"},
		{"a\rb\rc", false, "\r"},
		{"a\nb\r\nc", true, "\n"},
		{"a\r\nb\r\nc\n", true, "\r\n"},
		{"a\nb\rc", true, "\n"},
		{"a\r\nb\rc", true, "\r\n"},
		{"a\nb\r\nc\rd", true, "\n"},
	} {
		b := NewBuffer(tc.in)
		if b.MixedLineEndings() != tc.mixed || b.LineEnding() != tc.ending {
			t.Errorf("%q: mixed %v, ending %q; want %v, %q", tc.in, b.MixedLineEndings(), b.LineEnding(), tc.mixed, tc.ending)
		}
		checkEnds(t, b)
	}

	// Deleting the one \n of a CRLF text leaves it uniform; undo mixes it
	// again.
	b := NewBuffer("a\r\nb\nc\r\nd")
	if !b.MixedLineEndings() {
		t.Fatal("a text with \\r\\n and \\n is not mixed")
	}
	b.Edit(Edit{Start: b.Offset(Pos{1, 0}), End: b.Offset(Pos{2, 0})}) // line b
	if got := written(t, b); got != "a\r\nc\r\nd" || b.MixedLineEndings() {
		t.Fatalf("written %q, mixed %v", got, b.MixedLineEndings())
	}
	b.Undo()
	if got := written(t, b); got != "a\r\nb\nc\r\nd" || !b.MixedLineEndings() {
		t.Fatalf("after undo %q, mixed %v", got, b.MixedLineEndings())
	}
	b.Redo()
	if b.MixedLineEndings() {
		t.Fatal("mixed after redo")
	}

	// Breaks pasted in a text with no breaks keep their endings: \r\n
	// alone leaves it uniform, \n and \r\n make it mixed, and undo
	// takes them back.
	b = NewBuffer("ab")
	b.Edit(Edit{Start: 1, End: 1, Text: "\r\n"})
	if got := written(t, b); got != "a\r\nb" || b.MixedLineEndings() {
		t.Fatalf("written %q, mixed %v", got, b.MixedLineEndings())
	}
	b = NewBuffer("ab")
	b.Edit(Edit{Start: 1, End: 1, Text: "1\n2\r\n"})
	if got := written(t, b); got != "a1\n2\r\nb" || !b.MixedLineEndings() {
		t.Fatalf("written %q, mixed %v", got, b.MixedLineEndings())
	}
	b.Undo()
	if got := written(t, b); got != "ab" || b.MixedLineEndings() {
		t.Fatalf("after undo %q, mixed %v", got, b.MixedLineEndings())
	}

	// Deleting a break joins its line to the next, which keeps the next
	// one's ending: the last \r\n gone, the text is uniform.
	b = NewBuffer("a\r\nb\nc")
	b.Edit(Edit{Start: 1, End: 2}) // a's break: ab ends as b did, \n
	if got := written(t, b); got != "ab\nc" || b.MixedLineEndings() {
		t.Fatalf("written %q, mixed %v", got, b.MixedLineEndings())
	}
	b.Undo()
	if !b.MixedLineEndings() {
		t.Fatal("not mixed after undo")
	}

	// SetLineEnding makes a mixed text uniform, and lines undo brings back
	// end with its ending, so the text stays uniform.
	b = NewBuffer("a\r\nb\nc\rd")
	b.Edit(Edit{Start: 1, End: 2}) // a's break
	if !b.MixedLineEndings() {
		t.Fatal("not mixed")
	}
	b.SetLineEnding("\r")
	if got := written(t, b); got != "ab\rc\rd" || b.MixedLineEndings() || b.LineEnding() != "\r" {
		t.Fatalf("written %q, mixed %v, ending %q", got, b.MixedLineEndings(), b.LineEnding())
	}
	b.Undo()
	if got := written(t, b); got != "a\rb\rc\rd" || b.MixedLineEndings() {
		t.Fatalf("after undo %q, mixed %v", got, b.MixedLineEndings())
	}
	checkEnds(t, b)
}

// Random edits, with breaks of every kind, keep an ending for each line,
// and undo and redo make the texts they were, byte for byte.
func TestLineEndsUndoRandom(t *testing.T) {
	t.Run("inherited", func(t *testing.T) { testLineEndsUndoRandom(t, (*Buffer).Edit) })
	t.Run("explicit", func(t *testing.T) { testLineEndsUndoRandom(t, (*Buffer).EditWithLineEndings) })
}

func testLineEndsUndoRandom(t *testing.T, edit func(*Buffer, ...Edit)) {
	t.Helper()
	r := rand.New(rand.NewPCG(17, 95))
	pieces := []string{"", "x", "yz", "\n", "\r\n", "\r", "a\rb\r\nc\nd", "\n\n", "\r\r"}
	for round := range 40 {
		orig := ""
		for range r.IntN(12) {
			orig += pieces[r.IntN(len(pieces))]
		}
		b := NewBuffer(orig)
		var states []string // the text before each step of undo
		for range 1 + r.IntN(15) {
			before, v := written(t, b), b.Version()
			n := b.Len()
			at := r.IntN(n + 1)
			end := min(n, at+r.IntN(5))
			edits := []Edit{{Start: at, End: end, Text: pieces[r.IntN(len(pieces))]}}
			if r.IntN(3) == 0 && end < n {
				a2 := end + r.IntN(n-end+1)
				edits = append(edits, Edit{Start: a2, End: min(n, a2+r.IntN(3)), Text: pieces[r.IntN(len(pieces))]})
			}
			edit(b, edits...)
			if b.Version() != v {
				states = append(states, before)
			}
			checkEnds(t, b)
			checkReads(t, b)
		}
		last := written(t, b)
		for i := len(states) - 1; i >= 0; i-- {
			if !b.Undo() {
				break
			}
			if got := written(t, b); got != states[i] {
				t.Fatalf("round %d: undo to %q, want %q", round, got, states[i])
			}
			checkEnds(t, b)
			checkReads(t, b)
		}
		if b.CanUndo() || b.Modified() || written(t, b) != orig {
			t.Fatalf("round %d: undone to %q, want %q", round, written(t, b), orig)
		}
		for b.Redo() {
		}
		if got := written(t, b); got != last {
			t.Fatalf("round %d: redo to %q, want %q", round, got, last)
		}
		checkEnds(t, b)
		// A remote edit moves the history past it, endings and all.
		b.EditRemote(Edit{Start: 0, End: 0, Text: "r\r\n"})
		w := written(t, b)
		if !strings.HasSuffix(w, last) {
			t.Fatalf("round %d: remote edit made %q of %q", round, w, last)
		}
		for b.Undo() {
			checkEnds(t, b)
			checkReads(t, b)
		}
		prefix := w[:len(w)-len(last)]
		want := prefix + orig
		if strings.HasSuffix(prefix, "\r") && strings.HasPrefix(orig, "\n") {
			// Undo brought an empty LF line next to the remote CR.
			want = prefix + "\r" + orig
		}
		if got := written(t, b); got != want {
			t.Fatalf("round %d: undone past a remote edit to %q, want %q", round, got, want)
		}
	}
}

// A line ending in \r followed by an empty line ending in \n would be
// written \r\n, one line break: the empty line's break becomes \r\n,
// and undo puts it back.
func TestLineEndsCRBeforeEmptyLine(t *testing.T) {
	b := NewBuffer("a\rb\nc")
	b.Edit(Edit{Start: 2, End: 3}) // b
	if got := written(t, b); got != "a\r\r\nc" || b.LineCount() != 3 {
		t.Fatalf("written %q, %d lines", got, b.LineCount())
	}
	checkReads(t, b)
	b.Undo()
	if got := written(t, b); got != "a\rb\nc" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", got, b.Modified())
	}
	b.Redo()
	if got := written(t, b); got != "a\r\r\nc" {
		t.Fatalf("after redo %q", got)
	}
	// Enter at the start of a line ending in \n, after one ending in \r.
	b = NewBuffer("a\rb\n")
	b.Edit(Edit{Start: 2, End: 2, Text: "\n"})
	if got := written(t, b); got != "a\r\r\nb\n" {
		t.Fatalf("written %q", got)
	}
	checkReads(t, b)
	b.Undo()
	if got := written(t, b); got != "a\rb\n" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", got, b.Modified())
	}
	// Empty lines in a row: only the first changes.
	b = NewBuffer("a\rb\n\n\nc")
	b.Edit(Edit{Start: 2, End: 3})
	if got := written(t, b); got != "a\r\r\n\n\nc" {
		t.Fatalf("written %q", got)
	}
	checkReads(t, b)
}

// Moving lines up and down moves their endings with them.
func TestLineEndsMoveLines(t *testing.T) {
	ct := newEditorTest(t, "", "")
	b := NewBuffer("a\r\nb\nc\rd")
	ct.st.Buffer = b
	ct.tt.Frame()
	// One at a time, checking each.
	move := func(start, end int, cmd Command, want string) {
		t.Helper()
		ct.st.Select(start, end)
		ct.tt.Frame()
		ct.run(cmd)
		if got := written(t, b); got != want {
			t.Fatalf("%v: written %q, want %q", cmd, got, want)
		}
		checkEnds(t, b)
		checkReads(t, b)
	}
	move(0, 0, MoveLinesDown, "b\na\r\nc\rd")
	move(2, 2, MoveLinesDown, "b\nc\ra\r\nd")
	// The last line has no ending: d takes the one of the line it passes.
	move(4, 4, MoveLinesDown, "b\nc\rd\r\na")
	// Two lines, b and c, down past d.
	move(0, 3, MoveLinesDown, "d\r\nb\nc\ra")
	move(2, 2, MoveLinesUp, "b\nd\r\nc\ra")
	for range 5 {
		ct.run(Undo)
	}
	if got := written(t, b); got != "a\r\nb\nc\rd" || b.Modified() {
		t.Fatalf("after undo %q, modified %v", got, b.Modified())
	}
	for range 5 {
		ct.run(Redo)
	}
	if got := written(t, b); got != "b\nd\r\nc\ra" {
		t.Fatalf("after redo %q", got)
	}
}

func TestWriteToUniformLineEndsAcrossChunks(t *testing.T) {
	for _, tc := range []struct {
		name, end string
	}{
		{"CRLF", "\r\n"},
		{"CR", "\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A multi-byte rune crosses the nominal chunk boundary.
			line := strings.Repeat("a", rope.ChunkBytes-2) + "中" + tc.end
			src := strings.Repeat(line, 3) + "tail🙂"
			var out strings.Builder
			n, err := NewBuffer(src).WriteTo(&out)
			if err != nil || n != int64(len(src)) || out.String() != src {
				t.Fatalf("WriteTo returned %d bytes, %v; want %d exact bytes", n, err, len(src))
			}
		})
	}
}

type lineEndWriterFunc func([]byte) (int, error)

func (w lineEndWriterFunc) Write(p []byte) (int, error) { return w(p) }

func TestWriteToUniformLineEndsPartialWrite(t *testing.T) {
	failure := errors.New("write failed")
	buf := NewBuffer(strings.Repeat("line\r\n", rope.ChunkBytes))
	for _, tc := range []struct {
		name           string
		writerErr, err error
	}{
		{"short write", nil, io.ErrShortWrite},
		{"write error", failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls, accepted int
			w := lineEndWriterFunc(func(p []byte) (int, error) {
				calls++
				if calls == 1 {
					accepted = len(p)
					return len(p), nil
				}
				if calls > 2 {
					t.Fatal("WriteTo continued after a partial write")
				}
				accepted += 2
				return 2, tc.writerErr
			})
			if n, err := buf.WriteTo(w); calls != 2 || n != int64(accepted) || !errors.Is(err, tc.err) {
				t.Errorf("WriteTo = (%d, %v) in %d calls; want (%d, %v) in 2 calls", n, err, calls, accepted, tc.err)
			}
		})
	}
}

// wantWritten is what a snapshot's WriteTo writes: its lines joined by
// their endings, worked out from the whole text rather than by chunk.
func wantWritten(s Snapshot) string {
	lines := strings.Split(s.t.String(), "\n")
	codes := s.ends.codes.String()
	var out strings.Builder
	for i, line := range lines {
		out.WriteString(line)
		if i < len(lines)-1 {
			c := byte(endLF)
			if i < len(codes) {
				c = codes[i]
			}
			out.WriteString(ending(c))
		}
	}
	return out.String()
}

// Saving texts of many chunks writes them byte for byte, with every kind
// of line ending, with and without a final one, and again after edits,
// also from other goroutines while the buffer is edited.
func TestWriteToRandomLarge(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 103))
	words := []string{"a", "bc", "中文", "🙂", "def ghi", strings.Repeat("x", rope.ChunkBytes-1)}
	for _, end := range []string{"\n", "\r\n", "\r", "mixed"} {
		for _, final := range []bool{false, true} {
			var src strings.Builder
			for i := range 2000 {
				for range r.IntN(4) {
					src.WriteString(words[r.IntN(len(words))])
				}
				if i < 1999 || final {
					e := end
					if e == "mixed" {
						e = []string{"\n", "\r\n", "\r"}[r.IntN(3)]
					}
					src.WriteString(e)
				}
			}
			b := NewBuffer(src.String())
			if got := written(t, b); got != src.String() {
				t.Fatalf("%q, final %v: wrote %d bytes, want the %d read", end, final, len(got), src.Len())
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				for range 20 {
					s := b.Snapshot()
					var out strings.Builder
					if n, err := s.WriteTo(&out); err != nil || n != int64(out.Len()) || out.String() != wantWritten(s) {
						t.Errorf("a snapshot saved from another goroutine wrote %d bytes, %v", n, err)
						return
					}
				}
			}()
			for range 20 {
				at := r.IntN(b.Len() + 1)
				b.Edit(Edit{Start: at, End: min(b.Len(), at+r.IntN(200)), Text: words[r.IntN(len(words))] + "\n" + words[r.IntN(len(words))]})
				for range 2 { // saved twice in a row
					s := b.Snapshot()
					var out strings.Builder
					n, err := s.WriteTo(&out)
					if want := wantWritten(s); err != nil || n != int64(len(want)) || out.String() != want {
						t.Fatalf("%q, final %v: wrote %d bytes, %v; want %d", end, final, n, err, len(want))
					}
				}
			}
			<-done
		}
	}
	for _, src := range []string{"", "\r\n", "\r", "\n", "x", "x\r\n", "x\r", "\r\n\r\n", "\r\r"} {
		if got := written(t, NewBuffer(src)); got != src {
			t.Errorf("%q written as %q", src, got)
		}
	}
}

// Replacing line endings with the same codes keeps the existing rope,
// including ranges that cross chunk boundaries. A changed code still
// updates both the rope and its counts, without changing the old version.
func TestLineEndsReplaceUnchanged(t *testing.T) {
	for _, codes := range []string{
		strings.Repeat("n", 2*rope.ChunkBytes),
		strings.Repeat("c", 2*rope.ChunkBytes),
		strings.Repeat("ncr", rope.ChunkBytes),
	} {
		e := lineEnds{codes: rope.New(codes)}
		e.count(codes, 1)
		for _, r := range [][2]int{{0, 0}, {1, 2}, {rope.ChunkBytes - 2, rope.ChunkBytes + 2}, {0, len(codes)}} {
			got := e.replace(r[0], r[1], codes[r[0]:r[1]])
			if !got.codes.Same(e.codes) || got.crlf != e.crlf || got.cr != e.cr {
				t.Fatalf("unchanged range %v rebuilt the endings", r)
			}
		}
		a, z := rope.ChunkBytes-2, rope.ChunkBytes+2
		want := codes[:a] + "rnc" + codes[z:]
		got := e.replace(a, z, "rnc")
		if got.codes.String() != want || got.crlf != strings.Count(want, "c") || got.cr != strings.Count(want, "r") || e.codes.String() != codes {
			t.Fatal("changed range did not preserve the endings and their counts")
		}
	}
}

func TestLineEndsBatchKeepsBreaks(t *testing.T) {
	for _, src := range []string{"a\nb\nc\nd\n", "a\r\nb\r\nc\r\nd\r\n", "a\rb\nc\r\nd\n"} {
		b := NewBuffer(src)
		before := b.Snapshot()
		b.Edit(
			Edit{Start: before.LineStart(0), End: before.LineStart(1), Text: "α\n"},
			Edit{Start: before.LineStart(2), End: before.LineStart(3), Text: "β\n"},
		)
		want := strings.NewReplacer("a", "α", "c", "β").Replace(src)
		if got := written(t, b); got != want {
			t.Fatalf("written %q, want %q", got, want)
		}
		if !b.Snapshot().ends.codes.Same(before.ends.codes) {
			t.Fatal("unchanged endings rebuilt the rope")
		}
		checkEnds(t, b)
		checkReads(t, b)
		if !b.Undo() || written(t, b) != src || !b.Redo() || written(t, b) != want {
			t.Fatal("undo/redo did not preserve the line endings")
		}
	}
}
