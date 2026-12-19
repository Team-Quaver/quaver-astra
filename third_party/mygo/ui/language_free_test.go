package ui

import (
	"runtime"
	"testing"
	"weak"
)

// liveTesters makes n Testers of view, closing each where closeIt, and
// returns how many of their windows are still reachable after a
// collection.
func liveTesters(n int, closeIt bool, view func()) int {
	ws := make([]weak.Pointer[engine], n)
	for i := range ws {
		tt := NewTester(view, 200, 100)
		if closeIt {
			tt.Close()
		}
		ws[i] = weak.Make(tt.e)
	}
	runtime.GC()
	runtime.GC()
	live := 0
	for _, w := range ws {
		if w.Value() != nil {
			live++
		}
	}
	return live
}

// The windows following the app's language don't keep a Tester, which
// no one closes, from going (#2979); one closed goes too, with a view
// showing messages in the app's language.
func TestTestersGoWithCatalogs(t *testing.T) {
	say, _, _ := translatedApp(t)
	plain := func() {
		for range 20 {
			Text("hello world")
		}
	}
	if live := liveTesters(10, false, plain); live != 0 {
		t.Errorf("%d of 10 Testers never closed stay", live)
	}
	messages := func() {
		Text(say("hello"))
		Text(say("items", 3))
	}
	if live := liveTesters(10, false, messages); live != 0 {
		t.Errorf("%d of 10 Testers never closed, showing messages, stay", live)
	}
	if live := liveTesters(10, true, messages); live != 0 {
		t.Errorf("%d of 10 Testers closed, showing messages, stay", live)
	}
	if len(views) > 1 {
		t.Errorf("the language is followed by %d windows gone", len(views))
	}
}
