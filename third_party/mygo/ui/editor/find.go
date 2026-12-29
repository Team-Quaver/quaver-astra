package editor

import (
	"math"
	"regexp"
	"regexp/syntax"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/l10n"
)

// finder is an editor's find bar and its matches, as Zed's buffer
// search: a query, case sensitive or not, whole words, a regular
// expression, in the selections or everywhere, and its replacement.
type finder struct {
	open        bool
	replacing   bool
	query       string
	replace     string
	caseSens    bool
	wholeWord   bool
	regex       bool
	inSelection bool
	scope       []sel
	focusQuery  bool
	typed       string // the query as the matches were last chosen for
	// The matches of the last search, and the text and options it was of;
	// subs are a regular expression's submatches, as found in the text.
	matches  []diffRange
	subs     [][]int
	dirty    []lineSpan // lines edits changed, to search again
	current  int
	stale    bool
	version  uint64
	searched string
	options  [4]bool
	// hiddenVer is the version of the diff's hidden lines the matches
	// were found of (hideV): they change with the gaps, not with the
	// text.
	hiddenVer    int
	err          error
	lower        string // the text lowered, for searching without case
	lowerVer     uint64
	lowerHasFold bool // cached lower text has a non-ASCII rune folding to ASCII (U+017F, U+212A)
	scrollTo     bool
	builtW       float32 // the editor's width the bar was built for
	// A split diff has one find for both sides: the new side's finder (the
	// one with the bar) has the old side's as peer, and the old side's has
	// the new side's as master; peerEd is the editor of the other. They search the same query, the
	// bar counts the matches of both, and stepping goes through the old
	// side's matches first, then the new side's; onPeer says the current
	// match is the old side's.
	peer, master *finder
	peerEd       *editor
	onPeer       bool
}

// ownsCurrent says this finder's current match is the one the bar is at.
func (f *finder) ownsCurrent() bool {
	switch {
	case f.master != nil:
		return f.master.onPeer
	case f.peer != nil:
		return !f.onPeer
	}
	return true
}

// together returns how many matches the bar counts, and the index of the
// current one among them (the old side's first), for a finder with a peer.
func (f *finder) together() (total, current int) {
	pn, n := len(f.peer.matches), len(f.matches)
	switch {
	case pn+n == 0:
		return 0, -1
	case f.onPeer && pn > 0:
		return pn + n, min(f.peer.current, pn-1)
	}
	return pn + n, pn + min(f.current, max(n-1, 0))
}

// stepBoth is step through the matches of both sides of a split diff, the
// old side's first, from the newest caret of the old side when fromOld,
// else of the new; past a side's last match it goes on to the other's.
func (f *finder) stepBoth(ed *editor, dir int, fromOld bool) bool {
	pf, pe := f.peer, f.peerEd
	f.search(ed)
	pf.search(pe)
	pn, total := len(pf.matches), len(pf.matches)+len(f.matches)
	if total == 0 {
		return false
	}
	ms, p, base := f.matches, ed.primary(), pn
	if fromOld {
		ms, p, base = pf.matches, pe.primary(), 0
	}
	var i int
	if dir > 0 {
		j := sort.Search(len(ms), func(i int) bool { return ms[i].start >= p.end() })
		if j < len(ms) && ms[j].start == p.start() && ms[j].end == p.end() {
			j++
		}
		i = base + j
	} else {
		i = base + sort.Search(len(ms), func(i int) bool { return ms[i].start >= p.start() }) - 1
	}
	i = (i%total + total) % total
	if i < pn {
		f.onPeer, pf.current = true, i
		m := pf.matches[i]
		pe.setSels([]sel{pe.newSel(m.start, m.end)}, revealCenter)
		pe.askRevealNow(m.start)
	} else {
		f.onPeer, f.current = false, i-pn
		m := f.matches[i-pn]
		ed.setSels([]sel{ed.newSel(m.start, m.end)}, revealCenter)
		ed.askRevealNow(m.start)
	}
	// Both sides paint again: the current match moved, maybe across.
	ed.update()
	pe.update()
	return true
}

// FindQuery is what find searches for, and how: the find bar's query
// and its options.
type FindQuery struct {
	Text                             string
	CaseSensitive, WholeWord, Regexp bool
}

