package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// dialogView is a window with buttons behind a dialog of a text input, a
// select and two buttons, and a window shortcut.
type dialogView struct {
	open           *Signal[bool]
	name, size     *Signal[string]
	behind, inside int
}

func newDialogView() *dialogView {
	return &dialogView{open: NewSignal(false), name: NewSignal(""), size: NewSignal("Small")}
}

func (d *dialogView) view() {
	Row().Style(style.Gap(8)).Children(func() {
		Button("Before")
		Button("Open").OnClick(func() { d.open.Set(true) })
		Button("After")
	})
	Shortcut(Cmd, KeyN, func() { d.behind++ })
	Dialog(d.open, func(panel Element) {
		TextInput(d.name).Label("Name")
		Select(d.size, []string{"Small", "Large"})
		Shortcut(Cmd, KeyS, func() { d.inside++ })
		Row().Style(style.Gap(8)).Children(func() {
			Button("OK").OnClick(func() { d.open.Set(false) })
			Button("Cancel")
		})
	})
}

// Escape closes what is on top: a select's popup in a dialog, then the
// dialog.
func TestEscapeClosesTheOverlayOnTop(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	tt.Click("Open")
	tt.Click("Small")
	if !tt.HasText("Large") {
		t.Fatal("the select did not open")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Large") || !d.open.Peek() {
		t.Fatalf("Escape: the popup shows %v, the dialog open %v", tt.HasText("Large"), d.open.Peek())
	}
	tt.Key(0, KeyEscape)
	if d.open.Peek() {
		t.Error("a second Escape did not close the dialog")
	}
}

// The window hears of the Escapes nothing took, which close a flyout,
// and of no other.
func TestUnhandledEscape(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	escapes := 0
	tt.e.escape = func() bool { escapes++; return false }
	tt.Key(0, KeyEscape)
	if escapes != 1 {
		t.Fatalf("an Escape nothing took reached the window %d times", escapes)
	}
	tt.Click("Open")
	tt.Key(0, KeyEscape) // closes the dialog
	tt.Key(Shift, KeyEscape)
	if d.open.Peek() || escapes != 1 {
		t.Errorf("the dialog open %v, Escapes for the window %d", d.open.Peek(), escapes)
	}
}

// An Escape nothing took leaves the focus where it is, its ring showing,
// as in a browser: the next Tab goes on from there. The window still
// hears of it.
func TestUnhandledEscapeKeepsTheFocus(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	escapes := 0
	tt.e.escape = func() bool { escapes++; return false }
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if !tt.Focused("Open") {
		t.Fatal("two Tabs did not reach Open")
	}
	tt.Key(0, KeyEscape)
	if !tt.Focused("Open") || !tt.e.focusVisible || escapes != 1 {
		t.Fatalf("Escape on Open: Open focused %v, its ring %v, Escapes for the window %d; want the focus and its ring kept, one Escape",
			tt.Focused("Open"), tt.e.focusVisible, escapes)
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Errorf("Tab after Escape: Before focused %v, Open %v, After %v; want After",
			tt.Focused("Before"), tt.Focused("Open"), tt.Focused("After"))
	}
}

// A shortcut for Escape made as the view changes takes it at once, and
// the window hears of the Escape once it is gone.
func TestEscapeBeforeTheFrame(t *testing.T) {
	handles, took, escapes := NewSignal(false), 0, 0
	tt := NewTester(func() {
		Show(handles, func() { Shortcut(0, KeyEscape, func() { took++ }) })
	}, 200, 100)
	tt.e.escape = func() bool { escapes++; return false }
	handles.Set(true) // no frame shows it yet
	tt.Key(0, KeyEscape)
	if took != 1 || escapes != 0 {
		t.Fatalf("Escape as the view took a shortcut for it: the view took %d, the window %d", took, escapes)
	}
	handles.Set(false)
	tt.Key(0, KeyEscape)
	if took != 1 || escapes != 1 {
		t.Fatalf("Escape as the view dropped its shortcut: the view took %d, the window %d", took, escapes)
	}
}

