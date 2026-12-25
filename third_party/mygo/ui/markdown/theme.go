package markdown

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
)

// Theme is how Markdown looks: fonts, colors and spacing for each kind
// of block and inline. What it leaves zero takes the value of
// DefaultTheme for the window's theme, so that a theme sets only what it
// changes:
//
//	app.md.Theme = &markdown.Theme{Link: s.Hex("#7c3aed"), CodeFont: "JetBrains Mono"}
//
// Its colors are the window theme's (style.Palette) by default, and colors of
// both appearances (style.LightDark), which follow the window's light or dark
// appearance as it paints. Lengths in ems are times the FontSize.
type Theme struct {
	// FontSize is the size of body text in DIPs: the window theme's
	// FontSize when zero.
	FontSize float32
	// Font is the family of text, the window theme's when empty, and
	// CodeFont that of code, the system's monospaced font when empty.
	Font, CodeFont string
	// LineHeight is how many times its font's line height a line of text
	// is: 1.5 by default, and CodeLineHeight that of code, 1.4.
	LineHeight, CodeLineHeight float32

	// Text colors text, Muted what is secondary (list markers, quotes,
	// a code block's language, footnotes), Link links, and Strong strong
	// text, the Text color when zero by default.
	Text, Muted, Link, Strong Color
	// StrongWeight is the weight of strong text: 600.
	StrongWeight style.Weight
	// LinkWeight is the smallest weight of link text, so links stand out
	// among prose without lifting strong text down to it: 0 for no floor.
	LinkWeight style.Weight
	// LinkUnderline underlines links even when the pointer is away.
	LinkUnderline bool

	// Code colors code spans, with CodeBackground behind them; CodeSize is
	// the size of code blocks in ems: 0.875. InlineCodeSize is that of code
	// spans, relative to the text around them: 0 for CodeSize.
	Code, CodeBackground Color
	CodeSize             float32
	InlineCodeSize       float32
	// InlineCodeMargin is the room between the background of a code span
	// and the text beside it on its line, in ems: 0.125, as CSS's
	// text-autospace puts between ideographs and Latin letters, and
	// negative for none, where the background reaches over what is
	// beside it. A line starting or ending with code has none there, nor
	// has code beside a space, Latin punctuation, or the blank half of
	// full-width punctuation's cell (as after "、" or before "（"), which
	// is room of their own; only its background's reach keeps it off them.
	InlineCodeMargin float32
	// InlineCodePadding is the room inside the background at each end
	// of inline code, in ems. Zero keeps the background hugging the glyphs.
	InlineCodePadding float32

	// BlockSpacing is the space between blocks, in ems: 0.75. ItemSpacing
	// is that between the items of a tight list: 0.25.
	BlockSpacing, ItemSpacing float32
	// Headings are the styles of headings of levels 1 to 6.
	Headings [6]HeadingStyle
	// ListIndent is how far list items are from their list's edge, their
	// markers in that room, in ems: 1.6.
	ListIndent float32

	// QuoteBar colors the bar along block quotes, QuoteBarWidth DIPs
	// wide (3), and QuoteText their text.
	QuoteBar, QuoteText Color
	QuoteBarWidth       float32
	// Alerts color the bar, icon and title of GitHub's alerts, by kind:
	// Note, Tip, Important, Warning and Caution, GitHub's colors by
	// default, in light or dark as the window theme is.
	Alerts [5]Color

	// Rule colors thematic breaks and the rules of headings.
	Rule Color

	// CodeBlockBackground and CodeBlockBorder color code blocks, with
	// corners of CodeBlockRadius DIPs (the window theme's Radius plus 2)
	// and CodeBlockPadding ems of room inside (0.85). CodeColors colors
	// their code's tokens: DefaultCodeColors when nil.
	CodeBlockBackground, CodeBlockBorder Color
	CodeBlockRadius, CodeBlockPadding    float32
	CodeColors                           *CodeColors

	// TableBorder colors a table's lines, TableHeader the background of
	// its header row, and TableStripe that of every other row (none by
	// default). TableCellPadding is the room in cells, in ems: 0.6 across
	// and 0.4 down. TableMaxColumn is how wide a column grows before its
	// cells wrap, in ems: 24.
	TableBorder, TableHeader, TableStripe Color
	TableCellPadding                      [2]float32
	TableMaxColumn                        float32

	// Mark is the background of text marked with <mark>.
	Mark Color
	// Checkbox colors the check boxes of task lists that are checked.
	Checkbox Color
}

