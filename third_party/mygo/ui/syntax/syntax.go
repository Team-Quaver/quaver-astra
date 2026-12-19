// Package syntax highlights code: the languages MyGo knows, found by a
// file's name or a fence's language, and their tokenizers, which split
// lines of code into tokens of kinds that a theme colors. It does not
// depend on package ui: the code blocks of package markdown and the
// code editor color what it finds.
//
//	l := syntax.LanguageNamed("go")
//	var state uint64
//	for _, line := range lines {
//		var toks []syntax.Token
//		toks, state = l.Tokenizer.Tokenize(line, state, toks)
//		// …
//	}
package syntax

import "regexp"

// TokenKind is what a token of code is, which a theme colors.
type TokenKind uint8

// Kinds of tokens.
const (
	TokenText TokenKind = iota
	TokenKeyword
	TokenType
	TokenFunction
	TokenVariable
	TokenProperty
	TokenConstant
	TokenNumber
	TokenString
	TokenEscape // escapes and interpolations in strings
	TokenRegexp
	TokenComment
	TokenOperator
	TokenPunctuation
	TokenTag       // HTML and XML elements
	TokenAttribute // their attributes
	TokenMeta      // preprocessor lines, decorators, annotations
	TokenHeading
	TokenEmphasis
	TokenStrong
	TokenLink
	TokenCode // code in prose, as Markdown's
	TokenInserted
	TokenDeleted
	TokenInvalid
	tokenKinds
)

// Token is a run of a line of code of one kind, from the end of the
// token before it, or the start of the line, to End, a byte offset in
// the line.
type Token struct {
	End  int
	Kind TokenKind
}

// Tokenizer splits lines of code into tokens. Tokenize appends the tokens
// of line, which has no newline, to tokens, starting in state, and
// returns them with the state the line ends in, which the next line
// starts in: 0 at the start of the text, and states that compare equal
// for lines that go on alike, as being inside a comment.
type Tokenizer interface {
	Tokenize(line string, state uint64, tokens []Token) ([]Token, uint64)
}

// TokenizerFunc is a function that is a Tokenizer.
type TokenizerFunc func(line string, state uint64, tokens []Token) ([]Token, uint64)

// Tokenize calls f.
func (f TokenizerFunc) Tokenize(line string, state uint64, tokens []Token) ([]Token, uint64) {
	return f(line, state, tokens)
}

// BracketPair is an opening and a closing text, as ( and ), that the
// editor matches, closes as the opening is typed, and wraps a selection
// in.
type BracketPair struct {
	Open, Close string
	// NotIn lists kinds of tokens in which typing Open does not close it,
	// as a quote typed in a string.
	NotIn []TokenKind
}

// Language is what an editor knows of the language of its text: how to
// highlight it, comment it, match its brackets and indent it.
type Language struct {
	Name string
	// Extensions and Filenames find the language of a file, as ".go" or
	// "Makefile" (LanguageFor).
	Extensions []string
	Filenames  []string
	// Interpreters are the programs a script's #! line runs it with, as
	// "python" or "bash", without a version: LanguageForText finds the
	// language of a file its name does not tell by them.
	Interpreters []string
	// LineComment starts a comment to the end of the line, as "//";
	// BlockComment encloses one, as {"/*", "*/"}. Toggling comments uses
	// the first, else the second.
	LineComment  string
	BlockComment [2]string
	// Brackets are matched, highlighted at the caret, and indent the
	// lines between them; AutoClose are closed as they are typed, and
	// wrap the selection.
	Brackets  []BracketPair
	AutoClose []BracketPair
	// IncreaseIndent matches a line after which the next is indented one
	// more level, as one ending in { or :; DecreaseIndent a line that is
	// one level less than the one before, as one starting with end, which
	// typing outdents. Without them, the Brackets decide; and a closing
	// bracket typed first on its line takes its opener's indentation.
	IncreaseIndent *regexp.Regexp
	DecreaseIndent *regexp.Regexp
	// Imports matches a line that imports, as one starting with import:
	// a run of them folds as one, the lines in brackets of each with
	// them, and State.FoldImports folds the first.
	Imports *regexp.Regexp
	// IndentScopes says indentation, not Brackets, makes the scopes, as
	// in Python and YAML: editors pin the less indented lines above as
	// the headers of where they are.
	IndentScopes bool
	// WordChars are characters other than letters, digits and _ that
	// words hold, as - in CSS.
	WordChars string
	// TabSize and HardTabs are the indentation the language's files
	// usually have, which editors take unless set: Go's tabs.
	TabSize  int
	HardTabs bool
	// Tokenizer highlights the text a line at a time, as TextMate
	// grammars do: the default highlighter of editors.
	Tokenizer Tokenizer
}

// TokenKinds is how many kinds of tokens there are: a theme's colors of
// them are an array of this size, indexed by kind.
const TokenKinds = int(tokenKinds)

// kindAt returns the kind of the token holding byte i of a line.
func kindAt(toks []Token, i int) TokenKind {
	for _, t := range toks {
		if i < t.End {
			return t.Kind
		}
	}
	return TokenText
}