// A dialog closed by Escape or by its own button gives the focus back to
// the button that opened it.
func TestOverlayGivesTheFocusBack(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	tt.Click("Open")
	tt.Key(0, KeyEscape)
	if d.open.Peek() || !tt.Focused("Open") {
		t.Errorf("closed by Escape: the focus is not back on Open (open %v)", d.open.Peek())
	}
	tt.Click("Open")
	tt.Click("OK")
	if d.open.Peek() || !tt.Focused("Open") {
		t.Errorf("closed by OK: the focus is not back on Open")
	}
}

// An element of an overlay focused as it is made, as an alert's default
// button or an input with AutoFocus, is not taken for the overlay's
// opener: the focus goes back to the element that had it.
func TestOverlayFocusedAsItIsBuiltGivesTheFocusBack(t *testing.T) {
	for _, name := range []string{"AutoFocus", "AlertDialog"} {
		open, q := NewSignal(false), NewSignal("")
		tt := NewTester(func() {
			Button("Open").OnClick(func() { open.Set(true) })
			if name == "AlertDialog" {
				AlertDialog(open, "Delete Notes?", "", AlertButton{Label: "OK"})
			} else {
				Dialog(open, func(Element) { TextInput(q).Label("Search").AutoFocus() })
			}
		}, 500, 400)
		tt.Click("Open")
		tt.Key(0, KeyEscape)
		if open.Peek() || !tt.Focused("Open") {
			t.Errorf("%s: closed by Escape, the focus is not back on Open (open %v)", name, open.Peek())
		}
	}
}

// A dialog opened from a dialog gives the focus back to the element of
// the outer one that opened it, whether it had something to focus or not.
func TestNestedDialogGivesTheFocusBack(t *testing.T) {
	for _, focusable := range []bool{true, false} {
		outer, inner := NewSignal(false), NewSignal(false)
		tt := NewTester(func() {
			Button("Open").OnClick(func() { outer.Set(true) })
			Dialog(outer, func(Element) {
				Button("First")
				Button("Inner").OnClick(func() { inner.Set(true) })
				Dialog(inner, func(Element) {
					if focusable {
						Button("Deep")
					} else {
						Text("Just a message")
					}
				})
			})
		}, 500, 400)
		tt.Click("Open")
		tt.Click("Inner")
		if !inner.Peek() {
			t.Fatal("Inner did not open the inner dialog")
		}
		tt.Key(0, KeyEscape)
		if inner.Peek() || !outer.Peek() || !tt.Focused("Inner") {
			t.Errorf("focusable %v: closing the inner dialog, the focus is not back on Inner (inner %v, outer %v, First focused %v)",
				focusable, inner.Peek(), outer.Peek(), tt.Focused("First"))
		}
	}
}

// A dialog with nothing to focus takes the focus from the page behind it
// all the same: what is typed does not reach the input there, Escape
// still closes the dialog, and the input has the focus again after.
func TestDialogWithNothingToFocusTakesTheFocus(t *testing.T) {
	open, text := NewSignal(false), NewSignal("")
	tt := NewTester(func() {
		TextInput(text).Label("Behind")
		Shortcut(Cmd, KeyK, func() { open.Set(true) })
		Dialog(open, func(Element) { Text("Just a message") })
	}, 500, 400)
	tt.Click("Behind")
	tt.Key(Cmd, KeyK)
	if !open.Peek() {
		t.Fatal("Cmd+K did not open the dialog")
	}
	tt.Type("yz")
	tt.Key(0, KeyBackspace)
	if text.Peek() != "" || tt.Focused("Behind") {
		t.Errorf("the input behind the dialog has the focus and %q", text.Peek())
	}
	tt.Key(0, KeyEscape)
	if open.Peek() || !tt.Focused("Behind") {
		t.Errorf("closed by Escape: the focus is not back on the input (open %v)", open.Peek())
	}
}

// An input focused as it is made is within its panel at once, as a
// popover's search field taking the focus as the popover opens.
func TestFocusWithinAnElementFocusedAsItIsBuilt(t *testing.T) {
	for _, popover := range []bool{false, true} {
		open, text := NewSignal(false), NewSignal("")
		var panel, input Element
		tt := NewTester(func() {
			anchor := ButtonBase().Style(style.Width(40), style.Height(20)).Label("anchor").OnClick(func() { open.Set(true) })
			body := func(p Element) {
				panel = p
				p.Children(func() {
					input = TextInputBase(text).Style(style.Width(100), style.Height(20)).AutoFocus()
				})
			}
			if popover {
				PopoverBase(anchor, open, body)
			} else {
				Show(open, func() { body(Column()) })
			}
		}, 400, 300)
		tt.Click("anchor")
		if !input.Focused() || !panel.FocusWithin() {
			t.Errorf("popover %v: focused %v, within the panel %v", popover, input.Focused(), panel.FocusWithin())
		}
	}
}

