package editor

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestAlignBySimilarity(t *testing.T) {
	for _, tt := range []struct {
		name string
		a, b []string
		want int
	}{
		{"empty", nil, []string{"ab"}, 0},
		{"equal length", []string{"ab", "cd"}, []string{"zz", "ab"}, 0},
		{"exactly half a line", []string{"ab"}, []string{"ax", "ab"}, 0},
		{"first equally good offset", []string{"ab"}, []string{"zz", "ab", "ab"}, 1},
		{"single line with whitespace", []string{"a\u00a0b"}, []string{"zz", "\tab"}, 1},
		{"multiple lines with whitespace", []string{"a\u00a0b", "c\u3000d"}, []string{"zz", "\tab", "c d"}, 1},
		{"whitespace-only lines", []string{"\t\u00a0", "ab"}, []string{"zz", "", "a b"}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a, b := slices.Clone(tt.a), slices.Clone(tt.b)
			if got := alignBySimilarity(tt.a, tt.b); got != tt.want {
				t.Errorf("alignBySimilarity(a, b) = %d, want %d", got, tt.want)
			}
			if got := alignBySimilarity(tt.b, tt.a); got != tt.want {
				t.Errorf("alignBySimilarity(b, a) = %d, want %d", got, tt.want)
			}
			if !slices.Equal(tt.a, a) || !slices.Equal(tt.b, b) {
				t.Error("alignBySimilarity changed the input lines")
			}
		})
	}
}

func TestAlignBySimilarityLimit(t *testing.T) {
	short, long := []string{"match"}, make([]string, 4096)
	long[len(long)-1] = short[0]
	if got := alignBySimilarity(short, long); got != len(long)-1 {
		t.Fatalf("4096 comparisons: offset = %d, want %d", got, len(long)-1)
	}
	long = append(long, "")
	if got := alignBySimilarity(short, long); got != 0 {
		t.Fatalf("4097 comparisons: offset = %d, want 0", got)
	}
}

func alignmentBenchmarkLines(n, m int, plain bool) ([]string, []string) {
	short, long := make([]string, n), make([]string, m)
	for i := range long {
		long[i] = fmt.Sprintf("// extra note %d", i)
	}
	off := (m - n + 1) / 2
	for i := range short {
		line := fmt.Sprintf("items[%d] = makeItem(%d)", i, i)
		if plain {
			short[i], long[i+off] = strings.ReplaceAll(line, " ", ""), strings.ReplaceAll(line, " ", "")
		} else {
			short[i], long[i+off] = "    "+line, "\t"+strings.ReplaceAll(line, " ", "\u00a0")
		}
	}
	return short, long
}

func BenchmarkAlignBySimilarity(b *testing.B) {
	for _, c := range []struct {
		name  string
		n, m  int
		plain bool
	}{
		{"small", 1, 2, false},
		{"small_plain", 2, 3, true},
		{"medium", 8, 14, false},
		{"large", 32, 159, false},
		{"wide", 1, 4096, false},
	} {
		b.Run(c.name, func(b *testing.B) {
			short, long := alignmentBenchmarkLines(c.n, c.m, c.plain)
			b.ReportAllocs()
			for b.Loop() {
				alignBySimilarity(short, long)
			}
		})
	}
}

func BenchmarkDiffHunkInlineCold(b *testing.B) {
	short, long := alignmentBenchmarkLines(32, 159, false)
	var d diffModel
	d.set(NewBuffer(strings.Join(short, "\n")), NewBuffer(strings.Join(long, "\n")), false, false)
	d.update()
	if len(d.hunks) != 1 {
		b.Fatalf("benchmark needs one changed hunk, got %v", d.hunks)
	}
	b.ReportAllocs()
	for b.Loop() {
		d.words = nil
		d.wordsOf(0, DiffInlineWord)
	}
}
