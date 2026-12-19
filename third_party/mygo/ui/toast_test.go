package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestToast(t *testing.T) {
	var ctx *Context
	undone := 0
	closed := 0
	tt := NewTester(func() {
		c := cur()
		ctx = c
		Button("Save").OnClick(func() { c.Toast("Saved") })
	}, 400, 300)
	tt.Click("Save")
	if !tt.HasText("Saved") {
		t.Fatalf("no toast: %q", tt.Texts())
	}
	if r := box(t, tt, "Saved"); r.Y < 200 {
		t.Errorf("the toast at %v is not near the bottom", r)
	}
	tt.Advance(3 * time.Second)
	// Shown anew, its time starts again.
	tt.Click("Save")
	tt.Advance(3 * time.Second)
	if !tt.HasText("Saved") {
		t.Error("a toast shown anew went with its first time")
	}
	tt.Advance(2 * time.Second)
	if tt.HasText("Saved") {
		t.Error("the toast stays after its time")
	}
	// The newest three show.
	for _, s := range []string{"one", "two", "three", "four"} {
		ctx.AddToast(Toast{Title: s, OnClose: func() { closed++ }})
	}
	tt.Frame()
	if tt.HasText("one") || !tt.HasText("two") || !tt.HasText("four") {
		t.Errorf("texts %q, want the newest three", tt.Texts())
	}
	// The pointer on them stops their time.
	tt.Hover("four")
	tt.Advance(10 * time.Second)
	if !tt.HasText("four") {
		t.Error("the toasts went while the pointer rested on them")
	}
	tt.MoveTo(Point{5, 5})
	tt.Advance(5 * time.Second)
	if tt.HasText("four") || closed != 4 {
		t.Errorf("texts %q, %d closed", tt.Texts(), closed)
	}
	// An action runs and closes it.
	ctx.ToastAction("Deleted", "Undo", func() { undone++ })
	tt.Frame()
	tt.Click("Undo")
	if undone != 1 || tt.HasText("Deleted") {
		t.Errorf("undone %d, texts %q", undone, tt.Texts())
	}
	// A press beside the toasts goes to the view.
	saved := 0
	_ = saved
	id := ctx.AddToast(Toast{Title: "Uploading", Timeout: -1})
	tt.Advance(time.Minute)
	if !tt.HasText("Uploading") {
		t.Error("a toast showing until closed went")
	}
	ctx.CloseToast(id)
	tt.Frame()
	if slices.Contains(tt.Texts(), "Uploading") {
		t.Error("CloseToast left it")
	}
}

func TestToastLetsThePointerThrough(t *testing.T) {
	clicks := 0
	var ctx *Context
	tt := NewTester(func() {
		c := cur()
		ctx = c
		Column().Style(style.Height(style.Fill), style.Justify(style.End)).Children(func() {
			Button("Corner").Style(style.AlignSelf(style.Start)).OnClick(func() { clicks++ })
		})
	}, 400, 300)
	ctx.Toast("Hello")
	tt.Frame()
	tt.Click("Corner")
	if clicks != 1 {
		t.Error("the toasts' layer took a press beside them")
	}
}

// TestToastAnnounced: a toast is read out by screen readers, once, and
// Context.Announce reads out what the app says.
func TestToastAnnounced(t *testing.T) {
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Button("Save")
	}, 400, 300)
	tt.UseScreenReader()
	handle(func() { c.AddToast(Toast{Title: "Saved", Description: "3 files"}) })
	tt.Frame()
	tt.Frame()
	if got := tt.Announcements(); !slices.Equal(got, []string{"Saved. 3 files"}) {
		t.Errorf("announced %q", got)
	}
	handle(func() { c.Announce("Exported") })
	tt.Frame()
	if got := tt.Announcements(); !slices.Equal(got, []string{"Exported"}) {
		t.Errorf("announced %q", got)
	}
}
