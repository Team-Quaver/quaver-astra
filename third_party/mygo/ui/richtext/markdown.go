package richtext

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown returns t as CommonMark with GitHub's extensions: headings,
// lists and task lists, quotations, fenced blocks of code, **bold**,
// *italic*, ~~strikethrough~~, `code`, links and images; underlines are
// HTML's <u>, which Markdown keeps. Body paragraphs are apart by a blank
// line, so that they stay paragraphs, and a line separator (U+2028) in
// one is a new line; alignment, fonts and colors have no Markdown and are
// left out. Text is escaped only where it would read as Markdown, so what
// ParseMarkdown read comes back as it was written, as far as its marks
// are written the same way.
func (t Text) Markdown() string {
	var b strings.Builder
	paras := t.collectParagraphs()
	// open has the latest item of each list open, from the outside in, in
	// the quotation listQuote.
	var open []listLevel
	listQuote := ""
	prevList, prevEmpty := false, false
	for i := 0; i < len(paras); i++ {
		p := paras[i]
		st := p.Style
		quote := ""
		if st.Quote {
			quote = strings.Repeat("> ", st.quoteDepth())
		}
		under := ""
		block := st.CodeBlock || st.Row != NoRow || len(quote) > len(listQuote)
		if st.List == NoList {
			// Indented under an item, at the column of its text, which
			// keeps it in the item, a quotation in it too; not under one,
			// not at all: four spaces would make it code.
			k := 0
			if strings.HasPrefix(quote, listQuote) {
				k = itemsAbove(open, st.Indent)
			}
			if k > 0 && k == len(open) && prevList && prevEmpty && !block {
				// The blank line before it ends an empty item, which holds
				// no text under it.
				k--
			}
			open = open[:k]
			if k > 0 {
				under = strings.Repeat(" ", open[k-1].col)
			}
		}
		// nested is set for an item in another.
		nested := st.List != NoList && quote == listQuote && itemsAbove(open, st.Indent) > 0
		switch {
		case i > 0 && under != "" && block && prevList && prevEmpty:
			// An item that starts with code, a table or a quotation: a blank
			// line would end the empty item before it.
			b.WriteByte('\n')
		case (under != "" || nested && !prevList) && listQuote != "":
			// The line between goes on with the item's quotation, which a
			// blank line would end, and the item with it.
			b.WriteString("\n" + strings.TrimRight(listQuote, " ") + "\n")
		case nested && prevList && !prevEmpty && len(p.Runs) == 0 && itemsAbove(open, st.Indent) == len(open):
			// An empty item can't start a list right after the text of the
			// item it is in, which would take its marker, - as the underline
			// of a heading.
			b.WriteString("\n" + strings.TrimRight(quote, " ") + "\n")
		case i > 0 && !(st.List != NoList && prevList):
			b.WriteString("\n\n")
		case i > 0:
			b.WriteByte('\n')
		}
		// An empty task has its check box for text.
		prevList, prevEmpty = st.List != NoList, len(p.Runs) == 0 && st.List != Tasks
		if under != "" {
			quote = listQuote + under + quote[len(listQuote):]
		}
		switch {
		case st.Row != NoRow:
			end := tableEnd(paras, i)
			// quote holds the item's column when it is under one.
			writeMarkdownTable(&b, paras[i:end], quote)
			i = end - 1
			prevList = false
			continue
		case st.CodeBlock:
			// Backticks fence the block, tildes when its info string has
			// one, which a fence of backticks can't.
			info := codeInfo(st.CodeInfo)
			fence := "```"
			if strings.Contains(info, "`") {
				fence = "~~~"
			}
			// One pass over the block for its longest run of the
			// fence character: the fence is one longer, as codeSpan
			// fences a span. Rescanning per added backtick made
			// exporting a block quadratic in its longest run.
			longest, run := 0, 0
			for k := i; k < len(paras) && sameCodeBlock(st, paras[k].Style); k++ {
				for _, r := range plainOf(paras[k]) {
					if r == rune(fence[0]) {
						run++
						longest = max(longest, run)
					} else {
						run = 0
					}
				}
				run = 0
			}
			fence = strings.Repeat(fence[:1], max(3, longest+1))
			if strings.HasPrefix(info, fence[:1]) {
				// Not a longer fence.
				info = " " + info
			}
			b.WriteString(quote + fence + info + "\n")
			for ; i < len(paras) && sameCodeBlock(st, paras[i].Style); i++ {
				b.WriteString(quote + plainOf(paras[i]) + "\n")
			}
			i--
			b.WriteString(quote + fence)
			continue
		case st.Heading > 0:
			b.WriteString(quote + strings.Repeat("#", min(st.Heading, 6)) + " ")
		case st.List != NoList:
			if quote != listQuote {
				open, listQuote = open[:0], quote
			}
			// Nested in the item above it, however much deeper it is: four
			// spaces more would make it code, or text of that item.
			k := itemsAbove(open, st.Indent)
			indent, n := 4*k, 0
			if k > 0 {
				indent = max(indent, open[k-1].col)
			}
			if k < len(open) {
				n = open[k].n
			}
			b.WriteString(quote + strings.Repeat(" ", indent))
			col := indent + 2 // "- ", whose [ ] of a task is text
			switch st.List {
			case Numbers:
				n++
				s := strconv.Itoa(n)
				b.WriteString(s + ". ")
				col += len(s)
			case Tasks:
				if st.Checked {
					b.WriteString("- [x] ")
				} else {
					b.WriteString("- [ ] ")
				}
				n = 0
			default:
				b.WriteString("- ")
				n = 0
			}
			open = append(open[:k], listLevel{level: st.Indent, n: n, col: col})
		default:
			b.WriteString(quote)
		}
		if st.Heading > 0 {
			writeMarkdownRuns(&b, p.Runs, inHeading)
			continue
		}
		// The lines after a line separator go on at the column of the
		// paragraph's text, in its quotation, an item's past its marker.
		cont := quote
		if st.List != NoList {
			cont = quote + strings.Repeat(" ", open[len(open)-1].col)
		}
		var r strings.Builder
		writeMarkdownRuns(&r, p.Runs, inBody)
		s := r.String()
		if cont != "" {
			s = strings.ReplaceAll(s, "\n", "\n"+cont)
		}
		b.WriteString(s)
	}
	return b.String()
}

