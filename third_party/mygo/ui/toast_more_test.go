package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestToastActionAgain: an action that shows its toast again, as a retry
// that failed, shows it.
func TestToastActionAgain(t *testing.T) {
	var c *Context
	tries := 0
	var save func()
	save = func() {
		if tries++; tries < 3 {
			c.ToastAction("Could not save", "Retry", save)
		}
	}
	tt := NewTester(func() { c = Current() }, 400, 300)
	handle(save)
	tt.Frame()
	tt.Click("Retry")
	tt.Frame()
	if tries != 2 || !tt.HasText("Could not save") {
		t.Fatalf("after a retry that failed: %d tries, texts %q", tries, shownTexts(tt))
	}
	tt.Click("Retry")
	tt.Frame()
	if tries != 3 || tt.HasText("Could not save") {
		t.Errorf("after one that did not: %d tries, texts %q", tries, shownTexts(tt))
	}
}

// TestToastAfterDialog: a toast shown as a dialog closes, or later, goes
// after its time: the pointer that pressed the dialog's button is not on
// it.
func TestToastAfterDialog(t *testing.T) {
	for _, later := range []bool{false, true} {
		open := NewSignal(true)
		var c *Context
		tt := NewTester(func() {
			c = Current()
			AlertDialog(open, "Remove “python”?", "", AlertButton{Label: "Cancel"},
				AlertButton{Label: "Remove", Destructive: true, OnClick: func() {
					if !later {
						c.Toast("Removed python")
					}
				}})
		}, 400, 300)
		if err := tt.Click("Remove"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(100 * time.Millisecond)
		if later {
			tt.Advance(time.Second)
			handle(func() { c.Toast("Removed python") })
			tt.Advance(100 * time.Millisecond)
		}
		if !tt.HasText("Removed python") {
			t.Fatalf("later %v: no toast: %q", later, shownTexts(tt))
		}
		if box(t, tt, "Removed python").Contains(tt.e.pointer) {
			t.Fatalf("later %v: the pointer is on the toast", later)
		}
		tt.Advance(toastTimeout + time.Second)
		if tt.HasText("Removed python") {
			t.Errorf("later %v: the toast stays after its time, its time stopped as if the pointer rested on it", later)
		}
	}
}

// TestToastDescription: a toast shows its title and its description,
// which assistive technology reads out.
func TestToastDescription(t *testing.T) {
	var c *Context
	tt := NewTester(func() { c = Current() }, 400, 300)
	tt.UseScreenReader()
	handle(func() { c.AddToast(Toast{Title: "Upload failed", Description: "The server is not reachable."}) })
	tt.Frame()
	if !tt.HasText("Upload failed") || !tt.HasText("The server is not reachable.") {
		t.Errorf("texts %q", shownTexts(tt))
	}
	if a := tt.Announcements(); !slices.Equal(a, []string{"Upload failed. The server is not reachable."}) {
		t.Errorf("announcements %q", a)
	}
}

// TestToastExits: the last toast of a ToastViewportBase goes with its
// Exit.
func TestToastExits(t *testing.T) {
	var c *Context
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		c = Current()
		ToastViewportBase(func(v Element) {
			v.Style(style.Width(style.Fill), style.Height(style.Fill))
		}, func(t ToastParts) {
			t.Root.Style(style.Width(100), style.Height(40), style.Background(red),
				Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
				style.Exit(style.Y(40)))
		})
	}, 200, 100)
	reddish := func() bool {
		px := tt.Image().RGBAAt(50, 30)
		return px.R > 200 && px.G < 100
	}
	var id string
	handle(func() { id = c.AddToast(Toast{Title: "Saved"}) })
	tt.Advance(16 * time.Millisecond)
	if !reddish() {
		t.Fatal("the toast does not show")
	}
	handle(func() { c.CloseToast(id) })
	tt.Advance(16 * time.Millisecond)
	if !reddish() {
		t.Error("the last toast went without its exit")
	}
	tt.Advance(300 * time.Millisecond)
	if reddish() {
		t.Error("the toast stays after its exit")
	}
}

