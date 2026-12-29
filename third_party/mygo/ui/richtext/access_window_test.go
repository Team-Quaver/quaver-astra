package richtext

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// accessOf returns what the editor showing doc tells assistive
// technology.
func accessOf(doc *Document) ui.AccessText {
	var t ui.AccessText
	doc.shown.access(&t)
	return t
}

// A small document tells all of its text, its selection and its runs.
func TestAccessSmallDocumentWhole(t *testing.T) {
	doc := NewDocument(longText(100))
	benchTester(doc)
	doc.SetSelection(10, 20)
	got := accessOf(doc)
	if got.Value != doc.Text().String() || got.SelStart != 10 || got.SelEnd != 20 {
		t.Fatalf("a small document told %d runes, selection %d-%d", utf8.RuneCountInString(got.Value), got.SelStart, got.SelEnd)
	}
	if want := doc.shown.accessRuns(nil, 0, doc.Text().Len()); len(got.Runs) == 0 || len(got.Runs) != len(want) {
		t.Fatal("a small document told no runs")
	}
}

// A large document tells a window around the paragraphs in view and the
// caret, its selection and runs counted from the window's start, with the
// formats the whole text has there.
func TestAccessLargeDocumentWindow(t *testing.T) {
	doc := NewDocument(longText(5000))
	tt := benchTester(doc)
	mid := doc.Text().paraStart(2500) + 3
	doc.SetSelection(mid, mid+4)
	tt.Frame()
	got := accessOf(doc)
	n := utf8.RuneCountInString(got.Value)
	if n == 0 || n > accessWindowRunes {
		t.Fatalf("a large document told %d runes, want at most %d", n, accessWindowRunes)
	}
	if !strings.Contains(got.Value, "Paragraph 2500 has") {
		t.Fatal("the window leaves out the paragraph of the caret, in view")
	}
	start := strings.Index(doc.Text().String(), got.Value)
	start = utf8.RuneCountInString(doc.Text().String()[:start])
	if got.SelStart != mid-start || got.SelEnd != mid+4-start {
		t.Fatalf("the selection is %d-%d in the window, want %d-%d", got.SelStart, got.SelEnd, mid-start, mid+4-start)
	}
	whole := doc.shown.accessRuns(nil, 0, doc.Text().Len())
	for _, r := range got.Runs {
		if r.Start < 0 || r.End > n || r.Start >= r.End {
			t.Fatalf("run %+v outside the window of %d runes", r, n)
		}
		found := false
		for _, w := range whole {
			if w.Start <= r.Start+start && w.End >= r.End+start && sameFormat(w, r) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("run %+v of the window has formats the text hasn't there", r)
		}
	}
}

// In a paragraph longer than the window, the window is around the caret.
func TestAccessLongParagraphWindow(t *testing.T) {
	text := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 3000)
	doc := NewDocument(NewText(text + "\nend"))
	tt := benchTester(doc)
	mid := utf8.RuneCountInString(text) / 2
	doc.SetSelection(mid, mid)
	tt.Frame()
	got := accessOf(doc)
	if n := utf8.RuneCountInString(got.Value); n != accessParaRunes {
		t.Fatalf("the window of a long paragraph has %d runes, want %d", n, accessParaRunes)
	}
	if got.SelStart != accessParaRunes/2 {
		t.Fatalf("the caret is at %d of the window, want its middle", got.SelStart)
	}
}

// The window of a large document is where it says it starts in the text,
// in the units its client counts in, by which what assistive technology
// selects and sets in it goes where it was read.
func TestAccessWindowStart(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("a line with 😀 in it\n", 2000) + "end"))
	tt := benchTester(doc)
	for _, para := range []int{0, 1000, 2000} {
		at := doc.Text().paraStart(para)
		doc.SetSelection(at, at)
		tt.Frame()
		got := accessOf(doc)
		if para == 1000 && got.Start == 0 {
			t.Fatal("the window around paragraph 1000 starts the text")
		}
		r := ui.TextInputRange{Start: got.Start, End: got.Start + ui.UTF16Len(got.Value)}
		if text, _ := doc.shown.TextForRange(r); text != got.Value {
			t.Errorf("around paragraph %d, the text at the window's start, unit %d, is not the window's", para, got.Start)
		}
	}
}

func BenchmarkAccessLargeDocument(b *testing.B) {
	for _, n := range benchParagraphs {
		b.Run(fmt.Sprintf("paras/%d", n), func(b *testing.B) {
			doc := NewDocument(longText(n))
			tt := benchTester(doc)
			mid := doc.Text().Len() / 2
			doc.SetSelection(mid, mid)
			tt.Frame()
			var t ui.AccessText
			b.ReportAllocs()
			for b.Loop() {
				t.Runs = t.Runs[:0]
				doc.shown.access(&t)
			}
		})
	}
}
