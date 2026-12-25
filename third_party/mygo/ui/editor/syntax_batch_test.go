package editor

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func syntaxBenchmarkFixture(b *testing.B, file, mode string, count int) (Snapshot, Snapshot, []Change, []change, *tokenHighlighter) {
	b.Helper()
	var raw string
	if file == "synthetic" {
		raw = strings.Repeat("func a() { /* x */ }\n", 100000)
	} else {
		data, err := os.ReadFile("../../" + file)
		if err != nil {
			b.Fatal(err)
		}
		raw = string(data)
	}
	buf := NewBuffer(raw)
	old := buf.Snapshot()
	tok := LanguageForText(file, raw)
	if tok == nil || tok.Tokenizer == nil {
		tok = LanguageNamed("go")
	}
	h := newTokenHighlighter(tok.Tokenizer, old)
	if !h.Highlight(old.LineCount()-1, time.Hour) {
		b.Fatal("highlight")
	}
	var es []Edit
	first := 1
	if mode == "tail" {
		first = max(1, old.LineCount()-count*2-1)
	}
	if mode == "partial" {
		h.states = h.states[:max(1, len(h.states)/8)]
		h.frontier = len(h.states)
		h.confirmed = len(h.states)
	}
	step := max(2, (old.LineCount()-first-1)/count)
	for i := first; i+1 < old.LineCount() && len(es) < count; i += step {
		at := old.LineStart(i)
		switch mode {
		case "insert", "tail", "partial":
			es = append(es, Edit{Start: at, End: at, Text: "\n"})
		case "equal":
			es = append(es, Edit{Start: old.LineEnd(i), End: old.LineStart(i + 1), Text: "\nX"})
		case "sparse":
			text := " "
			if len(es)%300 == 0 {
				text = "\n"
			}
			es = append(es, Edit{Start: at, End: at, Text: text})
		case "mixed":
			if len(es)%2 == 0 {
				es = append(es, Edit{Start: at, End: at, Text: "\n"})
			} else {
				es = append(es, Edit{Start: old.LineEnd(i), End: old.LineStart(i + 1), Text: ""})
			}
		default:
			es = append(es, Edit{Start: at, End: at, Text: " "})
		}
	}
	buf.Edit(es...)
	next := buf.Snapshot()
	cs, _, ok := buf.changesSince(old.version)
	if !ok || len(cs) != 1 {
		b.Fatal("changes")
	}
	return old, next, publicChanges(cs[0]), cs[0], h
}
func BenchmarkSyntaxLoggedBatch(b *testing.B) {
	for _, file := range []string{"internal/gpu/d3d11/shaders.go", "docs/architecture.md", "synthetic"} {
		for _, mode := range []string{"insert", "mixed", "same", "equal", "tail", "partial", "sparse"} {
			for _, k := range []int{1, 64, 1000, 10000} {
				b.Run(fmt.Sprintf("%s/%s/%d", file, mode, k), func(b *testing.B) {
					old, next, cs, logged, h := syntaxBenchmarkFixture(b, file, mode, k)
					for _, variant := range []string{"stock", "logged"} {
						b.Run(variant, func(b *testing.B) {
							b.ReportAllocs()
							buf := make([]uint64, len(h.states), len(h.states)+2*len(cs))
							b.ResetTimer()
							for range b.N {
								b.StopTimer()
								copy(buf, h.states)
								x := *h
								x.states = buf[:len(h.states)]
								b.StartTimer()
								if variant == "stock" {
									x.Edit(old, next, cs)
								} else {
									x.editLogged(next, logged)
								}
							}
						})
					}
				})
			}
		}
	}
}
func TestSyntaxLoggedBatch(t *testing.T) {
	r := rand.New(rand.NewPCG(52, 31))
	for round := range 3000 {
		buf := NewBuffer(strings.Repeat("abc def\n", 1200+r.IntN(1200)))
		old := buf.Snapshot()
		n := 1025 + r.IntN(old.LineCount()-1024)
		states := make([]uint64, n)
		for i := range states {
			states[i] = r.Uint64()
		}
		h := tokenHighlighter{text: old, states: states, frontier: r.IntN(n + 1), confirmed: r.IntN(n + 1), dirty: r.IntN(old.LineCount()) - 1}
		var es []Edit
		for at := 0; at < old.Len() && len(es) < 100+r.IntN(200); {
			at += r.IntN(17)
			if at >= old.Len() {
				break
			}
			end := min(old.Len(), at+r.IntN(14))
			es = append(es, Edit{Start: at, End: end, Text: []string{"", " ", "\n", "\n\n", "x\ny"}[r.IntN(5)]})
			at = max(at+1, end)
		}
		buf.Edit(es...)
		next := buf.Snapshot()
		cs, _, ok := buf.changesSince(old.version)
		if !ok || len(cs) != 1 {
			continue
		}
		c := publicChanges(cs[0])
		a, d := h, h
		a.states = slices.Clone(states)
		d.states = slices.Clone(states)
		if round%2 == 0 {
			d.states = slices.Grow(d.states, 300)
		}
		a.Edit(old, next, c)
		d.editLogged(next, cs[0])
		if !slices.Equal(a.states, d.states) || a.frontier != d.frontier || a.confirmed != d.confirmed || a.dirty != d.dirty {
			t.Fatalf("logged round %d", round)
		}

	}
}

