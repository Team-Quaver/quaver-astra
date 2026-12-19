package editor

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What a diff viewer's annotation makes with bindings goes with the
// annotation, and with the viewer (#3046).
func TestAnnotationBindingsGoWithTheAnnotation(t *testing.T) {
	note := ui.NewSignal(0)
	shown := ui.NewSignal(true)
	textRuns, dynRuns, cleanups := 0, 0, 0
	d := &DiffState{
		Old:         NewBuffer("a\nb\nc\n"),
		New:         NewBuffer("a\nx\nc\n"),
		Layout:      DiffUnified,
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40, Key: "note"}},
		RenderAnnotation: func(DiffAnnotation) {
			ui.Text(func() string { textRuns++; return fmt.Sprint("note ", note.Get()) })
			ui.Dynamic(func() { dynRuns++; ui.Text(fmt.Sprint("dyn ", note.Get())) })
			ui.OnCleanup(func() { cleanups++ })
		},
	}
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			DiffView(d).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, 600, 400)
	tt.Frame()
	if !tt.HasText("note 0") || !tt.HasText("dyn 0") {
		t.Fatalf("annotation not built: %q", tt.Texts())
	}
	note.Set(1)
	tt.Frame()
	if !tt.HasText("note 1") || !tt.HasText("dyn 1") {
		t.Fatalf("annotation not updated: %q", tt.Texts())
	}

	// The annotation goes: what it made goes with it.
	d.Annotations = nil
	d.Refresh()
	tt.Frame()
	if tt.HasText("note 1") {
		t.Fatal("annotation still shown")
	}
	if cleanups != 1 {
		t.Errorf("the annotation's cleanups ran %d time(s) as it went, want 1", cleanups)
	}
	t0, d0 := textRuns, dynRuns
	note.Set(2)
	tt.Frame()
	if textRuns != t0 || dynRuns != d0 {
		t.Errorf("after the annotation went: its Text func ran %d more time(s), its Dynamic %d", textRuns-t0, dynRuns-d0)
	}

	// Back, then the whole viewer goes.
	d.Annotations = []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40, Key: "note"}}
	d.Refresh()
	tt.Frame()
	if !tt.HasText("note 2") {
		t.Fatalf("annotation not built again: %q", tt.Texts())
	}
	shown.Set(false)
	tt.Frame()
	if cleanups != 2 {
		t.Errorf("the annotation's cleanups ran %d time(s) in all once the viewer went, want 2", cleanups)
	}
	t0, d0 = textRuns, dynRuns
	note.Set(3)
	tt.Frame()
	if textRuns != t0 || dynRuns != d0 {
		t.Errorf("after the viewer went: its Text func ran %d more time(s), its Dynamic %d", textRuns-t0, dynRuns-d0)
	}
}

// The code editor's blocks: the same.
func TestBlockBindingsGoWithTheBlock(t *testing.T) {
	note := ui.NewSignal(0)
	runs, cleanups := 0, 0
	st := &State{Buffer: NewBuffer("a\nb\nc\n")}
	st.SetBlocks([]Block{{Line: 1, Content: func(e ui.Element, _ Block) {
		e.Children(func() {
			ui.Text(func() string { runs++; return fmt.Sprint("block ", note.Get()) })
			ui.OnCleanup(func() { cleanups++ })
		})
	}}})
	tt := ui.NewTester(func() {
		View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 600, 400)
	tt.Frame()
	if !tt.HasText("block 0") {
		t.Fatalf("block not built: %q", tt.Texts())
	}
	st.SetBlocks(nil)
	tt.Frame()
	if cleanups != 1 {
		t.Errorf("the block's cleanups ran %d time(s) as it went, want 1", cleanups)
	}
	r0 := runs
	note.Set(1)
	tt.Frame()
	if runs != r0 {
		t.Errorf("after the block went: its Text func ran %d more time(s)", runs-r0)
	}
}
