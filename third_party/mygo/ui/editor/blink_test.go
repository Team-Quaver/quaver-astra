package editor

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// What the app does to the selections between frames shows the caret for
// a whole blink, as a move by the keys does, however long the last frame
// is past.
func TestCodeEditorCaretShowsAfterTheAppMovesIt(t *testing.T) {
	for _, change := range []struct {
		name string
		do   func(st *State)
	}{
		{"set selections", func(st *State) { st.GoTo(Pos{Line: 1, Col: 2}) }},
		{"insert", func(st *State) { st.Insert("x") }},
	} {
		t.Run(change.name, func(t *testing.T) {
			for _, wait := range []time.Duration{blinkInterval - 10*time.Millisecond, blinkInterval * 3 / 2} {
				ct := newEditorTest(t, "", "|one\ntwo\nthree")
				tt := ct.tt
				tt.Advance(wait)
				change.do(ct.st)
				tt.Frame()
				shown := bytes.Clone(tt.Image().Pix)
				tt.Advance(blinkInterval - 20*time.Millisecond) // a frame is 16ms of the Tester
				if !bytes.Equal(tt.Image().Pix, shown) {
					t.Fatalf("%v after the first frame: the caret blinks off before a whole blink", wait)
				}
				tt.Advance(20 * time.Millisecond)
				if bytes.Equal(tt.Image().Pix, shown) {
					t.Fatalf("%v after the first frame: the caret does not blink off after a whole blink", wait)
				}
			}
		})
	}
}

// A focused editor's caret blinks for blinkFor, then stays shown so the
// window sleeps; input, a focus change or a cursor-shape switch restarts
// blinking for another blinkFor.
func TestCodeEditorCaretStopsBlinkingAfterIdle(t *testing.T) {
	ct := newEditorTest(t, "", "|package a\n")
	tt := ct.tt
	shown := bytes.Clone(tt.Image().Pix)

	// Blinks initially.
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret did not blink off")
	}

	assertSettled := func(what string, wantShown []byte) {
		t.Helper()
		tt.Advance(blinkFor + time.Second)
		if !bytes.Equal(tt.Image().Pix, wantShown) {
			t.Fatalf("%s: the caret did not stay shown once blinking stopped", what)
		}
		if tt.FramePending() {
			t.Fatalf("%s: frame still pending after %v idle", what, blinkFor)
		}
		if d, ok := tt.NextTimer(); ok {
			t.Fatalf("%s: timer still armed (%v) after %v idle", what, d, blinkFor)
		}
		from := tt.Stats().Frames
		tt.Advance(10 * time.Second)
		if got := tt.Stats().Frames - from; got != 0 {
			t.Fatalf("%s: %d frames in 10 s after %v idle, want 0", what, got, blinkFor)
		}
	}

	assertSettled("initial focus", shown)

	// Moving the caret restarts blinking, then settles again.
	ct.key(0, ui.KeyRight)
	afterMove := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, afterMove) {
		t.Fatal("after idle: moving the caret did not restart blinking")
	}
	assertSettled("after key move", afterMove)

	// App-driven move restarts blinking, then settles again.
	ct.st.GoTo(Pos{Line: 0, Col: 0})
	tt.Frame()
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle: GoTo did not restart blinking")
	}
	assertSettled("after GoTo", shown)

	// Losing and regaining focus restarts blinking, then settles again.
	tt.SetFocused(false)
	tt.SetFocused(true)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle: refocusing did not restart blinking")
	}
	assertSettled("after refocus", shown)

	// Switching from CursorNone back to CursorBar after idle restarts blinking.
	ct.st.CursorShape = CursorNone
	tt.Frame()
	tt.Advance(blinkFor + time.Second)
	ct.st.CursorShape = CursorBar
	tt.Frame()
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("after idle with CursorNone: switching back to CursorBar did not restart blinking")
	}
	assertSettled("after CursorNone -> CursorBar", shown)
}
