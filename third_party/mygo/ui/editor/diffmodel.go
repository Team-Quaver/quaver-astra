package editor

import (
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/internal/diff"
	"github.com/egoist/mygo/internal/rope"
)

// diffModel keeps the hunks between the lines of two buffers, old and
// new, as either changes. An edit of the new text compares again only
// the lines around it, from the unchanged lines before the hunks it
// touches to those after, as each keystroke would otherwise compare the
// whole texts; a change of the old text compares them anew.
type diffModel struct {
	old, new         *Buffer
	oldText, newText rope.Text
	oldVer, newVer   uint64
	hunks            []diff.Hunk
	// version counts the changes of hunks, for the caches of what they
	// show.
	version uint64
	words   map[wordKey]*hunkWords
	// eol compares lines with their line feeds, as git diff does, for a
	// diff that is not edited: a last line without one differs from the
	// same line with one, and the empty line an editor starts after a
	// final newline is no line. An edited diff compares lines without
	// them, as typing after the final newline adds that line.
	eol bool
	// ignoreWhitespace pairs lines by their non-whitespace bytes.
	ignoreWhitespace bool
	// job compares the whole texts off the main thread, nil when none
	// does: until it is done the texts are the buffers' as they are now,
	// and the hunks the last ones, moved through the edits since (carry),
	// of the versions oldVer and newVer.
	job *diffJob
}

// diffJob is a comparison of the whole texts on a goroutine of its own:
// its texts, of the versions it compares, and when done the hunks.
type diffJob struct {
	oldText, newText rope.Text
	oldVer, newVer   uint64
	hunks            []diff.Hunk
	done             atomic.Bool // hunks are set
}

// diffPad is how many unchanged lines around an edit are compared
// again with it.
const diffPad = 3

// diffMaxRegion is how many lines an edit compares again at most
// before comparing the whole texts.
const diffMaxRegion = 20000

// diffSyncLines and diffSyncBytes are the most lines and bytes of the two
// texts together compared on the main thread; larger texts shown in a
// window are compared on a goroutine (full). Two texts of 5,000 lines
// of 100 bytes take 1 to 7 ms to compare on one core, whether all, half
// or 2% of their lines change: under half a frame, which keeps most
// source files without a frame shown before their changes. 700,000 lines
// take seconds. Few long lines cost by their bytes, which are split and
// hashed.
const (
	diffSyncLines = 10000
	diffSyncBytes = 1 << 20
)

func (d *diffModel) set(old, new *Buffer, eol, ignoreWhitespace bool) {
	if d.old != old || d.new != new || d.eol != eol || d.ignoreWhitespace != ignoreWhitespace {
		d.old, d.new, d.eol, d.ignoreWhitespace = old, new, eol, ignoreWhitespace
		d.oldVer, d.newVer = ^uint64(0), ^uint64(0)
		// The comparison of other texts, which goes on, is dropped.
		d.job = nil
	}
}

// comparing reports whether the texts are being compared off the main
// thread, the hunks being the last ones, moved, until they are.
func (d *diffModel) comparing() bool { return d.job != nil }

