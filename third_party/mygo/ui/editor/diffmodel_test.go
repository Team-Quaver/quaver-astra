package editor

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// The hunks kept while texts are compared again, moved through edits of
// either text, never pair two lines that differ as unchanged, and pair
// the texts' lines whole (#3438).
func TestDiffCarryPairsOnlyLinesAlike(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	randomLines := func(n int) string {
		var b strings.Builder
		for range n {
			fmt.Fprintf(&b, "l%d\n", r.IntN(8))
		}
		return b.String()
	}
	// edit replaces a few lines of b with others, or resets it to a text a
	// few lines apart, as a file read again.
	edit := func(b *Buffer) {
		text, _ := b.snapshot()
		n := text.LineCount() - 1
		from := r.IntN(n + 1)
		to := min(n, from+r.IntN(4))
		start, end := text.LineStart(from), text.LineStart(to)
		repl := randomLines(r.IntN(4))
		if r.IntN(3) == 0 {
			b.Reset(text.Slice(0, start) + repl + text.Slice(end, text.Len()))
			return
		}
		b.Edit(Edit{Start: start, End: end, Text: repl})
	}
	kept, dropped := 0, 0
	for round := range 400 {
		eol := round%2 == 0
		m := &diffModel{}
		m.set(NewBuffer(randomLines(5+r.IntN(40))), NewBuffer(randomLines(5+r.IntN(40))), eol)
		m.update()
		for range 1 + r.IntN(6) {
			if r.IntN(2) == 0 {
				edit(m.old)
			} else {
				edit(m.new)
			}
		}
		oldText, oldVer := m.old.snapshot()
		newText, newVer := m.new.snapshot()
		hs := m.carry(oldText, newText, oldVer, newVer)
		if hs == nil {
			dropped++
			continue
		}
		kept++
		a, b := m.lines(oldText, 0, oldText.LineCount()), m.lines(newText, 0, newText.LineCount())
		if !pairsLines(hs, len(a), len(b)) {
			t.Fatalf("round %d: hunks %v do not pair %d and %d lines", round, hs, len(a), len(b))
		}
		pa, pb := 0, 0
		for i := 0; i <= len(hs); i++ {
			na := len(a)
			if i < len(hs) {
				na = hs[i].A0
			}
			for ; pa < na; pa, pb = pa+1, pb+1 {
				if a[pa] != b[pb] {
					t.Fatalf("round %d: old line %d %q paired as unchanged with new line %d %q, hunks %v", round, pa, a[pa], pb, b[pb], hs)
				}
			}
			if i < len(hs) {
				pa, pb = hs[i].A1, hs[i].B1
			}
		}
	}
	if kept < 390 {
		t.Fatalf("hunks kept in %d rounds of 400 (%d dropped), want most", kept, dropped)
	}
}

// An edit of the new text too large to compare again around it compares
// the whole texts, and meanwhile keeps the hunks from before the edit,
// moved past it.
func TestDiffCarryPastEditComparedWhole(t *testing.T) {
	jobs := holdDiffs(t)
	n := diffMaxRegion + 5000
	old := linesChanging(n, -1, "")
	nw := linesChanging(n, n/2, "changed")
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	(*jobs)[0]()
	tt.Frame()
	if got := d.Hunks(); len(got) != 1 {
		t.Fatalf("hunks %v, want one", got)
	}
	// Lines changed at both ends: one change of the lines between.
	next := strings.Replace(strings.Replace(nw, "line 0\n", "first\n", 1), fmt.Sprintf("line %d\n", n-1), "last\n", 1)
	d.New.Reset(next)
	tt.Frame()
	if len(*jobs) != 2 || !d.Comparing() {
		t.Fatalf("%d comparisons started, comparing %v, want 2, true", len(*jobs), d.Comparing())
	}
	if got, want := d.Hunks(), []DiffHunk{{0, n, 0, n}}; !slices.Equal(got, want) {
		t.Fatalf("hunks while compared %v, want %v", got, want)
	}
	(*jobs)[1]()
	tt.Frame()
	if got, want := d.Hunks(), syncHunks(old, next, false); d.Comparing() || !slices.Equal(got, want) {
		t.Fatalf("after the comparison: comparing %v, hunks %v, want %v", d.Comparing(), got, want)
	}
}
