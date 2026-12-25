package richtext

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// HTML returns t as HTML: paragraphs, headings, lists (task lists with
// check boxes), quotations and blocks of code, and runs in the tags and
// styles of their attributes, as browsers, mail and word processors paste
// it.
func (t Text) HTML() string {
	return string(t.htmlBytes())
}

// simpleHTMLEncoder streams HTML for documents without quotations or code blocks,
// avoiding an intermediate []Paragraph/[]Run allocation.
type simpleHTMLEncoder struct {
	buf     []byte
	openBuf [8]string
	open    []string
}

func (e *simpleHTMLEncoder) init(capHint int) {
	e.buf = make([]byte, 0, capHint)
	e.buf = append(e.buf, `<meta charset="utf-8">`...)
	e.open = e.openBuf[:0]
}

func (e *simpleHTMLEncoder) closeLists(depth int) {
	for len(e.open) > depth {
		e.buf = append(e.buf, "</li></"...)
		e.buf = append(e.buf, e.open[len(e.open)-1]...)
		e.buf = append(e.buf, '>')
		e.open = e.open[:len(e.open)-1]
	}
}

func (e *simpleHTMLEncoder) writePara(st ParagraphStyle, runs []Run) {
	if st.List == NoList {
		e.closeLists(min(st.Indent, len(e.open)))
	}
	align := ""
	switch st.Align {
	case AlignCenter:
		align = ` style="text-align:center"`
	case AlignEnd:
		align = ` style="text-align:right"`
	}
	if st.List != NoList {
		tag := "ul"
		if st.List == Numbers {
			tag = "ol"
		}
		depth := st.Indent + 1
		if len(e.open) >= depth && e.open[depth-1] != tag {
			e.closeLists(depth - 1)
		}
		if len(e.open) >= depth {
			e.closeLists(depth)
			e.buf = append(e.buf, "</li>"...)
		} else {
			for len(e.open) < depth {
				e.buf = append(e.buf, '<')
				e.buf = append(e.buf, tag...)
				e.buf = append(e.buf, '>')
				e.open = append(e.open, tag)
				if len(e.open) < depth {
					e.buf = append(e.buf, "<li>"...)
				}
			}
		}
		e.buf = append(e.buf, "<li"...)
		e.buf = append(e.buf, align...)
		e.buf = append(e.buf, '>')
		if st.List == Tasks {
			if st.Checked {
				e.buf = append(e.buf, `<input type="checkbox" checked disabled> `...)
			} else {
				e.buf = append(e.buf, `<input type="checkbox" disabled> `...)
			}
		}
		if len(runs) == 0 {
			e.buf = append(e.buf, "<br>"...)
		}
		e.buf = appendHTMLRuns(e.buf, runs, false)
		return
	}
	tag := blockTag(st)
	e.buf = append(e.buf, '<')
	e.buf = append(e.buf, tag...)
	e.buf = append(e.buf, align...)
	e.buf = append(e.buf, '>')
	if len(runs) == 0 {
		e.buf = append(e.buf, "<br>"...)
	}
	// A header row goes as bold text where runs have no weight of their own,
	// without mutating the caller's slice.
	e.buf = appendHTMLRuns(e.buf, runs, st.Row == HeaderRow)
	e.buf = append(e.buf, "</"...)
	e.buf = append(e.buf, tag...)
	e.buf = append(e.buf, '>')
}

func (e *simpleHTMLEncoder) finish() []byte {
	e.closeLists(0)
	return e.buf
}

func (t Text) htmlBytes() []byte {
	_, est, complex := estimateClipSizes("", t)
	if complex {
		return paragraphsHTMLBytesSized(t.collectParagraphs(), est)
	}
	var enc simpleHTMLEncoder
	enc.init(est)
	var cur seqCursor[richPara]
	cur.init(t.seq(), 0)
	var runsBuf [16]Run
	rope.TextOf(t.text).EachLine(0, t.ParagraphCount(), func(_ int, _ int, line string) bool {
		p := cur.next()
		if p == nil {
			return false
		}
		var runs []Run
		if p.n > 0 && len(line) > 0 {
			runs = appendParaRuns(runsBuf[:0], p, line)
		}
		enc.writePara(p.style, runs)
		return true
	})
	return enc.finish()
}

