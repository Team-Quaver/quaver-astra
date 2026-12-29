package text

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"hash/maphash"
	"image"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
	"golang.org/x/text/unicode/bidi"
)

// Style selects the font of a text.
type Style struct {
	// Family is a comma-separated list of font families, where "system-ui"
	// and "monospace" are the system's own; "" is the system UI font.
	Family string
	// Size in DIPs; 0 is 14.
	Size float32
	// Weight from 100 (thin) to 900 (black); 0 is 400.
	Weight int
	Italic bool
	// LineHeight is the height of a line as a multiple of Size; 0 takes
	// the font's own line spacing.
	LineHeight float32
	// ExactLineHeight keeps every line LineHeight high, even under the
	// style's font's ascent and descent, as CSS's line-height does, with
	// the font's box centred on the line: a run in a taller font, as a
	// fallback's or a larger span's, doesn't grow the line, and its ink
	// may reach past it. Inline objects and spans shifted off the
	// baseline still grow it. Without it a run in a taller font grows the
	// line.
	ExactLineHeight bool
	// LetterSpacing adds DIPs after every character; negative tightens.
	LetterSpacing float32
	// Features are OpenType features, comma separated: a tag turns one
	// on, and tag=value sets it, as "tnum, liga=0, salt=2".
	Features string
	// Lang is the language of the text, a BCP 47 tag as "ja" or
	// "zh-Hant": the system's text stack picks the glyphs of that
	// language, as the Han characters Chinese and Japanese write apart,
	// and falls back to fonts for it. Korean text breaks its lines
	// between words (keepWordsWhole). "" is the language of the System
	// (SetLanguage).
	Lang string
	// TabSize puts tab stops every TabSize spaces of the style's font,
	// letter spacing included, from the start of each line, as CSS's
	// tab-size, once System.UseTabSize was called; 0 leaves them where
	// the system's text stack puts them.
	TabSize float32

	// tabStop is the distance between tab stops in DIPs that TabSize
	// makes, which the System sets for engines as it shapes.
	tabStop float32
}

func (s Style) weight() int {
	if s.Weight <= 0 {
		return 400
	}
	return min(s.Weight, 999)
}

// FontSize returns the size in DIPs.
func (s Style) FontSize() float32 {
	if s.Size <= 0 {
		return 14
	}
	return s.Size
}

// Align is the horizontal alignment of the lines of a layout.
type Align uint8

const (
	// Start aligns lines to the left, or to the right in right-to-left
	// paragraphs.
	Start Align = iota
	Center
	End
	// Left and Right align lines so whatever their direction, as the
	// start and the end of an interface laid out right to left do.
	Left
	Right
)

// Params describe a text to lay out.
type Params struct {
	Text  string
	Style Style
	// Width wraps lines to this many DIPs; 0 or less only breaks lines at
	// newlines.
	Width float32
	// MaxLines truncates the text to that many lines, ending it with
	// Ellipsis ("…" when empty); 0 is unlimited.
	MaxLines int
	Ellipsis string
	// TruncateMiddle puts the Ellipsis of a text that MaxLines cuts in
	// the middle of its last line rather than at its end: the line keeps
	// as many of the graphemes it starts with and of those ending its
	// paragraph as fit Width beside the ellipsis, about as wide on each
	// side, as a path keeps its first folders and its file's name. Where
	// the paragraph fits, and only the text after it is cut, or without a
	// width, the ellipsis ends the line all the same. TruncateStart, with
	// it, cuts the start instead. It takes effect once
	// System.UseTruncateMiddle or UseTruncateStart was called.
	TruncateMiddle bool
	// TruncateStart puts the Ellipsis of a text that MaxLines cuts at the
	// start of its last line rather than at its end: the line keeps as
	// many of the graphemes ending its paragraph as fit Width beside the
	// ellipsis, as a path keeps its file's name and the folders nearest
	// it. Where the paragraph fits, and only the text after it is cut, or
	// without a width, the ellipsis ends the line all the same. With
	// TruncateMiddle too, the start is cut. It takes effect once
	// System.UseTruncateStart or UseTruncateMiddle was called.
	TruncateStart bool
	// NoWrap breaks lines only at newlines, aligning them within Width
	// all the same.
	NoWrap bool
	Align  Align
	// RTL makes paragraphs without a strongly directional character, as
	// numbers or an empty line, right to left, as in an interface laid out
	// right to left; the others read in the direction of their first
	// strongly directional character, as Unicode's bidirectional
	// algorithm finds it by default (rules P2 and P3), whichever this is.
	RTL bool
	// KeepSpaces keeps the advance of whitespace at the end of wrapped
	// lines, as text editors do.
	KeepSpaces bool
	// NoBreakWords only breaks lines between words, letting a long word
	// overflow the width instead of breaking it.
	NoBreakWords bool
	// BreakAll breaks lines between any two graphemes, within words too,
	// as CSS's word-break: break-all does: each line takes as much of the
	// text as fits Width, but for the whitespace ending it, which hangs.
	// A grapheme, as a letter with its marks or an emoji, stays whole, and
	// split ligatures are reshaped. It wins over NoBreakWords and over the
	// language's own breaks (Korean's). It takes effect once
	// System.UseBreakAll was called.
	BreakAll bool
	// Indent moves the first line of the text this many DIPs from the
	// start of its paragraph's direction, the left or the right, and
	// wraps it that much narrower, as CSS's text-indent; 0 or less is
	// none. The lines after a newline are not indented.
	Indent float32
	// Justify stretches every line that Width wraps to Width, the
	// whitespace ending it left out, by widening the spaces between its
	// words and the room after Han characters and kana, as browsers
	// justify text, once System.UseJustify was called. Align places the
	// last line of each paragraph, and a line with nothing to widen.
	Justify bool
	// Balance wraps each paragraph that Width wraps in lines of about the
	// same length, as CSS's text-wrap: balance does: in as many lines as
	// it takes, wrapped at the narrowest width that keeps them as many,
	// rather than full lines and a short last one. The lines are aligned
	// within Width all the same. A paragraph that MaxLines cuts wraps as
	// it would without it.
	Balance bool
	// Pretty keeps the last line of each paragraph that Width wraps from
	// holding a single word, as CSS's text-wrap: pretty does at least: the
	// line before gives it a word, wrapped as wide as that leaves them,
	// the lines before as they are. A paragraph that Balance balances or
	// MaxLines cuts wraps as it would without it. It takes effect once
	// System.UsePretty was called.
	Pretty bool
	// TrimStart trims the top of the first line to its Over edge, and
	// TrimEnd the bottom of the last line to its Under edge, as CSS's
	// text-box-trim and text-box-edge: the lines move up as much as the
	// first loses, and the layout's Height is less by both. Their ink may
	// reach past the box. They take effect once System.UseTextBoxTrim
	// was called.
	TrimStart, TrimEnd bool
	Over, Under        Edge
	// Spans styles runs of the text apart from Style, as EncodeSpans
	// writes them.
	Spans string
	// After is the text that follows Text, as the rest of a paragraph a
	// piece of it is laid out of: Text's lines wrap as before it, and
	// its last line ends as wrapped there, as where Pango ends a line
	// broken within a word with a hyphen, but After shows nothing and
	// is not in the layout. Spans may style it, their ends counting on
	// from Text's. Where its last line would take runes of After, or
	// with Balance, Pretty or MaxLines, Text is laid out without it.
	After string
}

// Span styles the runes of a text before End, after those of the spans
// before it. What it sets replaces the Style of the layout: Italic turns
// italics on, Upright off.
type Span struct {
	End    int
	Family string
	Size   float32
	Weight int
	Italic bool
	// Upright sets the span's runes upright in an italic text, as CSS's
	// font-style: normal on an inline box inside italics: a title or a
	// term in an italic quotation, emphasis inside emphasis. Italic wins
	// when both are set.
	Upright       bool
	LetterSpacing float32
	// SpacingSet makes LetterSpacing the span's when zero too, rather
	// than the text's, as CSS's letter-spacing: 0 on an inline box.
	SpacingSet bool
	Features   string
	// Lang is the language of the runes, as Style.Lang; "" keeps the
	// text's.
	Lang string
	// ObjectWidth and ObjectHeight, when ObjectWidth is set, make each
	// rune of the span, an object replacement character (U+FFFC), an
	// inline object: a box that wide, standing that high on the baseline,
	// which lines break around and which draws no glyph, as an image in a
	// rich text's line (Glyph.Object). ObjectDescent extends the box that
	// far below the baseline, as math's subscripts and fractions go.
	ObjectWidth, ObjectHeight, ObjectDescent float32
	// BaselineShift raises the span's glyphs and objects that many DIPs
	// above the baseline, or lowers them when negative, as superscripts
	// and subscripts are; the line makes room for them.
	BaselineShift float32
	// PaddingX widens the span that many DIPs at both ends of each line's
	// piece of it, as the horizontal padding of CSS's inline boxes with
	// box-decoration-break: clone: the glyphs move in, and the line, which
	// breaks to fit it, is that much wider.
	PaddingX float32
	// PaddingStart widens the span that many DIPs more at the start of
	// each line's piece of it, past PaddingX, as CSS's
	// padding-inline-start: the left of a left-to-right piece, the right
	// of a right-to-left one. Room for an icon drawn before the span, a
	// link's site's.
	PaddingStart float32
	// Slice pads the span as one inline box with CSS's
	// box-decoration-break: slice rather than clone: PaddingX and
	// PaddingStart go only beside its first and last runes, not where a
	// line breaks inside it.
	Slice bool
	// OpenStart and OpenEnd, with Slice, carry the span's box on past its
	// start or end, into the span before or after it or past the text,
	// with no padding there: runs of one box that differ in other ways
	// (a color, a weight) make one box, padded only at its ends.
	OpenStart, OpenEnd bool
	// MarginLeft and MarginRight are room in DIPs outside the span's
	// padding, at its left and right, as the horizontal margins of CSS's
	// inline boxes, but only between the span and what is beside it on
	// its line: none at the start or end of a line, as the spacing CJK
	// typesetting puts between scripts (CSS's text-autospace, JLREQ).
	// When MarginLogical, MarginLeft is at the start of the paragraph's
	// lines and MarginRight at their end: swapped when it runs right to
	// left. Spans that are one box (Span.OpenEnd, Span.OpenStart) have
	// none between them.
	MarginLeft, MarginRight float32
	MarginLogical           bool
}

// style returns the style of the span's runes in a text of style base.
func (sp Span) style(base Style) Style {
	s := base
	if sp.Family != "" {
		s.Family = sp.Family
	}
	if sp.Size > 0 {
		s.Size = sp.Size
	}
	if sp.Weight > 0 {
		s.Weight = sp.Weight
	}
	if sp.Italic {
		s.Italic = true
	} else if sp.Upright {
		s.Italic = false
	}
	if sp.LetterSpacing != 0 || sp.SpacingSet {
		s.LetterSpacing = sp.LetterSpacing
	}
	if sp.Features != "" {
		s.Features = sp.Features
	}
	if sp.Lang != "" {
		s.Lang = sp.Lang
	}
	return s
}

// EncodeSpans writes spans for Params.Spans, which, as a string, keeps
// Params a value layouts are cached by.
func EncodeSpans(spans []Span) string {
	var b []byte
	str := func(s string) {
		b = binary.AppendUvarint(b, uint64(len(s)))
		b = append(b, s...)
	}
	for _, sp := range spans {
		b = binary.AppendUvarint(b, uint64(max(sp.End, 0)))
		str(sp.Family)
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.Size))
		// The weight, and whether the span is upright, in its lowest bit.
		up := uint64(0)
		if sp.Upright {
			up = 1
		}
		b = binary.AppendUvarint(b, uint64(max(sp.Weight, 0))<<1|up)
		// Italics, a letter spacing set, and whether a baseline shift, a
		// padding and margins follow: other spans' keys stay short.
		var flags uint
		if sp.Italic {
			flags |= 1
		}
		if sp.BaselineShift != 0 {
			flags |= 2
		}
		if sp.SpacingSet {
			flags |= 4
		}
		if sp.PaddingX != 0 {
			flags |= 8
		}
		if sp.PaddingStart != 0 {
			flags |= 16
		}
		if sp.Slice {
			flags |= 32
		}
		if sp.OpenStart {
			flags |= 64
		}
		if sp.OpenEnd {
			flags |= 128
		}
		if sp.MarginLeft != 0 || sp.MarginRight != 0 {
			flags |= 256
		}
		if sp.MarginLogical {
			flags |= 512
		}
		b = binary.AppendUvarint(b, uint64(flags))
		if sp.BaselineShift != 0 {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.BaselineShift))
		}
		if sp.PaddingX != 0 {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.PaddingX))
		}
		if sp.PaddingStart != 0 {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.PaddingStart))
		}
		if flags&256 != 0 {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.MarginLeft))
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.MarginRight))
		}
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.LetterSpacing))
		str(sp.Features)
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.ObjectWidth))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.ObjectHeight))
		if sp.ObjectWidth != 0 {
			// Only objects have a descent: other spans' keys stay short.
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(sp.ObjectDescent))
		}
		str(sp.Lang)
	}
	return string(b)
}

