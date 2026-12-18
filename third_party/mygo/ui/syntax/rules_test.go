package syntax

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// rulesOf returns the rules a lexer of MyGo's follows.
func rulesOf(lx *lexer) LexerRules {
	r := LexerRules{
		LineComments: lx.lineComments, BlockComments: lx.blockComments, NestComments: lx.nestComments,
		Words: lx.words, FoldCase: lx.foldCase, IdentChars: lx.identChars, CapitalTypes: lx.capitalTypes,
		Calls: lx.calls, Keys: lx.keys, AssignKeys: lx.assignKeys, Decorator: lx.decorator, Directives: lx.directives,
		Regexps: lx.regexps, Variables: lx.variables, Lifetimes: lx.lifetimes, Operators: lx.operators,
	}
	for _, s := range lx.strings {
		r.Strings = append(r.Strings, StringRule{Open: s.open, Close: s.close, Prefix: s.prefix, Escape: s.escape,
			Multiline: s.multiline, InterpolationOpen: s.interpOpen, InterpolationClose: s.interpClose, Variables: s.dollar, Kind: s.kind})
	}
	return r
}

// Rules say all that MyGo's own languages do: a lexer made from those of
// each is the same lexer. A setting added to lexer and not to LexerRules
// fails here once a language uses it.
func TestNewLexerMakesBuiltInLexers(t *testing.T) {
	n := 0
	for _, l := range Languages() {
		lx, ok := l.Tokenizer.(*lexer)
		if !ok {
			continue
		}
		n++
		got, err := NewLexer(rulesOf(lx))
		if err != nil {
			t.Errorf("%s: %v", l.Name, err)
		} else if !reflect.DeepEqual(got, Tokenizer(lx)) {
			t.Errorf("%s: NewLexer made another lexer:\n got %+v\nwant %+v", l.Name, got, lx)
		}
	}
	if n < 20 {
		t.Errorf("%d languages are lexers, want most", n)
	}
}

