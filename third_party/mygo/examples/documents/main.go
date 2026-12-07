// Documents is a notes editor of Markdown and text files in native UI,
// built on mygo.NewDocuments: the File menu, a window per note, autosave,
// recovery after a crash, the proxy icon and the edited dot on macOS, and
// notes changed by other apps.
//
//	go run ./examples/documents [file.md…]
package main

import (
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// document is what a note's window does with its document: a
// *mygo.Document[string], or a test's.
type document interface {
	Set(text string)
	Revert() error
	SaveAnyway() error
}

// note is the window of a document: the text its editor shows, and the
// document's state, which the window follows.
type note struct {
	doc   document
	text  *ui.Signal[string]
	state *ui.Signal[mygo.DocumentState]
}

func newNote(doc document, text string, state mygo.DocumentState) *note {
	return &note{doc: doc, text: ui.NewSignal(text), state: ui.NewSignal(state)}
}

var (
	page     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	conflict = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(10), s.Gap(8), s.Background(s.Palette.Warning.Alpha(0.15)))
	grow     = s.Grow(1)
	editor   = s.Of(s.Grow(1), s.Height(0), s.Font("monospace"))
	footer   = s.Of(s.Direction(s.Horizontal), s.Padding(6, 12), s.Gap(12))
	small    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

func (n *note) view() {
	// What is typed goes to the document, which saves it in place.
	ui.Effect(func() { n.doc.Set(n.text.Get()) })
	ui.Column().Style(page).Children(func() {
		ui.Show(func() bool { return n.state.Get().Conflict }, func() {
			ui.Row().Style(conflict).Children(func() {
				ui.Text("Another app changed this note. Save to keep yours, or revert to theirs.").Style(grow)
				ui.Button("Revert").OnClick(func() { go n.doc.Revert() })
				ui.PrimaryButton("Save").OnClick(func() { go n.doc.SaveAnyway() })
			})
		})
		ui.TextArea(n.text).Label("Note").Style(editor).Focus()
		ui.Row().Style(footer).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%d words", len(strings.Fields(n.text.Get()))) }).Style(small, grow)
			ui.Text(func() string {
				switch state := n.state.Get(); {
				case state.Path == "":
					return "Not saved"
				case state.ReadOnly:
					return "Read-only"
				case state.Edited:
					return "Edited"
				}
				return "Saved"
			}).Style(small)
		})
	})
}

func main() {
	mygo.NewDocuments(mygo.DocumentsOptions[string]{
		Types: []mygo.DocumentType{
			{Name: "Markdown Document", Extensions: []string{"md", "markdown"}},
			{Name: "Plain Text", Extensions: []string{"txt"}},
		},
		Read: func(r io.Reader) (string, error) {
			b, err := io.ReadAll(r)
			return string(b), err
		},
		Write: func(w io.Writer, text string) error {
			_, err := io.WriteString(w, text)
			return err
		},
		// Undoing back to what the file has leaves the note unedited.
		Equal: func(a, b string) bool { return a == b },
		Window: func(doc *mygo.Document[string]) *mygo.Window {
			n := newNote(doc, doc.Content(), doc.State())
			win := mygo.NewWindow(mygo.WindowOptions{Width: 640, Height: 480, StateKey: "note", Content: ui.View(n.view)})
			// Reverted, or changed by another app: show the file's text.
			doc.OnReload(func() { win.Update(func() { n.text.Set(doc.Content()) }) })
			doc.OnStateChange(func(s mygo.DocumentState) { win.Update(func() { n.state.Set(s) }) })
			return win
		},
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