// DecodeSpans reads what EncodeSpans wrote.
func DecodeSpans(s string) []Span {
	b := []byte(s)
	var out []Span
	uvarint := func() int {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			b = nil
			return 0
		}
		b = b[n:]
		return int(v)
	}
	str := func() string {
		n := uvarint()
		if n > len(b) {
			b = nil
			return ""
		}
		s := string(b[:n])
		b = b[n:]
		return s
	}
	f32 := func() float32 {
		if len(b) < 4 {
			b = nil
			return 0
		}
		v := math.Float32frombits(binary.LittleEndian.Uint32(b))
		b = b[4:]
		return v
	}
	for len(b) > 0 {
		var sp Span
		sp.End = uvarint()
		sp.Family = str()
		sp.Size = f32()
		w := uvarint()
		sp.Weight, sp.Upright = w>>1, w&1 != 0
		flags := uvarint()
		sp.Italic = flags&1 != 0
		sp.SpacingSet = flags&4 != 0
		sp.Slice, sp.OpenStart, sp.OpenEnd = flags&32 != 0, flags&64 != 0, flags&128 != 0
		sp.MarginLogical = flags&512 != 0
		if flags&2 != 0 {
			sp.BaselineShift = f32()
		}
		if flags&8 != 0 {
			sp.PaddingX = f32()
		}
		if flags&16 != 0 {
			sp.PaddingStart = f32()
		}
		if flags&256 != 0 {
			sp.MarginLeft = f32()
			sp.MarginRight = f32()
		}
		sp.LetterSpacing = f32()
		sp.Features = str()
		sp.ObjectWidth = f32()
		sp.ObjectHeight = f32()
		if sp.ObjectWidth != 0 {
			sp.ObjectDescent = f32()
		}
		sp.Lang = str()
		if b == nil {
			break
		}
		out = append(out, sp)
	}
	return out
}

// spansIn returns the spans of runes start to end of a text, with their
// ends relative to start.
func spansIn(spans []Span, start, end int) []Span {
	var out []Span
	from := 0
	for _, sp := range spans {
		s0 := from
		from = max(sp.End, from)
		if from <= start {
			continue
		}
		if s0 >= end {
			break
		}
		sp.End = min(from, end) - start
		out = append(out, sp)
	}
	return out
}

// Layout is shaped and wrapped text. Positions are in DIPs relative to the
// top-left corner of the text.
type Layout struct {
	Params Params
	Runes  []rune
	Lines  []Line
	// Width is the width of the longest line, the first line's indent
	// included, Height the sum of the line heights.
	Width, Height float32
	// gen is the system's Generation the layout was made in: LayoutFrom
	// shapes anew from one made before, as in another language.
	gen uint32
	// faces is the system's count of the fonts registered when the layout
	// was made, which System.fontStale reads.
	faces uint32
	// Truncated reports that MaxLines cut the text.
	Truncated bool
	// owned marks layouts mutated in place by LayoutInto; LayoutFrom must
	// never alias their backing storage into the shared layout cache.
	owned bool
	// extra holds lazily initialized editing geometry (grapheme boundaries,
	// padded caret callback) and LayoutInto's reusable glyph buffer.
	extra *layoutExtra
}

type layoutExtra struct {
	boundaries   []int // retained whole-grapheme offsets for visual navigation
	caretPadding func(line *Line, at, next int) (left, right float32)
	glyphBuf     []Glyph // owned backing buffer reused in place by LayoutInto
}

func (l *Layout) getExtra() *layoutExtra {
	if l.extra == nil {
		l.extra = &layoutExtra{}
	}
	return l.extra
}

// Line is a line of a Layout.
type Line struct {
	// X, Y, Width and Height are the line's box; X includes the alignment.
	X, Y, Width, Height float32
	// Baseline is the y of the baseline; Ascent and Descent the extent of
	// the fonts above and below it.
	Baseline, Ascent, Descent float32
	// padding is the room the padding of spans' pieces takes in the line
	// (Span.PaddingX).
	padding float32
	// Start and End are the line's runes; a newline ending it is not
	// included.
	Start, End int
	// RTL reports a right-to-left paragraph.
	RTL bool
	// Glyphs are in visual order, from the left, on every engine: X
	// ascends but for shaping offsets, and Cluster descends through a
	// right-to-left run (Glyph.RTL). The glyphs of a cluster are next to
	// each other.
	Glyphs []Glyph

	// caret holds lazily computed caret/hit-test slices (caret.go, edit.go).
	caret *lineCaret
}

// lineCaret holds the lazily computed caret geometry for a Line.
type lineCaret struct {
	carets   []float32
	stops    []caretStop
	upstream []float32
	// up and down hold whether the line's glyph clusters never fall
	// and never rise in visual order, for AppendSelection's seek.
	up, down bool

	// indexedStops marks ordered stop lists large enough to seek.
	indexedStops bool
	// flat is true when every glyph cluster on the line is non-empty,
	// runs in one direction in contiguous rune order covering
	// [glyphStart, glyphEnd) inside [line.Start, line.End], and
	// consecutive clusters touch without overlap or gap so any selection
	// within [glyphStart, glyphEnd) is a single rect from carets.
	flat       bool
	glyphStart int
	glyphEnd   int
}

// Glyph is a positioned glyph.
type Glyph struct {
	Font *Font
	// Cluster is the first rune of the glyph's cluster, Runes how many
	// runes the cluster holds; glyphs of the ellipsis have Runes 0.
	Cluster, Runes int
	ID             uint32
	// Size is the font size in DIPs.
	Size float32
	// X is the glyph's drawing origin, including shaping offsets, Y its
	// baseline. Advance moves the pen independently of those offsets.
	X, Y    float32
	Advance float32
	// RTL marks a glyph of a right-to-left run, whose cluster's first
	// rune is on its right.
	RTL bool
	// Object marks the box of an inline object (Span.ObjectWidth), which
	// draws no glyph: what shows there is the caller's.
	Object bool
}

// System lays out text and rasterizes glyphs with the system's own text
// engine. Use Shared.
type System struct {
	mu  sync.Mutex
	eng engine
	// uiFamily is the family system-ui stands for where the engine does
	// not know it (SetUIFamily), and rendering the desktop's settings for
	// rasterizing text, if the app gave them (SetFontRendering).
	uiFamily  string
	rendering *fontRendering
	// families are the system's font families as FontFamilies last listed
	// them, while listed; RegisterFont forgets them, counting familiesGen.
	families    []FontFamily
	listed      bool
	familiesGen uint64
	// lang is the language of texts whose style names none (SetLanguage).
	lang string
	// fontGen is the fontConfigGen the engine's fonts were found in:
	// Reuse reads the platform's fonts again when it changed
	// (ResetForTest).
	fontGen uint64
	// apart is a System New made, which takes the app's fonts
	// (RegisterAppFont) itself: appFonts of them so far.
	apart    bool
	appFonts int
	// closer has the engine of a System New made close once the System is
	// unreachable (closeWhenUnreachable), so that apps that make none do
	// not link closing engines; closeNow closes it at once instead
	// (CloseEngine).
	closer   func(s *System)
	closeNow func()
	// fonts caches the font of each style.
	fonts map[Style]*Font
	// faces counts the fonts registered in the system, and registered the
	// count when one was last registered under each family (lowercased):
	// they tell which layouts a registration may change (forgetRegistered).
	faces      uint64
	registered map[string]uint32
	// watchers hear of the fonts that loaded in the background, in
	// browsers (WatchFonts).
	watchers map[*func()]func()

	// Layouts are kept by recency within a memory budget, not by how
	// many frames a scrolling window has drawn. Keyed by 64-bit hash with
	// per-bucket chaining (cached.same) so the ~184-byte Params key is not
	// duplicated inside map buckets.
	layouts        map[uint64]*cached
	layoutCount    int
	oldest, newest *cached
	layoutBytes    int
	frame          uint64
	// made counts the layouts made (LayoutsMade), and gen the times the
	// system forgot its layouts (Generation).
	made, gen uint64

	glyphs map[glyphKey]*atlasEntry
	places map[placeKey]placement
	// glyphFast is a lazily allocated direct-mapped L1 cache in front of
	// glyphs, and lastPlace caches the most recent placement lookup.
	glyphFast    *[256]glyphFastEntry
	lastPlaceKey placeKey
	lastPlace    placement
	// runs holds joined glyphs (GlyphRun).
	runs  map[runKey]*atlasEntry
	masks map[uint64]*atlasEntry
	// transient holds the masks drawn for the frame being painted alone,
	// recent a frame each was requested in (failed requests too), and
	// transientUses counts the times Mask returned one of them (TransientUses).
	transient      map[uint64]GlyphImage
	transientSizes []image.Point
	recent         map[uint64]uint64
	transientUses  atomic.Uint64
	// MaskAtlas holds coverage masks, ColorAtlas color glyphs.
	MaskAtlas, ColorAtlas *scene.Atlas
	// full tells which atlases (mask, color) left out something the frame
	// draws, and want how many pixels that needed; failed counts failed
	// allocations.
	full [2]bool
	want [2]int
	// wantSize is the largest bitmap left out of each atlas, including
	// padding: area alone does not tell whether a long, thin mask fits.
	// wantLasting and wantTransient record the sizes of left-out bitmaps so
	// MakeRoom can trial-pack shelves rather than sizing by area alone.
	wantSize      [2]image.Point
	wantLasting   [2][]image.Point
	wantTransient []image.Point
	failed        int
	// outGlyphs, outRuns and outMasks are what the atlases left out since they
	// last could have room: a glyph a frame draws a thousand times counts
	// once in want, which sizes the atlas, and is rasterized once.
	outGlyphs map[glyphKey]struct{}
	outRuns   map[runKey]struct{}
	outMasks  map[uint64]struct{}
	// Unlike outGlyphs, these pixels survive MakeRoom, but only until
	// the end of this frame.
	retryGlyphs map[glyphKey]bitmap
	retryBytes  int
	// glyphsOut tells that the coverage atlas left out glyphs, rather than
	// masks only (GlyphsLeftOut).
	glyphsOut bool
	// subpixel tells that the system's settings ask for subpixel
	// antialiasing (TextParams).
	subpixel bool
	// rooms counts MakeRoom calls during the frame.
	rooms int
	// Buffers layouts reuse: the first runes of clusters (line), and the
	// advances and text of a line ending with an ellipsis (ellipsize).
	starts     []int
	advances   []float32
	ellipsized []rune
	// marks caches the width of the ellipsis of each style.
	marks map[markKey]float32
	// justify is justifyLine once UseJustify was called, so that apps
	// that never justify text do not link it.
	justify func(line *Line, runes []rune, width float32) (left float32, ok bool)
	// pretty is prettyLines once UsePretty was called, so that apps that
	// never ask for it do not link it.
	pretty func(s *System, text []rune, p Params, spans []Span, width, indent float32, rtl bool, hy *hyphens, shaped []shapedLine) []shapedLine
	// tabs is tabStop once UseTabSize was called, so that apps that never
	// set a tab size do not link it.
	tabs func(s *System, style Style) float32
	// inside is ellipsizeInside once UseTruncateMiddle or
	// UseTruncateStart was called, so that apps that only cut text at its
	// end do not link it.
	inside func(s *System, text []rune, spans []Span, start int, p Params, width float32, rtl bool) (shapedLine, bool)
	// trim is trimBox once UseTextBoxTrim was called, so that apps that
	// never trim the box of their text do not link it.
	trim func(s *System, l *Layout, p Params, m lineMetrics)
	// breakAll is breakAllLines once UseBreakAll was called, so that apps
	// that never break lines between any graphemes do not link it.
	breakAll func(s *System, text []rune, style Style, spans []Span, width, indent float32, rtl bool, hy *hyphens) []shapedLine
}

type markKey struct {
	style Style
	mark  string // Params.Ellipsis
	rtl   bool
	// space keys the advance of a space of the style instead (tabStop).
	space bool
}

// cached is a layout, with room for one line, as most layouts have, and
// the frame that used it last.
type cached struct {
	layout     Layout
	line       [1]Line
	hash       uint64
	used       uint32
	bytes      int32
	prev, next *cached
	same       *cached
}

var layoutHashSeed = maphash.MakeSeed()

func hashStr(h uint64, s string) uint64 {
	return (h ^ maphash.String(layoutHashSeed, s)) * 0x100000001b3
}

func hashParams(p *Params) uint64 {
	const prime = 0x100000001b3
	var h uint64 = 0xcbf29ce484222325
	h = hashStr(h, p.Text)
	h = (h ^ (uint64(math.Float32bits(p.Style.Size+0)) | uint64(math.Float32bits(p.Width+0))<<32)) * prime
	h = (h ^ (uint64(p.Style.Weight) ^ uint64(p.MaxLines)<<16 ^ uint64(p.Align)<<32)) * prime
	var flags uint64
	for i, b := range [13]bool{
		p.Style.Italic, p.NoWrap, p.RTL, p.KeepSpaces, p.NoBreakWords,
		p.Justify, p.Balance, p.Pretty, p.TruncateMiddle, p.TruncateStart, p.BreakAll,
		p.TrimStart, p.TrimEnd,
	} {
		if b {
			flags |= 1 << i
		}
	}
	flags |= uint64(p.Over)<<16 | uint64(p.Under)<<24
	h = (h ^ flags) * prime
	if p.Style.LineHeight != 0 || p.Style.LetterSpacing != 0 || p.Style.TabSize != 0 || p.Indent != 0 {
		h = (h ^ (uint64(math.Float32bits(p.Style.LineHeight+0)) | uint64(math.Float32bits(p.Style.LetterSpacing+0))<<32)) * prime
		h = (h ^ (uint64(math.Float32bits(p.Style.TabSize+0)) | uint64(math.Float32bits(p.Indent+0))<<32)) * prime
	}
	for _, s := range [6]string{p.Style.Family, p.Ellipsis, p.Style.Features, p.Style.Lang, p.Spans, p.After} {
		if s != "" {
			h = hashStr(h, s)
		}
	}
	return h
}

