package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// testRecorder records a short run on the Tester's clock.
func testRecorder(out *strings.Builder) *recorder {
	return &recorder{warmup: 3, frames: 5, out: out}
}

// run runs a scene headlessly to the end of its recorder's run, and
// returns what a step of it costs, once warm.
func run(t *testing.T, name string, scene func(*recorder) func()) ui.Stats {
	t.Helper()
	var out strings.Builder
	rec := testRecorder(&out)
	rec.now = func() time.Time { return time.Unix(0, 0).Add(time.Duration(rec.seen) * 16 * time.Millisecond) }
	tt := ui.NewTester(scene(rec), 800, 600)
	var step ui.Stats
	for i := 0; i < 20 && !strings.Contains(out.String(), "done"); i++ {
		before := tt.Stats()
		// One frame, 16 ms on: a step of the scene.
		tt.Frame()
		if i == 4 {
			after := tt.Stats()
			step = ui.Stats{Made: after.Made - before.Made, Measured: after.Measured - before.Measured,
				Shaped: after.Shaped - before.Shaped, Painted: after.Painted - before.Painted, Moved: after.Moved - before.Moved,
				Bindings: after.Bindings - before.Bindings}
		}
	}
	got := out.String()
	if !strings.HasPrefix(got, "start\n") || !strings.Contains(got, `done {"frames":5,`) {
		t.Fatalf("%s: the recorder said %q", name, got)
	}
	// The run is over: no more frames.
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Errorf("%s: frames go on after the run", name)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("%s: signals read once, outside any binding, at %v", name, u)
	}
	t.Logf("%s: a step %+v", name, step)
	return step
}

// The scenes run headlessly, as benchmarks/run drives them, each frame
// costing what its change needs.
func TestScenes(t *testing.T) {
	list := run(t, "list", list)
	// Scrolling 8 DIPs moves the rows, which replay what they painted, and
	// brings a row of 40 into view now and then.
	if list.Moved == 0 || list.Made > 12 || list.Bindings != 0 {
		t.Errorf("a step of the list moved %d rows, made %d nodes and ran %d bindings", list.Moved, list.Made, list.Bindings)
	}
	grid := run(t, "grid", grid)
	// A cell's memo, its text and its style; nothing made.
	if grid.Made != 0 || grid.Bindings > 3*600 {
		t.Errorf("a step of the grid made %d nodes and ran %d bindings", grid.Made, grid.Bindings)
	}
	doc := run(t, "document", func(r *recorder) func() { return document(r, paragraphs()) })
	// The column's width: its paragraphs break their lines anew, shaped once.
	if doc.Made != 0 || doc.Bindings != 1 || doc.Shaped > 40 {
		t.Errorf("a step of the document made %d nodes, ran %d bindings and shaped %d texts", doc.Made, doc.Bindings, doc.Shaped)
	}
}

func TestCounter(t *testing.T) {
	tt := ui.NewTester(counter, 360, 260)
	tt.Click("Increment")
	tt.Click("Increment")
	tt.Click("Decrement")
	if !tt.HasText("1") {
		t.Errorf("texts %q", tt.Texts())
	}
	if tt.FrameRequested() {
		t.Error("the counter asks for frames at rest")
	}
}