// update compares the texts again where they changed, and reports
// whether the hunks changed.
func (d *diffModel) update() bool {
	if d.old == nil || d.new == nil {
		changed := d.hunks != nil
		d.hunks, d.job = nil, nil
		if changed {
			d.version++
			d.words = nil
		}
		return changed
	}
	oldText, oldVer := d.old.snapshot()
	newText, newVer := d.new.snapshot()
	took := false
	if j := d.job; j != nil && d.old != d.new {
		if j.oldVer != oldVer {
			// The old text changed since: compare it anew.
			d.full(oldText, newText, oldVer, newVer)
			return true
		}
		if !j.done.Load() {
			// The texts show as they are, with the last hunks moved
			// through their edits, until then.
			if newVer == d.newVer {
				return false
			}
			if len(d.hunks) == 0 {
				d.oldText, d.newText, d.newVer = oldText, newText, newVer
				return false
			}
			d.hunks = d.carry(oldText, newText, oldVer, newVer)
			d.oldText, d.newText, d.newVer = oldText, newText, newVer
			d.version++
			d.words = nil
			return true
		}
		// The hunks of the versions compared, which the edits of the new
		// text since move and compare again around them, as any edit.
		d.job = nil
		d.oldText, d.newText, d.oldVer, d.newVer = j.oldText, j.newText, j.oldVer, j.newVer
		d.hunks = j.hunks
		d.version++
		d.words = nil
		took = true
	}
	if oldVer == d.oldVer && newVer == d.newVer && d.old != d.new {
		return took
	}
	if d.old == d.new {
		d.job = nil
		changed := d.hunks != nil
		d.hunks, d.oldVer, d.newVer = nil, oldVer, newVer
		d.oldText, d.newText = oldText, newText
		if changed {
			d.version++
			d.words = nil
		}
		return changed
	}
	if oldVer != d.oldVer || newText.Len() == 0 || d.newText.Len() == 0 {
		d.full(oldText, newText, oldVer, newVer)
		return true
	}
	changes, ver, ok := d.new.changesSince(d.newVer)
	if !ok || ver != newVer {
		d.full(oldText, newText, oldVer, newVer)
		return true
	}
	// The lines the edits touched, in the new text, and the hunks moved
	// with the lines after them. Hunks next to an edit are touched too, as
	// lines it inserts where lines were deleted may be those lines again;
	// they are compared again with the edit.
	dirtyFrom, dirtyTo := -1, -1
	grow := func(a, b int) {
		if dirtyFrom < 0 {
			dirtyFrom, dirtyTo = a, b
			return
		}
		dirtyFrom, dirtyTo = min(dirtyFrom, a), max(dirtyTo, b)
	}
	touched := make([]bool, len(d.hunks))
	// The hunks before, which a comparison of the whole texts moves while
	// it runs (carry).
	prev, prevVer := d.hunks, d.newVer
	d.hunks = slices.Clone(d.hunks)
	for _, cs := range changes {
		for _, c := range cs {
			// The lines the change replaced, where the changes before it
			// in its version put them, as the hunks and dirty lines are.
			lo, hi := c.newLine, c.newLine+c.oldEndLine-c.oldLine
			delta := (c.newEndLine - c.newLine) - (hi - lo)
			// The dirty lines after the change move with it.
			if dirtyFrom >= 0 {
				if dirtyFrom > hi {
					dirtyFrom += delta
				}
				if dirtyTo > hi {
					dirtyTo += delta
				} else if dirtyTo >= lo {
					dirtyTo = max(dirtyTo+delta, c.newEndLine)
				}
			}
			grow(c.newLine, c.newEndLine)
			for i := range d.hunks {
				h := &d.hunks[i]
				switch {
				case h.B1 < lo && h.B0 < lo:
				case h.B0 > hi+1:
					h.B0 += delta
					h.B1 += delta
				default:
					touched[i] = true
					h.B0 = min(h.B0, c.newLine)
					h.B1 = max(h.B1+delta, h.B0)
				}
			}
		}
	}
	d.newText, d.newVer = newText, newVer
	if dirtyFrom < 0 {
		return took
	}
	if !d.redo(dirtyFrom, dirtyTo, touched) {
		d.hunks, d.newVer = prev, prevVer
		d.full(oldText, newText, oldVer, newVer)
	}
	return true
}

// full compares the whole texts: on the main thread when they are small,
// or while no window shows the buffers, as for an app's Hunks with no
// view; otherwise on a goroutine, whose hunks update takes once done,
// which draws the windows showing the buffers again. Until then the
// hunks are the last ones, moved through the edits since, as a text read
// again keeps the folds and annotations of its lines that did not
// change; its result is dropped if the old text changes, or set is given
// other buffers, before.
func (d *diffModel) full(oldText, newText rope.Text, oldVer, newVer uint64) {
	small := oldText.LineCount()+newText.LineCount() <= diffSyncLines && oldText.Len()+newText.Len() <= diffSyncBytes
	sync := small || !d.old.watched() && !d.new.watched()
	var kept []diff.Hunk
	if !sync {
		kept = d.carry(oldText, newText, oldVer, newVer)
	}
	d.oldText, d.newText, d.oldVer, d.newVer = oldText, newText, oldVer, newVer
	d.version++
	d.words = nil
	d.job = nil
	if sync {
		d.hunks = d.compare(oldText, newText)
		return
	}
	d.hunks = kept
	j := &diffJob{oldText: oldText, newText: newText, oldVer: oldVer, newVer: newVer}
	d.job = j
	cmp := diffModel{eol: d.eol, ignoreWhitespace: d.ignoreWhitespace}
	old, new := d.old, d.new
	startDiff(func() {
		j.hunks = cmp.compare(j.oldText, j.newText)
		j.done.Store(true)
		old.invalidate()
		new.invalidate()
	})
}