func (t Text) collectParagraphs() []Paragraph {
	n := t.ParagraphCount()
	totalRuns := 0
	seqEach(t.seq(), 0, func(_ int, p *richPara) bool {
		totalRuns += paraContentRuns(p)
		return true
	})
	paras := make([]Paragraph, 0, n)
	allRuns := make([]Run, 0, totalRuns)
	var cur seqCursor[richPara]
	cur.init(t.seq(), 0)
	rope.TextOf(t.text).EachLine(0, n, func(_ int, _ int, line string) bool {
		p := cur.next()
		if p == nil {
			return false
		}
		par := Paragraph{Style: p.style}
		if p.n > 0 {
			from := len(allRuns)
			allRuns = appendParaRuns(allRuns, p, line)
			par.Runs = allRuns[from:len(allRuns):len(allRuns)]
		}
		paras = append(paras, par)
		return true
	})
	return paras
}

func paragraphsHTMLBytesSized(paras []Paragraph, capHint int) []byte {
	buf := make([]byte, 0, capHint)
	buf = append(buf, `<meta charset="utf-8">`...)
	return appendHTMLBlocks(buf, paras)
}

var htmlSpecial = [256]bool{
	'&':  true,
	'\'': true,
	'<':  true,
	'>':  true,
	'"':  true,
}

func appendHTMLEscaped(buf []byte, s string) []byte {
	start := 0
	for i := range len(s) {
		if !htmlSpecial[s[i]] {
			continue
		}
		var esc string
		switch s[i] {
		case '&':
			esc = "&amp;"
		case '\'':
			esc = "&#39;"
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '"':
			esc = "&#34;"
		}
		buf = append(buf, s[start:i]...)
		buf = append(buf, esc...)
		start = i + 1
	}
	return append(buf, s[start:]...)
}

// appendHTMLBlocks writes paragraphs as HTML blocks; those of a quotation in a
// blockquote, whatever they are.
func appendHTMLBlocks(buf []byte, paras []Paragraph) []byte {
	e := simpleHTMLEncoder{buf: buf}
	e.open = e.openBuf[:0]
	var quotedBuf [8]Paragraph
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		st := p.Style
		switch {
		case st.Quote:
			// What is under an item goes in it, a quotation too, the lists
			// to its depth open.
			e.closeLists(min(st.Indent, len(e.open)))
			j := i
			quoted := quotedBuf[:0]
			under := len(e.open)
			for ; j < len(paras) && paras[j].Style.Quote && paras[j].Style.Indent >= under; j++ {
				q := paras[j]
				q.Style.Indent -= under
				q.Style.QuoteDepth = q.Style.quoteDepth() - 1
				q.Style.Quote = q.Style.QuoteDepth > 0
				quoted = append(quoted, q)
			}
			e.buf = append(e.buf, "<blockquote>"...)
			e.buf = appendHTMLBlocks(e.buf, quoted)
			e.buf = append(e.buf, "</blockquote>"...)
			i = j - 1
		case st.List == NoList && st.CodeBlock:
			e.closeLists(min(st.Indent, len(e.open)))
			e.buf = append(e.buf, "<pre><code"...)
			if f := strings.Fields(st.CodeInfo); len(f) > 0 {
				// As CommonMark writes a block's language.
				e.buf = append(e.buf, ` class="language-`...)
				e.buf = appendHTMLEscaped(e.buf, f[0])
				e.buf = append(e.buf, '"')
			}
			e.buf = append(e.buf, '>')
			empty := false
			// One block per depth and language: a code paragraph dedented out
			// of a list item is not a line of the block under it.
			for ; i < len(paras) && sameCodeBlock(st, paras[i].Style); i++ {
				empty = true
				for _, r := range paras[i].Runs {
					e.buf = appendHTMLEscaped(e.buf, r.Text)
					empty = empty && r.Text == ""
				}
				if i+1 < len(paras) && sameCodeBlock(st, paras[i+1].Style) {
					e.buf = append(e.buf, '\n')
				}
			}
			i--
			// A last line that is empty shows only with a line break
			// after it.
			if empty {
				e.buf = append(e.buf, '\n')
			}
			e.buf = append(e.buf, "</code></pre>"...)
		default:
			e.writePara(st, p.Runs)
		}
	}
	return e.finish()
}

