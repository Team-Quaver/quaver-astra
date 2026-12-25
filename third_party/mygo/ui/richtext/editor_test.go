package richtext

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	// MyGo's own strings in the languages the tests show.
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
)

// The tests' clock stands still: typing joins the step of undo typing
// made, however long a test takes.
func init() {
	start := time.Unix(1_000_000, 0)
	clock = func() time.Time { return start }
}

// editorTester shows an editor of doc filling a window of w×h.
func editorTester(t *testing.T, doc *Document, w, h float32, opts ...EditorOptions) (*ui.Tester, *ui.Element) {
	t.Helper()
	var el ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			el = Editor(doc, opts...)
		})
	}, w, h)
	return tt, &el
}

// snapshot writes the Tester's frame to $RICHTEXT_PNG/name.png, to look
// at.
func snapshot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("RICHTEXT_PNG")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// focusEditor gives the editor the focus.
func focusEditor(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
}

func noteText() Text {
	code := Attributes{Code: true}
	return TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "Welcome to Notes"}}},
		Paragraph{Runs: []Run{{Text: "Write with "}, {Text: "bold", Attributes: Attributes{Weight: 700}},
			{Text: ", "}, {Text: "italic", Attributes: Attributes{Italic: true}}, {Text: ", "},
			{Text: "links", Attributes: Attributes{Link: "https://example.com"}}, {Text: " and "}, {Text: "code", Attributes: code}, {Text: "."}}},
		Paragraph{Style: ParagraphStyle{List: Bullets}, Runs: []Run{{Text: "A bullet"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "First"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "Second"}}},
		Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true}, Runs: []Run{{Text: "Done"}}},
		Paragraph{Style: ParagraphStyle{List: Tasks}, Runs: []Run{{Text: "To do"}}},
		Paragraph{Style: ParagraphStyle{Quote: true}, Runs: []Run{{Text: "A quotation, long enough to wrap onto a second line in the editor."}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "func main() {"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "\tprintln(1)"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "}"}}},
		Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "l-"}, Runs: []Run{{Text: "Name\tCount"}}},
		Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "l-"}, Runs: []Run{{Text: "Apples\t3"}}},
		Paragraph{Runs: []Run{{Text: "The end."}}},
	)
}

func TestEditorShows(t *testing.T) {
	doc := NewDocument(noteText())
	tt, _ := editorTester(t, doc, 420, 560)
	tt.SetScale(2)
	snapshot(t, tt, "shows")
	focusEditor(t, tt)
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Type("Hi ")
	if got := doc.Text().String(); !strings.HasPrefix(got, "Hi Welcome") {
		t.Fatalf("text %q", got)
	}
	snapshot(t, tt, "typed")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside bindings, at %v", u)
	}
}

// richTester shows an editor of doc filling a window, focused at the end
// of its text, and counts the edits it reports.
func richTester(t *testing.T, doc *Document) (*ui.Tester, *int) {
	t.Helper()
	changes := new(int)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Editor(doc, EditorOptions{OnChange: func() { *changes++ }})
		})
	}, 500, 400)
	focusEditor(t, tt)
	tt.Key(ui.Cmd, ui.KeyDown)
	return tt, changes
}

func para(s string) Paragraph { return Paragraph{Runs: []Run{{Text: s}}} }

func TestEditorShowsSelection(t *testing.T) {
	doc := NewDocument(noteText())
	tt, _ := editorTester(t, doc, 420, 560)
	tt.SetScale(2)
	focusEditor(t, tt)
	doc.SetSelection(20, 70)
	tt.Frame()
	snapshot(t, tt, "selection")
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	tt.Frame()
	tt.Compose("nihao", 5)
	snapshot(t, tt, "compose")
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }

// A right-click outside the selection puts the caret where it is, before
// the menu is made, and the editor takes the focus; one inside it keeps
// it.
func TestRichTextRightClickMovesCaret(t *testing.T) {
	doc := NewDocument(NewText("first paragraph\nsecond paragraph"))
	seen := -1
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Button("Other")
			Editor(doc, EditorOptions{Menu: func(m *ui.Menu) {
				_, seen = doc.Selection()
				m.EditItems()
			}})
		})
	}, 500, 400)
	doc.SetSelection(32, 32)
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	ed, ok := tt.Find("Rich text")
	if !ok {
		t.Fatal("no editor")
	}
	p := doc.VisibleParagraphs()[0]
	y := ed.Y + p.Top + p.Height/2
	tt.RightClickAt(ui.Point{X: ed.X + 30, Y: y})
	if _, caret := doc.Selection(); caret <= 0 || caret >= len("first paragraph") {
		t.Errorf("caret at %d after a right-click in the first paragraph", caret)
	}
	if _, caret := doc.Selection(); seen != caret {
		t.Errorf("the menu saw the caret at %d, it is at %d", seen, caret)
	}
	if !tt.Focused("Rich text") {
		t.Error("the editor did not take the focus")
	}
	if len(tt.Menu()) == 0 {
		t.Error("no menu")
	}

	tt.Key(0, ui.KeyEscape)
	doc.SetSelection(0, len("first paragraph"))
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ed.X + 30, Y: y})
	if a, z := doc.Selection(); a != 0 || z != len("first paragraph") {
		t.Errorf("a right-click in the selection made it %d…%d", a, z)
	}
}

// An editor the app gives no label is named to assistive technology in the
// window's language, and one it labels keeps its label.
func TestEditorNamedInTheLanguage(t *testing.T) {
	made := 0
	tt := ui.NewTester(func() {
		made++
		Editor(NewDocument(NewText("")), EditorOptions{})
		Editor(NewDocument(NewText("")), EditorOptions{Label: "Notes"})
	}, 400, 300)
	defer tt.SetLocale("")
	for _, x := range []struct{ lang, want string }{
		{"en", "Rich text"}, {"ja", "リッチテキスト"}, {"zh-Hans", "富文本"}, {"en", "Rich text"},
	} {
		tt.SetLocale(x.lang)
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleTextField, x.want); !ok {
			t.Errorf("in %s: no editor named %q", x.lang, x.want)
		}
		if _, ok := tt.AccessByRole(ui.RoleTextField, "Notes"); !ok {
			t.Errorf("in %s: the app's label is gone", x.lang)
		}
	}
	if made != 1 {
		t.Errorf("the view was made %d times, want once", made)
	}
}
