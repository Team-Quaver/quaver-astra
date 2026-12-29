package terminal

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A key whose OnKey moves the focus away leaves nothing behind: the first text
// an input method commits after the focus is back is typed.
func TestOnKeyMovingTheFocusKeepsTheNextText(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	var other, pane ui.Element
	term, err := New(Options{Conn: conn, OnKey: func(mods ui.Modifiers, key ui.Key) bool {
		if mods == ui.Ctrl && key == ui.KeyX {
			other.Focus()
			return true
		}
		return false
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	text := ui.NewSignal("")
	tt := newTester(func() {
		ui.TextInput(text).Ref(&other)
		View(term).Ref(&pane)
	}, 400, 200)
	tt.Frame()
	pane.Focus()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyX)
	tt.Frame()
	pane.Focus()
	tt.Frame()
	tt.Type("你好")
	tt.Frame()
	if got := conn.take(term); got != "你好" {
		t.Errorf("sent %q, want the text", got)
	}
}

// A keybind whose callback moves the focus away leaves nothing behind either.
func TestKeybindMovingTheFocusKeepsTheNextText(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	var other, pane ui.Element
	term, err := New(Options{
		Conn:     conn,
		Keybinds: []Keybind{{Mods: ui.Ctrl, Key: ui.KeyX, Action: ActionClearScreen}},
		OnClear: func(Clear) bool {
			other.Focus()
			return true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	text := ui.NewSignal("")
	tt := newTester(func() {
		ui.TextInput(text).Ref(&other)
		View(term).Ref(&pane)
	}, 400, 200)
	tt.Frame()
	pane.Focus()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyX)
	tt.Frame()
	pane.Focus()
	tt.Frame()
	tt.Type("你好")
	tt.Frame()
	if got := conn.take(term); got != "你好" {
		t.Errorf("sent %q, want the text", got)
	}
}

// A key whose OnKey unmounts the view (as switching tabs does) leaves nothing
// behind when the terminal is shown again.
func TestOnKeyUnmountingTheViewKeepsTheNextText(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	shown := ui.NewSignal(true)
	var pane ui.Element
	term, err := New(Options{Conn: conn, OnKey: func(mods ui.Modifiers, key ui.Key) bool {
		if mods == ui.Ctrl && key == ui.KeyX {
			shown.Set(false)
			return true
		}
		return false
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() {
		ui.Show(shown, func() {
			View(term).Ref(&pane)
		})
	}, 400, 200)
	tt.Frame()
	pane.Focus()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyX)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	if term.v.focused {
		t.Fatal("remounted view kept focused state from before unmount")
	}
	pane.Focus()
	tt.Frame()
	tt.Type("你好")
	tt.Frame()
	if got := conn.take(term); got != "你好" {
		t.Errorf("sent %q, want the text", got)
	}
}
