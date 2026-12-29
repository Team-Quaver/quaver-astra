package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// keyboardComposer lays out a chat's composer at the bottom, as on a phone
// whose keyboard covers kb DIPs of it while a text input has the focus.
func keyboardComposer(t *testing.T, onSend func()) (*Tester, *Signal[bool]) {
	t.Helper()
	val := NewSignal("draft")
	focused := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Grow(1))
			Row().Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.NoShrink(true)).Children(func() {
				TextArea(val).Label("Message").OnFocus(func(f bool) { focused.Set(f) }).Style(style.Grow(1), style.MinWidth(0), style.Height(40))
				Button("Send").OnClick(onSend).Style(style.Width(64), style.Height(40))
			})
		})
	}, 320, 480)
	return tt, focused
}

// keyboardFollows has the tester's window do what a phone's does as its
// keyboard shows and hides with the text input's focus: the bottom inset
// grows and shrinks by the keyboard's height.
func keyboardFollows(tt *Tester) {
	if tt.h.input.Active {
		tt.SetInsets(0, 0, 300, 0)
	} else {
		tt.SetInsets(0, 0, 0, 0)
	}
}

// A finger tapping a button while the keyboard is up clicks it: the focus
// leaves the text input, hiding the keyboard and moving what was above it,
// only as the finger lifts (#4148).
func TestTouchTapButtonWithKeyboardClicks(t *testing.T) {
	sent := 0
	tt, focused := keyboardComposer(t, func() { sent++ })
	defer tt.Close()

	r, _ := tt.Find("Message")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	if !focused.Peek() || !tt.h.input.Active {
		t.Fatalf("message did not focus on tap: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
	keyboardFollows(tt)

	send, _ := tt.Find("Send")
	tt.FingerDown(send.Center())
	if !tt.h.input.Active {
		t.Errorf("the keyboard hid as the finger went down on Send")
	}
	keyboardFollows(tt)
	tt.FingerUp(send.Center())
	if sent != 1 {
		t.Fatalf("Send clicked %d times, want 1", sent)
	}
	if focused.Peek() || tt.h.input.Active {
		t.Fatalf("the focus stayed in the message after the tap: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
}

// A finger that pans, from a button or from nothing, or is taken by the
// system, clicks nothing and leaves the focus in the text input.
func TestTouchCanceledPressKeepsTextFocus(t *testing.T) {
	for _, name := range []string{"pan", "pan from nothing", "cancel"} {
		t.Run(name, func(t *testing.T) {
			sent := 0
			tt, focused := keyboardComposer(t, func() { sent++ })
			defer tt.Close()

			r, _ := tt.Find("Message")
			tt.FingerDown(r.Center())
			tt.FingerUp(r.Center())
			keyboardFollows(tt)

			send, _ := tt.Find("Send")
			if name == "pan from nothing" {
				send = Rect{X: 150, Y: 30, W: 20, H: 20}
			}
			tt.FingerDown(send.Center())
			if name != "cancel" {
				p := send.Center()
				p.X -= 60
				tt.FingerMove(p)
				tt.FingerUp(p)
			} else {
				tt.FingerCancel()
			}
			if sent != 0 {
				t.Fatalf("Send clicked %d times, want 0", sent)
			}
			if !focused.Peek() || !tt.h.input.Active {
				t.Fatalf("the message lost the focus: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
			}
		})
	}
}

// A tap on nothing still takes the focus from the text input, as it
// lifts.
func TestTouchTapNothingBlursAsItLifts(t *testing.T) {
	tt, focused := keyboardComposer(t, func() {})
	defer tt.Close()

	r, _ := tt.Find("Message")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	keyboardFollows(tt)

	tt.FingerDown(Point{160, 40})
	if !tt.h.input.Active {
		t.Errorf("the keyboard hid as the finger went down")
	}
	tt.FingerUp(Point{160, 40})
	if focused.Peek() || tt.h.input.Active {
		t.Fatalf("a tap on nothing kept the focus: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
	}
}

// The mouse still moves the focus as it goes down, as on desktops.
func TestMousePressMovesFocusAsItGoesDown(t *testing.T) {
	tt, focused := keyboardComposer(t, func() {})
	defer tt.Close()
	if err := tt.Click("Message"); err != nil {
		t.Fatal(err)
	}
	send, _ := tt.Find("Send")
	tt.PressButton(send.Center(), 0, 1)
	if focused.Peek() {
		t.Fatal("the mouse's press left the focus in the message")
	}
}

func TestTouchTapBlursBeforeOnClick(t *testing.T) {
	for _, name := range []string{"mouse", "finger"} {
		t.Run(name, func(t *testing.T) {
			var order []string
			var saved, sent string
			val := NewSignal("")
			tt := NewTester(func() {
				TextInput(val).Label("Name").OnFocus(func(in bool) {
					if !in {
						order = append(order, "OnFocus(false)")
						saved = val.Peek()
					}
				})
				Button("Save").OnFocus(func(in bool) {
					if in {
						order = append(order, "OnFocus(true)")
					}
				}).OnClick(func() {
					order = append(order, "OnClick")
					sent = val.Peek()
					val.Set("")
				})
			}, 300, 200)
			defer tt.Close()

			if err := tt.Click("Name"); err != nil {
				t.Fatal(err)
			}
			tt.Type("yo")
			save, _ := tt.Find("Save")
			if name == "finger" {
				tt.FingerDown(save.Center())
				tt.FingerUp(save.Center())
			} else {
				tt.PressButton(save.Center(), 0, 1)
				tt.ReleaseButton(save.Center(), 0)
			}
			if len(order) != 3 || order[0] != "OnFocus(false)" || order[1] != "OnFocus(true)" || order[2] != "OnClick" {
				t.Fatalf("%s ran %v, want [OnFocus(false) OnFocus(true) OnClick]", name, order)
			}
			if saved != "yo" || sent != "yo" || val.Peek() != "" {
				t.Fatalf("saved=%q sent=%q left=%q, want saved and sent %q and field left empty", saved, sent, val.Peek(), "yo")
			}
		})
	}
}

// A finger tapping a button while an on-screen keyboard is composing a word
// commits that word before the button's OnClick runs, while still keeping the
// keyboard up until the finger lifts and moving the focus out of the input
// before the click, as a mouse's click does (#4427, #4629).
func TestTouchTapButtonCommitsCompositionBeforeClick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		area   bool
		client bool
		clear  bool
	}{
		{name: "input/events"},
		{name: "area/events", area: true},
		{name: "input/client", client: true},
		{name: "area/client", area: true, client: true},
		{name: "input/clear-on-click", clear: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			val := NewSignal("")
			focused := NewSignal(false)
			var sent, blurred string
			changes := 0
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Box().Style(style.Grow(1))
					Row().Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.NoShrink(true)).Children(func() {
						onFocus := func(f bool) {
							focused.Set(f)
							if !f {
								blurred = val.Peek()
							}
						}
						if tc.area {
							TextArea(val).Label("Message").OnChange(func() { changes++ }).OnFocus(onFocus).
								Style(style.Grow(1), style.MinWidth(0), style.Height(40))
						} else {
							TextInput(val).Label("Message").OnChange(func() { changes++ }).OnFocus(onFocus).
								Style(style.Grow(1), style.MinWidth(0), style.Height(40))
						}
						Button("Send").OnClick(func() {
							sent = val.Peek()
							if tc.clear {
								val.Set("")
							}
						}).Style(style.Width(64), style.Height(40))
					})
				})
			}, 320, 480)
			defer tt.Close()

			r, _ := tt.Find("Message")
			tt.FingerDown(r.Center())
			tt.FingerUp(r.Center())
			keyboardFollows(tt)

			tt.Type("hello ")
			if tc.client {
				c := tt.TextInputState().Client
				c.SetMarkedText(nil, "world", TextInputRange{Start: 5, End: 5})
			} else {
				tt.Compose("world", 5)
			}
			tt.Frame()
			wasChanges := changes

			send, _ := tt.Find("Send")
			tt.FingerDown(send.Center())
			if !tt.h.input.Active {
				t.Errorf("the keyboard hid as the finger went down on Send")
			}
			if val.Peek() != "hello " {
				t.Errorf("composition committed on finger down: value %q, want %q", val.Peek(), "hello ")
			}
			keyboardFollows(tt)
			tt.FingerUp(send.Center())
			tt.Frame()

			if sent != "hello world" {
				t.Fatalf("OnClick saw %q, field now %q; want %q", sent, val.Peek(), "hello world")
			}
			if changes != wasChanges+1 {
				t.Fatalf("OnChange ran %d times on commit, want 1", changes-wasChanges)
			}
			if focused.Peek() || tt.h.input.Active {
				t.Fatalf("focus stayed in message after tap: focused=%v active=%v", focused.Peek(), tt.h.input.Active)
			}
			if tc.clear {
				if val.Peek() != "" || blurred != "hello world" {
					t.Fatalf("after clearing in OnClick: value=%q blurred=%q, want %q and %q", val.Peek(), blurred, "", "hello world")
				}
				return
			}
			if val.Peek() != "hello world" || blurred != "hello world" {
				t.Fatalf("value=%q blurred=%q, want both %q", val.Peek(), blurred, "hello world")
			}
			if ed := editOf(t, tt, "Message"); ed.composing != "" {
				t.Fatalf("composition remained %q after tap", ed.composing)
			}
			// Undo takes back the committed composition as one step.
			tt.Focus("Message")
			tt.Command("undo")
			if val.Peek() != "hello " {
				t.Fatalf("one undo after commit left %q, want %q", val.Peek(), "hello ")
			}
			tt.Command("redo")
			tt.Type("!")
			tt.Command("undo")
			if val.Peek() != "hello world" {
				t.Fatalf("undo of text typed after commit left %q, want %q", val.Peek(), "hello world")
			}
		})
	}
}