// carry returns the hunks moved from the versions d.oldVer and d.newVer
// of the texts to oldText and newText, of the versions oldVer and
// newVer: the lines an edit touched join a hunk with the hunks they
// meet, paired with the lines across from them. It returns none when a
// buffer's log no longer reaches back to the hunks' version, or when the
// hunks moved do not pair the texts' lines.
func (d *diffModel) carry(oldText, newText rope.Text, oldVer, newVer uint64) []diff.Hunk {
	if len(d.hunks) == 0 {
		return nil
	}
	hs := slices.Clone(d.hunks)
	for _, side := range []struct {
		b         *Buffer
		since, to uint64
		old       bool
	}{{d.new, d.newVer, newVer, false}, {d.old, d.oldVer, oldVer, true}} {
		changes, ver, ok := side.b.changesSince(side.since)
		if !ok || ver != side.to {
			return nil
		}
		if side.old {
			swapSides(hs)
		}
		for _, cs := range changes {
			for _, c := range cs {
				// The lines the change replaced and those it put there, where
				// the changes before it in its version left them.
				end := 1
				if c.keepsEndLine {
					end = 0
				}
				hs = moveHunks(hs, c.newLine, c.newLine+c.oldEndLine-c.oldLine+end, c.newEndLine+end)
			}
		}
		if side.old {
			swapSides(hs)
		}
	}
	// An edit of the last line reaches the line after a final newline,
	// which is compared only without line feeds.
	nOld, nNew := d.comparedLines(oldText), d.comparedLines(newText)
	out := hs[:0]
	for _, h := range hs {
		h.A0, h.A1, h.B0, h.B1 = min(h.A0, nOld), min(h.A1, nOld), min(h.B0, nNew), min(h.B1, nNew)
		if h.A0 != h.A1 || h.B0 != h.B1 {
			out = append(out, h)
		}
	}
	if !pairsLines(out, nOld, nNew) {
		return nil
	}
	return out
}

// swapSides swaps the old and new lines of hunks.
func swapSides(hs []diff.Hunk) {
	for i, h := range hs {
		hs[i] = diff.Hunk{A0: h.B0, A1: h.B1, B0: h.A0, B1: h.A1}
	}
}

// moveHunks returns hunks moved past an edit of the new text that put
// lines lo to end, exclusive, where lines lo to hi were: the hunks after
// it move with it, and the lines it touched make one hunk with those
// they meet, of the old lines across from them.
func moveHunks(hs []diff.Hunk, lo, hi, end int) []diff.Hunk {
	// The hunks the edit meets, i0 to i1.
	i0 := 0
	for i0 < len(hs) && hs[i0].B1 < lo {
		i0++
	}
	i1 := i0
	for i1 < len(hs) && hs[i1].B0 <= hi {
		i1++
	}
	// How far the old lines across an unchanged new line are from it,
	// after hunk i (before the first when -1).
	offset := func(i int) int {
		if i < 0 {
			return 0
		}
		return hs[i].A1 - hs[i].B1
	}
	h := diff.Hunk{A0: lo + offset(i0-1), B0: lo, A1: hi + offset(i1-1), B1: hi}
	if i0 < i1 {
		if f := hs[i0]; f.B0 <= lo {
			h.A0, h.B0 = f.A0, f.B0
		}
		if l := hs[i1-1]; l.B1 >= hi {
			h.A1, h.B1 = l.A1, l.B1
		}
	}
	h.B1 += end - hi
	out := append(slices.Clone(hs[:i0]), h)
	if h.A0 == h.A1 && h.B0 == h.B1 {
		out = out[:i0]
	}
	for _, x := range hs[i1:] {
		x.B0, x.B1 = x.B0+end-hi, x.B1+end-hi
		out = append(out, x)
	}
	return out
}

// comparedLines returns how many lines of r compare reads.
func (d *diffModel) comparedLines(r rope.Text) int {
	if r.Len() == 0 {
		return 0
	}
	return d.count(r)
}

// pairsLines reports whether hunks pair texts of nOld and nNew lines:
// in order, within the texts, with as many unchanged lines across from
// each other between and around them.
func pairsLines(hs []diff.Hunk, nOld, nNew int) bool {
	pa, pb := 0, 0
	for _, h := range hs {
		if h.A0 < pa || h.B0 < pb || h.A1 < h.A0 || h.B1 < h.B0 || h.A0-pa != h.B0-pb {
			return false
		}
		pa, pb = h.A1, h.B1
	}
	return pa <= nOld && pb <= nNew && nOld-pa == nNew-pb
}

// startDiff runs a comparison off the main thread; tests run it when
// they choose.
var startDiff = func(job func()) { go job() }

// compare returns the hunks between the whole texts, from any goroutine:
// it reads only the comparison options of d.
func (d *diffModel) compare(oldText, newText rope.Text) []diff.Hunk {
	return pairLastLines(oldText, newText, d.compareLines(d.lines(oldText, 0, oldText.LineCount()), d.lines(newText, 0, newText.LineCount())))
}

func (d *diffModel) compareLines(a, b []string) []diff.Hunk {
	if d.ignoreWhitespace {
		return diff.LinesBy(a, b, withoutLineWhitespace)
	}
	return diff.Lines(a, b)
}

// lineWhitespace is the ASCII whitespace within a line.
const lineWhitespace = " \t\r\v\f"