// preLanguage returns the language of a <pre>, as its class or its
// code's names it: language-go, as CommonMark writes it, or lang-go.
func preLanguage(n *xhtml.Node) string {
	nodes := []*xhtml.Node{n}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode {
			if c.DataAtom == atom.Code {
				nodes = append(nodes, c)
			}
			break
		}
	}
	for _, n := range nodes {
		for class := range strings.FieldsSeq(attr(n, "class")) {
			for _, prefix := range []string{"language-", "lang-"} {
				if lang, ok := strings.CutPrefix(class, prefix); ok && lang != "" {
					return lang
				}
			}
		}
	}
	return ""
}

// imageSide returns the width or height an img's attribute gives, or 0.
func imageSide(s string) float32 {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 32)
	if err != nil {
		return 0
	}
	return side(float32(v))
}

// side returns v as an attachment's width or height: 0, for its picture's,
// unless it is a size, not negative, infinite or not a number.
func side(v float32) float32 {
	if !(v > 0) || v > 1e5 {
		return 0
	}
	return v
}

// maxImagePixels is how many pixels a pasted picture may have, so a small
// file that claims a huge size takes no gigabytes to decode.
const maxImagePixels = 1 << 25

// smallImage reports whether the picture of data is small enough to decode.
func smallImage(data []byte) bool {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= maxImagePixels
}

// safeLink returns a link's URL, or "" for one that runs a script where a
// browser opens it: javascript:, vbscript: and data:, written as browsers
// read them, with spaces before and tabs or newlines within.
func safeLink(s string) string {
	lo, hi := 0, len(s)
	for lo < hi && s[lo] <= ' ' {
		lo++
	}
	for hi > lo && s[hi-1] <= ' ' {
		hi--
	}
	s = s[lo:hi]
	if s == "" {
		return ""
	}
	if hasUnsafeScheme(s, "javascript:") || hasUnsafeScheme(s, "vbscript:") || hasUnsafeScheme(s, "data:") {
		return ""
	}
	return s
}

func hasUnsafeScheme(s, prefix string) bool {
	j := 0
	for i := 0; i < len(s) && j < len(prefix); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			if c == '\t' || c == '\n' || c == '\r' {
				continue
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != prefix[j] {
				return false
			}
			j++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if unicode.ToLower(r) != rune(prefix[j]) {
			return false
		}
		j++
	}
	return j == len(prefix)
}

// blockTag returns the tag of a paragraph of style st: p, or h1 to h6.
func blockTag(st ParagraphStyle) string {
	switch st.Heading {
	case 1:
		return "h1"
	case 2:
		return "h2"
	case 3:
		return "h3"
	case 4:
		return "h4"
	case 5:
		return "h5"
	default:
		if st.Heading > 0 {
			return "h6"
		}
		return "p"
	}
}

// appendHTMLRuns writes runs as HTML: a link around the tags of the formats,
// and a span with the styles of fonts and colors. When forceBold is true,
// runs with zero weight render bold.
func appendHTMLRuns(buf []byte, runs []Run, forceBold bool) []byte {
	runs = shownSpaces(runs)
	for i := 0; i < len(runs); i++ {
		r := runs[i]
		a := r.Attributes
		if a.Link != "" {
			if link := safeLink(a.Link); link != "" {
				buf = append(buf, `<a href="`...)
				buf = appendHTMLEscaped(buf, link)
				buf = append(buf, `">`...)
				for ; i < len(runs) && runs[i].Attributes.Link == a.Link; i++ {
					buf = appendHTMLRun(buf, runs[i], forceBold)
				}
				i--
				buf = append(buf, "</a>"...)
				continue
			}
		}
		buf = appendHTMLRun(buf, r, forceBold)
	}
	return buf
}