// Color is a color of ui.
type Color = style.Color

// HeadingStyle is how headings of one level look.
type HeadingStyle struct {
	// Size is their size in ems, and Weight their weight.
	Size   float32
	Weight style.Weight
	// Color colors them: Theme.Text when zero.
	Color Color
	// Top and Bottom are the room above and below them in ems, which
	// replaces Theme.BlockSpacing around them.
	Top, Bottom float32
	// Rule draws a line below them, as GitHub does below headings of
	// levels 1 and 2.
	Rule bool
}

// CodeColors colors the tokens of code blocks, by kind (syntax.TokenKind):
// a zero color is Text's.
type CodeColors struct {
	Text   Color
	Tokens [syntax.TokenKinds]TokenStyle
}

// TokenStyle is how a kind of token shows.
type TokenStyle struct {
	Color        Color
	Italic, Bold bool
}

// color returns the color of a kind of token.
func (cc *CodeColors) color(k syntax.TokenKind) Color {
	if c := cc.Tokens[k].Color; c.IsSet() {
		return c
	}
	return cc.Text
}

// DefaultCodeColors returns GitHub's colors of code, light and dark.
func DefaultCodeColors() *CodeColors {
	cc := &CodeColors{Text: style.Palette.Text}
	tok := func(k syntax.TokenKind, light, dark string) {
		cc.Tokens[k].Color = style.LightDark(style.Hex(light), style.Hex(dark))
	}
	tok(syntax.TokenKeyword, "#cf222e", "#ff7b72")
	tok(syntax.TokenOperator, "#cf222e", "#ff7b72")
	tok(syntax.TokenType, "#953800", "#ffa657")
	tok(syntax.TokenFunction, "#8250df", "#d2a8ff")
	tok(syntax.TokenMeta, "#8250df", "#d2a8ff")
	tok(syntax.TokenProperty, "#0550ae", "#79c0ff")
	tok(syntax.TokenConstant, "#0550ae", "#79c0ff")
	tok(syntax.TokenNumber, "#0550ae", "#79c0ff")
	tok(syntax.TokenAttribute, "#0550ae", "#79c0ff")
	tok(syntax.TokenString, "#0a3069", "#a5d6ff")
	tok(syntax.TokenEscape, "#0550ae", "#79c0ff")
	tok(syntax.TokenRegexp, "#116329", "#7ee787")
	tok(syntax.TokenTag, "#116329", "#7ee787")
	tok(syntax.TokenComment, "#6e7781", "#8b949e")
	tok(syntax.TokenHeading, "#0550ae", "#79c0ff")
	tok(syntax.TokenLink, "#0a3069", "#a5d6ff")
	tok(syntax.TokenCode, "#0a3069", "#a5d6ff")
	tok(syntax.TokenInserted, "#116329", "#7ee787")
	tok(syntax.TokenDeleted, "#82071e", "#ffa198")
	tok(syntax.TokenInvalid, "#d1242f", "#f85149")
	cc.Tokens[syntax.TokenHeading].Bold = true
	cc.Tokens[syntax.TokenStrong].Bold = true
	cc.Tokens[syntax.TokenEmphasis].Italic = true
	return cc
}

// DefaultTheme returns the Markdown theme of a window's theme: its font
// and size, its colors, a code span tinted with its text color, code
// colored as GitHub colors it, and the spacing of the chat apps.
func DefaultTheme(t *ui.Theme) *Theme {
	p := style.Palette
	th := &Theme{
		FontSize:            t.FontSize,
		Font:                t.Font,
		CodeFont:            "monospace",
		LineHeight:          1.5,
		CodeLineHeight:      1.4,
		Text:                p.Text,
		Muted:               p.TextMuted,
		Link:                p.Accent,
		Strong:              p.Text,
		StrongWeight:        style.Semibold,
		Code:                p.Text,
		CodeBackground:      p.Text.Alpha(0.07),
		CodeSize:            0.875,
		InlineCodeMargin:    0.125,
		BlockSpacing:        0.75,
		ItemSpacing:         0.25,
		ListIndent:          1.6,
		QuoteBar:            p.Border,
		QuoteText:           p.TextMuted,
		QuoteBarWidth:       3,
		Alerts:              alertColors(),
		Rule:                p.Border,
		CodeBlockBackground: p.Text.Alpha(0.04),
		CodeBlockBorder:     p.Border,
		CodeBlockRadius:     t.Radius + 2,
		CodeBlockPadding:    0.85,
		CodeColors:          DefaultCodeColors(),
		TableBorder:         p.Border,
		TableHeader:         p.Text.Alpha(0.04),
		TableCellPadding:    [2]float32{0.6, 0.4},
		TableMaxColumn:      24,
		Mark:                style.RGBA(250, 204, 21, 0.35),
		Checkbox:            p.Accent,
	}
	if t.FontSize == 0 {
		th.FontSize = 14
	}
	sizes := [6]float32{1.6, 1.35, 1.15, 1, 0.95, 0.9}
	weights := [6]style.Weight{700, 650, 600, 600, 600, 600}
	for i := range th.Headings {
		th.Headings[i] = HeadingStyle{Size: sizes[i], Weight: weights[i], Color: p.Text, Top: 1.4, Bottom: 0.55}
	}
	th.Headings[5].Color = p.TextMuted
	return th
}

