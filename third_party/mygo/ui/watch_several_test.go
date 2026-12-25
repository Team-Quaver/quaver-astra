package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/reactive"
)

// A WatchFunc whose compute reads several signals, memos and Selects and
// returns struct{}, with a nil equal, applies whenever one of them
// changed, and only then: a Set of an equal value, a memo or Select that
// computed the same, and an Update of a part nothing reads wake nothing,
// as a Watch of a struct of their values would, with no struct to name.
func TestWatchSeveralReaders(t *testing.T) {
	hover := NewSignal(false)
	count := NewSignal(0)
	even := NewMemo(func() bool { return count.Get()%2 == 0 })
	type model struct {
		Keys  []string
		Other int
	}
	st := NewStore(model{Keys: []string{"a"}})
	keys := st.Select(func(m *model) int { return len(m.Keys) })
	applied := 0
	tt := NewTester(func() {
		WatchFunc(func() struct{} {
			hover.Get()
			even.Get()
			keys.Get()
			return struct{}{}
		}, func(struct{}, struct{}) { applied++ }, nil)
	}, 100, 100)
	step := func(what string, fn func(), want int) {
		t.Helper()
		before := applied
		fn()
		tt.Frame()
		if got := applied - before; got != want {
			t.Errorf("%s: applied %d times, want %d", what, got, want)
		}
	}
	if applied != 1 {
		t.Fatalf("applied %d times as made, want 1", applied)
	}
	step("an equal Set", func() { hover.Set(false) }, 0)
	step("a Set", func() { hover.Set(true) }, 1)
	step("a memo computing the same", func() { count.Set(2) }, 0)
	step("a memo changing", func() { count.Set(3) }, 1)
	step("an Update the Select cuts off", func() { st.Update(func(m *model) { m.Other++ }) }, 0)
	step("an Update the Select sees", func() { st.Update(func(m *model) { m.Keys = append(m.Keys, "b") }) }, 1)
	step("two changes in one batch", func() { reactive.Batch(func() { hover.Set(false); count.Set(4) }) }, 1)
	if s := tt.StaticEffects(); len(s) != 0 {
		t.Errorf("reported static: %v", s)
	}
}
