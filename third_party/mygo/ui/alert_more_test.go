package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// alertTester shows an alert of buttons while open, appending the index
// of the button chosen to got.
func alertTester(open *Signal[bool], got *[]int, title, message string, w float32, buttons ...AlertButton) *Tester {
	bs := slices.Clone(buttons)
	for i := range bs {
		bs[i].OnClick = func() { *got = append(*got, i) }
	}
	return NewTester(func() { AlertDialog(open, title, message, bs...) }, w, 400)
}

// TestAlertDialogDestructive: the default is the last button that is not
// destructive, in the accent's text color, with the focus, which Enter
// clicks; destructive ones are in the theme's Danger. With only
// destructive buttons none is the default: Enter clicks none, the alert
// holds the focus without a ring, out of Tab's way, and Escape closes it.
func TestAlertDialogDestructive(t *testing.T) {
	open, got := NewSignal(true), []int{}
	tt := alertTester(open, &got, "Delete Notes?", "You can't undo this.", 500,
		AlertButton{Label: "Cancel"}, AlertButton{Label: "Delete", Destructive: true})
	th := tt.e.themeOf(tt.e.root)
	color := func(s string) style.Color { return th.Resolve(tt.e.textStyleOf(tt.find(s)).color) }
	if !tt.Focused("Cancel") {
		t.Fatal("the default is not the button that is not destructive")
	}
	if c := color("Delete"); !sameRGB(c, th.Danger) {
		t.Errorf("Delete in %v, not the theme's Danger %v", c, th.Danger)
	}
	if c := color("Cancel"); !sameRGB(c, th.AccentText) {
		t.Errorf("Cancel in %v, not the default's AccentText %v", c, th.AccentText)
	}
	tt.Key(0, KeyEnter)
	if open.Peek() || !slices.Equal(got, []int{0}) {
		t.Fatalf("Enter: open %v, chose %v; want Cancel", open.Peek(), got)
	}
	open.Set(true)
	got = nil
	tt.Frame()
	tt.Click("Delete")
	if open.Peek() || !slices.Equal(got, []int{1}) {
		t.Fatalf("a click on Delete: open %v, chose %v", open.Peek(), got)
	}
	// Enter clicks Delete once Tab has moved the focus to it.
	open.Set(true)
	got = nil
	tt.Frame()
	tt.Key(0, KeyTab)
	if !tt.Focused("Delete") {
		t.Fatal("Tab did not move the focus to Delete")
	}
	tt.Key(0, KeyEnter)
	if open.Peek() || !slices.Equal(got, []int{1}) {
		t.Fatalf("Enter on the focused Delete: open %v, chose %v", open.Peek(), got)
	}

	// Between two buttons that are not, the default is the last of them,
	// Keep, past Delete.
	open.Set(true)
	got = nil
	tt = alertTester(open, &got, "Delete Notes?", "You can't undo this.", 500,
		AlertButton{Label: "Cancel"}, AlertButton{Label: "Delete", Destructive: true}, AlertButton{Label: "Keep"})
	if !tt.Focused("Keep") {
		t.Fatal("the default is not Keep, the last button that is not destructive")
	}
	for _, b := range []struct {
		label string
		want  style.Color
	}{{"Cancel", th.Text}, {"Delete", th.Danger}, {"Keep", th.AccentText}} {
		if c := color(b.label); !sameRGB(c, b.want) {
			t.Errorf("%s in %v, want %v", b.label, c, b.want)
		}
	}
	tt.Key(0, KeyEnter)
	if open.Peek() || !slices.Equal(got, []int{2}) {
		t.Fatalf("Enter with Keep the default: open %v, chose %v", open.Peek(), got)
	}

	// With only destructive buttons, none is the default, and Enter
	// clicks none: the alert holds the focus, without a ring, and Tab
	// goes among the buttons alone.
	open.Set(true)
	got = nil
	tt = alertTester(open, &got, "Delete Notes?", "You can't undo this.", 500,
		AlertButton{Label: "Erase", Destructive: true}, AlertButton{Label: "Erase All", Destructive: true})
	panel := accessNode(t, tt.accessTree(), platform.RoleAlertDialog, "Delete Notes?")
	if tt.accessTree().Focus != panel.ID {
		t.Fatal("the focus is not on the alert")
	}
	if x := tt.e.x(tt.e.focused); tt.e.focusVisible && (x.more.ring == nil || !x.more.ring.hide) {
		t.Error("the alert holding the focus shows a focus ring")
	}
	tt.Key(0, KeyEnter)
	if !open.Peek() || len(got) != 0 {
		t.Fatalf("Enter with no default: open %v, chose %v", open.Peek(), got)
	}
	for range 4 {
		tt.Key(0, KeyTab)
		if tt.accessTree().Focus == panel.ID {
			t.Fatal("Tab stops on the alert")
		}
	}
	tt.Key(0, KeyEscape)
	if open.Peek() || len(got) != 0 {
		t.Errorf("Escape: open %v, chose %v", open.Peek(), got)
	}
}

