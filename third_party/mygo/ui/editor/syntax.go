package editor

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui/syntax"
)

// The languages and their tokenizers are package ui/syntax's, which the
// code blocks of package markdown color with too.

// TokenKind is what a token of code is, which the editor's theme colors.
type TokenKind = syntax.TokenKind

// Kinds of tokens.
const (
	TokenText        = syntax.TokenText
	TokenKeyword     = syntax.TokenKeyword
	TokenType        = syntax.TokenType
	TokenFunction    = syntax.TokenFunction
	TokenVariable    = syntax.TokenVariable
	TokenProperty    = syntax.TokenProperty
	TokenConstant    = syntax.TokenConstant
	TokenNumber      = syntax.TokenNumber
	TokenString      = syntax.TokenString
	TokenEscape      = syntax.TokenEscape
	TokenRegexp      = syntax.TokenRegexp
	TokenComment     = syntax.TokenComment
	TokenOperator    = syntax.TokenOperator
	TokenPunctuation = syntax.TokenPunctuation
	TokenTag         = syntax.TokenTag
	TokenAttribute   = syntax.TokenAttribute
	TokenMeta        = syntax.TokenMeta
	TokenHeading     = syntax.TokenHeading
	TokenEmphasis    = syntax.TokenEmphasis
	TokenStrong      = syntax.TokenStrong
	TokenLink        = syntax.TokenLink
	TokenCode        = syntax.TokenCode
	TokenInserted    = syntax.TokenInserted
	TokenDeleted     = syntax.TokenDeleted
	TokenInvalid     = syntax.TokenInvalid
)

// tokenKinds is how many kinds of tokens there are.
const tokenKinds = syntax.TokenKinds

type (
	// Token is a run of a line of one kind (syntax.Token).
	Token = syntax.Token
	// Tokenizer splits lines of code into tokens (syntax.Tokenizer).
	Tokenizer = syntax.Tokenizer
	// TokenizerFunc is a function that is a Tokenizer.
	TokenizerFunc = syntax.TokenizerFunc
	// BracketPair is a pair of brackets of a language (syntax.BracketPair).
	BracketPair = syntax.BracketPair
	// Language is what an editor knows of the language of its text
	// (syntax.Language). A Tokenizer that is a HighlighterFunc highlights
	// with a Highlighter of its own, as a parser's.
	Language = syntax.Language
	// LexerRules are the rules of a language for NewLexer
	// (syntax.LexerRules).
	LexerRules = syntax.LexerRules
	// StringRule is a kind of string literal of LexerRules
	// (syntax.StringRule).
	StringRule = syntax.StringRule
)

// NewLexer returns a Tokenizer of a language from its rules, or an error
// for rules it can't follow (syntax.NewLexer).
func NewLexer(r LexerRules) (Tokenizer, error) { return syntax.NewLexer(r) }

// LanguageFor returns the language of a file by its name, or nil
// (syntax.LanguageFor).
func LanguageFor(filename string) *Language { return syntax.LanguageFor(filename) }

// LanguageForText returns the language of a file by its name, else by
// its first line (syntax.LanguageForText).
func LanguageForText(filename, text string) *Language {
	return syntax.LanguageForText(filename, text)
}

// LanguageNamed returns the language of a name, as a Markdown fence's,
// or nil (syntax.LanguageNamed).
func LanguageNamed(name string) *Language { return syntax.LanguageNamed(name) }

// Languages returns the languages MyGo knows (syntax.Languages).
func Languages() []*Language { return syntax.Languages() }

// HighlighterFunc makes the highlighter of a buffer of a language, for
// highlighting of its own, as a parser's, as tree-sitter's: text is the
// buffer's text, and invalidate draws the windows showing it again, from
// any goroutine, for work done in the background. Set as a Language's
// Tokenizer, the editor highlights with what it makes; what tokenizes a
// line alone, as Markdown's code blocks, sees plain text.
//
//	lang := &editor.Language{Name: "Go", Tokenizer: editor.HighlighterFunc(newParser)}
//
// A patch's texts (DiffState.SetPatch) are its hunks' lines one after
// another: the default highlighter starts each hunk in state 0, as the
// start of a text, and a Highlighter finds the lines where they start in
// its snapshots' Restarts.
type HighlighterFunc func(text Snapshot, invalidate func()) Highlighter

