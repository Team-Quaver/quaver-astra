package reactive

import (
	"slices"
	"testing"
)

func TestSetWakesTheKeysThatChange(t *testing.T) {
	s := NewSet(1, 2)
	runs := map[int]int{}
	got := map[int]bool{}
	o := NewOwner()
	lens := 0
	o.Run(func() {
		for k := range 5 {
			Bind(func() bool { runs[k]++; return s.Has(k) }, func(v bool) { got[k] = v })
		}
		NewEffect(func() { s.Len(); lens++ })
	})
	defer o.Dispose()
	clear(runs)
	s.Add(3)
	if runs[3] != 1 || len(runs) != 1 || !got[3] || lens != 2 {
		t.Errorf("adding 3 ran %v, len ran %d", runs, lens)
	}
	clear(runs)
	s.Add(3) // already in: nothing
	s.Replace(2, 4)
	if runs[1] != 1 || runs[3] != 1 || runs[4] != 1 || runs[2] != 0 || got[1] || !got[4] {
		t.Errorf("replacing ran %v, got %v", runs, got)
	}
	clear(runs)
	if !s.Clear() || runs[2] != 1 || runs[4] != 1 || len(runs) != 2 || s.PeekLen() != 0 {
		t.Errorf("clearing ran %v", runs)
	}
	s.Toggle(0)
	if k := s.PeekKeys(); !slices.Equal(k, []int{0}) || !got[0] {
		t.Errorf("keys %v", k)
	}
}

func TestSetForgetsKeysNoOneReads(t *testing.T) {
	s := NewSet[int]()
	o := NewOwner()
	o.Run(func() {
		for k := range 100 {
			Bind(func() bool { return s.Has(k) }, func(bool) {})
		}
	})
	if len(s.entries) != 100 {
		t.Fatalf("%d entries", len(s.entries))
	}
	o.Dispose()
	if len(s.entries) != 0 {
		t.Errorf("%d entries after their readers went", len(s.entries))
	}
}
