package rope

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBuildChunkBoundary(t *testing.T) {
	for _, tail := range []string{"é", "中", "🌍", "\x80\x80\x80\x80", "\xf0\x9f\x80!", "\xff中", "🌍🌍", "\xe0\x80\x80"} {
		for before := range utf8.UTFMax {
			s := strings.Repeat("a", ChunkBytes-before) + tail + "\r\nmore"
			cut := 0
			for cut < ChunkBytes {
				_, n := utf8.DecodeRuneInString(s[cut:])
				cut += n
			}
			root := Build(s)
			if err := Check(root); err != nil {
				t.Fatal(err)
			}
			if root.left == nil || root.left.text != s[:cut] || root.right.text != s[cut:] {
				t.Fatalf("tail %q starts %d bytes before boundary, want split at %d", tail, before, cut)
			}
		}
	}
}
