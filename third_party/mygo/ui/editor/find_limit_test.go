package editor

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFindRejectedCandidatesDoNotCountTowardLimit(t *testing.T) {
	t.Run("regex whole word after maxMatches rejected candidates", func(t *testing.T) {
		text := strings.Repeat("ax ", maxMatches) + "x"
		st := &State{Buffer: NewBuffer(text)}
		st.Find("x")
		for _, regex := range []bool{true, false} {
			st.SetFindQuery(FindQuery{Text: "x", WholeWord: true, Regexp: regex})
			got, cur := st.FindMatches()
			if got != 1 || cur != 0 {
				t.Fatalf("regex=%v: FindMatches() = (%d, %d), want (1, 0)", regex, got, cur)
			}
			want := []diffRange{{len(text) - 1, len(text)}}
			if !slices.Equal(st.ed.find.matches, want) {
				t.Fatalf("regex=%v: matches = %v, want %v", regex, st.ed.find.matches, want)
			}
		}
	})

	t.Run("regex capture group replace after maxMatches rejected candidates", func(t *testing.T) {
		prefix := strings.Repeat("ax ", maxMatches)
		ct := newEditorTest(t, "", prefix+"x")
		ct.st.Find("(x)")
		ct.st.SetFindQuery(FindQuery{Text: "(x)", WholeWord: true, Regexp: true})
		if n, _ := ct.st.FindMatches(); n != 1 {
			t.Fatalf("matches = %d, want 1", n)
		}
		ct.st.ed.find.replace = "[$1]"
		ct.st.ed.find.replaceAll(&ct.st.ed)
		if got, want := ct.st.Buffer.String(), prefix+"[x]"; got != want {
			t.Fatalf("after replaceAll: tail = %q, want %q", got[len(prefix):], "[x]")
		}
	})

	t.Run("regex with left-context assertions after maxMatches rejected candidates", func(t *testing.T) {
		cases := []struct {
			name  string
			text  string
			query string
			whole bool
		}{
			{"word boundary", strings.Repeat("ax ", maxMatches) + "x", `x\b`, true},
			{"line start anchor", strings.Repeat("xa\n", maxMatches) + "x", `^x`, true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				st := &State{Buffer: NewBuffer(tc.text)}
				st.Find(tc.query)
				st.SetFindQuery(FindQuery{Text: tc.query, WholeWord: tc.whole, Regexp: true})
				got, cur := st.FindMatches()
				if got != 1 || cur != 0 {
					t.Fatalf("FindMatches() = (%d, %d), want (1, 0)", got, cur)
				}
				want := []diffRange{{len(tc.text) - 1, len(tc.text)}}
				if !slices.Equal(st.ed.find.matches, want) {
					t.Fatalf("matches = %v, want %v", st.ed.find.matches, want)
				}
			})
		}
	})

	t.Run("regex empty matches before real match", func(t *testing.T) {
		text := strings.Repeat("a", maxMatches) + "x"
		st := &State{Buffer: NewBuffer(text)}
		st.Find("x?")
		st.SetFindQuery(FindQuery{Text: "x?", Regexp: true})
		got, cur := st.FindMatches()
		if got != 1 || cur != 0 {
			t.Fatalf("FindMatches() = (%d, %d), want (1, 0)", got, cur)
		}
		want := []diffRange{{len(text) - 1, len(text)}}
		if !slices.Equal(st.ed.find.matches, want) {
			t.Fatalf("matches = %v, want %v", st.ed.find.matches, want)
		}
	})

	t.Run("regex in selection after maxMatches earlier matches", func(t *testing.T) {
		prefix := strings.Repeat("x ", maxMatches)
		ct := newEditorTest(t, "", prefix+"x")
		ct.st.Select(len(prefix), len(prefix)+1)
		ct.tt.Frame()
		ct.run(FindInSelection)
		ct.st.SetFindQuery(FindQuery{Text: "x", Regexp: true})
		got, cur := ct.st.FindMatches()
		if got != 1 || cur != 0 {
			t.Fatalf("FindMatches() = (%d, %d), want (1, 0)", got, cur)
		}
		want := []diffRange{{len(prefix), len(prefix) + 1}}
		if !slices.Equal(ct.st.ed.find.matches, want) {
			t.Fatalf("matches = %v, want %v", ct.st.ed.find.matches, want)
		}
	})

	t.Run("non-ASCII case-insensitive literal whole word after maxMatches rejected candidates", func(t *testing.T) {
		text := strings.Repeat("aé ", maxMatches) + "é"
		st := &State{Buffer: NewBuffer(text)}
		st.Find("é")
		st.SetFindQuery(FindQuery{Text: "é", WholeWord: true})
		got, cur := st.FindMatches()
		if got != 1 || cur != 0 {
			t.Fatalf("FindMatches() = (%d, %d), want (1, 0)", got, cur)
		}
		want := []diffRange{{len(text) - len("é"), len(text)}}
		if !slices.Equal(st.ed.find.matches, want) {
			t.Fatalf("matches = %v, want %v", st.ed.find.matches, want)
		}
	})

	t.Run("accepted matches still cap at maxMatches", func(t *testing.T) {
		text := strings.Repeat("ax ", maxMatches) + strings.Repeat("x ", maxMatches+10)
		st := &State{Buffer: NewBuffer(text)}
		st.Find("x")
		st.SetFindQuery(FindQuery{Text: "x", WholeWord: true, Regexp: true})
		got, _ := st.FindMatches()
		if got != maxMatches {
			t.Fatalf("matches = %d, want %d", got, maxMatches)
		}
	})
}

