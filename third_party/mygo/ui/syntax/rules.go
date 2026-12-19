package syntax

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// LexerRules are the rules of a language for NewLexer: what its comments,
// strings, words and operators look like. Most of MyGo's languages are
// rules like these.
type LexerRules struct {
	// LineComments start comments to the end of the line, as "//", and
	// BlockComments enclose others, over lines, as {"/*", "*/"}: up to 31
	// kinds. NestComments lets a block comment hold others of its kind, as
	// Rust's.
	LineComments  []string
	BlockComments [][2]string
	NestComments  bool
	// Strings are the kinds of string literals, up to 224: where several
	// match, the first does, so """ goes before ".
	Strings []StringRule
	// Words are the kinds of words, as "if", a TokenKeyword: of whole
	// identifiers, not after a dot. FoldCase finds them whatever their
	// case, as SQL's.
	Words    map[string]TokenKind
	FoldCase bool
	// IdentChars are the ASCII characters other than letters, digits and _
	// in identifiers, as $ in JavaScript. A - or . goes on an identifier,
	// but starts none.
	IdentChars string
	// CapitalTypes makes capitalized identifiers types, and Calls those
	// before ( functions.
	CapitalTypes bool
	Calls        bool
	// Keys makes identifiers before : properties, and AssignKeys those
	// before =, with the first of a path before it, as a.b.c = 1.
	Keys       bool
	AssignKeys bool
	// Decorator starts annotations, as '@' in Java and Python; 0 for none.
	Decorator byte
	// Directives makes # and a word at the start of a line a preprocessor
	// directive, as C's #include.
	Directives bool
	// Regexps lexes /…/ where an expression may start, as JavaScript's.
	Regexps bool
	// Variables makes $name and ${name} variables, as in shells and PHP.
	Variables bool
	// Lifetimes makes 'name without a closing quote a type, as Rust's
	// lifetimes and labels, and leaves 'c' to Strings.
	Lifetimes bool
	// Operators are the ASCII characters operators are made of, as
	// "+-*/=<>". Brackets, commas, semicolons and dots are punctuation
	// without being listed.
	Operators string
}

// StringRule is a kind of string literal of LexerRules.
type StringRule struct {
	// Open and Close enclose the string. A Close of "\n" ends it at the
	// end of the line, as Zig's \\ strings; without a Close, Open alone is
	// the token.
	Open, Close string
	// Prefix is the identifier that must come right before Open, as f in
	// Python's f"…", which is of the string's color.
	Prefix string
	// Escape is the ASCII character that starts escape sequences, as '\\';
	// 0 for raw strings.
	Escape byte
	// Multiline strings go on past the end of a line.
	Multiline bool
	// InterpolationOpen and InterpolationClose enclose code inside the
	// string, as "${" and "}" in JavaScript. Only the first 31 of
	// LexerRules.Strings can have them.
	InterpolationOpen, InterpolationClose string
	// Variables makes $name and ${name} variables inside the string, as
	// shells do.
	Variables bool
	// Kind is the kind of the string's tokens: TokenString unless set.
	Kind TokenKind
}

