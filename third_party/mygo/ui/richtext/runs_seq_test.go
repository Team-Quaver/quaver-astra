package richtext

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func flatRuns(runs *seq[attrRun]) []attrRun {
	var out []attrRun
	seqEach(runs, 0, func(_ int, run *attrRun) bool {
		out = append(out, *run)
		return true
	})
	return out
}

func refSplitRuns(flat []attrRun, off int) (left, right []attrRun) {
	pos := 0
	for _, run := range flat {
		switch {
		case pos+run.n <= off:
			left = append(left, run)
		case pos >= off:
			right = append(right, run)
		default:
			left = append(left, attrRun{off - pos, run.a})
			right = append(right, attrRun{pos + run.n - off, run.a})
		}
		pos += run.n
	}
	return left, right
}

func refSliceRuns(flat []attrRun, from, to int) []attrRun {
	from = max(from, 0)
	if from >= to {
		return nil
	}
	_, rest := refSplitRuns(flat, from)
	mid, _ := refSplitRuns(rest, to-from)
	return mid
}

func checkSeqTree(t *testing.T, node *seq[attrRun]) (count, weight, height int) {
	t.Helper()
	if node == nil {
		return 0, 0, 0
	}
	if node.left == nil {
		if node.right != nil {
			t.Fatal("leaf node has non-nil right child")
		}
		if len(node.items) == 0 || len(node.items) > seqChunk {
			t.Fatalf("leaf has %d items, want 1..%d", len(node.items), seqChunk)
		}
		if node.height != 1 {
			t.Fatalf("leaf height %d, want 1", node.height)
		}
		sum := 0
		for _, run := range node.items {
			sum += run.n
		}
		if node.n != len(node.items) || node.w != sum {
			t.Fatalf("leaf metadata n=%d w=%d, want n=%d w=%d", node.n, node.w, len(node.items), sum)
		}
		return node.n, node.w, 1
	}
	if node.right == nil {
		t.Fatal("branch node has nil right child")
	}
	ln, lw, lh := checkSeqTree(t, node.left)
	rn, rw, rh := checkSeqTree(t, node.right)
	if lh-rh > 1 || rh-lh > 1 {
		t.Fatalf("unbalanced AVL node: left height %d, right height %d", lh, rh)
	}
	wantH := 1 + max(lh, rh)
	if node.n != ln+rn || node.w != lw+rw || node.height != wantH {
		t.Fatalf("branch metadata n=%d w=%d h=%d, want n=%d w=%d h=%d",
			node.n, node.w, node.height, ln+rn, lw+rw, wantH)
	}
	return node.n, node.w, wantH
}

func checkCanonicalRuns(t *testing.T, runs *seq[attrRun], wantWeight int) {
	t.Helper()
	_, totalWeight, height := checkSeqTree(t, runs)
	if totalWeight != wantWeight {
		t.Fatalf("runs weight %d, want %d", totalWeight, wantWeight)
	}
	if seqLen(runs) > 0 {
		// AVL height bound: <= 2*ceil(log2(n+1)) + 1.
		maxHeight := 2*bits.Len(uint(seqLen(runs)+1)) + 1
		if height > maxHeight {
			t.Fatalf("runs tree height %d exceeds O(log R) bound %d for %d runs", height, maxHeight, seqLen(runs))
		}
	}
	sum := 0
	var prev attrRun
	seqEach(runs, 0, func(idx int, run *attrRun) bool {
		if run.n <= 0 {
			t.Fatalf("run %d is empty", idx)
		}
		if idx > 0 && prev.a == run.a && run.a.Attachment == nil {
			t.Fatalf("adjacent runs %d and %d with equal attributes were not merged", idx-1, idx)
		}
		sum += run.n
		prev = *run
		return true
	})
	if sum != wantWeight {
		t.Fatalf("sum of run lengths %d, want %d", sum, wantWeight)
	}
}