// A finger that pans or is canceled leaves both focus and the active
// composition intact.
func TestTouchCanceledPressKeepsComposition(t *testing.T) {
	for _, name := range []string{"pan", "pan from nothing", "cancel"} {
		t.Run(name, func(t *testing.T) {
			val := NewSignal("")
			sent := 0
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Box().Style(style.Grow(1))
					Row().Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.NoShrink(true)).Children(func() {
						TextInput(val).Label("Message").Style(style.Grow(1), style.MinWidth(0), style.Height(40))
						Button("Send").OnClick(func() { sent++ }).Style(style.Width(64), style.Height(40))
					})
				})
			}, 320, 480)
			defer tt.Close()

			r, _ := tt.Find("Message")
			tt.FingerDown(r.Center())
			tt.FingerUp(r.Center())
			keyboardFollows(tt)
			tt.Type("hello ")
			tt.Compose("world", 5)

			send, _ := tt.Find("Send")
			if name == "pan from nothing" {
				send = Rect{X: 150, Y: 30, W: 20, H: 20}
			}
			tt.FingerDown(send.Center())
			if name != "cancel" {
				p := send.Center()
				p.X -= 60
				tt.FingerMove(p)
				tt.FingerUp(p)
			} else {
				tt.FingerCancel()
			}
			if sent != 0 {
				t.Fatalf("Send clicked %d times, want 0", sent)
			}
			if ed := editOf(t, tt, "Message"); ed.composing != "world" || val.Peek() != "hello " {
				t.Fatalf("canceled press altered composition: composing=%q value=%q", ed.composing, val.Peek())
			}
		})
	}
}