func (f *finder) queryState() FindQuery {
	return FindQuery{
		Text:          f.query,
		CaseSensitive: f.caseSens,
		WholeWord:     f.wholeWord,
		Regexp:        f.regex,
	}
}

func (f *finder) setQuery(q FindQuery) {
	f.query, f.caseSens, f.wholeWord, f.regex = q.Text, q.CaseSensitive, q.WholeWord, q.Regexp
	f.typed = q.Text
	f.scrollTo = false
	f.stale = true
}

// maxMatches bounds the matches a search finds.
const maxMatches = 100000

func (f *finder) show(ed *editor, replace bool) {
	f.open = true
	f.replacing = f.replacing || replace
	if replace {
		f.replacing = true
	}
	// The selection, or the word at the caret, seeds the query.
	p := ed.primary()
	if !p.empty() && ed.view.text.LineOf(p.start()) == ed.view.text.LineOf(p.end()) {
		f.query = ed.slice(p.start(), p.end())
	} else if p.empty() && !ed.o.noCaretFind {
		if a, z := wordAt(ed.view.text, p.head, ed.wordChars()); z > a && f.query == "" {
			f.query = ed.slice(a, z)
		}
	}
	if f.inSelection {
		f.scope = nil
	}
	f.focusQuery = true
	f.stale = true
	f.scrollTo = true
	// The bar opens anew: its match comes into view again, even one the
	// user scrolled away from.
	ed.forgetReveal()
	ed.needsBuild = true
}

// update searches again when the text, the query or the options
// changed, and selects the match at or after the caret as the query is
// typed, as Zed's search does.
func (f *finder) update(ed *editor) {
	if f.query != f.typed {
		f.typed = f.query
		f.scrollTo = true
	}
	f.search(ed)
	if !f.scrollTo || len(f.matches) == 0 {
		return
	}
	f.scrollTo = false
	f.current = f.nearest(ed.primary().start())
	f.onPeer = false
	m := f.matches[f.current]
	// In the middle of the view when out of it, either way, and out of a
	// fold.
	ed.setSels([]sel{ed.newSel(m.start, m.end)}, revealCenter)
	if ed.o.sharedScroll == nil {
		ed.doReveal()
	}
	ed.askReveal(m.start)
}

// search finds the matches of the query in the text again when either
// changed: after edits, a plain query only in the lines they changed,
// the others' matches having moved with them (moved).
func (f *finder) search(ed *editor) {
	opts := [4]bool{f.caseSens, f.wholeWord, f.regex, f.inSelection}
	// A diff's shown lines change with its gaps, and with nothing short
	// of the text: the matches follow them too (hiddenVer).
	hv := 0
	if ds, ok := ed.o.decor.(*diffSide); ok {
		hv = ds.hideV
	}
	// The gaps moved under the same query of the same text: the matches
	// are found again around the caret, as a different set they are.
	same := f.version == ed.view.version && f.searched == f.query && f.options == opts
	reanchor := same && f.hiddenVer != hv
	if !f.stale && same && f.hiddenVer == hv {
		if len(f.dirty) > 0 {
			f.searchLines(ed)
		}
		return
	}
	if ed.o.decor == nil && opts == [4]bool{} && f.options == opts &&
		f.version == ed.view.version && f.lowerVer == ed.view.version && f.lower != "" &&
		len(f.dirty) == 0 && f.narrowASCIIQuery() {
		f.searched, f.stale = f.query, false
		f.current = min(f.current, max(0, len(f.matches)-1))
		return
	}
	if opts[3] != f.options[3] {
		// Finding in the selection takes the selections there are now.
		f.scope = nil
	}
	f.stale, f.dirty = false, nil
	f.version, f.searched, f.options, f.hiddenVer = ed.view.version, f.query, opts, hv
	f.matches, f.subs = f.matches[:0], f.subs[:0]
	f.err = nil
	if f.query == "" {
		return
	}
	if f.inSelection && f.scope == nil {
		for _, s := range ed.sels {
			if !s.empty() {
				f.scope = append(f.scope, s)
			}
		}
	}
	asciiQuery := !f.regex && !f.caseSens && isASCII(f.query)
	hasLower := f.lowerVer == ed.view.version && f.lower != ""
	var text, lower string
	foldASCII := false
	switch {
	case asciiQuery && hasLower:
		foldASCII = f.canFoldASCII(f.query)
		if foldASCII {
			lower = f.lower
		}
		if foldASCII && !f.wholeWord {
			// Plain ASCII matching only needs the folded bytes and their offsets.
			text = f.lower
		} else {
			text = ed.view.text.String()
		}
	case asciiQuery:
		text = ed.view.text.String()
		f.lower, f.lowerHasFold = asciiLowerCheck(text)
		f.lowerVer = ed.view.version
		foldASCII = f.canFoldASCII(f.query)
		if foldASCII {
			lower = f.lower
		}
	default:
		text = ed.view.text.String()
	}
	f.scan(ed, text, lower, foldASCII, 0, func(m diffRange, sub []int) bool {
		f.matches = append(f.matches, m)
		if sub != nil {
			f.subs = append(f.subs, sub)
		}
		return len(f.matches) < maxMatches
	})
	if reanchor {
		f.current = f.nearest(ed.primary().start())
	} else {
		f.current = min(f.current, max(0, len(f.matches)-1))
	}
}