// TestRunsSplitAt splits a multi-leaf run sequence at every rune offset
// (and out-of-range offsets) and checks both halves against a flat model.
func TestRunsSplitAt(t *testing.T) {
	var flat []attrRun
	total := 0
	for idx := range 100 {
		length := idx%4 + 1
		flat = append(flat, attrRun{length, testAttrs[1+idx%3]})
		total += length
	}
	runs := seqBuild(flat)
	if seqLen(runs) <= seqChunk {
		t.Fatalf("expected multi-leaf sequence, got %d runs", seqLen(runs))
	}
	for off := -2; off <= total+2; off++ {
		left, right := splitRunsAt(runs, off)
		wantLeft, wantRight := refSplitRuns(flat, max(0, min(off, total)))
		if got := flatRuns(left); !slices.Equal(got, wantLeft) {
			t.Fatalf("splitRunsAt(%d) left = %v, want %v", off, got, wantLeft)
		}
		if got := flatRuns(right); !slices.Equal(got, wantRight) {
			t.Fatalf("splitRunsAt(%d) right = %v, want %v", off, got, wantRight)
		}
		checkSeqTree(t, left)
		checkSeqTree(t, right)
	}
	if got := flatRuns(runs); !slices.Equal(got, flat) {
		t.Fatalf("splitRunsAt mutated original sequence: %v", got)
	}
}

// TestRunsJoin verifies boundary coalescing, attachment separation, and
// immutability when joining multi-leaf run sequences.
func TestRunsJoin(t *testing.T) {
	attrFor := func(idx int) Attributes { return Attributes{Weight: 100 * (1 + idx%9)} }
	leftFlat := make([]attrRun, 40)
	rightFlat := make([]attrRun, 40)
	for idx := range 40 {
		leftFlat[idx] = attrRun{idx%3 + 1, attrFor(idx)}
		rightFlat[idx] = attrRun{idx%3 + 1, attrFor(idx)}
	}
	rightFlat[0].a = leftFlat[39].a

	left, right := seqBuild(leftFlat), seqBuild(rightFlat)
	joined := joinRuns(left, right)
	want := append(append(append([]attrRun{}, leftFlat[:39]...), attrRun{leftFlat[39].n + rightFlat[0].n, leftFlat[39].a}), rightFlat[1:]...)
	if got := flatRuns(joined); !slices.Equal(got, want) {
		t.Fatalf("joinRuns coalesced = %v, want %v", got, want)
	}
	checkCanonicalRuns(t, joined, seqWeight(left)+seqWeight(right))
	if !slices.Equal(flatRuns(left), leftFlat) || !slices.Equal(flatRuns(right), rightFlat) {
		t.Fatal("joinRuns mutated input sequence")
	}

	photo := &Attachment{Name: "photo", Width: 12, Height: 12}
	leftFlat[39].a = Attributes{Weight: 700, Attachment: photo}
	rightFlat[0].a = leftFlat[39].a
	left, right = seqBuild(leftFlat), seqBuild(rightFlat)
	joined = joinRuns(left, right)
	if got, wantLen := seqLen(joined), 80; got != wantLen {
		t.Fatalf("joinRuns with attachment len = %d, want %d", got, wantLen)
	}
	checkCanonicalRuns(t, joined, seqWeight(left)+seqWeight(right))

	if joinRuns(nil, left) != left || joinRuns(right, nil) != right {
		t.Fatal("joinRuns with nil did not return the other sequence")
	}
}

// TestRunsSlice checks sliceRuns across a grid of offsets against a flat model.
func TestRunsSlice(t *testing.T) {
	var flat []attrRun
	total := 0
	for idx := range 100 {
		length := idx%4 + 1
		flat = append(flat, attrRun{length, testAttrs[1+idx%3]})
		total += length
	}
	runs := seqBuild(flat)
	for from := -1; from <= total+1; from += 3 {
		for to := from - 1; to <= total+1; to += 7 {
			got := sliceRuns(runs, from, to)
			want := refSliceRuns(flat, from, min(to, total))
			if !slices.Equal(flatRuns(got), want) {
				t.Fatalf("sliceRuns(%d, %d) = %v, want %v", from, to, flatRuns(got), want)
			}
			checkSeqTree(t, got)
		}
	}
	if !slices.Equal(flatRuns(runs), flat) {
		t.Fatal("sliceRuns mutated original sequence")
	}
}

