package editor

import (
	"math"

	"github.com/egoist/mygo/internal/gamut"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme colors editors and diffs. Colors left zero take
// those of DefaultTheme for the window's appearance, which follow
// its Theme.
type Theme struct {
	Background style.Color
	// Transparent leaves Background unpainted, so that what the app draws
	// behind the editor shows through: a picture, an animation, the
	// window's material. Background is then the color to expect there, which
	// the tints of a diff's lines are made for: they show as they do over
	// it, and let through what differs from it. What covers scrolled text,
	// as the pinned scope headers, stays filled with Background.
	Transparent bool
	Text        style.Color
	// LineNumber colors the numbers of the gutter, ActiveLineNumber those
	// of the lines with a caret.
	LineNumber       style.Color
	ActiveLineNumber style.Color
	// ActiveLine highlights the lines with a caret.
	ActiveLine style.Color
	// ActiveLineGutter fills the gutter of each line with a caret in View.
	// DiffView keeps its diff gutter styling. NoActiveLine controls the text
	// area separately. Zero leaves the gutter unfilled.
	ActiveLineGutter style.Color
	// GutterBorder draws a one-DIP separator inside the gutter's right edge
	// in place of the outermost indent guide. It is at least one device
	// pixel wide. Zero hides it.
	GutterBorder style.Color
	// Selection highlights selected text while the editor has the focus,
	// InactiveSelection while it does not.
	Selection         style.Color
	InactiveSelection style.Color
	Cursor            style.Color
	// StickyBorder separates the scope headers pinned to the top of the
	// view from the text.
	StickyBorder style.Color
	// MatchingBracket outlines the brackets around the caret.
	MatchingBracket style.Color
	// Brackets colors the brackets by how deep their pairs nest, starting
	// over past the fourth, in an editor with BracketColors.
	Brackets [4]style.Color
	// Match highlights the matches of the find bar, CurrentMatch the one
	// chosen; Occurrence other occurrences of the selected text.
	Match        style.Color
	CurrentMatch style.Color
	Occurrence   style.Color
	// IndentGuide draws the indent guides, ActiveIndentGuide the one
	// around the caret; WrapGuide the guides at the columns the editor
	// marks; Whitespace the dots and arrows of spaces and tabs shown.
	IndentGuide       style.Color
	ActiveIndentGuide style.Color
	WrapGuide         style.Color
	Whitespace        style.Color
	// Error, Warning, Info and Hint color diagnostics of each severity;
	// Warning boxes invisible characters too (State.NoInvisibleCharacters).
	Error, Warning, Info, Hint style.Color
	// Added, Deleted and Modified are the colors of changes, which tint
	// the lines of diffs, their gutters and the words changed in them.
	Added, Deleted, Modified style.Color
	// Tokens styles the kinds of tokens; a zero color is Text.
	Tokens [tokenKinds]TokenStyle
}

// TokenStyle is how a kind of token shows. Zero fields inherit the line's font
// and draw no decoration.
type TokenStyle struct {
	Color         style.Color
	Italic        bool
	Bold          bool
	Underline     bool
	Strikethrough bool
	// Font overrides the font family for this token (for example, monospace for
	// inline code in proportional prose). Empty keeps the line's font family.
	Font string
	// SizeScale scales the line's font size for this token (for example, 0.78
	// for superscripts and subscripts). Zero or negative keeps 1.0. Rows keep
	// the line's height, so text scaled above 1 can reach into the rows next
	// to it: a LineStyle's Font makes a whole line larger.
	SizeScale float32
	// BaselineShift raises glyphs that many DIPs above the baseline, or lowers
	// them when negative, as ui.Span.BaselineShift does. It does not change row
	// height; pair with SizeScale < 1 to stay within the line's leading.
	BaselineShift float32
}

// DefaultTheme returns the code theme for a window's theme: its
// background and text, with GitHub's colors for code.
func DefaultTheme(t *ui.Theme) *Theme {
	ct := &Theme{
		Background:  t.Background,
		Text:        t.Text,
		LineNumber:  t.TextMuted.Alpha(0.75),
		Selection:   t.Selection,
		Cursor:      t.Accent,
		WrapGuide:   t.Border.Alpha(0.6),
		IndentGuide: t.Border.Alpha(0.55),
		Whitespace:  t.TextMuted.Alpha(0.45),
	}
	ct.ActiveLineNumber = t.Text
	ct.StickyBorder = mixLab(t.Background, t.Text, 0.25)
	ct.InactiveSelection = t.Selection.Alpha(0.55)
	ct.ActiveIndentGuide = t.TextMuted.Alpha(0.6)
	tok := func(k TokenKind, hex string) { ct.Tokens[k].Color = style.Hex(hex) }
	if t.Dark {
		ct.ActiveLine = style.RGBA(255, 255, 255, 0.045)
		ct.MatchingBracket = style.RGBA(255, 255, 255, 0.35)
		ct.Brackets = [4]style.Color{style.Hex("#e5c07b"), style.Hex("#e06c9f"), style.Hex("#61afef"), style.Hex("#98c379")}
		ct.Match = style.RGBA(255, 210, 60, 0.22)
		ct.CurrentMatch = style.RGBA(255, 160, 40, 0.5)
		ct.Occurrence = style.RGBA(255, 255, 255, 0.1)
		ct.Error, ct.Warning, ct.Info, ct.Hint = style.Hex("#f85149"), style.Hex("#d29922"), style.Hex("#58a6ff"), style.Hex("#8b949e")
		ct.Added, ct.Deleted, ct.Modified = style.Hex("#5ecc71"), style.Hex("#ff6762"), style.Hex("#69b1ff")
		tok(TokenKeyword, "#ff7b72")
		tok(TokenOperator, "#ff7b72")
		tok(TokenType, "#ffa657")
		tok(TokenFunction, "#d2a8ff")
		tok(TokenMeta, "#d2a8ff")
		tok(TokenProperty, "#79c0ff")
		tok(TokenConstant, "#79c0ff")
		tok(TokenNumber, "#79c0ff")
		tok(TokenAttribute, "#79c0ff")
		tok(TokenString, "#a5d6ff")
		tok(TokenEscape, "#79c0ff")
		tok(TokenRegexp, "#7ee787")
		tok(TokenTag, "#7ee787")
		tok(TokenComment, "#8b949e")
		tok(TokenHeading, "#79c0ff")
		tok(TokenLink, "#a5d6ff")
		tok(TokenCode, "#a5d6ff")
		tok(TokenInserted, "#7ee787")
		tok(TokenDeleted, "#ffa198")
		tok(TokenInvalid, "#f85149")
	} else {
		ct.ActiveLine = style.RGBA(0, 0, 0, 0.035)
		ct.MatchingBracket = style.RGBA(0, 0, 0, 0.3)
		ct.Brackets = [4]style.Color{style.Hex("#8a6d00"), style.Hex("#c2185b"), style.Hex("#1565c0"), style.Hex("#2e7d32")}
		ct.Match = style.RGBA(255, 200, 0, 0.3)
		ct.CurrentMatch = style.RGBA(255, 140, 0, 0.45)
		ct.Occurrence = style.RGBA(0, 0, 0, 0.07)
		ct.Error, ct.Warning, ct.Info, ct.Hint = style.Hex("#d1242f"), style.Hex("#9a6700"), style.Hex("#0969da"), style.Hex("#6e7781")
		ct.Added, ct.Deleted, ct.Modified = style.Hex("#0dbe4e"), style.Hex("#ff2e3f"), style.Hex("#009fff")
		tok(TokenKeyword, "#cf222e")
		tok(TokenOperator, "#cf222e")
		tok(TokenType, "#953800")
		tok(TokenFunction, "#8250df")
		tok(TokenMeta, "#8250df")
		tok(TokenProperty, "#0550ae")
		tok(TokenConstant, "#0550ae")
		tok(TokenNumber, "#0550ae")
		tok(TokenAttribute, "#0550ae")
		tok(TokenString, "#0a3069")
		tok(TokenEscape, "#0550ae")
		tok(TokenRegexp, "#116329")
		tok(TokenTag, "#116329")
		tok(TokenComment, "#6e7781")
		tok(TokenHeading, "#0550ae")
		tok(TokenLink, "#0a3069")
		tok(TokenCode, "#0a3069")
		tok(TokenInserted, "#116329")
		tok(TokenDeleted, "#82071e")
		tok(TokenInvalid, "#d1242f")
	}
	ct.Tokens[TokenHeading].Bold = true
	ct.Tokens[TokenStrong].Bold = true
	ct.Tokens[TokenEmphasis].Italic = true
	return ct
}

// resolve fills the zero colors of ct from the default theme for t, and
// resolves the colors of the theme (style.Palette, style.LightDark) for
// t: the editor mixes and measures them, which needs their R, G and B.
// It runs again when t changes.
func (ct *Theme) resolve(t *ui.Theme) *Theme {
	def := DefaultTheme(t)
	if ct == nil {
		ct = def
	}
	out := *ct
	fill := func(c *style.Color, d style.Color) {
		if *c == (style.Color{}) {
			*c = d
		}
		*c = t.Resolve(*c)
	}
	fill(&out.Background, def.Background)
	fill(&out.Text, def.Text)
	fill(&out.LineNumber, def.LineNumber)
	fill(&out.ActiveLineNumber, def.ActiveLineNumber)
	fill(&out.ActiveLine, def.ActiveLine)
	out.ActiveLineGutter = t.Resolve(out.ActiveLineGutter)
	out.GutterBorder = t.Resolve(out.GutterBorder)
	fill(&out.StickyBorder, def.StickyBorder)
	fill(&out.Selection, def.Selection)
	fill(&out.InactiveSelection, def.InactiveSelection)
	fill(&out.Cursor, def.Cursor)
	fill(&out.MatchingBracket, def.MatchingBracket)
	for i := range out.Brackets {
		fill(&out.Brackets[i], def.Brackets[i])
	}
	fill(&out.Match, def.Match)
	fill(&out.CurrentMatch, def.CurrentMatch)
	fill(&out.Occurrence, def.Occurrence)
	fill(&out.IndentGuide, def.IndentGuide)
	fill(&out.ActiveIndentGuide, def.ActiveIndentGuide)
	fill(&out.WrapGuide, def.WrapGuide)
	fill(&out.Whitespace, def.Whitespace)
	fill(&out.Error, def.Error)
	fill(&out.Warning, def.Warning)
	fill(&out.Info, def.Info)
	fill(&out.Hint, def.Hint)
	fill(&out.Added, def.Added)
	fill(&out.Deleted, def.Deleted)
	fill(&out.Modified, def.Modified)
	for k := range out.Tokens {
		fill(&out.Tokens[k].Color, def.Tokens[k].Color)
	}
	return &out
}

// TokenColor returns the color of a kind of token: its style's, else the
// text's.
func (ct *Theme) TokenColor(k TokenKind) style.Color {
	if c := ct.Tokens[k].Color; c.A > 0 {
		return c
	}
	return ct.Text
}

// mixLab returns the color t of the way from a to b, mixed in Oklab, as
// CSS's color-mix(in oklab) and Pierre's diffs tint lines.
func mixLab(a, b style.Color, t float32) style.Color {
	lin := func(c style.Color) (float64, float64, float64) {
		return gamut.Oklab(gamut.Decode(float64(c.R)/255), gamut.Decode(float64(c.G)/255), gamut.Decode(float64(c.B)/255))
	}
	l1, a1, b1 := lin(a)
	l2, a2, b2 := lin(b)
	f := float64(t)
	r, g, bb := gamut.LinearSRGB(l1+(l2-l1)*f, a1+(a2-a1)*f, b1+(b2-b1)*f)
	enc := func(v float64) uint8 {
		v = gamut.Encode(max(0, min(v, 1)))
		return uint8(v*255 + 0.5)
	}
	// A color made with RGBA, which styles take as set.
	return style.RGBA(enc(r), enc(g), enc(bb), (float32(a.A)*(1-t)+float32(b.A)*t)/255)
}

// baseBackground returns Background, or white when it is clear, as the
// background diff tints and separators mix against.
func (ct *Theme) baseBackground() style.Color {
	if ct.Background.A == 0 {
		return style.RGB(255, 255, 255)
	}
	return ct.Background
}

// tint returns c, an opaque color to fill a part of the background with, as
// the editor paints it: when Transparent, the least opaque color that is c
// over Background.
func (ct *Theme) tint(c style.Color) style.Color {
	bg := ct.baseBackground()
	if !ct.Transparent || bg.A < 255 || c.A < 255 {
		return c
	}
	var a float32
	from, to := [3]uint8{bg.R, bg.G, bg.B}, [3]uint8{c.R, c.G, c.B}
	for i := range from {
		// The share of the way to black or white that the channel goes.
		b, d := float32(from[i]), float32(to[i])-float32(from[i])
		if d > 0 {
			a = max(a, d/(255-b))
		} else if d < 0 {
			a = max(a, -d/b)
		}
	}
	if a == 0 {
		return style.Transparent
	}
	a = min(float32(math.Ceil(float64(a*255)))/255, 1)
	at := func(i int) uint8 {
		b := float32(from[i])
		return uint8(max(0, min(b+(float32(to[i])-b)/a, 255)) + 0.5)
	}
	return style.RGBA(at(0), at(1), at(2), a)
}

// diffColors are the tints of changes over a background.
type diffColors struct {
	addedLine, deletedLine     style.Color // the background of changed lines
	addedGutter, deletedGutter style.Color // and of their gutters
	addedWord, deletedWord     style.Color // the words changed in them
	added, deleted, modified   style.Color // bars and numbers
}

func (ct *Theme) diff(dark bool) diffColors {
	line, gutter, word := float32(0.12), float32(0.09), float32(0.15)
	if dark {
		line, gutter, word = 0.2, 0.15, 0.2
	}
	bg := ct.baseBackground()
	return diffColors{
		addedLine: ct.tint(mixLab(bg, ct.Added, line)), deletedLine: ct.tint(mixLab(bg, ct.Deleted, line)),
		addedGutter: ct.tint(mixLab(bg, ct.Added, gutter)), deletedGutter: ct.tint(mixLab(bg, ct.Deleted, gutter)),
		addedWord: ct.Added.Alpha(word), deletedWord: ct.Deleted.Alpha(word),
		added: ct.Added, deleted: ct.Deleted, modified: ct.Modified,
	}
}
