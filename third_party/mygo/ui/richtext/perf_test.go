package richtext

import (
	"encoding/json"
	"fmt"
	stdhtml "html"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

func checkSeqAVL[T any](t *testing.T, s *seq[T]) (count, height int) {
	t.Helper()
	if s == nil {
		return 0, 0
	}
	if s.left == nil && s.right == nil {
		if len(s.items) == 0 || len(s.items) > seqChunk {
			t.Fatalf("leaf has %d items, want 1..%d", len(s.items), seqChunk)
		}
		if s.n != len(s.items) || s.height != 1 {
			t.Fatalf("leaf metadata n=%d h=%d, want n=%d h=1", s.n, s.height, len(s.items))
		}
		return s.n, 1
	}
	if s.left == nil || s.right == nil {
		t.Fatalf("half-empty branch node")
	}
	ln, lh := checkSeqAVL(t, s.left)
	rn, rh := checkSeqAVL(t, s.right)
	if lh-rh > 1 || rh-lh > 1 {
		t.Fatalf("unbalanced AVL node: lh=%d rh=%d", lh, rh)
	}
	if s.n != ln+rn || s.height != 1+max(lh, rh) {
		t.Fatalf("branch metadata n=%d h=%d, want n=%d h=%d", s.n, s.height, ln+rn, 1+max(lh, rh))
	}
	return s.n, s.height
}

func TestSeqBuildAndTraversal(t *testing.T) {
	var refNodes func(int) int
	refNodes = func(n int) int {
		if n <= seqChunk {
			return 1
		}
		m := n / 2
		return 1 + refNodes(m) + refNodes(n-m)
	}
	for n := 1; n <= 2048; n++ {
		if got, want := seqBuildNodes(n), refNodes(n); got != want {
			t.Fatalf("seqBuildNodes(%d) = %d, want %d", n, got, want)
		}
	}

	for _, n := range []int{0, 1, 2, 31, 32, 33, 64, 65, 100, 1000, 2050} {
		items := make([]int, n)
		for i := range items {
			items[i] = i * 3
		}
		s := seqBuild(items)
		gotN, _ := checkSeqAVL(t, s)
		if gotN != n {
			t.Fatalf("n=%d: tree count %d", n, gotN)
		}
		// Forward cursor from boundary indices.
		starts := []int{-2, 0, 1, 31, 32, 33, n / 2, n - 1, n, n + 5}
		for _, from := range starts {
			var cur seqCursor[int]
			cur.init(s, from)
			wantStart := min(max(from, 0), n)
			var got []int
			for {
				v := cur.next()
				if v == nil {
					break
				}
				got = append(got, *v)
			}
			if len(got) != n-wantStart {
				t.Fatalf("n=%d from=%d: cursor len %d, want %d", n, from, len(got), n-wantStart)
			}
			for k, v := range got {
				if v != (wantStart+k)*3 {
					t.Fatalf("n=%d from=%d at %d: got %d, want %d", n, from, k, v, (wantStart+k)*3)
				}
			}
		}
		// Reverse traversal from boundary indices and early stop.
		for _, from := range starts {
			var gotIdx, gotVal []int
			seqEachBack(s, from, func(i int, v *int) bool {
				gotIdx = append(gotIdx, i)
				gotVal = append(gotVal, *v)
				return true
			})
			wantHi := min(from, n-1)
			wantLen := 0
			if n > 0 && wantHi >= 0 {
				wantLen = wantHi + 1
			}
			if len(gotIdx) != wantLen {
				t.Fatalf("n=%d from=%d: seqEachBack len %d, want %d", n, from, len(gotIdx), wantLen)
			}
			for k := range gotIdx {
				wantI := wantHi - k
				if gotIdx[k] != wantI || gotVal[k] != wantI*3 {
					t.Fatalf("n=%d from=%d step %d: got (%d,%d), want (%d,%d)", n, from, k, gotIdx[k], gotVal[k], wantI, wantI*3)
				}
			}
		}
		if n > 5 {
			seen := 0
			stopped := seqEachBack(s, n-1, func(i int, _ *int) bool {
				seen++
				return seen < 4
			})
			if stopped || seen != 4 {
				t.Fatalf("n=%d: seqEachBack early stop returned %v after %d", n, stopped, seen)
			}
		}
	}
}

func TestParagraphsAndRunsDifferential(t *testing.T) {
	bold := Attributes{Weight: 700}
	italic := Attributes{Italic: true}
	link := Attributes{Link: "https://example.com"}
	code := Attributes{Code: true}
	att := &Attachment{Name: "img", URL: "https://x.test/a.png", Width: 20, Height: 10}
	attAttr := Attributes{Attachment: att}

	// Build a multi-leaf document (> 16 KB) with empty paragraphs, multi-byte
	// UTF-8, a single > 5 KB run crossing leaf boundaries, and > 20 runs in
	// one paragraph.
	var manyRuns []Run
	for i := range 24 {
		a := Attributes{}
		if i%2 == 1 {
			a = bold
		}
		manyRuns = append(manyRuns, Run{Text: fmt.Sprintf("r%d—中😀", i), Attributes: a})
	}
	var longParas []Paragraph
	longParas = append(longParas,
		Paragraph{},
		Paragraph{Style: ParagraphStyle{Heading: 1, ID: "h1"}, Runs: manyRuns},
		Paragraph{Runs: []Run{{Text: strings.Repeat("αβγ😀", 1400), Attributes: italic}}},
		Paragraph{Runs: []Run{{Text: "a" + string(ObjectReplacement) + "b", Attributes: attAttr}, {Text: "link", Attributes: link}, {Text: "c", Attributes: code}}},
	)
	for i := range 220 {
		longParas = append(longParas, Paragraph{
			Style: ParagraphStyle{List: Bullets, Indent: i % 3},
			Runs: []Run{
				{Text: fmt.Sprintf("Row %d — ", i)},
				{Text: "中文", Attributes: bold},
				{Text: " tail."},
			},
		})
	}
	longParas = append(longParas, Paragraph{})

	cases := []struct {
		name string
		text Text
	}{
		{"empty", Text{}},
		{"newlines", NewText("\n\n\n")},
		{"ascii", NewText("hello\nworld")},
		{"multibyte", TextOf(
			Paragraph{Runs: []Run{{Text: "甲乙—"}, {Text: "😀丙", Attributes: bold}, {Text: "丁"}}},
			Paragraph{},
			Paragraph{Runs: []Run{{Text: "end", Attributes: link}}},
		)},
		{"multileaf", TextOf(longParas...)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkInvariants(t, tc.text)
			// Verify Paragraphs() matches line-by-line naive decoding and enforces
			// capacity isolation (3-index slice) and nil Runs on empty paragraphs.
			lines := strings.Split(tc.text.String(), "\n")
			var gotParas []Paragraph
			var gotStarts []int
			for start, p := range tc.text.Paragraphs() {
				if len(p.Runs) == 0 && p.Runs != nil {
					t.Fatalf("empty paragraph at %d has non-nil Runs", start)
				}
				if p.Runs != nil && cap(p.Runs) != len(p.Runs) {
					t.Fatalf("paragraph at %d has cap(Runs)=%d != len=%d", start, cap(p.Runs), len(p.Runs))
				}
				// Appending to a yielded Runs slice must not overwrite subsequent paragraphs.
				_ = append(p.Runs, Run{Text: "POISON", Attributes: bold})
				gotParas = append(gotParas, p)
				gotStarts = append(gotStarts, start)
			}
			if len(gotParas) != len(lines) {
				t.Fatalf("got %d paragraphs, want %d", len(gotParas), len(lines))
			}
			wantStart := 0
			for i, p := range gotParas {
				if gotStarts[i] != wantStart {
					t.Fatalf("para %d start=%d, want %d", i, gotStarts[i], wantStart)
				}
				var sb strings.Builder
				for _, r := range p.Runs {
					sb.WriteString(r.Text)
				}
				if sb.String() != lines[i] {
					t.Fatalf("para %d text=%q, want %q", i, sb.String(), lines[i])
				}
				wantStart += len([]rune(lines[i])) + 1
			}
			// Early break on Paragraphs().
			seen := 0
			for range tc.text.Paragraphs() {
				seen++
				break
			}
			if seen != 1 {
				t.Fatalf("early break yielded %d paragraphs, want 1", seen)
			}

			// Verify Runs(start, end) across full and partial sub-ranges against naive cells.
			ref := naiveOf(tc.text)
			n := tc.text.Len()
			ranges := [][2]int{
				{0, n},
				{-5, n + 5},
				{0, 0},
				{n, n},
				{n / 2, n / 2},
			}
			if n > 4 {
				ranges = append(ranges,
					[2]int{0, 1},
					[2]int{n - 1, n},
					[2]int{1, n - 1},
					[2]int{n / 3, (2 * n) / 3},
				)
			}
			if n > 5000 {
				ranges = append(ranges, [2]int{3900, 4400}, [2]int{1200, 6500})
			}
			for _, rg := range ranges {
				a, z := max(0, min(rg[0], n)), max(0, min(rg[1], n))
				pos := a
				for at, r := range tc.text.Runs(rg[0], rg[1]) {
					if at != pos {
						t.Fatalf("Runs(%d,%d): run at %d, want %d", rg[0], rg[1], at, pos)
					}
					if r.Text == "" {
						t.Fatalf("Runs(%d,%d): empty run at %d", rg[0], rg[1], at)
					}
					for _, ch := range r.Text {
						if ch != ref[pos].r || r.Attributes != ref[pos].a {
							t.Fatalf("Runs(%d,%d) rune %d: got (%q,%+v), want (%q,%+v)", rg[0], rg[1], pos, ch, r.Attributes, ref[pos].r, ref[pos].a)
						}
						pos++
					}
				}
				if a < z && pos != z {
					t.Fatalf("Runs(%d,%d): ended at %d, want %d", rg[0], rg[1], pos, z)
				}
			}
		})
	}
}

