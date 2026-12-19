package editor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiffViewIgnoreWhitespace(t *testing.T) {
	const lines = 400
	var before, after strings.Builder
	after.WriteString("function makeComponent() {\n")
	for i := range lines {
		line := fmt.Sprintf("const item%d = %d\n", i, i)
		before.WriteString(line)
		if i == lines/2 {
			line = "const item200 = otherValue\n"
		}
		after.WriteString("  " + line)
	}
	after.WriteString("}\n")
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			d := &DiffState{Old: NewBuffer(before.String()), New: NewBuffer(after.String()), Layout: layout}
			var stats [2]int
			tt := newTester(func() {
				ui.Effect(func() { stats[0], stats[1] = d.Stats() })
				DiffView(d).Style(fillStyle)
			}, 900, 500)
			tt.Frame()
			if want := [2]int{lines + 2, lines}; stats != want {
				t.Fatalf("exact stats = %v, want %v", stats, want)
			}
			d.IgnoreWhitespace = true
			d.Refresh()
			tt.Frame()
			if want := [2]int{3, 1}; stats != want {
				t.Fatalf("reactive stats = %v, want %v", stats, want)
			}
			if want := []DiffHunk{{0, 0, 0, 1}, {200, 201, 201, 202}, {400, 400, 401, 402}}; !slices.Equal(d.Hunks(), want) {
				t.Fatalf("hunks = %v, want %v", d.Hunks(), want)
			}
			var hidden []int
			for _, gap := range d.gapList {
				if gap.hidden > 0 {
					hidden = append(hidden, gap.hidden)
				}
			}
			if !slices.Equal(hidden, []int{194, 193}) {
				t.Fatalf("collapsed ranges = %v, want two re-indented ranges", d.gapList)
			}
			if d.Old.String() != before.String() || d.New.String() != after.String() {
				t.Fatal("switching comparison changed a buffer")
			}
			d.IgnoreWhitespace = false
			d.Refresh()
			tt.Frame()
			if want := [2]int{lines + 2, lines}; stats != want {
				t.Fatalf("restored stats = %v, want %v", stats, want)
			}
			for _, gap := range d.gapList {
				if gap.hidden > 0 {
					t.Fatalf("exact comparison still has a collapsed range: %v", gap)
				}
			}
		})
	}
}

func TestDiffIgnoreWhitespaceEditsAndReview(t *testing.T) {
	const old = "write( a )\n  if ready {\n\tleft()\n}\n"
	const new = "  write(a) \n\tif ready {\n  left()\n}\n"
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(new), Editable: true, IgnoreWhitespace: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 500)
	tt.Frame()
	if got := d.Hunks(); len(got) != 0 {
		t.Fatalf("whitespace-only hunks = %v", got)
	}
	start := strings.Index(new, "left")
	d.New.Edit(Edit{Start: start, End: start + len("left"), Text: "right"})
	tt.Frame()
	if got, want := d.Hunks(), []DiffHunk{{2, 3, 2, 3}}; !slices.Equal(got, want) {
		t.Fatalf("hunks after edit = %v, want %v", got, want)
	}
	d.Revert(0)
	if got, want := d.New.String(), strings.Replace(new, "  left", "\tleft", 1); got != want {
		t.Fatalf("reverted buffer = %q, want %q", got, want)
	}
	start = strings.Index(d.New.String(), "left")
	d.New.Edit(Edit{Start: start, End: start + len("left"), Text: "right"})
	d.Accept(0)
	if got, want := d.Old.String(), strings.Replace(old, "left", "right", 1); got != want {
		t.Fatalf("accepted buffer = %q, want %q", got, want)
	}
	if got := d.Hunks(); len(got) != 0 {
		t.Fatalf("hunks after accept = %v", got)
	}
}

func TestDiffIgnoreWhitespacePreservesLineAndByteBoundaries(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		added, deleted int
	}{
		{"horizontal whitespace", "a\tb\n \n", " ab \n\t\n", 0, 0},
		{"newline omitted", "hello\n", "  hello ", 1, 1},
		{"blank line inserted", "hello\n", "hello\n\t\n", 1, 0},
		{"whitespace-only file", "", "\t ", 1, 0},
		{"non-ASCII space", "a\u00a0b\n", "ab\n", 1, 1},
		{"invalid UTF-8", "a\xff b\n", "a\t\xffb\n", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &DiffState{Old: NewBuffer(c.old), New: NewBuffer(c.new), IgnoreWhitespace: true}
			if add, del := d.Stats(); add != c.added || del != c.deleted {
				t.Fatalf("stats = +%d -%d, want +%d -%d", add, del, c.added, c.deleted)
			}
		})
	}
}

