package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestPassword checks a password field: it shows bullets, copies and cuts
// nothing, moves and selects by words over all of it, tells input methods
// and assistive technology none of its text, and still takes what they
// type and set, as a password manager fills it.
func TestPassword(t *testing.T) {
	secret := NewSignal("secret😀")
	hidden := NewSignal(true)
	tt := NewTester(func() {
		TextInput(secret).Password(hidden).Label("Password")
	}, 300, 100)
	tt.Focus("Password")
	ed := editOf(t, tt, "Password")
	if got := ed.paras[0].l.Params.Text; got != "•••••••" {
		t.Fatalf("it shows %q", got)
	}
	tt.SetClipboard("before")
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	tt.Key(Cmd, KeyX)
	if tt.Clipboard() != "before" || secret.Peek() != "secret😀" {
		t.Fatalf("copied %q, left %q", tt.Clipboard(), secret.Peek())
	}
	// One word: Option+Left goes to the start, a double click selects all.
	tt.Key(0, KeyEnd)
	tt.Key(wordMod(), KeyLeft)
	if ed.caret != 0 {
		t.Errorf("a word back went to %d", ed.caret)
	}
	r := box(t, tt, "Password")
	tt.ClickCount(Point{r.X + 20, r.Y + r.H/2}, 2)
	if a, b := ed.sel(); a != 0 || b != 7 {
		t.Errorf("a double click selected %d to %d", a, b)
	}
	st := tt.TextInputState()
	if st.Text != "" || st.Start != 0 || st.End != 0 || !st.Traits.Secure {
		t.Errorf("the input method reads %+v", st)
	}
	n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Password")
	if n.Value != "" || n.States&platform.AccessPassword == 0 {
		t.Errorf("assistive technology reads %+v", n)
	}
	// What assistive technology sets and types reaches the app.
	act := func(a platform.AccessActionKind, text string) {
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: a, Text: text})
	}
	act(platform.AccessSetValue, "hunter2")
	act(platform.AccessInsertText, "!")
	if secret.Peek() != "hunter2!" {
		t.Fatalf("set and typed: %q", secret.Peek())
	}
	tt.Type("?")
	if secret.Peek() != "hunter2!?" {
		t.Fatalf("typed: %q", secret.Peek())
	}
	// Shown again, it is a text field like any.
	hidden.Set(false)
	tt.Frame()
	if got := ed.paras[0].l.Params.Text; got != "hunter2!?" {
		t.Fatalf("shown, it shows %q", got)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Password"); n.Value != "hunter2!?" || n.States&platform.AccessPassword != 0 {
		t.Errorf("shown, assistive technology reads %+v", n)
	}
	if st := tt.TextInputState(); st.Text != "hunter2!?" || st.Traits.Secure {
		t.Errorf("shown, the input method reads %+v", st)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// TestPasswordNotInTextArea: only one line hides its text.
func TestPasswordNotInTextArea(t *testing.T) {
	notes := NewSignal("plain")
	tt := NewTester(func() {
		ta := TextArea(notes)
		ta.Label("Notes")
	}, 300, 100)
	if n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Notes"); n.Value != "plain" || n.States&platform.AccessMultiline == 0 {
		t.Errorf("a text area reads %+v", n)
	}
}