// narrowASCIIQuery checks old match positions when the query grows. The
// prior search must have seen every match, including those the non-overlap
// rule could hide if the old query could overlap itself.
func (f *finder) narrowASCIIQuery() bool {
	// Keep the overlap check bounded for queries pasted from large selections.
	const maxPrefixLength = 64
	if len(f.searched) == 0 || len(f.searched) >= len(f.query) || len(f.query) > maxPrefixLength ||
		len(f.matches) >= maxMatches || !f.canFoldASCII(f.searched) || !f.canFoldASCII(f.query) {
		return false
	}
	// When candidates are dense, a full strings.Index scan can be faster
	// than checking each position separately.
	const minBytesPerMatch = 128
	if len(f.matches) > max(1, len(f.lower)/minBytesPerMatch) {
		return false
	}
	old, query := asciiLower(f.searched), asciiLower(f.query)
	if !strings.HasPrefix(query, old) {
		return false
	}
	for i := 1; i < len(old); i++ {
		if strings.HasSuffix(old, old[:i]) {
			return false
		}
	}
	matches, next := f.matches[:0], 0
	for _, m := range f.matches {
		if m.start >= next && strings.HasPrefix(f.lower[m.start:], query) {
			next = m.start + len(query)
			matches = append(matches, diffRange{m.start, next})
		}
	}
	f.matches = matches
	return true
}

// scan finds the query in text, which starts at byte base of the editor's
// text (lower its lowered ASCII, when known), and calls found with each
// match it keeps, and a regular expression's submatches, until found
// returns false. The lines a diff collapses hold no matches: its find
// runs over the lines it shows, one shown range at a time, and a jump to
// a match of theirs would land on the gap's separator.
func (f *finder) scan(ed *editor, text, lower string, foldASCII bool, base int, found func(m diffRange, sub []int) bool) {
	// The query's matcher, made once for the shown ranges of one search.
	var re *regexp.Regexp
	var rm regexMatcher
	switch {
	case f.regex:
		var err error
		if rm, err = compileRegexMatcher(f.query, f.caseSens); err != nil {
			f.err = err
			return
		}
		re = rm.re
	case f.caseSens:
		// Exact byte match on text.
	case foldASCII:
		if lower == "" {
			var hasFold bool
			lower, hasFold = asciiLowerCheck(text)
			if hasFold && !asciiFoldOnly(f.query) {
				foldASCII = false
				re = regexp.MustCompile("(?i)" + regexp.QuoteMeta(f.query))
			}
		}
	default:
		re = regexp.MustCompile("(?i)" + regexp.QuoteMeta(f.query))
	}
	var hidden []diffRange
	if ds, ok := ed.o.decor.(*diffSide); ok {
		r := &ed.view.text
		for _, sp := range ds.hidden() {
			from, to := max(0, min(sp.from, r.LineCount()-1)), max(0, min(sp.to, r.LineCount()-1))
			end := r.LineEnd(to)
			if to+1 < r.LineCount() {
				// The gap's last line's newline hides with it, for the
				// shown range after it to start at a line start.
				end = r.LineStart(to + 1)
			}
			// The spans are of the whole text, and the search of a slice
			// of it, as the lines an edit touched search again
			// (searchLines), clips them to its window.
			hidden = append(hidden, diffRange{r.LineStart(from), end})
		}
	}
	from, to := base, base+len(text)
	for _, h := range hidden {
		start, end := max(h.start, base), min(h.end, to)
		if end <= start {
			continue
		}
		if start <= from {
			from = max(from, end)
			continue
		}
		if from >= to {
			break
		}
		if !f.scanShown(ed, text, lower, foldASCII, re, &rm, base, from, start, found) {
			return
		}
		from = end
	}
	f.scanShown(ed, text, lower, foldASCII, re, &rm, base, min(from, to), to, found)
}

