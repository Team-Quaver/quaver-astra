package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// barEditor is an editor with the keyboard, over code with two matches of
// "two".
func barEditor(t *testing.T) (*tester, *State) {
	t.Helper()
	st := &State{Buffer: NewBuffer("one two\ntwo three\n")}
	tt := newTester(func() { View(st).Style(fillStyle) }, 900, 300)
	tt.Frame()
	st.ed.root.Focus()
	tt.Frame()
	return tt, st
}

// Tab in the find bar goes along the bar: it does not indent the code.
func TestTabInFindBarLeavesCode(t *testing.T) {
	tt, st := barEditor(t)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	tt.Type("two")
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if got, want := st.Buffer.String(), "one two\ntwo three\n"; got != want {
		t.Errorf("Tab in the find field made the code %q, want %q", got, want)
	}
	if !tt.Focused("Match case") {
		t.Error("Tab in the find field did not go to the next control of the bar")
	}
}

// Enter on a button of the find bar clicks it, and no key there edits the
// code, whose selection is the match.
func TestKeysOnFindBarButtonLeaveCode(t *testing.T) {
	for _, k := range []struct {
		name string
		mods ui.Modifiers
		key  ui.Key
	}{
		{"Enter", 0, ui.KeyEnter}, {"Backspace", 0, ui.KeyBackspace}, {"Delete", 0, ui.KeyDelete},
		{"Tab", 0, ui.KeyTab}, {"Cmd+X", ui.Cmd, ui.KeyX}, {"Alt+Down", ui.Alt, ui.KeyDown}, {"Cmd+Enter", ui.Cmd, ui.KeyEnter},
	} {
		tt, st := barEditor(t)
		st.Find("two")
		tt.Frame()
		tt.Frame()
		if err := tt.Focus("Next match"); err != nil {
			t.Fatal(err)
		}
		before := st.Selection()
		tt.Key(k.mods, k.key)
		tt.Frame()
		if got, want := st.Buffer.String(), "one two\ntwo three\n"; got != want {
			t.Errorf("%s on Next match made the code %q, want %q", k.name, got, want)
		}
		if moved := st.Selection() != before; moved != (k.key == ui.KeyEnter && k.mods == 0) {
			t.Errorf("%s on Next match: went to another match: %v", k.name, moved)
		}
	}
}

// The editor's search keys work from its bars too, and so do copying the
// match and taking back what the bar replaced.
func TestEditorKeysFromFindBar(t *testing.T) {
	tt, st := barEditor(t)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Frame()
	tt.Type("two")
	tt.Frame()
	replace := ui.KeyH
	mods := ui.Ctrl
	if isMac() {
		replace, mods = ui.KeyF, ui.Cmd|ui.Alt
	}
	tt.Key(mods, replace)
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find("Replace All")
	if !ok {
		t.Fatal("the shortcut of replacing did not open it from the find field")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if got, want := st.Buffer.String(), "one \n three\n"; got != want {
		t.Fatalf("Replace All made the code %q, want %q", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got, want := st.Buffer.String(), "one two\ntwo three\n"; got != want {
		t.Errorf("undoing after Replace All made the code %q, want %q", got, want)
	}
	st.Select(4, 7)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "two" {
		t.Errorf("copying from the bar copied %q, want the match", got)
	}
	tt.Key(ui.Ctrl, ui.KeyG)
	tt.Frame()
	if !st.ed.goTo.open {
		t.Error("the shortcut of going to a line did not open its bar from the find bar")
	}
}

// Controls in a block have their keys: the code and the app's OnInput,
// as a Vim mode, get none of those.
func TestKeysOfBlockControlsLeaveCode(t *testing.T) {
	const code = "one\ntwo\nthree\n"
	for _, k := range []struct {
		name string
		mods ui.Modifiers
		key  ui.Key
	}{
		{"Enter", 0, ui.KeyEnter}, {"Delete", 0, ui.KeyDelete}, {"Tab", 0, ui.KeyTab}, {"J", 0, ui.KeyJ},
		{"Cmd+X", ui.Cmd, ui.KeyX}, {"Alt+Down", ui.Alt, ui.KeyDown}, {"Cmd+Enter", ui.Cmd, ui.KeyEnter},
	} {
		for _, control := range []string{"button", "input"} {
			clicks, submits := 0, 0
			st := &State{Buffer: NewBuffer(code)}
			var heard []ui.Key
			st.OnInput = func(ev InputEvent) bool {
				if ev.Kind == InputKeyDown {
					heard = append(heard, ev.Key)
				}
				return false
			}
			note := ui.NewSignal("note")
			tt := newTester(func() { View(st).Style(fillStyle) }, 500, 300)
			tt.Frame()
			st.SetBlocks([]Block{{Line: 1, Key: "b", Interactive: true, Content: func(e ui.Element, _ Block) {
				e.Children(func() {
					ui.Column().Style(style.Height(60)).Children(func() {
						if control == "button" {
							ui.Button("inner").OnClick(func() { clicks++ })
						} else {
							ui.TextInput(note).OnSubmit(func() { submits++ }).Label("inner")
						}
					})
				})
			}}})
			tt.Frame()
			tt.Frame()
			if err := tt.Focus("inner"); err != nil {
				t.Fatal(err)
			}
			tt.Key(k.mods, k.key)
			tt.Frame()
			if got := st.Buffer.String(); got != code {
				t.Errorf("%s on the %s of a block made the code %q", k.name, control, got)
			}
			if len(heard) > 0 {
				t.Errorf("%s on the %s of a block reached OnInput", k.name, control)
			}
			enter := k.key == ui.KeyEnter && k.mods == 0
			if did := clicks+submits == 1; did != enter {
				t.Errorf("%s on the %s of a block: %d clicks, %d submits", k.name, control, clicks, submits)
			}
		}
	}
}
