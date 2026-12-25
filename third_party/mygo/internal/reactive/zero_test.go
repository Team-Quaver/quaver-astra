package reactive

import "testing"

// Reads of a zero Store write nothing to it, so that a model's zero
// values read before the UI's first write race with nothing: only the
// first write (or Field) readies it, on the UI's goroutine. A zero Signal
// needs no readying.
func TestZeroValuesReadWriteNothing(t *testing.T) {
	var st Store[[]int]
	var sig Signal[int]
	root := NewRoot()
	defer root.Dispose()
	root.Run(func() {
		m := st.Select(func(l *[]int) int { return len(*l) })
		NewEffect(func() { _ = st.Get(); _ = sig.Get(); _ = m.Get() })
		_, _ = st.Peek(), sig.Peek()
	})
	if st.kind != nil {
		t.Fatalf("reads readied the zero store: kind %v", st.kind)
	}
	st.Update(func(l *[]int) { *l = append(*l, 1) })
	sig.Set(1)
	if st.kind == nil {
		t.Fatal("the first write did not ready the zero store")
	}
	if sig.Peek() != 1 || len(st.Peek()) != 1 {
		t.Fatalf("signal %d, store %v", sig.Peek(), st.Peek())
	}
}

// A signal of NewSignalFunc with a nil equal wakes on every Set, even of
// the same value.
func TestSignalFuncNilEqualWakes(t *testing.T) {
	s := NewSignalFunc(1, nil)
	runs := 0
	root := NewRoot()
	defer root.Dispose()
	root.Run(func() { NewEffect(func() { s.Get(); runs++ }) })
	s.Set(1)
	s.Set(1)
	if runs != 3 {
		t.Errorf("%d runs, want 3", runs)
	}
}
