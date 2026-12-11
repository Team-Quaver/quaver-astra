package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A keyed annotation keeps its element when it moves to another line, so an
// input in it keeps its caret.
func TestDiffAnnotationKeyKeepsFocusedInputAcrossLineMove(t *testing.T) {
	old := strings.Repeat("same line\n", 30)
	nw := strings.Replace(old, "same line\n", "changed line\n", 1)
	draft := ui.NewSignal("")
	made := 0
	d := &DiffState{
		Layout:      DiffUnified,
		Old:         NewBuffer(old),
		New:         NewBuffer(nw),
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40, Key: "comment-1"}},
	}
	d.RenderAnnotation = func(DiffAnnotation) {
		made++
		ui.TextInput(draft).AutoFocus().Label("Comment")
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")
	if got := draft.Peek(); got != "Xabc" {
		t.Fatalf("before moving the annotation: draft %q, want %q", got, "Xabc")
	}

	d.Annotations[0].Line = 2
	d.Refresh()
	tt.Frame()
	tt.Frame()
	tt.Type("Y")
	if got := draft.Peek(); got != "XYabc" {
		t.Fatalf("after moving the annotation: draft %q, want %q", got, "XYabc")
	}
	if made != 1 {
		t.Fatalf("RenderAnnotation ran %d times, want 1", made)
	}
}

// Without a Key, an annotation keeps the old identity: moving it to another
// line makes a new element.
func TestDiffAnnotationWithoutKeyRebuildsOnLineMove(t *testing.T) {
	old := strings.Repeat("same line\n", 30)
	nw := strings.Replace(old, "same line\n", "changed line\n", 1)
	draft := ui.NewSignal("")
	made := 0
	d := &DiffState{
		Layout:      DiffUnified,
		Old:         NewBuffer(old),
		New:         NewBuffer(nw),
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40}},
	}
	d.RenderAnnotation = func(DiffAnnotation) {
		made++
		ui.TextInput(draft).AutoFocus().Label("Comment")
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")

	d.Annotations[0].Line = 2
	d.Refresh()
	tt.Frame()
	tt.Frame()
	tt.Type("Y")
	if got := draft.Peek(); got != "XabcY" {
		t.Fatalf("after moving the unkeyed annotation: draft %q, want %q", got, "XabcY")
	}
	if made != 2 {
		t.Fatalf("RenderAnnotation ran %d times, want 2", made)
	}
}

// Resetting both buffers in place is the documented way to replace a diff's
// texts without replacing its DiffState. A keyed annotation keeps its element
// through that reset too.
func TestDiffAnnotationKeySurvivesBufferReset(t *testing.T) {
	old := strings.Repeat("same line\n", 30)
	nw := strings.Replace(old, "same line\n", "changed line\n", 1)
	draft := ui.NewSignal("")
	made := 0
	d := &DiffState{
		Layout:      DiffUnified,
		Old:         NewBuffer(old),
		New:         NewBuffer(nw),
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40, Key: "comment-1"}},
	}
	d.RenderAnnotation = func(DiffAnnotation) {
		made++
		ui.TextInput(draft).AutoFocus().Label("Comment")
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")

	nextOld := "inserted line\n" + old
	nextNew := "inserted line\n" + nw
	d.Old.Reset(nextOld)
	d.New.Reset(nextNew)
	d.Annotations[0].Line = 2
	d.Refresh()
	tt.Frame()
	tt.Frame()
	tt.Type("Y")
	if got := draft.Peek(); got != "XYabc" {
		t.Fatalf("after resetting the buffers: draft %q, want %q", got, "XYabc")
	}
	if made != 1 {
		t.Fatalf("RenderAnnotation ran %d times, want 1", made)
	}
}

// Moving one keyed annotation does not rebuild it or any other keyed
// annotation.
func TestDiffAnnotationKeysRemainIndependent(t *testing.T) {
	old := strings.Repeat("same line\n", 30)
	nw := strings.Replace(old, "same line\n", "changed line\n", 1)
	made := map[string]int{}
	d := &DiffState{
		Layout: DiffUnified,
		Old:    NewBuffer(old),
		New:    NewBuffer(nw),
		Annotations: []DiffAnnotation{
			{Side: DiffNew, Line: 1, Height: 40, Key: "one"},
			{Side: DiffNew, Line: 2, Height: 40, Key: "two"},
		},
	}
	d.RenderAnnotation = func(a DiffAnnotation) {
		key := fmt.Sprint(a.Key)
		made[key]++
		ui.TextInput(ui.NewSignal("")).AutoFocus().Label("Comment " + key)
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	tt.Frame()
	tt.Frame()
	if made["one"] != 1 || made["two"] != 1 {
		t.Fatalf("initial RenderAnnotation counts: %v", made)
	}

	d.Annotations[0].Line = 3
	d.Refresh()
	tt.Frame()
	tt.Frame()
	if made["one"] != 1 || made["two"] != 1 {
		t.Fatalf("RenderAnnotation counts after moving one: %v", made)
	}
}

// Two annotations given the same Key both show, the second keyed by its
// line as one without a key.
func TestDiffAnnotationSameKeyTwice(t *testing.T) {
	old := strings.Repeat("same line\n", 30)
	nw := strings.Replace(old, "same line\n", "changed line\n", 1)
	d := &DiffState{
		Layout: DiffUnified,
		Old:    NewBuffer(old),
		New:    NewBuffer(nw),
		Annotations: []DiffAnnotation{
			{Side: DiffNew, Line: 1, Height: 40, Key: "dup"},
			{Side: DiffNew, Line: 2, Height: 40, Key: "dup"},
		},
	}
	d.RenderAnnotation = func(a DiffAnnotation) { ui.Text(fmt.Sprintf("note on %d", a.Line)) }
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("note on 1") || !tt.HasText("note on 2") {
		t.Fatalf("both annotations of one key: %q", tt.Texts())
	}
}