type regexMatcher struct {
	re         *regexp.Regexp
	pat        string
	after      *regexp.Regexp
	hasBegin   bool
	hasEnd     bool
	hasEndText bool
}

func compileRegexMatcher(query string, caseSens bool) (regexMatcher, error) {
	pat := query
	if !caseSens {
		pat = "(?i)" + pat
	}
	expr := "(?m)" + pat
	re, err := regexp.Compile(expr)
	if err != nil {
		return regexMatcher{}, err
	}
	hasBegin, hasEnd, hasEndText := parseRegexAnchors(expr)
	return regexMatcher{
		re:         re,
		pat:        pat,
		hasBegin:   hasBegin,
		hasEnd:     hasEnd,
		hasEndText: hasEndText,
	}, nil
}

// regexNeedsLeftContext reports whether pat contains a zero-width assertion
// whose result depends on text before a search's starting offset.
func regexNeedsLeftContext(pat string) bool {
	hasBegin, _, _ := parseRegexAnchors(pat)
	return hasBegin
}

func parseRegexAnchors(expr string) (hasBegin, hasEnd, hasEndText bool) {
	p, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return true, true, true
	}
	var walk func(*syntax.Regexp)
	walk = func(r *syntax.Regexp) {
		switch r.Op {
		case syntax.OpBeginLine, syntax.OpBeginText:
			hasBegin = true
		case syntax.OpEndLine:
			hasEnd = true
		case syntax.OpEndText:
			hasEnd, hasEndText = true, true
		case syntax.OpWordBoundary, syntax.OpNoWordBoundary:
			hasBegin, hasEnd = true, true
		}
		for _, sub := range r.Sub {
			walk(sub)
		}
	}
	walk(p)
	return
}

// scanRegexMatches yields each non-empty submatch index slice for re in seg
// in document order, stopping early when yield returns false.
func scanRegexMatches(re *regexp.Regexp, seg string, needsLeftContext bool, batch int, yield func(m []int) bool) bool {
	if batch <= 0 {
		batch = maxMatches
	}
	if needsLeftContext {
		seen := 0
		for limit := batch; ; {
			ms := re.FindAllStringSubmatchIndex(seg, limit)
			for _, m := range ms[seen:] {
				if m[1] == m[0] {
					continue
				}
				if !yield(m) {
					return false
				}
			}
			if limit < 0 || len(ms) < limit {
				return true
			}
			seen = len(ms)
			if limit > math.MaxInt/2 {
				limit = -1
			} else {
				limit *= 2
			}
		}
	}
	for at := 0; at < len(seg); {
		ms := re.FindAllStringSubmatchIndex(seg[at:], batch)
		if len(ms) == 0 {
			return true
		}
		lastStart, lastEnd := ms[len(ms)-1][0], ms[len(ms)-1][1]
		for _, m := range ms {
			if m[1] == m[0] {
				continue
			}
			if at > 0 {
				for j := range m {
					if m[j] >= 0 {
						m[j] += at
					}
				}
			}
			if !yield(m) {
				return false
			}
		}
		if len(ms) < batch {
			return true
		}
		at += lastEnd
		if lastStart == lastEnd {
			if at >= len(seg) {
				return true
			}
			_, width := utf8.DecodeRuneInString(seg[at:])
			at += width
		}
	}
	return true
}