// TestRunsAttributesAt checks boundary lookups, clamping, empty text, and
// zero allocations on a large styled paragraph.
func TestRunsAttributesAt(t *testing.T) {
	var empty Text
	if got := empty.AttributesAt(0); got != (Attributes{}) {
		t.Fatalf("empty AttributesAt(0) = %+v, want zero", got)
	}
	if got := empty.AttributesAt(-1); got != (Attributes{}) {
		t.Fatalf("empty AttributesAt(-1) = %+v, want zero", got)
	}

	first := Attributes{Weight: 700}
	second := Attributes{Italic: true}
	third := Attributes{Link: "https://example.com"}
	doc := TextOf(Paragraph{Runs: []Run{
		{Text: "aaa", Attributes: first},
		{Text: "bbbbb", Attributes: second},
		{Text: "cc", Attributes: third},
	}})
	para := seqAt(doc.seq(), 0)
	checkCanonicalRuns(t, para.runs, para.n+1)
	for _, check := range []struct {
		pos  int
		want Attributes
	}{
		{-5, first},
		{0, first},
		{2, first},
		{3, second},
		{7, second},
		{8, third},
		{9, third},
		{10, third.extending()},
		{20, third.extending()},
	} {
		if got := doc.AttributesAt(check.pos); got != check.want {
			t.Errorf("AttributesAt(%d) = %+v, want %+v", check.pos, got, check.want)
		}
	}

	large := styledParagraph(50_000)
	mid := large.Len() / 2
	wantMid := large.AttributesAt(mid)
	allocs := testing.AllocsPerRun(100, func() {
		if got := large.AttributesAt(mid); got != wantMid {
			t.Fatalf("AttributesAt(%d) = %+v, want %+v", mid, got, wantMid)
		}
	})
	if allocs != 0 {
		t.Fatalf("AttributesAt allocated %v times per call, want 0", allocs)
	}
}

// TestRunsSeek verifies Text.Runs seeking into the middle of a large
// paragraph, spanning multiple paragraphs, and stopping early.
func TestRunsSeek(t *testing.T) {
	runs := make([]Run, 2000)
	for idx := range runs {
		runs[idx] = Run{Text: "ab", Attributes: testAttrs[1+idx%2]}
	}
	doc := TextOf(
		Paragraph{Runs: runs},
		Paragraph{Runs: []Run{{Text: "tail", Attributes: testAttrs[3]}}},
	)
	var got []Run
	var starts []int
	for start, run := range doc.Runs(2000, 2030) {
		got = append(got, run)
		starts = append(starts, start)
	}
	if len(got) != 15 {
		t.Fatalf("got %d runs, want 15", len(got))
	}
	for idx, run := range got {
		wantAttr := testAttrs[1+(1000+idx)%2]
		if run.Attributes != wantAttr || run.Text != "ab" || starts[idx] != 2000+2*idx {
			t.Fatalf("run %d at %d: %+v, want ab with %+v at %d", idx, starts[idx], run, wantAttr, 2000+2*idx)
		}
	}

	var split []Run
	for _, run := range doc.Runs(2001, 2003) {
		split = append(split, run)
	}
	if len(split) != 2 || split[0].Text != "b" || split[1].Text != "a" {
		t.Fatalf("mid-run slice gave %+v", split)
	}

	// Cross paragraph boundary and break early.
	yielded := 0
	for range doc.Runs(3998, doc.Len()) {
		yielded++
		if yielded == 2 {
			break
		}
	}
	if yielded != 2 {
		t.Fatalf("early break yielded %d runs, want 2", yielded)
	}
}