func TestSyntaxLoggedPartialBoundary(t *testing.T) {
	var raw strings.Builder
	for i := range 11 {
		fmt.Fprintf(&raw, "x%d\n", i)
	}
	b := NewBuffer(raw.String())
	old := b.Snapshot()
	b.Edit(Edit{Start: 1, End: 4, Text: "P\nQ"}, Edit{Start: 10, End: 24, Text: "A\nB\n"}, Edit{Start: 25, End: 25, Text: "\n"})
	new := b.Snapshot()
	cs, _, ok := b.changesSince(old.version)
	if !ok || len(cs) != 1 {
		t.Fatal("changes")
	}
	for _, restart := range []bool{false, true} {
		if restart {
			new.restarts = []int{3}
		}
		tok := TokenizerFunc(func(line string, state uint64, dst []Token) ([]Token, uint64) {
			return append(dst, Token{End: len(line), Kind: TokenKind(state % 4)}), state + uint64(len(line)+1)
		})
		a := tokenHighlighter{t: tok, text: old, states: []uint64{0, 11, 22, 33, 44, 55}, frontier: 4, confirmed: 6, dirty: 4}
		h := a
		h.states = slices.Clone(a.states)
		a.Edit(old, new, publicChanges(cs[0]))
		h.editLogged(new, cs[0])
		want := []uint64{0, 0, 22, 33, 0, 0}
		if restart {
			want[3] = 0
		}
		if !slices.Equal(a.states, want) || !slices.Equal(h.states, want) || h.frontier != 1 || h.confirmed != 4 || h.dirty != 6 {
			t.Fatalf("partial states stock=%v batch=%v meta=%d/%d/%d", a.states, h.states, h.frontier, h.confirmed, h.dirty)
		}
		for _, step := range []int{0, 1, 3, new.LineCount() - 1} {
			if step > 0 {
				a.Highlight(step, time.Hour)
				h.Highlight(step, time.Hour)
			}
			for i := 0; i < new.LineCount(); i++ {
				x, xf := a.Tokens(i, new.Line(i), nil)
				y, yf := h.Tokens(i, new.Line(i), nil)
				if xf != yf || !slices.Equal(x, y) {
					t.Fatalf("tokens line %d step %d", i, step)
				}
			}
		}
	}
}

// Buffer entries must have the same line coordinates the public edit used
// to recompute, including undo/redo, remote edits, EOF and reset.
func TestSyntaxLoggedCoordinates(t *testing.T) {
	r := rand.New(rand.NewPCG(193, 28))
	b := NewBuffer(strings.Repeat("a\nβ /* x */\n", 100))
	for i := range 4000 {
		old := b.Snapshot()
		switch i % 9 {
		case 0:
			b.Reset(strings.Repeat("xx\n🌱\n", r.IntN(100)) + "end")
		case 1:
			b.Undo()
		case 2:
			b.Redo()
		default:
			var es []Edit
			for at := 0; at < old.Len() && len(es) < r.IntN(100)+1; {
				at += r.IntN(8)
				if at > old.Len() {
					break
				}
				z := min(old.Len(), at+r.IntN(8))
				es = append(es, Edit{Start: at, End: z, Text: []string{"", "\n", "a\nβ", "abc", "\n\n"}[r.IntN(5)]})
				at = max(at+1, z)
			}
			if i%9 == 3 {
				b.EditRemote(es...)
			} else {
				b.Edit(es...)
			}
		}
		entries, _, ok := b.entriesSince(old.version)
		if !ok {
			t.Fatal("entries")
		}
		for _, e := range entries {
			new := Snapshot{t: e.text, version: e.version, ends: e.ends, restarts: e.restarts}
			for _, c := range e.changes {
				if c.oldLine != old.LineOf(c.oldStart) || c.oldEndLine != old.LineOf(c.oldEnd) || c.newLine != new.LineOf(c.newStart) || c.newEndLine != new.LineOf(c.newEnd) {
					t.Fatalf("round %d: %+v actual %d,%d,%d,%d", i, c, old.LineOf(c.oldStart), old.LineOf(c.oldEnd), new.LineOf(c.newStart), new.LineOf(c.newEnd))
				}
			}
			old = new
		}
	}
}