// resolve returns th with what it leaves zero taken from def.
func resolve(th *Theme, def *Theme) Theme {
	if th == nil {
		out := *def
		if out.InlineCodeSize == 0 {
			out.InlineCodeSize = out.CodeSize
		}
		return out
	}
	out := *th
	f := func(v *float32, d float32) {
		if *v == 0 {
			*v = d
		}
	}
	c := func(v *Color, d Color) {
		if !v.IsSet() {
			*v = d
		}
	}
	s := func(v *string, d string) {
		if *v == "" {
			*v = d
		}
	}
	f(&out.FontSize, def.FontSize)
	s(&out.Font, def.Font)
	s(&out.CodeFont, def.CodeFont)
	f(&out.LineHeight, def.LineHeight)
	f(&out.CodeLineHeight, def.CodeLineHeight)
	c(&out.Text, def.Text)
	c(&out.Muted, def.Muted)
	c(&out.Link, def.Link)
	c(&out.Strong, out.Text)
	if out.StrongWeight == 0 {
		out.StrongWeight = def.StrongWeight
	}
	c(&out.Code, out.Text)
	c(&out.CodeBackground, def.CodeBackground)
	f(&out.CodeSize, def.CodeSize)
	f(&out.InlineCodeSize, out.CodeSize)
	f(&out.InlineCodeMargin, def.InlineCodeMargin)
	f(&out.BlockSpacing, def.BlockSpacing)
	f(&out.ItemSpacing, def.ItemSpacing)
	for i := range out.Headings {
		h, d := &out.Headings[i], def.Headings[i]
		f(&h.Size, d.Size)
		if h.Weight == 0 {
			h.Weight = d.Weight
		}
		if i == 5 {
			c(&h.Color, out.Muted)
		} else {
			c(&h.Color, out.Text)
		}
		f(&h.Top, d.Top)
		f(&h.Bottom, d.Bottom)
	}
	f(&out.ListIndent, def.ListIndent)
	c(&out.QuoteBar, def.QuoteBar)
	c(&out.QuoteText, out.Muted)
	f(&out.QuoteBarWidth, def.QuoteBarWidth)
	for k := range out.Alerts {
		c(&out.Alerts[k], def.Alerts[k])
	}
	c(&out.Rule, def.Rule)
	c(&out.CodeBlockBackground, def.CodeBlockBackground)
	c(&out.CodeBlockBorder, def.CodeBlockBorder)
	f(&out.CodeBlockRadius, def.CodeBlockRadius)
	f(&out.CodeBlockPadding, def.CodeBlockPadding)
	if out.CodeColors == nil {
		out.CodeColors = def.CodeColors
	}
	c(&out.TableBorder, def.TableBorder)
	c(&out.TableHeader, def.TableHeader)
	f(&out.TableCellPadding[0], def.TableCellPadding[0])
	f(&out.TableCellPadding[1], def.TableCellPadding[1])
	f(&out.TableMaxColumn, def.TableMaxColumn)
	c(&out.Mark, def.Mark)
	c(&out.Checkbox, def.Checkbox)
	return out
}

// em returns v ems in DIPs.
func (th *Theme) em(v float32) float32 { return v * th.FontSize }

// alertColors are GitHub's colors of alerts (Primer's fg.accent, success,
// done, attention and danger), light and dark.
func alertColors() [5]Color {
	pair := func(light, dark string) Color { return style.LightDark(style.Hex(light), style.Hex(dark)) }
	return [5]Color{
		pair("#0969da", "#4493f8"), pair("#1a7f37", "#3fb950"), pair("#8250df", "#ab7df8"),
		pair("#9a6700", "#d29922"), pair("#d1242f", "#f85149"),
	}
}