// A quick tap on a button inside a scroll container (pressDelay / was.waiting)
// also commits composition before OnClick runs.
func TestTouchTapButtonInScrollerCommitsComposition(t *testing.T) {
	val := NewSignal("")
	var sent string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(200), style.Overflow(style.Scroll)).Children(func() {
			TextInput(val).Label("Message").Style(style.Width(200), style.Height(40))
			Button("Send").OnClick(func() { sent = val.Peek() }).Style(style.Width(100), style.Height(40))
			Box().Style(style.Height(400))
		})
	}, 300, 200)
	defer tt.Close()

	r, _ := tt.Find("Message")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Type("hello ")
	tt.Compose("world", 5)

	send, _ := tt.Find("Send")
	tt.FingerDown(send.Center())
	tt.FingerUp(send.Center())
	tt.Frame()
	if sent != "hello world" || val.Peek() != "hello world" {
		t.Fatalf("sent=%q value=%q, want both %q", sent, val.Peek(), "hello world")
	}
}

// A finger tapping a button while a custom TextInputClient has marked text
// unmarks it before OnClick runs.
func TestTouchTapButtonUnmarksTextInputClientBeforeClick(t *testing.T) {
	cl := &primitiveClient{text: "hello ", selection: TextInputSelection{Range: TextInputRange{Start: 6, End: 6}}}
	var sent string
	var unmarkedAtClick int
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Box().Label("Editor").TextInputClient(cl).Style(style.Width(200), style.Height(40))
			Button("Send").OnClick(func() {
				sent = cl.text
				unmarkedAtClick = cl.unmarks
			}).Style(style.Width(100), style.Height(40))
		})
	}, 300, 200)
	defer tt.Close()

	r, _ := tt.Find("Editor")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	c := tt.TextInputState().Client
	c.SetMarkedText(nil, "world", TextInputRange{Start: 5, End: 5})

	send, _ := tt.Find("Send")
	tt.FingerDown(send.Center())
	if cl.unmarks != 0 {
		t.Fatalf("client unmarked on finger down")
	}
	tt.FingerUp(send.Center())
	tt.Frame()
	if sent != "hello world" || unmarkedAtClick != 1 || cl.unmarks != 1 {
		t.Fatalf("sent=%q unmarkedAtClick=%d totalUnmarks=%d; want %q, 1, 1", sent, unmarkedAtClick, cl.unmarks, "hello world")
	}
}