func appendHTMLRun(buf []byte, r Run, forceBold bool) []byte {
	a := r.Attributes
	if forceBold && a.Weight == 0 {
		a.Weight = 700
	}
	if at := a.Attachment; at != nil {
		w, h := at.size()
		buf = append(buf, `<img src="`...)
		buf = appendHTMLEscaped(buf, at.URL)
		buf = append(buf, `" alt="`...)
		buf = appendHTMLEscaped(buf, at.Name)
		buf = append(buf, `" width="`...)
		buf = strconv.AppendInt(buf, int64(int(w+0.5)), 10)
		buf = append(buf, `" height="`...)
		buf = strconv.AppendInt(buf, int64(int(h+0.5)), 10)
		return append(buf, `">`...)
	}
	hasStyle := a.Font != "" || a.Size > 0 || a.Color.A > 0 || a.Background.A > 0 || (a.Weight > 0 && a.Weight != 400 && a.Weight != 700)
	if hasStyle {
		buf = append(buf, `<span style="`...)
		sep := false
		if a.Font != "" {
			buf = append(buf, "font-family:"...)
			buf = appendHTMLEscaped(buf, cssFamily(a.Font))
			sep = true
		}
		if a.Size > 0 {
			if sep {
				buf = append(buf, ';')
			}
			buf = append(buf, "font-size:"...)
			buf = strconv.AppendFloat(buf, float64(a.Size), 'g', 4, 32)
			buf = append(buf, "px"...)
			sep = true
		}
		if a.Color.A > 0 {
			if sep {
				buf = append(buf, ';')
			}
			buf = append(buf, "color:"...)
			buf = appendCSSColor(buf, a.Color)
			sep = true
		}
		if a.Background.A > 0 {
			if sep {
				buf = append(buf, ';')
			}
			buf = append(buf, "background-color:"...)
			buf = appendCSSColor(buf, a.Background)
			sep = true
		}
		if a.Weight > 0 && a.Weight != 400 && a.Weight != 700 {
			if sep {
				buf = append(buf, ';')
			}
			buf = append(buf, "font-weight:"...)
			buf = strconv.AppendInt(buf, int64(a.Weight), 10)
		}
		buf = append(buf, `">`...)
	}
	var tags [5]string
	ntags := 0
	if a.Weight == 700 {
		tags[ntags] = "b"
		ntags++
		buf = append(buf, "<b>"...)
	}
	if a.Italic {
		tags[ntags] = "i"
		ntags++
		buf = append(buf, "<i>"...)
	}
	if a.Underline {
		tags[ntags] = "u"
		ntags++
		buf = append(buf, "<u>"...)
	}
	if a.Strikethrough {
		tags[ntags] = "s"
		ntags++
		buf = append(buf, "<s>"...)
	}
	if a.Code {
		tags[ntags] = "code"
		ntags++
		buf = append(buf, "<code>"...)
	}
	for rest := r.Text; ; {
		part, after, more := strings.Cut(rest, string(LineSeparator))
		buf = appendHTMLEscaped(buf, part)
		if !more {
			break
		}
		buf = append(buf, "<br>"...)
		rest = after
	}
	for k := ntags - 1; k >= 0; k-- {
		buf = append(buf, "</"...)
		buf = append(buf, tags[k]...)
		buf = append(buf, '>')
	}
	if hasStyle {
		buf = append(buf, "</span>"...)
	}
	return buf
}

func appendCSSColor(buf []byte, c style.Color) []byte {
	const hex = "0123456789abcdef"
	if c.A == 255 {
		return append(buf, '#', hex[c.R>>4], hex[c.R&0xf], hex[c.G>>4], hex[c.G&0xf], hex[c.B>>4], hex[c.B&0xf])
	}
	return fmt.Appendf(buf, "rgba(%d,%d,%d,%.3g)", c.R, c.G, c.B, float32(c.A)/255)
}

// shownSpaces returns runs with the spaces that HTML leaves out, at the ends
// of a line and before another one, as no-break ones, as browsers copy them.
func shownSpaces(runs []Run) []Run {
	if !hidesSpaces(runs) {
		return runs
	}
	const sep = string(LineSeparator)
	var line strings.Builder
	line.WriteString(sep)
	for _, r := range runs {
		line.WriteString(r.Text)
	}
	line.WriteString(sep)
	text := line.String()
	out := slices.Clone(runs)
	at := len(sep)
	for i, r := range runs {
		var b strings.Builder
		for _, c := range []byte(r.Text) {
			before, after := text[:at], text[at+1:]
			if c == ' ' && (strings.HasSuffix(before, sep) || strings.HasPrefix(after, sep) || strings.HasPrefix(after, " ")) {
				b.WriteString("\u00a0")
			} else {
				b.WriteByte(c)
			}
			at++
		}
		out[i].Text = b.String()
	}
	return out
}

// hidesSpaces reports whether HTML leaves out a space of runs.
func hidesSpaces(runs []Run) bool {
	const sep = string(LineSeparator)
	// What is before the next byte: a space, or a line's start.
	space, start := false, true
	for _, r := range runs {
		for i := 0; i < len(r.Text); i++ {
			switch c := r.Text[i]; {
			case c == ' ':
				if space || start {
					return true
				}
				space = true
			case c == sep[0] && strings.HasPrefix(r.Text[i:], sep):
				if space {
					return true
				}
				start = true
				i += len(sep) - 1
			default:
				space, start = false, false
			}
		}
	}
	return space
}

