package reactive

import (
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

// A branch made by a watch's apply, as a Show's, is a component's body:
// a read there is reported as untracked, as at the top.
func TestUntrackedReadInsideWatchBranch(t *testing.T) {
	s := NewSignal(0)
	show := NewSignal(true)
	reports := 0
	UntrackedRead = func() { reports++ }
	defer func() { UntrackedRead = nil }()
	root(t, func() {
		NewWatch(show.Get, func(on, _ bool) {
			branch := NewOwner()
			branch.Run(func() { s.Get() })
		}, func(a, b bool) bool { return a == b })
	})
	if reports != 1 {
		t.Errorf("reads in a branch reported %d times, want 1", reports)
	}
	// Untrack still keeps it quiet.
	reports = 0
	root(t, func() { Untrack(func() int { return s.Get() }) })
	if reports != 0 {
		t.Errorf("an untracked read reported %d times, want 0", reports)
	}
}

// A memo whose computation panics in its turn of a flush, the panic taken
// by an error boundary, computes again when what it read changes.
func TestCaughtMemoPanicRecovers(t *testing.T) {
	a := NewSignal(0)
	var got []int
	root(t, func() {
		b := NewOwner()
		b.OnError(func(any) {})
		b.Run(func() {
			m := NewMemo(func() int {
				if a.Get() == 1 {
					panic("boom")
				}
				return a.Get() * 10
			})
			NewEffect(func() { got = append(got, m.Get()) })
		})
	})
	a.Set(1)
	a.Set(2)
	if len(got) != 2 || got[1] != 20 {
		t.Errorf("effect saw %v, want [0 20]", got)
	}
}

// A child whose cleanup panics does not keep its siblings or its parent's
// cleanups from going, and the parent ends disposed.
func TestDisposeSurvivesChildCleanupPanic(t *testing.T) {
	parent := NewRoot()
	var ran []string
	parent.Run(func() {
		OnCleanup(func() { ran = append(ran, "parent") })
		a := NewOwner()
		a.Run(func() { OnCleanup(func() { ran = append(ran, "a") }) })
		b := NewOwner()
		b.Run(func() { OnCleanup(func() { panic("boom") }) })
	})
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Errorf("recovered %v, want boom", r)
			}
		}()
		parent.Dispose()
	}()
	if !parent.isDisposed() {
		t.Error("the parent is not disposed")
	}
	if len(ran) != 2 || ran[0] != "a" || ran[1] != "parent" {
		t.Errorf("cleanups ran %v, want [a parent]", ran)
	}
}

// failsToClose is a cleanup that panics, by a name to find in a stack.
//
//go:noinline
func failsToClose() { panic("boom") }

// What recovers the panic of a cleanup finds the cleanup in the stack,
// whatever is left to dispose: siblings, cleanups, and the owners around.
func TestCleanupPanicKeepsItsStack(t *testing.T) {
	parent := NewRoot()
	var ran []string
	left := func(name string) {
		OnCleanup(func() {
			ran = append(ran, name)
			panic(name) // dropped: the first goes on
		})
	}
	parent.Run(func() {
		left("parent")
		NewOwner().Run(func() { left("before") })
		NewOwner().Run(func() {
			left("beside")
			OnCleanup(failsToClose)
		})
	})
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Errorf("recovered %v, want boom", r)
			}
			if stack := string(debug.Stack()); !strings.Contains(stack, "failsToClose") {
				t.Errorf("the stack does not say which cleanup panicked:\n%s", stack)
			}
		}()
		parent.Dispose()
	}()
	if want := []string{"beside", "before", "parent"}; !slices.Equal(ran, want) {
		t.Errorf("cleanups ran %v, want %v", ran, want)
	}
	if !parent.isDisposed() || len(parent.owned) != 0 || len(parent.cleanupsSlice()) != 0 {
		t.Errorf("the parent is left disposed %v, owning %d, with %d cleanups", parent.isDisposed(), len(parent.owned), len(parent.cleanupsSlice()))
	}
	if rt.owner != nil || rt.untracked {
		t.Error("the disposal's scope lasts after it")
	}
}

// A cleanup that reads a signal, run as an effect disposes an owner,
// subscribes the effect to nothing.
func TestCleanupRunsUntracked(t *testing.T) {
	a := NewSignal(0)
	other := NewSignal(0)
	runs := 0
	branch := NewRoot()
	branch.Run(func() { OnCleanup(func() { other.Get() }) })
	root(t, func() {
		NewEffect(func() {
			runs++
			if a.Get() == 1 {
				branch.Dispose()
			}
		})
	})
	a.Set(1)
	runs = 0
	other.Set(1)
	if runs != 0 {
		t.Errorf("the effect ran %d times for a signal only a cleanup read", runs)
	}
}

// A cleanup of an effect that panics goes to the effect's error boundary.
func TestEffectCleanupPanicIsCaught(t *testing.T) {
	a := NewSignal(0)
	var caught []any
	root(t, func() {
		b := NewOwner()
		b.OnError(func(err any) { caught = append(caught, err) })
		b.Run(func() {
			NewEffect(func() {
				if a.Get() == 0 {
					OnCleanup(func() { panic("boom") })
				}
			})
		})
	})
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("the panic went on: %v", r)
			}
		}()
		a.Set(1)
	}()
	if len(caught) != 1 {
		t.Errorf("caught %v, want [boom]", caught)
	}
}

// Clearing or replacing a set wakes only the readers of keys that
// changed, whatever other keys are followed.
func TestSetClearReplaceWakeChangedKeys(t *testing.T) {
	s := NewSet(1, 2)
	runs := map[int]int{}
	root(t, func() {
		for k := range 5 {
			NewEffect(func() { s.Has(k); runs[k]++ })
		}
	})
	clear(runs)
	s.Replace(2, 3)
	if runs[1] != 1 || runs[2] != 0 || runs[3] != 1 || runs[0]+runs[4] != 0 {
		t.Errorf("Replace woke %v", runs)
	}
	clear(runs)
	s.Clear()
	if runs[2] != 1 || runs[3] != 1 || runs[0]+runs[1]+runs[4] != 0 {
		t.Errorf("Clear woke %v", runs)
	}
}
