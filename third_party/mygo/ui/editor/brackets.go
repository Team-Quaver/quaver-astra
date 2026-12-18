package editor

import (
	"strings"

	"github.com/egoist/mygo/internal/rope"
)

// Bracket matching, outside strings and comments by the tokens of the
// lines, within a bounded scan as Zed bounds its queries.

const (
	bracketScanLines = 1000
	bracketScanBytes = 64 << 10
)

// bracketCache keeps the brackets around the newest caret, found once
// for a version and a caret, and preserved across single-line edits and
// same-line caret moves that do not cross or alter code brackets.
type bracketCache struct {
	version     uint64
	hlGen       int
	at          int
	line        int
	stopLine    int
	touching    bool
	noOpener    bool
	open, close Range
	ok          bool
	valid       bool
	tokScratch  []Token
}

// bracketPairs returns the language's brackets of one byte each.
func (ed *editor) bracketPairs() (opens, closes string) {
	return bracketPairsOf(ed.language())
}

// bracketPairsOf returns the brackets of l of one byte each.
func bracketPairsOf(l *Language) (opens, closes string) {
	if l == nil {
		return "([{", ")]}"
	}
	for _, p := range l.Brackets {
		if len(p.Open) == 1 && len(p.Close) == 1 && p.Open != "<" {
			opens += p.Open
			closes += p.Close
		}
	}
	return opens, closes
}

func bracketToken(k TokenKind) bool {
	return k != TokenString && k != TokenComment && k != TokenRegexp && k != TokenEscape && k != TokenCode
}

// walkBrackets follows the brackets of a line outside its strings and
// comments from depth, and returns the depth it ends at and the lowest
// it comes down to. fn, unless nil, is called with each bracket and the
// depth of its pair: a closing bracket takes its opener's.
func walkBrackets(text string, toks []Token, opens, closes string, depth int, fn func(at, depth int)) (end, low int) {
	low = depth
	at := 0
	run := func(to int) {
		for ; at < to; at++ {
			c := text[at]
			switch o, cl := indexByte(opens, c), indexByte(closes, c); {
			case o >= 0 && cl < 0:
				if fn != nil {
					fn(at, depth)
				}
				depth++
			case cl >= 0 && o < 0:
				depth--
				low = min(low, depth)
				if fn != nil {
					fn(at, depth)
				}
			}
		}
	}
	for _, t := range toks {
		if to := min(t.End, len(text)); bracketToken(t.Kind) {
			run(to)
		} else {
			at = max(at, to)
		}
	}
	run(len(text))
	return depth, low
}

// bracketDepth is the depth at the start of line, as of knows it.
func (ed *editor) bracketDepth(line int) (int, bool) {
	opens, closes := ed.bracketPairs()
	if opens == "" {
		return 0, false
	}
	return ed.view.depths.of(&ed.view, line, opens, closes)
}

// rainbowSpans are the colors of a line's brackets, from the depth it
// starts at, in a theme.
type rainbowSpans struct {
	spans []colorSpan
	depth int
	theme *Theme
	ok    bool // spans are of the line's confirmed tokens
}

// rainbowBrackets colors the brackets of l by the depth their pair
// nests at, as VS Code's bracket pair colorization.
func (v *view) rainbowBrackets(l *lineLayout, out *runColors) {
	if v.buf == nil {
		return
	}
	opens, closes := bracketPairsOf(v.buf.Language())
	if opens == "" || !hasAnyByte(l.text, opens, closes) {
		return
	}
	depth, ok := v.depths.of(v, l.n, opens, closes)
	if !ok {
		return
	}
	c := &l.rainbow
	if !c.ok || c.depth != depth || c.theme != v.theme {
		*c = rainbowSpans{spans: c.spans[:0], depth: depth, theme: v.theme, ok: l.exact}
		n := len(v.theme.Brackets)
		walkBrackets(l.text, l.toks, opens, closes, depth, func(at, d int) {
			if a, b := l.toDisp(at, false), l.toDisp(at+1, false); a < b {
				c.spans = append(c.spans, colorSpan{a, b, v.theme.Brackets[(d%n+n)%n]})
			}
		})
	}
	out.overlayAll(c.spans)
}