// A finger tapping a button whose OnClick removes it, hides it, disables it,
// makes it inert or invisible, or starts its exit transition still takes the
// focus out of the text input, hides the keyboard, and does not open the
// edit menu over the input (#4633).
func TestTouchTapButtonGoneOnClickBlursTextInput(t *testing.T) {
	exitFade := &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	for _, tc := range []struct {
		name     string
		inScroll bool
		stay     bool
	}{
		{name: "stays", stay: true},
		{name: "removed"},
		{name: "removed-in-scroller", inScroll: true},
		{name: "disabled"},
		{name: "hidden"},
		{name: "invisible"},
		{name: "inert"},
		{name: "exiting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := NewSignal("")
			shown := NewSignal(true)
			disabled := NewSignal(false)
			hidden := NewSignal(false)
			invisible := NewSignal(false)
			inert := NewSignal(false)
			var c *Context
			var btn Element
			tt := NewTester(func() {
				c = Current()
				body := func() {
					TextInput(text).Label("Search").Style(style.Width(200), style.Height(40))
					Show(shown.Get, func() {
						st := style.Dynamic(func() style.Attr {
							if tc.name == "invisible" {
								return style.Invisible(invisible.Get())
							}
							return style.Attr{}
						})
						if tc.name == "exiting" {
							st = style.Of(st, style.Exit(style.Opacity(0)), Animate(exitFade))
						}
						btn = Button("suggestion").
							Disabled(disabled.Get).
							Hidden(hidden.Get).
							IgnoreInput(inert.Get).
							Style(st).
							OnClick(func() {
								text.Set("suggestion")
								switch tc.name {
								case "removed", "removed-in-scroller", "exiting":
									shown.Set(false)
								case "disabled":
									disabled.Set(true)
								case "hidden":
									hidden.Set(true)
								case "invisible":
									invisible.Set(true)
								case "inert":
									inert.Set(true)
								}
							})
					})
					if tc.inScroll {
						Box().Style(style.Height(400))
					}
				}
				if tc.inScroll {
					Column().Style(style.Width(style.Fill), style.Height(200), style.Overflow(style.Scroll)).Children(body)
				} else {
					body()
				}
			}, 300, 200)
			t.Cleanup(tt.Close)

			tap := func(label string) {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok {
					t.Fatalf("no %q", label)
				}
				tt.FingerDown(r.Center())
				tt.FingerUp(r.Center())
				tt.Frame()
			}
			tap("Search")
			if !c.FocusTakesText() || !tt.h.input.Active {
				t.Fatalf("the input has no focus: takesText=%v active=%v", c.FocusTakesText(), tt.h.input.Active)
			}
			tap("suggestion")
			if text.Peek() != "suggestion" {
				t.Fatalf("OnClick did not run: text=%q", text.Peek())
			}
			if menu, _ := tt.EditMenu(); c.FocusTakesText() || tt.h.input.Active || len(menu) != 0 {
				t.Fatalf("input still focused: takesText=%v active=%v editMenu=%q", c.FocusTakesText(), tt.h.input.Active, menu)
			}
			if tc.stay {
				if tt.e.focused != btn.id {
					t.Fatalf("expected focus on button %d, got %d", btn.id, tt.e.focused)
				}
			} else if tt.e.focused != 0 {
				t.Fatalf("expected focus cleared to 0, got %d", tt.e.focused)
			}
		})
	}
}

