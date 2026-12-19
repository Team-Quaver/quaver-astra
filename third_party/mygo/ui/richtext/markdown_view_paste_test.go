package richtext

import (
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// What is copied from a Markdown view pastes into the editor with its
// formats, from its HTML or from its Markdown alone.
func TestPasteFromMarkdownView(t *testing.T) {
	src := "## Plan\n\nSome **bold** and `code`.\n\n- [x] done\n"
	view := ui.NewTester(func() { markdown.View(src, nil) }, 500, 300)
	view.Click("Plan")
	view.Key(ui.Cmd, ui.KeyA)
	view.Key(ui.Cmd, ui.KeyC)
	data := view.ClipboardData()
	for _, f := range []transfer.Format{transfer.Text, transfer.HTML, transfer.Markdown} {
		if _, err := data.Read(f); err != nil {
			t.Fatalf("no %s copied", f)
		}
	}
	want := TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 2}, Runs: []Run{{Text: "Plan"}}},
		Paragraph{Runs: []Run{{Text: "Some "}, {Text: "bold", Attributes: Attributes{Weight: 700}}, {Text: " and "}, {Text: "code", Attributes: Attributes{Code: true}}, {Text: "."}}},
		Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true}, Runs: []Run{{Text: "done"}}},
	)
	for _, only := range []transfer.Format{transfer.HTML, transfer.Markdown} {
		b, _ := data.Read(only)
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(only, b), transfer.Bytes(transfer.Text, []byte("plain")))))
		tt.Key(ui.Cmd, ui.KeyV)
		if dump(doc.Text()) != dump(want) {
			t.Errorf("pasted from %s %q:\n%s\nwant\n%s", only, b, dump(doc.Text()), dump(want))
		}
	}
}
