package ui

import "testing"

// TestDialogRefusesDismissal checks that an app setting a dialog's or a
// popover's open back to true as Escape or a press outside set it to
// false keeps it as it was: its content not made anew, its state and the
// focus kept (#3149). It closes once the app lets it.
func TestDialogRefusesDismissal(t *testing.T) {
	kinds := []struct {
		name string
		mk   func(open *Signal[bool], content func())
	}{
		{"Dialog", func(open *Signal[bool], content func()) {
			Dialog(open, func(Element) { content() })
		}},
		{"DialogBase", func(open *Signal[bool], content func()) {
			DialogBase(open, func(_, panel Element) {
				panel.Style(dialogStyle(dialogLeast))
				content()
			})
		}},
	}
	for _, k := range kinds {
		// The app's Watch made before the dialog, or after it.
		for _, after := range []bool{false, true} {
			name := k.name + "/WatchBefore"
			if after {
				name = k.name + "/WatchAfter"
			}
			t.Run(name, func(t *testing.T) { refuseDismissal(t, k.mk, after) })
		}
	}
}

func refuseDismissal(t *testing.T, mk func(open *Signal[bool], content func()), after bool) {
	open, busy := NewSignal(true), NewSignal(true)
	builds, refused := 0, 0
	var draft *Signal[string]
	tt := NewTester(func() {
		refuse := func() {
			Watch(open.Get, func(on, _ bool) {
				if !on && busy.Peek() {
					refused++
					open.Set(true)
				}
			})
		}
		if !after {
			refuse()
		}
		mk(open, func() {
			builds++
			draft = NewSignal("")
			Text("Cloning")
			TextInput(draft).Label("Note")
			Button("Stop").OnClick(func() { busy.Set(false) })
		})
		if after {
			refuse()
		}
	}, 600, 400)
	tt.Frame()
	tt.Click("Note")
	tt.Type("kept")
	tt.Key(0, KeyEscape)
	tt.Frame()
	if !open.Peek() || refused != 1 || builds != 1 {
		t.Fatalf("Escape: open %v, refused %d, made %d times", open.Peek(), refused, builds)
	}
	if !tt.Focused("Note") || draft.Peek() != "kept" {
		t.Fatalf("Escape: the note has the focus %v, holds %q", tt.Focused("Note"), draft.Peek())
	}
	tt.ClickAt(Point{X: 5, Y: 5})
	tt.Frame()
	if !open.Peek() || refused != 2 || builds != 1 || draft.Peek() != "kept" {
		t.Fatalf("a press outside: open %v, refused %d, made %d times, holds %q", open.Peek(), refused, builds, draft.Peek())
	}
	tt.Click("Stop")
	tt.Key(0, KeyEscape)
	tt.Frame()
	if open.Peek() || tt.HasText("Cloning") || refused != 2 {
		t.Fatalf("let go: open %v, shows %v, refused %d", open.Peek(), tt.HasText("Cloning"), refused)
	}
}

// TestPopoverRefusesDismissal checks a popover kept open the same way.
func TestPopoverRefusesDismissal(t *testing.T) {
	open, busy := NewSignal(false), NewSignal(true)
	builds := 0
	tt := NewTester(func() {
		b := Button("anchor").OnClick(func() { open.Set(true) })
		Popover(b, open, func(Element) {
			builds++
			Text("popover")
		})
		// Made after the popover, which sees the write first.
		Watch(open.Get, func(on, _ bool) {
			if !on && busy.Peek() {
				open.Set(true)
			}
		})
	}, 400, 300)
	tt.Click("anchor")
	tt.Key(0, KeyEscape)
	tt.Frame()
	tt.ClickAt(Point{X: 390, Y: 290})
	tt.Frame()
	if !open.Peek() || !tt.HasText("popover") || builds != 1 {
		t.Fatalf("refused: open %v, shows %v, made %d times", open.Peek(), tt.HasText("popover"), builds)
	}
	busy.Set(false)
	tt.Key(0, KeyEscape)
	tt.Frame()
	if open.Peek() || tt.HasText("popover") {
		t.Fatal("Escape does not close the popover once let go")
	}
}

// TestDialogForRefusesDismissal checks a DialogFor kept by setting its
// item back to the value it showed.
func TestDialogForRefusesDismissal(t *testing.T) {
	for _, after := range []bool{false, true} {
		item, busy := NewSignal(""), NewSignal(true)
		builds := 0
		var draft *Signal[string]
		tt := NewTester(func() {
			refuse := func() {
				Watch(item.Get, func(v, prev string) {
					if v == "" && prev != "" && busy.Peek() {
						item.Set(prev)
					}
				})
			}
			if !after {
				refuse()
			}
			DialogFor(item, func(v string, _ Element) {
				builds++
				draft = NewSignal("")
				Text("Editing " + v)
				TextInput(draft).Label("Note")
			})
			if after {
				refuse()
			}
		}, 600, 400)
		item.Set("Ada")
		tt.Frame()
		tt.Click("Note")
		tt.Type("kept")
		tt.Key(0, KeyEscape)
		tt.Frame()
		tt.ClickAt(Point{X: 5, Y: 5})
		tt.Frame()
		if item.Peek() != "Ada" || builds != 1 || !tt.Focused("Note") || draft.Peek() != "kept" {
			t.Fatalf("refused (watch after %v): item %q, made %d times, focused %v, holds %q", after, item.Peek(), builds, tt.Focused("Note"), draft.Peek())
		}
		busy.Set(false)
		tt.Key(0, KeyEscape)
		tt.Frame()
		if item.Peek() != "" || tt.HasText("Editing") {
			t.Fatalf("let go (watch after %v): item %q, shows %v", after, item.Peek(), tt.HasText("Editing"))
		}
	}
}
