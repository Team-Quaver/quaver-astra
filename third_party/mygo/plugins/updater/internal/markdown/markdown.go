// Package markdown parses the release notes of the update window. It
// knows what changelogs use: headings, paragraphs, nested lists, block
// quotes, fenced code, rules, emphasis, code spans, links and images.
// GitHub writes uploaded images as raw <img> tags, so those become
// images too, reading only src and alt; everything else HTML stays text,
// and links and images only go to http, https and mailto URLs, so notes
// cannot run code in the window.
package markdown

import (
	"html"
	"strconv"
	"strings"
	"unicode/utf8"
)

// BlockKind is what a Block is.
type BlockKind uint8

const (
	Paragraph BlockKind = iota
	Heading
	List
	Quote
	Code
	Rule
)

// Block is a block of release notes.
type Block struct {
	Kind BlockKind
	// Level is the level of a heading, from 1 to 6.
	Level int
	// Inlines are the text of a paragraph or heading.
	Inlines []Inline
	// Text is the text of fenced code.
	Text string
	// Ordered is set for a numbered list, whose Items hold the blocks of
	// each item; Blocks are those of a quote.
	Ordered bool
	Items   [][]Block
	Blocks  []Block
}

// InlineKind is what an Inline is.
type InlineKind uint8

const (
	Text InlineKind = iota
	CodeSpan
	Emphasis
	Strong
	Link
	Image
)

// Inline is a run of text in a paragraph or heading.
type Inline struct {
	Kind InlineKind
	// Text is the text of a Text or CodeSpan.
	Text string
	// Children are the text of an Emphasis, Strong or Link.
	Children []Inline
	// URL is where a Link goes: an http, https or mailto URL.
	URL string
}

// maxNestDepth bounds how deep quotes and lists may nest. Past it
// they flatten to text: notes are server-supplied, and unbounded
// recursion here is a fatal stack overflow, not a recoverable panic.
const maxNestDepth = 32

// Parse parses release notes.
func Parse(src string) []Block {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\t", "    ")
	return parseBlocks(strings.Split(src, "\n"), 0)
}

// parseBlocks parses lines as blocks.
func parseBlocks(lines []string, depth int) []Block {
	var blocks []Block
	var para []string
	flush := func() {
		if len(para) > 0 {
			blocks = append(blocks, Block{Kind: Paragraph, Inlines: parseInline(strings.Join(para, "\n"), 0)})
			para = nil
		}
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			flush()
			i++
		case isFence(trimmed):
			flush()
			fence := trimmed[:3]
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				code = append(code, lines[i])
			}
			i++
			blocks = append(blocks, Block{Kind: Code, Text: strings.Join(code, "\n")})
		case heading(trimmed) > 0:
			flush()
			n := heading(trimmed)
			text := strings.TrimRight(strings.TrimSpace(trimmed[n:]), "#")
			blocks = append(blocks, Block{Kind: Heading, Level: n, Inlines: parseInline(strings.TrimSpace(text), 0)})
			i++
		case isRule(trimmed):
			flush()
			blocks = append(blocks, Block{Kind: Rule})
			i++
		case strings.HasPrefix(trimmed, ">"):
			flush()
			var quote []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				q := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				quote = append(quote, strings.TrimPrefix(q, " "))
			}
			if depth < maxNestDepth {
				blocks = append(blocks, Block{Kind: Quote, Blocks: parseBlocks(quote, depth+1)})
			} else {
				blocks = append(blocks, Block{Kind: Paragraph, Inlines: parseInline(strings.Join(quote, "\n"), 0)})
			}
		default:
			if _, _, ok := listMarker(line); ok && depth < maxNestDepth && (len(para) == 0 || startsList(line)) {
				flush()
				var list Block
				list, i = parseList(lines, i, depth)
				blocks = append(blocks, list)
				continue
			}
			para = append(para, trimmed)
			i++
		}
	}
	flush()
	return blocks
}

// parseList parses the list starting at lines[i] and returns it with the
// index of the line after it.
func parseList(lines []string, i int, depth int) (Block, int) {
	indent, ordered, _ := listMarker(lines[i])
	list := Block{Kind: List, Ordered: ordered}
	for i < len(lines) {
		ind, ord, ok := listMarker(lines[i])
		if !ok || ind != indent || ord != ordered {
			break
		}
		// The item holds the rest of its first line, the lines indented to
		// its content, lists nested less deep than that, and the lines
		// that continue its paragraph.
		width := markerWidth(lines[i])
		item := []string{lines[i][width:]}
		blank := false
	lines:
		for i++; i < len(lines); i++ {
			line := lines[i]
			if strings.TrimSpace(line) == "" {
				blank = true
				item = append(item, "")
				continue
			}
			ind := leadingSpaces(line)
			_, _, marker := listMarker(line)
			switch {
			case ind >= width:
				item = append(item, line[width:])
			case ind > indent && marker:
				item = append(item, line[ind:])
			case !blank && !marker && !isBlockStart(line):
				item = append(item, strings.TrimSpace(line))
			default:
				break lines
			}
			blank = false
		}
		for len(item) > 0 && item[len(item)-1] == "" {
			item = item[:len(item)-1]
		}
		list.Items = append(list.Items, parseBlocks(item, depth+1))
	}
	return list, i
}

