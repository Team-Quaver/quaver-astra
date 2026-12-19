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
