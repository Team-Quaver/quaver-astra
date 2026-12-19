package editor

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

var tokenNames = [...]string{"text", "kw", "type", "fn", "var", "prop", "const", "num", "str", "esc", "re", "comment", "op", "punct",
	"tag", "attr", "meta", "heading", "em", "strong", "link", "code", "ins", "del", "invalid"}

// lexLines tokenizes lines and writes each token as kind(text), leaving
// out spaces and plain variables.
func lexLines(t Tokenizer, lines ...string) string {
	var b strings.Builder
	var state uint64
	for i, line := range lines {
		if i > 0 {
			b.WriteString(" / ")
		}
		var toks []Token
		toks, state = t.Tokenize(line, state, nil)
		from := 0
		for _, tk := range toks {
			if tk.End <= from || tk.End > len(line) {
				panic(fmt.Sprintf("token %+v after %d in %q", tk, from, line))
			}
			s := line[from:tk.End]
			from = tk.End
			if strings.TrimSpace(s) == "" || tk.Kind == TokenText && len(strings.Fields(s)) == 0 {
				continue
			}
			fmt.Fprintf(&b, "%s(%s)", tokenNames[tk.Kind], strings.TrimSpace(s))
		}
		if from != len(line) {
			panic(fmt.Sprintf("tokens end at %d of %q", from, line))
		}
	}
	return b.String()
}

// A minified JSON file's one line, of many keys, lexes in time linear in
// its length.
func TestJSONLongLine(t *testing.T) {
	line := "{" + strings.Repeat(`"key":[1.5,"v"],`, 100_000) + `"end":0}`
	start := time.Now()
	toks, _ := LanguageNamed("json").Tokenizer.Tokenize(line, 0, nil)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("a line of %d keys took %v to lex", 100_000, d)
	}
	if n := len(toks); n < 700_000 {
		t.Errorf("%d tokens, want each key's, number's and string's", n)
	}
}

// countingTokenizer is t, counting the lines and bytes it tokenizes and
// the longest line.
type countingTokenizer struct {
	t                  Tokenizer
	lines, bytes, most int
}

func (c *countingTokenizer) Tokenize(line string, state uint64, dst []Token) ([]Token, uint64) {
	c.lines++
	c.bytes += len(line)
	c.most = max(c.most, len(line))
	return c.t.Tokenize(line, state, dst)
}

// Highlight reads the clock after long lines, not only every 64 lines: a
// pass of a minified file's lines, short enough to color, stops near its
// budget rather than megabytes later. A negative budget is spent at the
// first look at the clock.
func TestHighlightLooksAtTheClockAfterLongLines(t *testing.T) {
	line := strings.Repeat("abc(def, 12); ", 640) // 8,960 bytes
	text := strings.Repeat(line+"\n", 200)
	c := &countingTokenizer{t: LanguageNamed("js").Tokenizer}
	h := NewTokenHighlighter(c, NewBuffer(text).Snapshot())
	if h.Highlight(199, -1) {
		t.Fatal("a pass with no budget highlighted every line")
	}
	if want := highlightCheckBytes/len(line) + 1; c.lines > want {
		t.Errorf("a pass with no budget tokenized %d lines of %d bytes, want at most %d", c.lines, len(line), want)
	}
	// Each pass still tokenizes a line, so the passes finish, and they
	// color as one pass does.
	for passes := 1; !h.Highlight(199, -1); passes++ {
		if passes > 200 {
			t.Fatal("passes with no budget never finish")
		}
	}
	one := NewTokenHighlighter(LanguageNamed("js").Tokenizer, NewBuffer(text).Snapshot())
	if !one.Highlight(199, time.Hour) {
		t.Fatal("one pass didn't finish")
	}
	for _, i := range []int{0, 1, 63, 64, 199} {
		want, _ := one.Tokens(i, line, nil)
		got, ok := h.Tokens(i, line, nil)
		if !ok || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("line %d: %v (final %v), want %v", i, got, ok, want)
		}
	}
}