// TestAlertDialogEscape: Escape closes an alert choosing no button,
// whatever its buttons are called.
func TestAlertDialogEscape(t *testing.T) {
	for _, labels := range [][]string{{"取消", "删除"}, {"Not Now", "Delete"}, {"OK"}} {
		var buttons []AlertButton
		for _, l := range labels {
			buttons = append(buttons, AlertButton{Label: l})
		}
		open, got := NewSignal(true), []int{}
		tt := alertTester(open, &got, "Delete Notes?", "", 500, buttons...)
		tt.Key(0, KeyEscape)
		if open.Peek() || len(got) != 0 {
			t.Errorf("%q: Escape left it open %v, chose %v", labels, open.Peek(), got)
		}
	}
}

// alertLayout returns where an alert in a window w wide shows, and its
// buttons.
func alertLayout(t *testing.T, w float32, title, message string, labels ...string) (panel Rect, boxes []Rect) {
	t.Helper()
	var buttons []AlertButton
	for _, l := range labels {
		buttons = append(buttons, AlertButton{Label: l})
	}
	var got []int
	tt := alertTester(NewSignal(true), &got, title, message, w, buttons...)
	panel = rectOf(accessNode(t, tt.accessTree(), platform.RoleAlertDialog, title).Bounds)
	for _, l := range labels {
		boxes = append(boxes, rectOf(accessNode(t, tt.accessTree(), platform.RoleButton, l).Bounds))
	}
	return panel, boxes
}

func rectOf(r platform.RectF) Rect {
	return Rect{float32(r.X), float32(r.Y), float32(r.W), float32(r.H)}
}

// TestAlertDialogFitsButtons: an alert's buttons stay inside it, however
// many and however long: on one line where the window has room, its text
// wrapping to that width; wrapping in a narrow window, the alert keeping
// inside it.
func TestAlertDialogFitsButtons(t *testing.T) {
	inside := func(t *testing.T, panel Rect, boxes []Rect) {
		t.Helper()
		for i, b := range boxes {
			if b.X < panel.X || b.X+b.W > panel.X+panel.W || b.Y+b.H > panel.Y+panel.H {
				t.Errorf("button %d at %+v sticks out of the alert at %+v", i, b, panel)
			}
		}
	}
	labels := []string{"Cancel", "Shut Them Down", "Keep Running"}
	const long = "One message long enough that it wraps onto lines of its own in the alert rather than widening it to the whole window."

	// There is room: one line of buttons.
	panel, boxes := alertLayout(t, 900, "Quit OpenVM?", long, labels...)
	inside(t, panel, boxes)
	if boxes[0].Y+boxes[0].H <= boxes[2].Y {
		t.Errorf("the buttons wrapped with room to spare: %+v in %+v", boxes, panel)
	}
	if boxes[2].X+boxes[2].W <= boxes[1].X {
		t.Errorf("buttons out of order: %+v", boxes)
	}
	// The message wraps: it does not make the alert as wide as it is long.
	if panel.W > 600 {
		t.Errorf("the alert is %v wide: the text widened it", panel.W)
	}

	// Two short buttons.
	short, boxes := alertLayout(t, 900, "Delete Notes?", long, "Cancel", "Delete")
	inside(t, short, boxes)

	// A narrow window: the alert keeps inside it, the buttons wrap.
	panel, boxes = alertLayout(t, 300, "Quit OpenVM?", long, labels...)
	inside(t, panel, boxes)
	if panel.X < 0 || panel.X+panel.W > 300 {
		t.Errorf("the alert at %+v sticks out of the window", panel)
	}
	if boxes[0].Y+boxes[0].H > boxes[2].Y {
		t.Errorf("the buttons did not wrap: %+v", boxes)
	}

	// A label longer than the window lets the alert have: the button keeps
	// inside it.
	panel, boxes = alertLayout(t, 200, "Quit?", "", "Cancel", "A label too long to fit in a window as narrow as this one")
	inside(t, panel, boxes)
	if panel.X < 0 || panel.X+panel.W > 200 {
		t.Errorf("the alert at %+v sticks out of the window", panel)
	}
}

