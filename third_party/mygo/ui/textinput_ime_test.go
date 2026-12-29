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

// Explicit marked-range updates and commits under MaxLength (including
// IMM32/GTK End-before-Replace) must not commit truncated preedit first
// and then delete committed text after the caret.
func TestInputCompositionExplicitRangeMaxLength(t *testing.T) {
	for _, kind := range []string{"TextInput", "TextArea"} {
		t.Run(kind, func(t *testing.T) {
			newLimited := func(init string, limit int) (*Signal[string], *Tester, platform.TextInputClient) {
				sig := NewSignal(init)
				tt := NewTester(func() {
					if kind == "TextArea" {
						TextArea(sig).MaxLength(limit).Label("field").Style(style.Width(380), style.Height(120))
					} else {
						TextInput(sig).MaxLength(limit).Label("field").Style(style.Width(380))
					}
				}, 400, 140)
				if err := tt.Focus("field"); err != nil {
					t.Fatal(err)
				}
				return sig, tt, tt.TextInputState().Client
			}

			// Room for 1 UTF-16 unit: explicit marked-range update + commit
			// must keep the committed suffix "bc".
			sig, tt, c := newLimited("abc", 4)
			c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
			c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
			marked, ok := c.MarkedRange()
			if !ok || marked != (TextInputRange{Start: 1, End: 6}) {
				t.Fatalf("marked = %+v (%v), want [1,6)", marked, ok)
			}
			c.SetMarkedText(&marked, "ni'hao", TextInputRange{Start: 6, End: 6})
			if sig.Peek() != "abc" {
				t.Fatalf("explicit marked update mutated value to %q, want %q", sig.Peek(), "abc")
			}
			marked, _ = c.MarkedRange()
			c.ReplaceText(&marked, "你")
			tt.Frame()
			if sig.Peek() != "a你bc" {
				t.Fatalf("explicit ReplaceText under MaxLength = %q, want %q", sig.Peek(), "a你bc")
			}
			tt.Key(Cmd, KeyZ)
			if sig.Peek() != "abc" {
				t.Fatalf("undo after explicit ReplaceText = %q, want %q", sig.Peek(), "abc")
			}

			// Full input (0 room): composing and committing over MarkedRange
			// must not delete existing text.
			sig, tt, c = newLimited("abc", 3)
			c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 0, End: 0})
			c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
			marked, _ = c.MarkedRange()
			c.ReplaceText(&marked, "你")
			tt.Frame()
			if sig.Peek() != "abc" {
				t.Fatalf("full input ReplaceText = %q, want %q", sig.Peek(), "abc")
			}

			// IMM32 / GTK End-before-Replace under MaxLength: partial truncation,
			// surrogate drop, and 0 room must not eat suffix characters.
			for _, tc := range []struct {
				name    string
				limit   int
				at      int
				preedit string
				commit  string
				want    string
			}{
				{"partial", 4, 1, "nihao", "你", "a你bc"},
				{"surrogate drop", 4, 1, "😀", "你", "a你bc"},
				{"full", 3, 0, "nihao", "你", "abc"},
			} {
				sig, tt, c = newLimited("abc", tc.limit)
				c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: tc.at, End: tc.at})
				n := UTF16Len(tc.preedit)
				c.SetMarkedText(nil, tc.preedit, TextInputRange{Start: n, End: n})
				var order platform.InputComposition
				order.End(c)
				order.Replace(c, nil, tc.commit)
				tt.Frame()
				if sig.Peek() != tc.want {
					t.Fatalf("InputComposition (%s) = %q, want %q", tc.name, sig.Peek(), tc.want)
				}
			}

			// Disjoint explicit range after a composition that truncates under
			// MaxLength still targets the suffix ("bc"), not past the end.
			sig, tt, c = newLimited("abc", 4)
			c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
			c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
			c.ReplaceText(&TextInputRange{Start: 6, End: 8}, "Z")
			tt.Frame()
			if sig.Peek() != "anZ" {
				t.Fatalf("disjoint ReplaceText after truncated composition = %q, want %q", sig.Peek(), "anZ")
			}

			// Explicit range spanning both sides of a composition ("a" + "nihao" + "b")
			// under MaxLength must keep the trailing "c".
			sig, tt, c = newLimited("abc", 4)
			c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
			c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
			c.ReplaceText(&TextInputRange{Start: 0, End: 7}, "XY")
			tt.Frame()
			if sig.Peek() != "XYc" {
				t.Fatalf("spanning ReplaceText under MaxLength = %q, want %q", sig.Peek(), "XYc")
			}
		})
	}
}

