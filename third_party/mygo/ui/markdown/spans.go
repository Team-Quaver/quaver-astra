package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// para is what a paragraph, a heading or a cell shows: the spans of its
// text, with where each span's text is in the source, for copying, cut
// in pieces, which a RichText shows: runs of text, links, and objects.
type para struct {
	spans []ui.Span
	marks []runMark
	// pieces cut the spans in the runs of text, the links and the objects
	// the RichText is made of, and links are what its links do.
	pieces []piece
	links  []paraLink
	// objects are its math and links' icons drawn by the app, in order
	// (Options.InlineMath and LinkIcon).
	objects []mathObject
	runes   int
	// fading says its spans fade in: they are made anew as they do.
	fading bool
	// refs are the inlines of its mentions, references and code, and
	// resolved where each went, "" for those left text, as Options.Resolve
	// and CodeLink, which resolvers says were set, answered: it is made
	// anew when they answer otherwise.
	refs      []int
	resolved  []string
	resolvers uint8
	// colored are the destinations of its links and the colors
	// Options.LinkColor, which linkColor says was set, gave them.
	colored   []coloredLink
	linkColor bool
	// lines tells whether the paragraph keeps the lines of its source,
	// as Options.PreserveLineBreaks says: it builds anew when the option
	// changes.
	lines bool
}

// piece is spans of a paragraph up to end, or the object of one: words
// of a link, or not, or an object, standing in the text as an element.
// link is 1 + the index of its link in the paragraph's, 0 for none, and
// obj 1 + that of its object, 0 for words.
type piece struct {
	end, link, obj int
}

// paraLink is what a link of a paragraph does: it goes to dest, or to
// the footnote of the label note; tip is what its tooltip says, and live
// whether its destination is all there, for Options.Preview.
type paraLink struct {
	dest, tip, note string
	refStart        int
	live            bool
}

// runMark notes that the text of a paragraph from rune comes from the
// source's bytes [src, end): exact when it is those bytes, else written
// otherwise there, as an entity or an escape.
type runMark struct {
	rune, src, end int
	exact          bool
}

// mathObject is math within a paragraph that Options.InlineMath made an
// object of: its rune, the source of the math, delimiters included, and
// how it draws. A link's icon (Options.LinkIcon) is one with no source.
type mathObject struct {
	rune, src, end int
	w, h, depth    float32
	draw           func(p *ui.Painter, r ui.Rect)
}

// spanStyle is the style inlines set as the builder descends: what
// differs from the paragraph's own style.
type spanStyle struct {
	weight              style.Weight
	italic, strike      bool
	underline           bool
	code                bool
	sub                 bool
	mark                bool
	color               Color
	size                float32
	font                string
	inLink, pendingLink bool
}

type spanBuilder struct {
	d     *parser.Document
	th    *Theme
	block int
	in    []parser.Inline
	p     *para
	fade  func(src int) float32 // the opacity of text at a source offset, while revealing
	style spanStyle
	// html is the stack of inline HTML tags open, as <b>.
	html []string
	// notes numbers footnotes by their definitions' order.
	notes func(label string) int
	// linkColor colors links (Options.LinkColor).
	linkColor func(dest string) Color
	// resolve makes mentions, references and code links (Options.Resolve
	// and CodeLink), and resolvers says which of those are set.
	resolve   func(in parser.Inline) (string, bool)
	resolvers uint8
	// lines keeps the lines of a paragraph's source, as
	// Options.PreserveLineBreaks says.
	lines bool
	// base is the size of the paragraph's text, which sub text shrinks.
	base float32
	// math makes math within text objects (Options.InlineMath), and
	// linkIcon the objects at the start of links (Options.LinkIcon).
	math     func(tex string, size float32) (InlineObject, bool)
	linkIcon func(dest string, size float32) (InlineObject, bool)
	// note is the label of the reference to a footnote being added,
	// noteStart its byte offset in the source, and noteLink 1 + the index
	// of its paraLink once made.
	note      string
	noteStart int
	noteLink  int
	// cur is the link being built: its inline and destination, and 1 +
	// the index of its paraLink once its first span made it.
	cur     *parser.Inline
	curDest string
	curLink int
	// codeEnd is the size of the last span when it is code, whose margin
	// at its end the text after it sets (Theme.InlineCodeMargin), else 0.
	codeEnd float32
	// codeBox distinguishes adjacent code elements from pieces of one.
	codeBox uint32
}

