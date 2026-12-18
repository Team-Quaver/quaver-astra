package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// imeField is a text input of each kind, focused, with its value read
// back: TextInput, TextArea, and both over a TextBuffer.
type imeField struct {
	name  string
	multi bool
	value func() string
	tt    *Tester
}

// imeFields returns a field of each kind showing s.
func imeFields(t *testing.T, s string) []imeField {
	t.Helper()
	var out []imeField
	for _, kind := range []string{"TextInput", "TextArea", "TextInputBuffer", "TextAreaBuffer"} {
		sig, buf := NewSignal(s), NewTextBuffer(s)
		f := imeField{name: kind, value: sig.Peek}
		f.tt = NewTester(func() {
			switch kind {
			case "TextInput":
				TextInput(sig).Label("field").Style(style.Width(380))
			case "TextArea":
				TextArea(sig).Label("field").Style(style.Width(380), style.Height(120))
			case "TextInputBuffer":
				TextInputBuffer(buf).Label("field").Style(style.Width(380))
			default:
				TextAreaBuffer(buf).Label("field").Style(style.Width(380), style.Height(120))
			}
		}, 400, 140)
		if kind == "TextArea" || kind == "TextAreaBuffer" {
			f.multi = true
		}
		if kind == "TextInputBuffer" || kind == "TextAreaBuffer" {
			f.value = buf.String
		}
		if err := f.tt.Focus("field"); err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// A composition replacing a range is one step of undo, with an input
// method that ends it before it commits (GTK, IMM32).
func TestInputCompositionHasOneUndoStep(t *testing.T) {
	for _, f := range imeFields(t, "cafe") {
		tt := f.tt
		c := tt.TextInputState().Client
		c.SetMarkedText(&TextInputRange{Start: 3, End: 4}, "😀", TextInputRange{Start: 2, End: 2})
		tt.Frame()
		if f.value() != "caf" || c.Selection().Caret() != 5 {
			t.Fatalf("%s: preedit value %q selection %+v", f.name, f.value(), c.Selection())
		}
		if s, got := c.TextForRange(TextInputRange{Start: 3, End: 5}); s != "😀" || got != (TextInputRange{Start: 3, End: 5}) {
			t.Fatalf("%s: preedit query %q %+v", f.name, s, got)
		}
		var order platform.InputComposition
		order.End(c)
		order.Replace(c, nil, "é")
		tt.Frame()
		if f.value() != "café" {
			t.Fatalf("%s: end before commit made %q", f.name, f.value())
		}
		tt.Key(Cmd, KeyZ)
		if f.value() != "cafe" {
			t.Fatalf("%s: the composition is not one step of undo: %q", f.name, f.value())
		}
		tt.Key(Cmd|Shift, KeyZ)
		if f.value() != "café" {
			t.Fatalf("%s: redo made %q", f.name, f.value())
		}
	}
}

// A composition is one step of undo whichever side of the commit the
// input method clears its preedit on, as GTK's fcitx module does.
func TestInputCompositionUndoesOnce(t *testing.T) {
	for _, after := range []bool{false, true} {
		for _, f := range imeFields(t, "cafe") {
			tt := f.tt
			c := tt.TextInputState().Client
			c.SetMarkedText(nil, "你好", TextInputRange{})
			if after {
				c.ReplaceText(nil, "你好")
				c.SetMarkedText(nil, "", TextInputRange{})
			} else {
				c.SetMarkedText(nil, "", TextInputRange{})
				c.ReplaceText(nil, "你好")
			}
			tt.Frame()
			if f.value() != "cafe你好" {
				t.Fatalf("%s, preedit cleared after %v: %q", f.name, after, f.value())
			}
			tt.Key(Cmd, KeyZ)
			if f.value() != "cafe" {
				t.Fatalf("%s, preedit cleared after %v: one undo left %q", f.name, after, f.value())
			}
		}
	}
}

// An input method giving its composition up with no empty preedit first,
// as IMM32's Microsoft Japanese IME does on Esc, leaves the text as it
// was, and no step of undo.
func TestInputCompositionCancel(t *testing.T) {
	for _, f := range imeFields(t, "さくら") {
		tt := f.tt
		c := tt.TextInputState().Client
		var order platform.InputComposition
		c.SetMarkedText(nil, "にほｎ", TextInputRange{Start: 3, End: 3})
		tt.Frame()
		order.Cancel(c)
		order.End(c)
		tt.Frame()
		if got, _ := c.TextForRange(TextInputRange{End: 100}); f.value() != "さくら" || got != "さくら" {
			t.Fatalf("%s: a cancelled composition left %q, read %q", f.name, f.value(), got)
		}
		if _, ok := c.MarkedRange(); ok || c.Selection().Caret() != 3 {
			t.Fatalf("%s: marked text or the caret left: %+v", f.name, c.Selection())
		}
		if tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceCommandEnabled, Text: "undo"}) {
			t.Errorf("%s: Undo is enabled after a cancelled composition alone", f.name)
		}
		c.SetMarkedText(nil, "にほん", TextInputRange{Start: 3, End: 3})
		order.Replace(c, nil, "日本")
		order.End(c)
		tt.Frame()
		if f.value() != "さくら日本" {
			t.Fatalf("%s: a commit after a cancel made %q", f.name, f.value())
		}
	}
}