// NewLexer returns a Tokenizer of a language from its rules, for
// languages MyGo doesn't know, as those an app's users add:
//
//	lua, err := syntax.NewLexer(syntax.LexerRules{
//		LineComments:  []string{"--"},
//		BlockComments: [][2]string{{"--[[", "]]"}},
//		Strings: []syntax.StringRule{
//			{Open: "[[", Close: "]]", Multiline: true},
//			{Open: `"`, Close: `"`, Escape: '\\'},
//		},
//		Words:     map[string]syntax.TokenKind{"local": syntax.TokenKeyword, "nil": syntax.TokenConstant},
//		Calls:     true,
//		Operators: "+-*/%^#=<>~:",
//	})
//
// It copies the rules, and returns an error for rules it can't follow,
// as a comment opened by nothing, so that rules read from a file need no
// other check. It doesn't link MyGo's languages into the app. A language
// rules can't describe, as a markup language, implements Tokenizer.
func NewLexer(r LexerRules) (Tokenizer, error) {
	if err := r.check(); err != nil {
		return nil, fmt.Errorf("syntax: %w", err)
	}
	lx := &lexer{
		lineComments:  slices.Clone(r.LineComments),
		blockComments: slices.Clone(r.BlockComments),
		nestComments:  r.NestComments,
		words:         maps.Clone(r.Words),
		foldCase:      r.FoldCase,
		identChars:    r.IdentChars,
		capitalTypes:  r.CapitalTypes,
		calls:         r.Calls,
		keys:          r.Keys,
		assignKeys:    r.AssignKeys,
		decorator:     r.Decorator,
		directives:    r.Directives,
		regexps:       r.Regexps,
		variables:     r.Variables,
		lifetimes:     r.Lifetimes,
		operators:     r.Operators,
	}
	if r.FoldCase {
		// The lexer looks words up in lower case. In order, so that of two
		// words differing in case the same one always wins.
		lx.words = make(map[string]TokenKind, len(r.Words))
		for _, w := range slices.Sorted(maps.Keys(r.Words)) {
			lx.words[strings.ToLower(w)] = r.Words[w]
		}
	}
	for _, s := range r.Strings {
		kind := s.Kind
		if kind == TokenText {
			kind = TokenString
		}
		lx.strings = append(lx.strings, lexString{
			open: s.Open, close: s.Close, prefix: s.Prefix, escape: s.Escape, multiline: s.Multiline,
			interpOpen: s.InterpolationOpen, interpClose: s.InterpolationClose, dollar: s.Variables, kind: kind,
		})
	}
	lx.compile()
	return lx, nil
}

// What fits in the lexer's state: see lexer.
const (
	maxBlockComments       = lexModeString - lexModeComment
	maxStrings             = 1<<8 - lexModeString
	maxInterpolatedStrings = 1<<5 - 1
)

// check returns what of r the lexer can't follow.
func (r *LexerRules) check() error {
	if slices.Contains(r.LineComments, "") {
		return errors.New("an empty line comment")
	}
	if n := len(r.BlockComments); n > maxBlockComments {
		return fmt.Errorf("%d block comments, more than %d", n, maxBlockComments)
	}
	for _, c := range r.BlockComments {
		if c[0] == "" || c[1] == "" {
			return fmt.Errorf("block comment %q needs an opening and a closing text", c)
		}
		if r.NestComments && strings.HasPrefix(c[1], c[0]) {
			return fmt.Errorf("block comment %q can't nest: its closing text opens another", c)
		}
	}
	if n := len(r.Strings); n > maxStrings {
		return fmt.Errorf("%d strings, more than %d", n, maxStrings)
	}
	for i, s := range r.Strings {
		switch {
		case s.Open == "":
			return fmt.Errorf("string %d has no Open", i)
		case s.Multiline && (s.Close == "" || strings.Contains(s.Close, "\n")):
			return fmt.Errorf("string %q is multiline, with no Close in a line", s.Open)
		case s.Escape >= utf8.RuneSelf:
			return fmt.Errorf("string %q has an Escape that isn't ASCII", s.Open)
		case s.Escape != 0 && s.Close != "" && s.Close[0] == s.Escape:
			return fmt.Errorf("string %q never ends: its Close starts with its Escape", s.Open)
		case (s.InterpolationOpen == "") != (s.InterpolationClose == ""):
			return fmt.Errorf("string %q needs both InterpolationOpen and InterpolationClose", s.Open)
		case s.InterpolationOpen != "" && i >= maxInterpolatedStrings:
			return fmt.Errorf("string %q has interpolations, past the first %d strings", s.Open, maxInterpolatedStrings)
		case s.Kind >= tokenKinds:
			return fmt.Errorf("string %q is of unknown kind %d", s.Open, s.Kind)
		}
	}
	for w, k := range r.Words {
		if k >= tokenKinds {
			return fmt.Errorf("word %q is of unknown kind %d", w, k)
		}
	}
	if !ascii(r.IdentChars) {
		return fmt.Errorf("IdentChars %q aren't ASCII", r.IdentChars)
	}
	if !ascii(r.Operators) {
		return fmt.Errorf("Operators %q aren't ASCII", r.Operators)
	}
	if r.Decorator >= utf8.RuneSelf {
		return errors.New("a Decorator that isn't ASCII")
	}
	return nil
}

func ascii(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