// listMarker reports whether line starts a list item, with the indentation
// of its marker and whether the list is ordered.
func listMarker(line string) (indent int, ordered, ok bool) {
	indent = leadingSpaces(line)
	rest := line[indent:]
	if len(rest) >= 2 && strings.ContainsRune("-*+", rune(rest[0])) && rest[1] == ' ' {
		return indent, false, !isRule(strings.TrimSpace(rest))
	}
	n := 0
	for n < len(rest) && n < 9 && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	if n > 0 && len(rest) > n+1 && (rest[n] == '.' || rest[n] == ')') && rest[n+1] == ' ' {
		return indent, true, true
	}
	return 0, false, false
}

// markerWidth returns the column where the content of the list item that
// line starts begins: after its marker and the space after it.
func markerWidth(line string) int {
	w := leadingSpaces(line)
	for w < len(line) && line[w] != ' ' {
		w++
	}
	start := w
	for w < len(line) && line[w] == ' ' && w-start < 4 {
		w++
	}
	return w
}

// startsList reports whether line starts a list item that may interrupt a
// paragraph: a bullet, or an ordered item numbered 1.
func startsList(line string) bool {
	indent, ordered, ok := listMarker(line)
	if !ok {
		return false
	}
	if !ordered {
		return true
	}
	rest := line[indent:]
	return strings.HasPrefix(rest, "1. ") || strings.HasPrefix(rest, "1) ")
}

