package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/rope"
)

func referenceTabColumn(s string, tab int) int {
	col := 0
	for _, r := range s {
		if r == '\t' {
			col += tab - col%tab
		} else {
			col++
		}
	}
	return col
}

func TestTabColumnsAcrossCarets(t *testing.T) {
	for _, text := range []string{
		"", "ab\tcd", "€\tx", "𐐀界\t😀e\u0301",
		"\xff\xc2\x80\x80\t\xe2\x82",
		strings.Repeat("abc", 100),
		strings.Repeat("界😀é", 50),
		strings.Repeat("ab\t", 100),
	} {
		for _, tab := range []int{1, 2, 4, 8, 17} {
			at, col := 0, 0
			for off := 0; off <= len(text); off++ {
				want := referenceTabColumn(text[:off], tab)
				if got := advanceTabColumn(text, off, tab, &at, &col); got != want {
					t.Fatalf("%q at byte %d, tab %d: column %d, want %d", text, off, tab, got, want)
				}
				if got := columnOf(text[:off], tab); got != want {
					t.Fatalf("%q at byte %d, tab %d: single column %d, want %d", text, off, tab, got, want)
				}
			}
		}
	}
}

func TestTabCaretsAcrossLines(t *testing.T) {
	// The first line crosses a rope chunk. Carets also sit at a newline,
	// on an empty line, inside a rune, and at the end of the text.
	text := strings.Repeat("a", 5000) + "\t€x\r\n\r\n\t界z"
	for _, indent := range []IndentStyle{IndentSpaces, IndentTabs} {
		st := &State{Buffer: NewBuffer(text), Indent: indent, TabSize: 4}
		source := st.Buffer.String()
		var sels []Selection
		for _, off := range []int{1, 4095, 4096, 5000, 5002, 5004, 5005, 5006, 5007, len(source)} {
			sels = append(sels, Selection{Anchor: off, Head: off})
		}
		st.SetSelections(sels...)
		before := st.Selections()
		var want strings.Builder
		var after []Selection
		prev := 0
		for _, s := range before {
			off := s.Head
			line := strings.LastIndexByte(source[:off], '\n') + 1
			col := referenceTabColumn(source[line:off], 4)
			want.WriteString(source[prev:off])
			if indent == IndentTabs {
				want.WriteByte('\t')
			} else {
				want.WriteString(strings.Repeat(" ", 4-col%4))
			}
			after = append(after, Selection{Anchor: want.Len(), Head: want.Len()})
			prev = off
		}
		want.WriteString(source[prev:])
		checkTabState(t, st, Tab, want.String(), after)
		checkTabState(t, st, Undo, source, before)
		if got := written(t, st.Buffer); got != text {
			t.Fatal("undo changed the original line endings")
		}
		checkTabState(t, st, Redo, want.String(), after)
	}
}

// A byte edit can leave the bytes of a valid rune in separate rope chunks.
func TestTabCaretsAcrossSplitRune(t *testing.T) {
	const seam = rope.ChunkBytes
	prefix := strings.Repeat("a", seam-1)
	b := NewBuffer(prefix + "\u2000€z")
	b.Edit(Edit{Start: seam, End: seam + 3})
	source := prefix + "€z"
	if got := b.String(); got != source {
		t.Fatalf("unexpected text after byte edit, got %d bytes", len(got))
	}
	st := &State{Buffer: b, Indent: IndentSpaces, TabSize: 4}
	before := []Selection{{1, 1}, {seam + 2, seam + 2}}
	after := []Selection{{4, 4}, {seam + 9, seam + 9}}
	st.SetSelections(before...)
	want := "a   " + prefix[1:] + "€    z"
	checkTabState(t, st, Tab, want, after)
	checkTabState(t, st, Undo, source, before)
	checkTabState(t, st, Redo, want, after)
}

func checkTabState(t *testing.T, st *State, cmd Command, value string, sels []Selection) {
	t.Helper()
	if !st.Run(cmd) || st.Buffer.String() != value || !slices.Equal(st.Selections(), sels) {
		t.Fatalf("%v: text or selection differs", cmd)
	}
	checkEnds(t, st.Buffer)
}