// TestToastInBackground: a toast's time runs while the window is in the
// background; the pointer resting on it stops it there too, the keyboard
// focus in it only while the window has the focus.
func TestToastInBackground(t *testing.T) {
	var c *Context
	var closed []string
	tt := NewTester(func() {
		c = Current()
		Button("Elsewhere")
	}, 400, 300)
	tt.SetFocused(false)
	handle(func() {
		c.AddToast(Toast{Title: "Downloaded", OnClose: func() { closed = append(closed, "Downloaded") }})
		c.AddToast(Toast{Title: "Saved", Timeout: -1})
	})
	tt.Frame()
	tt.Advance(time.Minute)
	if tt.HasText("Downloaded") || !slices.Equal(closed, []string{"Downloaded"}) {
		t.Fatalf("a minute in the background: texts %q, closed %v", shownTexts(tt), closed)
	}
	if !tt.HasText("Saved") {
		t.Fatalf("a toast shown until closed: texts %q", shownTexts(tt))
	}
	handle(func() { c.CloseToast("") })
	tt.Frame()
	// The pointer resting on it stops it in the background.
	handle(func() { c.AddToast(Toast{Title: "Restarted"}) })
	tt.Frame()
	tt.MoveTo(box(t, tt, "Restarted").Center())
	tt.Advance(time.Minute)
	if !tt.HasText("Restarted") {
		t.Fatal("the pointer on the toast did not stop its time in the background")
	}
	tt.MoveTo(Point{399, 1})
	tt.Advance(toastTimeout + time.Second)
	if tt.HasText("Restarted") {
		t.Fatalf("the toast stays after its time: %q", shownTexts(tt))
	}
	// The keyboard focus in it stops it while the window has the focus,
	// and not once the window is in the background.
	tt.SetFocused(true)
	handle(func() { c.AddToast(Toast{Title: "Updated", Action: "Restart"}) })
	tt.Frame()
	for range 4 {
		if tt.Focused("Restart") {
			break
		}
		tt.Key(0, KeyTab)
	}
	if !tt.Focused("Restart") {
		t.Fatal("Tab does not reach the toast")
	}
	tt.Advance(time.Minute)
	if !tt.HasText("Updated") {
		t.Fatal("the keyboard focus in the toast did not stop its time")
	}
	tt.SetFocused(false)
	tt.Advance(2*toastTimeout + time.Second)
	if tt.HasText("Updated") {
		t.Fatalf("the keyboard focus held the toast in the background: %q", shownTexts(tt))
	}
}

// TestToastManager: the newest three toasts show, oldest first; adding
// one with the ID of a toast showing changes it where it is, its time
// anew; closing one shows the one waiting; one with a negative Timeout
// stays; the pointer resting on them stops their time.
func TestToastManager(t *testing.T) {
	var c *Context
	tt := NewTester(func() {
		c = Current()
		ToastViewportBase(func(v Element) {
			v.Style(style.Gap(4)).Label("toasts")
		}, func(t ToastParts) {
			t.Root.Style(style.Padding(4))
			Text(t.Title)
		})
	}, 400, 300)
	shown := func() []string { return shownTexts(tt) }
	ids := map[string]string{}
	handle(func() {
		for _, s := range []string{"A", "B", "C", "D"} {
			ids[s] = c.AddToast(Toast{Title: s})
		}
	})
	tt.Frame()
	if got := shown(); !slices.Equal(got, []string{"B", "C", "D"}) {
		t.Errorf("four toasts show %q", got)
	}
	if ids["A"] == ids["B"] || ids["A"] == "" {
		t.Errorf("ids %v", ids)
	}
	// Adding one with the ID of a toast showing changes it, where it is,
	// its time anew.
	tt.Advance(time.Second)
	handle(func() { c.AddToast(Toast{ID: ids["C"], Title: "C2"}) })
	tt.Frame()
	if got := shown(); !slices.Equal(got, []string{"B", "C2", "D"}) {
		t.Errorf("after changing C: %q", got)
	}
	tt.Advance(toastTimeout - 500*time.Millisecond)
	if got := shown(); !slices.Contains(got, "C2") || slices.Contains(got, "B") {
		t.Errorf("C2 shows with its time anew, the others go: %q", got)
	}
	handle(func() { c.CloseToast("") })
	tt.Frame()
	handle(func() {
		for _, s := range []string{"A", "B", "C", "D"} {
			ids[s] = c.AddToast(Toast{Title: s})
		}
	})
	tt.Frame()
	handle(func() { c.CloseToast(ids["D"]) })
	tt.Frame()
	if got := shown(); !slices.Equal(got, []string{"A", "B", "C"}) {
		t.Errorf("after closing D: %q", got)
	}
	handle(func() { c.CloseToast("") })
	tt.Frame()
	if got := shown(); len(got) != 0 {
		t.Errorf("after closing them all: %q", got)
	}
	// One with a negative Timeout stays.
	handle(func() { c.AddToast(Toast{Title: "Uploading", Timeout: -1}) })
	tt.Advance(time.Hour)
	if got := shown(); !slices.Equal(got, []string{"Uploading"}) {
		t.Errorf("a toast without end: %q", got)
	}
	handle(func() { c.CloseToast("") })
	// Their time stops while the pointer rests on them.
	handle(func() { c.AddToast(Toast{Title: "Saved"}) })
	tt.Frame()
	r := box(t, tt, "Saved")
	tt.MoveTo(Point{r.X + 1, r.Y + 1})
	tt.Advance(time.Minute)
	if got := shown(); !slices.Equal(got, []string{"Saved"}) {
		t.Fatalf("the pointer on the toast did not stop its time: %q", got)
	}
	tt.MoveTo(Point{399, 299})
	tt.Advance(toastTimeout + time.Second)
	if got := shown(); len(got) != 0 {
		t.Errorf("the toast stays after its time: %q", got)
	}
}
