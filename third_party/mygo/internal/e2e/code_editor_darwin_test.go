//go:build darwin && !ios

package e2e

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A text input types the keys it keeps through the real keyDown: path,
// while one its HandleInput takes, Option+Shift+F, types nothing.
func TestContentWindowTextInputKeys(t *testing.T) {
	var frames, taken atomic.Int32
	var value string
	w := newWindow(t, mygo.WindowOptions{Title: "Text input", Width: 400, Height: 120, Content: ui.View(func(c *ui.Context) {
		ui.TextInput(c, &value).AutoFocus().Width(300).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputKeyDown && ev.Mods == ui.Alt|ui.Shift && ev.PhysicalKey == ui.KeyF {
				taken.Add(1)
				return true
			}
			return false
		})
		frames.Add(1)
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	const option, shift = 1 << 19, 1 << 17
	if !pressKey(w, 38, "j") { // kVK_ANSI_J
		t.Skip("key automation unavailable")
	}
	pressKeyFlags(w, 3, "Ï", option|shift) // kVK_ANSI_F
	pressKey(w, 40, "k")                   // kVK_ANSI_K
	var text string
	eventually(t, "the keys typed", func() bool {
		mygo.RunOnMain(func() { text = value })
		return strings.HasSuffix(text, "k")
	})
	if text != "jk" || taken.Load() != 1 {
		t.Fatalf("the text is %q and HandleInput took %d keys, want %q and 1", text, taken.Load(), "jk")
	}
}

// An element taking text itself (HandleInput and TextCaret), as a
// terminal, takes every key down to wait for its text, and the input
// method still brings the text of those that type (#2569). Option+F's ƒ
// comes too, which the element drops itself for a key it acted on.
func TestContentWindowTextViewKeys(t *testing.T) {
	var frames atomic.Int32
	var keys []ui.Key
	var texts []string
	w := newWindow(t, mygo.WindowOptions{Title: "Text view", Width: 400, Height: 120, Content: ui.View(func(c *ui.Context) {
		ui.Box(c).Focusable().AutoFocus().Size(300, 80).HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputKeyDown:
				keys = append(keys, ev.PhysicalKey)
				return true
			case ui.InputText:
				texts = append(texts, ev.Text)
				return true
			}
			return false
		}).TextCaret(ui.Rect{W: 1, H: 16})
		frames.Add(1)
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	const option = 1 << 19
	if !pressKey(w, 38, "j") { // kVK_ANSI_J
		t.Skip("key automation unavailable")
	}
	pressKeyFlags(w, 3, "ƒ", option) // kVK_ANSI_F
	pressKey(w, 40, "k")             // kVK_ANSI_K
	var got string
	var n int
	eventually(t, "the keys", func() bool {
		mygo.RunOnMain(func() { got, n = strings.Join(texts, ""), len(keys) })
		return n == 3
	})
	if got != "jƒk" {
		t.Fatalf("the texts are %q after %d keys, want %q", got, n, "jƒk")
	}
}

// A key OnInput takes is not the input method's too: Option+Shift+F taken
// as a shortcut types no Ï after it, and the keys after it still type.
func TestContentWindowCodeEditorKeyTaken(t *testing.T) {
	var frames, taken atomic.Int32
	st := &editor.State{Buffer: editor.NewBuffer("abc")}
	st.OnInput = func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputKeyDown && ev.Mods == ui.Alt|ui.Shift && ev.PhysicalKey == ui.KeyF {
			taken.Add(1)
			return true
		}
		return false
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Code editor", Width: 500, Height: 240, Content: ui.View(func(c *ui.Context) {
		editor.View(c, st).Fill().AutoFocus()
		frames.Add(1)
	})})
	eventually(t, "an editor frame", func() bool { return frames.Load() > 0 })
	if !click(w, 400, 10) {
		t.Skip("click automation unavailable")
	}
	eventually(t, "the caret at the end", func() bool {
		var head int
		mygo.RunOnMain(func() { head = st.Cursor() })
		return head == len("abc")
	})
	const option, shift = 1 << 19, 1 << 17
	if !pressKeyFlags(w, 3, "Ï", option|shift) { // kVK_ANSI_F
		t.Skip("key automation unavailable")
	}
	eventually(t, "the key for OnInput", func() bool { return taken.Load() == 1 })
	if !clickAndType(w, 400, 10, "j") {
		return
	}
	var text string
	eventually(t, "text typed", func() bool {
		mygo.RunOnMain(func() { text = st.Buffer.String() })
		return strings.HasSuffix(text, "j")
	})
	if text != "abcj" {
		t.Fatalf("the text is %q, want %q", text, "abcj")
	}
}