// findNext returns the leftmost submatch of rm in seg[:end] starting at or
// after at, preserving seg's true left context for ^, \A, \b, and \B.
func (rm *regexMatcher) findNext(seg string, at, end int) []int {
	if at >= end {
		return nil
	}
	if at == 0 || !rm.hasBegin {
		m := rm.re.FindStringSubmatchIndex(seg[at:end])
		if m == nil {
			return nil
		}
		if at > 0 {
			for j := range m {
				if m[j] >= 0 {
					m[j] += at
				}
			}
		}
		return m
	}
	if rm.after == nil {
		rm.after = regexp.MustCompile("(?m)(?s:^.+?)(" + rm.pat + ")")
	}
	_, prevSize := utf8.DecodeLastRuneInString(seg[:at])
	prevStart := at - max(prevSize, 1)
	sub := rm.after.FindStringSubmatchIndex(seg[prevStart:end])
	if sub == nil {
		return nil
	}
	m := sub[2:]
	for j := range m {
		if m[j] >= 0 {
			m[j] += prevStart
		}
	}
	return m
}

// skipWordStart returns the earliest offset after a (up to limit) that is not
// immediately preceded by a word rune, so a whole-word match can start there.
func skipWordStart(seg string, a, limit int, extra string) int {
	p := a
	for p < limit {
		r, sz := utf8.DecodeRuneInString(seg[p:limit])
		p += max(sz, 1)
		if classOf(r, extra) != classWord {
			break
		}
	}
	return p
}

// scanShown finds the query in the shown range [from, to) of the editor's
// text, which text holds from base, and whether to keep going: the range
// starts and ends at line starts, for a regular expression's anchors to
// mean in it what they mean in the whole text ($ and \z match empty at a
// gap's edge, and empty matches hold nothing), and the cap counts the
// matches kept, of the lines the diff shows (scan).
func (f *finder) scanShown(ed *editor, text, lower string, foldASCII bool, re *regexp.Regexp, rm *regexMatcher, base, from, to int, found func(m diffRange, sub []int) bool) bool {
	if to <= from {
		return true
	}
	seg := text[from-base : to-base]
	extra := ed.wordChars()
	// The saved selections have ordered, non-overlapping starts and ends,
	// even after edits. Searching each clipped selection directly skips
	// text outside the scope and avoids letting a boundary-crossing
	// candidate swallow a valid match inside a selection.
	eachRange := func(fn func(lo, hi int) bool) bool {
		if !f.inSelection || len(f.scope) == 0 {
			return fn(0, len(seg))
		}
		scope := f.scope
		if len(scope) > 1 && from > 0 {
			scope = scope[sort.Search(len(scope), func(i int) bool { return scope[i].end() > from }):]
		}
		for _, s := range scope {
			if s.start() >= to {
				break
			}
			lo := max(0, s.start()-from)
			hi := min(len(seg), s.end()-from)
			if hi <= lo {
				continue
			}
			if !fn(lo, hi) {
				return false
			}
		}
		return true
	}
	switch {
	case f.regex:
		if !f.wholeWord && !(f.inSelection && len(f.scope) > 0) {
			return scanRegexMatches(re, seg, rm.hasBegin, maxMatches, func(m []int) bool {
				for j := range m {
					if m[j] >= 0 {
						m[j] += from
					}
				}
				return found(diffRange{m[0], m[1]}, m)
			})
		}
		return eachRange(func(lo, hi int) bool {
			end := hi
			if rm.hasEnd && hi < len(seg) && (rm.hasEndText || seg[hi] != '\n') {
				end = len(seg)
			}
			for at := lo; at < hi; {
				m := rm.findNext(seg, at, end)
				if m == nil || m[0] >= hi {
					return true
				}
				a, b := m[0], m[1]
				if b == a {
					_, sz := utf8.DecodeRuneInString(seg[a:hi])
					at = a + max(sz, 1)
					continue
				}
				if b > hi {
					return true
				}
				if !f.wholeWord || isWholeWord(seg, a, b, extra) {
					for j := range m {
						if m[j] >= 0 {
							m[j] += from
						}
					}
					if !found(diffRange{m[0], m[1]}, m) {
						return false
					}
					at = b
				} else {
					at = skipWordStart(seg, a, hi, extra)
				}
			}
			return true
		})
	case f.caseSens || foldASCII:
		q, in := f.query, seg
		if !f.caseSens {
			q, in = asciiLower(f.query), lower[from-base:to-base]
		}
		return eachRange(func(lo, hi int) bool {
			for at := lo; at < hi; {
				i := strings.Index(in[at:hi], q)
				if i < 0 {
					return true
				}
				a, b := at+i, at+i+len(q)
				if !f.wholeWord || isWholeWord(seg, a, b, extra) {
					if !found(diffRange{from + a, from + b}, nil) {
						return false
					}
					at = b
				} else {
					at = skipWordStart(seg, a, hi, extra)
				}
			}
			return true
		})
	default:
		return eachRange(func(lo, hi int) bool {
			for at := lo; at < hi; {
				m := re.FindStringIndex(seg[at:hi])
				if m == nil {
					return true
				}
				a, b := at+m[0], at+m[1]
				if !f.wholeWord || isWholeWord(seg, a, b, extra) {
					if !found(diffRange{from + a, from + b}, nil) {
						return false
					}
					at = b
				} else {
					at = skipWordStart(seg, a, hi, extra)
				}
			}
			return true
		})
	}
}