// coloredLink is the color Options.LinkColor gave a link to dest.
type coloredLink struct {
	dest  string
	color Color
}

// colorLink returns the color Options.LinkColor gives a link to dest,
// none for Theme.Link, and notes it, for the paragraph to follow its
// answers.
func (sb *spanBuilder) colorLink(dest string) Color {
	if sb.linkColor == nil || dest == "" {
		return Color{}
	}
	c := sb.linkColor(dest)
	sb.p.colored = append(sb.p.colored, coloredLink{dest, c})
	return c
}

// build makes the paragraph of block i, of base style s.
func (sb *spanBuilder) build(p *para, base spanStyle) {
	*p = para{resolvers: sb.resolvers, linkColor: sb.linkColor != nil, lines: sb.lines}
	sb.p = p
	sb.in = sb.d.Inlines(sb.block)
	sb.html = sb.html[:0]
	sb.style = base
	sb.cur, sb.curLink = nil, 0
	sb.codeEnd = 0
	sb.codeBox = 0
	sb.inlines(0, len(sb.in), base)
}

// add adds text, which comes from the source's [src, end) (exact when it
// is those bytes), in style s.
func (sb *spanBuilder) add(text string, src, end int, exact bool, s spanStyle) {
	if text == "" {
		return
	}
	if sb.fade != nil && exact {
		// Text revealed at different times fades in on its own: cut it
		// where its opacity changes.
		for len(text) > 0 {
			a := sb.fade(src)
			n := len(text)
			for k := 1; k < len(text); k++ {
				if sb.fade(src+k) != a {
					n = k
					break
				}
			}
			for n < len(text) && !utf8.RuneStart(text[n]) {
				n++
			}
			sb.addSpan(text[:n], src, src+n, exact, s, a)
			text, src = text[n:], src+n
		}
		return
	}
	a := float32(1)
	if sb.fade != nil {
		a = sb.fade(src)
	}
	sb.addSpan(text, src, end, exact, s, a)
}

// addAligned adds text that comes from the source's [src, end) written
// with escapes or entities: as many runs as are its bytes, and the rest,
// each escape or entity, of its own, so that copying maps its runes to
// the source's.
func (sb *spanBuilder) addAligned(text string, src, end int, s spanStyle) {
	source := sb.d.Source()[src:end]
	i, j := 0, 0 // in source and in text
	run := 0     // where the run of the same bytes started, in text
	flush := func() {
		if j > run {
			sb.add(text[run:j], src+i-(j-run), src+i, true, s)
		}
	}
	for i < len(source) && j < len(text) {
		switch {
		case source[i] == '\\' && i+1 < len(source) && isEscapable(source[i+1]) && source[i+1] == text[j]:
			flush()
			sb.add(text[j:j+1], src+i, src+i+2, false, s)
			i, j = i+2, j+1
		case source[i] == '&' && entityAt(source, i, text[j:]) > 0:
			n, lit := parser.Entity(source[i:])
			flush()
			sb.add(lit, src+i, src+i+n, false, s)
			i, j = i+n, j+len(lit)
		case source[i] == text[j]:
			i++
			j++
			continue
		default:
			goto rest
		}
		run = j
	}
	flush()
	run = j
rest:
	if j < len(text) {
		if j > run {
			flush()
		}
		sb.add(text[j:], src+i, end, false, s)
	}
}