// Explicit marked-range updates/commits in OneTimeCodeInput must not drop
// existing digits or fire OnComplete on uncommitted preedit.
func TestInputCompositionExplicitRangeOneTimeCode(t *testing.T) {
	v := NewSignal("1234")
	tt, _, _ := codeTester(t, v, nil)
	c := tt.TextInputState().Client
	c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
	c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	marked, _ := c.MarkedRange()
	c.ReplaceText(&marked, "5")
	tt.Frame()
	if v.Peek() != "1534" {
		t.Fatalf("explicit ReplaceText in OneTimeCodeInput = %q, want %q", v.Peek(), "1534")
	}

	// Same via IMM32/GTK InputComposition.End -> Replace.
	v2 := NewSignal("1234")
	tt2, _, _ := codeTester(t, v2, nil)
	c2 := tt2.TextInputState().Client
	c2.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
	c2.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	var order platform.InputComposition
	order.End(c2)
	order.Replace(c2, nil, "5")
	tt2.Frame()
	if v2.Peek() != "1534" {
		t.Fatalf("InputComposition in OneTimeCodeInput = %q, want %q", v2.Peek(), "1534")
	}

	// Updating or cancelling full-length marked text must not fire OnComplete.
	v3 := NewSignal("")
	tt3, _, done := codeTester(t, v3, nil)
	c3 := tt3.TextInputState().Client
	c3.SetMarkedText(nil, "123456", TextInputRange{Start: 6, End: 6})
	marked, _ = c3.MarkedRange()
	c3.SetMarkedText(&marked, "12345", TextInputRange{Start: 5, End: 5})
	marked, _ = c3.MarkedRange()
	c3.SetMarkedText(&marked, "", TextInputRange{})
	tt3.Frame()
	if len(*done) != 0 || v3.Peek() != "" {
		t.Fatalf("uncommitted preedit fired OnComplete %q or left value %q", *done, v3.Peek())
	}
}

// Explicit marked-range updates/commits must not emit phantom OnChange
// events with uncommitted preedit or leave a no-op undo step on cancel,
// and partial overlaps inside a composition preserve surrounding preedit.
func TestInputCompositionExplicitRangeNoPhantomChange(t *testing.T) {
	sig := NewSignal("ab")
	var seen []string
	var composingRuns int
	var composing func() bool
	tt := NewTester(func() {
		in := TextInput(sig)
		in.Label("field").Style(style.Width(380)).OnChange(func() {
			seen = append(seen, sig.Peek())
		})
		composing = in.Composing
		Effect(func() {
			composing()
			composingRuns++
		})
	}, 400, 140)
	if err := tt.Focus("field"); err != nil {
		t.Fatal(err)
	}
	c := tt.TextInputState().Client
	c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})

	// Explicit marked-range update followed by cancel: no OnChange, no undo,
	// and Composing does not bounce during the update.
	runsBefore := composingRuns
	c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	marked, _ := c.MarkedRange()
	runsWhile := composingRuns
	c.SetMarkedText(&marked, "ni'hao", TextInputRange{Start: 6, End: 6})
	if composingRuns != runsWhile {
		t.Fatalf("Composing signal bounced during SetMarkedText(&marked): %d -> %d", runsWhile, composingRuns)
	}
	marked, _ = c.MarkedRange()
	c.SetMarkedText(&marked, "", TextInputRange{})
	tt.Frame()
	if len(seen) != 0 || sig.Peek() != "ab" {
		t.Fatalf("cancelled explicit marked update changed value: seen=%q value=%q", seen, sig.Peek())
	}
	if composingRuns != runsBefore+2 {
		t.Fatalf("Composing transitions = %d, want 2 (start + end)", composingRuns-runsBefore)
	}
	if tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceCommandEnabled, Text: "undo"}) {
		t.Fatal("Undo enabled after cancelled explicit marked update")
	}

	// Explicit marked-range commit: OnChange sees only the committed value
	// once, and one Undo restores "ab".
	c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	marked, _ = c.MarkedRange()
	c.ReplaceText(&marked, "你好")
	tt.Frame()
	if len(seen) != 1 || seen[0] != "a你好b" {
		t.Fatalf("OnChange saw %q, want [\"a你好b\"]", seen)
	}
	tt.Key(Cmd, KeyZ)
	if sig.Peek() != "ab" {
		t.Fatalf("one undo left %q, want %q", sig.Peek(), "ab")
	}

	// Partial overlap inside composition ("anihaob", replace "ha" [3,5)).
	c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
	c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	c.ReplaceText(&TextInputRange{Start: 3, End: 5}, "X")
	tt.Frame()
	if sig.Peek() != "aniXob" || c.Selection().Caret() != 4 {
		t.Fatalf("partial ReplaceText = %q caret %d, want %q caret 4", sig.Peek(), c.Selection().Caret(), "aniXob")
	}
	tt.Key(Cmd, KeyZ)
	if sig.Peek() != "ab" {
		t.Fatalf("undo partial ReplaceText = %q, want %q", sig.Peek(), "ab")
	}

	// Partial overlap SetMarkedText inside composition ("anihaob", mark "ha" [3,5) with "Z").
	c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 1, End: 1})
	c.SetMarkedText(nil, "nihao", TextInputRange{Start: 5, End: 5})
	c.SetMarkedText(&TextInputRange{Start: 3, End: 5}, "Z", TextInputRange{Start: 1, End: 1})
	tt.Frame()
	got, _ := c.TextForRange(TextInputRange{Start: 0, End: 100})
	marked, ok := c.MarkedRange()
	if sig.Peek() != "aniob" || got != "aniZob" || !ok || marked != (TextInputRange{Start: 3, End: 4}) {
		t.Fatalf("partial SetMarkedText: value=%q virtual=%q marked=%+v (%v)", sig.Peek(), got, marked, ok)
	}
}