// moved follows edits of the text the matches were found in: those an
// edit touches go, the others move with the text, and the lines it
// changed are searched again (searchLines). A regular expression, whose
// matches can span lines, or a query of several lines, searches again.
func (f *finder) moved(cs []change) {
	if f.stale || f.regex || f.query == "" || strings.Contains(f.query, "\n") {
		f.stale = true
		return
	}
	out := f.matches[:0]
	// Both lists are in document order. A match clear of the next
	// change shifts by the cumulative byte delta of the preceding one.
	i, delta := 0, 0
	for _, m := range f.matches {
		for i < len(cs) && cs[i].oldEnd < m.start {
			delta = cs[i].newEnd - cs[i].oldEnd
			i++
		}
		if i < len(cs) && cs[i].oldStart <= m.end {
			continue // search again even when the change just touches an end
		}
		out = append(out, diffRange{m.start + delta, m.end + delta})
	}
	f.matches = out
	for i := range f.dirty {
		f.dirty[i] = lineSpan{mapLine(f.dirty[i].from, cs), mapLine(f.dirty[i].to, cs)}
	}
	for _, c := range cs {
		f.dirty = append(f.dirty, lineSpan{c.newLine, c.newEndLine})
	}
}

// searchLines searches the lines edits changed again, as moved left them.
func (f *finder) searchLines(ed *editor) {
	r := &ed.view.text
	n := r.LineCount()
	spans := mergeSpans(f.dirty)
	f.dirty = nil
	matches := f.matches
	out := matches[:0]
	next, lastLine := 0, -1
	inPlace := true
	var found []diffRange
	for _, sp := range spans {
		from, to := min(sp.from, n-1), min(sp.to, n-1)
		if from <= lastLine {
			break // the remaining spans also clamp to the last line
		}
		lastLine = to
		a, z := r.LineStart(from), r.LineEnd(to)
		first, _ := slices.BinarySearchFunc(matches[next:], a, func(m diffRange, off int) int { return m.start - off })
		first += next
		end := first
		for end < len(matches) && matches[end].start <= z {
			end++
		}
		found = found[:0]
		f.scan(ed, r.Slice(a, z), "", !f.regex && !f.caseSens && isASCII(f.query), a, func(m diffRange, _ []int) bool {
			found = append(found, m)
			return true
		})
		// A single splice can use the original slice's spare capacity.
		if len(spans) == 1 {
			out = slices.Replace(matches, first, end, found...)
			next = len(matches)
			break
		}
		// Copy each unchanged range once. Reuse the match slice unless
		// a growing prefix would overwrite matches we haven't read yet.
		out = append(out, matches[next:first]...)
		if inPlace && end < len(matches) && len(out)+len(found) > end {
			tmp := make([]diffRange, len(out), max(len(matches), len(out)+len(found)))
			copy(tmp, out)
			out, inPlace = tmp, false
		}
		out = append(out, found...)
		next = end
	}
	f.matches = append(out, matches[next:]...)
	if len(f.matches) > maxMatches {
		f.matches = f.matches[:maxMatches]
	}
	f.current = min(f.current, max(0, len(f.matches)-1))
}

