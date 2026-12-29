package editor

import (
	"cmp"
	"hash/maphash"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
)

// apply makes edits to the buffer as one step of undo, and gives the
// selections after them: after maps each selection, given a function
// moving offsets through the edits; nil moves them as the text around
// them moves.
func (ed *editor) apply(edits []Edit, kind editKind, after func(move func(int, bias) int) []sel) bool {
	return ed.applyEnds(edits, nil, kind, after)
}

// applyEnds is apply, with ends, when not nil, giving the line ending
// codes of the edits' breaks (as Buffer.replace takes them) from the
// buffer's line endings, as moving lines carries theirs.
func (ed *editor) applyEnds(edits []Edit, ends func(lineEnds) []string, kind editKind, after func(move func(int, bias) int) []sel) bool {
	b := ed.buf()
	if b == nil || ed.o.readOnly || len(edits) == 0 {
		return false
	}
	if kind != editCompose && ed.markedActive {
		ed.UnmarkText()
	}
	before := slices.Clone(ed.sels)
	b.mu.Lock()
	if b.version != ed.view.version {
		// The buffer changed since this editor last looked, as another
		// goroutine edited it: the edit, made for the text before, is
		// left for its command to run again on the text as it is
		// (retry).
		b.mu.Unlock()
		ed.stale = true
		return false
	}
	if ed.snippet != nil && !ed.snippet.accepts(edits) {
		ed.snippet = nil
	}
	var codes []string
	if ends != nil {
		codes = ends(b.ends)
	}
	changes := b.editEnds(edits, codes, kind, ed, before)
	if changes != nil {
		b.nameLast(ed.texts.UndoStep(cmp.Or(ed.step, "typing")))
	}
	made, madeText := b.version, b.text
	b.mu.Unlock()
	if changes == nil {
		// The edits change nothing, as pasting the text selected over
		// it: the selections still go where the edits put them, as the
		// caret after the text pasted.
		if after == nil {
			return false
		}
		sels := after(func(off int, _ bias) int { return off })
		if sels == nil {
			return false
		}
		if kind == editCompose {
			ed.sels = mergeSels(sels)
			ed.reveal = max(ed.reveal, revealFit)
			ed.keepScrollX = false
			ed.blinkAgain = true
			return true
		}
		ed.setSels(mergeSels(sels), revealFit)
		return true
	}
	if ed.snippet != nil {
		ed.snippet.local = true
	}
	ed.dropSuggestion()
	move := func(off int, bias bias) int { return mapOffset(off, changes, bias) }
	var sels []sel
	if after != nil {
		sels = after(move)
	}
	ed.sync()
	if sels != nil {
		// Placed in the text the edit made, and moved through the edits
		// made after it before the editor followed.
		ed.sels = mergeSels(followSels(b, sels, made, madeText, ed.view.version, ed.view.text))
	}
	b.setSelectionsAfter(ed, slices.Clone(ed.sels))
	ed.reveal = max(ed.reveal, revealFit)
	ed.keepScrollX = false
	ed.blinkAgain = true
	ed.needsBuild = true
	return true
}

// followSels moves sels, placed in text of version made, through the
// buffer's edits up to version to and its text: by the edits themselves,
// or, when the log no longer reaches back to made, as another goroutine
// edited the buffer many times meanwhile, by the lines changed between
// the two texts, as an editor that far behind follows (view.sync).
func followSels(b *Buffer, sels []sel, made uint64, madeText rope.Text, to uint64, toText rope.Text) []sel {
	if to == made {
		return sels
	}
	entries, _, ok := b.entriesSince(made)
	if !ok {
		cs := changesBetween(madeText, toText)
		for i := range sels {
			sels[i] = mapSel(sels[i], cs)
		}
		return sels
	}
	for _, e := range entries {
		if e.version > to {
			break
		}
		for i := range sels {
			sels[i] = mapSel(sels[i], e.changes)
		}
	}
	return sels
}

