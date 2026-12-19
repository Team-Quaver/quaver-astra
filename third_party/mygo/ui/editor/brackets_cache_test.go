package editor

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func freshEnclosing(ed *editor, off int) (Range, Range, bool) {
	saved := ed.brackets
	ed.brackets = bracketCache{}
	o, c, ok := ed.enclosingBrackets(off)
	ed.brackets = saved
	return o, c, ok
}

func assertBracketsMatchFresh(t *testing.T, ed *editor, off int, label string) {
	t.Helper()
	gotO, gotC, gotOK := ed.enclosingBrackets(off)
	wantO, wantC, wantOK := freshEnclosing(ed, off)
	if gotOK != wantOK || (wantOK && (gotO != wantO || gotC != wantC)) {
		t.Fatalf("%s (off=%d): cached=(%v,%v,%v) != fresh=(%v,%v,%v)",
			label, off, gotO, gotC, gotOK, wantO, wantC, wantOK)
	}
}

func TestBracketCacheIncrementalEditsAndMoves(t *testing.T) {
	src := strings.Join([]string{
		"package main",
		"",
		"func demo(a int) {",
		"\tfoo(a)",
		"\t// comment (ignored)",
		"\ts := \"str (ignored)\"",
		"\tbar(x)",
		"}",
		"",
		"var top = 1",
	}, "\n")

	st := &State{Buffer: NewBuffer(src)}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 800, 600)
	st.ed.view.advanceSyntax(st.ed.view.text.LineCount(), time.Hour)
	tt.Frame()

	ed := &st.ed

	// 1. Typing & backspacing inside foo(a) preserves and shifts closing bracket.
	fooA := strings.Index(src, "foo(a)") + len("foo(a")
	st.Select(fooA, fooA)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "initial foo(a|)")

	tt.Type("bc")
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "after typing bc in foo(abc|)")

	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "after backspace in foo(ab|)")

	// 2. Moving off a touching close bracket: foo(ab)| -> type x -> foo(ab)x| -> backspace -> foo(ab)|.
	afterClose := st.ed.sels[0].head + 1
	st.Select(afterClose, afterClose)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "touching close foo(ab)|")

	tt.Type("x")
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "moved off close foo(ab)x|")

	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "back onto close foo(ab)|")

	// 3. Typing // before a code bracket turns it into a comment and invalidates cache.
	barLine := st.Buffer.Offset(Pos{Line: 6, Col: 1})
	st.Select(barLine, barLine)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "before bar(x)")

	tt.Type("//")
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "commented out bar(x)")

	// Move across the commented-out bracket on the same line.
	endBar := st.Buffer.Offset(Pos{Line: 6, Col: 9})
	st.Select(endBar, endBar)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "moved past commented bar(x)")

	// 4. Typing /* changes exit lexer state and invalidates cache.
	tt.Type("/*")
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "opened block comment /*")

	// 5. Top-level editing (no enclosing brackets).
	topOff := st.Buffer.Offset(Pos{Line: 9, Col: 11})
	st.Select(topOff, topOff)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "top-level initial")
	tt.Type("23")
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "top-level typed")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	assertBracketsMatchFresh(t, ed, st.ed.sels[0].head, "top-level backspace")
}

func TestBracketCacheScanBytesBoundary(t *testing.T) {
	// Place an unmatched '{' just past bracketScanBytes (64 KiB) before the caret,
	// then delete characters so it enters the 64 KiB scan window.
	var b strings.Builder
	b.WriteString("func big() {\n")
	padLine := strings.Repeat("a", 80) + "\n"
	for b.Len() < bracketScanBytes+16 {
		b.WriteString(padLine)
	}
	b.WriteString("xxxxxxxxxx\n")

	st := &State{Buffer: NewBuffer(b.String())}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 800, 600)
	st.ed.view.advanceSyntax(st.ed.view.text.LineCount(), time.Hour)
	tt.Frame()

	lastLine := st.Buffer.LineCount() - 2
	off := st.Buffer.Offset(Pos{Line: lastLine, Col: 10})
	st.Select(off, off)
	tt.Frame()
	assertBracketsMatchFresh(t, &st.ed, st.ed.sels[0].head, "just outside 64KiB")

	// Backspace across the 64 KiB boundary; stopLine changes and must recompute.
	for range 10 {
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		assertBracketsMatchFresh(t, &st.ed, st.ed.sels[0].head, "crossing 64KiB boundary")
	}
}