func (s *System) findLayout(p *Params, h uint64) *cached {
	for c := s.layouts[h]; c != nil; c = c.same {
		if c.layout.Params == *p {
			return c
		}
	}
	return nil
}

func (s *System) putLayout(c *cached, h uint64) {
	c.hash = h
	c.same = s.layouts[h]
	s.layouts[h] = c
	s.layoutCount++
}

var (
	sharedSystem atomic.Pointer[System]
	sharedMu     sync.Mutex
)

func newSystem() *System {
	s := &System{
		fontGen:   fontConfigGen.Load(),
		fonts:     map[Style]*Font{},
		layouts:   map[uint64]*cached{},
		marks:     map[markKey]float32{},
		glyphs:    map[glyphKey]*atlasEntry{},
		places:    map[placeKey]placement{},
		runs:      map[runKey]*atlasEntry{},
		masks:     map[uint64]*atlasEntry{},
		transient: map[uint64]GlyphImage{},
		recent:    map[uint64]uint64{},
	}
	s.MaskAtlas, s.ColorAtlas = newAtlases()
	return s
}

// newAtlases returns the glyph atlases a System starts with.
func newAtlases() (mask, color *scene.Atlas) {
	// Most interfaces have no color glyphs, nor subpixel ones but where
	// the system asks for them. Keep just a transparent texel until one
	// asks for room (System.alloc).
	return scene.NewAtlas(1, firstAtlasSize, firstAtlasSize), scene.NewAtlas(4, 1, 1)
}

// firstAtlasSize is the side of the mask atlas a System starts with, and
// of the color atlas once the system asks for subpixel glyphs: room for
// the glyphs of a window's text, which a frame then paints once.
const firstAtlasSize = 256

// Shared returns the process-wide text system.
func Shared() *System {
	if s := sharedSystem.Load(); s != nil {
		return s
	}
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if s := sharedSystem.Load(); s != nil {
		return s
	}
	s := newSystem()
	sharedSystem.Store(s)
	return s
}

// New returns a text system apart from the shared one, as a Tester's or
// a Recorder's window uses: its shaping and its glyph atlases are its
// own, so windows that draw at the same time, as Recorders do, neither
// race over nor invalidate each other's atlases, and a Tester starts with
// none of what an earlier test drew. An app's windows share Shared.
func New() *System {
	releaseClosedFonts()
	s := newSystem()
	s.apart = true
	s.closer = closeWhenUnreachable
	return s
}

// Reuse readies a System New made, which a window drew in, for another
// window, as a Tester takes the one an earlier Tester left (package ui
// keeps them): what it made that depends on no window stays, so that the
// next window need not make it again: its engine with the fonts it
// found, the text it laid out, the widths of its ellipses. What the window
// set goes — its language and its font rendering — and so do the glyph
// atlases: they start empty, as a new System's, so that the next window
// fills them as it would a new System's, through the same growth and room
// made. The window must have set nothing else (SetUIFamily), as a
// Tester's sets nothing else; the Use functions it called stay, which
// only let layouts do what their Params ask for.
func (s *System) Reuse() {
	releaseClosedFonts()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fontGen != fontConfigGen.Load() {
		if fn := onFontConfigReload.Load(); fn != nil {
			(*fn)(s)
		}
	}
	if s.lang != "" {
		s.lang = ""
		s.gen++
		s.clearLayouts()
		clear(s.marks)
	}
	s.setFontRendering(nil)
	// What the engine keeps of the last window's shaping (Core Text's
	// typesetters) goes, as when windows go idle, and the layouts kept count
	// as unused by the frames to come, as none of the next window's drew
	// them: they don't take its live budget.
	if k, ok := s.eng.(shapingKeeper); ok {
		k.releaseShaping()
	}
	s.frame += liveLayoutFrames
	s.resetAtlases()
}

// resetAtlases has the glyph atlases start empty, as a new System's, and
// forgets what was in them.
func (s *System) resetAtlases() {
	s.MaskAtlas, s.ColorAtlas = newAtlases()
	s.forgetAtlased()
}

// forgetAtlased forgets where glyphs and masks are in the atlases, which
// were emptied.
func (s *System) forgetAtlased() {
	clear(s.glyphs)
	s.clearRetryGlyphs()
	s.clearFastGlyphs()
	clear(s.runs)
	clear(s.masks)
	clear(s.transient)
	s.transientSizes = nil
	clear(s.recent)
	s.forgetLeftOut()
	s.wantLasting = [2][]image.Point{}
	s.wantTransient = nil
	s.rooms = 0
}

// appFonts are the fonts the app registered for all its text
// (RegisterAppFont), which each System New makes takes in turn, each
// once: register serializes RegisterAppFont, which leaves out a font
// already there.
var appFonts struct {
	mu       sync.Mutex
	register sync.Mutex
	fonts    []appFontData
}

type appFontData struct {
	data   []byte
	family string
}

// RegisterAppFont registers a font in Shared, as its RegisterFont does,
// and in every System New makes: before it lays out text, or at its next
// layout when it was made before. A Tester's window, which shapes in a
// System of its own, then draws the app's fonts as its windows do.
//
// Registering again the same data under the same family does nothing:
// each System, Shared too, would otherwise register it again, as a test
// package's Testers each would (#1902). The data is kept, and must not
// change afterwards.
func RegisterAppFont(data []byte, family string) error {
	appFonts.register.Lock()
	defer appFonts.register.Unlock()
	if hasAppFont(data, family) {
		return nil
	}
	if err := Shared().RegisterFont(data, family); err != nil {
		return err
	}
	appFonts.mu.Lock()
	appFonts.fonts = append(appFonts.fonts, appFontData{data, family})
	appFonts.mu.Unlock()
	return nil
}

// hasAppFont reports whether the app registered data under family
// already (RegisterAppFont).
func hasAppFont(data []byte, family string) bool {
	appFonts.mu.Lock()
	defer appFonts.mu.Unlock()
	return slices.ContainsFunc(appFonts.fonts, func(f appFontData) bool {
		return f.family == family && bytes.Equal(f.data, data)
	})
}

// takeAppFonts registers in a System New made the app's fonts registered
// since it last looked (RegisterAppFont). s.mu is held.
func (s *System) takeAppFonts() {
	if !s.apart {
		return
	}
	appFonts.mu.Lock()
	fonts := appFonts.fonts[s.appFonts:]
	s.appFonts = len(appFonts.fonts)
	appFonts.mu.Unlock()
	if len(fonts) == 0 {
		return
	}
	for _, f := range fonts {
		// Shared's engine read it already.
		_ = s.engine().register(f.data, f.family)
	}
	// Shared registered them, which set appFontsRegistered.
	appFontsRegistered(s, fonts)
}

// engine starts the system's text engine on first use.
func (s *System) engine() engine {
	if s.eng == nil {
		s.start(newEngine())
	}
	return s.eng
}

// start makes e the system's engine. The engine closes once the System is
// unreachable (closer): Shared stays reachable through its package
// variable, and a reset's old Shared closes once no window holds it.
func (s *System) start(e engine) {
	s.eng = e
	s.fontGen = fontConfigGen.Load()
	if s.closer != nil {
		s.closer(s)
	}
	if u, ok := e.(uiFamilySetter); ok {
		u.setUIFamily(s.uiFamily)
	}
	if f, ok := e.(fontRenderer); ok && s.rendering != nil {
		f.setFontRendering(s.rendering)
	}
	s.hearFontLoads()
}

// maxFonts is how many Fonts an engine keeps before the System lets them
// go: a Font holds a font of the system at one size.
const maxFonts = 512

// fontForgetter is an engine whose Fonts the System lets go of when they
// are many. forgetFonts forgets the Fonts made so far without releasing
// their native fonts, which layouts kept elsewhere may still draw with;
// releaseFonts releases those of the Fonts nothing refers to anymore
// (nativeFonts).
type fontForgetter interface {
	fontCount() int
	forgetFonts()
	releaseFonts()
}

// engineCloser is an engine holding what a System New made gives back
// once unreachable: a Tester's window makes one, and a test binary
// hundreds, which on Linux kept as many Pango font maps, each with a
// thread of fontconfig's (#1902). close releases it on a cleanup
// goroutine of the runtime (closeWhenUnreachable), when nothing uses the
// engine anymore; the engine must not refer to its System, which would
// then stay reachable for good. Layouts kept elsewhere may still hold its
// Fonts (nativeFonts.closeFonts).
type engineCloser interface{ close() }

// closeWhenUnreachable has the engine of s closed once s is unreachable.
func closeWhenUnreachable(s *System) {
	if c, ok := s.eng.(engineCloser); ok {
		left := runtime.AddCleanup(s, closeEngine, c)
		s.closeNow = func() {
			left.Stop()
			if l, ok := c.(laterReleaser); ok {
				l.releaseLater()
			}
			closeEngine(c)
		}
	}
}

// laterReleaser is an engine whose native fonts, once it closed through
// CloseEngine, the goroutines making and closing Systems release
// (nativeFonts.releaseLater).
type laterReleaser interface{ releaseLater() }

// CloseEngine closes the engine of a System New made at once, on the
// caller's goroutine, rather than once the System is unreachable on a
// cleanup goroutine of the runtime, as package ui does with the text
// systems of ended Testers it doesn't keep. Nothing may use the System
// after. The native fonts of its Fonts found unreachable after go as the
// next System is made (New), readied (Reuse) or closed, on that
// goroutine: none goes on the cleanup goroutines that find them, which
// may run while a Tester counts a frame's allocations.
func (s *System) CloseEngine() {
	s.mu.Lock()
	f := s.closeNow
	s.closeNow = nil
	s.mu.Unlock()
	if f != nil {
		f()
	}
	releaseClosedFonts()
}

// closeEngine closes an engine whose System is unreachable, one engine at
// a time (closing).
func closeEngine(e engineCloser) {
	closing.Lock()
	defer closing.Unlock()
	e.close()
}

// shapingKeeper is an engine that keeps what shaping a text took across
// frames: endFrame runs after each frame, and releaseShaping as windows go
// idle.
type shapingKeeper interface {
	endFrame()
	releaseShaping()
}

// uiFamilySetter is an engine that takes the family of the desktop's
// interface font from the app.
type uiFamilySetter interface{ setUIFamily(family string) }

// fontRenderer is an engine that takes the desktop's settings for
// rasterizing text from the app (platform.FontRendering); nil returns to
// the engine's default rendering (GTK 4's automatic rendering on Linux).
type fontRenderer interface {
	setFontRendering(r *fontRendering)
}

// fontRendering is what SetFontRendering sets.
type fontRendering struct {
	antialias, hinting, subpixels string
	hintMetrics                   bool
}

// SetFontRendering sets how text is rasterized where the system's text
// stack does not know the desktop's settings, as Pango on Linux:
// antialiasing ("none", "gray" or "subpixel"), hinting ("none", "slight",
// "medium" or "full") and the order of the screen's subpixels ("rgb",
// "bgr", "vrgb" or "vbgr"), "" for the default, and whether font metrics
// and glyph positions are fitted to whole pixels (hintMetrics). Other
// engines ignore it.
func (s *System) SetFontRendering(antialias, hinting, subpixels string, hintMetrics bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := fontRendering{antialias, hinting, subpixels, hintMetrics}
	s.setFontRendering(&r)
}

// setFontRendering applies r to the system and its started engine; nil
// returns to the engine's default rendering. s.mu is held.
func (s *System) setFontRendering(r *fontRendering) {
	if r == nil && s.rendering == nil {
		return
	}
	if r != nil && s.rendering != nil && *s.rendering == *r {
		return
	}
	s.rendering = r
	// An engine started already takes them now, and forgets what it drew.
	if f, ok := s.eng.(fontRenderer); ok {
		f.setFontRendering(r)
		s.gen++
		clear(s.fonts)
		s.clearLayouts()
		clear(s.marks)
		clear(s.glyphs)
		s.clearRetryGlyphs()
		clear(s.places)
		s.lastPlaceKey = placeKey{}
		s.clearFastGlyphs()
		clear(s.runs)
		_, s.subpixel = s.eng.textParams()
	}
}

// SetUIFamily sets the family "system-ui" stands for where the system's
// text stack does not know the desktop's interface font, as Pango on
// Linux, which finds fontconfig's default sans-serif. Other engines ignore
// it.
func (s *System) SetUIFamily(family string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if family == s.uiFamily {
		return
	}
	s.uiFamily = family
	// An engine started already takes it now, and forgets what it found.
	if u, ok := s.eng.(uiFamilySetter); ok {
		u.setUIFamily(family)
		s.gen++
		clear(s.fonts)
		s.clearLayouts()
		clear(s.marks)
	}
}

// SetLanguage sets the language of the texts whose Style names none, a
// BCP 47 tag, or "" for none: the system's text stack then picks glyphs
// and fallback fonts as it does by default, by the user's settings. The
// ui package sets the language the app shows. The layouts made before are
// made anew (Generation).
func (s *System) SetLanguage(tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tag == s.lang {
		return
	}
	s.lang = tag
	s.gen++
	s.clearLayouts()
	clear(s.marks)
}

// Language returns the language SetLanguage set.
func (s *System) Language() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lang
}

// UseJustify lets layouts justify their lines (Params.Justify), which
// package ui calls as the first TextShape asks for it.
func (s *System) UseJustify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.justify = justifyLine
}