// replaceEach replaces each selection with the text of fn and puts the
// caret after it, or selects it.
func (ed *editor) replaceEach(kind editKind, selectInserted bool, fn func(i int, s sel) string) bool {
	edits := make([]Edit, len(ed.sels))
	texts := make([]string, len(ed.sels))
	for i, s := range ed.sels {
		// As the buffer takes it, for the caret to go after what went in.
		texts[i] = lf(fn(i, s))
		edits[i] = Edit{Start: s.start(), End: s.end(), Text: texts[i]}
	}
	sels := slices.Clone(ed.sels)
	return ed.apply(edits, kind, func(move func(int, bias) int) []sel {
		delta := 0
		for i := range sels {
			s := &sels[i]
			start := s.start() + delta
			end := start + len(texts[i])
			delta += len(texts[i]) - (s.end() - s.start())
			if selectInserted {
				s.anchor, s.head = start, end
			} else {
				s.anchor, s.head = end, end
			}
			s.goal = -1
		}
		return sels
	})
}

// insert types text at every selection, closing and wrapping brackets.
func (ed *editor) insert(text string) {
	if ed.o.readOnly {
		return
	}
	if ed.o.autoClose && utf8.RuneCountInString(text) == 1 && ed.autoPair(text) {
		return
	}
	kind := editTyping
	if strings.ContainsAny(text, " \n\t") {
		kind = editOther
	}
	if ed.replaceEach(kind, false, func(int, sel) string { return text }) {
		ed.outdentTyped(text)
	}
	ed.afterTyping(text)
}

// outdentTyped outdents the lines that the text just typed closes a
// block on, as Zed's auto-indent on input does: a closing bracket typed
// first on its line takes the indentation of its opener's line, and a
// line that the language's DecreaseIndent matches once typed, as end,
// one level less than the line above suggests.
func (ed *editor) outdentTyped(t string) {
	l := ed.language()
	if l == nil || strings.Contains(t, "\n") {
		return
	}
	r := &ed.view.text
	var edits []Edit
	last := -1
	for _, s := range ed.sels {
		line := r.LineOf(s.head)
		if !s.empty() || line == last {
			continue
		}
		last = line
		a := r.LineStart(line)
		text := r.Line(line)
		indent := indentOf(text)
		col := s.head - a
		if col < len(indent)+len(t) || text[col-len(t):col] != t {
			continue
		}
		target, ok := ed.closedIndent(line, a+len(indent), text, col, t)
		if ok && indentWidth(target, ed.tabSize()) < indentWidth(indent, ed.tabSize()) {
			edits = append(edits, Edit{Start: a, End: a + len(indent), Text: target})
		}
	}
	ed.apply(edits, editTyping, nil)
}

// closedIndent returns the indentation of line, whose text is text, now
// that t was typed before column col: whether it closes a block.
func (ed *editor) closedIndent(line, at int, text string, col int, t string) (string, bool) {
	l := ed.language()
	r := &ed.view.text
	word := text[at-r.LineStart(line) : col]
	for _, p := range l.Brackets {
		if p.Open == "<" || word != p.Close || t != p.Close {
			continue
		}
		if open, close, ok := ed.bracketsAround(at, at+len(t)); ok && close.Start == at {
			return indentOf(r.Line(r.LineOf(open.Start))), true
		}
		return "", false
	}
	if l.DecreaseIndent == nil || !l.DecreaseIndent.MatchString(text) ||
		l.DecreaseIndent.MatchString(text[:col-len(t)]+text[col:]) {
		return "", false
	}
	// One level less than the line above, and the one it opens.
	above := line - 1
	for above >= 0 && strings.TrimSpace(r.Line(above)) == "" {
		above--
	}
	if above < 0 {
		return "", false
	}
	prev := r.Line(above)
	indent := indentOf(prev)
	if ed.increasesIndent(prev) {
		return indent, true
	}
	return outdentOnce(indent, ed.tabSize()), true
}