func TestBracketCacheDifferentialRandomized(t *testing.T) {
	for _, lang := range []string{"go", ""} {
		t.Run("lang="+lang, func(t *testing.T) {
			src := strings.Join([]string{
				"package p",
				"func f(a, b int) {",
				"\tif (a > 0) {",
				"\t\ts := \"hi (x)\"",
				"\t\t// note [y]",
				"\t\t_ = s",
				"\t}",
				"}",
				"var z = 0",
			}, "\n")
			st := &State{Buffer: NewBuffer(src)}
			if lang != "" {
				st.Buffer.SetLanguage(LanguageNamed(lang))
			}
			tt := newTester(func() {
				focus(View(st).Style(fillStyle))
			}, 800, 600)
			if lang != "" {
				st.ed.view.advanceSyntax(st.ed.view.text.LineCount(), time.Hour)
			}
			tt.Frame()

			rng := rand.New(rand.NewPCG(20261214, 7777))
			alphabet := []string{"a", "b", " ", "(", ")", "{", "}", "[", "]", "\"", "'", "`", "/", "*", "\n", "//", "/*"}

			for step := range 500 {
				n := st.Buffer.Len()
				switch rng.IntN(7) {
				case 0, 1: // type plain or syntax char
					tt.Type(alphabet[rng.IntN(len(alphabet))])
				case 2: // backspace
					tt.Key(0, ui.KeyBackspace)
				case 3: // delete
					tt.Key(0, ui.KeyDelete)
				case 4: // move caret within same line
					head := st.ed.sels[0].head
					line := st.ed.view.text.LineOf(min(head, n))
					ls := st.ed.view.text.LineStart(line)
					ll := len(st.ed.view.text.Line(line))
					target := ls + rng.IntN(ll+1)
					st.Select(target, target)
				case 5: // jump caret anywhere
					target := rng.IntN(n + 1)
					st.Select(target, target)
				case 6: // programmatic single-line edit on current line
					head := st.ed.sels[0].head
					line := st.ed.view.text.LineOf(min(head, n))
					ls := st.ed.view.text.LineStart(line)
					ll := len(st.ed.view.text.Line(line))
					a := ls + rng.IntN(ll+1)
					z := a + rng.IntN(min(3, ls+ll-a)+1)
					ins := alphabet[rng.IntN(len(alphabet)-1)] // single line
					if ins == "\n" {
						ins = "x"
					}
					st.Buffer.Edit(Edit{Start: a, End: z, Text: ins})
				}
				if lang != "" {
					st.ed.view.advanceSyntax(st.ed.view.text.LineCount(), time.Hour)
				}
				tt.Frame()
				assertBracketsMatchFresh(t, &st.ed, st.ed.sels[0].head, "step")
				_ = step
			}
		})
	}
}

// TestBracketCacheWindowEdge moves the caret and edits on a line whose
// scan for an opening bracket reaches as far as a '{' from some of its
// columns and not from others, 64 KiB back by the byte or 1000 lines
// back by the line: the cache holds only while the result would.
func TestBracketCacheWindowEdge(t *testing.T) {
	bytesEdge := func(b *strings.Builder) {
		for b.Len()+81 <= bracketScanBytes-2 {
			b.WriteString(strings.Repeat("x", 80) + "\n")
		}
		b.WriteString(strings.Repeat("x", bracketScanBytes-2-b.Len()) + "\n")
	}
	linesEdge := func(b *strings.Builder) {
		for range bracketScanLines {
			b.WriteString("x\n")
		}
	}
	for _, lang := range []string{"go", ""} {
		for name, pad := range map[string]func(*strings.Builder){"bytes": bytesEdge, "lines": linesEdge} {
			t.Run(name+"/lang="+lang, func(t *testing.T) {
				var b strings.Builder
				b.WriteString("{\n")
				pad(&b)
				start := b.Len()
				b.WriteString("abcdef}\n")
				st := &State{Buffer: NewBuffer(b.String())}
				if lang != "" {
					st.Buffer.SetLanguage(LanguageNamed(lang))
				}
				tt := newTester(func() {
					focus(View(st).Style(fillStyle))
				}, 800, 600)
				if lang != "" {
					st.ed.view.advanceSyntax(st.ed.view.text.LineCount(), time.Hour)
				}
				tt.Frame()
				sweep := func(label string) {
					line := st.ed.view.text.LineOf(start)
					n := len(st.ed.view.text.Line(line))
					for _, cols := range [][2]int{{0, n}, {n, 0}} {
						for col := cols[0]; ; {
							st.Select(start+col, start+col)
							tt.Frame()
							assertBracketsMatchFresh(t, &st.ed, start+col, label)
							if col == cols[1] {
								break
							}
							if cols[1] > col {
								col++
							} else {
								col--
							}
						}
					}
				}
				sweep("move")
				for col := range 6 {
					st.Select(start+col, start+col)
					tt.Frame()
					for range 3 {
						tt.Type("y")
						tt.Frame()
						assertBracketsMatchFresh(t, &st.ed, st.ed.sels[0].head, "type")
					}
					for range 3 {
						tt.Key(0, ui.KeyBackspace)
						tt.Frame()
						assertBracketsMatchFresh(t, &st.ed, st.ed.sels[0].head, "backspace")
					}
				}
				sweep("move after edits")
			})
		}
	}
}