// withoutLineWhitespace removes ASCII whitespace within a line. The
// line feed remains part of its key in a read-only comparison.
func withoutLineWhitespace(line string) string {
	line = strings.Trim(line, lineWhitespace)
	i := strings.IndexAny(line, lineWhitespace)
	if i < 0 {
		return line
	}
	var b strings.Builder
	b.Grow(len(line) - 1)
	b.WriteString(line[:i])
	for ; i < len(line); i++ {
		switch line[i] {
		case ' ', '\t', '\r', '\v', '\f':
		default:
			b.WriteByte(line[i])
		}
	}
	return b.String()
}

// ropeLines returns lines from to to of r: none of an empty text, which
// a diff takes as no lines rather than one empty line, as git does.
func ropeLines(r rope.Text, from, to int) []string {
	if from >= to || r.Len() == 0 {
		return nil
	}
	s := r.Slice(r.LineStart(from), r.LineEnd(to-1))
	return strings.Split(s, "\n")
}

// lines returns the lines from to to of r the diff compares: with their
// line feeds when eol, the last without one when r ends without, and none
// after a final newline; ropeLines' otherwise.
func (d *diffModel) lines(r rope.Text, from, to int) []string {
	if !d.eol {
		return ropeLines(r, from, to)
	}
	if from >= to || r.Len() == 0 {
		return nil
	}
	end := r.Len()
	if to < r.LineCount() {
		end = r.LineStart(to)
	}
	ls := strings.SplitAfter(r.Slice(r.LineStart(from), end), "\n")
	if ls[len(ls)-1] == "" {
		ls = ls[:len(ls)-1]
	}
	return ls
}

// count returns how many lines of r the diff compares.
func (d *diffModel) count(r rope.Text) int {
	n := r.LineCount()
	if d.eol && (r.Len() == 0 || r.LineStart(n-1) == r.Len()) {
		return n - 1
	}
	return n
}

// sameLine reports whether lines a and b of r compare as the same.
func (d *diffModel) sameLine(r rope.Text, a, b int) bool { return d.alike(r, a, r, b) }

// alike reports whether line a of ra and line b of rb compare as the same.
func (d *diffModel) alike(ra rope.Text, a int, rb rope.Text, b int) bool {
	if d.eol && (a < ra.LineCount()-1) != (b < rb.LineCount()-1) {
		return false
	}
	x, y := ra.Line(a), rb.Line(b)
	return x == y || d.ignoreWhitespace && withoutLineWhitespace(x) == withoutLineWhitespace(y)
}

// redo compares again the new lines from to to, inclusive, with a few
// unchanged lines around them and the hunks they touch: the range grows
// until no hunk crosses its edges, so that the lines before and after it
// pair up in both texts. It reports false, changing nothing, when the
// whole texts are to be compared instead.
func (d *diffModel) redo(from, to int, touched []bool) bool {
	nNew := d.count(d.newText)
	nOld := d.count(d.oldText)
	newFrom := max(0, from-diffPad)
	newTo := min(nNew, to+1+diffPad)
	for i, h := range d.hunks {
		if touched[i] {
			newFrom = max(0, min(newFrom, h.B0-1))
			newTo = min(nNew, max(newTo, h.B1+1))
		}
	}
	for changed := true; changed; {
		changed = false
		for i, h := range d.hunks {
			if touched[i] {
				continue
			}
			if h.B0 < newFrom && h.B1 > newFrom {
				newFrom, changed = h.B0, true
			}
			if h.B0 < newTo && h.B1 > newTo {
				newTo, changed = h.B1, true
			}
		}
	}
	if newTo-newFrom > diffMaxRegion {
		return false
	}
	// The hunks before and after the range stay; those in it go.
	var before, after []diff.Hunk
	beforeDelta, afterDelta := 0, 0
	for i, h := range d.hunks {
		if touched[i] {
			continue
		}
		switch {
		case h.B1 <= newFrom && (h.B0 < newFrom || h.B0 == h.B1):
			before = append(before, h)
			beforeDelta += (h.A1 - h.A0) - (h.B1 - h.B0)
		case h.B0 >= newTo && (h.B1 > newTo || h.B0 == h.B1):
			after = append(after, h)
			afterDelta += (h.A1 - h.A0) - (h.B1 - h.B0)
		}
	}
	oldFrom := newFrom + beforeDelta
	oldTo := nOld - (nNew - newTo) - afterDelta
	if oldFrom < 0 || oldTo < oldFrom || oldTo > nOld {
		return false
	}
	a := d.lines(d.oldText, oldFrom, oldTo)
	b := d.lines(d.newText, newFrom, newTo)
	mid := d.compareLines(a, b)
	for i := range mid {
		h := &mid[i]
		h.A0, h.A1, h.B0, h.B1 = h.A0+oldFrom, h.A1+oldFrom, h.B0+newFrom, h.B1+newFrom
	}
	// Lines inserted that could show in more than one place, as a blank
	// line among others, show where the edit was: the line Enter opened
	// is the one added.
	for i := range mid {
		h := &mid[i]
		if h.A0 != h.A1 {
			continue
		}
		lo, hi := h.B0, h.B0
		limLo, limHi := newFrom, newTo-(h.B1-h.B0)
		if i > 0 {
			limLo = max(limLo, mid[i-1].B1+1)
		}
		if i+1 < len(mid) {
			limHi = min(limHi, mid[i+1].B0-1-(h.B1-h.B0))
		}
		for lo > limLo && d.sameLine(d.newText, lo-1, lo-1+h.B1-h.B0) {
			lo--
		}
		for hi < limHi && d.sameLine(d.newText, hi, hi+h.B1-h.B0) {
			hi++
		}
		best, bestOver := h.B0, overlap(h.B0, h.B1, from, to+1)
		for p := lo; p <= hi; p++ {
			if o := overlap(p, p+h.B1-h.B0, from, to+1); o > bestOver {
				best, bestOver = p, o
			}
		}
		shift := best - h.B0
		h.A0, h.A1, h.B0, h.B1 = h.A0+shift, h.A1+shift, h.B0+shift, h.B1+shift
	}
	hunks := append(append(append([]diff.Hunk{}, before...), mid...), after...)
	d.hunks = d.dropAlike(pairLastLines(d.oldText, d.newText, mergeHunks(hunks)), newFrom, newTo)
	d.version++
	d.words = nil
	return true
}