// listLevel is an item of a list Markdown is writing: its level, its number
// if it has one, and the column where its text starts.
type listLevel struct{ level, n, col int }

// itemsAbove returns how many of the items open a paragraph indented by
// indent is in: those of the levels above it.
func itemsAbove(open []listLevel, indent int) int {
	k := len(open)
	for k > 0 && open[k-1].level >= indent {
		k--
	}
	return k
}

// codeInfo returns a block of code's info string as its opening fence
// takes it, on its line, its backslashes and entities escaped, which
// Markdown reads in it.
var codeInfoReplacer = strings.NewReplacer("\r", " ", "\n", " ")

func codeInfo(s string) string {
	if strings.ContainsAny(s, "\r\n") {
		s = codeInfoReplacer.Replace(s)
	}
	s = strings.Trim(s, " \t")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s) && isASCIIPunct(s[i+1]):
			b.WriteByte('\\')
		case c == '&' && i+1 < len(s) && (s[i+1] == '#' || isASCIILetter(s[i+1])):
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// sameCodeBlock reports whether paragraphs of styles a and b, next to
// each other, are in one block of code: both code, of one info string, at
// the same depth of quotation and indentation.
func sameCodeBlock(a, b ParagraphStyle) bool {
	return a.CodeBlock && b.CodeBlock && a.CodeInfo == b.CodeInfo && a.quoteDepth() == b.quoteDepth() && a.Indent == b.Indent
}

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// lineSeparator breaks a line within a paragraph (LineSeparator).
const lineSeparator = LineSeparator

