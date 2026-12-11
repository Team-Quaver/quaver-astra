package ui

import "testing"

// The window's text input state is told to the platform once while it
// does not change: frames without an edit leave IMM32 and the other
// backends alone (#3303).
func TestSetTextInputCalledOnlyOnChange(t *testing.T) {
	tt := NewTester(func() {
		TextInput(NewSignal("")).AutoFocus()
	}, 300, 100)
	tt.Frame()
	idle := tt.h.inputCalls
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if got := tt.h.inputCalls - idle; got > 0 {
		t.Fatalf("setTextInput %d times across 5 unchanged frames", got)
	}
	// An edit is a change: the platform hears of it.
	tt.Type("a")
	if got := tt.h.inputCalls - idle; got <= 0 {
		t.Fatal("typing did not reach the platform's text input state")
	}
	idle = tt.h.inputCalls
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if got := tt.h.inputCalls - idle; got > 0 {
		t.Fatalf("setTextInput %d times across 3 unchanged frames after an edit", got)
	}
	// Losing the focus turns it off; taking it back turns it on, even to
	// the state it last had.
	tt.SetFocused(false)
	off := tt.h.inputCalls
	tt.SetFocused(true)
	if got := tt.h.inputCalls - off; got <= 0 {
		t.Fatal("refocus did not turn the platform's text input back on")
	}
}
