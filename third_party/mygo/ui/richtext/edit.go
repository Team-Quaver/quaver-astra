package richtext

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Every edit of the editor goes through its document, as one of its steps
// of undo, so that undoing it brings its attributes back with its text.
// Typing joins the step typing made last, a moment ago; anything else is
// a step of its own.

// changed tells the app of an edit of the user's.
func (ed *editor) changed() {
	if ed.opts.OnChange != nil {
		ed.opts.OnChange()
	}
}

// replace replaces the runes from start to end with s in the typing
// attributes, as a step of undo (joining typing's when typing), and puts
// the caret after it.
func (ed *editor) replace(start, end int, s string, typing bool) {
	defer ed.doc.naming("typing")()
	d := ed.doc
	d.lock()
	attrs := typingAttributes(d.text, start, end)
	if d.typing != nil {
		attrs = *d.typing
	}
	caret := start + utf8.RuneCountInString(s)
	if spans, ins, plain, ok := keepCells(d.text, start, end, s); ok {
		// A table keeps its cells: what's between its tabs goes, they stay.
		if len(spans) == 0 && ins == "" {
			d.unlock()
			return // Backspace at a cell's start: nothing to take
		}
		s = ins
		caret = start + utf8.RuneCountInString(s)
		d.edit(typing, func(e *Edit) {
			for k := len(spans) - 1; k >= 0; k-- {
				e.ReplaceString(spans[k][0], spans[k][1], "", attrs)
			}
			if plain {
				unrow(e, start)
			}
			e.ReplaceString(start, start, s, attrs)
			d.anchor, d.caret = caret, caret
		})
	} else {
		d.edit(typing, func(e *Edit) {
			e.ReplaceString(start, end, s, attrs)
			d.anchor, d.caret = caret, caret
		})
	}
	if s == "" && start < end {
		// Typing again where text was deleted gets its attributes, until
		// the caret moves, as in NSTextView.
		keep := attrs
		d.typing = &keep
	}
	d.unlock()
	ed.affinity = text.Downstream
	ed.hasDesired = false
	ed.reveal = true
	ed.sync()
	ed.changed()
}

// edit runs fn as a step of undo of its own, as a shortcut's conversion
// does, and takes the selection it leaves.
func (ed *editor) edit(fn func(e *Edit)) {
	d := ed.doc
	defer d.naming("typing")()
	d.lock()
	d.edit(false, fn)
	d.coalesce = false
	d.unlock()
	ed.reveal = true
	ed.sync()
	ed.changed()
}

// command runs a command of the document on the editor's selection.
func (ed *editor) command(fn func(d *Document)) {
	before := ed.doc.version
	fn(ed.doc)
	ed.reveal = true
	ed.sync()
	if ed.doc.version != before {
		ed.changed()
	}
}

// insert replaces the selection with s, as typing does.
func (ed *editor) insert(s string) {
	if ed.opts.ReadOnly {
		return
	}
	s = normalizeNewlines(s)
	a, z := ed.selection()
	ed.replace(a, z, s, a == z && utf8.RuneCountInString(s) == 1 && s != "\n")
}

// deleteRange deletes the runes from a to z.
func (ed *editor) deleteRange(a, z int, typing bool) {
	if a == z || ed.opts.ReadOnly {
		return
	}
	ed.replace(min(a, z), max(a, z), "", typing)
}

// commitCompose puts the composition into the text, in the typing
// attributes, as part of the step of undo its start made, if it made one,
// and ends the input method's edit.
func (ed *editor) commitCompose() {
	if ed.compose != "" {
		s := ed.compose
		ed.setCompose("", 0)
		ed.imeReplace(ed.caret, ed.caret, s)
	}
	ed.composeSelected = ui.TextInputRange{}
	ed.imeEdit, ed.imeStep = false, false
}

// endCompose drops the composition.
func (ed *editor) endCompose() {
	ed.imeEdit, ed.imeStep = false, false
	if ed.compose != "" {
		ed.dropCompose()
		ed.refresh()
	}
}

// special reports whether a paragraph of style st is more than a body
// paragraph, which Backspace at its start makes it before joining.
func special(st ParagraphStyle) bool {
	return st.List != NoList || st.Heading > 0 || st.Quote || st.CodeBlock || st.Indent > 0
}

