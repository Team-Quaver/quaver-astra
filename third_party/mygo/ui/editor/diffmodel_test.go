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
		m.set(NewBuffer(randomLines(5+r.IntN(40))), NewBuffer(randomLines(5+r.IntN(40))), eol, false)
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

// A line deleted from a run of lines alike shows anywhere in the run, far
// from where the edit that puts it back is: it leaves no hunks.
func TestDiffUndoneAmongRepeatedLines(t *testing.T) {
	for _, eol := range []bool{false, true} {
		for _, c := range []struct{ name, unit string }{
			{"line", "\t0,\n"},
			{"block", "{\n\tx()\n}\n"},
		} {
			for at := range 12 {
				head, tail := "start\n", "end\n"
				old := head + strings.Repeat(c.unit, 12) + tail
				m := &diffModel{}
				m.set(NewBuffer(old), NewBuffer(old), eol, false)
				m.update()
				start := len(head) + at*len(c.unit)
				m.new.Edit(Edit{Start: start, End: start + len(c.unit)})
				m.update()
				if add, del := m.stats(); add != 0 || del != strings.Count(c.unit, "\n") {
					t.Fatalf("%s %d, eol %v: deleted +%d -%d", c.name, at, eol, add, del)
				}
				m.new.Edit(Edit{Start: start, End: start, Text: c.unit})
				m.update()
				if len(m.hunks) != 0 {
					t.Errorf("%s %d, eol %v: hunks %v after the line is back, want none", c.name, at, eol, m.hunks)
				}
				// And a line added, then deleted again.
				m.new.Edit(Edit{Start: start, End: start, Text: c.unit})
				m.update()
				m.new.Edit(Edit{Start: len(head), End: len(head) + len(c.unit)})
				m.update()
				if len(m.hunks) != 0 {
					t.Errorf("%s %d, eol %v: hunks %v after the line added is gone, want none", c.name, at, eol, m.hunks)
				}
			}
		}
	}
}

// Edits undone leave no hunks, whatever lines they touched.
func TestDiffUndoneLeavesNoHunks(t *testing.T) {
	lines := []string{"", "}", "\tx()", "a", "a"}
	for seed := range uint64(6000) {
		r := rand.New(rand.NewPCG(seed, 9))
		ls := make([]string, 1+r.IntN(14))
		for i := range ls {
			ls[i] = lines[r.IntN(len(lines))]
		}
		old := strings.Join(ls, "\n")
		m := &diffModel{}
		m.set(NewBuffer(old), NewBuffer(old), seed%2 == 0, false)
		m.update()
		var undo []Edit
		for range 1 + r.IntN(4) {
			cur := m.new.String()
			from := r.IntN(len(cur) + 1)
			to := min(len(cur), from+r.IntN(5))
			text := []string{"", "a", "\n", "\n\n", "}\n", "\n}"}[r.IntN(6)]
			undo = append(undo, Edit{Start: from, End: from + len(text), Text: cur[from:to]})
			m.new.Edit(Edit{Start: from, End: to, Text: text})
			m.update()
		}
		for _, e := range slices.Backward(undo) {
			m.new.Edit(e)
			m.update()
		}
		if m.new.String() != old || len(m.hunks) != 0 {
			t.Fatalf("seed %d: hunks %v with %q undone to %q, want none", seed, m.hunks, old, m.new.String())
		}
	}
}

// Many scattered deletions among repeated lines, and a hunk cleared between
// two distant hunks that cancel each other across an unchanged middle, leave
// no hunks once undone (covering both the small and indexed dropAlike paths).
func TestDiffDropAlikeManyHunks(t *testing.T) {
	unit := "\t0,\n"
	for _, eol := range []bool{false, true} {
		for _, ignoreWS := range []bool{false, true} {
			// 40 scattered deletions in a run of 600 identical lines (> 16 hunks).
			old := "start\n" + strings.Repeat(unit, 600) + "end\n"
			m := &diffModel{}
			m.set(NewBuffer(old), NewBuffer(old), eol, ignoreWS)
			m.update()
			var undo []Edit
			for i := 39; i >= 0; i-- {
				start := len("start\n") + (i*15)*len(unit)
				undo = append(undo, Edit{Start: start, End: start, Text: unit})
				m.new.Edit(Edit{Start: start, End: start + len(unit)})
				m.update()
			}
			if len(m.hunks) <= 16 {
				t.Fatalf("eol=%v ws=%v: got %d hunks, want > 16", eol, ignoreWS, len(m.hunks))
			}
			for _, e := range slices.Backward(undo) {
				m.new.Edit(e)
				m.update()
			}
			if len(m.hunks) != 0 {
				t.Fatalf("eol=%v ws=%v: hunks %v after undoing 40 deletions, want none", eol, ignoreWS, m.hunks)
			}

			// A middle edit cleared between a distant deletion and addition:
			// mid is empty, and before/after hunks cancel across it.
			for _, extra := range []int{0, 20} {
				var b strings.Builder
				for i := range extra {
					fmt.Fprintf(&b, "pre%d\nkeep%d\n", i, i)
				}
				prefix := b.String()
				run := strings.Repeat(unit, 30)
				old := prefix + run
				m := &diffModel{}
				m.set(NewBuffer(old), NewBuffer(old), eol, ignoreWS)
				m.update()
				for i := range extra {
					p := m.new.Offset(Pos{Line: i * 2})
					m.new.Edit(Edit{Start: p, End: p, Text: "x"})
					m.update()
				}
				// Delete at start of run, edit middle of run, insert at end of run.
				midOff := m.new.Offset(Pos{Line: extra*2 + 15})
				m.new.Edit(Edit{Start: midOff, End: midOff, Text: "diff"})
				m.update()
				delOff := m.new.Offset(Pos{Line: extra * 2})
				m.new.Edit(Edit{Start: delOff, End: delOff + len(unit)})
				m.update()
				insOff := m.new.Len()
				m.new.Edit(Edit{Start: insOff, End: insOff, Text: unit})
				m.update()
				// Clear the middle edit: the deletion and addition around it must drop.
				midOff = m.new.Offset(Pos{Line: extra*2 + 14})
				m.new.Edit(Edit{Start: midOff, End: midOff + len("diff")})
				m.update()
				if len(m.hunks) != extra {
					t.Fatalf("eol=%v ws=%v extra=%d: hunks %v, want %d", eol, ignoreWS, extra, m.hunks, extra)
				}
			}
		}
	}
}
