package richtext

import (
	"sort"

	"github.com/egoist/mygo/internal/text"
)

// A paragraph of more than chunkRunes runes, as a log pasted whole or a
// book's chapter without line breaks, is laid out in chunks: layouts of
// pieces of it, one under the other, each starting at the start of a
// line, so that its lines break as in one layout. An edit lays out again
// the chunk it is in, and those after it until their text is the same
// as before, rather than the whole paragraph: a long paragraph edits as
// a short one.

// chunkRunes is the most runes a chunk lays out before it ends at the
// start of its last line; a variable for tests.
var chunkRunes = 2048

// chunkAhead is how many runes after a chunk must be the same for its
// layout to be kept: what follows decides whether its last line ends
// where it does.
const chunkAhead = 64

// chunk is a piece of a paragraph laid out: its layout, at y in the
// paragraph's, of its runes from r0 to r1, and the runes after it it was
// laid out before. tops are its lines' tops in the paragraph, summed as
// one layout of it sums them: y plus a line's top in the chunk rounds
// otherwise, by a hundredth of a DIP thousands of DIPs down, enough to
// put a point on the line above or below the one it is on in one
// layout.
type chunk struct {
	l      *text.Layout
	y      float32
	r0, r1 int
	ahead  string
	tops   []float32
}

// chunkText is a paragraph laid out in chunks.
type chunkText struct {
	chunks []chunk
	w, h   float32
}

// layChunks lays out the text of params, with its spans, in chunks,
// keeping the layouts of old's chunks whose text, and what follows it,
// are the same.
func (ed *editor) layChunks(old paraText, params text.Params, spans []text.Span) *chunkText {
	runes := []rune(params.Text)
	n := len(runes)
	// The layouts kept, by their first runes.
	kept := map[string][]chunk{}
	if oc, ok := old.(*chunkText); ok {
		for _, c := range oc.chunks {
			p := c.l.Params
			if p.Width == params.Width && p.Style == params.Style && p.Align == params.Align {
				key := chunkKey(c.l.Runes)
				kept[key] = append(kept[key], c)
			}
		}
	}
	ahead := func(b int) string { return string(runes[b:min(b+chunkAhead, n)]) }
	// slice returns the parameters of runes a to b, laid out before
	// those ahead of b, as one layout lays them out: its last line ends
	// as wrapped, as with a hyphen where Pango breaks it within a word.
	slice := func(a, b int) text.Params {
		p := params
		p.Text = string(runes[a:b])
		p.After = ahead(b)
		p.Spans = ""
		if a > 0 {
			p.Indent = 0
		}
		if len(spans) > 0 {
			e := min(b+chunkAhead, n)
			var part []text.Span
			from := sort.Search(len(spans), func(k int) bool { return spans[k].End > a })
			for _, sp := range spans[from:] {
				sp.End = min(sp.End, e) - a
				part = append(part, sp)
				if sp.End >= e-a {
					break
				}
			}
			p.Spans = text.EncodeSpans(part)
		}
		return p
	}
	// reuse returns a chunk kept that starts at a: the same runes, spans
	// and runes after it, and so the same lines.
	reuse := func(a int) (*text.Layout, int, bool) {
		for _, c := range kept[chunkKey(runes[a:])] {
			b := a + c.r1 - c.r0
			if b > n || (a == 0) != (c.r0 == 0) || c.ahead != ahead(b) || !sameRunes(c.l.Runes, runes[a:b]) {
				continue
			}
			if p := slice(a, b); p.Spans == c.l.Params.Spans && p.Indent == c.l.Params.Indent {
				return c.l, b, true
			}
		}
		return nil, 0, false
	}
	ct := &chunkText{}
	var y float32
	for a := 0; a < n || a == 0; {
		b := min(n, a+chunkRunes)
		l, kb, found := reuse(a)
		if found {
			b = kb
		}
		if !found {
			p := slice(a, b)
			l = ed.ts.Layout(p)
			if b < n && len(l.Lines) > 1 {
				// The chunk ends at the start of its last line, which the
				// next one lays out with what follows it, or, as an edit's
				// lines come back to where they were, at the first line
				// that starts a chunk kept: the chunks after it are kept.
				b = a + l.Lines[len(l.Lines)-1].Start
				for _, ln := range l.Lines[1:] {
					if _, _, ok := reuse(a + ln.Start); ok {
						b = a + ln.Start
						break
					}
				}
				p = slice(a, b)
				l = ed.ts.Layout(p)
			}
			ed.stats.laid++
		}
		c := chunk{l: l, y: y, r0: a, r1: b, ahead: ahead(b), tops: make([]float32, len(l.Lines))}
		// One layout adds its lines' heights one by one (text.Layout's
		// Height); so do the chunks, across them.
		for i, ln := range l.Lines {
			c.tops[i] = y
			y += ln.Height
		}
		ct.chunks = append(ct.chunks, c)
		ct.w = max(ct.w, l.Width)
		if b == n {
			break
		}
		a = b
	}
	ct.h = y
	return ct
}