// matchBracket finds the bracket matching the one at off.
func (ed *editor) matchBracket(off int) (int, int, bool) {
	r := &ed.view.text
	opens, closes := ed.bracketPairs()
	c := r.ByteAt(off)
	for i := 0; i < len(opens); i++ {
		if opens[i] == c {
			if z, ok := ed.scanBracket(off+1, 1, opens[i], closes[i]); ok {
				return off, z, true
			}
			return 0, 0, false
		}
		if closes[i] == c {
			if a, ok := ed.scanBracket(off-1, -1, closes[i], opens[i]); ok {
				return a, off, true
			}
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// scanBracket looks from off in dir for the unmatched want, counting
// nested pairs of same and want, skipping strings and comments.
func (ed *editor) scanBracket(off, dir int, same, want byte) (int, bool) {
	r := &ed.view.text
	if off < 0 || off >= r.Len() {
		return 0, false
	}
	line := r.LineOf(off)
	depth := 0
	found := -1
	visit := func(i, a int, s string) bool {
		toks := ed.view.lineTokens(i, s)
		var at int
		if dir > 0 {
			at = 0
			if off >= a && off <= a+len(s) {
				at = off - a
			}
		} else {
			at = len(s) - 1
			if off >= a && off < a+len(s) {
				at = off - a
			}
		}
		for ; at >= 0 && at < len(s); at += dir {
			c := s[at]
			if (c == same || c == want) && bracketToken(kindAt(toks, at)) {
				if c == same {
					depth++
				} else if depth == 0 {
					found = a + at
					return false
				} else {
					depth--
				}
			}
		}
		return true
	}
	if dir > 0 {
		r.EachLine(line, min(line+bracketScanLines, r.LineOf(off+bracketScanBytes)+1), visit)
	} else {
		r.EachLineBack(line, max(line-bracketScanLines, r.LineOf(off-bracketScanBytes)), visit)
	}
	return found, found >= 0
}

// lineTokens returns the tokens of line i, whose text is s, without
// laying it out: those of the line laid out when it is, else in a
// buffer the next call reuses. Nil means the whole line is code, as a
// line starting outside strings and comments without the characters
// that start them is, without tokenizing it.
func (v *view) lineTokens(i int, s string) []Token {
	if l, ok := v.lines.m[i]; ok && l.exact {
		return l.toks
	}
	if v.hl == nil || len(s) > maxTokenize {
		return nil
	}
	// The default highlighter's lines starting in code without the
	// characters starting strings and comments are all code.
	if th, ok := v.hl.(*tokenHighlighter); ok {
		if state, _ := th.stateOf(i); state == 0 && !strings.ContainsAny(s, "\"'`/#*-<%;") {
			return nil
		}
	}
	v.tokScratch, _ = v.hl.Tokens(i, s, v.tokScratch[:0])
	return v.tokScratch
}

// enclosingBrackets returns the innermost pair of brackets around off,
// the ranges of the opening and the closing one, as Zed highlights.
func (ed *editor) enclosingBrackets(off int) (Range, Range, bool) {
	c := &ed.brackets
	if c.valid && c.version == ed.view.version && c.hlGen == ed.view.hlGen {
		if c.at == off {
			return c.open, c.close, c.ok
		}
		if ed.reuseBracketsOnSameLine(off) {
			return c.open, c.close, c.ok
		}
	}
	r := &ed.view.text
	line := r.LineOf(min(max(off, 0), r.Len()))
	stopLine := bracketStopLine(r, off)
	var open, close Range
	var ok, noOpener, touching bool
	if bm, isBM := ed.highlighter().(BracketMatcher); isBM {
		open, close, ok = bm.EnclosingBrackets(off, off)
	} else {
		var o, cl int
		o, cl, ok, noOpener = ed.enclosingBracketsOf(off, off)
		open, close = Range{o, o + 1}, Range{cl, cl + 1}
		opens, closes := ed.bracketPairs()
		s := r.Line(line)
		var toks []Token
		if hasAnyByte(s, opens, closes) {
			toks = ed.view.lineTokens(line, s)
		}
		touching = touchesBracketOnLine(s, r.LineStart(line), off, toks, opens, closes)
	}
	scratch := c.tokScratch
	*c = bracketCache{
		version:    ed.view.version,
		hlGen:      ed.view.hlGen,
		at:         off,
		line:       line,
		stopLine:   stopLine,
		touching:   touching,
		noOpener:   noOpener,
		open:       open,
		close:      close,
		ok:         ok,
		valid:      true,
		tokScratch: scratch,
	}
	return open, close, ok
}

// bracketsAround returns the innermost pair of brackets around a to z,
// or touching them, as BracketMatcher says: the highlighter's, when it
// matches brackets, else those the tokens show outside strings and
// comments.
func (ed *editor) bracketsAround(a, z int) (Range, Range, bool) {
	if bm, ok := ed.highlighter().(BracketMatcher); ok {
		return bm.EnclosingBrackets(a, z)
	}
	o, c, ok, _ := ed.enclosingBracketsOf(a, z)
	return Range{o, o + 1}, Range{c, c + 1}, ok
}

// highlighter returns the buffer's highlighter, up to date, or nil.
func (ed *editor) highlighter() Highlighter {
	if b := ed.buf(); b != nil {
		return b.highlighter()
	}
	return nil
}

// enclosingBracketsOf returns the innermost pair of brackets around a to
// z, by the tokens: the pair a bracket just before z closes, or one at a
// opens, when it holds them, else the opening bracket before a and the
// closing one at or after z. noOpener is true when !ok and no unmatched
// opener existed within the backward scan window.
func (ed *editor) enclosingBracketsOf(a, z int) (int, int, bool, bool) {
	r := &ed.view.text
	opens, closes := ed.bracketPairs()
	o, c, ok := 0, 0, false
	if z > 0 && indexByte(closes, r.ByteAt(z-1)) >= 0 && bracketToken(ed.tokenAt(z)) {
		if o2, c2, ok2 := ed.matchBracket(z - 1); ok2 && o2 <= a {
			o, c, ok = o2, c2, true
		}
	}
	if a < r.Len() && indexByte(opens, r.ByteAt(a)) >= 0 && bracketToken(ed.tokenAt(a+1)) {
		if o2, c2, ok2 := ed.matchBracket(a); ok2 && c2 >= z-1 && (!ok || c2-o2 < c-o) {
			o, c, ok = o2, c2, true
		}
	}
	if ok {
		return o, c, true, false
	}
	from := a - 1
	for tries := 0; tries < 64 && from >= 0; tries++ {
		open, which, ok := ed.unmatchedOpener(from, opens, closes)
		if !ok {
			return 0, 0, false, tries == 0
		}
		close, ok := ed.scanBracket(open+1, 1, opens[which], closes[which])
		if ok && close >= z {
			return open, close, true, false
		}
		from = open - 1
	}
	return 0, 0, false, false
}

// bracketStopLine returns the line where the byte bound stops the scan
// for an opening bracket before the caret at off, which starts at the
// byte before off. The scan's line bound is left out: an opening bracket
// that bound reaches, bracketScanLines back, cannot reach a closing one
// on the caret's line within scanBracket's own bound of lines.
func bracketStopLine(r *rope.Text, off int) int {
	return r.LineOf(off - 1 - bracketScanBytes)
}

// reuseBracketsOnSameLine updates ed.brackets when the caret moves on the
// same line without crossing or touching any code bracket.
func (ed *editor) reuseBracketsOnSameLine(off int) bool {
	c := &ed.brackets
	if c.touching || (!c.ok && !c.noOpener) {
		return false
	}
	if _, isBM := ed.highlighter().(BracketMatcher); isBM {
		return false
	}
	if th, ok := ed.view.hl.(*tokenHighlighter); ok {
		if _, known := th.stateOf(c.line); !known {
			return false
		}
	}
	r := &ed.view.text
	if off < 0 || off > r.Len() {
		return false
	}
	line := r.LineOf(off)
	if line != c.line {
		return false
	}
	// A pair far apart may leave the scan's window as the caret moves.
	if c.ok && (off <= c.open.Start || off > c.close.Start || c.close.Start-c.open.Start >= bracketScanBytes-64) {
		return false
	}
	if !c.ok && bracketStopLine(r, off) != c.stopLine {
		return false
	}
	opens, closes := ed.bracketPairs()
	s := r.Line(line)
	lineStart := r.LineStart(line)
	if hasAnyByte(s, opens, closes) {
		toks := ed.view.lineTokens(line, s)
		if touchesBracketOnLine(s, lineStart, off, toks, opens, closes) {
			return false
		}
		lo, hi := min(c.at, off)-lineStart, max(c.at, off)-lineStart
		for col := max(lo, 0); col < min(hi, len(s)); col++ {
			if (indexByte(opens, s[col]) >= 0 || indexByte(closes, s[col]) >= 0) && bracketToken(kindAt(toks, col)) {
				return false
			}
		}
	}
	c.at = off
	return true
}

// advanceBracketCache preserves ed.brackets across a single-line edit on the
// cached line when the edit neither changes the line's exit lexer state nor
// adds, removes, reclassifies, or touches any code bracket.
func (ed *editor) advanceBracketCache(oldText rope.Text, oldVersion uint64, oldHLGen int, ch change) {
	c := &ed.brackets
	if !c.valid || c.version != oldVersion || c.hlGen != oldHLGen || ed.view.hlGen != oldHLGen {
		return
	}
	if c.touching || (!c.ok && !c.noOpener) {
		return
	}
	if ch.loaded || ch.endingsOnly || ch.oldLine != ch.oldEndLine || ch.newLine != ch.newEndLine {
		return
	}
	line := ch.newLine
	if line != c.line {
		return
	}
	if _, isBM := ed.highlighter().(BracketMatcher); isBM {
		return
	}
	var th *tokenHighlighter
	if ed.view.hl != nil {
		var ok bool
		th, ok = ed.view.hl.(*tokenHighlighter)
		if !ok {
			return
		}
	}
	newText := &ed.view.text
	oldLine := oldText.Line(line)
	newLine := newText.Line(line)
	if len(oldLine) > maxTokenize || len(newLine) > maxTokenize {
		return
	}
	opens, closes := ed.bracketPairs()
	lineStart := oldText.LineStart(line)
	editOldA := ch.oldStart - lineStart
	editOldZ := ch.oldEnd - lineStart
	editNewZ := ch.newEnd - lineStart
	if editOldA < 0 || editOldZ > len(oldLine) || editNewZ > len(newLine) {
		return
	}
	var oldToks, newToks []Token
	if th != nil {
		state, known := th.stateOf(line)
		if !known {
			return
		}
		var oldEnd, newEnd uint64
		ed.view.tokScratch, oldEnd = th.t.Tokenize(oldLine, state, ed.view.tokScratch[:0])
		c.tokScratch, newEnd = th.t.Tokenize(newLine, state, c.tokScratch[:0])
		if oldEnd != newEnd {
			return
		}
		oldToks, newToks = ed.view.tokScratch, c.tokScratch
	}
	if !sameLineCodeBrackets(oldLine, oldToks, newLine, newToks, editOldA, editOldZ, editNewZ, opens, closes) {
		return
	}
	newAt := mapOffset(c.at, []change{ch}, biasRight)
	if newAt < lineStart || newAt > lineStart+len(newLine) {
		return
	}
	if touchesBracketOnLine(newLine, lineStart, newAt, newToks, opens, closes) {
		return
	}
	delta := editNewZ - editOldZ
	if c.ok {
		if (c.open.Start >= ch.oldStart && c.open.Start < ch.oldEnd) ||
			(c.close.Start >= ch.oldStart && c.close.Start < ch.oldEnd) {
			return
		}
		newOpen, newClose := c.open, c.close
		if newOpen.Start >= ch.oldEnd {
			newOpen.Start += delta
			newOpen.End += delta
		}
		if newClose.Start >= ch.oldEnd {
			newClose.Start += delta
			newClose.End += delta
		}
		if newOpen.Start >= newAt || newAt > newClose.Start || newClose.Start-newOpen.Start >= bracketScanBytes-64 {
			return
		}
		c.open, c.close = newOpen, newClose
	} else {
		if bracketStopLine(newText, newAt) != c.stopLine {
			return
		}
	}
	c.version = ed.view.version
	c.at = newAt
}

// touchesBracketOnLine reports whether off is immediately after a code close
// bracket or immediately before a code open bracket on line.
func touchesBracketOnLine(line string, lineStart, off int, toks []Token, opens, closes string) bool {
	if col := off - lineStart - 1; col >= 0 && col < len(line) && indexByte(closes, line[col]) >= 0 && bracketToken(kindAt(toks, col)) {
		return true
	}
	if col := off - lineStart; col >= 0 && col < len(line) && indexByte(opens, line[col]) >= 0 && bracketToken(kindAt(toks, col)) {
		return true
	}
	return false
}

// sameLineCodeBrackets reports whether oldLine and newLine have the exact same
// code-token brackets outside the single-line edit [editOldA, editOldZ) ->
// [editOldA, editNewZ), with no code-token brackets inside the deleted or
// inserted text.
func sameLineCodeBrackets(oldLine string, oldToks []Token, newLine string, newToks []Token, editOldA, editOldZ, editNewZ int, opens, closes string) bool {
	if !hasAnyByte(oldLine, opens, closes) && !hasAnyByte(newLine, opens, closes) {
		return true
	}
	for col := range editOldA {
		c := oldLine[col]
		if indexByte(opens, c) >= 0 || indexByte(closes, c) >= 0 {
			if bracketToken(kindAt(oldToks, col)) != bracketToken(kindAt(newToks, col)) {
				return false
			}
		}
	}
	for col := editOldA; col < editOldZ; col++ {
		c := oldLine[col]
		if (indexByte(opens, c) >= 0 || indexByte(closes, c) >= 0) && bracketToken(kindAt(oldToks, col)) {
			return false
		}
	}
	for col := editOldA; col < editNewZ; col++ {
		c := newLine[col]
		if (indexByte(opens, c) >= 0 || indexByte(closes, c) >= 0) && bracketToken(kindAt(newToks, col)) {
			return false
		}
	}
	delta := editNewZ - editOldZ
	for col := editOldZ; col < len(oldLine); col++ {
		c := oldLine[col]
		if indexByte(opens, c) >= 0 || indexByte(closes, c) >= 0 {
			if bracketToken(kindAt(oldToks, col)) != bracketToken(kindAt(newToks, col+delta)) {
				return false
			}
		}
	}
	return true
}

// unmatchedOpener scans back from off for an opening bracket the closing
// ones after it do not close, in one pass for every kind of bracket.
func (ed *editor) unmatchedOpener(off int, opens, closes string) (int, int, bool) {
	r := &ed.view.text
	if off < 0 {
		return 0, 0, false
	}
	var stack []byte
	at, which := -1, -1
	line := r.LineOf(min(off, r.Len()))
	r.EachLineBack(line, max(line-bracketScanLines, r.LineOf(off-bracketScanBytes)), func(i, a int, s string) bool {
		// Brackets are rare: look at the tokens only for lines with some.
		if !hasAnyByte(s, opens, closes) {
			return true
		}
		toks := ed.view.lineTokens(i, s)
		k := len(s) - 1
		if off >= a && off < a+len(s) {
			k = off - a
		}
		ti := len(toks) - 1
		for ; k >= 0; k-- {
			c := s[k]
			j := indexByte(opens, c)
			cj := indexByte(closes, c)
			if j < 0 && cj < 0 {
				continue
			}
			for ti > 0 && toks[ti-1].End > k {
				ti--
			}
			if ti >= 0 && ti < len(toks) && !bracketToken(toks[ti].Kind) {
				continue
			}
			if cj >= 0 {
				stack = append(stack, c)
				continue
			}
			if n := len(stack); n > 0 {
				if stack[n-1] == closes[j] {
					stack = stack[:n-1]
				}
				continue
			}
			at, which = a+k, j
			return false
		}
		return true
	})
	return at, which, at >= 0
}

func hasAnyByte(s, a, b string) bool {
	for i := 0; i < len(s); i++ {
		if indexByte(a, s[i]) >= 0 || indexByte(b, s[i]) >= 0 {
			return true
		}
	}
	return false
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