func TestTextOfAndReplaceStringSlabAndEdgeCases(t *testing.T) {
	// Cross slabRuns (4096) in both TextOf (plain & styled) and ReplaceString
	// (extending & non-extending attributes).
	const count = 4200
	styledParas := make([]Paragraph, count)
	for i := range styledParas {
		st := ParagraphStyle{}
		if i%10 == 0 {
			st.Heading = 2
		}
		a := Attributes{Weight: 700}
		if i%3 == 0 {
			a = Attributes{Link: "https://example.com"}
		}
		styledParas[i] = Paragraph{
			Style: st,
			Runs:  []Run{{Text: "a—", Attributes: a}, {Text: "b", Attributes: Attributes{Code: i%5 == 0}}},
		}
	}
	styled := TextOf(styledParas...)
	checkInvariants(t, styled)
	if styled.ParagraphCount() != count {
		t.Fatalf("styled ParagraphCount = %d, want %d", styled.ParagraphCount(), count)
	}
	// Equal must match itself and a fresh identical copy, and detect single-run diffs.
	styledCopy := TextOf(styledParas...)
	if !styled.Equal(styledCopy) {
		t.Fatal("identical large texts not Equal")
	}
	diffText := styledCopy.Format(0, 1, func(a *Attributes) { a.Italic = true })
	if styled.Equal(diffText) {
		t.Fatal("formatted text reported Equal")
	}

	plainLines := strings.Repeat("项目—123\n", count-1) + "end"
	plain := NewText(plainLines)
	checkInvariants(t, plain)
	if plain.ParagraphCount() != count || plain.String() != plainLines {
		t.Fatalf("plain build mismatch: paras=%d", plain.ParagraphCount())
	}

	// ReplaceString with non-extending Link across > slabRuns lines.
	linkAttr := Attributes{Link: "https://example.com/x"}
	replaced := NewText("[]").ReplaceString(1, 1, plainLines, linkAttr)
	checkInvariants(t, replaced)
	if replaced.ParagraphCount() != count {
		t.Fatalf("replaced ParagraphCount = %d, want %d", replaced.ParagraphCount(), count)
	}
	// Newline after linked text must drop Link (extending).
	nlOff := replaced.paraStart(1) - 1
	if got := replaced.AttributesAt(nlOff); got.Link != "" {
		t.Fatalf("newline kept non-extending Link: %+v", got)
	}
	if got := replaced.AttributesAt(1); got.Link != linkAttr.Link {
		t.Fatalf("inserted rune lost Link: %+v", got)
	}

	// Attachment mixed with regular runes and embedded newlines in TextOf.
	att := &Attachment{Name: "doc", URL: "u"}
	withAtt := TextOf(Paragraph{
		Style: ParagraphStyle{ID: "p0"},
		Runs: []Run{
			{Text: "x" + string(ObjectReplacement) + "y\n" + string(ObjectReplacement), Attributes: Attributes{Weight: 700, Attachment: att}},
		},
	})
	checkInvariants(t, withAtt)
	if withAtt.ParagraphCount() != 2 {
		t.Fatalf("withAtt paras = %d, want 2", withAtt.ParagraphCount())
	}
	if withAtt.AttributesAt(0).Attachment != nil || withAtt.AttributesAt(1).Attachment != att || withAtt.AttributesAt(2).Attachment != nil {
		t.Fatalf("attachment only allowed on ObjectReplacement")
	}
	if withAtt.ParagraphStyleAt(0).ID != "p0" || withAtt.ParagraphStyleAt(4).ID != "" {
		t.Fatalf("ID not cleared on embedded newline split")
	}
	// Attachment-heavy paragraphs where each run expands into many attrRuns
	// (exceeding initial runHint) must still build cleanly across slabs.
	manyAtt := make([]Paragraph, 200)
	attText := strings.Repeat(string(ObjectReplacement)+"a", 30)
	for i := range manyAtt {
		manyAtt[i] = Paragraph{Runs: []Run{{Text: attText, Attributes: Attributes{Attachment: att}}}}
	}
	attDoc := TextOf(manyAtt...)
	checkInvariants(t, attDoc)
	if attDoc.ParagraphCount() != len(manyAtt) {
		t.Fatalf("attDoc paras = %d, want %d", attDoc.ParagraphCount(), len(manyAtt))
	}
}

