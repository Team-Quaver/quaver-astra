package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func TestViewMoveLines(t *testing.T) {
	const src = "00\n11\nAA\nBB\n44\n55\n66"
	for _, tc := range []struct {
		name  string
		edits []Edit
		// For each old line, its new position, or -1 if dropped.
		to    []int
		count int
	}{
		{"type", []Edit{{Start: 4, End: 4, Text: "x"}}, []int{0, -1, 2, 3, 4, 5, 6}, 7},
		{"replace multiline", []Edit{{Start: 4, End: 7, Text: "x\ny"}}, []int{0, -1, -1, 3, 4, 5, 6}, 7},
		{"insert newline", []Edit{{Start: 4, End: 4, Text: "x\ny"}}, []int{0, -1, 3, 4, 5, 6, 7}, 8},
		{"delete newline", []Edit{{Start: 5, End: 6}}, []int{0, -1, -1, 2, 3, 4, 5}, 6},
		{"compensating batch", []Edit{{Start: 4, End: 4, Text: "x\ny"}, {Start: 14, End: 15}}, []int{0, -1, 3, 4, -1, -1, 6}, 7},
		{"batch shifting after its first edit", []Edit{{Start: 4, End: 4, Text: "x"}, {Start: 10, End: 10, Text: "\n"}}, []int{0, -1, 2, -1, 5, 6, 7}, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := NewBuffer(src)
			v := view{buf: buf}
			v.sync(nil)
			v.lines.m = make(map[int]*lineLayout)
			before := make([]*lineLayout, len(tc.to))
			for i := range before {
				before[i] = &lineLayout{n: i, text: v.text.Line(i), start: v.text.LineStart(i), exact: true}
				v.lines.m[i] = before[i]
			}
			buf.Edit(tc.edits...)
			if !v.sync(nil) {
				t.Fatal("incremental edit was not followed")
			}
			if got := v.text.LineCount(); got != tc.count {
				t.Fatalf("line count = %d, want %d", got, tc.count)
			}
			kept := 0
			for old, n := range tc.to {
				if n < 0 {
					continue
				}
				kept++
				l := v.lines.m[n]
				if l != before[old] {
					t.Fatalf("line %d did not keep layout from old line %d", n, old)
				}
				if l.n != n || l.text != v.text.Line(n) || l.start != v.text.LineStart(n) || l.exact != (n == 0) {
					t.Fatalf("line %d: number %d, text %q, start %d, exact %t", n, l.n, l.text, l.start, l.exact)
				}
			}
			if got := len(v.lines.m); got != kept {
				t.Fatalf("kept %d layouts, want %d", got, kept)
			}
		})
	}
}

func TestViewMoveLinesKeepsEndLine(t *testing.T) {
	for _, tc := range []struct {
		name string
		move func(*view, []change)
	}{
		{"scan", (*view).moveLines},
		{"ordered", (*view).moveLinesMany},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := view{}
			end := &lineLayout{n: 2, exact: true}
			changed := &lineLayout{n: 1, exact: true}
			v.lines.m = map[int]*lineLayout{1: changed, 2: end}
			tc.move(&v, []change{{oldLine: 1, oldEndLine: 2, newLine: 1, newEndLine: 2, keepsEndLine: true}})
			if len(v.lines.m) != 1 || v.lines.m[2] != end || end.n != 2 || end.exact {
				t.Fatal("preserved end line was not retained and marked for token refresh")
			}
			if changed.n != 1 || !changed.exact {
				t.Fatal("dropped line was moved")
			}
		})
	}
}

func TestViewMoveLinesRefreshesDownstreamTokens(t *testing.T) {
	st := &State{Buffer: NewBuffer("package p\n  \nvar x = 1\n")}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 500, 300)
	v := &st.ed.view
	v.advanceSyntax(2, time.Hour)
	tt.Frame()
	l := v.line(2)
	if !l.exact || len(l.toks) == 0 || l.toks[0].Kind != TokenKeyword {
		t.Fatalf("expected confirmed Go keyword, got %v (exact %t)", l.toks, l.exact)
	}
	st.Buffer.Edit(Edit{Start: 10, End: 12, Text: "/*"})
	v.sync(nil)
	if !v.lines.m[0].exact {
		t.Fatal("default tokenHighlighter cleared exact on line above edit")
	}
	if v.lines.m[2] != l || l.exact {
		t.Fatal("expected reused layout with unconfirmed tokens")
	}
	v.advanceSyntax(2, time.Hour)
	l = v.line(2)
	if !l.exact || len(l.toks) == 0 || l.toks[0].Kind != TokenComment {
		t.Fatalf("expected confirmed block comment, got %v (exact %t)", l.toks, l.exact)
	}
}

func TestViewMoveLinesLargeBatch(t *testing.T) {
	for _, sparse := range []bool{false, true} {
		buf := NewBuffer(strings.Repeat("abcdef\n", 200))
		v := view{buf: buf}
		v.sync(nil)
		v.lines.m = make(map[int]*lineLayout)
		want := make(map[int]*lineLayout)
		for n := range v.text.LineCount() {
			if sparse && n > 10 && n < 180 {
				continue
			}
			l := &lineLayout{n: n, text: v.text.Line(n), start: v.text.LineStart(n), exact: true}
			v.lines.m[n] = l
			if n < 20 || n >= 60 {
				want[n] = l
			}
		}
		var edits []Edit
		for n := 20; n < 60; n++ {
			// Multiple edits on a line must invalidate just that same layout.
			for _, col := range []int{1, 3} {
				at := buf.Offset(Pos{Line: n, Col: col})
				edits = append(edits, Edit{Start: at, End: at, Text: "x"})
			}
		}
		buf.Edit(edits...)
		if !v.sync(func(cs []change) {
			if len(cs) != len(edits) || !editsKeepLines(cs) {
				t.Fatalf("expected %d line-preserving changes, got %d", len(edits), len(cs))
			}
		}) || len(v.lines.m) != len(want) {
			t.Fatalf("retained %d layouts, want %d", len(v.lines.m), len(want))
		}
		for n, l := range want {
			if v.lines.m[n] != l || l.n != n || l.start != v.text.LineStart(n) || l.exact != (n < 20) {
				t.Fatalf("line %d: retained layout does not match", n)
			}
		}
	}
}