// UsePretty lets layouts keep the last line of a paragraph from holding
// a single word (Params.Pretty), which package ui calls as an element
// or a TextShape asks for it.
func (s *System) UsePretty() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pretty = (*System).prettyLines
}

// UseTextBoxTrim lets layouts trim their first and last lines to the
// edges of their fonts (Params.TrimStart, TrimEnd), which package ui
// calls as a text or a text shaped to paint asks for it.
func (s *System) UseTextBoxTrim() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trim = (*System).trimBox
}

// UseBreakAll lets layouts break lines between any two graphemes
// (Params.BreakAll), which package ui calls as an element or a
// TextShape asks for it.
func (s *System) UseBreakAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.breakAll = (*System).breakAllLines
}

// UseTabSize lets layouts set their tab stops (Style.TabSize), which
// package ui calls as an element sets a tab size.
func (s *System) UseTabSize() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tabs = (*System).tabStop
}

// UseTruncateMiddle lets layouts cut text in its middle
// (Params.TruncateMiddle), which package ui calls as an element asks
// for it.
func (s *System) UseTruncateMiddle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inside = (*System).ellipsizeInside
}

// UseTruncateStart lets layouts cut text at its start
// (Params.TruncateStart), which package ui calls as an element asks for
// it.
func (s *System) UseTruncateStart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inside = (*System).ellipsizeInside
}

// RegisterFont adds a TrueType or OpenType font (or collection) to the
// fonts text can use, under family, or the font's own family name when
// family is empty. The data is kept, as DirectWrite and Core Text read it
// in place, and must not change afterwards.
func (s *System) RegisterFont(data []byte, family string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.engine().register(data, family); err != nil {
		return err
	}
	registeringFonts.Do(func() { appFontsRegistered, layoutFontStale = forgetAppFonts, (*System).staleFont })
	s.forgetRegistered(fontFamiliesOf(data, family))
	return nil
}

// appFontsRegistered and layoutFontStale forget what a registration made
// and tell which layouts it changed, which RegisterFont sets as it first
// registers a font: an app that registers none links none of it ("Apps
// pay only for what they use", AGENTS.md). Until then no font was
// registered, and no layout is stale.
var (
	registeringFonts   sync.Once
	appFontsRegistered = func(*System, []appFontData) {}
	layoutFontStale    = func(*System, *Layout) bool { return false }
)

// forgetAppFonts forgets in s what the app's fonts made, which Shared
// registered and s takes (takeAppFonts). s.mu is held.
func forgetAppFonts(s *System, fonts []appFontData) {
	var names []string
	for _, f := range fonts {
		names = append(names, fontFamiliesOf(f.data, f.family)...)
	}
	s.forgetRegistered(names)
}

// fontFamiliesOf returns the families a font file registered under family
// adds faces to: the one the app gives, and its own, which its faces are
// found under as well.
func fontFamiliesOf(data []byte, family string) []string {
	names := fontFamilyNames(data)
	if family != "" && !slices.ContainsFunc(names, func(name string) bool { return strings.EqualFold(name, family) }) {
		names = append(names, family)
	}
	return names
}

// forgetRegistered forgets what the faces registered under names made: the
// layouts, fonts and ellipsis widths of the styles that name one of them,
// and the layouts of styles that drew a glyph from a fallback font, which
// a face registered now may cover. The layouts of other styles still
// draw, as they would have. s.mu is held.
func (s *System) forgetRegistered(names []string) {
	// The system's families may hold the app's under their own names.
	s.families, s.listed = nil, false
	s.familiesGen++
	s.faces++
	if len(names) == 0 {
		// A font the file does not name, nor the app: nothing tells which
		// layouts it may change.
		s.gen++
		clear(s.fonts)
		s.clearLayouts()
		clear(s.marks)
		return
	}
	if s.registered == nil {
		s.registered = map[string]uint32{}
	}
	for _, name := range names {
		s.registered[strings.ToLower(name)] = uint32(s.faces)
	}
	for style := range s.fonts {
		if namedFamily(style.Family, names) {
			delete(s.fonts, style)
		}
	}
	for key := range s.marks {
		if namedFamily(key.style.Family, names) {
			delete(s.marks, key)
		}
	}
	for c := s.oldest; c != nil; {
		next := c.next
		if s.staleFont(&c.layout) {
			s.removeLayout(c)
		}
		c = next
	}
}

// fontStale reports whether a layout may draw differently since it was
// made, as a font was registered since (staleFont).
func (s *System) fontStale(l *Layout) bool {
	return l.faces != uint32(s.faces) && layoutFontStale(s, l)
}

// staleFont reports whether a layout may draw differently since it was
// made: a font was registered under a family it names, or a glyph of it
// drew with a fallback font, which one registered now may cover.
func (s *System) staleFont(l *Layout) bool {
	if l.faces == uint32(s.faces) {
		return false
	}
	if s.familyRegistered(l.Params.Style.Family, l.faces) {
		return true
	}
	spans := DecodeSpans(l.Params.Spans)
	for _, sp := range spans {
		if s.familyRegistered(sp.Family, l.faces) {
			return true
		}
	}
	return s.fellBack(l, l.Params, spans)
}

// familyRegistered reports whether a font was registered under a family
// that a comma-separated list names, since the system had registered
// faces fonts.
func (s *System) familyRegistered(family string, faces uint32) bool {
	if family == "" || len(s.registered) == 0 {
		return false
	}
	for name := range strings.SplitSeq(family, ",") {
		if at, ok := s.registered[strings.ToLower(strings.TrimSpace(name))]; ok && at > faces {
			return true
		}
	}
	return false
}

// namedFamily reports whether a comma-separated list of families names
// one of names.
func namedFamily(family string, names []string) bool {
	for name := range strings.SplitSeq(family, ",") {
		name = strings.TrimSpace(name)
		for _, n := range names {
			if name != "" && strings.EqualFold(name, n) {
				return true
			}
		}
	}
	return false
}

// A FontFamily is a font family text can use.
type FontFamily struct {
	Name string
	// Monospaced is whether its regular font gives every character the
	// same advance.
	Monospaced bool
	// Registered is whether the app registered it (RegisterFont).
	Registered bool
}

// FontFamilies lists the families text can use: the app's registered ones
// first, under the names it gave them, or their own when it gave none,
// then the system's, each once and sorted without regard to case. The
// system's are listed once, outside the lock, and kept until RegisterFont.
func (s *System) FontFamilies() []FontFamily {
	s.mu.Lock()
	s.takeAppFonts()
	app := s.engine().appFamilies()
	system, listed, gen := s.families, s.listed, s.familiesGen
	var list func() []FontFamily
	if !listed {
		list = s.eng.systemFamilies()
	}
	s.mu.Unlock()
	if !listed {
		if list != nil {
			system = list()
		}
		s.mu.Lock()
		if s.familiesGen == gen {
			s.families, s.listed = system, true
		}
		s.mu.Unlock()
	}
	seen := map[string]int{} // the index of each family, by lowercased name
	var out []FontFamily
	add := func(families []FontFamily, registered bool) {
		from := len(out)
		for _, f := range families {
			key := strings.ToLower(f.Name)
			i, ok := seen[key]
			switch {
			case f.Name == "":
			case !ok:
				f.Registered = registered
				seen[key] = len(out)
				out = append(out, f)
			case i >= from:
				// Fonts of one family, as its bold after its regular: it is
				// monospaced if one of them is.
				out[i].Monospaced = out[i].Monospaced || f.Monospaced
			}
		}
		slices.SortFunc(out[from:], func(a, b FontFamily) int {
			return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
		})
	}
	add(app, true)
	add(system, false)
	return out
}

// Preload starts the text engine and finds the system UI font, which the
// first layout otherwise waits for.
func (s *System) Preload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.font(Style{})
}

// forgetAll lets go of the fonts and what refers to them.
func (s *System) forgetAll(f fontForgetter) {
	s.gen++
	s.clearLayouts()
	clear(s.marks)
	clear(s.fonts)
	clear(s.glyphs)
	s.clearRetryGlyphs()
	clear(s.places)
	s.clearFastGlyphs()
	clear(s.runs)
	f.forgetFonts()
}

// Forget lets go of what the System can make again, as the system runs
// short of memory: layouts, fonts, glyphs, what the engine keeps of text
// shaped lately, and the glyph atlases, which shrink back to a new
// System's size, emptied in place for the windows still drawing with
// them, and grow again as they draw.
func (s *System) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetEngine()
	s.MaskAtlas.ResetTo(firstAtlasSize, firstAtlasSize)
	s.ColorAtlas.ResetTo(1, 1)
	s.forgetAtlased()
}

// Release lets go of all the System keeps for windows to draw with: what
// Forget lets go of, what the engine keeps of text shaped lately, and the
// glyph atlases, which start empty again, as a new System's, and grow
// again as windows draw. Package ui calls it once the app's last window
// closed (#3375): no window may draw with the System meanwhile. Layouts
// kept elsewhere keep their Fonts, which still lay out and draw.
func (s *System) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetEngine()
	s.resetAtlases()
}

// forgetEngine lets go of the fonts, layouts and glyphs, and of what the
// engine keeps of text shaped lately; s.mu is held.
func (s *System) forgetEngine() {
	if f, ok := s.eng.(fontForgetter); ok {
		s.forgetAll(f)
		f.releaseFonts()
	} else {
		s.gen++
		s.clearLayouts()
		clear(s.marks)
	}
	if k, ok := s.eng.(shapingKeeper); ok {
		k.releaseShaping()
	}
}

// EndFrame forgets layouts no frame used for a while. The ui package calls
// it after each frame.
func (s *System) EndFrame() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearRetryGlyphs()
	for k, f := range s.recent {
		// Windows take turns: a mask drawn again within a few frames is
		// probably drawn by every frame of its window.
		if s.frame-f >= 8 {
			delete(s.recent, k)
		}
	}
	s.frame++
	if k, ok := s.eng.(shapingKeeper); ok {
		k.endFrame()
	}
	f, ok := s.eng.(fontForgetter)
	if ok {
		f.releaseFonts()
	}
	if ok && f.fontCount() > maxFonts {
		// Fonts pile up with sizes, as with animated ones: let them all go,
		// with what refers to them. The atlas takes back the room of their
		// glyphs as it makes room; the next frame lays out and draws its
		// text anew. Layouts kept elsewhere keep their Fonts, which still
		// draw, and go once nothing refers to them.
		s.forgetAll(f)
		return
	}
	for s.oldest != nil && s.overLayoutBudget(0) {
		s.removeLayout(s.oldest)
	}
	for s.oldest != nil && uint32(s.frame)-s.oldest.used > 240 {
		s.removeLayout(s.oldest)
	}
}

// ReleaseShaping lets go of what the engine keeps of text shaped lately, for
// when a window goes idle: the next frames shape it again.
func (s *System) ReleaseShaping() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.eng.(shapingKeeper); ok {
		k.releaseShaping()
	}
}

// Layout shapes and wraps p.Text. The result is shared and must not be
// modified.
func (s *System) Layout(p Params) *Layout { return s.LayoutFrom(nil, p) }

// heightMeasurer is an optional fast path for text engines that keep whole-line
// shaping across widths (wrap_darwin.go), returning the line count and run font
// of text wrapped to width without allocating lines or glyphs.
type heightMeasurer interface {
	measureWrappedLines(text []rune, style Style, width float32, rtl, wholeWords bool) (lines int, runFont *Font, ok bool)
}

// MeasureHeight returns the height of p when it can be computed from l's cached
// whole-line shaping without allocating lines or glyph slices. Returns (0, false)
// when full LayoutFrom is needed.
func (s *System) MeasureHeight(l *Layout, p Params) (float32, bool) {
	if l == nil || p.Width <= 0 || p.NoWrap || p.MaxLines > 0 || p.Balance || p.Pretty || p.BreakAll || p.Indent > 0 || p.Spans != "" || p.After != "" ||
		p.TrimStart || p.TrimEnd {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	if c := s.findLayout(&p, hashParams(&p)); c != nil {
		s.useLayout(c)
		return c.layout.Height, true
	}
	if l.gen != uint32(s.gen) || s.fontStale(l) || l.Params.Text != p.Text || len(l.Runes) == 0 {
		return 0, false
	}
	hm, ok := s.engine().(heightMeasurer)
	if !ok {
		return 0, false
	}
	st := p.Style
	if st.Lang == "" {
		st.Lang = s.lang
	}
	lines, runFont, ok := hm.measureWrappedLines(l.Runes, st, p.Width, p.RTL, p.NoBreakWords)
	if !ok || lines <= 0 {
		return 0, false
	}
	m := metricsOf(s.font(p.Style), p.Style)
	ascent, descent := m.ascent, m.descent
	if runFont != nil {
		ascent = max(ascent, runFont.Ascent)
		descent = max(descent, runFont.Descent)
	}
	lh := max(m.lineHeight, ascent+descent)
	if p.Style.ExactLineHeight && p.Style.LineHeight > 0 {
		lh = m.lineHeight
	}
	var y float32
	for range lines {
		y += lh
	}
	return y, true
}

// LayoutInto lays out p into dst, reusing dst's Runes, Lines and glyphBuf
// backing storage without inserting into the shared layout cache. dst must be
// owned exclusively by the caller (not returned by Layout or LayoutFrom).
func (s *System) LayoutInto(dst *Layout, p Params) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	reuseRunes := dst.gen == uint32(s.gen) && dst.Params.Text == p.Text && len(dst.Runes) > 0
	if !reuseRunes {
		dst.Runes = dst.Runes[:0]
		for _, r := range p.Text {
			dst.Runes = append(dst.Runes, r)
		}
	}
	dst.Params = p
	dst.Width, dst.Height = 0, 0
	ex := dst.getExtra()
	ex.boundaries = nil
	ex.caretPadding = nil
	dst.Truncated = false
	dst.owned = true
	dst.gen = uint32(s.gen)
	dst.Lines = dst.Lines[:0]
	ex.glyphBuf = ex.glyphBuf[:0]
	s.populateLayout(dst, p, dst.Runes, &ex.glyphBuf)
}