func TestPlainTextAndEscapingParity(t *testing.T) {
	// Test PlainText / plainTextBytes across pure ASCII, multi-byte sharing
	// leading bytes with U+FFFC (EF) and U+2028 (E2), and multi-leaf chunks.
	att := &Attachment{Name: "p", URL: "u"}
	samples := []Text{
		{},
		NewText("pure ascii\nline two\n"),
		NewText(strings.Repeat("ascii chunk line 0123456789\n", 400)),
		NewText("em-dash — and fullwidth comma ， without special runes"),
		TextOf(Paragraph{Runs: []Run{
			{Text: "a" + string(LineSeparator) + "b—，"},
			{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: att}},
			{Text: string(LineSeparator) + string(ObjectReplacement), Attributes: Attributes{Attachment: att}},
		}}),
		TextOf(Paragraph{Runs: []Run{
			{Text: strings.Repeat("甲—，", 1500) + string(LineSeparator) + "mid"},
			{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: att}},
			{Text: strings.Repeat("乙😀", 1500) + string(LineSeparator) + "end"},
		}}),
	}
	for i, txt := range samples {
		want := strings.ReplaceAll(strings.ReplaceAll(txt.String(), string(ObjectReplacement), ""), string(LineSeparator), "\n")
		if got := txt.PlainText(); got != want {
			t.Fatalf("case %d: PlainText mismatch (len %d vs %d)", i, len(got), len(want))
		}
		if got := string(txt.plainTextBytes()); got != want {
			t.Fatalf("case %d: plainTextBytes mismatch (len %d vs %d)", i, len(got), len(want))
		}
	}

	// appendJSONString vs encoding/json.Marshal for all byte values + specials.
	var allBytes strings.Builder
	for b := range 256 {
		allBytes.WriteByte(byte(b))
	}
	allBytes.WriteString("\u2028\u2029中文😀")
	s := allBytes.String()
	wantJSON, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := appendJSONString(nil, s, false); string(got) != string(wantJSON) {
		t.Fatalf("appendJSONString(lineSepToLF=false) mismatch:\ngot:  %s\nwant: %s", got, wantJSON)
	}
	wantLF, err := json.Marshal(newlines(s))
	if err != nil {
		t.Fatal(err)
	}
	if got := appendJSONString(nil, s, true); string(got) != string(wantLF) {
		t.Fatalf("appendJSONString(lineSepToLF=true) mismatch:\ngot:  %s\nwant: %s", got, wantLF)
	}

	// appendHTMLEscaped vs stdlib html.EscapeString across all ASCII + Unicode.
	var ascii strings.Builder
	for b := range 128 {
		ascii.WriteByte(byte(b))
	}
	ascii.WriteString("中文—😀&<>\"'")
	hs := ascii.String()
	if got, want := string(appendHTMLEscaped(nil, hs)), stdhtml.EscapeString(hs); got != want {
		t.Fatalf("appendHTMLEscaped mismatch:\ngot:  %q\nwant: %q", got, want)
	}

	// safeLink edge cases.
	for _, tc := range []struct {
		in, want string
	}{
		{"", ""},
		{"   \t\r\n ", ""},
		{" https://example.com/a ", "https://example.com/a"},
		{"javascript:alert(1)", ""},
		{"  JaVa\tScRiPt:\nalert(1) ", ""},
		{"javascr\u0130pt:alert(1)", ""},
		{"vb\rscript:msgbox(1)", ""},
		{"DATA:text/html,<script>", ""},
		{"mailto:user@example.com", "mailto:user@example.com"},
		{"/relative/path", "/relative/path"},
	} {
		if got := safeLink(tc.in); got != tc.want {
			t.Errorf("safeLink(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	for _, tc := range []struct {
		heading int
		want    string
	}{
		{-1, "p"},
		{0, "p"},
		{1, "h1"},
		{5, "h5"},
		{6, "h6"},
		{9, "h6"},
	} {
		if got := blockTag(ParagraphStyle{Heading: tc.heading}); got != tc.want {
			t.Errorf("blockTag(%d) = %q, want %q", tc.heading, got, tc.want)
		}
	}
}

func TestClipboardDataSinglePassParity(t *testing.T) {
	att := &Attachment{Name: "pic", URL: "https://x.test/p.png", Width: 32, Height: 24}
	var manyRuns []Run
	for i := range 20 {
		manyRuns = append(manyRuns, Run{
			Text: fmt.Sprintf("seg<%d>&\"'", i),
			Attributes: Attributes{
				Weight:     700 * (i % 2),
				Italic:     i%3 == 0,
				Color:      style.RGBA(uint8(i*10), 40, 80, float32(1+(i%2))/2),
				Background: style.RGB(200, 210, 220),
				Link:       "https://example.com/a&b",
			},
		})
	}
	// Simple (non-quote, non-codeblock) doc exercising single-pass streaming,
	// including HeaderRow (verifying HTML bold does not mutate JSON), lists,
	// attachments, colors, LineSeparator, >16 runs, and >4KB rope leaves.
	simpleDoc := TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 2, Align: AlignCenter, ID: "drop-me"}, Runs: manyRuns},
		Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "lr"}, Runs: []Run{{Text: "Col1\tCol2"}}},
		Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "lr"}, Runs: []Run{{Text: "Val1\tVal2" + string(LineSeparator) + "L2"}}},
		Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true}, Runs: []Run{{Text: "Done"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers, Indent: 1}, Runs: []Run{{Text: "Sub"}}},
		Paragraph{},
		Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: att}}}},
		Paragraph{Runs: []Run{{Text: strings.Repeat("leaf-crossing text — 中文 ", 260)}}},
	)
	// Complex doc (Quote + CodeBlock) exercising fallback HTML path.
	complexDoc := sample()

	for _, tc := range []struct {
		name string
		text Text
	}{
		{"empty", Text{}},
		{"simple", simpleDoc},
		{"complex", complexDoc},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := clipboardData(tc.text)
			gotJSON, err := data.Read(Format)
			if err != nil {
				t.Fatalf("read Format: %v", err)
			}
			gotHTML, err := data.Read(transfer.HTML)
			if err != nil {
				t.Fatalf("read HTML: %v", err)
			}
			gotPlain, err := data.Read(transfer.Text)
			if err != nil {
				t.Fatalf("read Text: %v", err)
			}

			// Verify HTML matches reference paragraphsHTMLBytesSized(collectParagraphs()).
			wantHTML := string(paragraphsHTMLBytesSized(tc.text.collectParagraphs(), 0))
			if string(gotHTML) != wantHTML {
				t.Fatalf("HTML mismatch:\ngot:  %s\nwant: %s", gotHTML, wantHTML)
			}
			// Verify PlainText matches t.PlainText().
			if string(gotPlain) != tc.text.PlainText() {
				t.Fatalf("PlainText mismatch:\ngot:  %q\nwant: %q", gotPlain, tc.text.PlainText())
			}
			// Verify JSON decodes cleanly with ID dropped and HeaderRow NOT mutated to bold.
			var clip clipText
			if err := json.Unmarshal(gotJSON, &clip); err != nil {
				t.Fatalf("unmarshal clipboard JSON: %v", err)
			}
			if clip.Copy == "" {
				t.Fatal("missing copy name")
			}
			wantJSON, err := marshalClipJSON(clip.Copy, tc.text.Paragraphs(), tc.text.ParagraphCount(), true)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("JSON mismatch:\ngot:  %s\nwant: %s", gotJSON, wantJSON)
			}
		})
	}

	// Unsupported float in clipboardData must not panic and still emit HTML/Text.
	bad := TextOf(Paragraph{Runs: []Run{{Text: "bad", Attributes: Attributes{Size: float32(math.NaN())}}}})
	badData := clipboardData(bad)
	if b, err := badData.Read(Format); err != nil || len(b) != 0 {
		t.Fatalf("NaN Size Format = (%q, %v), want empty", b, err)
	}
	if b, err := badData.Read(transfer.Text); err != nil || string(b) != "bad" {
		t.Fatalf("NaN Size Text = (%q, %v), want %q", b, err, "bad")
	}
}

