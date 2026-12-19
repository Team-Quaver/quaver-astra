package editor

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// foldAt folds the lines a fold at or above the caret holds, afterFold
// moving carets out of what it hides; unfoldAt unfolds it again.
func TestFoldAtUnfoldAt(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tone()\n\ttwo()\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	// A caret inside what the fold of the first line hides.
	ct.st.SetSelections(Selection{Anchor: r.LineStart(2), Head: r.LineStart(2)})
	if !ed.foldAt(r.LineStart(2)) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 1 || ed.folds[0] != (fold{0, 2}) {
		t.Fatalf("folds %v", ed.folds)
	}
	// The caret left the hidden lines for the end of the folding line.
	if head := ed.sels[0].head; head != r.LineEnd(0) {
		t.Fatalf("the caret moved to %d, want %d", head, r.LineEnd(0))
	}
	// Unfolding the line it hides takes the fold away.
	if !ed.unfoldAt(r.LineStart(2), false) {
		t.Fatal("the unfold did not take")
	}
	if len(ed.folds) != 0 {
		t.Fatalf("folds %v", ed.folds)
	}
	// Unfolding again has nothing to take.
	if ed.unfoldAt(r.LineStart(2), false) {
		t.Fatal("unfolded a fold there was not")
	}
}

// unfoldAt takes the folds holding a line, and, recursively, those
// inside the widest of them.
func TestUnfoldAtRecursive(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t\tmore()\n\t}\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	ed.foldAt(0)
	ed.foldAt(r.LineStart(1))
	if len(ed.folds) != 2 {
		t.Fatalf("folds %v", ed.folds)
	}
	// The line of more() holds the inner fold and sits in the outer
	// one, which only the recursive unfold takes.
	if !ed.unfoldAt(r.LineStart(3), true) {
		t.Fatal("the unfold did not take")
	}
	if len(ed.folds) != 0 {
		t.Fatalf("folds %v", ed.folds)
	}
}

// foldRecursive folds the fold at a line and those inside it.
func TestFoldRecursive(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t}\n}\ntail")
	ed := &ct.st.ed
	if !ed.foldRecursive(0) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 2 || ed.folds[0] != (fold{0, 3}) || ed.folds[1] != (fold{1, 2}) {
		t.Fatalf("folds %v", ed.folds)
	}
	// An inner fold already folded does not fold again.
	ed.unfoldAt(0, false)
	if len(ed.folds) != 1 {
		t.Fatalf("folds %v", ed.folds)
	}
	if !ed.foldRecursive(0) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 2 || !ed.isFolded(0) || !ed.isFolded(1) {
		t.Fatalf("folds %v", ed.folds)
	}
}

// foldRecursive reports a fold it could not start.
func TestFoldRecursiveNone(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntwo\n")
	ed := &ct.st.ed
	if ed.foldRecursive(0) {
		t.Fatal("folded lines that fold not")
	}
}

// foldAt does not fold again below folds it walks past going up.
func TestFoldAtPastFolds(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t\tmore()\n\t}\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	ed.foldAt(0)
	ed.foldAt(r.LineStart(1))
	before := len(ed.folds)
	// The line of } folds nothing: the folds above it are folded
	// already, and it starts none.
	if ed.foldAt(r.LineStart(4)) {
		t.Fatal("folded a line that folds not")
	}
	if len(ed.folds) != before {
		t.Fatalf("folds %v", ed.folds)
	}
}

// foldRanges answers indent folds from one pass over the lines
// (indentEnds) and must find the folds foldEnd finds line by line:
// mixed tabs and spaces, blank and whitespace-only lines, brackets
// and imports, in languages with and without them.
func TestFoldRangesMatchesFoldEnd(t *testing.T) {
	pieces := []string{"x", "f() {", "}", "g(", ")", "import \"a\"", "import (", "y := 1", "// c"}
	indents := []string{"", " ", "  ", "    ", "\t", "\t ", "\t\t", "  \t"}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, lang := range []string{"", "go"} {
		for range 60 {
			var b strings.Builder
			for n := 1 + rng.IntN(40); n > 0; n-- {
				switch rng.IntN(8) {
				case 0:
					b.WriteString("\n")
				case 1:
					b.WriteString(indents[rng.IntN(len(indents))] + "\n")
				default:
					b.WriteString(indents[rng.IntN(len(indents))] + pieces[rng.IntN(len(pieces))] + "\n")
				}
			}
			text := strings.TrimSuffix(b.String(), "\n")
			if rng.IntN(2) == 0 {
				text += "\n"
			}
			ct := newEditorTest(t, lang, text)
			ed := &ct.st.ed
			r := &ed.view.text
			// The folds as foldRanges found them before indentEnds:
			// foldEnd, scanning forward, for every line.
			var want []fold
			var wantDepths []int
			var stack []fold
			for line := 0; line < r.LineCount()-1; line++ {
				for len(stack) > 0 && stack[len(stack)-1].end < line {
					stack = stack[:len(stack)-1]
				}
				if !ed.foldable(line) {
					if _, ok := ed.trailingOpener(line, r.Line(line)); !ok {
						continue
					}
				}
				if end, ok := ed.foldEnd(line); ok {
					f := fold{line, end}
					want = append(want, f)
					wantDepths = append(wantDepths, len(stack)+1)
					stack = append(stack, f)
				}
			}
			got, depths := ed.foldRanges()
			if !slices.Equal(got, want) || !slices.Equal(depths, wantDepths) {
				t.Fatalf("%q in %q: folds %v at %v, want %v at %v", text, lang, got, depths, want, wantDepths)
			}
		}
	}
}