// dropAlike drops hunks overlapping [from, to] in the new text between
// which the texts are alike, line by line. A line deleted from a run of
// lines alike shows anywhere in the run, so the edit that puts it back
// may be compared without its hunk, and would leave a line added and
// another deleted.
func (d *diffModel) dropAlike(hs []diff.Hunk, from, to int) []diff.Hunk {
	if len(hs) == 0 {
		return hs
	}
	hi := sort.Search(len(hs), func(i int) bool { return hs[i].B0 > to })
	if hi == 0 {
		return hs
	}
	lo := sort.Search(len(hs), func(i int) bool { return hs[i].B1 >= from })
	if lo == len(hs) {
		return hs
	}
	// Only a span hs[i..k] with i < hi, k >= lo and the same old-new offset
	// before i and after k can have become alike; for each i, only the first
	// k >= i with that offset can succeed, as any later k crosses the same
	// lines.
	nOld, nNew := d.comparedLines(d.oldText), d.comparedLines(d.newText)
	if len(hs) <= 16 {
		out := hs[:0]
		for i := 0; i < len(hs); i++ {
			if i >= hi {
				if len(out) == i {
					return hs
				}
				return append(out, hs[i:]...)
			}
			off := hs[i].A0 - hs[i].B0
			k := -1
			for j := i; j < len(hs); j++ {
				if hs[j].A1-hs[j].B1 == off {
					k = j
					break
				}
			}
			if k >= lo && d.spanAlike(hs[i], hs[k], nOld, nNew) {
				i = k
				continue
			}
			out = append(out, hs[i])
		}
		return out
	}
	seen := make(map[int]int, min(len(hs)-lo, 64))
	var match []int // match[i] = k + 1, or 0 for none
	first := hi
	record := func(k, m int) {
		if match == nil {
			match = make([]int, hi)
		}
		match[k] = m + 1
		first = k
	}
	for k := len(hs) - 1; k >= lo; k-- {
		seen[hs[k].A1-hs[k].B1] = k
		if k < hi {
			if m, ok := seen[hs[k].A0-hs[k].B0]; ok {
				record(k, m)
			}
		}
	}
	for k := lo - 1; k >= 0 && len(seen) > 0; k-- {
		delete(seen, hs[k].A1-hs[k].B1)
		if k < hi {
			if m, ok := seen[hs[k].A0-hs[k].B0]; ok {
				record(k, m)
			}
		}
	}
	if match == nil {
		return hs
	}
	out := hs[:first]
	for i := first; i < len(hs); i++ {
		if i >= hi {
			if len(out) == i {
				return hs
			}
			return append(out, hs[i:]...)
		}
		if k := match[i] - 1; k >= 0 && d.spanAlike(hs[i], hs[k], nOld, nNew) {
			i = k
			continue
		}
		out = append(out, hs[i])
	}
	return out
}

// spanAlike reports whether the old and new texts are alike line by line
// from the start of first to the end of last, which share the same
// old-new offset.
func (d *diffModel) spanAlike(first, last diff.Hunk, nOld, nNew int) bool {
	if last.A1 > nOld || last.B1 > nNew {
		return false
	}
	for a, b := first.A0, first.B0; a < last.A1; a, b = a+1, b+1 {
		if !d.alike(d.oldText, a, d.newText, b) {
			return false
		}
	}
	return true
}