func isBlockStart(line string) bool {
	t := strings.TrimSpace(line)
	return heading(t) > 0 || isFence(t) || isRule(t) || strings.HasPrefix(t, ">")
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func heading(t string) int {
	n := 0
	for n < len(t) && n < 7 && t[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || (len(t) > n && t[n] != ' ') {
		return 0
	}
	return n
}

func isFence(t string) bool { return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") }

func isRule(t string) bool {
	if len(t) < 3 || !strings.ContainsRune("-*_", rune(t[0])) {
		return false
	}
	n := 0
	for _, c := range t {
		switch {
		case c == rune(t[0]):
			n++
		case c != ' ':
			return false
		}
	}
	return n >= 3
}

// maxInlineDepth bounds how deep links and emphasis may nest:
// past it the rest is text. It also bounds parseLink's bracket
// scan, so bracket floods bail early instead of rescanning per '['.
const maxInlineDepth = 32

// inlines collects the inlines of a text, merging runs of text. The
// run being collected is a builder: notes come from the update feed, and
// growing a string per character would take quadratic time.
type inlines struct {
	list []Inline
	run  strings.Builder
}

func (in *inlines) text(s string) { in.run.WriteString(s) }

// add adds an inline other than text, after the run of text before it.
func (in *inlines) add(x Inline) {
	in.flush()
	in.list = append(in.list, x)
}

func (in *inlines) flush() {
	if in.run.Len() > 0 {
		in.list = append(in.list, Inline{Kind: Text, Text: in.run.String()})
		in.run.Reset()
	}
}

// done returns the inlines collected.
func (in *inlines) done() []Inline {
	in.flush()
	return in.list
}

// link adds children linked to href, or the children alone when the URL is
// not one the window opens.
func (in *inlines) link(href string, children []Inline) {
	if !SafeURL(href) {
		for _, c := range children {
			if c.Kind == Text {
				in.text(c.Text)
			} else {
				in.add(c)
			}
		}
		return
	}
	in.add(Inline{Kind: Link, URL: href, Children: children})
}

// parseInline parses the text of a paragraph or heading.
func parseInline(s string, depth int) []Inline {
	if depth >= maxInlineDepth {
		return []Inline{{Kind: Text, Text: s}}
	}
	var in inlines
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && isPunct(s[i+1]):
			in.text(s[i+1 : i+2])
			i += 2
			continue
		case c == '\n':
			in.text(" ")
			i++
			continue
		case c == '`':
			n := run(s[i:], '`')
			if end := strings.Index(s[i+n:], s[i:i+n]); end >= 0 {
				code := strings.TrimSpace(strings.ReplaceAll(s[i+n:i+n+end], "\n", " "))
				in.add(Inline{Kind: CodeSpan, Text: code})
				i += n + end + n
				continue
			}
			in.text(s[i : i+n])
			i += n
			continue
		case c == '[' || c == '!' && strings.HasPrefix(s[i:], "!["):
			image := c == '!'
			start := i
			if image {
				start++
			}
			if text, href, n, ok := parseLink(s[start:]); ok {
				if image {
					if SafeURL(href) {
						in.add(Inline{Kind: Image, Text: text, URL: href})
					} else {
						in.text(text)
					}
				} else {
					in.link(href, parseInline(text, depth+1))
				}
				i = start + n
				continue
			}
		case c == '<':
			if img, n, ok := parseHTMLImage(s[i:]); n > 0 {
				if ok {
					in.add(img)
				} else {
					in.text(s[i : i+n])
				}
				i += n
				continue
			}
			if end := strings.IndexByte(s[i:], '>'); end > 0 {
				if u := s[i+1 : i+end]; !strings.ContainsAny(u, " <") && SafeURL(u) {
					in.link(u, []Inline{{Kind: Text, Text: u}})
					i += end + 1
					continue
				}
			}
		case c == '*' || c == '_':
			n := min(run(s[i:], c), 2)
			if c == '_' && i > 0 && isWord(s[i-1]) {
				break
			}
			delim := s[i : i+n]
			rest := s[i+n:]
			if rest != "" && rest[0] != ' ' && rest[0] != '\n' {
				if end := closing(rest, delim); end > 0 {
					kind := Emphasis
					if n == 2 {
						kind = Strong
					}
					in.add(Inline{Kind: kind, Children: parseInline(rest[:end], depth+1)})
					i += n + end + n
					continue
				}
			}
			in.text(delim)
			i += n
			continue
		case c == 'h' && (i == 0 || !isWord(s[i-1])) && (strings.HasPrefix(s[i:], "https://") || strings.HasPrefix(s[i:], "http://")):
			end := i
			for end < len(s) && s[end] > ' ' && s[end] != '<' {
				end++
			}
			u := strings.TrimRight(s[i:end], ".,:;!?\"')")
			if strings.Count(u, "(") > strings.Count(u, ")") && end > i+len(u) && s[i+len(u)] == ')' {
				u += ")"
			}
			in.link(u, []Inline{{Kind: Text, Text: u}})
			i += len(u)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		in.text(s[i : i+size])
		i += size
	}
	return in.done()
}

// parseLink parses "[text](url)" or `[text](url "title")` at the start of
// s, returning the text, the URL and the length of the link.
func parseLink(s string) (text, href string, n int, ok bool) {
	depth := 0
	end := -1
	for i := 0; i < len(s) && end < 0; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
			if depth > maxInlineDepth {
				return "", "", 0, false
			}
		case ']':
			if depth--; depth == 0 {
				end = i
			}
		}
	}
	if end < 0 || !strings.HasPrefix(s[end+1:], "(") {
		return "", "", 0, false
	}
	close := strings.IndexByte(s[end+2:], ')')
	if close < 0 {
		return "", "", 0, false
	}
	dest := strings.TrimSpace(s[end+2 : end+2+close])
	if sp := strings.IndexAny(dest, " \n"); sp >= 0 {
		dest = dest[:sp] // drop the title
	}
	dest = strings.TrimSuffix(strings.TrimPrefix(dest, "<"), ">")
	return s[1:end], dest, end + 2 + close + 1, true
}

// maxHTMLTag bounds the scan of a raw <img> tag. Notes come from the
// update feed: a flood of "<img" that never closes must not rescan the
// rest of the document from every position.
const maxHTMLTag = 4096

