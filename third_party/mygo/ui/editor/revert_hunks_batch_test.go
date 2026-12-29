package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/diff"
)

// Preserve the exact selection semantics, including deletion hunks that
// sit between lines, deletions past EOF, and repeated hits of one hunk.
func TestRevertHunkIndices(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 0))
	for range 3000 {
		lineCount := 1 + rng.IntN(256)
		buf := NewBuffer(strings.Repeat("x\n", lineCount-1) + "x")
		txt, _ := buf.snapshot()
		d := diffModel{newText: txt}
		for at := rng.IntN(4); at <= lineCount; {
			n := min(rng.IntN(8), lineCount-at)
			d.hunks = append(d.hunks, diff.Hunk{B0: at, B1: at + n})
			at += n + 1 + rng.IntN(5)
		}
		// Include a deletion past the last line, where the gutter shows
		// it against the last line instead of an unreachable caret row.
		if rng.IntN(2) == 0 && (len(d.hunks) == 0 || d.hunks[len(d.hunks)-1].B1 < lineCount) {
			d.hunks = append(d.hunks, diff.Hunk{B0: lineCount, B1: lineCount})
		}
		var spans []lineSpan
		var want []int
		for at := rng.IntN(4); at < lineCount; {
			to := min(at+rng.IntN(5), lineCount-1)
			spans = append(spans, lineSpan{at, to})
			var hits []int
			for i, h := range d.hunks {
				if h.B0 <= to && (h.B1 > at || h.B0 == h.B1 && h.B0 >= at) {
					hits = append(hits, i)
				}
			}
			if k := d.pastEnd(); k >= 0 && to >= lineCount-1 && !slices.Contains(hits, k) {
				hits = append(hits, k)
			}
			if got := d.hunksTouching(at, to); !slices.Equal(got, hits) {
				t.Fatalf("hunksTouching(%d,%d)=%v, want %v: hunks %v", at, to, got, hits, d.hunks)
			}
			for _, i := range hits {
				if !slices.Contains(want, i) {
					want = append(want, i)
				}
			}
			at = to + 2 + rng.IntN(4)
		}
		if got := d.revertHunkIndices(spans); !slices.Equal(got, want) {
			t.Fatalf("indices %v, want %v: spans %v, hunks %v", got, want, spans, d.hunks)
		}
	}
}

// Both deletion anchors must still be picked up when the merged
// selection spans are disjoint: the interior one, and the one past EOF.
func TestRevertHunksDeletionBoundaries(t *testing.T) {
	const base = "keep\ninterior\nstay\ngap\nlast\ntrailer"
	const current = "keep\nstay\ngap\nlast"
	st := &State{Buffer: NewBuffer(current), DiffBase: NewBuffer(base)}
	tt := newViewTest(st, 500, 300)
	tt.Frame()
	d := &st.ed.gitDiff.d
	if len(d.hunks) != 2 || d.hunks[0].B0 != 1 || d.hunks[0].B1 != 1 || d.hunks[1].B0 != 4 || d.hunks[1].B1 != 4 {
		t.Fatalf("unexpected deletion hunks: %v", d.hunks)
	}
	gap := strings.Index(current, "gap")
	st.SetSelections(Selection{gap, gap})
	if st.Run(RevertHunk) || st.Buffer.String() != current {
		t.Fatal("the unchanged gap reverted a hunk")
	}
	stay, last := strings.Index(current, "stay"), strings.Index(current, "last")
	st.SetSelections(Selection{stay, stay}, Selection{last, last})
	if !st.Run(RevertHunk) || st.Buffer.String() != base {
		t.Fatalf("want both deletions restored, got %q", st.Buffer.String())
	}
	if !st.Run(Undo) || st.Buffer.String() != current {
		t.Fatal("undo did not restore the original text")
	}
	if !st.Run(Redo) || st.Buffer.String() != base {
		t.Fatal("redo did not restore both deletions")
	}
}

// One caret can touch both an interior deletion and a deletion past EOF.
// With a final LF the trailer instead belongs to the trailing empty row.
func TestRevertHunksSingleCaretBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, base, current string
		off, miss           int
	}{
		{"no-final-LF", "keep\nremove-above\nstay\nremove-below", "keep\nstay", len("keep\n"), 0},
		{"final-LF", "keep\nstay\ntrailer\n", "keep\nstay\n", len("keep\nstay\n"), len("keep\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &State{Buffer: NewBuffer(tc.current), DiffBase: NewBuffer(tc.base)}
			tt := newViewTest(st, 500, 300)
			tt.Frame()
			st.SetSelections(Selection{tc.miss, tc.miss})
			if st.Run(RevertHunk) || st.Buffer.String() != tc.current {
				t.Fatal("untouched line reverted a hunk")
			}
			st.SetSelections(Selection{tc.off, tc.off})
			if !st.Run(RevertHunk) || st.Buffer.String() != tc.base {
				t.Fatalf("got %q, want %q", st.Buffer.String(), tc.base)
			}
			if !st.Run(Undo) || st.Buffer.String() != tc.current {
				t.Fatal("one undo did not restore current text")
			}
		})
	}
}