// cssColor returns c as CSS.
func cssColor(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.3g)", c.R, c.G, c.B, float32(c.A)/255)
}

// cssFamily returns a family as CSS, quoted when it has a space.
func cssFamily(f string) string {
	if strings.ContainsAny(f, " ,") && !strings.ContainsAny(f, `"'`) {
		return `'` + f + `'`
	}
	return f
}

// parseCSSColor reads a CSS color: #rgb, #rrggbb, rgb() and rgba().
func parseCSSColor(s string) (style.Color, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "transparent" || s == "inherit" || s == "initial" {
		return style.Color{}, false
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		if len(h) != 6 && len(h) != 8 {
			return style.Color{}, false
		}
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return style.Color{}, false
		}
		if len(h) == 8 {
			return style.Color{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
		}
		return style.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
	}
	if inner, ok := strings.CutPrefix(s, "rgba("); ok {
		s = "rgb(" + inner
	}
	if inner, ok := strings.CutPrefix(s, "rgb("); ok {
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return style.Color{}, false
		}
		var c [4]float64
		c[3] = 1
		for i, p := range parts[:min(len(parts), 4)] {
			f, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
			if err != nil {
				return style.Color{}, false
			}
			if strings.HasSuffix(p, "%") {
				f = f / 100 * 255
				if i == 3 {
					f /= 255
				}
			}
			c[i] = f
		}
		if c[3] <= 0 {
			return style.Color{}, false
		}
		return style.RGBA(uint8(min(c[0], 255)), uint8(min(c[1], 255)), uint8(min(c[2], 255)), float32(min(c[3], 1))), true
	}
	return style.Color{}, false
}

// htmlBuilder builds a Text from the nodes of an HTML document.
type htmlBuilder struct {
	paras []Paragraph
	// cur is the paragraph being built, and started whether it has begun.
	cur     Paragraph
	started bool
	// space is set after whitespace, which collapses into one space.
	space bool
	// br is set after a <br>, until the next flush: a <br> that is the
	// last of a block starts no line, as browsers show it.
	br bool
	// lists are the lists open: their kinds.
	lists []ListKind
	// items are the list items open, innermost last: their depth in the
	// lists, and whether their first paragraph has ended, after which
	// what they hold is under them.
	items []openItem
	style ParagraphStyle
	pre   int
}

type openItem struct {
	depth int
	done  bool
}

// ParseHTML returns the attributed text of an HTML document or fragment,
// as a paste from a browser, mail or a word processor brings: paragraphs,
// headings, lists, task lists, quotations, blocks of code, alignment,
// bold, italic, underline, strikethrough, code and links. Fonts, sizes and
// colors are left out, as in Notes, so that what is pasted takes the
// editor's.
func ParseHTML(s string) Text {
	root, err := xhtml.Parse(strings.NewReader(s))
	if err != nil {
		return NewText(s)
	}
	b := htmlBuilder{space: true}
	b.node(root, Attributes{})
	b.flush()
	if len(b.paras) == 0 {
		return Text{}
	}
	// Leading and trailing empty paragraphs are the document's margins,
	// but for the lines of a block of code and the items of a list, as
	// Markdown keeps them.
	paras := b.paras
	for len(paras) > 1 {
		last := paras[len(paras)-1]
		if len(last.Runs) > 0 || last.Style.CodeBlock || last.Style.List != NoList {
			break
		}
		paras = paras[:len(paras)-1]
	}
	return TextOf(paras...)
}

// flush ends the paragraph being built.
func (b *htmlBuilder) flush() {
	b.br = false
	if !b.started {
		return
	}
	p := b.cur
	// A <br> that is the last of a block starts no line, as browsers show
	// it, and trailing whitespace of a paragraph is not shown.
	if n := len(p.Runs); n > 0 && b.pre == 0 {
		p.Runs[n-1].Text = strings.TrimSuffix(p.Runs[n-1].Text, string(LineSeparator))
		for ; n > 0; n-- {
			p.Runs[n-1].Text = strings.TrimRight(p.Runs[n-1].Text, " ")
			if p.Runs[n-1].Text != "" {
				break
			}
			p.Runs = p.Runs[:n-1]
		}
	}
	b.paras = append(b.paras, p)
	b.cur, b.started, b.space = Paragraph{}, false, true
	b.firstDone()
}