// isEscapable reports whether a backslash escapes c, as CommonMark's
// ASCII punctuation.
func isEscapable(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// entityAt returns the length of the entity at i of source that text
// starts with, decoded, or 0.
func entityAt(source string, i int, text string) int {
	n, lit := parser.Entity(source[i:])
	if n == 0 || !strings.HasPrefix(text, lit) {
		return 0
	}
	return n
}

// addSpan adds a span of text, which comes from the source's [src, end)
// (exact when it is those bytes), in style s, alpha opaque.
func (sb *spanBuilder) addSpan(text string, src, end int, exact bool, s spanStyle, alpha float32) {
	th := sb.th
	weight, size, font := s.weight, s.size, s.font
	var bg, color style.Color
	var radius float32
	if s.code {
		font = th.CodeFont
		size = sb.size(s) * th.InlineCodeSize
		bg = th.CodeBackground
		// A rounded ground that hugs the code's glyphs.
		radius = max(3, size/4)
		if !s.inLink {
			color = th.Code
		}
	}
	if s.inLink && th.LinkWeight > weight {
		weight = th.LinkWeight
	}
	if s.sub {
		size = sb.size(s) * 0.75
		if s.code {
			size *= th.InlineCodeSize
		}
	}
	if s.mark {
		bg = th.Mark
	}
	if s.color.IsSet() {
		color = s.color
	}
	if s.inLink && !color.IsSet() {
		color = th.Link
	}
	if alpha < 1 {
		if !color.IsSet() {
			color = th.Text
		}
		color = color.Alpha(alpha)
		if bg.IsSet() {
			bg = bg.Alpha(alpha)
		}
		sb.p.fading = true
	}
	// What the span leaves unset it takes from the paragraph.
	st := style.Of(opt(weight != 0, style.FontWeight(weight)), opt(s.italic, style.Italic(true)),
		opt(s.strike, style.Strikethrough(true)), opt(s.underline, style.Underline(true)),
		opt(size != 0, style.FontSize(size)), opt(font != "", style.Font(font)),
		opt(bg.IsSet(), style.Background(bg)), opt(bg.IsSet() && radius > 0, style.Radius(radius)),
		opt(color.IsSet(), style.TextColor(color)))
	var box uint32
	if s.code {
		if pad := th.em(th.InlineCodePadding); pad > 0 {
			box = sb.codeBox + 1
			st = style.Of(st, style.PaddingX(pad))
		}
		st = sb.codeMargin(st, size)
	} else {
		r, _ := utf8.DecodeRuneInString(text)
		sb.endCode(r)
	}
	p := sb.p
	link := 0
	if sb.note != "" {
		// A click scrolls to the footnote.
		if sb.noteLink == 0 {
			p.links = append(p.links, paraLink{note: sb.note, refStart: sb.noteStart})
			sb.noteLink = len(p.links)
		}
		link = sb.noteLink
	} else if s.inLink && !s.pendingLink {
		link = sb.linkOf()
	}
	p.spans = append(p.spans, ui.Span{Text: text, Style: st, Box: box})
	p.marks = append(p.marks, runMark{rune: p.runes, src: src, end: end, exact: exact})
	p.runes += utf8.RuneCountInString(text)
	if k := len(p.pieces) - 1; k >= 0 && p.pieces[k].obj == 0 && p.pieces[k].link == link {
		p.pieces[k].end = len(p.spans)
	} else {
		p.pieces = append(p.pieces, piece{end: len(p.spans), link: link})
	}
}

// codeHug is how far, in times its size, the rounded background of code
// within text reaches past its glyphs: as far as ui paints the
// background of a run with a Radius and no Padding.
const codeHug = 0.22

// codeMargin returns st, the style of a span of code of the size, with
// the margin that keeps the text before it from its background, when it
// starts the code, and notes its size for the margin at its end, which
// the text after it, if any, gives it (endCode): the code's spans, as
// those fading in one by one, are one box.
func (sb *spanBuilder) codeMargin(st style.Attr, size float32) style.Attr {
	if sb.th.InlineCodeMargin <= 0 {
		return st
	}
	if sb.codeEnd == 0 {
		if k := len(sb.p.spans) - 1; k >= 0 {
			r, _ := utf8.DecodeLastRuneInString(sb.p.spans[k].Text)
			if m := sb.codeRoom(r, size, false); m > 0 {
				st = style.Of(st, style.MarginStart(m))
			}
		}
	}
	sb.codeEnd = size
	return st
}

// endCode gives the last span, of code, its margin at its end, as text
// starting with r comes after it (codeMargin).
func (sb *spanBuilder) endCode(r rune) {
	if sb.codeEnd == 0 {
		return
	}
	if m, k := sb.codeRoom(r, sb.codeEnd, true), len(sb.p.spans)-1; m > 0 && k >= 0 {
		sp := &sb.p.spans[k]
		sp.Style = style.Of(sp.Style, style.MarginEnd(m))
	}
	sb.codeEnd = 0
}

// codeRoom returns the margin of code of the size beside r, which comes
// after the code when after is set, else before it: room for its
// background and Theme.InlineCodeMargin past it, as CSS's text-autospace
// spaces ideographs from Latin letters. A space beside it is room
// enough, and punctuation, as a parenthesis or a comma, has its own: it
// keeps only the background from covering it. Full-width punctuation
// has room only on one side of its cell, as JLREQ and CLREQ set it,
// which put no space between it and Latin text since that half of the
// cell is blank: on the side its ink faces the code, it gets the margin
// of an ideograph (#4086).
func (sb *spanBuilder) codeRoom(r rune, size float32, after bool) float32 {
	// Explicit padding already holds the background.
	if sb.th.InlineCodePadding > 0 {
		size = 0
	}
	switch {
	case unicode.IsSpace(r):
		return 0
	case unicode.IsPunct(r) && !wideInk(r, after):
		return size * codeHug
	}
	return size*codeHug + sb.th.em(sb.th.InlineCodeMargin)
}

// wideInk reports whether r is full-width punctuation whose ink reaches
// the side of its cell that faces code before it, when after is set, or
// after it: an opening bracket draws in the end half of its cell; a
// closing bracket, a comma, a full stop, a colon, a semicolon, an
// exclamation or a question mark in the start half, as Chinese fonts
// draw the last four; other full-width punctuation, as a wave dash,
// across it. Katakana's middle dot, in the middle with room on both
// sides, is not in these blocks.
func wideInk(r rune, after bool) bool {
	if !(r >= 0x3000 && r <= 0x303F || r >= 0xFE10 && r <= 0xFE1F ||
		r >= 0xFE30 && r <= 0xFE4F || r >= 0xFF01 && r <= 0xFF60) {
		return false
	}
	switch {
	case unicode.Is(unicode.Ps, r) || unicode.Is(unicode.Pi, r):
		return !after
	case unicode.Is(unicode.Pe, r) || unicode.Is(unicode.Pf, r) || strings.ContainsRune("、。，．：；！？︐︑︒︓︔︕︖﹐﹑﹒﹔﹕﹖﹗", r):
		return after
	}
	return true
}

// linkOf returns 1 + the index of the paraLink of the link being built,
// made as its first span is, 0 for none.
func (sb *spanBuilder) linkOf() int {
	if sb.cur == nil {
		return 0
	}
	if sb.curLink == 0 {
		in, dest := sb.cur, sb.curDest
		// What the tip says, which describes the link to assistive
		// technology: its title, or where it goes when its text does not
		// say it already.
		tip := in.Title
		if tip == "" && !in.Auto && !in.Pending && dest != "" && !strings.HasPrefix(dest, "#") {
			tip = dest
		}
		sb.p.links = append(sb.p.links, paraLink{dest: dest, tip: tip, live: !in.Pending && dest != ""})
		sb.curLink = len(sb.p.links)
	}
	return sb.curLink
}

// size returns the size of text in style s.
func (sb *spanBuilder) size(s spanStyle) float32 {
	if s.size != 0 {
		return s.size
	}
	return sb.base
}

// addText adds the text of inline n, exact when it is its source's
// bytes, else aligned with them, as an escape or an entity is.
func (sb *spanBuilder) addText(n *parser.Inline, exact bool, s spanStyle) {
	if exact {
		sb.add(n.Text, n.Start, n.End, true, s)
	} else {
		sb.addAligned(n.Text, n.Start, n.End, s)
	}
}

// inLink builds what fn adds as the text of a link to dest, in.
func (sb *spanBuilder) inLink(in *parser.Inline, dest string, fn func()) {
	save, saveDest, saveLink := sb.cur, sb.curDest, sb.curLink
	link := *in
	sb.cur, sb.curDest, sb.curLink = &link, dest, 0
	fn()
	sb.cur, sb.curDest, sb.curLink = save, saveDest, saveLink
}

func (sb *spanBuilder) inlines(from, to int, s spanStyle) {
	in := sb.in
	for k := from; k < to; k = in[k].Next {
		n := &in[k]
		switch n.Kind {
		case parser.Text:
			exact := n.End-n.Start == len(n.Text) && sb.d.Source()[n.Start:n.End] == n.Text
			sb.addText(n, exact, sb.htmlStyle(s))
		case parser.SoftBreak:
			if sb.lines {
				// The line of the source keeps its own line.
				sb.add("\n", n.Start, n.End, false, s)
			} else {
				sb.add(" ", n.Start, n.End, false, s)
			}
		case parser.LineBreak:
			sb.add("\n", n.Start, n.End, false, s)
		case parser.Mention, parser.Reference:
			exact := n.End-n.Start == len(n.Text) && sb.d.Source()[n.Start:n.End] == n.Text
			dest, ok := "", false
			if sb.resolve != nil {
				dest, ok = sb.resolve(*n)
				if !ok {
					dest = ""
				}
			}
			sb.p.refs = append(sb.p.refs, k)
			sb.p.resolved = append(sb.p.resolved, dest)
			if dest == "" || s.inLink {
				sb.addText(n, exact, sb.htmlStyle(s))
				continue
			}
			cs := sb.htmlStyle(s)
			cs.inLink, cs.color = true, sb.colorLink(dest)
			if n.Kind == parser.Mention {
				// As GitHub shows them.
				cs.weight = sb.th.StrongWeight
			}
			sb.inLink(n, dest, func() { sb.addText(n, exact, cs) })
		case parser.Code:
			cs := sb.htmlStyle(s)
			if !cs.code {
				sb.codeBox++
			}
			cs.code = true
			// The code's text is its source's bytes but for the spaces
			// stripped at its ends and line endings as spaces.
			a, z := codeStart(sb.d.Source(), n), n.End-(codeStart(sb.d.Source(), n)-n.Start)
			if z-a == len(n.Text)+2 && sb.d.Source()[a] == ' ' {
				a++
			}
			dest := ""
			if sb.resolve != nil && sb.resolvers&2 != 0 {
				if d, ok := sb.resolve(*n); ok {
					dest = d
				}
				sb.p.refs = append(sb.p.refs, k)
				sb.p.resolved = append(sb.p.resolved, dest)
			}
			if dest == "" || s.inLink {
				sb.add(n.Text, a, min(a+len(n.Text), z), z-a == len(n.Text), cs)
				continue
			}
			// A link of its own that keeps the code's look.
			cs.inLink = true
			if c := sb.colorLink(dest); c.IsSet() {
				cs.color = c
			}
			sb.inLink(n, dest, func() { sb.add(n.Text, a, min(a+len(n.Text), z), z-a == len(n.Text), cs) })
		case parser.Emphasis:
			cs := s
			cs.italic = true
			sb.inlines(k+1, n.Next, cs)
		case parser.Strong:
			cs := s
			cs.weight = sb.th.StrongWeight
			if !cs.color.IsSet() && !cs.inLink && sb.th.Strong != sb.th.Text {
				cs.color = sb.th.Strong
			}
			sb.inlines(k+1, n.Next, cs)
		case parser.Strikethrough:
			cs := s
			cs.strike = true
			sb.inlines(k+1, n.Next, cs)
		case parser.Link:
			if s.inLink {
				sb.inlines(k+1, n.Next, s)
				continue
			}
			cs := s
			cs.inLink, cs.pendingLink = true, n.Pending
			cs.color = Color{} // the link's
			if !n.Pending {
				// A link still being written has none yet.
				cs.color = sb.colorLink(n.Dest)
			}
			sb.inLink(n, n.Dest, func() {
				sb.addLinkIcon(n, cs)
				sb.inlines(k+1, n.Next, cs)
			})
		case parser.Image:
			// Images within text show their description; a paragraph of
			// images alone shows the images (see imagesOnly).
			cs := s
			cs.color = sb.th.Muted
			alt := parser.PlainText(in[k+1 : n.Next])
			if alt == "" {
				alt = "image"
			}
			sb.add("["+alt+"]", n.Start, n.End, false, cs)
		case parser.HTML:
			if !sb.inlineHTML(n, s) {
				sb.add(n.Text, n.Start, n.End, true, s)
			}
		case parser.Math:
			if sb.mathObject(n, sb.htmlStyle(s)) {
				continue
			}
			// Math within text shows as its TeX, as code.
			cs := s
			cs.font = sb.th.CodeFont
			cs.color = sb.th.Muted
			if !cs.italic {
				cs.size = sb.th.em(sb.th.CodeSize)
			}
			a, z := mathText(sb.d.Source(), n)
			sb.add(n.Text, a, z, z < n.End, cs)
		case parser.FootnoteRef:
			cs := s
			cs.sub = true
			cs.color = sb.th.Link
			num := 0
			if sb.notes != nil {
				num = sb.notes(n.Text)
			}
			label := n.Text
			if num > 0 {
				label = itoa(num)
			}
			// A click scrolls to the footnote.
			sb.note, sb.noteStart, sb.noteLink = n.Text, n.Start, 0
			sb.add("["+label+"]", n.Start, n.End, false, cs)
			sb.note = ""
		}
	}
}

// linkIconJoiner, a word joiner, keeps a link's icon on the line of its
// first word: lines break around an object. It copies as nothing, as the
// icon does.
const linkIconJoiner = '\u2060'

// objectSize returns the size of the text around an object in style s.
func (sb *spanBuilder) objectSize(s spanStyle) float32 {
	size := sb.size(s)
	if s.sub {
		size *= 0.75
	}
	return size
}

// addObject adds o as an object of the text, from the source's [src,
// end), in style s: a link's when s is in one.
func (sb *spanBuilder) addObject(o InlineObject, src, end int, s spanStyle, size float32) {
	p := sb.p
	p.objects = append(p.objects, mathObject{rune: p.runes, src: src, end: end,
		w: o.Width, h: max(o.Height, 0), depth: max(o.Depth, 0), draw: o.Draw})
	link := 0
	if s.inLink && !s.pendingLink {
		link = sb.linkOf()
	}
	if sb.fade != nil && sb.fade(src) < 1 {
		// Its paragraph is made anew as it fades in, which it does not.
		p.fading = true
	}
	// The object's character, which the element it is takes in the
	// text.
	sb.endCode('\uFFFC')
	p.spans = append(p.spans, ui.Span{Text: "\uFFFC", Style: style.FontSize(size)})
	p.marks = append(p.marks, runMark{rune: p.runes, src: src, end: end})
	p.runes++
	p.pieces = append(p.pieces, piece{end: len(p.spans), link: link, obj: len(p.objects)})
}

// addLinkIcon adds the object Options.LinkIcon makes for link n, in style
// s, at its start. It comes from no source, so that it copies as nothing.
func (sb *spanBuilder) addLinkIcon(n *parser.Inline, s spanStyle) {
	if sb.linkIcon == nil || n.Pending {
		return
	}
	size := sb.objectSize(s)
	o, ok := sb.linkIcon(n.Dest, size)
	if !ok || !(o.Width > 0) {
		return
	}
	sb.addObject(o, n.Start, n.Start, s, size)
	sb.addSpan(string(linkIconJoiner), n.Start, n.Start, false, s, 1)
}

// mathObject adds math n, within text of style s, as the object
// Options.InlineMath makes of it, and reports whether it made one.
func (sb *spanBuilder) mathObject(n *parser.Inline, s spanStyle) bool {
	if sb.math == nil {
		return false
	}
	size := sb.objectSize(s)
	o, ok := sb.math(n.Text, size)
	if !ok || !(o.Width > 0) {
		return false
	}
	sb.addObject(o, n.Start, n.End, s, size)
	return true
}

// codeStart returns where a code span's text starts in the source.
func codeStart(src string, n *parser.Inline) int {
	i := n.Start
	for i < n.End && src[i] == '`' {
		i++
	}
	return i
}

// mathText returns where the TeX of math within text is in the source,
// between its delimiters, or up to the end of n when its text is not the
// source's bytes, as over the lines of a quote.
func mathText(src string, n *parser.Inline) (start, end int) {
	start = n.Start + 2 // $$, \( or \[
	if strings.HasPrefix(src[n.Start:], "$") && !strings.HasPrefix(src[n.Start:], "$$") {
		start = n.Start + 1
	}
	start = min(start, n.End)
	if strings.HasPrefix(src[start:n.End], n.Text) {
		return start, start + len(n.Text)
	}
	return start, n.End
}

func itoa(n int) string {
	if n < 10 && n >= 0 {
		return string(rune('0' + n))
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// inlineHTML applies the inline HTML tags of formatting language models
// write, <b>, <i>, <code>, <br> and the like, and reports whether n's tag
// was one: others show as text. An <img> shows its description, as a
// Markdown image within text does, in style s, and an HTML anchor
// (<a id="…"> or <a name="…">, without href) and its closing </a> show as
// nothing.
func (sb *spanBuilder) inlineHTML(n *parser.Inline, s spanStyle) bool {
	tag := n.Text
	t, closing, selfClosing := htmlTagName(tag)
	switch t {
	case "br":
		sb.addSpan("\n", n.Start, n.End, false, sb.style, 1)
		return true
	case "img":
		if !closing {
			cs := s
			cs.color = sb.th.Muted
			alt := htmlAttr(tag, "alt")
			if alt == "" {
				alt = "image"
			}
			sb.add("["+alt+"]", n.Start, n.End, false, cs)
		}
		return true
	case "picture", "source":
		return true
	case "a":
		if closing {
			for i := len(sb.html) - 1; i >= 0; i-- {
				if sb.html[i] == "a" {
					sb.html = append(sb.html[:i], sb.html[i+1:]...)
					return true
				}
			}
			return false
		}
		if _, _, ok := htmlAnchorNames(tag); !ok {
			return false
		}
		if !selfClosing {
			sb.html = append(sb.html, "a")
		}
		return true
	case "b", "strong", "i", "em", "u", "ins", "s", "del", "strike", "code", "kbd", "samp", "mark", "sub", "sup", "small":
	default:
		return false
	}
	if closing {
		for i := len(sb.html) - 1; i >= 0; i-- {
			if sb.html[i] == t {
				sb.html = append(sb.html[:i], sb.html[i+1:]...)
				break
			}
		}
	} else if !selfClosing {
		if (t == "code" || t == "kbd" || t == "samp") && !sb.htmlStyle(s).code {
			sb.codeBox++
		}
		sb.html = append(sb.html, t)
	}
	return true
}

// htmlTagName returns the lower-cased tag name of an HTML tag, whether it
// is a closing tag, and whether it is self-closing.
func htmlTagName(tag string) (name string, closing, selfClosing bool) {
	if len(tag) < 3 || tag[0] != '<' || tag[len(tag)-1] != '>' {
		return "", false, false
	}
	inner := tag[1 : len(tag)-1]
	if strings.HasPrefix(inner, "/") {
		closing = true
		inner = inner[1:]
	} else if strings.HasSuffix(inner, "/") {
		selfClosing = true
		inner = inner[:len(inner)-1]
	}
	inner = strings.TrimLeft(inner, " \t\n\r")
	if i := strings.IndexAny(inner, " \t\n\r/"); i >= 0 {
		inner = inner[:i]
	}
	return strings.ToLower(inner), closing, selfClosing
}

// htmlAnchorNames reports whether tag is an HTML anchor opening tag
// (<a id="…"> or <a name="…">, without href) and returns its non-empty id
// and name attribute values.
func htmlAnchorNames(tag string) (id, name string, ok bool) {
	t, closing, _ := htmlTagName(tag)
	if closing || t != "a" {
		return "", "", false
	}
	if _, hasHref := htmlAttrLookup(tag, "href"); hasHref {
		return "", "", false
	}
	id, _ = htmlAttrLookup(tag, "id")
	name, _ = htmlAttrLookup(tag, "name")
	id, name = strings.TrimSpace(id), strings.TrimSpace(name)
	if id == "" && name == "" {
		return "", "", false
	}
	return id, name, true
}

// htmlAttr returns the value of attribute name of HTML tag, entities
// resolved, or "" when it has none.
func htmlAttr(tag, name string) string {
	val, _ := htmlAttrLookup(tag, name)
	return val
}

// htmlAttrLookup returns the value of attribute name of HTML tag,
// entities resolved, and whether the attribute is present.
func htmlAttrLookup(tag, name string) (string, bool) {
	i := strings.IndexAny(tag, " \t\n\r")
	for i >= 0 && i < len(tag) {
		i += len(tag[i:]) - len(strings.TrimLeft(tag[i:], " \t\n\r/"))
		a := i
		for i < len(tag) && !strings.ContainsRune(" \t\n\r=/>", rune(tag[i])) {
			i++
		}
		key := tag[a:i]
		if key == "" {
			return "", false
		}
		for i < len(tag) && strings.ContainsRune(" \t\n\r", rune(tag[i])) {
			i++
		}
		val := ""
		if i < len(tag) && tag[i] == '=' {
			i++
			for i < len(tag) && strings.ContainsRune(" \t\n\r", rune(tag[i])) {
				i++
			}
			if i < len(tag) && (tag[i] == '"' || tag[i] == '\'') {
				q := tag[i]
				e := strings.IndexByte(tag[i+1:], q)
				if e < 0 {
					return "", false
				}
				val, i = tag[i+1:i+1+e], i+2+e
			} else {
				a := i
				for i < len(tag) && !strings.ContainsRune(" \t\n\r>", rune(tag[i])) {
					if tag[i] == '/' && i+1 < len(tag) && tag[i+1] == '>' {
						break
					}
					i++
				}
				val = tag[a:i]
			}
		}
		if strings.EqualFold(key, name) {
			return html.UnescapeString(val), true
		}
	}
	return "", false
}

// scanHTMLTagEnd returns the index after the closing '>' of the HTML tag
// starting at start, respecting quoted attribute values, or -1.
func scanHTMLTagEnd(s string, start int) int {
	var quote byte
	for i := start + 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
		} else if c == '>' {
			return i + 1
		}
	}
	return -1
}

// isEmptyHTMLAnchorBlock reports whether an HTML block's source consists
// solely of empty HTML anchor elements (<a id/name="…"></a> or
// <a id/name="…"/>) and whitespace.
func isEmptyHTMLAnchorBlock(s string) bool {
	found := false
	openAnchor := false
	i := 0
	for i < len(s) {
		for i < len(s) && strings.ContainsRune(" \t\n\r", rune(s[i])) {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] != '<' {
			return false
		}
		end := scanHTMLTagEnd(s, i)
		if end < 0 {
			return false
		}
		tag := s[i:end]
		i = end
		if openAnchor {
			t, closing, _ := htmlTagName(tag)
			if t != "a" || !closing {
				return false
			}
			openAnchor = false
			continue
		}
		if _, _, ok := htmlAnchorNames(tag); !ok {
			return false
		}
		found = true
		if _, _, selfClosing := htmlTagName(tag); !selfClosing {
			openAnchor = true
		}
	}
	return found && !openAnchor
}

// isEmptyHTMLAnchorPara reports whether a paragraph's inlines consist
// solely of empty HTML anchor elements and whitespace.
func isEmptyHTMLAnchorPara(in []parser.Inline) bool {
	found := false
	openAnchor := false
	for k := range in {
		switch n := &in[k]; n.Kind {
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return false
			}
		case parser.HTML:
			if openAnchor {
				t, closing, _ := htmlTagName(n.Text)
				if t != "a" || !closing {
					return false
				}
				openAnchor = false
				continue
			}
			if _, _, ok := htmlAnchorNames(n.Text); !ok {
				return false
			}
			found = true
			if _, _, selfClosing := htmlTagName(n.Text); !selfClosing {
				openAnchor = true
			}
		default:
			return false
		}
	}
	return found && !openAnchor
}