// TestRunsFormat checks boundary coalescing, no-op pointer preservation,
// attachment preservation, and end-of-text formatting.
func TestRunsFormat(t *testing.T) {
	heavy := Attributes{Weight: 900}
	doc := TextOf(Paragraph{Runs: []Run{
		{Text: "aaa", Attributes: testAttrs[1]},
		{Text: "bbbbb", Attributes: testAttrs[2]},
		{Text: "cc", Attributes: testAttrs[3]},
	}})
	origRuns := seqAt(doc.seq(), 0).runs
	origFlat := flatRuns(origRuns)

	if same := doc.Format(2, 8, func(*Attributes) {}); !same.Same(doc) {
		t.Fatal("no-op Format did not preserve Text identity")
	}

	formatted := doc.Format(2, 8, func(attr *Attributes) { *attr = heavy })
	checkInvariants(t, formatted)
	if !slices.Equal(flatRuns(origRuns), origFlat) {
		t.Fatal("Format mutated original paragraph runs")
	}
	para := seqAt(formatted.seq(), 0)
	checkCanonicalRuns(t, para.runs, para.n+1)

	// Formatting the middle to match the left run must coalesce with it.
	merged := doc.Format(3, 8, func(attr *Attributes) { *attr = testAttrs[1] })
	checkCanonicalRuns(t, seqAt(merged.seq(), 0).runs, seqAt(merged.seq(), 0).n+1)
	if got, want := seqLen(seqAt(merged.seq(), 0).runs), 3; got != want {
		t.Fatalf("coalesced run count = %d, want %d", got, want)
	}

	// Formatting across attachments preserves each attachment, refuses to add or
	// clear Attachment, and keeps adjacent attachment runs uncoalesced.
	photo := &Attachment{Name: "photo", Width: 12, Height: 12}
	extra := &Attachment{Name: "extra", Width: 8, Height: 8}
	attDoc := TextOf(Paragraph{Runs: []Run{
		{Text: "a", Attributes: testAttrs[1]},
		{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: photo}},
		{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: photo}},
		{Text: "b", Attributes: testAttrs[2]},
	}})
	attFmt := attDoc.Format(0, attDoc.Len(), func(attr *Attributes) {
		attr.Weight = heavy.Weight
		attr.Attachment = extra
	})
	attPara := seqAt(attFmt.seq(), 0)
	checkCanonicalRuns(t, attPara.runs, attPara.n+1)
	if got := attFmt.AttributesAt(0).Attachment; got != nil {
		t.Fatalf("Format added Attachment to text run: %+v", got)
	}
	if got1, got2 := attFmt.AttributesAt(1), attFmt.AttributesAt(2); got1.Attachment != photo || got2.Attachment != photo || got1.Weight != heavy.Weight || got2.Weight != heavy.Weight {
		t.Fatalf("Format did not preserve attachment attributes: %+v, %+v", got1, got2)
	}
	if got, want := seqLen(attPara.runs), 4; got != want {
		t.Fatalf("attachment runs coalesced across Format: len = %d, want %d", got, want)
	}

	endFmt := doc.Format(8, doc.Len(), func(attr *Attributes) { *attr = heavy })
	if got := endFmt.AttributesAt(doc.Len()); got != heavy {
		t.Fatalf("end attributes after formatting to end = %+v, want %+v", got, heavy)
	}
}

// TestRunsEqual verifies Equal across shared trees, differently balanced
// equal trees, and single-run differences.
func TestRunsEqual(t *testing.T) {
	base := styledParagraph(200)
	if !base.Equal(base) {
		t.Fatal("text is not equal to itself")
	}
	if !base.Equal(styledParagraph(200)) {
		t.Fatal("independently built equal texts compared unequal")
	}
	// Edit and revert creates a different tree shape with identical runs.
	edited := base.ReplaceString(100, 100, "z", Attributes{Underline: true})
	if base.Equal(edited) {
		t.Fatal("edited text compared equal to original")
	}
	reverted := edited.Delete(100, 101)
	if !base.Equal(reverted) {
		t.Fatal("reverted text compared unequal to original")
	}
	// Single attribute change in the middle.
	recolored := base.Format(100, 101, func(attr *Attributes) { attr.Underline = true })
	if base.Equal(recolored) {
		t.Fatal("recolored text compared equal to original")
	}
}

