package style

import (
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
)

// TextTrim is which edges of a text's box TextBoxTrim trims, as CSS's
// text-box-trim.
type TextTrim uint8

const (
	// TrimNone trims nothing, the default: the text's box is its lines'.
	TrimNone TextTrim = iota + 1
	// TrimStart trims the top of the first line to its over edge
	// (TextBoxEdge), TrimEnd the bottom of the last line to its under
	// edge, and TrimBoth both.
	TrimStart
	TrimEnd
	TrimBoth
)

// TextEdge is a metric of a text's fonts that TextBoxTrim trims its box
// to, as CSS's text-box-edge keywords.
type TextEdge uint8

const (
	// EdgeText is the font's ascent above the baseline or descent below
	// it: TextBoxTrim takes off the room a line height leaves around the
	// font, the half-leading. It is the default.
	EdgeText TextEdge = iota + 1
	// EdgeCap is the top of the capitals, the font's cap height, and EdgeEx
	// the top of a lowercase x, its x-height; over edges only.
	EdgeCap
	EdgeEx
	// EdgeAlphabetic is the baseline; an under edge only.
	EdgeAlphabetic
	// EdgeIdeographic is the top or the bottom of the ideographic em box
	// that Han characters, kana and hangul are set in, of the font that
	// sets them in the line, whichever font falls back to them: from its
	// BASE table, or else its typographic ascender and descender where
	// they span an em, as CJK fonts' do, or else an em box placed as the
	// font's ascent and descent are.
	EdgeIdeographic
)

// TextEdges are the edges TextBoxEdge sets: Over, where TrimStart trims
// the top of the first line, and Under, where TrimEnd trims the bottom
// of the last.
type TextEdges struct {
	Over, Under TextEdge
}

// TextEdgeValue is what TextBoxEdge takes: a TextEdge, or a function,
// signal or memo giving one, which the element follows.
type TextEdgeValue interface {
	TextEdge | func() TextEdge | *reactive.Signal[TextEdge] | *reactive.Memo[TextEdge]
}

// TextBoxEdge sets the edges TextBoxTrim trims the text's box to, as
// CSS's text-box-edge: s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic) from
// the top of the capitals to the baseline, which centres a label on its
// capitals in its padding. An edge that can't be on its side (EdgeCap or
// EdgeEx under, EdgeAlphabetic over) is EdgeText there, and one edge
// given sets both, as CSS's: s.TextBoxEdge(s.EdgeIdeographic) trims to
// both ends of the ideographic em box, s.TextBoxEdge(s.EdgeCap) to the
// capitals and the font's descent. A function, signal or memo gives one
// edge so. It is inherited.
func TextBoxEdge[V TextEdgeValue](over V, under ...TextEdge) Attr {
	if e, ok := any(over).(TextEdge); ok {
		var u TextEdge
		if len(under) > 0 {
			u = under[0]
		}
		edges := textEdges(e, u)
		if edges == (TextEdges{}) {
			return Attr{}
		}
		return sa.Make(&textBoxEdgeOp, uint64(edges.Over)|uint64(edges.Under)<<8, 0, nil)
	}
	if len(under) > 0 {
		panic("style: s.TextBoxEdge given a function, signal or memo and an under edge")
	}
	return reactiveOf[TextEdge](&textBoxEdgeEval, any(over))
}

// textEdges returns the edges s.TextBoxEdge(over, under) sets, under 0
// for one edge given, as CSS's text-box-edge: an edge that can't be an
// over edge or an under edge is EdgeText there, and one edge given sets
// both where it can.
func textEdges(over, under TextEdge) TextEdges {
	if over == 0 {
		return TextEdges{}
	}
	if under == 0 {
		under = over
	}
	if over == EdgeAlphabetic || over > EdgeIdeographic {
		over = EdgeText
	}
	if under == EdgeCap || under == EdgeEx || under > EdgeIdeographic {
		under = EdgeText
	}
	return TextEdges{over, under}
}

var (
	textBoxEdgeOp = sa.Op{Name: "TextBoxEdge", Unit: sa.UTextBoxEdge, Off: sa.OffTextBoxEdge, Decode: func(d unsafe.Pointer, x Attr) {
		a, _, _ := sa.Words(x)
		sa.Put(d, sa.OffTextBoxEdge, sa.UTextBoxEdge, TextEdges{TextEdge(a), TextEdge(a >> 8)})
	}}
	textBoxEdgeEval = sa.Op{Name: "TextBoxEdge", Kind: sa.KindReactive, Bind: sa.BindEval, Unit: sa.UTextBoxEdge, Off: sa.OffTextBoxEdge, Eval: func(d unsafe.Pointer, x Attr) {
		a, _, p := sa.Words(x)
		if edges := textEdges(sa.Read[TextEdge](sa.Src(a), p), 0); edges != (TextEdges{}) {
			sa.Put(d, sa.OffTextBoxEdge, sa.UTextBoxEdge, edges)
		}
	}}
)

// putTextBoxTrim writes s.TextBoxTrim, telling package ui as it trims,
// which links trimming only then (sa.Uses).
func putTextBoxTrim(d unsafe.Pointer, t TextTrim) {
	if t == 0 {
		return
	}
	sa.Put(d, sa.OffTextBoxTrim, sa.UTextBoxTrim, t)
	if t != TrimNone && sa.Uses != nil {
		sa.Uses.TextBoxTrim()
	}
}
