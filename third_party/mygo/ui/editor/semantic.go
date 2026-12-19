package editor

import (
	"cmp"
	"slices"
	"sort"
)

// SemanticToken colors bytes Start to End as Kind through the editor's
// normal theme, so external semantic highlighting matches its lexer.
type SemanticToken struct {
	Start, End int
	Kind       TokenKind
}

// semanticTokens finds the tokens of a stretch of text among those the app
// gave, which can be as many as the words of a long file: they are put in
// order once, not looked through at every line painted.
type semanticTokens struct {
	// given is the app's slice, kept to tell when it is another one.
	given []SemanticToken
	// sorted are its tokens by Start, given itself when already in order.
	sorted []SemanticToken
	// reach[i] is the furthest end of sorted[:i+1].
	reach []int
}

// set takes the tokens the app has now, reading a slice it has not read.
func (s *semanticTokens) set(given []SemanticToken) {
	if len(given) == len(s.given) && (len(given) == 0 || &given[0] == &s.given[0]) {
		return
	}
	byStart := func(a, b SemanticToken) int { return cmp.Compare(a.Start, b.Start) }
	sorted := given
	if !slices.IsSortedFunc(given, byStart) {
		sorted = slices.Clone(given)
		slices.SortStableFunc(sorted, byStart)
	}
	s.given, s.sorted, s.reach = given, sorted, make([]int, len(sorted))
	end := 0
	for i, t := range sorted {
		end = max(end, t.End)
		s.reach[i] = end
	}
}

// between returns the tokens that may touch bytes from to to, in order:
// all that do, and possibly some ending before from, when one before them
// reaches past it.
func (s *semanticTokens) between(from, to int) []SemanticToken {
	i := sort.Search(len(s.reach), func(i int) bool { return s.reach[i] > from })
	j := i + sort.Search(len(s.sorted)-i, func(k int) bool { return s.sorted[i+k].Start >= to })
	return s.sorted[i:j]
}