// TestRunsPersistence verifies that edits and slices never mutate any
// earlier snapshot in an undo history chain.
func TestRunsPersistence(t *testing.T) {
	type snapshot struct {
		text     Text
		plain    string
		markdown string
		html     string
		attrs    []Attributes
	}
	capture := func(doc Text) snapshot {
		attrs := make([]Attributes, doc.Len()+1)
		for idx := range attrs {
			attrs[idx] = doc.AttributesAt(idx)
		}
		return snapshot{
			text:     doc,
			plain:    doc.String(),
			markdown: doc.Markdown(),
			html:     doc.HTML(),
			attrs:    attrs,
		}
	}

	cur := styledParagraph(120)
	history := []snapshot{capture(cur)}

	cur = cur.ReplaceString(60, 65, "hello\nworld", Attributes{Weight: 700})
	history = append(history, capture(cur))

	cur = cur.Format(10, 90, func(attr *Attributes) { attr.Italic = !attr.Italic })
	history = append(history, capture(cur))

	cur = cur.FormatParagraphs(0, cur.Len(), func(style *ParagraphStyle) { style.Quote = true })
	history = append(history, capture(cur))

	part := cur.Slice(20, 80)
	cur = cur.Replace(5, 15, part)
	history = append(history, capture(cur))

	cur = cur.Delete(30, 70)
	history = append(history, capture(cur))

	for idx, snap := range history {
		checkInvariants(t, snap.text)
		if snap.text.String() != snap.plain {
			t.Fatalf("snapshot %d plain text changed", idx)
		}
		if snap.text.Markdown() != snap.markdown {
			t.Fatalf("snapshot %d markdown changed", idx)
		}
		if snap.text.HTML() != snap.html {
			t.Fatalf("snapshot %d html changed", idx)
		}
		for pos, want := range snap.attrs {
			if got := snap.text.AttributesAt(pos); got != want {
				t.Fatalf("snapshot %d AttributesAt(%d) = %+v, want %+v", idx, pos, got, want)
			}
		}
	}
}

// flatParaRef is a flat []attrRun reference model for one paragraph.
type flatParaRef struct {
	style ParagraphStyle
	text  []rune
	runs  []attrRun
}

// flatTextRef is a simple flat-slice reference model for Text.
type flatTextRef struct {
	paras []flatParaRef
}

func refCutRuns(dst, src []attrRun, from, to int) []attrRun {
	pos := 0
	for _, run := range src {
		lo, hi := max(pos, from), min(pos+run.n, to)
		if lo < hi {
			dst = appendRun(dst, attrRun{hi - lo, run.a})
		}
		pos += run.n
		if pos >= to {
			break
		}
	}
	return dst
}

func refNewText(doc Text) flatTextRef {
	var out flatTextRef
	lines := strings.Split(doc.String(), "\n")
	seqEach(doc.seq(), 0, func(idx int, para *richPara) bool {
		out.paras = append(out.paras, flatParaRef{
			style: para.style,
			text:  []rune(lines[idx]),
			runs:  flatRuns(para.runs),
		})
		return true
	})
	return out
}

func (ref flatTextRef) clone() flatTextRef {
	out := flatTextRef{paras: make([]flatParaRef, len(ref.paras))}
	for idx, para := range ref.paras {
		out.paras[idx] = flatParaRef{
			style: para.style,
			text:  slices.Clone(para.text),
			runs:  slices.Clone(para.runs),
		}
	}
	return out
}

func (ref flatTextRef) lenRunes() int {
	total := len(ref.paras) - 1
	for _, para := range ref.paras {
		total += len(para.text)
	}
	return total
}

func (ref flatTextRef) paraAt(off int) (paraIdx, paraStart int) {
	off = max(0, min(off, ref.lenRunes()))
	pos := 0
	for idx, para := range ref.paras {
		if off <= pos+len(para.text) || idx == len(ref.paras)-1 {
			return idx, pos
		}
		pos += len(para.text) + 1
	}
	return len(ref.paras) - 1, pos
}