// Tokenize leaves the line plain.
func (HighlighterFunc) Tokenize(line string, state uint64, tokens []Token) ([]Token, uint64) {
	if len(line) > 0 {
		tokens = append(tokens, Token{End: len(line), Kind: TokenText})
	}
	return tokens, 0
}

// Highlighter highlights a buffer's text and follows its edits, as Zed's
// syntax map does: editors give it the edits of the text, have it work
// toward the lines they show, and paint the tokens it gives. Its methods
// run on the main thread; what it does in the background, on snapshots,
// it tells of with the invalidate function it was made with.
//
// A highlighter can also know the structure of the text, as a parser's
// does: it may implement SyntaxSelector, Folder, BracketMatcher and
// Indenter, which editors then use rather than tokens and indentation.
type Highlighter interface {
	// Edit follows an edit of the text: old and new are the text before
	// and after it, and changes what it replaced, in order.
	Edit(old, new Snapshot, changes []Change)
	// Highlight works toward the tokens of the lines up to last, for at
	// most budget, and reports whether they are ready. Editors call it
	// before painting lines, and in later frames while it reports false.
	Highlight(last int, budget time.Duration) bool
	// Tokens appends the tokens of line i, whose text is text, to dst,
	// and reports whether they are final: false while they are a guess
	// made before Highlight's work on them is done, which editors show
	// until it is.
	Tokens(i int, text string, dst []Token) ([]Token, bool)
}

// Range is a range of a text's bytes, Start to End.
type Range struct{ Start, End int }

// SyntaxSelector is a Highlighter knowing the nodes of a syntax tree:
// Select Larger (SelectLarger) selects the smallest node holding more
// than the bytes start to end, rather than the word, string or brackets
// around them.
type SyntaxSelector interface {
	Enclosing(start, end int) (Range, bool)
}

// Folder is a Highlighter knowing what folds: FoldEnd returns the last
// line folding line hides, and whether line starts a fold, rather than
// what indentation and brackets say.
type Folder interface {
	FoldEnd(line int) (end int, ok bool)
}

// BracketMatcher is a Highlighter matching brackets, as do and end:
// EnclosingBrackets returns the innermost pair around bytes start to
// end, which editors highlight around the caret and move between. As in
// Zed, a pair is around them when its brackets are, or touch them: the
// opening bracket starts at or before start, and the closing one ends
// at or after end, so that a caret just after a closing bracket is in
// its pair.
type BracketMatcher interface {
	EnclosingBrackets(start, end int) (open, close Range, ok bool)
}

// Indenter is a Highlighter knowing indentation: IndentAfter returns how
// many levels more than the line holding offset (fewer, negative) a line
// that Return opens there is indented.
type Indenter interface {
	IndentAfter(offset int) (levels int, ok bool)
}

// tokenHighlighter highlights with a Tokenizer, a line at a time: it
// keeps the state each line starts in, valid for the lines before
// frontier; past it they are what they were before the edits since,
// which a line starting as it did then, past dirty, confirms.
type tokenHighlighter struct {
	t      Tokenizer
	text   Snapshot // its restarts start in state 0
	states []uint64 // the state line i starts in
	// frontier is how many lines from the top start in states known
	// right. confirmed is how many would be, were the edits since the
	// last pass to leave the states after them as they were: a pass that
	// tokenizes past the edits into a line starting as it did confirms
	// the lines up to it, and no further, as those after it were never
	// tokenized since an earlier edit.
	frontier  int
	confirmed int
	dirty     int // the last line an edit changed, -1 for none
	scratch   []Token
}

// NewTokenHighlighter returns the highlighter of text that a Language
// uses by default: t tokenizes each line from the state the line before
// ends in, and an edit tokenizes the lines after it again until one
// starts in the state it started in before, as TextMate grammars and
// Monaco do, a frame's budget at a time. The text's Restarts start in
// the tokenizer's first state.
func NewTokenHighlighter(t Tokenizer, text Snapshot) Highlighter {
	return newTokenHighlighter(t, text)
}

