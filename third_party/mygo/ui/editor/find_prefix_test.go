package editor

import (
	"slices"
	"strings"
	"testing"
)

func TestFindExtendingQueryMatchesFreshSearch(t *testing.T) {
	for _, tc := range []struct{ text, before, after string }{
		{"中文 Connection reset, CONNECTION refused, connection reset.", "connect", "Connection reset"},
		{"aaab", "aa", "aab"},
		{"ababa", "ab", "aba"},
		{"aabb", "ax", "axx"},
		{strings.Repeat(" aX", maxMatches) + " abc", "a", "abc"},
	} {
		text := tc.text + strings.Repeat("z", 1024)
		st := &State{Buffer: NewBuffer(text)}
		st.Find(tc.before)
		st.SetFindQuery(FindQuery{Text: tc.after})
		st.FindMatches()
		fresh := &State{Buffer: NewBuffer(text)}
		fresh.Find(tc.after)
		if got, want := st.ed.find.matches, fresh.ed.find.matches; !slices.Equal(got, want) {
			t.Fatalf("extension from %q to %q: got %v, want %v", tc.before, tc.after, got, want)
		}
	}
}

func BenchmarkEditorFindGrowingQuery(b *testing.B) {
	const target = "Connection reset by peer"
	for _, tc := range []struct {
		name, text string
		matches    int
	}{
		{"rare", strings.Repeat(findLogLine, 170000) + target, 1},
		{"frequent", strings.Repeat(findLogLine+target+"\n", 10000), 10000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			st := &State{Buffer: NewBuffer(tc.text)}
			st.Find("connect")
			queries := []string{"Connect", "Connecti", "Connectio", "Connection", "Connection r", "Connection re", "Connection res", "Connection rese", "Connection reset"}
			for b.Loop() {
				for _, query := range queries {
					st.SetFindQuery(FindQuery{Text: query})
					if count, _ := st.FindMatches(); count != tc.matches {
						b.Fatalf("got %d matches, want %d", count, tc.matches)
					}
				}
			}
			b.ReportMetric(float64(len(queries)), "queries/op")
		})
	}
}

func TestFindDensePrefixFallsBack(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("a ", 50000))}
	st.Find("a")
	st.SetFindQuery(FindQuery{Text: "ab"})
	if st.ed.find.narrowASCIIQuery() {
		t.Fatal("dense matches should use a full scan")
	}
	if count, _ := st.FindMatches(); count != 0 {
		t.Fatalf("got %d matches, want 0", count)
	}
}

