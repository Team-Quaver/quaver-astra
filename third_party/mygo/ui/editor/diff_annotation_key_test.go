package editor

import (
	"fmt"
	"slices"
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

// linesChanging returns n lines "line i", line change given text instead
// (none when -1).
func linesChanging(n, change int, text string) string {
	var b strings.Builder
	for i := range n {
		if i == change {
			b.WriteString(text + "\n")
			continue
		}
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// Texts too large to compare on the main thread, reset in place: while
// they are compared again, the last hunks, moved through the resets,
// keep the folds, so a keyed annotation on a line that did not change
// keeps its element and its input its caret (#3438).
func TestDiffAnnotationKeySurvivesLargeBufferReset(t *testing.T) {
	jobs := holdDiffs(t)
	n := diffSyncLines/2 + 1000
	old := linesChanging(n, -1, "")
	nw := linesChanging(n, n/2, "changed")
	draft := ui.NewSignal("")
	made := 0
	d := &DiffState{
		Layout:      DiffUnified,
		Old:         NewBuffer(old),
		New:         NewBuffer(nw),
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: n / 2, Height: 40, Key: "comment-1"}},
	}
	d.RenderAnnotation = func(DiffAnnotation) {
		made++
		ui.TextInput(draft).AutoFocus().Label("Comment")
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 500, 600)
	if len(*jobs) != 1 {
		t.Fatalf("%d comparisons started off the main thread, want 1", len(*jobs))
	}
	(*jobs)[0]()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, ui.KeyHome)
	tt.Type("X")

	// The same old text, and a line far below the annotation changed too.
	nextNew := strings.Replace(nw, fmt.Sprintf("line %d\n", n-10), "also changed\n", 1)
	d.Old.Reset(old)
	d.New.Reset(nextNew)
	d.Refresh()
	tt.Frame()
	tt.Frame()
	if len(*jobs) != 2 || !d.Comparing() {
		t.Fatalf("%d comparisons started, comparing %v, want 2, true", len(*jobs), d.Comparing())
	}
	// Meanwhile the hunks are the last ones moved, which here are already
	// the texts'.
	want := syncHunks(old, nextNew, false)
	if got := d.Hunks(); !slices.Equal(got, want) {
		t.Errorf("hunks while compared %v, want %v", got, want)
	}
	tt.Type("Y")
	(*jobs)[1]()
	tt.Frame()
	tt.Frame()
	tt.Type("Z")
	if got := d.Hunks(); d.Comparing() || !slices.Equal(got, want) {
		t.Fatalf("after the comparison: comparing %v, hunks %v, want %v", d.Comparing(), got, want)
	}
	if got := draft.Peek(); got != "XYZabc" {
		t.Fatalf("after resetting the buffers: draft %q, want %q", got, "XYZabc")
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