// Pinyin composes in place of a selection across lines: the selection
// goes as the composition starts, the candidates go by the composition,
// and the commit with the deletion is one step of undo.
func TestInputCompositionReplacesASelectionAcrossLines(t *testing.T) {
	for _, f := range imeFields(t, "one\ntwo\nthree") {
		if !f.multi {
			continue
		}
		tt := f.tt
		c := tt.TextInputState().Client
		c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 2, End: 10})
		tt.Frame()
		for _, s := range []string{"n", "ni", "nih", "niha", "nihao"} {
			c.SetMarkedText(nil, s, TextInputRange{Start: len(s), End: len(s)})
			tt.Frame()
		}
		if f.value() != "onree" {
			t.Fatalf("%s: composing left %q", f.name, f.value())
		}
		if all, _ := c.TextForRange(TextInputRange{End: 100}); all != "onnihaoree" {
			t.Fatalf("%s: read %q", f.name, all)
		}
		marked, ok := c.MarkedRange()
		if !ok || marked != (TextInputRange{Start: 2, End: 7}) {
			t.Fatalf("%s: marked %+v %v", f.name, marked, ok)
		}
		// The box of its first character, with the range it covers, as
		// before 1.0: the candidates go under its start.
		if b, got, ok := c.BoundsForRange(marked); !ok || got.Start != marked.Start || got.End <= got.Start || b.W <= 0 {
			t.Fatalf("%s: the composition's box %+v of %+v (%v)", f.name, b, got, ok)
		}
		c.SetMarkedText(nil, "你hao", TextInputRange{Start: 4, End: 4})
		c.ReplaceText(nil, "你好")
		tt.Frame()
		if f.value() != "on你好ree" {
			t.Fatalf("%s: committed %q", f.name, f.value())
		}
		tt.Key(Cmd, KeyZ)
		if f.value() != "one\ntwo\nthree" {
			t.Fatalf("%s: one undo left %q", f.name, f.value())
		}
	}
}

// TestComposingFollowsClientComposition checks that a binding reading
// Composing reruns as a composition the system's input method makes
// through the TextInputClient (IMM32/TSF, NSTextInputClient, GTK, phones)
// starts and ends, not only one made through Tester.Compose (#3761).
func TestComposingFollowsClientComposition(t *testing.T) {
	for _, kind := range []string{"TextInput", "TextArea"} {
		t.Run(kind, func(t *testing.T) {
			draft := NewSignal("")
			var composing func() bool
			tt := NewTester(func() {
				if kind == "TextArea" {
					area := TextArea(draft)
					area.Label("field")
					composing = area.Composing
				} else {
					in := TextInput(draft)
					in.Label("field")
					composing = in.Composing
				}
				Text(func() string {
					if composing() {
						return "composing"
					}
					return "idle"
				})
			}, 400, 200)
			if err := tt.Focus("field"); err != nil {
				t.Fatal(err)
			}
			client := tt.TextInputState().Client
			if client == nil {
				t.Fatal("no text input client")
			}

			client.SetMarkedText(nil, "ni", platform.TextRange{Start: 2, End: 2})
			tt.Frame()
			if !tt.HasExactText("composing") {
				t.Fatalf("starting a composition: texts %q, want composing", tt.Texts())
			}
			client.ReplaceText(nil, "你")
			tt.Frame()
			if !tt.HasExactText("idle") || draft.Peek() != "你" {
				t.Fatalf("after commit: texts %q, draft %q", tt.Texts(), draft.Peek())
			}

			// An input method that clears its marked text ends the
			// composition, as cancelling it does.
			client.SetMarkedText(nil, "hao", platform.TextRange{Start: 3, End: 3})
			tt.Frame()
			if !tt.HasExactText("composing") {
				t.Fatalf("second composition: texts %q, want composing", tt.Texts())
			}
			client.SetMarkedText(nil, "", platform.TextRange{})
			tt.Frame()
			if !tt.HasExactText("idle") || draft.Peek() != "你" {
				t.Fatalf("after clearing: texts %q, draft %q", tt.Texts(), draft.Peek())
			}
		})
	}
}