// plainOf returns the text of a paragraph.
func plainOf(p Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// mark is a Markdown mark around runs: a link (by its URL), bold, italic,
// strikethrough or underline, from the outside in. Code is a span of each
// run, fenced as its backticks need.
type mark struct {
	kind byte // 'a', 'b', 'i', 's', 'u'
	url  string
}

func marksOf(a Attributes) []mark {
	var m []mark
	if a.Link != "" {
		m = append(m, mark{kind: 'a', url: a.Link})
	}
	if a.Bold() {
		m = append(m, mark{kind: 'b'})
	}
	if a.Italic {
		m = append(m, mark{kind: 'i'})
	}
	if a.Strikethrough {
		m = append(m, mark{kind: 's'})
	}
	if a.Underline {
		m = append(m, mark{kind: 'u'})
	}
	return m
}

// open returns the mark's opening, as HTML when html: what Markdown
// cannot open or close where it is, as bold "foo." before "bar".
func (m mark) open(html bool) string {
	switch m.kind {
	case 'a':
		return "["
	case 'b':
		if html {
			return "<strong>"
		}
		return "**"
	case 'i':
		if html {
			return "<em>"
		}
		return "*"
	case 's':
		if html {
			return "<del>"
		}
		return "~~"
	case 'u':
		return "<u>"
	}
	return ""
}

func (m mark) close(html bool) string {
	switch m.kind {
	case 'a':
		return "](" + markdownURL(m.url) + ")"
	case 'u':
		return "</u>"
	}
	if html {
		return "</" + m.open(true)[1:]
	}
	return m.open(false)
}

// writeMarkdownRuns writes runs with their marks, opening and closing
// them as they change, whitespace outside them so that they flank words
// as CommonMark wants. Where a delimiter cannot open or close (bold
// "foo." right before "bar" is not **foo.**bar), its mark is written as
// HTML, which Markdown keeps: the runs written are read back to check,
// and those still read otherwise are written in HTML whole. What would
// start a block at the start of the paragraph is escaped, as the text
// of an item or a heading too.
//
// Text is first written escaped only where it would read as Markdown, a
// link whose text is its URL as the URL alone, which is kept if it reads
// back as runs; otherwise every character that could is escaped. With
// breaks, line separators are new lines, unless the runs written so
// don't read back: a line ending in spaces, a paragraph ending in one.
func writeMarkdownRuns(b *strings.Builder, runs []Run, in runsIn) {
	breaks := in == inBody && hasLineSeparator(runs)
	o := renderOpts{breaks: breaks, heading: in == inHeading}
	full, delims := renderRuns(runs, o)
	lo := o
	lo.light = true
	if light, ld := renderRuns(runs, lo); light != full {
		if s, ok := markdownOf(runs, lo, light, ld); ok {
			b.WriteString(s)
			return
		}
	}
	if s, ok := markdownOf(runs, o, full, delims); ok || !breaks {
		b.WriteString(s)
		return
	}
	writeMarkdownRuns(b, runs, inLine)
}

// runsIn is where writeMarkdownRuns writes runs.
type runsIn uint8

const (
	// inBody is a paragraph or an item, whose line separators are new
	// lines.
	inBody runsIn = iota
	// inHeading is a heading, whose closing #s are escaped.
	inHeading
	// inLine is a line, a cell's: line separators stay as they are.
	inLine
)

// markdownOf returns runs as Markdown, s and delims as renderRuns wrote
// them in o, their marks in HTML where they don't flank, and whether that
// reads back as runs, which is checked only for what o.light and o.breaks
// write.
func markdownOf(runs []Run, o renderOpts, s string, delims []delim) (string, bool) {
	check := o.light || o.breaks
	if len(delims) == 0 {
		return s, !check || readsAs(s, runs)
	}
	if readsAs(s, runs) {
		return s, true
	}
	o.html = map[delimKey]bool{}
	for _, d := range delims {
		if !d.flanks(s) {
			o.html[d.key] = true
		}
	}
	if len(o.html) > 0 {
		s2, _ := renderRuns(runs, o)
		if readsAs(s2, runs) {
			return s2, true
		}
	}
	for _, d := range delims {
		o.html[d.key] = true
	}
	s, _ = renderRuns(runs, o)
	return s, !check || readsAs(s, runs)
}

// hasLineSeparator reports whether text of runs, outside code, breaks a
// line.
func hasLineSeparator(runs []Run) bool {
	for _, r := range runs {
		if !r.Attributes.Code && strings.ContainsRune(r.Text, lineSeparator) {
			return true
		}
	}
	return false
}

// delimKey names a mark written in Markdown: the run it opens at and its
// kind.
type delimKey struct {
	run  int
	kind byte
}

// delim is where a mark's delimiters are in what renderRuns wrote.
type delim struct {
	key                 delimKey
	char                byte
	open, close, length int
}

// flanks reports whether the delimiters can open and close where they
// are, as CommonMark's rules of flanking say, the runs of the same
// character around them taken together.
func (d delim) flanks(s string) bool {
	return canFlank(s, d.open, d.length, d.char, true) && canFlank(s, d.close, d.length, d.char, false)
}

func canFlank(s string, at, n int, c byte, left bool) bool {
	from, to := at, at+n
	for from > 0 && s[from-1] == c {
		from--
	}
	for to < len(s) && s[to] == c {
		to++
	}
	before, after := ' ', ' '
	if from > 0 {
		before, _ = utf8.DecodeLastRuneInString(s[:from])
	}
	if to < len(s) {
		after, _ = utf8.DecodeRuneInString(s[to:])
	}
	if !left {
		before, after = after, before
	}
	// Left-flanking: not before whitespace, and not before punctuation
	// unless after whitespace or punctuation; right-flanking mirrored.
	return !unicode.IsSpace(after) && (!isMarkdownPunct(after) || unicode.IsSpace(before) || isMarkdownPunct(before))
}

func isMarkdownPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// renderOpts are how renderRuns writes runs.
type renderOpts struct {
	// html has the marks written in HTML.
	html map[delimKey]bool
	// light escapes only what may read as Markdown where it is, and
	// writes a link whose text is its URL as the URL alone, which GitHub
	// links: what it writes is to be read back.
	light bool
	// breaks writes line separators outside code as new lines.
	breaks bool
	// heading escapes the #s at the end, which would close a heading.
	heading bool
}

// spaceEntities writes spaces and tabs as entities, which Markdown keeps
// where it takes them off: at the start and the end of a line.
var spaceEntities = strings.NewReplacer(" ", "&#32;", "\t", "&#9;")

// renderRuns writes runs as o says, and returns where the delimiters of
// the marks not in HTML are.
func renderRuns(runs []Run, o renderOpts) (string, []delim) {
	var b strings.Builder
	type opened struct {
		mark
		key  delimKey
		at   int
		bare bool // a link written as its URL alone
	}
	var open []opened
	var delims []delim
	pending := ""
	// lineStart is set at the start of a line, where what would start a
	// block is escaped.
	lineStart := true
	closeTo := func(n int) {
		for len(open) > n {
			op := open[len(open)-1]
			open = open[:len(open)-1]
			if op.bare {
				continue
			}
			h := o.html[op.key]
			c := op.close(h)
			if !h && (op.kind == 'b' || op.kind == 'i' || op.kind == 's') {
				delims = append(delims, delim{key: op.key, char: c[0], open: op.at, close: b.Len(), length: len(c)})
			}
			b.WriteString(c)
		}
	}
	// gap writes the whitespace between text: spaces at the start of a
	// line, which would make a block of code, and by a line break as
	// entities.
	gap := func(s string) {
		brk := o.breaks && strings.ContainsRune(s, lineSeparator)
		if lineStart || brk {
			s = spaceEntities.Replace(s)
		}
		if brk {
			s = strings.ReplaceAll(s, string(lineSeparator), "\n")
			lineStart = true
		}
		b.WriteString(s)
	}
	for i, r := range runs {
		if at := r.Attributes.Attachment; at != nil {
			closeTo(0)
			gap(pending)
			pending = ""
			b.WriteString("![" + escapeMarkdown(at.Name) + "](" + markdownURL(at.URL) + ")")
			lineStart = false
			continue
		}
		core := strings.TrimFunc(r.Text, unicode.IsSpace)
		lead, trail := "", ""
		switch {
		case r.Attributes.Code && r.Text != "":
			// A code span keeps its spaces, at its ends too, and one of
			// spaces alone.
			core = r.Text
		case core == "":
			pending += r.Text
			continue
		default:
			lead = r.Text[:strings.Index(r.Text, core)]
			trail = r.Text[len(lead)+len(core):]
		}
		want := marksOf(r.Attributes)
		k := 0
		for k < len(open) && k < len(want) && open[k].mark == want[k] {
			k++
		}
		closeTo(k)
		gap(pending + lead)
		pending = ""
		for _, m := range want[k:] {
			key := delimKey{i, m.kind}
			bare := o.light && m.kind == 'a' && bareLink(runs, i, m.url)
			open = append(open, opened{m, key, b.Len(), bare})
			if !bare {
				b.WriteString(m.open(o.html[key]))
			}
		}
		if r.Attributes.Code {
			b.WriteString(codeSpan(core))
		} else {
			b.WriteString(markdownText(core, lineStart, o))
		}
		lineStart = false
		pending = trail
	}
	closeTo(0)
	if o.breaks {
		pending = strings.ReplaceAll(pending, string(lineSeparator), "\n")
	}
	b.WriteString(pending)
	s := b.String()
	if o.heading {
		// A heading's closing #s are not its text: escape them, unless a
		// backslash already does, as before a heading of #s alone.
		if k := len(strings.TrimRight(s, "#")); k < len(s) && (k-len(strings.TrimRight(s[:k], "\\")))%2 == 0 {
			s = s[:k] + "\\" + s[k:]
		}
	}
	return s, delims
}

// markdownText returns text outside code escaped as o says, its line
// separators new lines when o.breaks, the start of a line escaped where
// it would start a block, as text's is at the start of a line.
func markdownText(text string, start bool, o renderOpts) string {
	esc, blockStart := escapeMarkdown, escapeBlockStart
	if o.light {
		esc, blockStart = escapeLight, escapeBlockStartLight
	}
	s := esc(text)
	if o.breaks && strings.ContainsRune(s, lineSeparator) {
		lines := strings.Split(s, string(lineSeparator))
		for i, l := range lines {
			if i > 0 {
				t := strings.TrimLeft(l, " \t")
				l = spaceEntities.Replace(l[:len(l)-len(t)]) + blockStart(t)
			}
			if i < len(lines)-1 {
				t := strings.TrimRight(l, " \t")
				l = t + spaceEntities.Replace(l[len(t):])
			}
			lines[i] = l
		}
		if start {
			lines[0] = blockStart(lines[0])
		}
		s = strings.Join(lines, "\n")
	} else if start {
		s = blockStart(s)
	}
	if strings.HasSuffix(s, "!") {
		// Not an image with a link after it.
		s = s[:len(s)-1] + "\\!"
	}
	return s
}

// bareLink reports whether the link to url starting at run i has the URL
// for its text, as GitHub links a URL in text: http and https, www. for
// http, and mail addresses for mailto.
func bareLink(runs []Run, i int, url string) bool {
	var b strings.Builder
	for ; i < len(runs) && runs[i].Attributes.Link == url && runs[i].Attributes.Attachment == nil; i++ {
		b.WriteString(runs[i].Text)
	}
	t := strings.TrimSpace(b.String())
	switch {
	case t == "":
		return false
	case t == url:
		return strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")
	case strings.HasPrefix(t, "www."):
		return "http://"+t == url
	}
	return "mailto:"+t == url && strings.Contains(t, "@")
}

// readsAs reports whether s reads back as runs, as far as Markdown keeps
// them: their text, and the marks of all but whitespace.
func readsAs(s string, runs []Run) bool {
	var got []Run
	for _, p := range ParseMarkdown(s).Paragraphs() {
		if got != nil {
			return false
		}
		got = append(p.Runs, Run{})[:len(p.Runs)]
	}
	return sameMarkRuns(got, runs)
}

// runMarks are the marks of a character that Markdown keeps.
type runMarks struct {
	bold, italic, strike, under, code bool
	link, atName, atURL               string
}

// markScanner walks the runes of runs and the marks Markdown keeps for
// each, skipping trailing spaces and tabs outside code.
type markScanner struct {
	runs []Run
	ri   int
	bi   int
	rem  int
	cur  runMarks
}

// newMarkScanner counts the bytes of runs, less the trailing spaces and
// tabs outside code that Markdown does not keep.
func newMarkScanner(runs []Run) markScanner {
	rem := 0
	for _, r := range runs {
		rem += len(r.Text)
	}
	for i := len(runs) - 1; i >= 0; i-- {
		text := runs[i].Text
		if text == "" {
			continue
		}
		if runs[i].Attributes.Code {
			break
		}
		j := len(text)
		for j > 0 && (text[j-1] == ' ' || text[j-1] == '\t') {
			j--
			rem--
		}
		if j > 0 {
			break
		}
	}
	return markScanner{runs: runs, rem: rem}
}

// next returns the next rune and its effective Markdown marks, or false at
// the end of the scanned prefix.
func (s *markScanner) next() (rune, runMarks, bool) {
	for s.rem > 0 && s.ri < len(s.runs) {
		r := &s.runs[s.ri]
		if s.bi >= len(r.Text) {
			s.ri++
			s.bi = 0
			continue
		}
		if s.bi == 0 {
			a := r.Attributes
			s.cur = runMarks{bold: a.Bold(), italic: a.Italic, strike: a.Strikethrough, under: a.Underline, code: a.Code, link: a.Link}
			if a.Attachment != nil {
				s.cur.atName, s.cur.atURL = a.Attachment.Name, a.Attachment.URL
			}
		}
		c, size := utf8.DecodeRuneInString(r.Text[s.bi:])
		s.bi += size
		s.rem -= size
		m := s.cur
		if unicode.IsSpace(c) && !m.code {
			m = runMarks{}
		}
		return c, m, true
	}
	return 0, runMarks{}, false
}

// sameMarkRuns reports whether a and b have the same runes and Markdown
// marks, without allocating per-rune slices.
func sameMarkRuns(a, b []Run) bool {
	sa, sb := newMarkScanner(a), newMarkScanner(b)
	for {
		ca, ma, oka := sa.next()
		cb, mb, okb := sb.next()
		if oka != okb {
			return false
		}
		if !oka {
			return true
		}
		if ca != cb || ma != mb {
			return false
		}
	}
}

// codeSpan returns s as a code span, fenced by more backticks than any
// run of them in it.
func codeSpan(s string) string {
	longest, n := 0, 0
	for _, r := range s {
		if r == '`' {
			n++
			longest = max(longest, n)
		} else {
			n = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	// A space on each side, which Markdown takes off: beside a backtick,
	// and around a span that has its own on both sides, but for one of
	// spaces alone, which it keeps.
	spaced := strings.HasPrefix(s, " ") && strings.HasSuffix(s, " ") && strings.Trim(s, " ") != ""
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || spaced {
		s = " " + s + " "
	}
	return fence + s + fence
}

// escapeMarkdown escapes what Markdown would read as marks, but an
// underscore within a word, which can't open or close one.
func escapeMarkdown(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch r {
		case '\\', '*', '`', '[', ']', '<', '~':
			b.WriteByte('\\')
		case '_':
			if !inWord(s, i) {
				b.WriteByte('\\')
			}
		case '&':
			// Not the start of an entity, as &amp; or &#38;.
			if i+1 < len(s) && (s[i+1] == '#' || unicode.IsLetter(rune(s[i+1]))) {
				b.WriteByte('\\')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// inWord reports whether the byte at i of s is between letters or digits.
func inWord(s string, i int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	after, _ := utf8.DecodeRuneInString(s[i+1:])
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return i > 0 && i+1 < len(s) && isWord(before) && isWord(after)
}

// escapeLight escapes only backslashes that would escape what follows and
// what would start an entity: the rest of Markdown's characters are kept
// as they are, to be read back to check.
func escapeLight(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && (i+1 == len(s) || isASCIIPunct(s[i+1])):
			b.WriteByte('\\')
		case c == '&' && i+1 < len(s) && (s[i+1] == '#' || isASCIILetter(s[i+1])):
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// escapeBlockStartLight escapes the start of a line that would start a
// block: a heading, a quotation, an item, a rule, a heading's underline,
// a fence of code. What else would is found reading it back.
func escapeBlockStartLight(s string) string {
	if s == "" {
		return s
	}
	ends := func(i int) bool { return i >= len(s) || s[i] == ' ' || s[i] == '\t' }
	c := s[0]
	switch {
	case c == '>':
		return "\\" + s
	case c == '[' && len(s) >= 3 && s[2] == ']' && strings.ContainsRune(" xX", rune(s[1])) && ends(3):
		// A task's check box, at the start of an item's text.
		return "\\" + s
	case c == '#':
		i := strings.IndexFunc(s, func(r rune) bool { return r != '#' })
		if i < 0 {
			i = len(s)
		}
		if i <= 6 && ends(i) {
			return "\\" + s
		}
	case (c == '-' || c == '+' || c == '*') && ends(1):
		return "\\" + s
	case (c == '`' || c == '~') && strings.HasPrefix(s, strings.Repeat(string(c), 3)):
		return "\\" + s
	case c == '-' || c == '*' || c == '_' || c == '=':
		if strings.Trim(s, string(c)+" \t") == "" {
			return "\\" + s
		}
	case c >= '0' && c <= '9':
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i < len(s) && (s[i] == '.' || s[i] == ')') && ends(i+1) {
			return s[:i] + "\\" + s[i:]
		}
	}
	return s
}

// escapeBlockStart escapes the start of a body paragraph that Markdown
// would read as a heading, a list, a quotation or a rule.
func escapeBlockStart(s string) string {
	switch {
	case strings.HasPrefix(s, "#"), strings.HasPrefix(s, ">"), strings.HasPrefix(s, "-"), strings.HasPrefix(s, "+"), strings.HasPrefix(s, "="):
		return "\\" + s
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) && (s[i] == '.' || s[i] == ')') {
		return s[:i] + "\\" + s[i:]
	}
	return s
}

// markdownURL returns a URL as the destination of a link.
var markdownURLReplacer = strings.NewReplacer("<", "%3C", ">", "%3E")

func markdownURL(u string) string {
	if strings.ContainsAny(u, " ()<>") {
		return "<" + markdownURLReplacer.Replace(u) + ">"
	}
	return u
}
