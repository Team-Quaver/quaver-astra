package rope

import (
	"strings"
	"testing"
)

func TestLineOfMatchesPrefix(t *testing.T) {
	for _, s := range []string{"", "\n", "a\nb\n", strings.Repeat("a🌍\n中\xff\n", 1200)} {
		text := New(s)
		for i := -1; i <= len(s)+1; i++ {
			if got, want := text.LineOf(i), Prefix(text.Root(), i).Lines; got != want {
				t.Fatalf("offset %d: got %d, want %d", i, got, want)
			}
		}
	}
}