// LayoutFrom lays out p as Layout does, from l, if not nil, a layout of the
// same text at another width, as a box growing or shrinking lays its text
// out at each width: where l wraps none of its lines and fits p's width, p
// lays out alike, its lines aligned anew, rather than shaped again; at the
// left of their box, it shares them. So does the text's layout without a
// width, once made.
func (s *System) LayoutFrom(l *Layout, p Params) *Layout {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	h := hashParams(&p)
	if c := s.findLayout(&p, h); c != nil {
		s.useLayout(c)
		return &c.layout
	}
	if l != nil && l.owned {
		l = nil
	}
	prev := l
	if l == nil || l.gen != uint32(s.gen) || s.fontStale(l) || !alike(l, p) {
		l = nil
		if p.Width > 0 {
			up := unwrappedParams(p)
			if u := s.findLayout(&up, hashParams(&up)); u != nil && alike(&u.layout, p) {
				s.useLayout(u)
				l = &u.layout
			}
		}
	}
	var c *cached
	if l != nil {
		c = &cached{layout: *l, bytes: int32(unsafe.Sizeof(cached{}))}
		c.layout.Params.Width, c.layout.Params.Justify, c.layout.Params.Balance, c.layout.Params.Pretty, c.layout.Params.BreakAll = p.Width, p.Justify, p.Balance, p.Pretty, p.BreakAll
		c.bytes += int32(realign(&c.layout, l))
	} else {
		// A short label may be a slice of a large document. Cache owned
		// strings so the memory estimate reflects what those parameters
		// keep alive; reuse already-owned strings and runes from prev when
		// only wrapping parameters changed.
		var reuseRunes []rune
		if prev != nil && prev.gen == uint32(s.gen) && prev.Params.Text == p.Text {
			p.Text = prev.Params.Text
			reuseRunes = prev.Runes
		} else {
			p.Text = strings.Clone(p.Text)
		}
		cloneParams(prev, &p)
		c = s.layoutWithRunes(p, reuseRunes, prev)
		c.bytes = int32(layoutBytes(c))
	}
	c.layout.gen, c.layout.faces = uint32(s.gen), uint32(s.faces)
	// A large paragraph is kept only where it fits next to the layouts
	// recent frames used: evicting those for it would have the ordinary
	// labels and lines of other windows laid out again. Otherwise it still
	// lays out correctly, every time.
	cb := int(c.bytes)
	if cb <= maxLayoutBytes || cb <= maxLargeLayoutBytes && s.roomBesideLive(cb) {
		for s.oldest != nil && (s.overLayoutBudget(cb) || s.layoutCount >= maxLayouts) {
			s.removeLayout(s.oldest)
		}
		s.putLayout(c, h)
		s.layoutBytes += cb
		s.useLayout(c)
	}
	return &c.layout
}

// alike reports whether p lays out as l, of the same text, but for where
// its alignment puts its lines (realign): l wraps none of them, MaxLines
// cuts none, and they fit p's width, or p does not wrap them.
func alike(l *Layout, p Params) bool {
	q := l.Params
	if q.MaxLines > 0 || unwrappedParams(q) != unwrappedParams(p) || !p.NoWrap && p.Width > 0 && l.Width > p.Width {
		return false
	}
	for _, line := range l.Lines {
		if line.End < len(l.Runes) && l.Runes[line.End] != '\n' {
			return false // wrapped
		}
	}
	return true
}

// realign moves the lines of n, a copy of l laid out at another width, as
// their alignment puts them in their box at that width, copying those it
// moves, and returns how many bytes it copied.
func realign(n, l *Layout) int {
	box := func(p Params) float32 {
		if p.Width > 0 {
			return p.Width
		}
		return l.Width
	}
	from, to := box(l.Params), box(n.Params)
	if from == to {
		return 0
	}
	bytes := 0
	for i := range l.Lines {
		d := alignedAt(l, i, n.Params, to) - alignedAt(l, i, l.Params, from)
		if d == 0 {
			continue
		}
		if bytes == 0 {
			n.Lines = slices.Clone(l.Lines)
			bytes = len(n.Lines) * int(unsafe.Sizeof(Line{}))
		}
		line := &n.Lines[i]
		line.X += d
		line.Glyphs = slices.Clone(line.Glyphs)
		for j := range line.Glyphs {
			line.Glyphs[j].X += d
		}
		// Its carets and stops, laid out where it was, are found anew.
		line.caret = nil
		bytes += len(line.Glyphs) * int(unsafe.Sizeof(Glyph{}))
	}
	return bytes
}

// alignedAt returns how far right of its box's left line i of l is, laid
// out with p in a box as wide as box, as layout aligns it.
func alignedAt(l *Layout, i int, p Params, box float32) float32 {
	line := &l.Lines[i]
	lo, hi := float32(0), box
	if indent := max(p.Indent, 0); i == 0 {
		if line.RTL {
			hi -= indent
		} else {
			lo += indent
		}
	}
	align := p.Align
	if line.RTL {
		switch align {
		case Start:
			align = End
		case End:
			align = Start
		}
	}
	switch align {
	case Center:
		return lo + (hi-lo-line.Width)/2
	case End, Right:
		return hi - line.Width
	}
	return lo
}

func cloneParams(prev *Layout, p *Params) {
	dst := [6]*string{&p.Spans, &p.After, &p.Ellipsis, &p.Style.Family, &p.Style.Features, &p.Style.Lang}
	var src [6]string
	if prev != nil {
		q := &prev.Params
		src = [6]string{q.Spans, q.After, q.Ellipsis, q.Style.Family, q.Style.Features, q.Style.Lang}
	}
	for i, sp := range dst {
		if *sp == "" {
			continue
		}
		if prev != nil && *sp == src[i] {
			*sp = src[i]
		} else {
			*sp = strings.Clone(*sp)
		}
	}
}

// unwrappedParams returns p without a width.
func unwrappedParams(p Params) Params {
	p.Width, p.Justify, p.Balance, p.Pretty, p.BreakAll = 0, false, false, false, false
	return p
}

// The memory estimate includes text, shaped glyphs and room for lazy caret
// geometry. A count limit also bounds the map for many very short labels.
// A layout above maxLayoutBytes is kept, up to maxLargeLayoutBytes, only
// within the live budget beside the layouts recent frames used.
const (
	liveLayoutFrames    = 2
	maxLiveLayoutBytes  = 64 << 20
	maxLayoutBytes      = 8 << 20
	maxLargeLayoutBytes = maxLiveLayoutBytes / 2
	maxLayouts          = 2048
)

// roomBesideLive tells whether n more bytes fit within the live budget by
// evicting only layouts no frame used within liveLayoutFrames. The list
// is in order of use, so those are the oldest.
func (s *System) roomBesideLive(n int) bool {
	free, count := maxLiveLayoutBytes-s.layoutBytes, s.layoutCount
	for c := s.oldest; free < n || count >= maxLayouts; c = c.next {
		if c == nil || uint32(s.frame)-c.used < liveLayoutFrames {
			return false
		}
		free, count = free+int(c.bytes), count-1
	}
	return true
}

// Above the ordinary budget, keep layouts used within a few global frames:
// otherwise sequential reuse of a larger working set evicts each layout just
// before its next use. The hard cap and entry limit still apply to live text.
// EndFrame also trims excess once later frames stop using it; no timer runs
// while all windows are idle.
func (s *System) overLayoutBudget(n int) bool {
	return s.layoutBytes+n > maxLiveLayoutBytes ||
		s.layoutBytes+n > maxLayoutBytes && s.oldest != nil && uint32(s.frame)-s.oldest.used >= liveLayoutFrames
}

func layoutBytes(c *cached) int {
	l, p := &c.layout, c.layout.Params
	n := int(unsafe.Sizeof(*c)) + len(p.Text) + len(p.Spans) + len(p.After) + len(p.Ellipsis) + len(p.Style.Family) + len(p.Style.Features) + len(p.Style.Lang)
	n += cap(l.Runes) * int(unsafe.Sizeof(rune(0)))
	if cap(l.Lines) > 1 {
		n += cap(l.Lines) * int(unsafe.Sizeof(Line{}))
	}
	// Selection can create boundaries, caret positions and visual stops
	// after insertion; reserve their room before caching the layout.
	n += (len(l.Runes) + 1) * int(unsafe.Sizeof(int(0)))
	for _, line := range l.Lines {
		n += cap(line.Glyphs) * int(unsafe.Sizeof(Glyph{}))
		n += (line.End - line.Start + 1) * 2 * int(unsafe.Sizeof(float32(0))+unsafe.Sizeof(caretStop{}))
	}
	return n
}

func (s *System) unlinkLayout(c *cached) {
	if c.prev != nil {
		c.prev.next = c.next
	} else {
		s.oldest = c.next
	}
	if c.next != nil {
		c.next.prev = c.prev
	} else {
		s.newest = c.prev
	}
	// Returned layouts may outlive the cache. Do not let them retain it.
	c.prev, c.next = nil, nil
}

func (s *System) useLayout(c *cached) {
	c.used = uint32(s.frame)
	if s.newest == c {
		return
	}
	if c.prev != nil || c.next != nil || s.oldest == c {
		s.unlinkLayout(c)
	}
	c.prev = s.newest
	if s.newest != nil {
		s.newest.next = c
	} else {
		s.oldest = c
	}
	s.newest = c
}

func (s *System) removeLayout(c *cached) {
	s.unlinkLayout(c)
	head := s.layouts[c.hash]
	if head == c {
		if c.same == nil {
			delete(s.layouts, c.hash)
		} else {
			s.layouts[c.hash] = c.same
		}
	} else {
		for prev := head; prev != nil; prev = prev.same {
			if prev.same == c {
				prev.same = c.same
				break
			}
		}
	}
	c.same = nil
	s.layoutCount--
	s.layoutBytes -= int(c.bytes)
}

func (s *System) clearLayouts() {
	for s.oldest != nil {
		c := s.oldest
		s.unlinkLayout(c)
		c.same = nil
	}
	clear(s.layouts)
	s.layoutCount = 0
	s.layoutBytes = 0
}

// LayoutsMade returns how many layouts the system has made, those Layout
// found in its cache left out.
func (s *System) LayoutsMade() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.made
}

// Generation returns a number that changes whenever the system forgets
// its layouts, as it lets go of its fonts (EndFrame) or takes other ones:
// the layouts it returned before are then to be made anew. Until then they
// still draw, with the fonts they were made with.
//
// A font registered (RegisterFont) forgets the layouts of the styles that
// name its family alone, and those of styles that fell back for a glyph,
// which FontGeneration counts: the layouts it returned for other styles
// still draw, as they would have.
//
// A System New made takes the app's fonts registered since it last
// looked first, as its next layout would: a frame that reads the
// generation as it starts then lays out with the generation its layouts
// have, rather than one its first layout changes.
func (s *System) Generation() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	return s.gen
}

// FontGeneration returns how many fonts were registered in the system, as
// RegisterFont registers one and a System New made takes the app's
// (RegisterAppFont): as it changes, the layouts of the styles that name
// the families the fonts came under are made anew, which Generation does
// not count, as the layouts of other styles still draw.
func (s *System) FontGeneration() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.faces
}

// Shape lays out p.Text as Layout does, but caches nothing, for text that
// its caller keeps or rarely draws twice. The result belongs to the
// caller.
func (s *System) Shape(p Params) *Layout {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	c := s.layout(p)
	c.layout.gen = uint32(s.gen)
	return &c.layout
}

// Metrics returns the ascent, descent and default line height of a style.
func (s *System) Metrics(style Style) (ascent, descent, lineHeight float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	m := metricsOf(s.font(style), style)
	return m.ascent, m.descent, m.lineHeight
}

// Heights returns how high a flat capital letter (H) and a lowercase x
// of a style's font reach above the baseline, in DIPs: the font's own
// when its engine knows them, else estimates.
func (s *System) Heights(style Style) (capHeight, xHeight float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.takeAppFonts()
	return fontHeights(s.font(style), style)
}

// fontHeights returns a font's cap height and x-height, or where its
// engine doesn't know them, those of a typical Latin font: capitals
// 0.7 of an em high, an x half an em.
func fontHeights(f *Font, style Style) (capHeight, xHeight float32) {
	if f != nil {
		capHeight, xHeight = f.CapHeight, f.XHeight
	}
	size := style.FontSize()
	if capHeight <= 0 {
		capHeight = size * 0.7
	}
	if xHeight <= 0 {
		xHeight = size * 0.5
	}
	return capHeight, xHeight
}

// font returns the font of a style.
func (s *System) font(style Style) *Font {
	key := Style{Family: style.Family, Size: style.FontSize(), Weight: style.weight(), Italic: style.Italic}
	if f, ok := s.fonts[key]; ok {
		return f
	}
	f := s.engine().font(key)
	if len(s.fonts) >= 1024 {
		clear(s.fonts)
	}
	s.fonts[key] = f
	return f
}

