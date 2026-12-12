package editor

import (
	"testing"

	"github.com/egoist/mygo/internal/l10n"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

// The Edit menu's commands reach the focused editor, as the menu bar
// sends them, and say whether they act for the menu's items.
func TestCodeEditorEditMenu(t *testing.T) {
	ct := newEditorTest(t, "", "[one] two")
	if !ct.tt.Command("cut") {
		t.Fatal("the editor took no Edit command")
	}
	ct.want("| two")
	if !ct.tt.Command("paste") {
		t.Fatal("paste was not taken")
	}
	ct.want("one| two")
	if !ct.tt.Command("undo") {
		t.Fatal("undo was not taken")
	}
	ct.want("| two")
	ct.tt.Command("selectAll")
	ct.want("[ two]")
	ct.tt.SetClipboard("")
	ct.tt.Command("copy")
	if got := ct.tt.Clipboard(); got != " two" {
		t.Fatalf("copied %q", got)
	}
	ed := ct.st.ed
	if !ed.Command("redo", false) {
		t.Fatal("redo is not enabled after an undo")
	}
	if ed.Command("bold", false) || ed.Command("bold", true) {
		t.Fatal("the editor took a command it has none of")
	}
}

// A read-only editor copies and selects, and enables nothing that edits.
func TestCodeEditorEditMenuReadOnly(t *testing.T) {
	ct := newEditorTest(t, "", "[one] two")
	ct.st.ReadOnly = true
	ct.tt.Frame()
	ed := ct.st.ed
	for name, want := range map[string]bool{"copy": true, "selectAll": true, "cut": false, "paste": false, "delete": false, "undo": false} {
		if got := ed.Command(name, false); got != want {
			t.Errorf("%s enabled %v, want %v", name, got, want)
		}
	}
	// Through the menu bar, as the focused element's.
	ct.tt.SetClipboard("")
	if !ct.tt.Command("copy") || ct.tt.Clipboard() != "one" {
		t.Fatalf("the menu's Copy copied %q", ct.tt.Clipboard())
	}
}

// The editor speaks the window's language, as its labels and its find
// bar say it, not English always.
func TestCodeEditorLocale(t *testing.T) {
	st := &State{Buffer: NewBuffer("x")}
	shown := ui.NewSignal(false)
	tt := newTester(func() {
		ui.Show(shown, func() { View(st) })
	}, 400, 300)
	tt.SetLocale("zh-Hans")
	defer tt.SetLocale("")
	shown.Set(true)
	tt.Frame()
	if got, want := st.ed.texts.CodeEditor(), l10n.In("zh-Hans").CodeEditor(); got != want || got == l10n.In("").CodeEditor() {
		t.Fatalf("the editor says %q, not %q", got, want)
	}
}