// unstyle takes away what Backspace at the start of a paragraph takes
// first: a level of indentation of a list's item, the list, a heading, a
// quotation, a block of code.
func unstyle(s *ParagraphStyle) {
	switch {
	case s.List != NoList && s.Indent > 0:
		s.Indent--
	case s.List != NoList:
		s.List, s.Checked = NoList, false
	case s.Heading > 0:
		s.Heading = 0
	case s.Quote:
		s.Quote, s.QuoteDepth = false, 0
	case s.CodeBlock:
		s.CodeBlock = false
	case s.Indent > 0:
		s.Indent--
	}
}

// enter breaks the paragraph at the selection: a list's item continues the
// list and an empty one leaves it, a heading ends at its end, and "```"
// starts a block of code.
func (ed *editor) enter() {
	defer ed.doc.naming("typing")()
	a, z := ed.selection()
	p := ed.caretPara()
	para := seqAt(ed.text.seq(), p)
	st := para.style
	if st.Row != NoRow && a == z {
		ed.tableEnter()
		return
	}
	ps := ed.text.paraStart(p)
	pe := ps + para.n
	if a == z && ps == pe {
		exit := func(s *ParagraphStyle) bool {
			switch {
			case s.List != NoList && s.Indent > 0:
				s.Indent--
			case s.List != NoList:
				s.List, s.Checked = NoList, false
			case s.Quote:
				s.Quote, s.QuoteDepth = false, 0
			case s.CodeBlock && p > 0 && seqAt(ed.text.seq(), p-1).style.CodeBlock:
				s.CodeBlock = false
			default:
				return false
			}
			return true
		}
		probe := st
		if exit(&probe) {
			ed.command(func(d *Document) { d.FormatParagraphs(func(s *ParagraphStyle) { exit(s) }) })
			return
		}
	}
	if !ed.opts.NoMarkdown && a == z && ed.caret == pe && !st.CodeBlock {
		if line := lineOf(ed.text, p); strings.HasPrefix(line, "```") && !strings.Contains(line[3:], "`") {
			ed.edit(func(e *Edit) {
				e.ReplaceString(ps, pe, "", Attributes{})
				// The info string after the fence, its language, stays
				// with the block, as Markdown keeps it.
				info := strings.TrimSpace(line[3:])
				e.FormatParagraphs(ps, ps, func(s *ParagraphStyle) {
					*s = ParagraphStyle{CodeBlock: true, CodeInfo: info, Indent: s.Indent, ID: s.ID}
				})
				e.Select(ps, ps)
			})
			return
		}
	}
	atEnd := ed.caret == pe && a == z
	atStart := a == z && a == ps && ps < pe
	d := ed.doc
	attrs := d.TypingAttributes()
	caret := a + 1
	d.lock()
	keepTyping := true
	var (
		spans [][2]int
		plain bool
		ok    bool
	)
	if a != z {
		spans, _, plain, ok = keepCells(d.text, a, z, "")
	}
	if ok {
		d.edit(false, func(e *Edit) {
			for k := len(spans) - 1; k >= 0; k-- {
				e.ReplaceString(spans[k][0], spans[k][1], "", attrs)
			}
			if plain {
				unrow(e, a)
			}
			if e.Text().ParagraphStyleAt(a).Row != NoRow {
				keepTyping = false
				tableEnterEdit(e, e.Text().paraAt(a))
				return
			}
			e.ReplaceString(a, a, "\n", attrs)
			e.FormatParagraphs(caret, caret, func(s *ParagraphStyle) {
				s.Checked = false
			})
			d.anchor, d.caret = caret, caret
		})
	} else {
		d.edit(false, func(e *Edit) {
			e.ReplaceString(a, z, "\n", attrs)
			// The new paragraph: after the caret's, or before it at its start,
			// as Notes keeps the item it moves down checked.
			at := caret
			if atStart {
				at = caret - 1
			}
			e.FormatParagraphs(at, at, func(s *ParagraphStyle) {
				if atEnd && s.Heading > 0 {
					s.Heading = 0
				}
				s.Checked = false
			})
			d.anchor, d.caret = caret, caret
		})
	}
	if keepTyping {
		keep := attrs
		d.typing = &keep
	}
	d.coalesce = false
	d.unlock()
	ed.reveal = true
	ed.hasDesired = false
	ed.sync()
	ed.changed()
}

