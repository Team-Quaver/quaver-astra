package editor

import (
	"fmt"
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
	v := view{}
	end := &lineLayout{n: 2, exact: true}
	changed := &lineLayout{n: 1, exact: true}
	v.lines.m = map[int]*lineLayout{1: changed, 2: end}
	v.moveLines([]change{{oldLine: 1, oldEndLine: 2, newLine: 1, newEndLine: 2, keepsEndLine: true}})
	if len(v.lines.m) != 1 || v.lines.m[2] != end || end.n != 2 || end.exact {
		t.Fatal("preserved end line was not retained and marked for token refresh")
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
