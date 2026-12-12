package reactive

import (
	"slices"
	"testing"
)

// AfterFlush runs what effects defer once the queue of the flush they
// run in is empty, in the flush: what it writes wakes effects that run
// before the flush ends, and out of a flush it runs at once.
func TestAfterFlush(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	var log []string
	root(t, func() {
		NewEffect(func() {
			v := a.Get()
			if Flushing() {
				AfterFlush(func() {
					log = append(log, "after")
					b.Set(v * 10)
				})
			}
		})
		NewEffect(func() { log = append(log, "a"); _ = a.Get() })
		NewEffect(func() { log = append(log, "b"); _ = b.Get() })
	})
	log = nil
	a.Set(1)
	if want := []string{"a", "after", "b"}; !slices.Equal(log, want) {
		t.Fatalf("a flush ran %v, want %v", log, want)
	}
	if b.Peek() != 10 {
		t.Fatalf("b is %d, want what AfterFlush wrote", b.Peek())
	}
	ran := false
	AfterFlush(func() { ran = true })
	if !ran {
		t.Fatal("out of a flush, AfterFlush did not run its function at once")
	}
}

// A function AfterFlush runs that panics leaves those after it for the
// next flush.
func TestAfterFlushPanic(t *testing.T) {
	s := NewSignal(0)
	var ran []int
	root(t, func() {
		NewEffect(func() {
			if v := s.Get(); v == 1 {
				AfterFlush(func() { panic("boom") })
				AfterFlush(func() { ran = append(ran, v) })
			}
		})
	})
	func() {
		defer func() { recover() }()
		s.Set(1)
	}()
	if len(ran) != 0 {
		t.Fatalf("ran %v past the panic", ran)
	}
	s.Set(2)
	if !slices.Equal(ran, []int{1}) {
		t.Fatalf("the next flush ran %v, want what the panic left", ran)
	}
}
