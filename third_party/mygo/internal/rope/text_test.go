package rope

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// TestLineRange: LineRange finds what LineStart and LineEnd do, and
// LineStartRunes the rune Prefix counts, for lines within a chunk,
// crossing chunks, empty, last, and out of range.
func TestLineRange(t *testing.T) {
	rnd := rand.New(rand.NewPCG(7, 9))
	for round := range 40 {
		var b strings.Builder
		for b.Len() < 3*ChunkBytes+rnd.IntN(4*ChunkBytes) {
			switch rnd.IntN(6) {
			case 0:
				b.WriteByte('\n')
			case 1:
				b.WriteString(strings.Repeat("long line ", 200+rnd.IntN(400)))
			case 2:
				b.WriteString("é漢\n")
			default:
				b.WriteString(fmt.Sprintf("line %d\n", rnd.IntN(1000)))
			}
		}
		if round%2 == 0 {
			b.WriteString("no newline at the end")
		}
		tx := New(b.String())
		for i := -1; i <= tx.LineCount(); i++ {
			s, e := tx.LineRange(i)
			if ws, we := tx.LineStart(i), tx.LineEnd(i); s != ws || e != we {
				t.Fatalf("round %d: line %d of %d is %d to %d, want %d to %d", round, i, tx.LineCount(), s, e, ws, we)
			}
			if got, want := LineStartRunes(tx.n, i), Prefix(tx.n, tx.LineStart(i)).Runes; got != want {
				t.Fatalf("round %d: line %d starts at rune %d, want %d", round, i, got, want)
			}
		}
	}
}