func newTokenHighlighter(t Tokenizer, text Snapshot) *tokenHighlighter {
	return &tokenHighlighter{t: t, text: text, states: []uint64{0}, frontier: 1, confirmed: 1, dirty: -1}
}

func (h *tokenHighlighter) Edit(old, new Snapshot, changes []Change) {
	h.text = new
	for _, c := range changes {
		oldLine, oldEndLine := old.LineOf(c.OldStart), old.LineOf(c.OldEnd)
		newLine, newEndLine := new.LineOf(c.NewStart), new.LineOf(c.NewEnd)
		removed, added := oldEndLine-oldLine, newEndLine-newLine
		// The states of the lines after the change move with them.
		if from := newLine + 1; from < len(h.states) {
			h.states = slices.Delete(h.states, from, min(len(h.states), from+removed))
			h.states = slices.Insert(h.states, min(from, len(h.states)), make([]uint64, added)...)
		}
		// Line newLine starts as it did; those after it may not, and those
		// after a change within the lines confirmed move with them.
		h.frontier = min(h.frontier, newLine+1)
		if oldEndLine < h.confirmed {
			h.confirmed += added - removed
		} else {
			h.confirmed = min(h.confirmed, newLine+1)
		}
		if h.dirty > oldEndLine {
			h.dirty += added - removed
		}
		h.dirty = max(h.dirty, newEndLine)
	}
	// A line restarting may have moved to the line a change starts or
	// ends in, which kept the state of the line there.
	for _, r := range h.text.restarts {
		if r < len(h.states) {
			h.states[r] = 0
		}
	}
}

func (h *tokenHighlighter) Highlight(last int, budget time.Duration) bool {
	n := h.text.LineCount()
	last = min(last, n-1)
	if len(h.states) > n {
		h.states = h.states[:n]
	}
	if len(h.states) == 0 {
		h.states = append(h.states, 0)
	}
	h.frontier = max(1, min(h.frontier, len(h.states)))
	h.confirmed = min(h.confirmed, len(h.states))
	// Whatever way the pass ends, the lines it leaves known are those
	// confirmed: those past where it stopped wait for the next.
	defer func() {
		h.confirmed = h.frontier
		if h.frontier > h.dirty {
			h.dirty = -1
		}
	}()
	start := time.Now()
	count, work := 0, 0
	for h.frontier <= last {
		stopped := false
		// The next line starting in state 0, -1 for none.
		restarts := h.text.restarts
		k, _ := slices.BinarySearch(restarts, h.frontier)
		restart := -1
		if k < len(restarts) {
			restart = restarts[k]
		}
		h.text.t.EachLine(h.frontier-1, last, func(i, _ int, line string) bool {
			// The clock is read every 64 lines, and sooner after long ones:
			// 64 lines of a minified file are megabytes.
			if count++; count&63 == 0 || work >= highlightCheckBytes {
				if time.Since(start) > budget {
					stopped = true
					return false
				}
				work = 0
			}
			// A line too long to color shows plain (Tokens), so it isn't
			// tokenized here either: the line after it starts as it did, as
			// VS Code's maxTokenizationLineLength leaves it.
			end := h.states[i]
			if len(line) <= maxTokenize {
				h.scratch, end = h.t.Tokenize(line, h.states[i], h.scratch[:0])
				work += len(line)
			}
			if i+1 == restart {
				end = 0
				if k++; k < len(restarts) {
					restart = restarts[k]
				} else {
					restart = -1
				}
			}
			if i+1 < len(h.states) {
				if h.states[i+1] == end && i+1 > h.dirty && h.confirmed > i+2 {
					// The lines after start as they did, up to those
					// confirmed before the edits.
					h.frontier = h.confirmed
					return false
				}
				h.states[i+1] = end
			} else {
				h.states = append(h.states, end)
			}
			h.frontier = i + 2
			return true
		})
		if stopped {
			return false
		}
	}
	return true
}

