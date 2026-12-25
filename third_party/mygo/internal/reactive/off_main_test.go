//go:build !mygo_noinspector

package reactive

import "testing"

// Every write is asked about, and a read outside any memo or effect, and a
// memo's Peek, which may compute it; a read in them, the hot path, is not.
func TestUsedOffMain(t *testing.T) {
	var reads, writes int
	UsedOffMain = func(write bool) bool {
		if write {
			writes++
		} else {
			reads++
		}
		return false
	}
	defer func() { UsedOffMain = nil }()
	count := func(name string, wantReads, wantWrites bool, fn func()) {
		t.Helper()
		reads, writes = 0, 0
		fn()
		if reads > 0 != wantReads || writes > 0 != wantWrites {
			t.Errorf("%s: %d reads and %d writes asked about, want reads %v, writes %v", name, reads, writes, wantReads, wantWrites)
		}
	}
	s := NewSignal(0)
	m := NewMemo(func() int { return s.Get() * 2 })
	st := NewStore(storeModel{})
	set := NewSet[int]()
	a := NewAsync[int]()
	count("Signal.Get", true, false, func() { s.Get() })
	count("Memo.Get", true, false, func() { m.Get() })
	count("Memo.Peek", true, false, func() { m.Peek() })
	count("Store.Get", true, false, func() { st.Get() })
	count("Set.Has", true, false, func() { set.Has(1) })
	count("Signal.Set", false, true, func() { s.Set(1) })
	count("Signal.Update", false, true, func() { s.Update(func(v int) int { return v + 1 }) })
	count("Memo.Set", false, true, func() { m.Set(5) })
	count("Store.Update", false, true, func() { st.Update(func(m *storeModel) { m.Name = "a" }) })
	count("Set.Add", false, true, func() { set.Add(1) })
	count("Async.Resolve", false, true, func() { a.Resolve(1) })
	count("Async.Get", true, false, func() { a.Get() })
	root(t, func() {
		count("Signal.Get in an effect", false, false, func() {
			NewEffect(func() { s.Get(); m.Get() })
		})
	})
}

// A read on another goroutine as a component's body runs is that
// goroutine's, not one the body reads once.
func TestUsedOffMainIsNoUntrackedRead(t *testing.T) {
	off, untracked := false, 0
	UsedOffMain = func(bool) bool { return off }
	UntrackedRead = func() { untracked++ }
	defer func() { UsedOffMain, UntrackedRead = nil, nil }()
	s := NewSignal(0)
	root(t, func() {
		off = true
		s.Get()
		off = false
		if untracked != 0 {
			t.Errorf("a goroutine's read is reported as the body's")
		}
		s.Get()
		if untracked != 1 {
			t.Errorf("the body's read is reported %d times, want 1", untracked)
		}
	})
}