func TestNewLexer(t *testing.T) {
	words := map[string]TokenKind{"Let": TokenKeyword, "NIL": TokenConstant}
	comments := []string{";"}
	tok, err := NewLexer(LexerRules{
		LineComments:  comments,
		BlockComments: [][2]string{{"#|", "|#"}},
		NestComments:  true,
		Strings: []StringRule{
			{Open: `"`, Close: `"`, Escape: '\\', InterpolationOpen: "#{", InterpolationClose: "}"},
			{Open: ">>", Close: "\n"},
			{Open: "::", Kind: TokenPunctuation},
		},
		Words: words, FoldCase: true, IdentChars: "-?", Calls: true, Operators: "=+",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The rules are copied: changing them changes no lexer.
	delete(words, "Let")
	comments[0] = "let"
	got := lexLines(tok, `LET x-y? = "a\n#{f(nil)}" ; c`, `#| a #| b |#`, `c |# a::b >> "to the end`, `let`)
	want := `kw(LET)var(x-y?)op(=)str("a)esc(\n#{)fn(f)punct(()const(nil)punct())esc(})str(")comment(; c) / ` +
		`comment(#| a #| b |#) / comment(c |#)var(a)punct(::)var(b)str(>> "to the end) / kw(let)`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestNewLexerRefuses(t *testing.T) {
	quotes := func(n int, s StringRule) []StringRule {
		out := make([]StringRule, n)
		for i := range out {
			out[i] = StringRule{Open: `"`, Close: `"`}
		}
		return append(out, s)
	}
	interpolated := StringRule{Open: "`", Close: "`", InterpolationOpen: "${", InterpolationClose: "}"}
	for name, c := range map[string]struct {
		rules LexerRules
		err   string
	}{
		"empty line comment":      {LexerRules{LineComments: []string{"//", ""}}, "empty line comment"},
		"unopened comment":        {LexerRules{BlockComments: [][2]string{{"", "*/"}}}, "opening and a closing"},
		"unclosed comment":        {LexerRules{BlockComments: [][2]string{{"/*", ""}}}, "opening and a closing"},
		"nesting in itself":       {LexerRules{BlockComments: [][2]string{{"###", "###"}}, NestComments: true}, "can't nest"},
		"too many comments":       {LexerRules{BlockComments: make([][2]string, 32)}, "32 block comments"},
		"unopened string":         {LexerRules{Strings: []StringRule{{Close: `"`}}}, "no Open"},
		"multiline, no close":     {LexerRules{Strings: []StringRule{{Open: `"`, Multiline: true}}}, "multiline"},
		"multiline to a newline":  {LexerRules{Strings: []StringRule{{Open: `"`, Close: "\n", Multiline: true}}}, "multiline"},
		"escape of its close":     {LexerRules{Strings: []StringRule{{Open: "'", Close: "'", Escape: '\''}}}, "never ends"},
		"escape not ASCII":        {LexerRules{Strings: []StringRule{{Open: "'", Close: "'", Escape: 0xc3}}}, "ASCII"},
		"half an interpolation":   {LexerRules{Strings: []StringRule{{Open: "'", Close: "'", InterpolationOpen: "${"}}}, "both"},
		"string of unknown kind":  {LexerRules{Strings: []StringRule{{Open: "'", Close: "'", Kind: tokenKinds}}}, "unknown kind"},
		"too many strings":        {LexerRules{Strings: quotes(224, StringRule{Open: "'", Close: "'"})}, "225 strings"},
		"late interpolations":     {LexerRules{Strings: quotes(31, interpolated)}, "past the first 31"},
		"word of unknown kind":    {LexerRules{Words: map[string]TokenKind{"if": 200}}, "unknown kind"},
		"identifiers not ASCII":   {LexerRules{IdentChars: "é"}, "ASCII"},
		"operators not ASCII":     {LexerRules{Operators: "→"}, "ASCII"},
		"decorator not ASCII":     {LexerRules{Decorator: 0xe2}, "ASCII"},
		"most strings, in limits": {LexerRules{Strings: quotes(223, StringRule{Open: "'", Close: "'"})}, ""},
		"most interpolations":     {LexerRules{Strings: quotes(30, interpolated)}, ""},
		"no rules":                {LexerRules{}, ""},
	} {
		tok, err := NewLexer(c.rules)
		switch {
		case c.err == "" && (err != nil || tok == nil):
			t.Errorf("%s: %v", name, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: error %v, want one with %q", name, err, c.err)
		case c.err != "" && tok != nil:
			t.Errorf("%s: a tokenizer with the error", name)
		}
	}
}

// A line going on in a string that starts with an interpolation or an
// escape has no empty token of the string before it.
func TestLineStartsWithInterpolation(t *testing.T) {
	js := LanguageNamed("js").Tokenizer
	if got, want := lexLines(js, "`a", "${b}", `\n`+"`"), "str(`a) / esc(${)var(b)esc(}) / esc(\\n)str(`)"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// Whatever rules NewLexer takes, as an extension's, its lexer ends, and
// its tokens cover each line, in order: lexLines panics otherwise.
func TestNewLexerOnAnyRules(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3791, 1))
	const chars = `"'/*#${}()[].=:\-ab é`
	text := func(max int) string {
		rs := []rune(chars)
		var b strings.Builder
		for range rnd.IntN(max + 1) {
			b.WriteRune(rs[rnd.IntN(len(rs))])
		}
		return b.String()
	}
	flag := func() bool { return rnd.IntN(2) == 0 }
	char := func() byte { return "\x00\\@'\"$"[rnd.IntN(6)] }
	made := 0
	for range 20000 {
		r := LexerRules{
			LineComments: []string{text(2)}, BlockComments: [][2]string{{text(2), text(2)}}, NestComments: flag(),
			Words: map[string]TokenKind{"a": TokenKeyword}, FoldCase: flag(), IdentChars: text(1), CapitalTypes: flag(),
			Calls: flag(), Keys: flag(), AssignKeys: flag(), Decorator: char(), Directives: flag(), Regexps: flag(),
			Variables: flag(), Lifetimes: flag(), Operators: text(3),
		}
		for range rnd.IntN(3) {
			s := StringRule{Open: text(2), Close: text(2), Escape: char(), Multiline: flag(), Variables: flag()}
			if flag() {
				s.InterpolationOpen, s.InterpolationClose = text(2), text(2)
			}
			if flag() {
				s.Prefix = "b"
			}
			r.Strings = append(r.Strings, s)
		}
		tok, err := NewLexer(r)
		if err != nil {
			continue
		}
		made++
		lexLines(tok, text(12), text(12), text(12), text(12))
	}
	if made < 1000 {
		t.Errorf("only %d of the rules made a lexer", made)
	}
}
