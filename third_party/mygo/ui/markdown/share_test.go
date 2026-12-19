package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// clipboardOf reads what the tester's clipboard holds as text, HTML and
// Markdown.
func clipboardOf(t *testing.T, tt *ui.Tester) (text, html, md string) {
	t.Helper()
	d := tt.ClipboardData()
	read := func(f transfer.Format) string {
		b, err := d.Read(f)
		if err != nil {
			t.Fatalf("no %v on the clipboard: %v", f, err)
		}
		return string(b)
	}
	return read(transfer.Text), read(transfer.HTML), read(transfer.Markdown)
}

// A Selectable container that is no view copies a view sharing its
// selection as the view copies its own, with CopyData (#3236).
func TestContainerCopyData(t *testing.T) {
	const src = "First **bold** paragraph.\n\nSecond paragraph."
	tt := ui.NewTester(func() {
		ui.Column().Selectable().CopyData(CopyData).Children(func() {
			View(src, &Options{ShareSelection: true})
		})
	}, 600, 400)
	tt.Frame()
	r, ok := tt.Find("First bold paragraph.")
	if !ok {
		t.Fatalf("no text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	text, html, md := clipboardOf(t, tt)
	if want := "First bold paragraph.\n\nSecond paragraph."; text != want {
		t.Errorf("text %q, want %q", text, want)
	}
	if md != src {
		t.Errorf("Markdown %q, want %q", md, src)
	}
	if !strings.Contains(html, "<strong>bold</strong>") || !strings.Contains(html, "<p>Second paragraph.</p>") {
		t.Errorf("HTML %q", html)
	}
}

// Views sharing a container's selection, and the app's rows between
// them, copy each as their own, a block apart.
func TestContainerCopyDataMixed(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Selectable().CopyData(CopyData).Children(func() {
			View("A *reply*", &Options{ShareSelection: true})
			ui.Text("Ran a tool")
			View("- one\n- two", &Options{ShareSelection: true})
		})
	}, 600, 400)
	tt.Frame()
	r, ok := tt.Find("A reply")
	if !ok {
		t.Fatalf("no text in %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	text, html, md := clipboardOf(t, tt)
	if want := "A reply\n\nRan a tool\n\none\ntwo"; text != want {
		t.Errorf("text %q, want %q", text, want)
	}
	if want := "A *reply*\n\nRan a tool\n\n- one\n- two"; md != want {
		t.Errorf("Markdown %q, want %q", md, want)
	}
	for _, s := range []string{"<em>reply</em>", "<p>Ran a tool</p>", "<li>one</li>"} {
		if !strings.Contains(html, s) {
			t.Errorf("HTML %q lacks %q", html, s)
		}
	}
	if got := CopyMarkdown(nil); got != "" {
		t.Errorf("CopyMarkdown of nothing %q", got)
	}
}