func (ref flatTextRef) slice(start, end int) flatTextRef {
	total := ref.lenRunes()
	start, end = max(0, min(start, total)), max(0, min(end, total))
	if start >= end {
		return flatTextRef{paras: []flatParaRef{{runs: []attrRun{{n: 1}}}}}
	}
	pa, sa := ref.paraAt(start)
	pz, sz := ref.paraAt(end)
	out := make([]flatParaRef, 0, pz-pa+1)
	for idx := pa; idx <= pz; idx++ {
		para := ref.paras[idx]
		from, to := 0, len(para.text)+1
		if idx == pa {
			from = start - sa
		}
		isLast := idx == pz
		if isLast {
			to = end - sz
		}
		runs := refCutRuns(nil, para.runs, from, to)
		textEnd := min(to, len(para.text))
		if isLast {
			runs = appendRun(runs, attrRun{1, para.runs[len(para.runs)-1].a})
		}
		out = append(out, flatParaRef{
			style: para.style,
			text:  slices.Clone(para.text[from:textEnd]),
			runs:  runs,
		})
	}
	return flatTextRef{paras: out}
}

func (ref flatTextRef) replace(start, end int, with flatTextRef) flatTextRef {
	total := ref.lenRunes()
	start, end = max(0, min(start, end, total)), max(0, min(max(start, end), total))
	pa, sa := ref.paraAt(start)
	pz, sz := ref.paraAt(end)
	first, last := ref.paras[pa], ref.paras[pz]
	headN := start - sa
	tailOff := end - sz
	head := refCutRuns(nil, first.runs, 0, headN)
	tail := refCutRuns(nil, last.runs, tailOff, len(last.text)+1)
	headText := first.text[:headN]
	tailText := last.text[tailOff:]

	var mid []flatParaRef
	if len(with.paras) == 1 {
		frag := with.paras[0]
		runs := refCutRuns(head, frag.runs, 0, len(frag.text))
		runs = refCutRuns(runs, tail, 0, len(tailText)+1)
		style := last.style
		switch {
		case headN > 0:
			style = first.style
		case len(frag.text) > 0:
			style = frag.style
		}
		style.ID = last.style.ID
		if headN > 0 || len(frag.text) > 0 {
			style.ID = first.style.ID
		}
		text := append(append(slices.Clone(headText), frag.text...), tailText...)
		mid = append(mid, flatParaRef{style: style, text: text, runs: runs})
	} else {
		moved := pa == pz && headN == 0
		frag := with.paras[0]
		style := frag.style
		if headN > 0 {
			style = first.style
		}
		style.ID = first.style.ID
		if moved {
			style.ID = ""
		}
		firstRuns := refCutRuns(head, frag.runs, 0, len(frag.text)+1)
		mid = append(mid, flatParaRef{style: style, text: append(slices.Clone(headText), frag.text...), runs: firstRuns})
		for _, inner := range with.paras[1 : len(with.paras)-1] {
			copied := flatParaRef{style: inner.style, text: slices.Clone(inner.text), runs: slices.Clone(inner.runs)}
			copied.style.ID = ""
			mid = append(mid, copied)
		}
		frag = with.paras[len(with.paras)-1]
		style = last.style
		if len(frag.text) > 0 {
			style = frag.style
		}
		style.ID = ""
		switch {
		case pz != pa:
			style.ID = last.style.ID
		case moved:
			style.ID = first.style.ID
		}
		lastRuns := refCutRuns(nil, frag.runs, 0, len(frag.text))
		lastRuns = refCutRuns(lastRuns, tail, 0, len(tailText)+1)
		mid = append(mid, flatParaRef{style: style, text: append(slices.Clone(frag.text), tailText...), runs: lastRuns})
	}

	out := make([]flatParaRef, 0, pa+len(mid)+len(ref.paras)-(pz+1))
	for _, para := range ref.paras[:pa] {
		out = append(out, flatParaRef{style: para.style, text: slices.Clone(para.text), runs: slices.Clone(para.runs)})
	}
	out = append(out, mid...)
	for _, para := range ref.paras[pz+1:] {
		out = append(out, flatParaRef{style: para.style, text: slices.Clone(para.text), runs: slices.Clone(para.runs)})
	}
	return flatTextRef{paras: out}
}