// canFoldASCII reports whether a case-insensitive literal search for query can
// use f.lower (whose lowerHasFold flag reflects the current buffer version).
func (f *finder) canFoldASCII(query string) bool {
	return isASCII(query) && (!f.lowerHasFold || asciiFoldOnly(query))
}

// asciiFoldOnly reports whether every rune of s is ASCII and has no non-ASCII
// Unicode simple case-fold equivalent (unlike K/k with U+212A or S/s with U+017F).
func asciiFoldOnly(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c >= utf8.RuneSelf {
			return false
		}
		for r := unicode.SimpleFold(rune(c)); r != rune(c); r = unicode.SimpleFold(r) {
			if r >= utf8.RuneSelf {
				return false
			}
		}
	}
	return true
}

// foldsToASCII reports whether a non-ASCII rune has an ASCII Unicode simple
// case-fold equivalent (such as U+212A 'K' or U+017F 'ſ').
func foldsToASCII(r rune) bool {
	if r < utf8.RuneSelf {
		return false
	}
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if f < utf8.RuneSelf {
			return true
		}
	}
	return false
}

// asciiLowerCheck lowers the ASCII letters of s, keeping its length, and
// reports whether s contains any non-ASCII rune that case-folds to ASCII.
func asciiLowerCheck(s string) (string, bool) {
	b := []byte(s)
	hasFold := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		} else if c >= utf8.RuneSelf && !hasFold {
			r, size := utf8.DecodeRune(b[i:])
			if foldsToASCII(r) {
				hasFold = true
			}
			i += size - 1
		}
	}
	return string(b), hasFold
}

// asciiLower lowers the ASCII letters of s, keeping its length.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// nearest returns the match at or after off, round to the first.
func (f *finder) nearest(off int) int {
	i := sort.Search(len(f.matches), func(i int) bool { return f.matches[i].start >= off })
	if i == len(f.matches) {
		return 0
	}
	return i
}

// step selects the next match (or previous) after the newest caret.
func (f *finder) step(ed *editor, dir int) bool {
	switch {
	case f.peer != nil:
		// From the side the current match is on, as from the bar.
		return f.stepBoth(ed, dir, f.onPeer)
	case f.master != nil:
		// From the old side's caret, with the keyboard on it.
		return f.master.stepBoth(f.peerEd, dir, true)
	}
	f.search(ed)
	if len(f.matches) == 0 {
		return false
	}
	p := ed.primary()
	var i int
	if dir > 0 {
		i = f.nearest(p.end())
		if f.matches[i].start == p.start() && f.matches[i].end == p.end() && i+1 <= len(f.matches) {
			i = (i + 1) % len(f.matches)
		}
	} else {
		i = f.nearest(p.start()) - 1
		if i < 0 {
			i = len(f.matches) - 1
		}
	}
	f.current = i
	m := f.matches[i]
	ed.setSels([]sel{ed.newSel(m.start, m.end)}, revealCenter)
	// The user asked for this match: it comes into view again, even the
	// one shown, which the user may have scrolled away from.
	ed.askRevealNow(m.start)
	return true
}

// replaceOne replaces the current match when selected, and goes to the
// next.
func (f *finder) replaceOne(ed *editor) {
	if f.peer != nil && f.onPeer {
		// The current match is the old side's of a split diff, which is
		// read-only, not whatever the new side still has selected.
		f.step(ed, 1)
		return
	}
	defer ed.naming("replace")()
	f.search(ed)
	p := ed.primary()
	replace := f.replacer(ed)
	for i, m := range f.matches {
		if m.start == p.start() && m.end == p.end() {
			with := lf(replace(i))
			ed.apply([]Edit{{Start: m.start, End: m.end, Text: with}}, editOther, func(move func(int, bias) int) []sel {
				at := move(m.start, biasLeft) + len(with)
				return []sel{ed.newSel(at, at)}
			})
			f.search(ed)
			f.current = i
			f.step(ed, 1)
			return
		}
	}
	f.step(ed, 1)
}