func TestMarkdownHTMLTagHelpers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"<br>", true},
		{"  <BR/> ", true},
		{"<Br />", true},
		{"<br\t>", true},
		{"<br\n>", true},
		{"<br", true},
		{"<brx>", false},
		{"</br>", false},
		{"<b>", false},
		{"", false},
	} {
		if got := isBr(tc.in); got != tc.want {
			t.Errorf("isBr(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	var m mdReader
	emitted := 0
	emit := func(string, Attributes) { emitted++ }
	if !m.tag(" <BR /> ", Attributes{}, emit) || emitted != 1 {
		t.Fatalf("tag(<BR />) failed: emitted=%d", emitted)
	}
	for _, tc := range []struct {
		open, close string
		slot        int
	}{
		{"<U>", "</u>", 0},
		{"<INS>", "</ins>", 0},
		{"<S>", "</s>", 1},
		{"<STRIKE>", "</Strike>", 1},
		{"<DEL>", "</del>", 1},
		{"<B>", "</b>", 2},
		{"<STRONG>", "</Strong>", 2},
		{"<I>", "</i>", 3},
		{"<EM>", "</Em>", 3},
	} {
		if !m.tag(tc.open, Attributes{}, emit) || m.html[tc.slot] != 1 {
			t.Fatalf("open %q: html=%v", tc.open, m.html)
		}
		if !m.tag(tc.close, Attributes{}, emit) || m.html[tc.slot] != 0 {
			t.Fatalf("close %q: html=%v", tc.close, m.html)
		}
	}
	for _, bad := range []string{"<span>", "</span>", "<>", "<b", "plain", "<\u017f>", "<\u017ftrike>"} {
		if m.tag(bad, Attributes{}, emit) {
			t.Errorf("tag(%q) = true, want false", bad)
		}
	}
}

func TestKeepCellsDifferential(t *testing.T) {
	// Reference oracle matching the original full-table scan logic.
	refKeepCells := func(txt Text, start, end int, s string) (spans [][2]int, ins string, plain, ok bool) {
		seq := txt.seq()
		n := txt.ParagraphCount()
		pa, pz := txt.paraAt(start), txt.paraAt(end)
		isRow := func(p int) bool { return seqAt(seq, p).style.Row != NoRow }
		row := false
		for p := pa; p <= pz && !row; p++ {
			row = isRow(p)
		}
		if !row {
			return nil, s, false, false
		}
		kept := func(p int) bool {
			if p >= n || !isRow(p) {
				return false
			}
			a, z := p, p
			for a > 0 && sameTable(seqAt(seq, a-1).style, seqAt(seq, a).style) {
				a--
			}
			for z+1 < n && sameTable(seqAt(seq, z).style, seqAt(seq, z+1).style) {
				z++
			}
			return !(start <= txt.paraStart(a) && end >= txt.paraStart(z)+seqAt(seq, z).n)
		}
		plain = isRow(pa) && !kept(pa)
		if kept(pa) {
			s = cellText(s)
		}
		emptyBefore, emptyAfter := pa-1, pz+1
		if pa < pz {
			for i := pa; i <= pz; i++ {
				if isRow(i) || seqAt(seq, i).n != 0 {
					break
				}
				emptyBefore = i
			}
			for i := pz; i >= pa; i-- {
				if isRow(i) || seqAt(seq, i).n != 0 {
					break
				}
				emptyAfter = i
			}
		}
		stays := func(p int) bool {
			switch {
			case p <= emptyBefore:
				return false
			case kept(p) && p+1 >= emptyAfter:
				return false
			}
			return kept(p) || kept(p+1)
		}
		from, p := start, pa
		for k, r := range []rune(txt.Slice(start, end).String()) {
			at, stay := start+k, false
			switch r {
			case CellSeparator:
				stay = kept(p)
			case '\n':
				stay = stays(p)
				p++
			}
			if stay {
				if at > from {
					spans = append(spans, [2]int{from, at})
				}
				from = at + 1
			}
		}
		if end > from {
			spans = append(spans, [2]int{from, end})
		}
		if len(spans) > 0 && spans[0][0] == start && start == txt.paraStart(pa) {
			p0 := txt.paraAt(spans[0][1])
			if !plain {
				plain = isRow(p0) && !kept(p0)
			}
			if kept(p0) {
				s = cellText(s)
			}
		}
		return spans, s, plain, true
	}

	// Build document with empty paras, two separate tables (one large > 120 rows
	// and > 4 KB with multi-byte cells), and body text between them.
	paras := []Paragraph{
		{},
		{Style: ParagraphStyle{Row: HeaderRow, Columns: "lcr"}, Runs: []Run{{Text: "H1\tH2\tH3"}}},
	}
	for i := range 120 {
		paras = append(paras, Paragraph{
			Style: ParagraphStyle{Row: BodyRow, Columns: "lcr"},
			Runs:  []Run{{Text: fmt.Sprintf("行%d\t值%d—😀\t备注%d", i, i, i)}},
		})
	}
	paras = append(paras,
		Paragraph{},
		Paragraph{Runs: []Run{{Text: "between tables"}}},
		Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "--"}, Runs: []Run{{Text: "A\tB"}}},
		Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "--"}, Runs: []Run{{Text: "1\t2"}}},
		Paragraph{},
	)
	doc := TextOf(paras...)

	// Verify tableOf matches for every table row.
	if a, z := tableOf(doc, 1); a != 1 || z != 121 {
		t.Fatalf("tableOf(1) = (%d,%d), want (1,121)", a, z)
	}
	if a, z := tableOf(doc, 60); a != 1 || z != 121 {
		t.Fatalf("tableOf(60) = (%d,%d), want (1,121)", a, z)
	}
	if a, z := tableOf(doc, 124); a != 124 || z != 125 {
		t.Fatalf("tableOf(124) = (%d,%d), want (124,125)", a, z)
	}

	// Check keepCells across boundary selections against reference oracle.
	p1Start := doc.paraStart(1)
	p1End := p1Start + seqAt(doc.seq(), 1).n
	p50Start := doc.paraStart(50)
	p121End := doc.paraStart(121) + seqAt(doc.seq(), 121).n
	p122Start := doc.paraStart(122)
	p123Start := doc.paraStart(123)
	p124Start := doc.paraStart(124)
	p125End := doc.paraStart(125) + seqAt(doc.seq(), 125).n

	selRanges := [][2]int{
		{0, 0},                                  // outside table
		{0, p1Start + 1},                        // leading empty para into header cell
		{p1Start + 1, p1Start + 1},              // cursor in header cell
		{p50Start + 2, p50Start + 2},            // cursor in middle of 120-row table
		{p50Start, p50Start + 1},                // partial row
		{p50Start, doc.paraStart(51)},           // across one row newline
		{doc.paraStart(10), doc.paraStart(100)}, // multi-row partial selection inside large table
		{p1Start, p1End},                        // whole first row only
		{p1Start, p121End},                      // whole table 1
		{0, p121End},                            // empty para + whole table 1
		{p1Start + 1, p121End},                  // almost whole table 1 (misses first rune)
		{p1Start, p121End - 1},                  // almost whole table 1 (misses last rune)
		{p121End, p122Start},                    // table end to empty para after
		{p121End - 1, p123Start + 3},            // table end across empty para into body text
		{p1Start, p125End},                      // both tables whole
		{p50Start, p125End},                     // tail of table 1 + whole table 2
		{p124Start, p125End},                    // whole table 2
		{0, doc.Len()},                          // select all
	}
	for _, rg := range selRanges {
		gs, gi, gp, gok := keepCells(doc, rg[0], rg[1], "x\ty\nz")
		ws, wi, wp, wok := refKeepCells(doc, rg[0], rg[1], "x\ty\nz")
		if gok != wok || gp != wp || gi != wi || !slices.Equal(gs, ws) {
			t.Fatalf("keepCells(%d,%d) = (%v,%q,%v,%v), want (%v,%q,%v,%v)",
				rg[0], rg[1], gs, gi, gp, gok, ws, wi, wp, wok)
		}
	}

	// Verify listNumber via seqEachBack matches nested numbered lists.
	listDoc := NewDocument(TextOf(
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "1"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers, Indent: 1}, Runs: []Run{{Text: "a"}}},
		Paragraph{Style: ParagraphStyle{List: Bullets, Indent: 2}, Runs: []Run{{Text: "b"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers, Indent: 1}, Runs: []Run{{Text: "c"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "2"}}},
	))
	ed := &editor{text: listDoc.Text()}
	if got := ed.listNumber(listDoc.Text(), 3); got != 2 {
		t.Fatalf("listNumber(3) = %d, want 2", got)
	}
	if got := ed.listNumber(listDoc.Text(), 4); got != 2 {
		t.Fatalf("listNumber(4) = %d, want 2", got)
	}
	if hasStyledSpans(nil) || hasStyledSpans([]text.Span{{End: 5}, {End: 12}}) {
		t.Fatal("plain spans reported as styled")
	}
	if !hasStyledSpans([]text.Span{{End: 5}, {End: 12, Weight: 700}}) {
		t.Fatal("bold span reported as plain")
	}
	if !hasStyledSpans([]text.Span{{End: 1, ObjectWidth: 10, ObjectHeight: 10}}) {
		t.Fatal("object span reported as plain")
	}
}