// UnderlineMetrics returns how far below the baseline the font of rune
// from in l places its underline and how thick it draws it, in DIPs.
// ok is false when the font does not carry underline metrics.
func (s *System) UnderlineMetrics(l *Layout, from int) (below, thick float32, ok bool) {
	if s == nil || l == nil {
		return 0, 0, false
	}
	style := l.Params.Style
	if l.Params.Spans != "" {
		for _, sp := range DecodeSpans(l.Params.Spans) {
			if from < sp.End {
				style = sp.style(style)
				break
			}
		}
	}
	s.mu.Lock()
	f := s.font(style)
	s.mu.Unlock()
	if f == nil || f.underlineThick <= 0 {
		return 0, 0, false
	}
	return -f.underlineTop, f.underlineThick, true
}

// lineMetrics are the vertical metrics of a style's lines.
type lineMetrics struct {
	ascent, descent, lineHeight float32
}

func metricsOf(f *Font, style Style) lineMetrics {
	size := style.FontSize()
	m := lineMetrics{ascent: size * 0.8, descent: size * 0.2}
	gap := float32(0)
	if f != nil && f.Ascent > 0 {
		m.ascent, m.descent, gap = f.Ascent, f.Descent, max(f.LineGap, 0)
	}
	m.lineHeight = m.ascent + m.descent + gap
	if style.LineHeight > 0 {
		m.lineHeight = style.LineHeight * size
	}
	return m
}

func (s *System) layout(p Params) *cached {
	return s.layoutWithRunes(p, nil, nil)
}

func (s *System) layoutWithRunes(p Params, runes []rune, prev *Layout) *cached {
	if runes == nil {
		runes = []rune(p.Text)
	}
	c := &cached{layout: Layout{Params: p, Runes: runes}}
	l := &c.layout
	l.Lines = c.line[:0]
	if runtime.GOOS == "windows" && prev != nil && prev.gen == uint32(s.gen) {
		if keep := stableLines(prev, p, runes); keep > 0 {
			l.Lines = make([]Line, keep, len(prev.Lines)+1)
			copy(l.Lines, prev.Lines[:keep])
			for i := range l.Lines {
				l.Lines[i].caret = nil
			}
		}
	}
	s.populateLayout(l, p, runes, nil)
	return c
}

// stableLines keeps whole lines before the last two in an appended
// paragraph. Restart only at a word boundary or between Han characters.
// Leave contextual scripts, multiple styles and paragraph-wide wrapping
// to the normal full layout.
func stableLines(prev *Layout, p Params, runes []rune) int {
	q := prev.Params
	if len(prev.Lines) < 5 || len(q.Text) >= len(p.Text) || p.Width <= 0 || p.NoWrap || p.RTL ||
		p.MaxLines != 0 || p.Indent != 0 || p.Align != Start || p.Justify || p.Pretty ||
		p.Balance || p.BreakAll || p.After != "" || !strings.HasPrefix(p.Text, q.Text) {
		return 0
	}
	a, b := DecodeSpans(q.Spans), DecodeSpans(p.Spans)
	if len(a) != 1 || len(b) != 1 || a[0].End != len(prev.Runes) ||
		b[0].End != len(runes) || a[0].ObjectWidth != 0 || padded(a) {
		return 0
	}
	a[0].End = b[0].End
	q.Text, q.Spans = p.Text, p.Spans
	if a[0] != b[0] || q != p {
		return 0
	}
	han := func(r rune) bool { return r >= 0x4e00 && r <= 0x9fff }
	// Mixed paragraphs have shorter shaping runs. Reserve reuse for
	// long ones and restart inside a Han run to retain script context.
	const minMixedRunes = 2048
	var latin, chinese bool
	for _, r := range runes {
		switch {
		case han(r), strings.ContainsRune("，。！？、：；", r):
			chinese = true
		case r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
			latin = true
		case r < ' ' || r > '~':
			return 0
		}
		if latin && chinese && len(prev.Runes) < minMixedRunes {
			return 0
		}
	}
	for i := len(prev.Lines) - 2; i > 0; i-- {
		at := prev.Lines[i].Start
		if at <= 0 || at >= len(prev.Runes) || prev.Lines[i-1].End != at {
			continue
		}
		if (!latin || !chinese) && runes[at-1] == ' ' || han(runes[at-1]) && han(runes[at]) {
			return i
		}
	}
	return 0
}

// populateLayout lays out p into l. A font whose OpenType features
// substitute .notdef (glyph 0) for characters it has, as the tnum of some
// converted fonts does for digits, lays out without those features.
func (s *System) populateLayout(l *Layout, p Params, runes []rune, glyphBuf *[]Glyph) {
	s.made++
	spans := DecodeSpans(p.Spans)
	s.populateLayoutOnce(l, p, spans, runes, glyphBuf)
	if p.Style.Features == "" && !spansHaveFeatures(spans) {
		return
	}
	n := missingGlyphs(l)
	if n == 0 {
		return
	}
	plain, plainSpans, changed := dropBrokenFeatures(l, p, spans)
	if !changed {
		return
	}
	alt := Layout{Params: plain, Runes: runes}
	s.populateLayoutOnce(&alt, plain, plainSpans, runes, nil)
	if missingGlyphs(&alt) < n {
		l.Lines = append(l.Lines[:0], alt.Lines...)
		l.Width, l.Height, l.Truncated, l.faces = alt.Width, alt.Height, alt.Truncated, alt.faces
	}
}

func spansHaveFeatures(spans []Span) bool {
	for i := range spans {
		if spans[i].Features != "" {
			return true
		}
	}
	return false
}

// missingGlyphs counts the shaped glyphs of l that are .notdef (glyph 0).
func missingGlyphs(l *Layout) int {
	n := 0
	for i := range l.Lines {
		for j := range l.Lines[i].Glyphs {
			if g := &l.Lines[i].Glyphs[j]; !g.Object && g.ID == 0 && g.Font != nil {
				n++
			}
		}
	}
	return n
}

// dropBrokenFeatures clears the OpenType features that could have produced
// l's .notdef glyphs: p.Style.Features and the Features of any span holding
// a .notdef glyph (or all spans when an ellipsis mark is .notdef).
func dropBrokenFeatures(l *Layout, p Params, spans []Span) (Params, []Span, bool) {
	plain, plainSpans := p, spans
	changed := false
	clearAllSpans := func() {
		if !spansHaveFeatures(plainSpans) {
			return
		}
		if len(plainSpans) > 0 && &plainSpans[0] == &spans[0] {
			plainSpans = slices.Clone(spans)
		}
		for i := range plainSpans {
			if plainSpans[i].Features != "" {
				plainSpans[i].Features = ""
				changed = true
			}
		}
	}
	for i := range l.Lines {
		for j := range l.Lines[i].Glyphs {
			g := &l.Lines[i].Glyphs[j]
			if g.Object || g.ID != 0 || g.Font == nil {
				continue
			}
			if g.Runes == 0 || g.Cluster < 0 {
				if plain.Style.Features != "" {
					plain.Style.Features = ""
					changed = true
				}
				clearAllSpans()
				return plain, plainSpans, changed
			}
			if plain.Style.Features != "" {
				plain.Style.Features = ""
				changed = true
			}
			if len(spans) > 0 {
				if k := spanIndex(spans, g.Cluster); k < len(spans) && plainSpans[k].Features != "" {
					if &plainSpans[0] == &spans[0] {
						plainSpans = slices.Clone(spans)
					}
					plainSpans[k].Features = ""
					changed = true
				}
			}
		}
	}
	return plain, plainSpans, changed
}

func (s *System) populateLayoutOnce(l *Layout, p Params, spans []Span, runes []rune, glyphBuf *[]Glyph) {
	s.engine().resetScratch()
	m := metricsOf(s.font(p.Style), p.Style)
	// The layout keeps its parameters as they came; the engine shapes in
	// the system's language where they name none.
	if p.Style.Lang == "" {
		p.Style.Lang = s.lang
	}
	if p.Style.TabSize > 0 && s.tabs != nil && strings.ContainsRune(p.Text, '\t') {
		p.Style.tabStop = s.tabs(s, p.Style)
	}
	y := float32(0)
	// goesOn is set when the text's last line ends as wrapped before
	// p.After.
	goesOn := false
	start := 0
	if n := len(l.Lines); n > 0 {
		last := l.Lines[n-1]
		start, y = last.End, last.Y+last.Height
	}
	for start <= len(runes) {
		end := start
		for end < len(runes) && runes[end] != '\n' {
			end++
		}
		maxLines := 0
		if p.MaxLines > 0 {
			maxLines = p.MaxLines - len(l.Lines)
		}
		var truncated bool
		var after []rune
		if end == len(runes) && p.After != "" && p.MaxLines <= 0 && !p.Balance && !p.Pretty {
			after = []rune(p.After)
		}
		l.Lines, truncated, goesOn = s.paragraph(l.Lines, p, spans, runes, start, end, maxLines, end < len(runes), after, m, &y, glyphBuf)
		if truncated {
			l.Truncated = true
			break
		}
		start = end + 1
	}
	indent := max(p.Indent, 0)
	for i, line := range l.Lines {
		if i == 0 {
			line.Width += indent
		}
		l.Width = max(l.Width, line.Width)
	}
	l.Height = y
	if (p.TrimStart || p.TrimEnd) && s.trim != nil && len(l.Lines) > 0 {
		s.trim(s, l, p, m)
	}
	// Align each line within the wrap width, or the longest line, the
	// first beside its indent.
	box := l.Width
	if p.Width > 0 {
		box = p.Width
	}
	justify, justified := p.Justify && p.Width > 0 && !p.NoWrap && s.justify != nil, false
	for i := range l.Lines {
		line := &l.Lines[i]
		lo, hi := float32(0), box
		if i == 0 {
			if line.RTL {
				hi -= indent
			} else {
				lo += indent
			}
		}
		align := p.Align
		if line.RTL {
			switch align {
			case Start:
				align = End
			case End:
				align = Start
			}
		}
		var dx float32
		// The last line of a paragraph, and a line an ellipsis ends, keep
		// the alignment.
		last := line.End == len(runes) && !goesOn || line.End < len(runes) && runes[line.End] == '\n' || l.Truncated && i == len(l.Lines)-1
		if justify && !last {
			if left, ok := s.justify(line, runes, hi-lo); ok {
				// Its words fill the room, whatever its whitespace's end.
				align, lo, justified = Left, lo-left, true
			}
		}
		switch align {
		case Center:
			dx = lo + (hi-lo-line.Width)/2
		case End, Right:
			dx = hi - line.Width
		default:
			dx = lo
		}
		if dx != 0 {
			line.X += dx
			for j := range line.Glyphs {
				line.Glyphs[j].X += dx
			}
		}
	}
	if justified {
		// The lines stretched are as wide as the width, or wider by the
		// whitespace they keep.
		for i, line := range l.Lines {
			if i == 0 {
				line.Width += indent
			}
			l.Width = max(l.Width, line.Width)
		}
	}
	l.faces = uint32(s.faces)
}

// fellBack reports whether a glyph of l drew with a font that p's style
// and its spans do not name, which the system's text stack fell back to
// for a glyph the named ones lack: a font registered later may cover it.
func (s *System) fellBack(l *Layout, p Params, spans []Span) bool {
	named := []*Font{s.font(p.Style)}
	for _, sp := range spans {
		if st := sp.style(p.Style); st != p.Style {
			named = append(named, s.font(st))
		}
	}
	same := func(a, b *Font) bool { return a == b }
	if fk, ok := s.engine().(faceKeyer); ok {
		// An engine may make another Font of the same face for a run
		// than for the style, as Pango does for a context of its own.
		same = func(a, b *Font) bool {
			if a == b {
				return true
			}
			if a == nil || b == nil {
				return false
			}
			ka := fk.faceKey(a)
			return ka != 0 && ka == fk.faceKey(b)
		}
	}
	var last *Font
	for _, line := range l.Lines {
		for i := range line.Glyphs {
			f := line.Glyphs[i].Font
			if f == nil || f == last {
				continue
			}
			if !slices.ContainsFunc(named, func(n *Font) bool { return same(n, f) }) {
				return true
			}
			last = f
		}
	}
	return false
}

// faceKeyer is a text engine that tells the face a Font draws with, the
// same for every Font of it it makes, or 0 when it cannot tell.
type faceKeyer interface {
	faceKey(f *Font) uintptr
}

// tabStop returns the distance between the tab stops of a style, TabSize
// spaces of its font.
func (s *System) tabStop(style Style) float32 {
	n := style.TabSize
	style.TabSize, style.tabStop = 0, 0
	key := markKey{style: style, space: true}
	space, ok := s.marks[key]
	if !ok {
		for _, l := range s.engine().shape([]rune{' '}, style, nil, 0, false, false) {
			space += advance(l)
		}
		if len(s.marks) >= 256 {
			clear(s.marks)
		}
		s.marks[key] = space
	}
	if space <= 0 {
		space = style.FontSize() / 4
	}
	return space * n
}