// parseHTMLImage parses a raw <img ...> tag at the start of s, as GitHub
// writes uploaded images in release notes. It reads only src and alt,
// requires src to be a URL the window may open, and returns the length
// consumed. When s starts with a candidate <img tag that is malformed or
// has an unsafe src, n is still non-zero so the tag stays literal text.
func parseHTMLImage(s string) (Inline, int, bool) {
	var zero Inline
	if len(s) < 5 || !strings.EqualFold(s[1:4], "img") {
		return zero, 0, false
	}
	switch s[4] {
	case ' ', '\t', '\n', '\r', '/', '>':
	default:
		return zero, 0, false
	}
	limit := min(len(s), maxHTMLTag)
	quote := byte(0)
	end := -1
	for i := 4; i < limit; i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '<':
			return zero, limit, false
		case '>':
			end = i
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return zero, limit, false
	}
	var src, alt string
	hasSrc := false
	for p := 5; p < end; {
		for p < end && isHTMLSpace(s[p]) {
			p++
		}
		if p >= end {
			break
		}
		if s[p] == '/' {
			p++
			continue
		}
		start := p
		for p < end && !isHTMLSpace(s[p]) && s[p] != '=' && s[p] != '/' {
			p++
		}
		if p == start {
			p++
			continue
		}
		name := strings.ToLower(s[start:p])
		for p < end && isHTMLSpace(s[p]) {
			p++
		}
		value := ""
		if p < end && s[p] == '=' {
			p++
			for p < end && isHTMLSpace(s[p]) {
				p++
			}
			if p < end && (s[p] == '"' || s[p] == '\'') {
				q := s[p]
				p++
				start = p
				for p < end && s[p] != q {
					p++
				}
				value = s[start:p]
				if p < end {
					p++
				}
			} else {
				start = p
				for p < end && !isHTMLSpace(s[p]) {
					p++
				}
				value = s[start:p]
			}
		}
		switch name {
		case "src":
			if !hasSrc {
				src = html.UnescapeString(value)
				hasSrc = true
			}
		case "alt":
			if alt == "" {
				alt = html.UnescapeString(value)
			}
		}
	}
	src = strings.TrimSpace(src)
	if !SafeURL(src) {
		return zero, end + 1, false
	}
	return Inline{Kind: Image, Text: alt, URL: src}, end + 1, true
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// SafeURL reports whether u is a URL the window opens: http, https or
// mailto.
func SafeURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "mailto:")
}

// closing returns the index of the delimiter closing an emphasis in s.
func closing(s, delim string) int {
	for i := 1; i+len(delim) <= len(s); i++ {
		switch {
		case s[i] == '`':
			// Code spans take precedence.
			n := run(s[i:], '`')
			if end := strings.Index(s[i+n:], s[i:i+n]); end >= 0 {
				i += n + end + n - 1
			}
		case s[i] == '\\':
			i++
		case strings.HasPrefix(s[i:], delim) && s[i-1] != ' ' && s[i-1] != '\n':
			if len(delim) == 1 && i+1 < len(s) && s[i+1] == delim[0] {
				i++ // part of a strong delimiter
				continue
			}
			if delim[0] == '_' && i+len(delim) < len(s) && isWord(s[i+len(delim)]) {
				continue
			}
			return i
		}
	}
	return -1
}

func run(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

func isPunct(c byte) bool { return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0 }

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

// HTML renders blocks as HTML, escaping all their text.
func HTML(blocks []Block) string {
	var b strings.Builder
	writeBlocks(&b, blocks, false)
	return b.String()
}

// writeBlocks renders blocks. tight renders paragraphs without <p>, apart
// by <br>, as in the items of a list.
func writeBlocks(b *strings.Builder, blocks []Block, tight bool) {
	paras := 0
	for _, bl := range blocks {
		switch bl.Kind {
		case Paragraph:
			if !tight {
				b.WriteString("<p>")
				writeInlines(b, bl.Inlines)
				b.WriteString("</p>")
			} else {
				if paras > 0 {
					b.WriteString("<br>")
				}
				writeInlines(b, bl.Inlines)
			}
			paras++
		case Heading:
			tag := "h" + strconv.Itoa(bl.Level)
			b.WriteString("<" + tag + ">")
			writeInlines(b, bl.Inlines)
			b.WriteString("</" + tag + ">")
		case List:
			tag := "ul"
			if bl.Ordered {
				tag = "ol"
			}
			b.WriteString("<" + tag + ">")
			for _, item := range bl.Items {
				b.WriteString("<li>")
				writeBlocks(b, item, true)
				b.WriteString("</li>")
			}
			b.WriteString("</" + tag + ">")
		case Quote:
			b.WriteString("<blockquote>")
			writeBlocks(b, bl.Blocks, false)
			b.WriteString("</blockquote>")
		case Code:
			b.WriteString("<pre><code>" + html.EscapeString(bl.Text) + "</code></pre>")
		case Rule:
			b.WriteString("<hr>")
		}
	}
}

func writeInlines(b *strings.Builder, inlines []Inline) {
	for _, in := range inlines {
		switch in.Kind {
		case Text:
			b.WriteString(html.EscapeString(in.Text))
		case CodeSpan:
			b.WriteString("<code>" + html.EscapeString(in.Text) + "</code>")
		case Emphasis, Strong:
			tag := "em"
			if in.Kind == Strong {
				tag = "strong"
			}
			b.WriteString("<" + tag + ">")
			writeInlines(b, in.Children)
			b.WriteString("</" + tag + ">")
		case Link:
			b.WriteString(`<a href="` + html.EscapeString(in.URL) + `">`)
			writeInlines(b, in.Children)
			b.WriteString("</a>")
		case Image:
			b.WriteString(`<img src="` + html.EscapeString(in.URL) + `" alt="` + html.EscapeString(in.Text) + `">`)
		}
	}
}
