package editor

import (
	"slices"
	"testing"
)

func TestFindInSelectionScopeAcrossReplaceAndUndo(t *testing.T) {
	t.Run("replace all then undo keeps matches at start of selection", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo bar foo]\nfoo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 2 {
			t.Fatalf("initial matches = %d, want 2", n)
		}

		f.replace = "quux"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "quux bar quux\nfoo" {
			t.Fatalf("after replaceAll: %q", got)
		}

		ct.run(Undo)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "foo bar foo\nfoo" {
			t.Fatalf("after undo: %q", got)
		}
		if n, _ := ct.st.FindMatches(); n != 2 {
			t.Fatalf("matches after undo = %d (scope=%v), want 2", n, f.scope)
		}

		f.replace = "baz"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "baz bar baz\nfoo" {
			t.Fatalf("after second replaceAll: %q, want %q", got, "baz bar baz\nfoo")
		}
	})

	t.Run("chained find and replace in same selection keeps leading replacement", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo bar foo]\nfoo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = "bar"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()

		ct.st.SetFindQuery(FindQuery{Text: "bar", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 3 {
			t.Fatalf("chained search for \"bar\" found %d matches (scope=%v), want 3", n, f.scope)
		}
		f.replace = "baz"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "baz baz baz\nfoo" {
			t.Fatalf("after chained replaceAll: %q, want %q", got, "baz baz baz\nfoo")
		}
	})

	t.Run("replacing entire single-match selection does not collapse scope", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo] foo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = "foobar"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "foobar foo" {
			t.Fatalf("after replaceAll: %q", got)
		}

		ct.st.SetFindQuery(FindQuery{Text: "foobar", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 1 {
			t.Fatalf("matches for replacement in single-match scope = %d (scope=%v), want 1", n, f.scope)
		}

		ct.run(Undo)
		ct.tt.Frame()
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 1 {
			t.Fatalf("matches after undo in single-match scope = %d (scope=%v), want 1", n, f.scope)
		}
	})

	t.Run("replaceOne then undo keeps leading match in selection", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo bar foo]\nfoo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = "quux"
		ct.tt.Frame()

		// Select first match and replace it.
		f.step(&ct.st.ed, 1)
		f.replaceOne(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "quux bar foo\nfoo" {
			t.Fatalf("after replaceOne: %q", got)
		}

		ct.run(Undo)
		ct.tt.Frame()
		if n, _ := ct.st.FindMatches(); n != 2 {
			t.Fatalf("matches after undo of replaceOne = %d (scope=%v), want 2", n, f.scope)
		}
	})

	t.Run("adjacent multi-selections stay separate across replace all", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo][foo] foo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = "quux"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "quuxquux foo" {
			t.Fatalf("after replaceAll: %q", got)
		}

		ct.st.SetFindQuery(FindQuery{Text: "quux", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 2 {
			t.Fatalf("matches across adjacent scopes = %d (scope=%v), want 2", n, f.scope)
		}
		f.replace = "z"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got := ct.st.Buffer.String(); got != "zz foo" {
			t.Fatalf("after chained replaceAll on adjacent scopes: %q, want %q", got, "zz foo")
		}
	})

	t.Run("insertion right before selection stays outside scope", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo bar]")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		if n, _ := ct.st.FindMatches(); n != 1 {
			t.Fatalf("initial matches = %d, want 1", n)
		}

		ct.st.Buffer.Edit(Edit{Start: 0, End: 0, Text: "foo "})
		ct.tt.Frame()
		if n, _ := ct.st.FindMatches(); n != 1 {
			t.Fatalf("insertion before scope pulled outside text in: matches=%d scope=%v", n, f.scope)
		}
	})

	t.Run("deleting entire selection collapses scope", func(t *testing.T) {
		ct := newEditorTest(t, "", "[foo] foo")
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = ""
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if len(f.scope) != 1 || !f.scope[0].empty() {
			t.Fatalf("scope after deleting entire selection = %v, want empty", f.scope)
		}
		if n, _ := ct.st.FindMatches(); n != 0 {
			t.Fatalf("matches after deleting entire selection = %d, want 0", n)
		}
	})

	t.Run("reversed selection preserves leading replacement and undo", func(t *testing.T) {
		ct := newEditorTest(t, "", "foo bar foo\nfoo")
		ct.st.Select(11, 0) // anchor=11, head=0 (reversed)
		ct.tt.Frame()
		f := &ct.st.ed.find
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "foo", CaseSensitive: true})
		f.replace = "quux"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()

		ct.run(Undo)
		ct.tt.Frame()
		if n, _ := ct.st.FindMatches(); n != 2 {
			t.Fatalf("matches after undo with reversed selection = %d (scope=%v), want 2", n, f.scope)
		}
	})
}

