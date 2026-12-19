package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestSemanticTokensOverrideLexerColor(t *testing.T) {
	ct := newEditorTest(t, "go", "var value = 1")
	line := ct.st.ed.view.line(0)
	before := ct.st.ed.rowKey(0, ct.st.ed.view.heights.geometry(0))
	ct.st.SemanticTokens = []SemanticToken{{Start: 4, End: 9, Kind: TokenFunction}}
	ct.st.Refresh()
	ct.tt.Frame()
	var colors runColors
	ct.st.ed.view.colorsOf(line, &colors)
	want := ct.st.ed.view.theme.TokenColor(TokenFunction)
	if got := colors.at(line.toDisp(5, false), ct.st.ed.view.theme.Text); got != want {
		t.Fatalf("semantic color = %v, want function color", got)
	}
	if after := ct.st.ed.rowKey(0, ct.st.ed.view.heights.geometry(0)); after == before {
		t.Fatal("the row does not paint again for its semantic colors")
	}
}

// The tokens of a stretch are found in whatever order they were given,
// one reaching over many lines included.
func TestSemanticTokensBetween(t *testing.T) {
	given := []SemanticToken{
		{Start: 40, End: 45}, {Start: 0, End: 100}, {Start: 10, End: 12}, {Start: 60, End: 70},
	}
	var s semanticTokens
	s.set(given)
	touching := func(from, to int) []int {
		var starts []int
		for _, t := range s.between(from, to) {
			if t.Start < to && t.End > from {
				starts = append(starts, t.Start)
			}
		}
		return starts
	}
	for _, c := range []struct {
		from, to int
		want     []int
	}{
		{0, 5, []int{0}}, {11, 41, []int{0, 10, 40}}, {50, 55, []int{0}},
		{65, 200, []int{0, 60}}, {100, 200, nil},
	} {
		if got := touching(c.from, c.to); !slices.Equal(got, c.want) {
			t.Errorf("tokens touching %d to %d start at %v, want %v", c.from, c.to, got, c.want)
		}
	}
	if given[0].Start != 40 {
		t.Fatal("the app's slice was put in order in place")
	}
	s.set(nil)
	if got := touching(0, 200); got != nil {
		t.Fatalf("cleared, tokens start at %v", got)
	}
}

// Where tokens overlap the one starting later shows, and another slice
// takes the first one's place.
func TestSemanticTokensOverlapAndReplace(t *testing.T) {
	ct := newEditorTest(t, "go", "a := 1\nvar value = 1")
	ed := &ct.st.ed
	colorAt := func(line, column int) style.Color {
		l := ed.view.line(line)
		var colors runColors
		ed.view.colorsOf(l, &colors)
		return colors.at(l.toDisp(column, false), ed.view.theme.Text)
	}
	set := func(tokens ...SemanticToken) {
		ct.st.SemanticTokens = tokens
		ct.st.Refresh()
		ct.tt.Frame()
	}
	start := ed.view.text.LineStart(1)
	set(SemanticToken{Start: start + 6, End: start + 7, Kind: TokenKeyword},
		SemanticToken{Start: start + 4, End: start + 9, Kind: TokenFunction})
	th := ed.view.theme
	if colorAt(1, 4) != th.TokenColor(TokenFunction) || colorAt(1, 6) != th.TokenColor(TokenKeyword) {
		t.Fatal("the token starting later does not show over the one around it")
	}
	set(SemanticToken{Start: start + 4, End: start + 9, Kind: TokenType})
	if colorAt(1, 6) != th.TokenColor(TokenType) {
		t.Fatal("another slice of tokens was not taken")
	}
	set()
	if colorAt(1, 4) == th.TokenColor(TokenType) {
		t.Fatal("cleared, the semantic color stays")
	}
}