// A popover gives the focus back to its anchor as Escape closes it, with
// a toasts' viewport after it.
func TestPopoverRestoresFocusWithToastViewport(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		anchor := Button("Open").OnClick(func() { open.Set(true) })
		Popover(anchor, open, func(Element) { Button("Inside") })
		ToastViewportBase(func(Element) {}, func(ToastParts) {})
	}, 400, 300)
	tt.Click("Open")
	tt.Key(0, KeyTab)
	if !tt.Focused("Inside") {
		t.Fatal("Tab did not move the focus into the popover")
	}
	tt.Key(0, KeyEscape)
	if open.Peek() || !tt.Focused("Open") {
		t.Errorf("closing the popover did not give the focus back to its anchor (open %v)", open.Peek())
	}
}

// The window's shortcuts wait behind a dialog; the dialog's own run.
func TestShortcutsWaitBehindADialog(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	tt.Key(Cmd, KeyN)
	if d.behind != 1 {
		t.Fatalf("Cmd+N with no dialog: %d", d.behind)
	}
	tt.Click("Open")
	tt.Key(Cmd, KeyN)
	tt.Key(Cmd, KeyS)
	if d.behind != 1 || d.inside != 1 {
		t.Errorf("with the dialog open: Cmd+N behind it %d, Cmd+S in it %d", d.behind, d.inside)
	}
}

// Tab goes from a popover's anchor into the popover, and from its end to
// what follows the anchor.
func TestPopoverFollowsItsAnchor(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Row().Style(style.Gap(8)).Children(func() {
			Button("A")
			menu := Button("Menu").OnClick(func() { open.Set(true) })
			Button("B")
			Popover(menu, open, func(Element) {
				Button("P1")
				Button("P2")
			})
		})
	}, 500, 300)
	tt.Click("Menu")
	var order []string
	for range 4 {
		tt.Key(0, KeyTab)
		for _, l := range []string{"A", "Menu", "B", "P1", "P2"} {
			if tt.Focused(l) {
				order = append(order, l)
			}
		}
	}
	want := []string{"P1", "P2", "B", "A"}
	for i := range want {
		if i >= len(order) || order[i] != want[i] {
			t.Fatalf("Tab from the anchor went %q, not %q", order, want)
		}
	}
}

// Assistive technology sees only the dialog, its focus on the dialog's
// first element.
func TestBehindADialogIsHidden(t *testing.T) {
	d := newDialogView()
	tt := NewTester(d.view, 500, 400)
	tt.Click("Open")
	tree := tt.accessTree()
	labels := map[string]bool{}
	for _, n := range tree.Nodes {
		labels[n.Label] = true
	}
	if labels["Before"] || !labels["OK"] || !labels["Name"] {
		t.Errorf("with the dialog open, assistive technology sees %v", labels)
	}
	focus := ""
	for _, n := range tree.Nodes {
		if n.ID == tree.Focus {
			focus = n.Label
		}
	}
	if focus != "Name" {
		t.Errorf("its focus is on %q", focus)
	}
}

// Escape goes to the element with the focus first: a terminal in a
// dialog takes it, as vim needs it, and the dialog stays.
func TestEscapeGoesToTheFocusedElementFirst(t *testing.T) {
	open, escapes := NewSignal(true), 0
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			Box().Style(style.Width(100), style.Height(100)).Focusable().Label("Terminal").AutoFocus().OnKey(func(k KeyEvent) bool {
				if k.Key == KeyEscape {
					escapes++
					return true
				}
				return false
			})
		})
	}, 500, 400)
	tt.Key(0, KeyEscape)
	if !open.Peek() || escapes != 1 {
		t.Errorf("Escape in the terminal: the dialog open %v, the terminal took %d", open.Peek(), escapes)
	}
}