// paragraph lays out runes[start:end], a paragraph without newlines, in at
// most maxLines lines (0 is unlimited) from *y down, appends them to out,
// and moves *y past it. It reports whether it cut the text, which
// continues after the paragraph when continues is set. after, when not
// empty, follows the paragraph's text (Params.After); it reports whether
// the lines ended as wrapped before it.
func (s *System) paragraph(out []Line, p Params, spans []Span, runes []rune, start, end, maxLines int, continues bool, after []rune, m lineMetrics, y *float32, glyphBuf *[]Glyph) (_ []Line, truncated, wrapped bool) {
	text := runes[start:end]
	// A carriage return before the newline is part of it.
	if n := len(text); n > 0 && text[n-1] == '\r' {
		text = text[:n-1]
	}
	rtl := isRTL(text, p.RTL)
	all := spans
	spans = spansIn(spans, start, start+len(text))
	var hy *hyphens
	if slices.Contains(text, softHyphen) {
		hy = &hyphens{e: s.engine(), style: p.Style, spans: spans}
	}
	var shaped []shapedLine
	indent := float32(0)
	if start == 0 {
		indent = max(p.Indent, 0)
	}
	// hyText is the text hy places the hyphens of soft hyphens in: with
	// after, whose lines break before it.
	hyText := text
	width := max(p.Width, 0)
	if p.NoWrap {
		width = 0
	}
	if len(text) > 0 && len(after) > 0 && width > 0 {
		// The lines of the text with after, up to after, if the last
		// ends where after starts.
		full := slices.Concat(text, after)
		fullSpans := spansIn(all, start, start+len(full))
		var fhy *hyphens
		if slices.Contains(full, softHyphen) {
			fhy = &hyphens{e: s.engine(), style: p.Style, spans: fullSpans}
		}
		lines := s.breakLines(full, p.Style, fullSpans, width, indent, rtl, p.NoBreakWords, p.BreakAll, fhy)
		k := 0
		for k < len(lines) && lines[k].start < len(text) {
			k++
		}
		if k > 0 && lines[k-1].end == len(text) {
			shaped, hy, hyText, wrapped = lines[:k], fhy, full, true
		}
	}
	if len(text) > 0 && !wrapped {
		shaped = s.breakLines(text, p.Style, spans, width, indent, rtl, p.NoBreakWords, p.BreakAll, hy)
		if p.Balance && width > 0 && len(shaped) > 1 && !(maxLines > 0 && len(shaped) > maxLines) {
			shaped = s.balance(text, p, spans, width, indent, rtl, hy, shaped)
		} else if p.Pretty && s.pretty != nil && width > 0 && len(shaped) > 1 && !(maxLines > 0 && len(shaped) > maxLines) {
			shaped = s.pretty(s, text, p, spans, width, indent, rtl, hy, shaped)
		}
	}
	if len(shaped) == 0 {
		shaped = []shapedLine{{end: len(text)}}
	}
	// A paragraph ending with a line separator has an empty line after it:
	// the break moves the pen to a line of its own, which an editor shows
	// with the caret on it. Engines that already end the paragraph with an
	// empty line report one that starts at the text's end.
	if len(text) > 0 && text[len(text)-1] == '\u2028' && shaped[len(shaped)-1].start < len(text) && !wrapped {
		shaped = append(shaped, shapedLine{start: len(text), end: len(text)})
	}
	if maxLines > 0 {
		overflows := len(shaped) > maxLines || len(shaped) == maxLines && continues
		if !overflows && len(shaped) == maxLines && p.Width > 0 && !p.NoWrap {
			limit := p.Width
			if shaped[maxLines-1].start == 0 {
				limit -= indent
			}
			w, pad := linePaddedWidth(shaped[maxLines-1], text, spans, rtl, p.KeepSpaces)
			overflows = w+pad > 0 && w+pad > limit+1e-3
		}
		if overflows {
			from, width := shaped[maxLines-1].start, p.Width
			if from == 0 && width > 0 {
				// The first line, beside its indent.
				width -= indent
			}
			var last shapedLine
			if p.Width > 0 && width <= 0 {
				last = shapedLine{start: from, end: from, mark: from}
			} else {
				last = s.ellipsize(text, spans, from, p, width, rtl)
			}
			shaped = append(shaped[:maxLines-1], last)
			truncated = true
		}
	}
	if hy != nil {
		for k := range shaped {
			broken := !truncated || k < len(shaped)-1
			shaped[k] = hy.place(shaped[k], hyText, broken && softBreak(shaped[k], hyText) >= 0, rtl)
		}
	}
	// The glyphs of the lines share one allocation.
	n := 0
	for _, sl := range shaped {
		n += glyphCount(sl)
	}
	var room []Glyph
	if n > 0 {
		if glyphBuf != nil {
			base := len(*glyphBuf)
			if cap(*glyphBuf) < base+n {
				if base == 0 {
					*glyphBuf = make([]Glyph, n)
					room = *glyphBuf
				} else {
					room = make([]Glyph, n)
				}
			} else {
				*glyphBuf = (*glyphBuf)[:base+n]
				room = (*glyphBuf)[base : base+n]
			}
		} else {
			room = make([]Glyph, n)
		}
	}
	first := len(out)
	pads := padded(spans)
	for _, sl := range shaped {
		k := glyphCount(sl)
		out = append(out, line(p, text, sl, start, rtl, m, y, room[:0:k], &s.starts, spans))
		if pads {
			padLine(&out[len(out)-1], spans, start)
		}
		room = room[k:]
	}
	lines := out[first:]
	// Runes between lines, if an engine left any out, belong to the line
	// before.
	for i := 0; i < len(lines)-1; i++ {
		lines[i].End = max(lines[i].End, lines[i+1].Start)
	}
	if !truncated {
		lines[len(lines)-1].End = end
	}
	return out, truncated, wrapped
}

// balanceStep is how close to the narrowest width keeping a paragraph's
// lines as many balance finds it, in DIPs.
const balanceStep = 0.25

// balance returns the lines of text, which shaped holds wrapped at width,
// wrapped at the narrowest width that keeps them as many, found by
// bisection: about ten layouts of the paragraph, once, as its layout is
// kept (Params.Balance).
func (s *System) balance(text []rune, p Params, spans []Span, width, indent float32, rtl bool, hy *hyphens, shaped []shapedLine) []shapedLine {
	n := len(shaped)
	// The lines hold all the glyphs, whose advances, but for those of
	// the whitespace ending lines, take no more room than n lines do.
	total := float32(0)
	for _, sl := range shaped {
		for _, run := range sl.runs {
			for _, g := range run.glyphs {
				total += g.Advance
			}
		}
	}
	lo, hi := min(total/float32(n)/2, width), width
	for hi-lo > balanceStep {
		mid := (lo + hi) / 2
		lines := s.breakLines(text, p.Style, spans, mid, indent, rtl, p.NoBreakWords, p.BreakAll, hy)
		if len(lines) <= n {
			hi, shaped = mid, lines
		} else {
			lo = mid
		}
	}
	return shaped
}

// prettyLines returns the lines of text, which shaped holds wrapped at width,
// with the last holding more than one word where the line before can give
// it one: those two lines wrapped again at the widest width at which the
// last holds more, found by bisection, as for balance, as long as they
// stay two; the lines before them stay as they are (Params.Pretty).
func (s *System) prettyLines(text []rune, p Params, spans []Span, width, indent float32, rtl bool, hy *hyphens, shaped []shapedLine) []shapedLine {
	n := len(shaped)
	if lineWords(text, shaped[n-1]) > 1 {
		return shaped
	}
	from := shaped[n-2].start
	if n > 2 {
		indent = 0 // only the first line is indented
	}
	rest, restSpans := text[from:], spansIn(spans, from, len(text))
	var restHy *hyphens
	if hy != nil {
		restHy = &hyphens{e: hy.e, style: hy.style, spans: restSpans}
	}
	// Narrower, the line before gives the last its words, until the two
	// take three lines: the widest width at which either happened.
	var best []shapedLine
	lo, hi := float32(1), width
	for hi-lo > balanceStep {
		mid := (lo + hi) / 2
		lines := s.breakLines(rest, p.Style, restSpans, mid, indent, rtl, p.NoBreakWords, p.BreakAll, restHy)
		if len(lines) == 0 {
			break
		}
		if len(lines) > 2 || lineWords(rest, lines[len(lines)-1]) > 1 {
			lo, best = mid, lines
		} else {
			hi = mid
		}
	}
	if len(best) != 2 || best[1].start == 0 || !hangs(rest[best[1].start-1]) {
		// The line before has no word to spare, only a part of one.
		return shaped
	}
	offsetLines(best, from)
	return append(shaped[:n-2:n-2], best...)
}

// lineWords returns how many words the line sl of text holds, up to two: its
// runs of runes between whitespace, the whitespace ending it left out.
func lineWords(text []rune, sl shapedLine) int {
	n, in := 0, false
	for _, r := range text[sl.start:min(sl.end, len(text))] {
		switch {
		case hangs(r):
			in = false
		case !in:
			in, n = true, n+1
			if n > 1 {
				return n
			}
		}
	}
	return n
}

// hangs reports whether r, ending a line, takes no room in it: any
// whitespace but a no-break space, which CSS neither collapses nor hangs.
func hangs(r rune) bool { return unicode.IsSpace(r) && r != '\u00a0' }

// glyphCount returns how many glyphs a shaped line has.
func glyphCount(sl shapedLine) int {
	n := 0
	for _, run := range sl.runs {
		n += len(run.glyphs)
	}
	return n
}

// line positions a line of the paragraph text, which starts at rune
// offset of the layout, with its top at *y, and moves *y past it. Its
// glyphs go to room, which has room for those of sl; buf is a buffer.
func line(p Params, text []rune, sl shapedLine, offset int, rtl bool, m lineMetrics, y *float32, room []Glyph, buf *[]int, spans []Span) Line {
	line := Line{Start: offset + sl.start, End: offset + sl.end, RTL: rtl, Ascent: m.ascent, Descent: m.descent}
	if cap(room) > 0 {
		line.Glyphs = room
	}
	// Whitespace ending a line takes no room, unless kept.
	trim := sl.end
	if !p.KeepSpaces {
		for trim > sl.start && hangs(text[trim-1]) {
			trim--
		}
	}
	size := p.Style.FontSize()
	exact := p.Style.ExactLineHeight && p.Style.LineHeight > 0
	// An exact line under its font's ascent and descent centres the font's
	// box on it, as CSS's line-height does: lead is the room it takes away
	// above and below, and up and down what an exact line holds of the
	// font, which objects and shifts grow.
	var lead float32
	if exact {
		lead = min((m.lineHeight-m.ascent-m.descent)/2, 0)
	}
	up, down := m.ascent+lead, m.descent+lead
	x0 := float32(math.MaxFloat32)
	starts := *buf
	for _, run := range sl.runs {
		runSize := size
		if f := run.font; f != nil {
			if !exact {
				line.Ascent = max(line.Ascent, f.Ascent)
				line.Descent = max(line.Descent, f.Descent)
			}
			if f.Size > 0 {
				runSize = f.Size // a span of another size
			}
		}
		// A cluster holds the runes up to the next one of its run: the next
		// glyph's, as for most text, whose clusters ascend one to a glyph.
		ascending := clustersAscend(run.glyphs)
		if !ascending {
			starts = starts[:0]
			for _, g := range run.glyphs {
				if g.Cluster >= 0 {
					starts = append(starts, g.Cluster)
				} else {
					// The runes before the ellipsis end where it stands.
					starts = append(starts, sl.mark)
				}
			}
			slices.Sort(starts)
			starts = slices.Compact(starts)
		}
		for k, g := range run.glyphs {
			if g.Cluster < 0 { // the ellipsis
				g.Cluster = offset + sl.mark
			} else {
				if g.Cluster >= trim && g.Cluster < sl.end {
					continue
				}
				next := run.end
				if ascending {
					if k+1 < len(run.glyphs) {
						next = run.glyphs[k+1].Cluster
					}
				} else if i, _ := slices.BinarySearch(starts, g.Cluster); i+1 < len(starts) {
					next = starts[i+1]
				}
				g.Runes = max(next-g.Cluster, 1)
				if sp := spanAt(spans, g.Cluster); sp != nil {
					// A span shifted off the baseline takes its glyphs and
					// the room they need with it.
					shift := sp.BaselineShift
					switch {
					case sp.ObjectWidth > 0:
						// An inline object stands on the baseline, as high
						// as it is and as deep, whatever font its run took.
						g.Object, g.Advance, g.ID = true, sp.ObjectWidth, 0
						line.Ascent = max(line.Ascent, sp.ObjectHeight+shift)
						line.Descent = max(line.Descent, sp.ObjectDescent-shift)
						up, down = max(up, sp.ObjectHeight+shift), max(down, sp.ObjectDescent-shift)
					case shift != 0 && exact:
						line.Ascent = max(line.Ascent, m.ascent+shift)
						line.Descent = max(line.Descent, m.descent-shift)
						up, down = max(up, m.ascent+lead+shift), max(down, m.descent+lead-shift)
					case shift != 0 && g.Font != nil:
						line.Ascent = max(line.Ascent, g.Font.Ascent+shift)
						line.Descent = max(line.Descent, g.Font.Descent-shift)
					}
					g.Y -= shift
				}
				g.Cluster += offset
			}
			g.Size = runSize
			x0 = min(x0, g.X)
			// Logical width follows the pen, not the glyphs' drawing
			// offsets. Pango may kern "11" by offsetting its second glyph
			// while keeping whole-pixel advances for line breaking.
			line.Width += g.Advance
			line.Glyphs = append(line.Glyphs, g)
		}
	}
	if len(line.Glyphs) == 0 {
		x0 = 0
	}
	line.Width = max(line.Width, 0)
	line.Y = *y
	if exact {
		// Only what an object or a shift adds to the style's own font
		// grows an exact line.
		line.Height = m.lineHeight + max(up+down-m.ascent-m.descent-2*lead, 0)
		line.Baseline = *y + (line.Height-up-down)/2 + up
	} else {
		line.Height = max(m.lineHeight, line.Ascent+line.Descent)
		line.Baseline = *y + (line.Height-line.Ascent-line.Descent)/2 + line.Ascent
	}
	for i := range line.Glyphs {
		line.Glyphs[i].X -= x0
		line.Glyphs[i].Y += line.Baseline
	}
	*y += line.Height
	*buf = starts
	return line
}

