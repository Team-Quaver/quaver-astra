package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The app runs without a window: typing in a file marks it unsaved in
// the sidebar and moves the status bar's caret, and its changes show in
// the diff, split and unified.
func TestCodeEditor(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("server.go") || !tt.HasText("Ln 1, Col 1") {
		t.Fatalf("the app shows %q", tt.Texts())
	}
	f := a.current()
	tt.Type("// hello\n")
	if !tt.HasText("server.go •") {
		t.Fatalf("an edited file is not marked in the sidebar: %q", tt.Texts())
	}
	if !tt.HasText("Ln 2, Col 1") || !tt.HasText("+1 −0") {
		t.Fatalf("the status bar shows %q", tt.Texts())
	}
	if !strings.HasPrefix(f.editor.Buffer.String(), "// hello\n") {
		t.Fatalf("typed %q", f.editor.Buffer.String()[:20])
	}
	// The changes, side by side, then unified.
	if err := tt.Click("Changes"); err != nil {
		t.Fatal(err)
	}
	if f.diff.Layout != 0 || len(f.diff.Hunks()) != 1 {
		t.Fatalf("the diff's layout %v, hunks %v", f.diff.Layout, f.diff.Hunks())
	}
	if err := tt.Click("Unified"); err != nil {
		t.Fatal(err)
	}
	if f.diff.Layout != 1 {
		t.Fatalf("the diff's layout %v, want unified", f.diff.Layout)
	}
	// Soft wrap reaches every file's editor and diff.
	a.wrap.Set(true)
	tt.Frame()
	for _, f := range a.files {
		if !f.editor.SoftWrap || !f.diff.Wrap {
			t.Fatalf("%s does not wrap", f.name)
		}
	}
	// A file without changes says so.
	if err := tt.Click("App.tsx"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("No changes") {
		t.Fatalf("an unchanged file's diff shows %q", tt.Texts())
	}
}

// Markdown's live preview hides the marks off the caret's lines.
func TestCodeEditorPreview(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1200, 800)
	if err := tt.Click("README.md"); err != nil {
		t.Fatal(err)
	}
	f := a.current()
	if !isMarkdown(f) || !tt.HasText("Live preview") {
		t.Fatalf("README.md shows %q", tt.Texts())
	}
	a.preview.Set(true)
	tt.Frame()
	if len(f.editor.Replacements()) == 0 {
		t.Fatal("the live preview replaced no marks")
	}
	a.preview.Set(false)
	tt.Frame()
	if n := len(f.editor.Replacements()); n != 0 {
		t.Fatalf("with the preview off, %d replacements stay", n)
	}
}