func TestFindRejectedCandidateDoesNotSkipValidMatch(t *testing.T) {
	t.Run("find in selection with boundary-crossing prefix", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			text  string
			start int
			end   int
			query FindQuery
			want  []diffRange
		}{
			{
				name:  "ascii folded",
				text:  "aaa",
				start: 1, end: 3,
				query: FindQuery{Text: "aa"},
				want:  []diffRange{{1, 3}},
			},
			{
				name:  "ascii case sensitive",
				text:  "aaa",
				start: 1, end: 3,
				query: FindQuery{Text: "aa", CaseSensitive: true},
				want:  []diffRange{{1, 3}},
			},
			{
				name:  "ascii surrounded",
				text:  "aaaa",
				start: 1, end: 3,
				query: FindQuery{Text: "aa"},
				want:  []diffRange{{1, 3}},
			},
			{
				name:  "unicode folded",
				text:  "äää",
				start: 2, end: 6,
				query: FindQuery{Text: "ää"},
				want:  []diffRange{{2, 6}},
			},
			{
				name:  "unicode folded mixed case",
				text:  "ÄäÄ",
				start: 2, end: 6,
				query: FindQuery{Text: "ää"},
				want:  []diffRange{{2, 6}},
			},
			{
				name:  "regex fixed",
				text:  "aaa",
				start: 1, end: 3,
				query: FindQuery{Text: "aa", Regexp: true},
				want:  []diffRange{{1, 3}},
			},
			{
				name:  "regex greedy right boundary",
				text:  "aaa",
				start: 0, end: 2,
				query: FindQuery{Text: "a+", Regexp: true},
				want:  []diffRange{{0, 2}},
			},
			{
				name:  "regex greedy left boundary",
				text:  "aaa",
				start: 1, end: 3,
				query: FindQuery{Text: "a+", Regexp: true},
				want:  []diffRange{{1, 3}},
			},
			{
				name:  "whole word respects text outside selection",
				text:  "xfoo foo foo",
				start: 1, end: 12,
				query: FindQuery{Text: "foo foo", WholeWord: true},
				want:  []diffRange{{5, 12}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := &State{Buffer: NewBuffer(tc.text)}
				s.Select(tc.start, tc.end)
				s.Run(FindInSelection)
				s.SetFindQuery(tc.query)
				n, cur := s.FindMatches()
				if n != len(tc.want) || cur != 0 {
					t.Fatalf("FindMatches() = (%d, %d), want (%d, 0)", n, cur, len(tc.want))
				}
				if got := s.ed.find.matches; !slices.Equal(got, tc.want) {
					t.Fatalf("matches = %v, want %v", got, tc.want)
				}
			})
		}
	})

	t.Run("whole word repeated phrase", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			text  string
			query FindQuery
			want  []diffRange
		}{
			{
				name:  "ascii folded",
				text:  "xfoo foo foo",
				query: FindQuery{Text: "foo foo", WholeWord: true},
				want:  []diffRange{{5, 12}},
			},
			{
				name:  "ascii case sensitive",
				text:  "xfoo foo foo",
				query: FindQuery{Text: "foo foo", CaseSensitive: true, WholeWord: true},
				want:  []diffRange{{5, 12}},
			},
			{
				name:  "leading non-word character",
				text:  "x   ",
				query: FindQuery{Text: "  ", WholeWord: true},
				want:  []diffRange{{2, 4}},
			},
			{
				name:  "unicode folded",
				text:  "xäö äö äö",
				query: FindQuery{Text: "äö äö", WholeWord: true},
				want:  []diffRange{{6, 15}},
			},
			{
				name:  "unicode folded mixed case",
				text:  "xÄÖ äö ÄÖ",
				query: FindQuery{Text: "äö äö", WholeWord: true},
				want:  []diffRange{{6, 15}},
			},
			{
				name:  "regex",
				text:  "xfoo foo foo",
				query: FindQuery{Text: "foo foo", WholeWord: true, Regexp: true},
				want:  []diffRange{{5, 12}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := &State{Buffer: NewBuffer(tc.text)}
				s.Find(tc.query.Text)
				s.SetFindQuery(tc.query)
				n, cur := s.FindMatches()
				if n != len(tc.want) || cur != 0 {
					t.Fatalf("FindMatches() = (%d, %d), want (%d, 0)", n, cur, len(tc.want))
				}
				if got := s.ed.find.matches; !slices.Equal(got, tc.want) {
					t.Fatalf("matches = %v, want %v", got, tc.want)
				}
			})
		}
	})

	t.Run("regex anchors respect full text context in selection", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			text  string
			start int
			end   int
			query string
			want  []diffRange
		}{
			{"caret mid-line", "xfoo", 1, 4, "^foo", nil},
			{"caret after newline", "x\nfoo", 2, 5, "^foo", []diffRange{{2, 5}}},
			{"begin text mid-text", "x\nfoo", 2, 5, `\Afoo`, nil},
			{"word boundary mid-word start", "xfoo", 1, 4, `\bfoo`, nil},
			{"non-word boundary mid-word start", "xfoo", 1, 4, `\Bfoo`, []diffRange{{1, 4}}},
			{"dollar mid-line", "foobar", 0, 3, "foo$", nil},
			{"dollar before newline", "foo\nbar", 0, 3, "foo$", []diffRange{{0, 3}}},
			{"word boundary mid-word end", "foobar", 0, 3, `foo\b`, nil},
			{"end text before newline", "foo\nbar", 0, 3, `foo\z`, nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := &State{Buffer: NewBuffer(tc.text)}
				s.Select(tc.start, tc.end)
				s.Run(FindInSelection)
				s.SetFindQuery(FindQuery{Text: tc.query, Regexp: true})
				s.FindMatches()
				if got := s.ed.find.matches; !slices.Equal(got, tc.want) {
					t.Fatalf("matches = %v, want %v", got, tc.want)
				}
			})
		}
	})

	t.Run("regex capture replace after rejected overlapping whole-word match", func(t *testing.T) {
		ct := newEditorTest(t, "", "|xfoo foo bar")
		ct.st.Find("(foo) (foo|bar)")
		ct.st.SetFindQuery(FindQuery{Text: "(foo) (foo|bar)", WholeWord: true, Regexp: true})
		f := &ct.st.ed.find
		f.replace = "$2-$1"
		f.replaceAll(&ct.st.ed)
		ct.tt.Frame()
		if got, want := ct.st.Buffer.String(), "xfoo bar-foo"; got != want {
			t.Fatalf("after replaceAll: %q, want %q", got, want)
		}
	})

	t.Run("multi-selection variable-length regex", func(t *testing.T) {
		ct := newEditorTest(t, "", "[aab][aab]")
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "aabaa|ab", Regexp: true})
		ct.st.FindMatches()
		want := []diffRange{{1, 3}, {4, 6}}
		if got := ct.st.ed.find.matches; !slices.Equal(got, want) {
			t.Fatalf("matches = %v, want %v", got, want)
		}
	})

	t.Run("whole word incremental edit and undo", func(t *testing.T) {
		ct := newEditorTest(t, "", "|xfoo foo foo")
		ct.st.Find("foo foo")
		ct.st.SetFindQuery(FindQuery{Text: "foo foo", WholeWord: true})
		ct.tt.Frame()
		if got, want := ct.st.ed.find.matches, []diffRange{{5, 12}}; !slices.Equal(got, want) {
			t.Fatalf("initial matches = %v, want %v", got, want)
		}
		ct.st.Buffer.Edit(Edit{Start: 0, End: 1, Text: ""})
		ct.tt.Frame()
		ct.st.FindMatches()
		if got, want := ct.st.ed.find.matches, []diffRange{{0, 7}}; !slices.Equal(got, want) {
			t.Fatalf("after edit matches = %v, want %v", got, want)
		}
		ct.run(Undo)
		ct.tt.Frame()
		ct.st.FindMatches()
		if got, want := ct.st.ed.find.matches, []diffRange{{5, 12}}; !slices.Equal(got, want) {
			t.Fatalf("after undo matches = %v, want %v", got, want)
		}
	})
}