// clustersAscend reports whether glyphs have a cluster each, ascending.
func clustersAscend(glyphs []Glyph) bool {
	last := -1
	for i := range glyphs {
		c := glyphs[i].Cluster
		if c <= last {
			return false
		}
		last = c
	}
	return true
}

// spanAt returns the span of rune i if it makes it an inline object or
// shifts it off the baseline, else nil.
func spanAt(spans []Span, i int) *Span {
	if len(spans) == 0 {
		return nil
	}
	k := spanIndex(spans, i)
	if k < len(spans) && (spans[k].ObjectWidth > 0 || spans[k].BaselineShift != 0) {
		return &spans[k]
	}
	return nil
}

// spanIndex returns the index of the span holding rune i, or len(spans)
// past them.
func spanIndex(spans []Span, i int) int {
	k, _ := slices.BinarySearchFunc(spans, i, func(sp Span, i int) int {
		if sp.End <= i {
			return -1
		}
		return 1
	})
	return k
}

// textSpan returns the last span that styles text rather than an inline
// object, with its object fields cleared so it can style an ellipsis.
func textSpan(spans []Span, end int) (Span, bool) {
	for i := len(spans) - 1; i >= 0; i-- {
		if spans[i].ObjectWidth == 0 {
			sp := spans[i]
			sp.End = end
			sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent = 0, 0, 0
			return sp, true
		}
	}
	return Span{End: end}, false
}

// ellipsis ends text cut short, unless Params.Ellipsis gives another.
var ellipsis = []rune{'…'}

// ellipsize lays out the paragraph text from rune start on one line ending
// with an ellipsis: as many of its graphemes as fit width with it (all of
// them for 0), or nothing where width leaves no room for the ellipsis
// itself. With Params.TruncateMiddle or TruncateStart the ellipsis stands
// in the middle or at the start of the line instead, where ellipsizeInside
// finds room for it.
func (s *System) ellipsize(text []rune, spans []Span, start int, p Params, width float32, rtl bool) shapedLine {
	mark := markOf(p)
	var ellipsis float32
	if width > 0 {
		ellipsis = s.markWidth(p, mark, rtl)
		if ellipsis > width {
			return shapedLine{start: start, end: start, mark: start}
		}
	}
	if (p.TruncateMiddle || p.TruncateStart) && s.inside != nil && width > 0 {
		if l, ok := s.inside(s, text, spans, start, p, width, rtl); ok {
			return l
		}
	}
	e := s.engine()
	rest := text[start:]
	restSpans := spansIn(spans, start, len(text))
	cut := len(rest)
	var cuts []int
	if width > 0 {
		advances := s.clusterAdvances(rest, restSpans, p, rtl)
		var b Boundaries
		b.Reset(rest)
		w := float32(0)
		cut = 0
		// The padding of the spans' pieces before the cut, and the span of
		// the last, which the ellipsis ends.
		pads, k := padded(restSpans), -1
		for cut < len(rest) {
			next := b.NextGrapheme(cut)
			gw := float32(0)
			for _, a := range advances[cut:next] {
				gw += a
			}
			j := k
			if pads {
				if j = spanIndex(restSpans, cut); j != k {
					gw += padEnd(restSpans, k) + padBegin(restSpans, j)
				}
			}
			if w+gw+padEnd(restSpans, j)+ellipsis > width {
				break
			}
			cuts = append(cuts, cut)
			w += gw
			k = j
			cut = next
		}
	}
	for cut > 0 && unicode.IsSpace(rest[cut-1]) {
		cut--
	}
	shapeCut := func(cut int) shapedLine {
		t := append(append(s.ellipsized[:0], rest[:cut]...), mark...)
		s.ellipsized = t
		out := shapedLine{start: start, end: start + cut, mark: start + cut}
		// The ellipsis takes the style of the text it ends.
		tSpans := spansIn(restSpans, 0, cut)
		if n := len(tSpans); n > 0 && tSpans[n-1].End == cut {
			if tSpans[n-1].ObjectWidth == 0 {
				tSpans[n-1].End += len(mark)
			} else {
				sp, _ := textSpan(tSpans, cut+len(mark))
				tSpans = append(tSpans, sp)
			}
		}
		for _, l := range e.shape(t, p.Style, tSpans, 0, rtl, false) {
			for _, run := range l.runs {
				run.start, run.end = start+min(run.start, cut), start+min(run.end, cut)
				for i := range run.glyphs {
					if g := &run.glyphs[i]; g.Cluster >= cut {
						g.Cluster = -1
					} else {
						g.Cluster += start
					}
				}
				out.runs = append(out.runs, run)
			}
		}
		return out
	}
	out := shapeCut(cut)
	if width > 0 {
		for {
			w, pad := linePaddedWidth(out, text, spans, rtl, p.KeepSpaces)
			if w+pad <= width+1e-3 {
				break
			}
			if cut == 0 {
				return shapedLine{start: start, end: start, mark: start}
			}
			for len(cuts) > 0 && cuts[len(cuts)-1] >= cut {
				cuts = cuts[:len(cuts)-1]
			}
			if len(cuts) > 0 {
				cut = cuts[len(cuts)-1]
				cuts = cuts[:len(cuts)-1]
			} else {
				cut = 0
			}
			for cut > 0 && unicode.IsSpace(rest[cut-1]) {
				cut--
			}
			out = shapeCut(cut)
		}
	}
	return out
}

// ellipsizeInside lays out the paragraph text from rune start on one line
// with an ellipsis in its middle (Params.TruncateMiddle): as many of the
// graphemes starting it and ending it as fit width with the ellipsis
// between them, each going to the side that is the narrower so far, as
// long as it fits. With Params.TruncateStart the line keeps none of
// those starting it, which puts the ellipsis at its start. The line
// holds the runes the ellipsis hides. It reports false where all of them
// fit, which leaves the ellipsis to end the line.
func (s *System) ellipsizeInside(text []rune, spans []Span, start int, p Params, width float32, rtl bool) (shapedLine, bool) {
	rest := text[start:]
	restSpans := spansIn(spans, start, len(text))
	mark := markOf(p)
	room := width - s.markWidth(p, mark, rtl)
	advances := s.clusterAdvances(rest, restSpans, p, rtl)
	var b Boundaries
	b.Reset(rest)
	g := b.graphemes // the start of each grapheme, then len(rest)
	pads := padded(restSpans)
	// The span of grapheme i, where spans pad their pieces.
	span := func(i int) int {
		if !pads {
			return -1
		}
		return spanIndex(restSpans, g[i])
	}
	// The padding between graphemes of spans j and k: the end of j's piece
	// and the start of k's, or none within a span.
	between := func(j, k int) float32 {
		if j == k {
			return 0
		}
		return padEnd(restSpans, j) + padBegin(restSpans, k)
	}
	advance := func(i int) float32 {
		w := float32(0)
		for _, a := range advances[g[i]:g[i+1]] {
			w += a
		}
		return w
	}
	// The line keeps graphemes [0, head) and [tail, n), as wide as headW
	// and tailW with the padding within them, and those of the spans of
	// head's last and tail's first, hk and tk, around the ellipsis.
	n := len(g) - 1
	head, tail := 0, n
	headW, tailW := float32(0), float32(0)
	hk, tk := -1, -1
	for head < tail {
		hj, tj := span(head), span(tail-1)
		hw := headW + advance(head) + between(hk, hj)
		tw := tailW + advance(tail-1) + between(tj, tk)
		headFits := !p.TruncateStart && hw+tailW+between(hj, tk) <= room
		tailFits := headW+tw+between(hk, tj) <= room
		if headFits && (headW <= tailW || !tailFits) {
			headW, hk, head = hw, hj, head+1
		} else if tailFits {
			tailW, tk, tail = tw, tj, tail-1
		} else {
			break
		}
	}
	shapeInside := func(head, tail int) (shapedLine, bool) {
		// The ellipsis takes the place of the spaces beside it.
		cut, resume := g[head], g[tail]
		for cut > 0 && unicode.IsSpace(rest[cut-1]) {
			cut--
		}
		for resume < len(rest) && unicode.IsSpace(rest[resume]) {
			resume++
		}
		if head == tail || resume == len(rest) {
			return shapedLine{}, false
		}
		t := append(append(append(s.ellipsized[:0], rest[:cut]...), mark...), rest[resume:]...)
		s.ellipsized = t
		// The ellipsis takes the style of the text before it, or of the text
		// after it where it starts the line, as it takes that of the text it
		// ends at the end of one; the text after it keeps its own.
		shift := cut + len(mark)
		tSpans := spansIn(restSpans, 0, cut)
		after := spansIn(restSpans, resume, len(rest))
		if k := len(tSpans); k > 0 && tSpans[k-1].End == cut {
			if tSpans[k-1].ObjectWidth == 0 {
				tSpans[k-1].End = shift
			} else {
				sp, _ := textSpan(tSpans, shift)
				tSpans = append(tSpans, sp)
			}
		} else if len(after) > 0 && cut > 0 {
			sp, _ := textSpan(tSpans, shift)
			tSpans = append(tSpans, sp)
		}
		for _, sp := range after {
			sp.End += shift
			tSpans = append(tSpans, sp)
		}
		out := shapedLine{start: start, end: len(text), mark: start + cut}
		// A rune of t, as one of the paragraph: those of the ellipsis are at
		// the runes it hides.
		at := func(i int) int {
			if i <= cut {
				return start + i
			}
			return start + resume + max(i-shift, 0)
		}
		for _, l := range s.engine().shape(t, p.Style, tSpans, 0, rtl, false) {
			for _, run := range l.runs {
				run.start, run.end = at(run.start), at(run.end)
				for i := range run.glyphs {
					if g := &run.glyphs[i]; g.Cluster >= cut && g.Cluster < shift {
						g.Cluster = -1
					} else {
						g.Cluster = at(g.Cluster)
					}
				}
				out.runs = append(out.runs, run)
			}
		}
		return out, true
	}
	for {
		out, ok := shapeInside(head, tail)
		if !ok {
			return shapedLine{}, false
		}
		w, pad := linePaddedWidth(out, text, spans, rtl, p.KeepSpaces)
		if w+pad <= width+1e-3 {
			return out, true
		}
		switch {
		case head > 0 && (tail == n || headW >= tailW):
			head--
			headW -= advance(head)
		case tail < n:
			tailW -= advance(tail)
			tail++
		default:
			return shapedLine{}, false
		}
	}
}

// markOf returns the ellipsis of a text, "…" unless Params.Ellipsis gives
// another.
func markOf(p Params) []rune {
	if p.Ellipsis != "" {
		return []rune(p.Ellipsis)
	}
	return ellipsis
}

// markWidth returns the advance of mark, the ellipsis of p, kept for its
// style and direction.
func (s *System) markWidth(p Params, mark []rune, rtl bool) float32 {
	key := markKey{style: p.Style, mark: p.Ellipsis, rtl: rtl}
	w, ok := s.marks[key]
	if !ok {
		for _, l := range s.engine().shape(mark, p.Style, nil, 0, rtl, false) {
			w = max(w, advance(l))
		}
		if len(s.marks) >= 256 {
			clear(s.marks)
		}
		s.marks[key] = w
	}
	return w
}

// clusterAdvances returns the advance of each cluster of text, shaped on
// one line, at its first rune, in a buffer of the system.
func (s *System) clusterAdvances(text []rune, spans []Span, p Params, rtl bool) []float32 {
	s.advances = slices.Grow(s.advances[:0], len(text))[:len(text)]
	advances := s.advances
	clear(advances)
	for _, l := range s.engine().shape(text, p.Style, spans, 0, rtl, false) {
		for _, run := range l.runs {
			for _, g := range run.glyphs {
				if g.Cluster >= 0 && g.Cluster < len(text) {
					advances[g.Cluster] += g.Advance
				}
			}
		}
	}
	return advances
}

// advance returns the width a shaped line's glyphs take.
func advance(l shapedLine) float32 {
	var width float32
	for _, run := range l.runs {
		for _, g := range run.glyphs {
			width += g.Advance
		}
	}
	return max(width, 0)
}

// isRTL reports whether a paragraph is right-to-left: whether its first
// strongly directional rune outside directional isolates is R or AL (UAX #9
// rules P2 and P3), else neutral. Digits and marks have no strong direction
// of their own, in Arabic as in Latin text.
func isRTL(para []rune, neutral bool) bool {
	isolates := 0
	for _, r := range para {
		if r < 0x80 {
			if isolates == 0 && ('A' <= r && r <= 'Z' || 'a' <= r && r <= 'z') {
				return false
			}
			continue
		}
		switch p, _ := bidi.LookupRune(r); p.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			isolates++
		case bidi.PDI:
			if isolates > 0 {
				isolates--
			}
		case bidi.L:
			if isolates == 0 {
				return false
			}
		case bidi.R, bidi.AL:
			if isolates == 0 {
				return true
			}
		}
	}
	return neutral
}
