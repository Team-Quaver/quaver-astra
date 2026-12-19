package syntax

import (
	"fmt"
	"strings"
	"testing"
)

func formatRustTokens(t *testing.T, lines ...string) string {
	t.Helper()
	l := LanguageNamed("rust")
	if l == nil || l.Tokenizer == nil {
		t.Fatal("missing rust tokenizer")
	}
	var b strings.Builder
	var state uint64
	for i, line := range lines {
		if i > 0 {
			b.WriteString(" / ")
		}
		toks, next := l.Tokenizer.Tokenize(line, state, nil)
		state = next
		from := 0
		for _, tk := range toks {
			if tk.End <= from || tk.End > len(line) {
				t.Fatalf("invalid token %+v after %d in %q", tk, from, line)
			}
			s := strings.TrimSpace(line[from:tk.End])
			from = tk.End
			if s == "" {
				continue
			}
			fmt.Fprintf(&b, "%d:%s", tk.Kind, s)
			b.WriteByte(' ')
		}
		if from != len(line) {
			t.Fatalf("tokens ended at %d of %q", from, line)
		}
	}
	return strings.TrimSpace(b.String())
}

func TestRustLifetimes(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{
			name:  "function_signature_lifetimes",
			lines: []string{`fn origo<'a>(x: &'a str) -> &'a str {`},
			want: fmt.Sprintf(
				"%d:fn %d:origo %d:< %d:'a %d:> %d:( %d:x %d:: %d:& %d:'a %d:str %d:) %d:-> %d:& %d:'a %d:str %d:{",
				TokenKeyword, TokenVariable, TokenOperator, TokenType, TokenOperator,
				TokenPunctuation, TokenVariable, TokenOperator, TokenOperator, TokenType, TokenType,
				TokenPunctuation, TokenOperator, TokenOperator, TokenType, TokenType, TokenPunctuation,
			),
		},
		{
			name:  "loop_label_and_char_literal",
			lines: []string{`'outer: loop { let c = 'a'; break 'outer; }`},
			want: fmt.Sprintf(
				"%d:'outer %d:: %d:loop %d:{ %d:let %d:c %d:= %d:'a' %d:; %d:break %d:'outer %d:; %d:}",
				TokenType, TokenOperator, TokenKeyword, TokenPunctuation, TokenKeyword, TokenVariable,
				TokenOperator, TokenString, TokenPunctuation, TokenKeyword, TokenType, TokenPunctuation, TokenPunctuation,
			),
		},
		{
			name:  "escaped_and_unicode_chars_with_lifetime",
			lines: []string{`fn g<'b>() -> (char, &'b str) { ('\'', "origo 'b") }`},
			want: fmt.Sprintf(
				"%d:fn %d:g %d:< %d:'b %d:> %d:() %d:-> %d:( %d:char %d:, %d:& %d:'b %d:str %d:) %d:{ %d:( %d:' %d:\\' %d:' %d:, %d:\"origo 'b\" %d:) %d:}",
				TokenKeyword, TokenVariable, TokenOperator, TokenType, TokenOperator, TokenPunctuation,
				TokenOperator, TokenPunctuation, TokenType, TokenPunctuation, TokenOperator, TokenType, TokenType, TokenPunctuation,
				TokenPunctuation, TokenPunctuation, TokenString, TokenEscape, TokenString, TokenPunctuation, TokenString, TokenPunctuation, TokenPunctuation,
			),
		},
		{
			name:  "unicode_rune_char_and_anonymous_lifetime",
			lines: []string{`let c = '🦀'; let u: &'static str = "_"; fn h(_: &'_ str) {}`},
			want: fmt.Sprintf(
				"%d:let %d:c %d:= %d:'🦀' %d:; %d:let %d:u %d:: %d:& %d:'static %d:str %d:= %d:\"_\" %d:; %d:fn %d:h %d:( %d:_ %d:: %d:& %d:'_ %d:str %d:) %d:{}",
				TokenKeyword, TokenVariable, TokenOperator, TokenString, TokenPunctuation,
				TokenKeyword, TokenVariable, TokenOperator, TokenOperator, TokenType, TokenType, TokenOperator, TokenString, TokenPunctuation,
				TokenKeyword, TokenFunction, TokenPunctuation, TokenVariable, TokenOperator, TokenOperator, TokenType, TokenType, TokenPunctuation, TokenPunctuation,
			),
		},
		{
			name:  "space_char_and_byte_char_and_where_bound",
			lines: []string{`let sp = ' '; let b = b'x'; where T: 'a + 'static`},
			want: fmt.Sprintf(
				"%d:let %d:sp %d:= %d:' ' %d:; %d:let %d:b %d:= %d:b'x' %d:; %d:where %d:T %d:: %d:'a %d:+ %d:'static",
				TokenKeyword, TokenVariable, TokenOperator, TokenString, TokenPunctuation,
				TokenKeyword, TokenVariable, TokenOperator, TokenString, TokenPunctuation,
				TokenKeyword, TokenType, TokenOperator, TokenType, TokenOperator, TokenType,
			),
		},
		{
			name:  "byte_chars_and_raw_lifetime",
			lines: []string{`let q = b'\''; fn f<'r#async>(x: &'r#async u8) {}`},
			want: fmt.Sprintf(
				"%d:let %d:q %d:= %d:b' %d:\\' %d:' %d:; %d:fn %d:f %d:< %d:'r#async %d:> %d:( %d:x %d:: %d:& %d:'r#async %d:u8 %d:) %d:{}",
				TokenKeyword, TokenVariable, TokenOperator, TokenString, TokenEscape, TokenString, TokenPunctuation,
				TokenKeyword, TokenVariable, TokenOperator, TokenType, TokenOperator, TokenPunctuation, TokenVariable, TokenOperator,
				TokenOperator, TokenType, TokenType, TokenPunctuation, TokenPunctuation,
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatRustTokens(t, tc.lines...); got != tc.want {
				t.Fatalf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}