func (ref flatTextRef) replaceString(start, end int, str string, attr Attributes) flatTextRef {
	pa, _ := ref.paraAt(start)
	style := ref.paras[pa].style
	var frag []flatParaRef
	for rest := str; ; {
		line, after, more := strings.Cut(rest, "\n")
		runs := appendRuns(nil, line, attr)
		frag = append(frag, flatParaRef{
			style: style,
			text:  []rune(line),
			runs:  appendRun(runs, attrRun{1, attr.extending()}),
		})
		if !more {
			break
		}
		style.ID = ""
		rest = after
	}
	return ref.replace(start, end, flatTextRef{paras: frag})
}

func (ref flatTextRef) format(start, end int, fn func(*Attributes)) flatTextRef {
	total := ref.lenRunes()
	start, end = max(0, min(start, total)), max(0, min(end, total))
	if start >= end {
		return ref
	}
	pa, sa := ref.paraAt(start)
	pz, sz := ref.paraAt(end)
	if end == sz && pz > pa && end < total {
		pz--
	}
	out := ref.clone()
	pos := sa
	for idx := pa; idx <= pz; idx++ {
		para := &out.paras[idx]
		from, to := max(start-pos, 0), min(end-pos, len(para.text)+1)
		if end == total && idx == pz {
			to = len(para.text) + 1
		}
		runs := refCutRuns(nil, para.runs, 0, from)
		mid := refCutRuns(nil, para.runs, from, to)
		for _, run := range mid {
			next := run.a
			fn(&next)
			next.Attachment = run.a.Attachment
			runs = appendRun(runs, attrRun{run.n, next})
		}
		runs = refCutRuns(runs, para.runs, to, len(para.text)+1)
		para.runs = runs
		pos += len(para.text) + 1
	}
	return out
}

func assertMatchesFlatRef(t *testing.T, doc Text, ref flatTextRef) {
	t.Helper()
	checkInvariants(t, doc)
	if doc.ParagraphCount() != len(ref.paras) {
		t.Fatalf("ParagraphCount = %d, want %d", doc.ParagraphCount(), len(ref.paras))
	}
	var plain strings.Builder
	for idx, para := range ref.paras {
		if idx > 0 {
			plain.WriteByte('\n')
		}
		plain.WriteString(string(para.text))
	}
	if doc.String() != plain.String() {
		t.Fatalf("String() = %q, want %q", doc.String(), plain.String())
	}
	seqEach(doc.seq(), 0, func(idx int, para *richPara) bool {
		want := ref.paras[idx]
		checkCanonicalRuns(t, para.runs, len(want.text)+1)
		if para.style != want.style {
			t.Fatalf("para %d style = %+v, want %+v", idx, para.style, want.style)
		}
		if got := flatRuns(para.runs); !slices.Equal(got, want.runs) {
			t.Fatalf("para %d runs = %v, want %v", idx, got, want.runs)
		}
		return true
	})
}