// pairLastLines pairs the empty line after the new text's final newline
// with the old text's empty last line, as git counts no line after a
// final newline. Compared without line feeds, that line may pair with an
// earlier empty line, marking lines added at the end one line low, or
// with none when the old text is empty, marking it added.
func pairLastLines(oldText, newText rope.Text, hunks []diff.Hunk) []diff.Hunk {
	k, n, m := len(hunks)-1, newText.LineCount(), oldText.LineCount()
	if k < 0 || n < 2 || newText.Line(n-1) != "" || oldText.Line(m-1) != "" {
		return hunks
	}
	h := &hunks[k]
	if h.A0 != h.A1 || h.B1 != n {
		return hunks
	}
	h.B1--
	if oldText.Len() > 0 {
		// The old text's empty line paired with the new line before the
		// lines added, which is empty too.
		h.A0, h.A1, h.B0 = h.A0-1, h.A1-1, h.B0-1
		if k > 0 && hunks[k-1].A1 == h.A0 && hunks[k-1].B1 == h.B0 {
			hunks[k-1].A1, hunks[k-1].B1 = h.A1, h.B1
			return hunks[:k]
		}
	}
	return hunks
}

func overlap(a0, a1, b0, b1 int) int { return max(0, min(a1, b1)-max(a0, b0)) }

// mergeHunks joins hunks that touch.
func mergeHunks(hs []diff.Hunk) []diff.Hunk {
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].B0 < hs[j].B0 || hs[i].B0 == hs[j].B0 && hs[i].A0 < hs[j].A0 })
	out := hs[:0]
	for _, h := range hs {
		if h.A0 == h.A1 && h.B0 == h.B1 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].A1 == h.A0 && out[n-1].B1 == h.B0 {
			out[n-1].A1, out[n-1].B1 = h.A1, h.B1
			continue
		}
		out = append(out, h)
	}
	return out
}

// hunkAtNew returns the index of the hunk holding or ending at new line n,
// or -1.
func (d *diffModel) hunkAtNew(n int) int {
	i := sort.Search(len(d.hunks), func(i int) bool { return d.hunks[i].B1 > n || d.hunks[i].B0 >= n })
	if i < len(d.hunks) {
		h := d.hunks[i]
		if h.B0 <= n && n < h.B1 || h.B0 == h.B1 && h.B0 == n {
			return i
		}
	}
	if k := d.pastEnd(); k >= 0 && n == d.newText.LineCount()-1 {
		return k
	}
	return -1
}

// hunkAt returns the index of the hunk holding or ending at line n of
// the old text, or of the new, or -1: hunkAtNew for the new text.
func (d *diffModel) hunkAt(n int, old bool) int {
	if !old {
		return d.hunkAtNew(n)
	}
	i := sort.Search(len(d.hunks), func(i int) bool { return d.hunks[i].A1 > n || d.hunks[i].A0 >= n })
	if i < len(d.hunks) {
		h := d.hunks[i]
		if h.A0 <= n && n < h.A1 || h.A0 == h.A1 && h.A0 == n {
			return i
		}
	}
	// Lines added after the old text's last line go with it.
	if k := len(d.hunks) - 1; k >= 0 && n == d.oldText.LineCount()-1 {
		if h := d.hunks[k]; h.A0 == h.A1 && h.A0 >= d.oldText.LineCount() {
			return k
		}
	}
	return -1
}

// pastEnd returns the hunk deleting lines after the new text's last line,
// as when a text without a final newline loses its last lines, which goes
// with the last line, as no caret nor gutter row is past it; or -1.
func (d *diffModel) pastEnd() int {
	k := len(d.hunks) - 1
	if k < 0 {
		return -1
	}
	if h := d.hunks[k]; h.B0 == h.B1 && h.B0 >= d.newText.LineCount() {
		return k
	}
	return -1
}

// stats returns how many lines the hunks add and delete.
func (d *diffModel) stats() (added, deleted int) {
	for _, h := range d.hunks {
		added += h.B1 - h.B0
		deleted += h.A1 - h.A0
	}
	return added, deleted
}

// wordKey identifies a hunk's word diff by what it compares.
type wordKey struct {
	a0, a1, b0, b1 int
	mode           DiffInline
}

// hunkWords is the inline diff of a hunk: which line of each side pairs
// with which, and the ranges changed in each line.
type hunkWords struct {
	// pairOld[i] is the new line old line A0+i pairs with, or -1;
	// offset is how many rows the shorter side is pushed down to pair
	// its lines with the most similar ones.
	offset   int
	oldWords map[int][]diffRange // by old line
	newWords map[int][]diffRange // by new line
}

