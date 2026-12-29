package reactive

import (
	"reflect"
	"testing"
	"unsafe"
)

func structPtrData(t reflect.Type) uintptr {
	var maxEnd uintptr
	var walk func(typ reflect.Type, base uintptr)
	walk = func(typ reflect.Type, base uintptr) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.UnsafePointer, reflect.Map, reflect.Chan, reflect.Func:
			if end := base + typ.Size(); end > maxEnd {
				maxEnd = end
			}
		case reflect.String, reflect.Slice:
			if end := base + unsafe.Sizeof(uintptr(0)); end > maxEnd {
				maxEnd = end
			}
		case reflect.Interface:
			if end := base + typ.Size(); end > maxEnd {
				maxEnd = end
			}
		case reflect.Struct:
			for i := range typ.NumField() {
				f := typ.Field(i)
				walk(f.Type, base+f.Offset)
			}
		case reflect.Array:
			for i := range typ.Len() {
				walk(typ.Elem(), base+uintptr(i)*typ.Elem().Size())
			}
		}
	}
	walk(t, 0)
	return maxEnd
}

func TestSourceNodeSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("size assertions target 64-bit platforms")
	}
	if got := unsafe.Sizeof(sourceNode{}); got != 32 {
		t.Errorf("sizeof(sourceNode) = %d, want 32", got)
	}
	if got := structPtrData(reflect.TypeFor[sourceNode]()); got != 16 {
		t.Errorf("ptrdata(sourceNode) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(node{}); got != 128 {
		t.Errorf("sizeof(node) = %d, want 128", got)
	}
	if got := unsafe.Sizeof(Signal[int]{}); got != 48 {
		t.Errorf("sizeof(Signal[int]) = %d, want 48", got)
	}
	if got := structPtrData(reflect.TypeFor[Signal[int]]()); got != 24 {
		t.Errorf("ptrdata(Signal[int]) = %d, want 24", got)
	}
}

var (
	sinkSigInt *Signal[int]
	sinkSigStr *Signal[string]
)

func TestZeroClosureSignalMemoAndStoreUpdate(t *testing.T) {
	// Escaping NewSignal allocates only the Signal struct (1 alloc, no equal closure).
	if a := testing.AllocsPerRun(50, func() { sinkSigInt = NewSignal(42) }); a != 1 {
		t.Errorf("NewSignal(int) allocs = %v, want 1", a)
	}
	if a := testing.AllocsPerRun(50, func() { sinkSigStr = NewSignal("hi") }); a != 1 {
		t.Errorf("NewSignal(string) allocs = %v, want 1", a)
	}
	sinkSigInt, sinkSigStr = nil, nil

	// NewMemo allocates only the Memo struct (1 alloc, no equal closure) when fn does not escape anew.
	fn := func() int { return 7 }
	o := NewDetached()
	defer o.Dispose()
	o.Run(func() {
		// Pre-grow owned slice so Owner.own doesn't reallocate during measurement.
		for range 8 {
			_ = NewMemo(fn)
		}
	})
	if a := testing.AllocsPerRun(20, func() {
		m := NewMemo(fn)
		m.n.owner = nil
	}); a != 1 {
		t.Errorf("NewMemo(int) allocs = %v, want 1", a)
	}

	// Signal.Set allocates 0 across common scalar types and comparable structs.
	type pair struct{ a, b int }
	si := NewSignal(0)
	ss := NewSignal("a")
	sb := NewSignal(false)
	sf := NewSignal(0.0)
	sp := NewSignal(pair{1, 2})
	sv := 1
	sptr := NewSignal(&sv)
	step := 0
	if a := testing.AllocsPerRun(50, func() {
		step++
		si.Set(step)
		si.Set(step)
		if step%2 == 0 {
			ss.Set("a")
		} else {
			ss.Set("b")
		}
		sb.Set(step%2 == 0)
		sf.Set(float64(step))
		sp.Set(pair{step, step})
		sptr.Set(&sv)
	}); a != 0 {
		t.Errorf("Signal.Set allocs = %v, want 0", a)
	}

	// Store.Update allocates 0 (no Batch closure).
	type model struct{ n int }
	st := NewStore(model{n: 1})
	st.Update(func(m *model) { m.n = 2 })
	upd := func(m *model) { m.n++ }
	if a := testing.AllocsPerRun(50, func() { st.Update(upd) }); a != 0 {
		t.Errorf("Store.Update allocs = %v, want 0", a)
	}

	// Set.Set allocates 0 (no Batch closure).
	set := NewSet(1, 2)
	set.Add(3)
	set.Delete(3)
	toggle := false
	if a := testing.AllocsPerRun(50, func() {
		toggle = !toggle
		set.Set(3, toggle)
	}); a != 0 {
		t.Errorf("Set.Set allocs = %v, want 0", a)
	}
}

type disposerRunner struct {
	eff      RunnerEffect
	sig      *Signal[int]
	runs     int
	disposed int
}

func (r *disposerRunner) RunEffect() {
	_ = r.sig.Get()
	r.runs++
}

func (r *disposerRunner) DisposeEffect() {
	r.disposed++
}

func TestRunnerEffectDisposer(t *testing.T) {
	sig := NewSignal(0)
	o := NewDetached()
	var r disposerRunner
	r.sig = sig
	o.Run(func() {
		InitRunnerEffect(&r.eff, &r)
	})
	if r.runs != 1 || r.disposed != 0 {
		t.Fatalf("after mount: runs=%d disposed=%d, want 1, 0", r.runs, r.disposed)
	}
	sig.Set(1)
	if r.runs != 2 || r.disposed != 0 {
		t.Fatalf("after set: runs=%d disposed=%d, want 2, 0", r.runs, r.disposed)
	}
	o.Dispose()
	if r.disposed != 1 {
		t.Fatalf("after owner dispose: disposed=%d, want 1", r.disposed)
	}
	// Idempotent on second dispose.
	r.eff.Dispose()
	if r.disposed != 1 {
		t.Fatalf("after second dispose: disposed=%d, want 1", r.disposed)
	}
	sig.Set(2)
	if r.runs != 2 {
		t.Fatalf("ran after dispose: runs=%d, want 2", r.runs)
	}
}