// TestAlertDialogKeepOpen: an app can keep an alert open as Escape closes
// it, as one asking for an update it requires: it opens again with the
// focus on its button, which Enter clicks.
func TestAlertDialogKeepOpen(t *testing.T) {
	open, chosen := NewSignal(true), -1
	tt := NewTester(func() {
		AlertDialog(open, "Update required", "", AlertButton{Label: "Restart", OnClick: func() { chosen = 0 }})
		Watch(open.Get, func(now, _ bool) {
			if !now && chosen < 0 {
				open.Set(true)
			}
		})
	}, 500, 400)
	tt.Key(0, KeyEscape)
	tt.Frame()
	if !open.Peek() || !tt.Focused("Restart") {
		t.Fatalf("Escape: open %v, the focus on Restart %v", open.Peek(), tt.Focused("Restart"))
	}
	tt.Key(0, KeyEnter)
	tt.Frame()
	if open.Peek() || chosen != 0 {
		t.Errorf("Enter: open %v, chose %d", open.Peek(), chosen)
	}
}

// TestAlertDialogTakesEscape: an open alert takes Escape, which closes
// it; with nothing open, Escape goes on to the window.
func TestAlertDialogTakesEscape(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		AlertDialog(open, "Delete Notes?", "", AlertButton{Label: "OK"})
	}, 500, 400)
	if !tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEscape)}) {
		t.Error("an open alert did not take Escape")
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(KeyEscape)})
	tt.Frame()
	if open.Peek() {
		t.Fatal("Escape left the alert open")
	}
	if tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEscape)}) {
		t.Error("Escape taken with nothing open to close")
	}
}

// TestToastAction: a toast with an action shows it; assistive technology
// reads the toast and reaches its button; the pointer resting on it stops
// its time; the action runs and closes it.
func TestToastAction(t *testing.T) {
	notes, undone := NewSignal(3), 0
	tt := NewTester(func() {
		c := Current()
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			Text(func() string { return []string{"0 notes", "1 note", "2 notes", "3 notes"}[notes.Get()] })
			Button("Delete").OnClick(func() {
				notes.Set(notes.Peek() - 1)
				c.ToastAction("Note deleted", "Undo", func() {
					notes.Set(notes.Peek() + 1)
					undone++
				})
			})
		})
	}, 400, 300)
	tt.Click("Delete")
	if notes.Peek() != 2 || !tt.HasText("Note deleted") || !tt.HasText("Undo") {
		t.Fatalf("after Delete: %d notes, %q", notes.Peek(), tt.Texts())
	}
	accessNode(t, tt.accessTree(), platform.RoleStatus, "Note deleted")
	accessNode(t, tt.accessTree(), platform.RoleButton, "Undo")
	tt.MoveTo(box(t, tt, "Note deleted").Center())
	tt.Advance(time.Minute)
	if !tt.HasText("Note deleted") {
		t.Error("the pointer on the toast did not stop its time")
	}
	tt.Click("Undo")
	if notes.Peek() != 3 || undone != 1 || tt.HasText("Note deleted") || !tt.HasText("3 notes") {
		t.Errorf("after Undo: %d notes, %d undone, %q", notes.Peek(), undone, tt.Texts())
	}
}