// wordsOf returns the inline diff of hunk i.
func (d *diffModel) wordsOf(i int, mode DiffInline) *hunkWords {
	h := d.hunks[i]
	key := wordKey{h.A0, h.A1, h.B0, h.B1, mode}
	if w, ok := d.words[key]; ok {
		return w
	}
	if d.words == nil {
		d.words = map[wordKey]*hunkWords{}
	}
	w := &hunkWords{oldWords: map[int][]diffRange{}, newWords: map[int][]diffRange{}}
	d.words[key] = w
	if h.A0 == h.A1 || h.B0 == h.B1 || mode == DiffInlineNone {
		return w
	}
	a := ropeLines(d.oldText, h.A0, h.A1)
	b := ropeLines(d.newText, h.B0, h.B1)
	w.offset = alignBySimilarity(a, b)
	for i := range a {
		j := i - w.offset
		if len(a) < len(b) {
			j = i + w.offset
		}
		if j < 0 || j >= len(b) {
			continue
		}
		if len(a[i]) > 1000 || len(b[j]) > 1000 {
			continue
		}
		ra, rb := inlineDiff(a[i], b[j], mode, d.ignoreWhitespace)
		if len(ra) > 0 {
			w.oldWords[h.A0+i] = ra
		}
		if len(rb) > 0 {
			w.newWords[h.B0+j] = rb
		}
	}
	return w
}

// alignBySimilarity returns how far to push the lines of the shorter side
// of a hunk down so that they pair with the most similar lines of the
// longer, as Pierre's diffs realign change blocks: by the common prefix
// and suffix of the lines without their whitespace, over their longer
// length, taking an offset only when it pairs better by half a line.
func alignBySimilarity(a, b []string) int {
	short, long := a, b
	if len(a) > len(b) {
		short, long = b, a
	}
	if len(short) == len(long) || len(short) == 0 || len(short)*(len(long)-len(short)+1) > 4096 {
		return 0
	}
	var score func(int) float64
	if len(short) == 1 {
		// Each longer-side line is visited only once in this case.
		x := withoutAlignmentSpace(short[0])
		score = func(off int) float64 {
			return similarity(x, withoutAlignmentSpace(long[off]))
		}
	} else {
		// Cache the normalized lines across offsets. Keep the input lines
		// unchanged: the inline highlights still use their original bytes.
		var scratch [16]string
		lines := scratch[:]
		if n := len(short) + len(long); n > len(lines) {
			lines = make([]string, n)
		}
		xs, ys := lines[:len(short)], lines[len(short):len(short)+len(long)]
		for i, x := range short {
			xs[i] = withoutAlignmentSpace(x)
		}
		for i, y := range long {
			ys[i] = withoutAlignmentSpace(y)
		}
		score = func(off int) float64 {
			s := 0.0
			for i, x := range xs {
				s += similarity(x, ys[i+off])
			}
			return s
		}
	}
	best, bestScore := 0, score(0)
	for off := 1; off <= len(long)-len(short); off++ {
		if s := score(off); s > bestScore+0.5*float64(len(short)) {
			best, bestScore = off, s
		}
	}
	return best
}

func withoutAlignmentSpace(s string) string {
	return strings.Join(strings.Fields(s), "")
}

// similarity compares two lines whose whitespace has already been removed.
func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	n := max(len(a), len(b))
	if n == 0 {
		return 1
	}
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	return float64(p+s) / float64(n)
}

// inlineDiff returns the ranges of a and b that changed, as mode says,
// without the whitespace at their ends when ignoring it.
func inlineDiff(a, b string, mode DiffInline, ignoreWhitespace bool) (ra, rb []diffRange) {
	var xa, xb []diff.Range
	switch mode {
	case DiffInlineChar:
		xa, xb, _ = diff.Chars(a, b)
	default:
		xa, xb, _ = diff.Words(a, b)
	}
	conv := func(rs []diff.Range, s string) []diffRange {
		var out []diffRange
		for _, r := range rs {
			if ignoreWhitespace {
				t := strings.TrimLeft(s[r.Start:r.End], lineWhitespace)
				r.Start = r.End - len(t)
				r.End = r.Start + len(strings.TrimRight(t, lineWhitespace))
				if r.Start == r.End {
					continue
				}
			}
			out = append(out, diffRange{r.Start, r.End})
		}
		if mode == DiffInlineWordAlt {
			out = joinWordAlt(out, s)
		}
		if mode == DiffInlineWordLine && len(out) > 0 {
			out = []diffRange{{out[0].start, out[len(out)-1].end}}
		}
		return out
	}
	return conv(xa, a), conv(xb, b)
}

// joinWordAlt joins ranges one character apart, as Pierre's word-alt
// does: "a b c" changed reads as one highlight rather than three.
func joinWordAlt(rs []diffRange, s string) []diffRange {
	if len(rs) < 2 {
		return rs
	}
	out := rs[:1]
	for _, r := range rs[1:] {
		last := &out[len(out)-1]
		gap := s[last.end:r.start]
		if len([]rune(gap)) <= 1 {
			last.end = r.end
			continue
		}
		out = append(out, r)
	}
	return out
}

// revert puts the old lines of hunk i back in the new buffer.
func (d *diffModel) revert(i int) {
	if i >= 0 && i < len(d.hunks) {
		d.new.Edit(d.hunkEdit(d.hunks[i], d.oldText, d.newText))
	}
}