// A batch can have no net change in line count yet move layouts between edits.
func TestViewMoveLinesLargeCompensatingBatch(t *testing.T) {
	const block = "00\n11\nAA\nBB\n44\n55\n66\n"
	const groups = 40
	// Retain different layouts on either side of a split and a join.
	to := [...]int{0, -1, 3, 4, -1, -1, 6}
	buf := NewBuffer(strings.Repeat(block, groups))
	buf.SetLanguage(&Language{
		Name: "test",
		Tokenizer: HighlighterFunc(func(Snapshot, func()) Highlighter {
			return &staticHighlighter{tokens: func(int, string) []Token { return nil }}
		}),
	})
	v := view{buf: buf}
	v.sync(nil)
	v.followHighlighter()
	v.lines.m = make(map[int]*lineLayout)
	want := make(map[int]*lineLayout)
	for i := range v.text.LineCount() {
		l := &lineLayout{n: i, text: v.text.Line(i), start: v.text.LineStart(i), exact: true}
		v.lines.m[i] = l
		if n := to[i%len(to)]; n >= 0 {
			want[i-i%len(to)+n] = l
		}
	}
	var edits []Edit
	for i := range groups {
		start := i * len(block)
		edits = append(edits,
			Edit{Start: start + 4, End: start + 4, Text: "x\ny"},
			Edit{Start: start + 14, End: start + 15})
	}
	buf.Edit(edits...)
	if !v.sync(func(cs []change) {
		if len(cs) != len(edits) || editsKeepLines(cs) {
			t.Fatalf("expected %d line-shifting changes, got %d", len(edits), len(cs))
		}
	}) || len(v.lines.m) != len(want) {
		t.Fatalf("retained %d layouts, want %d", len(v.lines.m), len(want))
	}
	for n, l := range want {
		if v.lines.m[n] != l || l.n != n || l.text != v.text.Line(n) || l.start != v.text.LineStart(n) || l.exact {
			t.Fatalf("line %d: retained layout does not match", n)
		}
	}
}

func BenchmarkViewMoveLines(b *testing.B) {
	for _, rows := range []int{32, 128, 512} {
		b.Run(fmt.Sprintf("cached-%d", rows), func(b *testing.B) {
			v := view{}
			v.lines.m = make(map[int]*lineLayout, rows)
			for i := range rows {
				v.lines.m[i] = &lineLayout{n: i}
			}
			mid := rows / 2
			edited := v.lines.m[mid]
			cs := []change{{oldLine: mid, oldEndLine: mid, newLine: mid, newEndLine: mid}}
			b.ReportAllocs()
			for b.Loop() {
				v.moveLines(cs)
				v.lines.m[mid] = edited
			}
		})
	}
}

// The ordered lookup of a large batch moves and drops the same layouts as
// looking through the changes for each.
func TestViewMoveLinesManyMatchesScan(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for iter := range 300 {
		var src strings.Builder
		for range 1 + r.IntN(60) {
			src.WriteString(strings.Repeat("a", r.IntN(6)))
			src.WriteByte('\n')
		}
		buf := NewBuffer(src.String())
		v := view{buf: buf}
		v.sync(nil)
		size, lines := v.text.Len(), v.text.LineCount()
		var edits []Edit
		for at := 0; at <= size; {
			at += r.IntN(8)
			if at > size {
				break
			}
			end := min(size, at+[]int{0, 0, 1, 3, 9}[r.IntN(5)])
			text := []string{"", "x", "\n", "x\ny", "\n\n"}[r.IntN(5)]
			edits = append(edits, Edit{Start: at, End: end, Text: text})
			at = end
		}
		if len(edits) == 0 {
			continue
		}
		buf.Edit(edits...)
		var cs []change
		v.sync(func(c []change) { cs = c })
		if len(cs) == 0 {
			continue
		}
		scan, many := &view{}, &view{}
		scan.lines.m = make(map[int]*lineLayout)
		many.lines.m = make(map[int]*lineLayout)
		for n := range lines {
			if r.IntN(4) > 0 {
				scan.lines.m[n] = &lineLayout{n: n, exact: true}
				many.lines.m[n] = &lineLayout{n: n, exact: true}
			}
		}
		scan.moveLinesScan(cs)
		many.moveLinesMany(cs)
		if len(scan.lines.m) != len(many.lines.m) {
			t.Fatalf("iteration %d: kept %d layouts, scan kept %d", iter, len(many.lines.m), len(scan.lines.m))
		}
		for n, l := range scan.lines.m {
			m := many.lines.m[n]
			if m == nil || m.n != l.n || m.exact != l.exact {
				t.Fatalf("iteration %d: line %d: got %+v, scan %+v", iter, n, m, l)
			}
		}
	}
}