// A line too long to color isn't tokenized to highlight the lines after
// it either: they start as it did, here in a comment.
func TestHighlightSkipsLinesTooLongToColor(t *testing.T) {
	long := strings.Repeat("x", maxTokenize+1)
	lines := []string{"/* a comment", long, "still */ x"}
	c := &countingTokenizer{t: LanguageNamed("js").Tokenizer}
	h := NewTokenHighlighter(c, NewBuffer(strings.Join(lines, "\n")).Snapshot())
	if !h.Highlight(2, time.Hour) {
		t.Fatal("not highlighted")
	}
	if c.most > maxTokenize {
		t.Errorf("tokenized a line of %d bytes, longer than %d", c.most, maxTokenize)
	}
	if got := lexLines(TokenizerFunc(func(line string, state uint64, dst []Token) ([]Token, uint64) {
		dst, _ = h.Tokens(2, line, dst)
		return dst, 0
	}), lines[2]); !strings.HasPrefix(got, "comment(still */)") {
		t.Errorf("the line after: %s, want it to start in the comment", got)
	}
}

// After any edits, the states the syntax keeps are those of tokenizing
// the text from the top.
func TestSyntaxIncremental(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	pieces := []string{"x", "\n", "/*", "*/", "`", "\"", " ", "func", "{", "}", "// c\n", "${", "a\nb"}
	b := NewBuffer(strings.Repeat("func f() {\n\tx := `a\nb` /* c */\n}\n", 20))
	b.SetLanguage(LanguageNamed("go"))
	for round := range 300 {
		if round%3 == 0 {
			b.SetLanguage(LanguageNamed([]string{"go", "javascript", "markdown"}[round/3%3]))
		}
		text, _ := b.snapshot()
		for range r.IntN(3) + 1 {
			at := r.IntN(text.Len() + 1)
			end := min(text.Len(), at+r.IntN(4))
			b.Edit(Edit{Start: at, End: end, Text: pieces[r.IntN(len(pieces))]})
			text, _ = b.snapshot()
		}
		s := b.highlighter().(*tokenHighlighter)
		// Sometimes only part of the text.
		upTo := text.LineCount() - 1
		if r.IntN(2) == 0 {
			upTo = r.IntN(text.LineCount())
		}
		if !s.Highlight(upTo, time.Hour) {
			t.Fatal("advance stopped")
		}
		var state uint64
		tok := b.Language().Tokenizer
		for i := 0; i <= upTo; i++ {
			got, ok := s.stateOf(i)
			if !ok || got != state {
				t.Fatalf("round %d: line %d starts in %x (%v), want %x", round, i, got, ok, state)
			}
			_, state = tok.Tokenize(text.Line(i), state, nil)
		}
	}
}

func BenchmarkTokenizeHTML(b *testing.B) {
	benchmarkTokenize(b, "html", "<div class=\"card\" id='x' data-a=\"{b}\">\n\t<a href=\"/p?q=1&amp;r\">Hi &lt;there&gt;</a> <!-- note -->\n"+
		"\t<script>if (a > 1) { run(`x${y}`) }</script>\n\t<style>.a { color: red; }</style>\n</div>\n")
}

func BenchmarkTokenizeSvelte(b *testing.B) {
	benchmarkTokenize(b, "svelte", "<div class=\"card {cls}\" on:click={() => open(id)}>\n\t{#each items as item (item.id)}\n"+
		"\t\t<a href=\"/p/{item.id}\">{item.name} &amp; {count + 1}</a>\n\t{/each}\n</div>\n")
}

func benchmarkTokenize(b *testing.B, lang, chunk string) {
	src := strings.Repeat(chunk, 200)
	lines := strings.Split(src, "\n")
	tok := LanguageNamed(lang).Tokenizer
	var toks []Token
	b.SetBytes(int64(len(src)))
	for range b.N {
		var state uint64
		for _, l := range lines {
			toks, state = tok.Tokenize(l, state, toks[:0])
		}
	}
}

func BenchmarkTokenizeGo(b *testing.B) {
	src := strings.Repeat("func (s *server) handle(w http.ResponseWriter, r *http.Request) error {\n\tif err := s.check(r.Context(), \"x\\n\", 0x1f); err != nil { // why\n\t\treturn fmt.Errorf(`bad: %w`, err)\n\t}\n\treturn nil\n}\n", 200)
	lines := strings.Split(src, "\n")
	tok := LanguageNamed("go").Tokenizer
	var toks []Token
	b.SetBytes(int64(len(src)))
	for range b.N {
		var state uint64
		for _, l := range lines {
			toks, state = tok.Tokenize(l, state, toks[:0])
		}
	}
}