// autoPair closes a bracket or quote typed, wraps the selections in it,
// or steps over the closing one it typed before. It reports whether it
// did.
func (ed *editor) autoPair(t string) bool {
	l := ed.language()
	if l == nil {
		return false
	}
	r := &ed.view.text
	// Typing the closer just typed steps over it, at every caret.
	closers := map[int]bool{}
	for _, a := range ed.autoclosed {
		if a.close == t {
			closers[a.at] = true
		}
	}
	allOver := len(closers) > 0
	for _, s := range ed.sels {
		if !s.empty() || !closers[s.head] || r.Slice(s.head, s.head+len(t)) != t {
			allOver = false
			break
		}
	}
	if allOver {
		sels := slices.Clone(ed.sels)
		for i := range sels {
			sels[i].collapse(sels[i].head + len(t))
		}
		ed.autoclosed = slices.DeleteFunc(ed.autoclosed, func(a autoclose) bool { return a.close == t && closers[a.at] })
		ed.sels = sels
		ed.reveal = max(ed.reveal, revealFit)
		ed.keepScrollX = false
		return true
	}
	var pair *BracketPair
	for i := range l.AutoClose {
		if l.AutoClose[i].Open == t {
			pair = &l.AutoClose[i]
			break
		}
	}
	if pair == nil {
		return false
	}
	// Selections are wrapped in the pair, when there are only selections.
	if slices.ContainsFunc(ed.sels, func(s sel) bool { return !s.empty() }) {
		if slices.ContainsFunc(ed.sels, func(s sel) bool { return s.empty() }) {
			return false
		}
		var edits []Edit
		for _, s := range ed.sels {
			edits = append(edits, Edit{Start: s.start(), End: s.start(), Text: pair.Open}, Edit{Start: s.end(), End: s.end(), Text: pair.Close})
		}
		sels := slices.Clone(ed.sels)
		return ed.apply(edits, editOther, func(move func(int, bias) int) []sel {
			for i := range sels {
				s := &sels[i]
				a, z := move(s.start(), biasRight), move(s.end(), biasLeft)
				if s.head < s.anchor {
					s.anchor, s.head = z, a
				} else {
					s.anchor, s.head = a, z
				}
			}
			return sels
		})
	}
	// Close it, where what follows allows: the end of the line,
	// whitespace or a closing bracket, and not inside a string or a
	// comment for quotes.
	for _, s := range ed.sels {
		next, _ := r.RuneAt(s.head)
		if s.head < r.Len() && next != '\n' && !unicode.IsSpace(next) && !strings.ContainsRune(")]}>,;:", next) && !isCJKAfterPunct(next) {
			return false
		}
		if pair.Open == pair.Close {
			// A quote after a word character starts nothing, except after
			// CJK characters.
			prev, _ := r.RuneBefore(s.head)
			if isWordRune(prev) && !isCJKQuoteRune(prev) {
				return false
			}
		}
		if len(pair.NotIn) > 0 && slices.Contains(pair.NotIn, ed.tokenAt(s.head)) {
			return false
		}
	}
	ok := ed.replaceEach(editTyping, false, func(int, sel) string { return pair.Open + pair.Close })
	if !ok {
		return false
	}
	for i := range ed.sels {
		s := &ed.sels[i]
		s.collapse(s.head - len(pair.Close))
		ed.autoclosed = append(ed.autoclosed, autoclose{sel: s.id, at: s.head, close: pair.Close})
	}
	ed.afterTyping(t)
	return true
}