// hunkEdit returns the edit of the new text that puts the old lines of
// h back.
func (d *diffModel) hunkEdit(h diff.Hunk, old, nw rope.Text) Edit {
	if d.eol {
		// The lines with their line feeds, which make the texts whole.
		at := func(r rope.Text, line int) int {
			if line >= r.LineCount() {
				return r.Len()
			}
			return r.LineStart(line)
		}
		return Edit{Start: at(nw, h.B0), End: at(nw, h.B1), Text: old.Slice(at(old, h.A0), at(old, h.A1))}
	}
	text := ""
	if h.A1 > h.A0 {
		text = old.Slice(old.LineStart(h.A0), old.LineEnd(h.A1-1))
	}
	n := nw.LineCount()
	switch {
	case h.B1 > h.B0 && h.A1 > h.A0:
		return Edit{Start: nw.LineStart(h.B0), End: nw.LineEnd(h.B1 - 1), Text: text}
	case h.B1 > h.B0:
		// Lines added go with a newline: theirs, or the one before them
		// at the end.
		switch {
		case h.B1 < n:
			return Edit{Start: nw.LineStart(h.B0), End: nw.LineStart(h.B1)}
		case h.B0 > 0:
			return Edit{Start: nw.LineEnd(h.B0 - 1), End: nw.Len()}
		}
		return Edit{Start: 0, End: nw.Len()}
	case nw.Len() == 0:
		// The target is empty, so the whole source goes in as it is: a
		// source ending with a newline has an empty last line that
		// pairLastLines omits from the hunk.
		return Edit{Start: 0, End: 0, Text: old.String()}
	case h.B0 < n:
		at := nw.LineStart(h.B0)
		return Edit{Start: at, End: at, Text: text + "\n"}
	}
	return Edit{Start: nw.Len(), End: nw.Len(), Text: "\n" + text}
}

// accept makes the new lines of hunk i the old ones, so the hunk goes.
func (d *diffModel) accept(i int) {
	if i < 0 || i >= len(d.hunks) {
		return
	}
	// The same edit, the other way: the old buffer takes the new lines.
	h := d.hunks[i]
	d.old.Edit(d.hunkEdit(diff.Hunk{A0: h.B0, A1: h.B1, B0: h.A0, B1: h.A1}, d.newText, d.oldText))
}

// hunksTouching returns the hunks whose new lines meet from to to.
func (d *diffModel) hunksTouching(from, to int) []int {
	return d.appendHunksTouching(nil, from, to)
}

// appendHunksTouching adds the hunks met by the next ordered selection
// span, skipping any already collected. Seek only if the next hunk ends
// before the span; nearby hunks need no binary search.
func (d *diffModel) appendHunksTouching(out []int, from, to int) []int {
	start := 0
	if n := len(out); n > 0 {
		start = out[n-1] + 1
	}
	hunks := d.hunks
	if start < len(hunks) && hunks[start].B1 <= from && hunks[start].B0 < from {
		start++
		if start < len(hunks) && hunks[start].B1 <= from && hunks[start].B0 < from {
			start += sort.Search(len(hunks)-start, func(i int) bool {
				h := hunks[start+i]
				return h.B1 > from || h.B0 >= from
			})
		}
	}
	for i := start; i < len(hunks) && hunks[i].B0 <= to; i++ {
		out = append(out, i)
	}
	// A deletion past EOF belongs to the final visible line.
	if k := d.pastEnd(); k >= 0 && to >= d.newText.LineCount()-1 && (len(out) == 0 || out[len(out)-1] != k) {
		out = append(out, k)
	}
	return out
}

// newLineOf returns the new line an unchanged old line is, and false for
// a line a hunk changes.
func (d *diffModel) newLineOf(old int) (int, bool) {
	i := d.oldHunkAfter(old)
	if i < len(d.hunks) && d.hunks[i].A0 <= old {
		return 0, false
	}
	if i == 0 {
		return old, true
	}
	prev := d.hunks[i-1]
	return old + prev.B1 - prev.A1, true
}

// oldHunkAfter finds the first hunk whose old range ends after line.
func (d *diffModel) oldHunkAfter(line int) int {
	return sort.Search(len(d.hunks), func(i int) bool { return d.hunks[i].A1 > line })
}

// oldLineOf returns the line of the old text an unchanged line of the new
// one is, and whether it is unchanged.
func (d *diffModel) oldLineOf(line int) (int, bool) {
	i := sort.Search(len(d.hunks), func(i int) bool { return d.hunks[i].B1 > line })
	if i < len(d.hunks) && d.hunks[i].B0 <= line {
		return 0, false
	}
	if i > 0 {
		line += d.hunks[i-1].A1 - d.hunks[i-1].B1
	}
	return line, true
}