func TestFindUnicodeFoldSymmetry(t *testing.T) {
	for _, tc := range []struct {
		text  string
		query string
		want  []diffRange
	}{
		{"K \u212a", "K", []diffRange{{0, 1}, {2, 5}}},
		{"K \u212a", "\u212a", []diffRange{{0, 1}, {2, 5}}},
		{"K \u212a", "k", []diffRange{{0, 1}, {2, 5}}},
		{"s \u017f", "s", []diffRange{{0, 1}, {2, 4}}},
		{"s \u017f", "S", []diffRange{{0, 1}, {2, 4}}},
		{"s \u017f", "\u017f", []diffRange{{0, 1}, {2, 4}}},
		{"aK a\u212a", "ak", []diffRange{{0, 2}, {3, 7}}},
		{"aK a\u212a", "a\u212a", []diffRange{{0, 2}, {3, 7}}},
		{"as a\u017f", "as", []diffRange{{0, 2}, {3, 6}}},
		{"as a\u017f", "a\u017f", []diffRange{{0, 2}, {3, 6}}},
	} {
		st := &State{Buffer: NewBuffer(tc.text)}
		st.Find(tc.query)
		if got, _ := st.FindMatches(); got != len(tc.want) || !slices.Equal(st.ed.find.matches, tc.want) {
			t.Errorf("literal %q in %q: got %v, want %v", tc.query, tc.text, st.ed.find.matches, tc.want)
		}
		st.SetFindQuery(FindQuery{Text: tc.query, Regexp: true})
		if got, _ := st.FindMatches(); got != len(tc.want) || !slices.Equal(st.ed.find.matches, tc.want) {
			t.Errorf("regexp %q in %q: got %v, want %v", tc.query, tc.text, st.ed.find.matches, tc.want)
		}
	}

	// Case-sensitive mode matches exact runes only.
	st := &State{Buffer: NewBuffer("K \u212a s \u017f")}
	st.Find("K")
	st.SetFindQuery(FindQuery{Text: "K", CaseSensitive: true})
	if got, _ := st.FindMatches(); got != 1 || !slices.Equal(st.ed.find.matches, []diffRange{{0, 1}}) {
		t.Errorf("case-sensitive K: got %v, want [{0 1}]", st.ed.find.matches)
	}
	st.SetFindQuery(FindQuery{Text: "\u212a", CaseSensitive: true})
	if got, _ := st.FindMatches(); got != 1 || !slices.Equal(st.ed.find.matches, []diffRange{{2, 5}}) {
		t.Errorf("case-sensitive U+212A: got %v, want [{2 5}]", st.ed.find.matches)
	}

	// Whole-word matching stays symmetric across ASCII and non-ASCII fold pairs.
	ww := &State{Buffer: NewBuffer("K \u212a a\u212a \u212aa")}
	ww.Find("k")
	for _, q := range []string{"k", "K", "\u212a"} {
		ww.SetFindQuery(FindQuery{Text: q, WholeWord: true})
		if got, _ := ww.FindMatches(); got != 2 || !slices.Equal(ww.ed.find.matches, []diffRange{{0, 1}, {2, 5}}) {
			t.Errorf("whole-word %q: got %v, want [{0 1} {2 5}]", q, ww.ed.find.matches)
		}
	}

	// Extending a cached ASCII prefix into k/s falls back when the buffer has
	// U+212A or U+017F, but keeps narrowASCIIQuery when the buffer does not.
	pad := strings.Repeat("z", 1024)
	for _, tc := range []struct {
		text, before, after string
		want                []diffRange
	}{
		{"a\u212a " + pad, "a", "ak", []diffRange{{0, 4}}},
		{"a\u017f " + pad, "a", "as", []diffRange{{0, 3}}},
	} {
		ext := &State{Buffer: NewBuffer(tc.text)}
		ext.Find(tc.before)
		ext.SetFindQuery(FindQuery{Text: tc.after})
		if got, _ := ext.FindMatches(); got != len(tc.want) || !slices.Equal(ext.ed.find.matches, tc.want) {
			t.Errorf("extend %q -> %q in %q: got %v, want %v", tc.before, tc.after, tc.text[:8], ext.ed.find.matches, tc.want)
		}
	}
	fast := &State{Buffer: NewBuffer("中文 Connection reset " + pad)}
	fast.Find("connect")
	fast.SetFindQuery(FindQuery{Text: "Connection reset"})
	if !fast.ed.find.narrowASCIIQuery() {
		t.Errorf("expected narrowASCIIQuery fast path when buffer has no U+212A/U+017F")
	}

	// Incremental line rescan (searchLines) detects U+212A/U+017F inserted after
	// an initial ASCII-only search.
	for _, tc := range []struct {
		query, insert string
		want          diffRange
	}{
		{"k", "\u212a", diffRange{4, 7}},
		{"s", "\u017f", diffRange{4, 6}},
	} {
		inc := &State{Buffer: NewBuffer("foo bar\nbaz")}
		inc.Find(tc.query)
		if got, _ := inc.FindMatches(); got != 0 {
			t.Fatalf("before edit %q: got %d, want 0", tc.query, got)
		}
		inc.Buffer.Edit(Edit{Start: 4, End: 4, Text: tc.insert})
		if got, _ := inc.FindMatches(); got != 1 || !slices.Equal(inc.ed.find.matches, []diffRange{tc.want}) {
			t.Errorf("after inserting %q for query %q: got %v, want [%v]", tc.insert, tc.query, inc.ed.find.matches, tc.want)
		}
		// Verify the incremental path (dirty line rescan) directly too.
		ct := newEditorTest(t, "", "foo bar\nbaz")
		ct.st.Find(tc.query)
		ct.tt.Frame()
		ct.st.Buffer.Edit(Edit{Start: 4, End: 4, Text: tc.insert})
		ct.tt.Frame()
		if got, _ := ct.st.FindMatches(); got != 1 || !slices.Equal(ct.st.ed.find.matches, []diffRange{tc.want}) {
			t.Errorf("incremental after inserting %q for query %q: got %v, want [%v]", tc.insert, tc.query, ct.st.ed.find.matches, tc.want)
		}
	}
}

func TestFindPrefixDifferential(t *testing.T) {
	// Enumerate texts and queries with case changes, overlaps and newlines.
	const alphabet = "aB\n"
	padding := strings.Repeat("z", 1024)
	for code := range 729 {
		n := code
		var data [6]byte
		for i := range data {
			data[i] = alphabet[n%len(alphabet)]
			n /= len(alphabet)
		}
		for start := range len(data) {
			for end := start + 2; end <= len(data); end++ {
				old, query := string(data[start:end-1]), string(data[start:end])
				cached := &State{Buffer: NewBuffer(string(data[:]) + padding)}
				cached.Find(old)
				cached.SetFindQuery(FindQuery{Text: query})
				cached.FindMatches()
				full := &State{Buffer: cached.Buffer}
				full.Find(query)
				if !slices.Equal(cached.ed.find.matches, full.ed.find.matches) {
					t.Fatalf("text %q, %q to %q: got %v, want %v", data, old, query, cached.ed.find.matches, full.ed.find.matches)
				}
			}
		}
	}
}

func BenchmarkFindDensePrefix(b *testing.B) {
	st := &State{Buffer: NewBuffer(strings.Repeat("a ", 50000))}
	st.Find("a")
	for b.Loop() {
		b.StopTimer()
		st.SetFindQuery(FindQuery{Text: "a"})
		if n, _ := st.FindMatches(); n != 50000 {
			b.Fatal(n)
		}
		st.SetFindQuery(FindQuery{Text: "ab"})
		b.StartTimer()
		if n, _ := st.FindMatches(); n != 0 {
			b.Fatal(n)
		}
	}
}
