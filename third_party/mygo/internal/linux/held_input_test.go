//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"
	"testing"
)

// The input of native UI that comes while a read of the clipboard runs
// the main loop is handled after it, in order, before the input after
// it; what a held event's own read holds comes after the rest.
func TestHeldInputOrder(t *testing.T) {
	saved := gIdleAddFull
	defer func() { gIdleAddFull = saved }()
	queued := 0
	gIdleAddFull = func(_ int32, _, _, _ ptr) uint32 { queued++; return 1 }

	var got []string
	input := func(name string, then func()) {
		fn := func() {
			got = append(got, name)
			if then != nil {
				then()
			}
		}
		if inputHeld() {
			holdInput(fn)
		} else {
			fn()
		}
	}
	// read is await's bookkeeping around the input that comes while it
	// runs the main loop.
	read := func(during func()) {
		awaiting++
		during()
		awaiting--
		releaseInput()
	}

	input("ctrl+v", func() {
		read(func() {
			input("b", func() {
				// b's handling reads in turn: d, coming then, is after c.
				read(func() { input("d", nil) })
			})
			input("c", nil)
		})
		got = append(got, "pasted")
	})
	if !slices.Equal(got, []string{"ctrl+v", "pasted"}) || queued != 1 {
		t.Fatalf("after the read: ran %v, %d releases queued; want [ctrl+v pasted], 1", got, queued)
	}
	// Input before the release ran waits behind what was held.
	input("e", nil)
	runHeldInput()
	if want := []string{"ctrl+v", "pasted", "b", "c", "e", "d"}; !slices.Equal(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
	if inputHeld() || len(heldInput) != 0 {
		t.Fatalf("input still held: %d", len(heldInput))
	}
	runHeldInput() // the release b's read queued
	input("f", nil)
	if got[len(got)-1] != "f" {
		t.Fatalf("f was held after the release: %v", got)
	}
}
