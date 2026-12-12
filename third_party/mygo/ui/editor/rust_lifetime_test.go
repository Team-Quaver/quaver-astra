package editor

import (
	"strings"
	"testing"
)

func TestRustLifetimeBracketsAndFold(t *testing.T) {
	src := "fn origo<'a>(x: &'a str) -> &'a str {\n\tlet c = 'a';\n\tx\n}\n"
	st := &State{Buffer: NewBuffer(src)}
	st.Buffer.SetLanguage(LanguageNamed("rust"))
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 400)
	tt.Frame()

	// Bracket matching across the opening '{' on the lifetime signature line.
	openBrace := strings.IndexByte(src, '{')
	closeBrace := strings.LastIndexByte(src, '}')
	st.Select(openBrace+1, openBrace+1)
	st.Run(MoveToBracket)
	if sel := st.Selection(); sel.Head != closeBrace {
		t.Fatalf("MoveToBracket from '{' landed at %d, want %d", sel.Head, closeBrace)
	}
	st.Run(MoveToBracket)
	if sel := st.Selection(); sel.Head != openBrace+1 {
		t.Fatalf("MoveToBracket from '}' landed at %d, want %d", sel.Head, openBrace+1)
	}

	// Bracket matching across '(' and ')' enclosing the &'a str parameter.
	openParen := strings.IndexByte(src, '(')
	closeParen := strings.IndexByte(src, ')')
	st.Select(openParen+1, openParen+1)
	st.Run(MoveToBracket)
	if sel := st.Selection(); sel.Head != closeParen {
		t.Fatalf("MoveToBracket from '(' landed at %d, want %d", sel.Head, closeParen)
	}

	// Code folding on the lifetime signature line.
	st.Select(0, 0)
	if !st.ed.foldable(0) {
		t.Fatal("expected line 0 with Rust lifetimes to be foldable")
	}
	st.Fold(0)
	tt.Frame()
	if len(st.ed.folds) != 1 || st.ed.folds[0] != (fold{0, 2}) {
		t.Fatalf("folds = %v, want [{0 2}]", st.ed.folds)
	}
}