func (h *tokenHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	state, ok := h.stateOf(i)
	if len(text) > maxTokenize {
		return dst, ok
	}
	dst, _ = h.t.Tokenize(text, state, dst)
	return dst, ok
}

// stateOf returns the state line starts in, which Highlight may not have
// confirmed yet: then the line is tokenized from the state it had before
// the edits since, which is usually right.
func (h *tokenHighlighter) stateOf(line int) (uint64, bool) {
	if line < len(h.states) {
		return h.states[line], line < h.frontier
	}
	return 0, false
}

// moveRestarts moves lines starting in state 0, in order, through an
// edit's changes from old to new: a line moves with its first byte, and
// goes when a change replaced it. They stay in order, without
// duplicates. It leaves lines as they are, which snapshots share.
func moveRestarts(lines []int, old, new Snapshot, changes []Change) []int {
	out := make([]int, 0, len(lines))
	k, delta := 0, 0
	for _, line := range lines {
		if line >= old.LineCount() {
			break
		}
		at := old.LineStart(line)
		// The changes before the line's first byte move it by the lines
		// they add and remove; one starting at it leaves it where it is.
		for ; k < len(changes) && changes[k].OldStart < at && changes[k].OldEnd <= at; k++ {
			c := changes[k]
			delta += new.LineOf(c.NewEnd) - new.LineOf(c.NewStart) - (old.LineOf(c.OldEnd) - old.LineOf(c.OldStart))
		}
		if k < len(changes) && changes[k].OldStart < at {
			continue
		}
		if n := line + delta; len(out) == 0 || out[len(out)-1] < n {
			out = append(out, n)
		}
	}
	return out
}

// maxTokenize leaves longer lines plain, as Pierre's
// tokenizeMaxLineLength does.
const maxTokenize = 10000

// highlightCheckBytes is how much text Highlight tokenizes before it reads
// the clock again, well under a millisecond of it.
const highlightCheckBytes = 16 << 10

// syntaxState is a buffer's highlighter and the text it follows.
type syntaxState struct {
	lang *Language
	h    Highlighter
	text Snapshot
}

// highlighter returns the buffer's highlighter, following the edits
// since it was last used, or nil for plain text. Main thread only.
func (b *Buffer) highlighter() Highlighter {
	b.mu.Lock()
	lang := b.language
	if lang == nil || lang.Tokenizer == nil {
		b.mu.Unlock()
		return nil
	}
	s := b.syntax
	if s == nil || s.lang != lang {
		s = &syntaxState{lang: lang}
		b.syntax = s
	}
	if s.h == nil {
		s.text = b.snapshotLocked()
	}
	b.mu.Unlock()
	if s.h == nil {
		s.h = newHighlighter(lang, s.text, b.invalidateHighlighter)
	}
	entries, version, ok := b.entriesSince(s.text.version)
	if !ok {
		// Too far behind: a highlighter of the text as it is.
		b.mu.Lock()
		s.text = b.snapshotLocked()
		b.mu.Unlock()
		s.h = newHighlighter(lang, s.text, b.invalidateHighlighter)
		return s.h
	}
	for _, e := range entries {
		next := Snapshot{t: e.text, version: e.version, ends: e.ends, restarts: e.restarts}
		s.h.Edit(s.text, next, publicChanges(e.changes))
		s.text = next
	}
	_ = version
	return s.h
}

// newHighlighter makes the highlighter of text in l: l's own, else the
// default one.
func newHighlighter(l *Language, text Snapshot, invalidate func()) Highlighter {
	if f, ok := l.Tokenizer.(HighlighterFunc); ok {
		return f(text, invalidate)
	}
	return newTokenHighlighter(l.Tokenizer, text)
}

// setRestarts makes lines, in order, start in state 0 in the default
// highlighter whatever the line before ends in, as the first lines of a
// patch's hunks do: they move with the text's edits.
func (b *Buffer) setRestarts(lines []int) {
	lines = slices.Compact(slices.Clone(lines))
	b.mu.Lock()
	defer b.mu.Unlock()
	b.restarts, b.restartsText = lines, b.text
	b.syntax = nil
}