func TestMultiLeafRunsTraversalAndClipboard(t *testing.T) {
	// Build a paragraph with 120 alternating runs (multiple leaves in seq[attrRun])
	// followed by a second styled paragraph so multi-leaf seqBuild, seqLocate,
	// Paragraphs, Runs, Equal, and clipboard encoding are all exercised.
	runs := make([]Run, 120)
	for i := range runs {
		a := Attributes{Weight: 400 + (i%5)*100, Italic: i%2 == 1}
		if i%7 == 0 {
			a.Link = "https://example.com/" + string(rune('a'+i%26))
		}
		runs[i] = Run{Text: "abé", Attributes: a}
	}
	doc := TextOf(
		Paragraph{Runs: runs},
		Paragraph{Runs: []Run{{Text: "tail", Attributes: Attributes{Underline: true}}}},
	)

	// Verify weighted seq invariants on the multi-leaf runs tree.
	p0 := seqAt(doc.seq(), 0)
	if p0.runs == nil || p0.runs.left == nil {
		t.Fatalf("expected multi-leaf runs seq for 120 runs")
	}
	var checkWeights func(*seq[attrRun]) int
	checkWeights = func(s *seq[attrRun]) int {
		if s.left == nil {
			if cap(s.items) != len(s.items) {
				t.Fatalf("leaf cap=%d != len=%d", cap(s.items), len(s.items))
			}
			w := 0
			for i := range s.items {
				w += s.items[i].n
			}
			if s.w != w {
				t.Fatalf("leaf w=%d != sum=%d", s.w, w)
			}
			return w
		}
		w := checkWeights(s.left) + checkWeights(s.right)
		if s.w != w {
			t.Fatalf("branch w=%d != sum=%d", s.w, w)
		}
		return w
	}
	if got := checkWeights(p0.runs); got != p0.n+1 {
		t.Fatalf("total weight = %d, want %d", got, p0.n+1)
	}

	// Verify Paragraphs() matches all 120 runs of paragraph 0.
	var gotParas []Paragraph
	for _, p := range doc.Paragraphs() {
		gotParas = append(gotParas, p)
	}
	if len(gotParas) != 2 || len(gotParas[0].Runs) != len(runs) {
		t.Fatalf("Paragraphs() got %d paras / %d runs, want 2 / %d", len(gotParas), len(gotParas[0].Runs), len(runs))
	}
	for i, r := range gotParas[0].Runs {
		if r != runs[i] {
			t.Fatalf("para 0 run %d = %+v, want %+v", i, r, runs[i])
		}
	}

	// Verify Runs(start, end) seeking into the middle of paragraph 0 and crossing into paragraph 1.
	n := doc.Len()
	for _, rg := range [][2]int{{0, n}, {150, 220}, {355, n}, {359, 362}} {
		pos := rg[0]
		var sb strings.Builder
		for at, r := range doc.Runs(rg[0], rg[1]) {
			if at != pos {
				t.Fatalf("Runs(%d,%d) at=%d, want %d", rg[0], rg[1], at, pos)
			}
			for _, ch := range r.Text {
				if got := doc.AttributesAt(pos); got != r.Attributes {
					t.Fatalf("Runs(%d,%d) attr at %d = %+v, want %+v", rg[0], rg[1], pos, r.Attributes, got)
				}
				sb.WriteRune(ch)
				pos++
			}
		}
		if pos != rg[1] {
			t.Fatalf("Runs(%d,%d) ended at %d, want %d", rg[0], rg[1], pos, rg[1])
		}
		if got, want := sb.String(), doc.Slice(rg[0], rg[1]).String(); got != want {
			t.Fatalf("Runs(%d,%d) text mismatch", rg[0], rg[1])
		}
	}

	// Verify clipboard JSON roundtrip and HTML generation on multi-leaf runs.
	raw, err := doc.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	var rt Text
	if err := rt.UnmarshalJSON(raw); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if !doc.Equal(rt) {
		t.Fatal("MarshalJSON/UnmarshalJSON roundtrip mismatch on multi-leaf runs")
	}
	data := clipboardData(doc)
	gotJSON, err := data.Read(Format)
	if err != nil || len(gotJSON) == 0 {
		t.Fatalf("clipboardData Format: %v", err)
	}
	gotHTML, err := data.Read(transfer.HTML)
	if err != nil {
		t.Fatalf("clipboardData HTML: %v", err)
	}
	if wantHTML := string(paragraphsHTMLBytesSized(doc.collectParagraphs(), 0)); string(gotHTML) != wantHTML {
		t.Fatalf("clipboardData HTML mismatch on multi-leaf runs")
	}
	gotPlain, err := data.Read(transfer.Text)
	if err != nil || string(gotPlain) != doc.PlainText() {
		t.Fatalf("clipboardData PlainText mismatch: %v", err)
	}
}
