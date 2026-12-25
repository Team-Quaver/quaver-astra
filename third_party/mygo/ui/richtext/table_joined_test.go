package richtext

import (
	"bytes"
	"testing"
)

// The rows of a table are laid out in its first row's columns, as
// Markdown writes them, also those an edit joined to it from another
// table, which hold that one's.

// Text typed over a selection from a table to the end of another leaves
// the other's last row, empty, in the first.
func TestJoinedTableKeepsItsColumns(t *testing.T) {
	doc := NewDocument(ParseMarkdown("| a | b |\n| --- | --- |\n| 1 | 2 |\n\n| c | d | e |\n| --- | --- | --- |\n| 3 | 4 | 5 |"))
	tt := tableTester(t, doc, 500, 300)
	doc.SetSelection(len("a\tb\n1\t2"), doc.Text().Len())
	tt.Type("x")
	tt.Frame()
	if n := doc.Text().ParagraphCount(); n != 3 {
		t.Fatalf("%d rows are left, want 3: %q", n, doc.Text().Markdown())
	}
	for p := range 3 {
		ed := doc.shown
		ed.tables, ed.tableAt = nil, nil
		if ts := ed.tableWidths(doc.Text(), p, ed.width); len(ts.widths) != 2 {
			t.Errorf("worked out from row %d, the table has %d columns, want 2", p, len(ts.widths))
		}
	}
}

func TestJoinedTableAlignment(t *testing.T) {
	doc := NewDocument(ParseMarkdown("| a | b |\n| --- | ---: |\n| 1 | 2 |\n\n| c | d |\n| ---: | --- |\n| a long cell | another long one |\n| 3 | 4 |"))
	tt := tableTester(t, doc, 500, 300)
	at := len("a\tb\n1\t2")
	doc.Edit(func(e *Edit) { e.ReplaceString(at, at+len("\nc\td"), "", Attributes{}) })
	doc.SetSelection(0, 0)
	tt.Frame()

	const joined = "| a | b |\n| --- | ---: |\n| 1 | 2 |\n| a long cell | another long one |\n| 3 | 4 |"
	if got := doc.Text().Markdown(); got != joined {
		t.Fatalf("the tables joined are\n%s\nwant\n%s", got, joined)
	}
	fresh := NewDocument(ParseMarkdown(joined))
	ft := tableTester(t, fresh, 500, 300)
	fresh.SetSelection(0, 0)
	ft.Frame()
	if !bytes.Equal(tt.Image().Pix, ft.Image().Pix) {
		t.Error("the tables joined aren't drawn as their Markdown is")
	}
}