// If a button removed by its OnClick explicitly moves focus to another element,
// lifting the finger keeps focus there instead of clearing it.
func TestTouchTapRemovedButtonRespectsClickFocus(t *testing.T) {
	text, other, shown := NewSignal(""), NewSignal(""), NewSignal(true)
	var otherInput Element
	tt := NewTester(func() {
		TextInput(text).Label("Search")
		otherInput = TextInput(other).Label("Next")
		Show(shown.Get, func() {
			Button("suggestion").OnClick(func() {
				shown.Set(false)
				otherInput.Focus()
			})
		})
	}, 300, 200)
	t.Cleanup(tt.Close)

	r, _ := tt.Find("Search")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Frame()

	s, _ := tt.Find("suggestion")
	tt.FingerDown(s.Center())
	tt.FingerUp(s.Center())
	tt.Frame()

	if tt.e.focused != otherInput.id {
		t.Fatalf("expected focus on Next (%d), got %d", otherInput.id, tt.e.focused)
	}
}

// A button removed (and its node slot recycled) while a finger is down does
// not focus the unrelated node that reused its ID when the finger lifts, and
// still blurs the text input.
func TestTouchTapButtonRecycledBeforeLiftBlursTextInput(t *testing.T) {
	text := NewSignal("")
	stage := NewSignal(0)
	var replacement Element
	tt := NewTester(func() {
		TextInput(text).Label("Search")
		Show(func() bool { return stage.Get() == 0 }, func() {
			Button("old").OnClick(func() {})
		})
		Show(func() bool { return stage.Get() == 1 }, func() {
			replacement = Button("new").OnClick(func() {})
		})
	}, 300, 200)
	t.Cleanup(tt.Close)

	r, _ := tt.Find("Search")
	tt.FingerDown(r.Center())
	tt.FingerUp(r.Center())
	tt.Frame()

	oldBtn, _ := tt.Find("old")
	tt.FingerDown(oldBtn.Center())
	// Remove old button and run a frame so its node slot is recycled, then mount a new one.
	stage.Set(2)
	tt.Frame()
	stage.Set(1)
	tt.Frame()
	tt.FingerUp(oldBtn.Center())
	tt.Frame()

	if tt.e.focused != 0 || tt.h.input.Active {
		t.Fatalf("expected focus cleared (0, inactive), got focused=%d (replacement=%d) active=%v", tt.e.focused, replacement.id, tt.h.input.Active)
	}
}
