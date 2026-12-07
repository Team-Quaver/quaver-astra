package richtext

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// The Format menu's commands format the selection, as the menu bar sends
// them.
func TestRichTextFormatMenu(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(0, 3)
	tt.Frame()
	if !tt.Command("bold") || !tt.Command("alignCenter") {
		t.Fatal("the editor took no Format command")
	}
	at := doc.Text()
	if runsOf(at) != "*one*| two" || at.ParagraphStyleAt(0).Align != AlignCenter {
		t.Fatalf("%q %+v", runsOf(at), at.ParagraphStyleAt(0))
	}
}

// OnCommand is asked first: a command it takes does nothing in the
// editor, and one it lets go is the editor's.
func TestRichTextOnCommand(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	var asked []string
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{OnCommand: func(name string) bool {
		asked = append(asked, name)
		if name != "paste" {
			return false
		}
		doc.SetLink("https://example.com")
		return true
	}})
	focusEditor(t, tt)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte("https://example.com")))))
	doc.SetSelection(0, 3)
	tt.Frame()
	tt.Command("paste")
	if got := doc.Text().String(); got != "one two" {
		t.Fatalf("a command taken by OnCommand was the editor's too: %q", got)
	}
	if link := doc.Text().AttributesAt(1).Link; link != "https://example.com" {
		t.Fatalf("what OnCommand did was undone: link %q", link)
	}
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Command("selectAll")
	if a, c := doc.Selection(); a != 0 || c != 7 {
		t.Fatalf("a command let go is not the editor's: selection %d-%d", a, c)
	}
	if len(asked) != 2 || asked[0] != "paste" || asked[1] != "selectAll" {
		t.Fatalf("asked about %v", asked)
	}
}

// The editor's context menu cuts, copies, pastes and selects all; an
// app's menu replaces it.
func TestRichTextEditMenu(t *testing.T) {
	doc := NewDocument(NewText("some text"))
	tt, _ := editorTester(t, doc, 500, 300)
	tt.RightClickAt(ui.Point{X: 40, Y: 20})
	if got := tt.Menu(); !slices.Contains(got, "Copy") || !slices.Contains(got, "Paste") || !slices.Contains(got, "Select All") {
		t.Fatalf("the editor's own menu: %q", got)
	}
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	if a, z := doc.Selection(); min(a, z) != 0 || max(a, z) != len("some text") {
		t.Fatalf("Select All selected %d…%d", a, z)
	}
	app, _ := editorTester(t, NewDocument(NewText("some text")), 500, 300, EditorOptions{Menu: func(m *ui.Menu) {
		m.Item("Ask the app")
	}})
	app.RightClickAt(ui.Point{X: 40, Y: 20})
	if got := app.Menu(); len(got) != 1 || got[0] != "Ask the app" {
		t.Fatalf("the app's menu: %q", got)
	}
}

// A read-only editor takes the Edit menu's Copy and Select All, and no
// command that edits.
func TestRichTextReadOnlyEditMenu(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{ReadOnly: true})
	focusEditor(t, tt)
	tt.Command("selectAll")
	if a, z := doc.Selection(); a != 0 || z != 7 {
		t.Fatalf("Select All selected %d-%d", a, z)
	}
	tt.SetClipboard("")
	if !tt.Command("copy") || tt.Clipboard() != "one two" {
		t.Fatalf("Copy copied %q", tt.Clipboard())
	}
	if tt.Command("cut") || tt.Command("bold") || doc.Text().String() != "one two" {
		t.Fatalf("a read-only editor took an edit: %q", doc.Text().String())
	}
}

// A read-only editor asks OnCommand only about the commands it takes
// (copy, selectAll), as its menu turns the others off.
func TestRichTextOnCommandReadOnly(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	var asked []string
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{ReadOnly: true, OnCommand: func(name string) bool {
		asked = append(asked, name)
		return true
	}})
	focusEditor(t, tt)
	doc.SetSelection(0, 3)
	tt.Frame()
	tt.Command("paste")
	tt.Command("cut")
	tt.Command("bold")
	tt.Command("copy")
	if !slices.Equal(asked, []string{"copy"}) {
		t.Errorf("a read-only editor asked about %q", asked)
	}
}