// isCJKQuoteRune reports whether a word rune before a symmetric quote still
// allows auto-pairing.
func isCJKQuoteRune(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// isCJKAfterPunct reports whether r is a non-ASCII closing bracket or quote,
// or a trailing CJK sentence/clause punctuation mark that permits auto-pairing
// immediately before it.
func isCJKAfterPunct(r rune) bool {
	if r <= unicode.MaxASCII {
		return false
	}
	if unicode.In(r, unicode.Pe, unicode.Pf) {
		return true
	}
	return strings.ContainsRune("，。、；：？！…‥—–―·‧～〜〰．︰｡､･‼⁇⁈⁉", r) ||
		r >= 0xfe10 && r <= 0xfe16 || r == 0xfe19 ||
		r >= 0xfe50 && r <= 0xfe58
}

// tokenAt returns the kind of the token holding the byte before off, or
// at it at the start of a line.
func (ed *editor) tokenAt(off int) TokenKind {
	v := &ed.view
	l := v.line(v.text.LineOf(off))
	return kindAt(l.toks, max(off-l.start-1, 0))
}

// commentSpanStart returns the start byte offset of the contiguous
// TokenComment run in toks holding byte i, or ok=false if byte i is not
// a comment.
func commentSpanStart(toks []Token, i int) (int, bool) {
	from := 0
	for k, t := range toks {
		if i < t.End {
			if t.Kind != TokenComment {
				return 0, false
			}
			start := from
			for j := k - 1; j >= 0 && toks[j].Kind == TokenComment; j-- {
				if j == 0 {
					start = 0
				} else {
					start = toks[j-1].End
				}
			}
			return start, true
		}
		from = t.End
	}
	return 0, false
}

// inLineComment reports whether off is inside a line comment, rather than
// a block comment or a string that happens to hold the line comment's
// marker, and where in its line the comment's marker is.
func (ed *editor) inLineComment(off int) (int, bool) {
	l := ed.language()
	if l == nil || l.LineComment == "" || l.Tokenizer == nil {
		return 0, false
	}
	v := &ed.view
	v.followHighlighter()
	line := v.text.LineOf(off)
	start := v.text.LineStart(line)
	text := v.text.Line(line)
	col := max(0, min(off-start, len(text)))
	if col == 0 {
		return 0, false
	}
	spanStart, ok := commentSpanStart(v.lineTokens(line, text), col-1)
	if !ok {
		return 0, false
	}
	before := text[:col]
	if h, ok := v.hl.(*tokenHighlighter); ok && h.t != nil {
		// The prefix before a real line comment ends in code. Tokenizing it
		// with the highlighter's own tokenizer from the state the line starts
		// in tells a marker inside a multiline string or block comment from
		// one that starts a line comment, even when l.Tokenizer is a
		// HighlighterFunc returning NewTokenHighlighter.
		state, _ := h.stateOf(line)
		for at := spanStart; at <= len(before)-len(l.LineComment); {
			rel := strings.Index(before[at:], l.LineComment)
			if rel < 0 {
				return 0, false
			}
			marker := at + rel
			at = marker + 1
			if l.BlockComment[0] != "" && strings.HasPrefix(text[marker:], l.BlockComment[0]) {
				continue
			}
			var end uint64
			v.tokScratch, end = h.t.Tokenize(text[:marker], state, v.tokScratch[:0])
			if end == 0 {
				return marker, true
			}
		}
		return 0, false
	}
	// Custom highlighters don't expose a line tokenizer or state, so check
	// whether the comment span itself begins with the line comment marker.
	if spanStart+len(l.LineComment) > col {
		return 0, false
	}
	if !strings.HasPrefix(text[spanStart:], l.LineComment) {
		return 0, false
	}
	if l.BlockComment[0] != "" && strings.HasPrefix(text[spanStart:], l.BlockComment[0]) {
		return 0, false
	}
	return spanStart, true
}

// afterTyping asks for completions as a word is typed.
func (ed *editor) afterTyping(t string) {
	if ed.o.onCompletion == nil {
		return
	}
	r, _ := utf8.DecodeRuneInString(t)
	if isWordRune(r) || strings.ContainsAny(t, ".:>") {
		ed.requestCompletions(false)
	} else {
		ed.complete.close()
	}
}

// indentUnit is the text a level of indentation inserts.
func (ed *editor) indentUnit() string {
	if ed.hardTabs() {
		return "\t"
	}
	return spaces(ed.tabSize())
}

// undo takes back (or makes again) the buffer's last step, and puts this
// editor's selections where they were, when it made the step.
func (ed *editor) undo(redo bool) bool {
	ed.snippet = nil
	b := ed.buf()
	if b == nil || ed.o.readOnly {
		return false
	}
	b.mu.Lock()
	var tx transaction
	var ok bool
	if redo {
		tx, ok = b.redoStep()
	} else {
		tx, ok = b.undoStep()
	}
	saved := tx.selBefore
	if redo {
		saved = tx.selAfter
	}
	var sels []sel
	if s, ok := saved.([]sel); ok && tx.owner == ed {
		// Copied with the buffer locked: the step keeps s on the other
		// stack, where EditRemote moves it in place.
		sels = slices.Clone(s)
	}
	made, madeText := b.version, b.text
	b.mu.Unlock()
	if !ok {
		return false
	}
	if ed.markedActive {
		ed.UnmarkText()
	}
	ed.sync()
	if sels != nil {
		// Of the text the step made, and moved through the edits made
		// after it before the editor followed.
		sels = followSels(b, sels, made, madeText, ed.view.version, ed.view.text)
		ed.sels = mergeSels(ed.clampSels(sels))
	}
	ed.reveal, ed.keepScrollX = revealFit, false
	ed.needsBuild = true
	ed.complete.close()
	return true
}

// copy writes the selections to the clipboard: a caret alone copies its
// whole line, which pastes above the line of a caret alone, as Zed and
// VS Code do.
func (ed *editor) copy(cut bool) {
	r := &ed.view.text
	var pieces []string
	var whole []bool
	var edits []Edit
	for _, s := range ed.sels {
		if s.empty() {
			line := r.LineOf(s.head)
			a, z := r.LineStart(line), min(r.Len(), r.LineEnd(line)+1)
			t := r.Slice(a, z)
			from := a
			if !strings.HasSuffix(t, "\n") {
				t += "\n"
				// The last line has no newline of its own to take along, so
				// a cut would leave an empty line (or, when it is empty,
				// nothing at all): take the one before it instead.
				if line > 0 {
					from = r.LineEnd(line - 1)
				}
			}
			pieces, whole = append(pieces, t), append(whole, true)
			edits = append(edits, Edit{Start: from, End: z})
			continue
		}
		pieces, whole = append(pieces, r.Slice(s.start(), s.end())), append(whole, false)
		edits = append(edits, Edit{Start: s.start(), End: s.end()})
	}
	var text strings.Builder
	for i, p := range pieces {
		if i > 0 && !whole[i-1] {
			text.WriteByte('\n')
		}
		text.WriteString(p)
	}
	clip := text.String()
	lens := make([]int, len(pieces))
	for i, p := range pieces {
		lens[i] = len(p)
	}
	lastClip = clipboard{size: len(clip), sum: maphash.String(clipSeed, clip), pieces: lens, lines: whole}
	ed.writeClipboard(clip)
	if cut && !ed.o.readOnly {
		ed.apply(edits, editOther, nil)
	}
}

// paste inserts text at the selections: a piece each when the clipboard
// holds what this editor copied from as many selections, whole lines
// above the lines of carets, or, when splitLines is true, a line each
// when multi-line text has as many lines as selections.
func (ed *editor) paste(text string, splitLines bool) {
	if ed.o.readOnly || text == "" {
		return
	}
	raw := text
	text = strings.ReplaceAll(text, "\r\n", "\n")
	r := &ed.view.text
	pieces := []string{text}
	whole := []bool{false}
	clip := lastClip
	copied := clip.holds(text)
	switch {
	case copied && len(clip.pieces) == len(ed.sels):
		pieces, whole = clip.split(text), clip.lines
	case copied && !slices.Contains(clip.lines, false):
		// Whole lines, from one caret or several: pasted as lines above
		// each caret's, as Zed's.
		whole = []bool{true}
	case splitLines && len(ed.sels) > 1:
		if trimmed := strings.TrimSuffix(lf(raw), "\n"); strings.Count(trimmed, "\n")+1 == len(ed.sels) {
			lines := strings.Split(trimmed, "\n")
			ed.replaceEach(editOther, false, func(i int, _ sel) string { return lines[i] })
			return
		}
	}
	var edits []Edit
	for i, s := range ed.sels {
		p, w := pieces[0], whole[0]
		if len(pieces) == len(ed.sels) {
			p, w = pieces[i], whole[i]
		}
		if w && s.empty() {
			a := r.LineStart(r.LineOf(s.head))
			edits = append(edits, Edit{Start: a, End: a, Text: p})
			continue
		}
		edits = append(edits, Edit{Start: s.start(), End: s.end(), Text: p})
	}
	sels := slices.Clone(ed.sels)
	ed.apply(edits, editOther, func(move func(int, bias) int) []sel {
		for i := range sels {
			sels[i].collapse(move(sels[i].end(), biasRight))
		}
		return sels
	})
}

// deleteMove deletes each selection, or from each caret to where fn
// takes it.
func (ed *editor) deleteMove(fn func(sel) int) bool {
	var edits []Edit
	for _, s := range ed.sels {
		if s.empty() {
			a, z := ed.deletion(s, fn)
			edits = append(edits, Edit{Start: a, End: z})
			continue
		}
		edits = append(edits, Edit{Start: s.start(), End: s.end()})
	}
	return ed.apply(ed.mergeDeletes(edits), editDeleting, nil)
}

// mergeEdits sorts edits and merges those that overlap.
func mergeEdits(edits []Edit) []Edit {
	slices.SortFunc(edits, func(a, b Edit) int { return a.Start - b.Start })
	out := edits[:0]
	for _, e := range edits {
		if n := len(out); n > 0 && e.Start <= out[n-1].End && e.Text == "" && out[n-1].Text == "" {
			out[n-1].End = max(out[n-1].End, e.End)
			continue
		}
		out = append(out, e)
	}
	return out
}

// backspace deletes before the carets: back to the previous tab stop in
// indentation, a pair of brackets just opened, else a character, all of
// a replacement as one, from before those next to the caret that show
// nothing within a line, as hidden marks.
func (ed *editor) backspace() bool {
	r := &ed.view.text
	tab := ed.tabSize()
	var edits []Edit
	for _, s := range ed.sels {
		if !s.empty() {
			edits = append(edits, Edit{Start: s.start(), End: s.end()})
			continue
		}
		head, _ := ed.view.passHidden(s.head, false)
		line := r.LineOf(head)
		a := r.LineStart(line)
		before := r.Slice(a, head)
		// In the indentation, back to the previous tab stop.
		if before != "" && strings.TrimLeft(before, " ") == "" && !ed.hardTabs() {
			col := len(before)
			to := (col - 1) / tab * tab
			edits = append(edits, Edit{Start: ed.overReplacements(head, a+to), End: head})
			continue
		}
		left := graphemeLeft(*r, head)
		if c, size := r.RuneBefore(head); text.IsCombiningMark(c) {
			left = head - size
		}
		start := ed.overReplacements(head, left)
		end := head
		// A pair of brackets just opened, its closer closed by the editor,
		// goes together, as Zed's.
		if l := ed.language(); l != nil && ed.o.autoClose && head == s.head {
			prev := r.Slice(start, head)
			for _, p := range l.AutoClose {
				if p.Open == prev && r.Slice(head, head+len(p.Close)) == p.Close && ed.autoclosedAt(head, p.Close) {
					end = head + len(p.Close)
					break
				}
			}
		}
		edits = append(edits, Edit{Start: start, End: end})
	}
	return ed.apply(ed.mergeDeletes(edits), editDeleting, nil)
}

// newline breaks the line at each caret, indenting the new line as the
// language says: one more level after an opening bracket, with the
// closing bracket on a line of its own, and continuing line comments.
func (ed *editor) newline() bool {
	r := &ed.view.text
	texts := make([]string, len(ed.sels))
	carets := make([]int, len(ed.sels))
	for i, s := range ed.sels {
		line := r.LineOf(s.start())
		a := r.LineStart(line)
		before := r.Slice(a, s.start())
		after := r.Slice(s.end(), r.LineEnd(r.LineOf(s.end())))
		indent := indentOf(r.Line(line))
		if len(indent) > len(before) {
			indent = before
		}
		// Return in a line comment goes on with it, as Zed's
		// extend_comment_on_newline. Splitting one after code, as
		// "if x { // a|b", keeps its rest commented at the indent the code
		// goes on at; at the line's end, Return stays a plain newline.
		l := ed.language()
		lineComment := l != nil && l.LineComment != "" && strings.HasPrefix(strings.TrimLeft(before, " \t"), l.LineComment)
		hasFollowingText := strings.TrimSpace(after) != ""
		trailing, marker := false, 0
		if !lineComment && hasFollowingText {
			marker, trailing = ed.inLineComment(s.start())
		}
		next := indent
		var levels int
		if trailing {
			code := strings.TrimRight(before[:marker], " \t")
			levels = ed.indentAfter(a+len(code), code)
		} else {
			levels = ed.indentAfter(s.start(), before)
		}
		for ; levels > 0; levels-- {
			next += ed.indentUnit()
		}
		for ; levels < 0 && next != ""; levels++ {
			next = outdentOnce(next, ed.tabSize())
		}
		if lineComment {
			next = indent
			if !ed.o.noCommentAtEnd || hasFollowingText {
				next += l.LineComment + " "
			}
		} else if trailing {
			lineComment = true
			next += l.LineComment + " "
		}
		t := "\n" + next
		caret := len(t)
		// Between brackets in code, the closer goes on a line of its own.
		if !lineComment && ed.closesBefore(before, after) {
			t += "\n" + indent
		}
		texts[i], carets[i] = t, caret
	}
	var edits []Edit
	for i, s := range ed.sels {
		start := s.start()
		line := r.LineOf(start)
		a := r.LineStart(line)
		if strings.TrimSpace(r.Slice(a, start)) == "" && r.Slice(start, r.LineEnd(line)) == "" && start > a {
			// Trailing whitespace of a blank line goes.
			edits = append(edits, Edit{Start: a, End: s.end(), Text: texts[i]})
			continue
		}
		edits = append(edits, Edit{Start: start, End: s.end(), Text: texts[i]})
	}
	sels := slices.Clone(ed.sels)
	return ed.apply(edits, editOther, func(move func(int, bias) int) []sel {
		delta := 0
		for i := range sels {
			e := edits[i]
			at := e.Start + delta + carets[i]
			delta += len(e.Text) - (e.End - e.Start)
			sels[i].collapse(at)
		}
		return sels
	})
}

// indentAfter returns how many levels more than its line a line Return
// opens at off is indented: as the highlighter says, when it knows, else
// one after a line ending in an opening bracket, or matching the
// language's IncreaseIndent.
func (ed *editor) indentAfter(off int, before string) int {
	if in, ok := ed.highlighter().(Indenter); ok {
		if levels, ok := in.IndentAfter(off); ok {
			return levels
		}
	}
	if ed.increasesIndent(before) {
		return 1
	}
	return 0
}

// increasesIndent reports whether the line before the caret, before,
// indents the next.
func (ed *editor) increasesIndent(before string) bool {
	l := ed.language()
	if l == nil {
		return false
	}
	if l.IncreaseIndent != nil {
		return l.IncreaseIndent.MatchString(before)
	}
	t := strings.TrimRight(before, " \t")
	if l.LineComment != "" {
		if i := strings.Index(t, l.LineComment); i >= 0 && !strings.ContainsAny(t[:i], "\"'`") {
			t = strings.TrimRight(t[:i], " \t")
		}
	}
	for _, p := range l.Brackets {
		if strings.HasSuffix(t, p.Open) && p.Open != "<" {
			return true
		}
	}
	return false
}

// closesBefore reports whether the caret is between an opening bracket
// and its closer.
func (ed *editor) closesBefore(before, after string) bool {
	l := ed.language()
	if l == nil {
		return false
	}
	b := strings.TrimRight(before, " \t")
	a := strings.TrimLeft(after, " \t")
	for _, p := range l.Brackets {
		if p.Open != "<" && strings.HasSuffix(b, p.Open) && strings.HasPrefix(a, p.Close) {
			return true
		}
	}
	return false
}

// newlineAround starts a line below (or above) the lines of the
// selections, indented as theirs.
func (ed *editor) newlineAround(above bool) bool {
	r := &ed.view.text
	var edits []Edit
	var carets []int
	for _, s := range ed.sels {
		a, z := ed.lineSpanOf(s)
		if above {
			indent := indentOf(r.Line(a))
			at := r.LineStart(a)
			edits = append(edits, Edit{Start: at, End: at, Text: indent + "\n"})
			carets = append(carets, len(indent))
			continue
		}
		line := r.Line(z)
		indent := indentOf(line)
		if ed.increasesIndent(line) {
			indent += ed.indentUnit()
		}
		at := r.LineEnd(z)
		edits = append(edits, Edit{Start: at, End: at, Text: "\n" + indent})
		carets = append(carets, 1+len(indent))
	}
	sels := slices.Clone(ed.sels)
	return ed.apply(edits, editOther, func(move func(int, bias) int) []sel {
		delta := 0
		for i := range sels {
			e := edits[i]
			sels[i].collapse(e.Start + delta + carets[i])
			delta += len(e.Text)
		}
		return sels
	})
}

// outdentOnce takes a level of indentation off indent.
func outdentOnce(indent string, tab int) string {
	if strings.HasSuffix(indent, "\t") {
		return indent[:len(indent)-1]
	}
	n := len(indent) - len(strings.TrimRight(indent, " "))
	return indent[:len(indent)-min(n, max(1, (n-1)%tab+1))]
}

// autoclosedAt reports whether the editor closed the bracket close at
// off, as it was opened.
func (ed *editor) autoclosedAt(off int, close string) bool {
	return slices.ContainsFunc(ed.autoclosed, func(a autoclose) bool { return a.at == off && a.close == close })
}

// naming has the edits made until the returned func runs name their step
// of undo step (as l10n's undoStep selects it), as "paste".
func (ed *editor) naming(step string) (done func()) {
	old := ed.step
	ed.step = step
	return func() { ed.step = old }
}

// commandSteps are the steps of undo the commands that aren't typing make,
// by the names l10n's undoStep selects.
var commandSteps = map[Command]string{
	Cut: "cut", CutToLineEnd: "cut", Paste: "paste",
	DeleteLine:  "deleteLines",
	MoveLinesUp: "moveLines", MoveLinesDown: "moveLines",
	DuplicateLinesUp: "duplicate", DuplicateLinesDown: "duplicate", DuplicateSelection: "duplicate",
	JoinLines: "joinLines", Transpose: "transpose",
	Indent: "indent", Outdent: "indent", Backtab: "indent",
	ToggleComment: "comment", ToggleBlockComment: "comment",
	SortLines: "sortLines", SortLinesCaseInsensitive: "sortLines", ReverseLines: "sortLines", UniqueLines: "sortLines",
	Uppercase: "changeCase", Lowercase: "changeCase", TitleCase: "changeCase", SnakeCase: "changeCase",
	KebabCase: "changeCase", CamelCase: "changeCase", PascalCase: "changeCase",
	TrimTrailingWhitespace: "trimWhitespace",
}