// firstDone ends the first paragraph of the innermost item, if it is in
// the innermost list: what the item holds after it is under it.
func (b *htmlBuilder) firstDone() {
	if n := len(b.items); n > 0 && b.items[n-1].depth == len(b.lists) {
		b.items[n-1].done = true
	}
}

// begin starts a paragraph of style, unless one is being built.
func (b *htmlBuilder) begin() {
	if !b.started {
		st := b.style
		if n := len(b.items); n > 0 && b.items[n-1].done && b.items[n-1].depth == len(b.lists) {
			// After an item's first paragraph, what it holds is under it,
			// as Markdown reads it.
			st.List, st.Checked, st.Indent = NoList, false, len(b.lists)
		}
		b.cur = Paragraph{Style: st}
		b.started = true
	}
}

// lineBreak adds a line break (<br>) within the paragraph being built, in
// attributes a.
func (b *htmlBuilder) lineBreak(a Attributes) {
	b.begin()
	// Whitespace around a line break is not shown.
	if n := len(b.cur.Runs); n > 0 {
		b.cur.Runs[n-1].Text = strings.TrimRight(b.cur.Runs[n-1].Text, " ")
	}
	b.cur.Runs = append(b.cur.Runs, Run{Text: string(LineSeparator), Attributes: a})
	b.space = true
}

// text adds text in attributes a.
func (b *htmlBuilder) text(s string, a Attributes) {
	if b.pre > 0 {
		for i, line := range strings.Split(s, "\n") {
			if i > 0 {
				b.begin()
				b.flush()
			}
			if line != "" {
				b.begin()
				b.cur.Runs = append(b.cur.Runs, Run{Text: line, Attributes: a})
			}
		}
		return
	}
	var out strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f' {
			if !b.space {
				out.WriteByte(' ')
				b.space = true
			}
			continue
		}
		if r == ' ' {
			r = ' '
		}
		out.WriteRune(r)
		b.space = false
	}
	if out.Len() == 0 {
		return
	}
	b.begin()
	b.cur.Runs = append(b.cur.Runs, Run{Text: out.String(), Attributes: a})
}

