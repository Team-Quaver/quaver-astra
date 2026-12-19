package reactive

import (
	"sync/atomic"
	"testing"
)

// useOutside sets an outside value for the test, read with read, and
// returns the function telling of its changes and the owners of the
// bodies that read it.
func useOutside(t *testing.T) (read func() string, changed func(), bodies *[]*Owner) {
	var reads atomic.Uint64
	lang := "en"
	var seen []*Owner
	tell := Outside(&reads, func(o *Owner) { seen = append(seen, o) })
	t.Cleanup(func() { Outside(nil, nil) })
	read = func() string {
		reads.Add(1)
		return lang
	}
	return read, func() { lang = "de"; tell() }, &seen
}

// A memo or effect that reads the outside value runs again as it
// changes; one that does not, and a memo read by one that does, do not.
func TestOutsideRunsReaders(t *testing.T) {
	read, change, _ := useOutside(t)
	plain := NewSignal(1)
	var said, other, outer int
	inner := NewMemo(func() int { other++; return plain.Get() })
	NewEffect(func() { said++; read() })
	NewEffect(func() { outer++; inner.Get() })
	// One that reads it only in a memo it makes depends on it, not the
	// memo's reader.
	var nestedOuter, nestedInner int
	NewEffect(func() {
		nestedOuter++
		NewEffect(func() { nestedInner++; read() })
	})
	change()
	if said != 2 {
		t.Errorf("the reader ran %d times, want 2", said)
	}
	if other != 1 || outer != 1 {
		t.Errorf("what did not read it ran: memo %d, effect %d", other, outer)
	}
	if nestedOuter != 1 || nestedInner != 2 {
		t.Errorf("the effect making a reader ran %d times, the reader %d", nestedOuter, nestedInner)
	}
}

// Untrack's reads make nothing depend on the value, and a body that
// reads it is told of with its owner, its reads not its maker's.
func TestOutsideUntrackAndBodies(t *testing.T) {
	read, change, bodies := useOutside(t)
	var untracked, maker int
	NewEffect(func() {
		untracked++
		Untrack(func() string { return read() })
	})
	var body *Owner
	NewEffect(func() {
		maker++
		body = NewOwner()
		body.Run(func() { read() })
	})
	if len(*bodies) != 1 || (*bodies)[0] != body {
		t.Fatalf("bodies told of: %v, want the one run", *bodies)
	}
	change()
	if untracked != 1 || maker != 1 {
		t.Errorf("ran again: Untrack's reader %d times, the body's maker %d", untracked, maker)
	}
}

// A body made in no other, entered with EnterBody, as a Show's branch
// made as its condition changes, counts its reads of the outside value
// as one Owner.Run runs does; one entered in an effect leaves them to the
// effect, which runs again.
func TestOutsideEnteredBodies(t *testing.T) {
	read, change, bodies := useOutside(t)
	o := NewRoot()
	o.Within(func() {
		b := EnterBody()
		read()
		ExitBody(b)
	})
	if len(*bodies) != 1 || (*bodies)[0] != o {
		t.Errorf("a body entered in no other was told of: %v", *bodies)
	}
	*bodies = nil
	runs := 0
	NewEffect(func() {
		runs++
		b := EnterBody()
		read()
		ExitBody(b)
	})
	change()
	if len(*bodies) != 0 || runs != 2 {
		t.Errorf("a body entered in an effect: told of %d times, the effect ran %d times", len(*bodies), runs)
	}
}

// A body's read it bound (BindOutside) is no reason to make it anew, one
// it did not bind is, and a read made before it is none of its own.
func TestOutsideBoundReads(t *testing.T) {
	read, _, bodies := useOutside(t)
	reads := func() uint64 { return rt.outReads.Load() }
	o := NewRoot()
	o.Run(func() {
		read()
		if !BindOutside(reads()) {
			t.Error("the body's read was not bound")
		}
		if BindOutside(reads()) {
			t.Error("one read was bound twice")
		}
	})
	if len(*bodies) != 0 {
		t.Errorf("a body that bound its read was told of: %v", *bodies)
	}
	o.Run(func() {
		read()
		read()
		BindOutside(reads())
	})
	if len(*bodies) != 1 {
		t.Errorf("a body with a read it did not bind was told of %d times", len(*bodies))
	}
	read()
	before := reads()
	o.Run(func() {
		if BindOutside(before) {
			t.Error("a read made before the body was bound as its own")
		}
	})
	if BindOutside(reads()) {
		t.Error("a read outside any body was bound")
	}

}