func TestDiffIgnoreWhitespaceRestartsBackgroundComparison(t *testing.T) {
	jobs := holdDiffs(t)
	const lines = diffSyncLines
	old := strings.Repeat("call()\n", lines)
	new := strings.Repeat("\tcall()\n", lines)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(new)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	d.IgnoreWhitespace = true
	d.Refresh()
	tt.Frame()
	if len(*jobs) != 2 || !d.Comparing() {
		t.Fatalf("comparisons started = %d, Comparing = %v, want 2 and true", len(*jobs), d.Comparing())
	}
	(*jobs)[0]()
	tt.Frame()
	if got := d.Hunks(); len(got) != 0 || !d.Comparing() {
		t.Fatalf("took stale exact comparison: %d hunks, Comparing = %v", len(got), d.Comparing())
	}
	(*jobs)[1]()
	tt.Frame()
	if got := d.Hunks(); len(got) != 0 || d.Comparing() {
		t.Fatalf("ignored comparison: %d hunks, Comparing = %v", len(got), d.Comparing())
	}
}

func TestDiffIgnoreWhitespaceWithPatches(t *testing.T) {
	const old, new = "a\nb\n", " a\nb\n"
	p := DiffPatch("file.txt", "file.txt", old, new)
	d := &DiffState{IgnoreWhitespace: true}
	d.SetPatch(p)
	if got := d.Hunks(); len(got) != 1 {
		t.Fatalf("partial patch hunks = %v, want supplied hunk", got)
	}
	if err := d.SetPatchFiles(p, old, new); err != nil {
		t.Fatal(err)
	}
	if got := d.Hunks(); len(got) != 0 {
		t.Fatalf("full file hunks under IgnoreWhitespace = %v", got)
	}
	d.IgnoreWhitespace = false
	d.Refresh()
	if got := d.Hunks(); len(got) != 1 {
		t.Fatalf("full file exact hunks = %v, want one", got)
	}
}

func TestDiffIgnoreWhitespaceWrapAlignment(t *testing.T) {
	old := strings.Repeat("a", 30) + "\nafter\n"
	nw := strings.Repeat(" ", 16) + strings.Repeat("a", 30) + "\nafter\n"
	d := &DiffState{
		Old:              NewBuffer(old),
		New:              NewBuffer(nw),
		Layout:           DiffSplit,
		Wrap:             true,
		IgnoreWhitespace: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 650, 400)
	tt.Frame()
	tt.Frame()
	if len(d.Hunks()) != 0 {
		t.Fatalf("hunks = %v, want none", d.Hunks())
	}
	rOld := d.eds[0].view.heights.wraps.rows(0)
	rNew := d.eds[1].view.heights.wraps.rows(0)
	if rOld == rNew {
		t.Fatalf("test setup: wanted different wrapped row counts on line 0, got %d and %d", rOld, rNew)
	}
	if topOld, topNew := d.LineTop(DiffOld, 1), d.LineTop(DiffNew, 1); topOld != topNew {
		t.Fatalf("line 1 misaligned across split sides: old=%v new=%v (line 0 wrapped %d vs %d rows)", topOld, topNew, rOld, rNew)
	}
}

// Within a changed line, whitespace is no change to highlight either.
func TestDiffIgnoreWhitespaceInline(t *testing.T) {
	const old = "const a = oldValue\nleft( x )\na b\n"
	const new = "\t\tconst  a = newValue\n  right(x)\n\ta\tc\n"
	texts := func(b *Buffer, words map[int][]diffRange) (out []string) {
		text, _ := b.snapshot()
		for i := range text.LineCount() {
			for _, r := range words[i] {
				out = append(out, text.Line(i)[r.start:r.end])
			}
		}
		return out
	}
	for _, c := range []struct {
		mode     DiffInline
		ignore   bool
		old, new []string
	}{
		{DiffInlineWordAlt, true, []string{"oldValue", "left", "b"}, []string{"newValue", "right", "c"}},
		{DiffInlineWord, true, []string{"oldValue", "left", "b"}, []string{"newValue", "right", "c"}},
		{DiffInlineWordLine, true, []string{"oldValue", "left", "b"}, []string{"newValue", "right", "c"}},
		{DiffInlineWord, false, []string{" ", "oldValue", "left", " ", " ", " b"}, []string{"\t\t", "  ", "newValue", "  right", "\t", "\tc"}},
	} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(new), IgnoreWhitespace: c.ignore}
		if got, want := d.Hunks(), []DiffHunk{{0, 3, 0, 3}}; !slices.Equal(got, want) {
			t.Fatalf("hunks = %v, want %v", got, want)
		}
		w := d.model.wordsOf(0, c.mode)
		if got := texts(d.Old, w.oldWords); !slices.Equal(got, c.old) {
			t.Errorf("mode %v, ignoring %v: old highlights %q, want %q", c.mode, c.ignore, got, c.old)
		}
		if got := texts(d.New, w.newWords); !slices.Equal(got, c.new) {
			t.Errorf("mode %v, ignoring %v: new highlights %q, want %q", c.mode, c.ignore, got, c.new)
		}
	}
}