// node adds n and what it holds, in attributes a.
func (b *htmlBuilder) node(n *xhtml.Node, a Attributes) {
	switch n.Type {
	case xhtml.TextNode:
		b.text(n.Data, a)
		return
	case xhtml.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.node(c, a)
		}
		return
	}
	saved := b.style
	block := false
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Head, atom.Title, atom.Template, atom.Noscript:
		return
	case atom.Br:
		if b.pre > 0 {
			// A code block holds a paragraph per line.
			b.begin()
			b.flush()
			b.br = true
		} else {
			b.lineBreak(a)
		}
		return
	case atom.Img:
		src, alt := attr(n, "src"), attr(n, "alt")
		at := &Attachment{Name: alt, URL: src}
		at.Width, at.Height = imageSide(attr(n, "width")), imageSide(attr(n, "height"))
		if data, ok := strings.CutPrefix(src, "data:"); ok {
			if _, enc, ok := strings.Cut(data, ";base64,"); ok {
				if raw, err := base64.StdEncoding.DecodeString(enc); err == nil && smallImage(raw) {
					if bm, err := ui.DecodeBitmap(raw); err == nil {
						at.Image = bm
						at.URL = ""
					}
				}
			}
		}
		b.begin()
		x := a.extending()
		x.Attachment = at
		b.cur.Runs = append(b.cur.Runs, Run{Text: string(ObjectReplacement), Attributes: x})
		b.space = false
		return
	case atom.Input:
		if strings.EqualFold(attr(n, "type"), "checkbox") {
			b.begin()
			b.cur.Style.List = Tasks
			_, checked := hasAttr(n, "checked")
			b.cur.Style.Checked = checked
			b.space = true
		}
		return
	case atom.B, atom.Strong:
		a.Weight = 700
	case atom.I, atom.Em, atom.Cite, atom.Dfn:
		a.Italic = true
	case atom.U, atom.Ins:
		a.Underline = true
	case atom.S, atom.Strike, atom.Del:
		a.Strikethrough = true
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		if b.pre == 0 {
			a.Code = true
		}
	case atom.A:
		a.Link = safeLink(attr(n, "href"))
	case atom.Ul, atom.Ol:
		b.flush()
		// A list first in an item, which has no line of its own, ends its
		// first paragraph too.
		b.firstDone()
		kind := Bullets
		if n.DataAtom == atom.Ol {
			kind = Numbers
		}
		b.lists = append(b.lists, kind)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.node(c, a)
		}
		b.lists = b.lists[:len(b.lists)-1]
		b.flush()
		b.style = saved
		return
	case atom.Li:
		b.flush()
		kind := Bullets
		if k := len(b.lists); k > 0 {
			kind = b.lists[k-1]
		}
		b.style = ParagraphStyle{List: kind, Indent: max(len(b.lists)-1, 0), Align: saved.Align, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth}
		block = true
		b.items = append(b.items, openItem{depth: len(b.lists)})
		defer func() { b.items = b.items[:len(b.items)-1] }()
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Header, atom.Footer, atom.Main, atom.Aside, atom.Nav,
		atom.Figure, atom.Figcaption, atom.Tr, atom.Dt, atom.Dd, atom.Address, atom.Center:
		b.flush()
		block = true
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		b.flush()
		b.style = ParagraphStyle{Heading: int(n.Data[1] - '0'), Align: saved.Align, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth}
		block = true
	case atom.Blockquote:
		b.flush()
		if b.style.Quote {
			b.style.QuoteDepth = b.style.quoteDepth() + 1
		}
		b.style.Quote = true
		block = true
	case atom.Pre:
		b.flush()
		b.style = ParagraphStyle{CodeBlock: true, CodeInfo: preLanguage(n), Indent: saved.Indent, Quote: saved.Quote, QuoteDepth: saved.QuoteDepth}
		b.pre++
		defer func() { b.pre-- }()
		block = true
	case atom.Td, atom.Th:
		b.text(" ", a)
	}
	if style := attr(n, "style"); style != "" {
		a = applyCSS(style, a, &b.style, block)
	}
	if block {
		switch strings.ToLower(attr(n, "align")) {
		case "center":
			b.style.Align = AlignCenter
		case "right":
			b.style.Align = AlignEnd
		}
	}
	paras := len(b.paras)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.node(c, a)
	}
	if block {
		if n.DataAtom == atom.P && !b.started && !b.br && b.pre == 0 {
			// An empty paragraph shows as one; <p><br></p> as one too.
			b.begin()
		}
		if n.DataAtom == atom.Li && !b.started && len(b.paras) == paras {
			// An empty item too, but not one holding only a list.
			b.begin()
		}
		b.flush()
		b.style = saved
	}
}

// applyCSS applies the declarations of a style attribute to a run's
// attributes and, for a block, its paragraph's style: weights, italics,
// lines and alignment; fonts, sizes and colors are left out.
func applyCSS(style string, a Attributes, ps *ParagraphStyle, block bool) Attributes {
	for decl := range strings.SplitSeq(style, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(strings.ToLower(name))
		value = strings.TrimSpace(strings.ToLower(value))
		value = strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(value, "!important")), ";")
		switch name {
		case "font-weight":
			switch value {
			case "bold", "bolder":
				a.Weight = 700
			case "normal", "lighter":
				a.Weight = 0
			default:
				if w, err := strconv.Atoi(value); err == nil {
					if w >= 600 {
						a.Weight = 700
					} else {
						a.Weight = 0
					}
				}
			}
		case "font-style":
			a.Italic = value == "italic" || value == "oblique"
		case "text-decoration", "text-decoration-line":
			a.Underline = a.Underline || strings.Contains(value, "underline")
			a.Strikethrough = a.Strikethrough || strings.Contains(value, "line-through")
			if value == "none" {
				a.Underline, a.Strikethrough = false, false
			}
		case "text-align":
			if block {
				switch value {
				case "center":
					ps.Align = AlignCenter
				case "right", "end":
					ps.Align = AlignEnd
				case "left", "start", "justify":
					ps.Align = AlignStart
				}
			}
		}
	}
	return a
}

// attr returns the attribute key of n.
func attr(n *xhtml.Node, key string) string {
	v, _ := hasAttr(n, key)
	return v
}

func hasAttr(n *xhtml.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val, true
		}
	}
	return "", false
}
