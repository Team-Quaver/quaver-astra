package main

import (
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// The note drags out as text, HTML and JSON, the JSON made only when read,
// and a note dropped on the zone replaces the one shown.
func TestDragAndDrop(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(d.view, 640, 580)
	from, ok := tt.Find("Drag this note")
	if !ok {
		t.Fatal("no note to drag")
	}
	tt.Drag(from.Center(), ui.Point{X: from.X + 80, Y: from.Y + 60})
	drag := tt.DataDrag()
	if drag == nil {
		t.Fatal("dragging the note started no drag")
	}
	if got := drag.Data.Formats(); len(got) != 3 {
		t.Errorf("the note drags as %v", got)
	}
	tt.FinishDataDrag(transfer.Result{})

	zone, ok := tt.Find("Drop notes, text, or files here")
	if !ok {
		t.Fatal("no drop zone")
	}
	other := newDemo()
	other.title.Set("Another note")
	other.body.Set("Dropped here.")
	if op := tt.DropData(zone.Center(), other.data(), transfer.Copy); op == transfer.None {
		t.Fatal("the zone took nothing")
	}
	tt.Frame()
	if d.title.Peek() != "Another note" || d.body.Peek() != "Dropped here." || !tt.HasText("Received "+string(noteFormat)) {
		t.Errorf("dropped: %q, %q, texts %q", d.title.Peek(), d.body.Peek(), tt.Texts())
	}
	if other.providers.Peek() != 1 {
		t.Errorf("the dropped note's JSON was made %d times, want 1", other.providers.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