// htmlBlockHasAnchor reports whether an HTML block contains an anchor
// tag whose id or name matches target, ignoring case and HTML comments.
func htmlBlockHasAnchor(s, target string) bool {
	for i := 0; i < len(s); {
		k := strings.IndexByte(s[i:], '<')
		if k < 0 {
			return false
		}
		i += k
		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				return false
			}
			i += 4 + end + 3
			continue
		}
		end := scanHTMLTagEnd(s, i)
		if end < 0 {
			return false
		}
		if id, aname, ok := htmlAnchorNames(s[i:end]); ok &&
			(strings.EqualFold(id, target) || strings.EqualFold(aname, target)) {
			return true
		}
		i = end
	}
	return false
}

// htmlStyle returns s with the inline HTML tags open applied.
func (sb *spanBuilder) htmlStyle(s spanStyle) spanStyle {
	for _, t := range sb.html {
		switch t {
		case "b", "strong":
			s.weight = sb.th.StrongWeight
		case "i", "em":
			s.italic = true
		case "u", "ins":
			s.underline = true
		case "s", "del", "strike":
			s.strike = true
		case "code", "kbd", "samp":
			s.code = true
		case "mark":
			s.mark = true
		case "sub", "sup", "small":
			s.sub = true
		}
	}
	return s
}