// typed runs the Markdown shortcuts after s was typed at the caret.
func (ed *editor) typed(s string) {
	if ed.opts.NoMarkdown || ed.opts.ReadOnly || utf8.RuneCountInString(s) != 1 {
		return
	}
	p := ed.caretPara()
	ps := ed.text.paraStart(p)
	if st := seqAt(ed.text.seq(), p).style; st.CodeBlock || st.Row != NoRow {
		return
	}
	before := []rune(ed.text.Slice(ps, ed.caret).String())
	if len(before) == 0 {
		return
	}
	if s == " " {
		ed.blockShortcut(ps, string(before[:len(before)-1]))
		return
	}
	switch s {
	case "*", "_", "`", "~":
		ed.inlineShortcut(ps, before)
	}
}

// blockShortcut turns what was typed before a space at the start of a
// paragraph into its style: "# " a heading, "- " a list, "> " a quotation.
func (ed *editor) blockShortcut(ps int, prefix string) {
	var set func(s *ParagraphStyle)
	switch {
	case prefix != "" && strings.Trim(prefix, "#") == "" && len(prefix) <= 6:
		level := len(prefix)
		set = func(s *ParagraphStyle) { s.Heading, s.List, s.Checked = level, NoList, false }
	case prefix == "-" || prefix == "*" || prefix == "+":
		set = func(s *ParagraphStyle) { s.List, s.Heading = Bullets, 0 }
	case prefix == "[]" || prefix == "[ ]" || prefix == "- [ ]" || prefix == "-[ ]":
		set = func(s *ParagraphStyle) { s.List, s.Heading, s.Checked = Tasks, 0, false }
	case prefix == "[x]" || prefix == "- [x]" || prefix == "[X]":
		set = func(s *ParagraphStyle) { s.List, s.Heading, s.Checked = Tasks, 0, true }
	case prefix == ">":
		set = func(s *ParagraphStyle) { s.Quote = true }
	case len(prefix) >= 2 && (prefix[len(prefix)-1] == '.' || prefix[len(prefix)-1] == ')') && strings.Trim(prefix[:len(prefix)-1], "0123456789") == "":
		set = func(s *ParagraphStyle) { s.List, s.Heading = Numbers, 0 }
	}
	if set == nil {
		return
	}
	n := utf8.RuneCountInString(prefix) + 1
	ed.edit(func(e *Edit) {
		e.ReplaceString(ps, ps+n, "", Attributes{})
		e.FormatParagraphs(ps, ps, set)
		e.Select(ps, ps)
	})
}

// inlineShortcut formats what a pair of marks typed around words holds:
// **bold**, *italic*, _italic_, `code` and ~~strikethrough~~.
func (ed *editor) inlineShortcut(ps int, before []rune) {
	n := len(before)
	last := before[n-1]
	mark := string(last)
	if (last == '*' || last == '~' || last == '_') && n >= 2 && before[n-2] == last {
		mark += mark
	}
	if last == '~' && len(mark) == 1 {
		return
	}
	m := len([]rune(mark))
	closeAt := n - m
	if closeAt <= 0 || unicode.IsSpace(before[closeAt-1]) {
		return
	}
	open := -1
	for i := closeAt - 1; i >= 0; i-- {
		if string(before[i:min(i+m, n)]) == mark && i+m < closeAt {
			// Not the inside of a longer mark, and words right after it.
			if (i > 0 && before[i-1] == last) || before[i+m] == last || unicode.IsSpace(before[i+m]) {
				continue
			}
			// An underscore inside a word, as snake_case, is no mark.
			if last == '_' && i > 0 && (unicode.IsLetter(before[i-1]) || unicode.IsDigit(before[i-1])) {
				continue
			}
			open = i
			break
		}
	}
	if open < 0 {
		return
	}
	set := func(a *Attributes) {
		switch mark {
		case "**", "__":
			a.Weight = 700
		case "*", "_":
			a.Italic = true
		case "`":
			a.Code = true
		case "~~":
			a.Strikethrough = true
		}
	}
	start, end := ps+open, ps+closeAt
	ed.edit(func(e *Edit) {
		// Formatted while the closing mark follows, so that a format that
		// would reach the end of the text leaves what typing gets there.
		e.Format(start+m, end, set)
		e.ReplaceString(end, end+m, "", Attributes{})
		e.ReplaceString(start, start+m, "", Attributes{})
		e.Select(end-m, end-m)
	})
	// What is typed next is outside the format, as after a closing mark.
	d := ed.doc
	d.lock()
	plain := Attributes{}
	if start > ps {
		plain = d.text.AttributesAt(start - 1).extending()
	}
	d.typing = &plain
	d.unlock()
}