func TestScanRegexMatchesMatchesFindAll(t *testing.T) {
	texts := []string{
		"",
		"x",
		"ax x ax x",
		"aababa\ncd\nax\nx\n",
		"中x中ax中x",
		"éÉ aÉ é\nÉ",
	}
	patterns := []string{
		`x`,
		`(a)|(x)`,
		`x?`,
		`a*`,
		`a*|b`,
		`b|a*`,
		`|a`,
		`a|`,
		`a??`,
		`$`,
		`$|\n`,
		`\n|$`,
		`^x`,
		`(?-m)^x`,
		`\Ax`,
		`x\z`,
		`\bx`,
		`x\b`,
		`\bx\b`,
		`\Bx`,
		`(?s)a.b`,
		`中?`,
		`(?i)é+`,
	}
	for _, rawPat := range patterns {
		pat := "(?m)" + rawPat
		re := regexp.MustCompile(pat)
		needsLeft := regexNeedsLeftContext(pat)
		for _, text := range texts {
			var want [][]int
			for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
				if m[1] != m[0] {
					want = append(want, m)
				}
			}
			for _, batch := range []int{1, 2, 3, 5, 16} {
				var got [][]int
				ok := scanRegexMatches(re, text, needsLeft, batch, func(m []int) bool {
					got = append(got, slices.Clone(m))
					return true
				})
				if !ok {
					t.Fatalf("pat=%q text=%q batch=%d: scan returned false", rawPat, text, batch)
				}
				if len(got) != len(want) {
					t.Fatalf("pat=%q text=%q batch=%d: got %v, want %v", rawPat, text, batch, got, want)
				}
				for i := range want {
					if !slices.Equal(got[i], want[i]) {
						t.Fatalf("pat=%q text=%q batch=%d match %d: got %v, want %v", rawPat, text, batch, i, got[i], want[i])
					}
				}
				// Verify early stop when yield returns false.
				if len(want) >= 2 {
					var partial [][]int
					ok := scanRegexMatches(re, text, needsLeft, batch, func(m []int) bool {
						partial = append(partial, slices.Clone(m))
						return len(partial) < 2
					})
					if ok {
						t.Fatalf("pat=%q text=%q batch=%d: early stop returned true", rawPat, text, batch)
					}
					if len(partial) != 2 || !slices.Equal(partial[0], want[0]) || !slices.Equal(partial[1], want[1]) {
						t.Fatalf("pat=%q text=%q batch=%d: early stop got %v, want %v", rawPat, text, batch, partial, want[:2])
					}
				}
			}
		}
	}
}