// replaceAll replaces every match, as one step of undo.
func (f *finder) replaceAll(ed *editor) {
	defer ed.naming("replaceAll")()
	f.search(ed)
	if len(f.matches) == 0 {
		return
	}
	edits := make([]Edit, len(f.matches))
	replace := f.replacer(ed)
	for i, m := range f.matches {
		edits[i] = Edit{Start: m.start, End: m.end, Text: replace(i)}
	}
	ed.apply(edits, editOther, nil)
}

// replacer expands all matches of one command with the same expression.
// Submatch offsets refer to the whole text, including context for \b and ^.
func (f *finder) replacer(ed *editor) func(int) string {
	if f.regex && len(f.subs) != 0 {
		pat := f.query
		if !f.caseSens {
			pat = "(?i)" + pat
		}
		if re, err := regexp.Compile("(?m)" + pat); err == nil {
			text := ed.view.text.String()
			return func(i int) string {
				if i >= len(f.subs) {
					return f.replace
				}
				return string(re.ExpandString(nil, f.replace, text, f.subs[i]))
			}
		}
	}
	return func(int) string { return f.replace }
}

// status is what the bar says of the matches, in the language of tx.
func (f *finder) status(tx l10n.Messages) string {
	if f.peer != nil {
		total, cur := f.together()
		switch {
		case f.err != nil || f.peer.err != nil:
			return tx.Invalid()
		case f.query == "":
			return ""
		case total == 0:
			return tx.NoResults()
		}
		return tx.Matches(cur+1, total)
	}
	switch {
	case f.err != nil:
		return tx.Invalid()
	case f.query == "":
		return ""
	case len(f.matches) == 0:
		return tx.NoResults()
	case len(f.matches) >= maxMatches:
		return tx.MatchesMore(f.current+1, len(f.matches))
	}
	return tx.Matches(f.current+1, len(f.matches))
}

// selectAll selects every match, as alt-enter in Zed's search bar.
func (f *finder) selectAll(ed *editor) {
	f.search(ed)
	if len(f.matches) == 0 {
		return
	}
	sels := make([]sel, 0, len(f.matches))
	for _, m := range f.matches {
		sels = append(sels, ed.newSel(m.start, m.end))
	}
	ed.setSels(sels, revealFit)
	f.open = false
	ed.refocus = true
}

// goToLine is the bar going to a line: line[:column], or +n and -n
// lines from the caret, as Zed's go to line, which shows the line as it
// is typed and goes back where it was on Escape.
type goToLine struct {
	open    bool
	text    string
	focus   bool
	savedY  float64
	savedX  float32
	preview int
}

func (g *goToLine) show(ed *editor) {
	g.open, g.text, g.focus = true, "", true
	g.savedY, g.savedX = ed.scrollY, ed.scrollX
	g.preview = -1
	ed.needsBuild = true
}

func (g *goToLine) close(ed *editor) {
	g.open = false
	ed.setScroll(g.savedY)
	ed.scrollX = g.savedX
	g.preview = -1
	ed.refocus = true
}

// target parses the text into a line and column, from 0.
func (g *goToLine) target(ed *editor) (int, int, bool) {
	s := strings.TrimSpace(g.text)
	if s == "" {
		return 0, 0, false
	}
	cur := ed.view.text.LineOf(ed.primary().head)
	rel := 0
	if s[0] == '+' || s[0] == '-' {
		rel = 1
		if s[0] == '-' {
			rel = -1
		}
		s = s[1:]
	}
	parts := strings.SplitN(s, ":", 2)
	line, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, false
	}
	col := 0
	if len(parts) == 2 {
		if c, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil && c > 0 {
			col = c - 1
		}
	}
	if rel != 0 {
		line = cur + rel*line
	} else {
		line--
	}
	line = max(0, min(line, ed.view.text.LineCount()-1))
	// The column counts characters, the position bytes.
	return line, byteOfRuneIn(ed.view.text.Line(line), col), true
}