// looksLikeURL reports whether s is a URL, as ⌘K links one to itself.
func looksLikeURL(s string) bool {
	if strings.ContainsAny(s, " \n\t") {
		return false
	}
	for _, prefix := range []string{"http://", "https://", "mailto:", "www."} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// run runs a command of the Format menu or of a shortcut, and reports
// whether there is one of that name.
func (ed *editor) run(cmd string) bool {
	var fn func(d *Document)
	switch cmd {
	case "bold":
		fn = (*Document).ToggleBold
	case "italic":
		fn = (*Document).ToggleItalic
	case "underline":
		fn = (*Document).ToggleUnderline
	case "strikethrough":
		fn = (*Document).ToggleStrikethrough
	case "code":
		fn = (*Document).ToggleCode
	case "bullets":
		fn = func(d *Document) { d.ToggleList(Bullets) }
	case "numbers":
		fn = func(d *Document) { d.ToggleList(Numbers) }
	case "tasks":
		fn = func(d *Document) { d.ToggleList(Tasks) }
	case "indent":
		fn = func(d *Document) { d.Indent(1) }
	case "outdent":
		fn = func(d *Document) { d.Indent(-1) }
	case "alignLeft":
		fn = func(d *Document) { d.SetAlign(AlignStart) }
	case "alignCenter":
		fn = func(d *Document) { d.SetAlign(AlignCenter) }
	case "alignRight":
		fn = func(d *Document) { d.SetAlign(AlignEnd) }
	case "quote":
		fn = (*Document).ToggleQuote
	case "codeBlock":
		fn = (*Document).ToggleCodeBlock
	case "link":
		if ed.opts.ReadOnly {
			return false
		}
		if ed.opts.OnLinkCommand != nil {
			ed.opts.OnLinkCommand()
			return true
		}
		a, z := ed.selection()
		url := strings.TrimSpace(ed.text.Slice(a, z).String())
		if a == z || !looksLikeURL(url) {
			return true
		}
		fn = func(d *Document) { d.SetLink(url) }
	default:
		if level, ok := strings.CutPrefix(cmd, "heading"); ok && len(level) == 1 && level[0] >= '0' && level[0] <= '6' {
			fn = func(d *Document) { d.SetHeading(int(level[0] - '0')) }
		}
	}
	if fn == nil {
		return false
	}
	if ed.opts.ReadOnly {
		return true
	}
	ed.commitCompose()
	ed.command(fn)
	return true
}

// editCommand performs an edit command of a menu or a shortcut.
func (ed *editor) editCommand(name string) bool {
	ed.commitCompose()
	a, z := ed.selection()
	switch name {
	case "copy":
		if a != z {
			ed.c.Clipboard().SetData(clipboardData(ed.text.Slice(a, z)))
		}
		return true
	case "cut":
		defer ed.doc.naming("cut")()
		if a != z && !ed.opts.ReadOnly {
			ed.c.Clipboard().SetData(clipboardData(ed.text.Slice(a, z)))
			ed.deleteRange(a, z, false)
		}
		return true
	case "paste", "pasteAndMatchStyle":
		if !ed.opts.ReadOnly {
			ed.paste(name == "pasteAndMatchStyle")
		}
		return true
	case "selectAll":
		ed.setSel(0, ed.text.Len(), text.Downstream)
		return true
	case "delete":
		if a != z && !ed.opts.ReadOnly {
			ed.deleteRange(a, z, false)
		}
		return true
	case "undo", "redo":
		if !ed.opts.ReadOnly {
			ed.command(func(d *Document) {
				if name == "redo" {
					d.Redo()
				} else {
					d.Undo()
				}
			})
		}
		return true
	}
	return ed.run(name)
}

// paste replaces the selection with what the clipboard holds: the richest
// format the editor reads, or its plain text in the typing attributes when
// matching the style.
func (ed *editor) paste(matchStyle bool) {
	defer ed.doc.naming("paste")()
	cb := ed.c.Clipboard()
	var t Text
	ok := false
	if !matchStyle {
		d := cb.Data(Format, transfer.HTML, RTF, transfer.Markdown, transfer.Text)
		// A format with no text in it, as the HTML some apps copy beside
		// their plain text, gives way to the next one.
		if b, err := d.Read(Format); err == nil {
			t, ok = decodeClip(b)
			ok = ok && t.Len() > 0
		}
		if !ok {
			if b, err := d.Read(transfer.HTML); err == nil && len(b) > 0 {
				t = ParseHTML(string(b))
				ok = t.Len() > 0
			}
		}
		if !ok {
			if b, err := d.Read(RTF); err == nil && len(b) > 0 {
				t = ParseRTF(b)
				ok = t.Len() > 0
			}
		}
		if !ok {
			if b, err := d.Read(transfer.Markdown); err == nil && len(b) > 0 {
				t = ParseMarkdown(string(b))
				ok = t.Len() > 0
			}
		}
	}
	if !ok {
		if s := cb.Text(); s != "" {
			a, z := ed.selection()
			ed.replace(a, z, normalizeNewlines(s), false)
		}
		return
	}
	d := ed.doc
	a, z := ed.selection()
	d.lock()
	if spans, _, plain, ok := keepCells(d.text, a, z, ""); ok {
		// Into a table: the cells' text goes and the cells stay, and what's
		// pasted in a row is the text of its cell.
		d.edit(false, func(e *Edit) {
			for k := len(spans) - 1; k >= 0; k-- {
				e.ReplaceString(spans[k][0], spans[k][1], "", Attributes{})
			}
			if plain {
				unrow(e, a)
			}
			ins := t
			if st := e.Text().ParagraphStyleAt(a); st.Row != NoRow {
				ins = cellOf(t, st)
			}
			caret := a + ins.Len()
			e.Replace(a, a, ins)
			d.anchor, d.caret = caret, caret
		})
	} else {
		caret := a + t.Len()
		d.edit(false, func(e *Edit) {
			e.Replace(a, z, t)
			d.anchor, d.caret = caret, caret
		})
	}
	d.coalesce = false
	d.unlock()
	ed.affinity = text.Downstream
	ed.hasDesired = false
	ed.reveal = true
	ed.sync()
	ed.changed()
}

// tableTab moves the caret to the end of the next cell (the one before
// with shift), across rows; Tab in a table's last cell adds a row.
func (ed *editor) tableTab(shift bool) bool {
	t := ed.text
	p := t.paraAt(ed.caret)
	ps := t.paraStart(p)
	line := []rune(lineOf(t, p))
	c := ed.caret - ps
	cellEnd := func(from int) int {
		for k := from; k < len(line); k++ {
			if line[k] == CellSeparator {
				return k
			}
		}
		return len(line)
	}
	if !shift {
		end := cellEnd(c)
		if end < len(line) {
			ed.moveTo(ps+cellEnd(end+1), text.Downstream, false)
			return true
		}
		if p+1 < t.ParagraphCount() && sameTable(seqAt(t.seq(), p).style, seqAt(t.seq(), p+1).style) {
			next := t.paraStart(p + 1)
			ed.moveTo(next+firstCellEnd(lineOf(t, p+1)), text.Downstream, false)
			return true
		}
		ed.addRow(p)
		return true
	}
	start := c
	for start > 0 && line[start-1] != CellSeparator {
		start--
	}
	if start > 0 {
		ed.moveTo(ps+start-1, text.Downstream, false)
		return true
	}
	if p > 0 && sameTable(seqAt(t.seq(), p-1).style, seqAt(t.seq(), p).style) {
		ed.moveTo(ps-1, text.Downstream, false)
	}
	return true
}

// firstCellEnd returns where a row's first cell ends, in runes.
func firstCellEnd(line string) int {
	if k := strings.IndexRune(line, CellSeparator); k >= 0 {
		return utf8.RuneCountInString(line[:k])
	}
	return utf8.RuneCountInString(line)
}

// addRowEdit adds an empty row after row p, of as many cells as its table
// has columns, and puts the caret in its first cell.
func addRowEdit(e *Edit, p int) {
	t := e.Text()
	st := seqAt(t.seq(), p).style
	n := rowColumns(st, strings.Count(lineOf(t, p), string(CellSeparator))+1)
	pe := t.paraStart(p) + seqAt(t.seq(), p).n
	e.ReplaceString(pe, pe, "\n"+strings.Repeat(string(CellSeparator), n-1), Attributes{})
	e.FormatParagraphs(pe+1, pe+1, func(s *ParagraphStyle) {
		s.Row, s.Columns, s.Heading, s.List = BodyRow, st.Columns, 0, NoList
	})
	e.Select(pe+1, pe+1)
}

// addRow adds an empty row after row p, of as many cells as its table
// has columns, and puts the caret in its first cell.
func (ed *editor) addRow(p int) {
	ed.edit(func(e *Edit) { addRowEdit(e, p) })
}

// tableEnterEdit adds a row under row p; on an empty last row, it leaves
// the table, as Enter on an empty item leaves its list.
func tableEnterEdit(e *Edit, p int) {
	t := e.Text()
	st := seqAt(t.seq(), p).style
	last := p+1 >= t.ParagraphCount() || !sameTable(st, seqAt(t.seq(), p+1).style)
	if last && strings.Trim(lineOf(t, p), string(CellSeparator)) == "" {
		ps := t.paraStart(p)
		n := seqAt(t.seq(), p).n
		e.ReplaceString(ps, ps+n, "", Attributes{})
		e.FormatParagraphs(ps, ps, func(s *ParagraphStyle) { s.Row, s.Columns = NoRow, "" })
		e.Select(ps, ps)
		return
	}
	addRowEdit(e, p)
}

// tableEnter adds a row under the caret's; on an empty last row, it
// leaves the table, as Enter on an empty item leaves its list.
func (ed *editor) tableEnter() {
	ed.edit(func(e *Edit) { tableEnterEdit(e, e.Text().paraAt(ed.caret)) })
}

// Command takes a command of the Edit or Format menu, as ui.TextClient's
// commander: it reports whether it acts now, and does it when run is set.
func (ed *editor) Command(name string, run bool) bool {
	// A read-only editor takes no command that edits, which its menu
	// turns off: OnCommand is not asked about one either.
	if ed.opts.ReadOnly && name != "copy" && name != "selectAll" {
		return false
	}
	if ed.opts.OnCommand != nil && run && ed.opts.OnCommand(name) {
		return true
	}
	a, z := ed.selection()
	switch name {
	case "copy":
		if !run {
			return a != z
		}
	case "cut", "delete":
		if !run {
			return a != z && !ed.opts.ReadOnly
		}
	case "paste", "pasteAndMatchStyle":
		if !run {
			return !ed.opts.ReadOnly
		}
	case "undo":
		if !run {
			return !ed.opts.ReadOnly && ed.doc.CanUndo()
		}
	case "redo":
		if !run {
			return !ed.opts.ReadOnly && ed.doc.CanRedo()
		}
	case "selectAll":
		if !run {
			return true
		}
	default:
		if !run {
			return !ed.opts.ReadOnly && knownCommand(name)
		}
	}
	ed.sync()
	took := ed.editCommand(name)
	ed.sync()
	return took
}

// knownCommand reports whether name is a command of the Format menu the
// editor runs.
func knownCommand(name string) bool {
	switch name {
	case "bold", "italic", "underline", "strikethrough", "code", "bullets", "numbers", "tasks", "indent", "outdent",
		"alignLeft", "alignCenter", "alignRight", "quote", "codeBlock", "link":
		return true
	}
	level, ok := strings.CutPrefix(name, "heading")
	return ok && len(level) == 1 && level[0] >= '0' && level[0] <= '6'
}