func runDifferentialOps(t *testing.T, doc Text, ops []byte) {
	t.Helper()
	ref := refNewText(doc)
	type saved struct {
		doc Text
		ref flatTextRef
	}
	var snapshots []saved
	attach := &Attachment{Name: "chip", Width: 10, Height: 10}
	palette := []Attributes{
		{},
		{Weight: 700},
		{Italic: true},
		{Underline: true},
		{Link: "https://example.com"},
		{Code: true},
		{Weight: 700, Attachment: attach},
	}
	snippets := []string{"x", "ab", "é😀", "p\nq", "\n", string(ObjectReplacement), "a" + string(ObjectReplacement) + "b"}

	cursor := 0
	nextByte := func() int {
		val := int(ops[cursor])
		cursor++
		return val
	}

	for cursor+4 <= len(ops) {
		kind := nextByte() % 6
		length := doc.Len()
		span := length + 1
		first := nextByte() % span
		second := nextByte() % span
		if first > second {
			first, second = second, first
		}
		arg := nextByte()

		switch kind {
		case 0: // ReplaceString
			snippet := snippets[arg%len(snippets)]
			attr := palette[(arg/len(snippets))%len(palette)]
			doc = doc.ReplaceString(first, second, snippet, attr)
			ref = ref.replaceString(first, second, snippet, attr)
		case 1: // Delete
			doc = doc.Delete(first, second)
			ref = ref.replaceString(first, second, "", Attributes{})
		case 2: // Format
			target := palette[arg%len(palette)]
			toggle := arg&1 == 0
			fn := func(attr *Attributes) {
				if toggle {
					attr.Italic = !attr.Italic
				} else {
					attr.Weight = target.Weight
					attr.Underline = target.Underline
				}
			}
			doc = doc.Format(first, second, fn)
			ref = ref.format(first, second, fn)
		case 3: // Slice + Replace
			if length > 0 {
				srcStart := arg % span
				srcEnd := min(srcStart+1+(arg%17), length)
				partDoc := doc.Slice(srcStart, srcEnd)
				partRef := ref.slice(srcStart, srcEnd)
				assertMatchesFlatRef(t, partDoc, partRef)
				doc = doc.Replace(first, second, partDoc)
				ref = ref.replace(first, second, partRef)
			}
		case 4: // Save snapshot / verify Runs and AttributesAt
			if len(snapshots) < 8 {
				snapshots = append(snapshots, saved{doc: doc, ref: ref.clone()})
			}
			var rebuilt strings.Builder
			for _, run := range doc.Runs(first, second) {
				rebuilt.WriteString(run.Text)
			}
			wantSlice := doc.Slice(first, second).String()
			if rebuilt.String() != wantSlice {
				t.Fatalf("Runs(%d, %d) text %q, want %q", first, second, rebuilt.String(), wantSlice)
			}
			if got := doc.AttributesAt(first); first < doc.Len() {
				wantAt := doc.Slice(first, first+1).AttributesAt(0)
				if got != wantAt {
					t.Fatalf("AttributesAt(%d) = %+v, want %+v", first, got, wantAt)
				}
			}
		case 5: // Undo to an earlier snapshot and branch from it
			if len(snapshots) > 0 {
				pick := snapshots[arg%len(snapshots)]
				assertMatchesFlatRef(t, pick.doc, pick.ref)
				if arg&1 == 0 {
					doc = pick.doc
					ref = pick.ref.clone()
				}
			}
		}
		assertMatchesFlatRef(t, doc, ref)
		if !utf8.ValidString(doc.String()) {
			t.Fatal("invalid UTF-8 after edit")
		}
	}

	for idx, snap := range snapshots {
		assertMatchesFlatRef(t, snap.doc, snap.ref)
		if !snap.doc.Equal(snap.doc.Slice(0, snap.doc.Len())) && snap.doc.Len() > 0 {
			t.Fatalf("snapshot %d not equal to full slice", idx)
		}
	}
}

// TestRunsDifferential compares persistent *seq[attrRun] against a flat
// []attrRun reference model across randomized edits, formats, slices, and
// undo snapshots on multi-leaf paragraphs.
func TestRunsDifferential(t *testing.T) {
	for trial := range uint64(30) {
		rng := rand.New(rand.NewPCG(trial+1, 0x9e3779b9))
		base := styledParagraph(80)
		ops := make([]byte, 240)
		for idx := range ops {
			ops[idx] = byte(rng.IntN(256))
		}
		runDifferentialOps(t, base, ops)
	}
}

// FuzzRunsDifferential fuzzes Text edits, formats, slices, and undo
// snapshots against a flat []attrRun reference model.
func FuzzRunsDifferential(f *testing.F) {
	f.Add([]byte{0, 10, 12, 5, 2, 5, 40, 3, 3, 20, 25, 11, 4, 0, 50, 7, 1, 15, 30, 0, 5, 0, 0, 0})
	f.Add([]byte{0, 0, 0, 12, 0, 35, 35, 21, 2, 0, 70, 2, 3, 1, 60, 19, 4, 10, 45, 0, 5, 0, 0, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 512 {
			data = data[:512]
		}
		runDifferentialOps(t, styledParagraph(70), data)
	})
}