// chunkKey is what chunks are found by: their first runes.
func chunkKey(r []rune) string { return string(r[:min(len(r), 32)]) }

// sameRunes reports whether a and b are the same runes.
func sameRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (t *chunkText) size() (float32, float32) { return t.w, t.h }

// at returns the chunk of rune i: at the edge of two, the one it starts,
// or, upstream, the one it ends.
func (t *chunkText) at(i int, upstream bool) int {
	k := sort.Search(len(t.chunks), func(k int) bool { return t.chunks[k].r1 > i }) // first that ends after i
	if k == len(t.chunks) {
		return len(t.chunks) - 1
	}
	if upstream && k > 0 && t.chunks[k].r0 == i {
		return k - 1
	}
	return k
}

// top returns the top in the paragraph of the line of chunk k whose top
// in the chunk is y.
func (t *chunkText) top(k int, y float32) float32 {
	c := &t.chunks[k]
	lines := c.l.Lines
	if i := sort.Search(len(lines), func(i int) bool { return lines[i].Y >= y }); i < len(lines) && lines[i].Y == y {
		return c.tops[i]
	}
	return c.y + y
}

// bottom returns the bottom of chunk k in the paragraph.
func (t *chunkText) bottom(k int) float32 {
	if k+1 < len(t.chunks) {
		return t.chunks[k+1].y
	}
	return t.h
}

// local returns p in chunk k.
func (t *chunkText) local(p text.CaretPosition, k int) text.CaretPosition {
	return text.CaretPosition{Index: p.Index - t.chunks[k].r0, Affinity: p.Affinity}
}

func (t *chunkText) caretAt(p text.CaretPosition) (float32, float32, float32) {
	k := t.at(p.Index, p.Affinity == text.Upstream)
	c := &t.chunks[k]
	x, y, h := c.l.CaretAt(t.local(p, k))
	return x, t.top(k, y), h
}

func (t *chunkText) positionAt(x, y float32) text.CaretPosition {
	// The line is found by the tops in the paragraph, as one layout
	// finds it, and hit in the chunk at its middle.
	k := sort.Search(len(t.chunks), func(k int) bool { return t.bottom(k) > y })
	k = min(k, len(t.chunks)-1)
	c := &t.chunks[k]
	lines := c.l.Lines
	if len(lines) == 0 {
		return text.CaretPosition{Index: c.r0}
	}
	i := sort.Search(len(lines), func(i int) bool { return y < c.tops[i]+lines[i].Height })
	i = min(i, len(lines)-1)
	p := c.l.PositionAt(x, lines[i].Y+lines[i].Height/2)
	p.Index += c.r0
	return p
}

// moveCaret moves within a chunk, and into the next or the one before at
// its edge.
func (t *chunkText) moveCaret(p text.CaretPosition, dir int) text.CaretPosition {
	// Moving forward goes from the chunk p starts, back from the one it
	// ends.
	k := t.at(p.Index, dir < 0)
	c := &t.chunks[k]
	n := c.l.MoveCaret(t.local(p, k), dir)
	n.Index += c.r0
	return n
}

func (t *chunkText) selection(a, b int) []text.Rect {
	var out []text.Rect
	for k, c := range t.chunks {
		s, e := max(a, c.r0), min(b, c.r1)
		if s >= e {
			continue
		}
		for _, r := range c.l.Selection(s-c.r0, e-c.r0) {
			r.Y = t.top(k, r.Y)
			out = append(out, r)
		}
	}
	return out
}

func (t *chunkText) line(p text.CaretPosition) (int, int, float32, float32) {
	k := t.at(p.Index, p.Affinity == text.Upstream)
	c := &t.chunks[k]
	s, e, y, h := plainText{c.l}.line(t.local(p, k))
	return s + c.r0, e + c.r0, t.top(k, y), h
}

func (t *chunkText) each(fn func(l *text.Layout, x, y float32, r0 int)) {
	for _, c := range t.chunks {
		fn(c.l, 0, c.y, c.r0)
	}
}

// directional reports whether s has a letter written right to left or a
// control of direction. A chunk alone cannot tell the direction of the
// paragraph its lines are in, nor reorder across another, so a long
// paragraph with one is laid out whole, as before 1.0.
func directional(s string) bool {
	for _, r := range s {
		switch {
		case r < 0x0590:
		case r <= 0x08ff, // Hebrew, Arabic, Syriac, Thaana, NKo, Samaritan, Mandaic
			r == 0x200e, r == 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069,
			r >= 0xfb1d && r <= 0xfdff, r >= 0xfe70 && r <= 0xfeff, // presentation forms
			r >= 0x10800 && r <= 0x10fff, r >= 0x1e800 && r <= 0x1efff: // historic scripts, Adlam
			return true
		}
	}
	return false
}