// imagesOnly reports whether the inlines are images, and the spaces
// between them, alone: a paragraph showing them as images.
func imagesOnly(in []parser.Inline) bool {
	n := 0
	for k := 0; k < len(in); k = in[k].Next {
		switch in[k].Kind {
		case parser.Image:
			n++
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(in[k].Text) != "" {
				return false
			}
		default:
			return false
		}
	}
	return n > 0
}

// sourceAt returns the source offset of rune r of the paragraph's text:
// for the end of a selection (end), that of the text before it, so that
// what follows, as an emphasis's opening *, stays out.
func (p *para) sourceAt(src string, r int, end bool) int {
	if len(p.marks) == 0 {
		return 0
	}
	lo, hi := 0, len(p.marks)
	for lo < hi {
		m := (lo + hi) / 2
		if p.marks[m].rune <= r {
			lo = m + 1
		} else {
			hi = m
		}
	}
	k := max(lo-1, 0)
	m := p.marks[k]
	if r <= m.rune {
		if end && k > 0 {
			return p.marks[k-1].end
		}
		return m.src
	}
	if !m.exact {
		return m.end
	}
	off := m.src
	for n := m.rune; n < r && off < m.end; n++ {
		_, w := utf8.DecodeRuneInString(src[off:])
		off += w
	}
	return off
}

// opt returns a if ok, else no attribute.
func opt(ok bool, a style.Attr) style.Attr {
	if ok {
		return a
	}
	return style.Attr{}
}
