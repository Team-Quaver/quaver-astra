package reactive

import (
	goruntime "runtime"
	"sync/atomic"
	"testing"
	"unsafe"
	"weak"
)

func TestStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("size assertions target 64-bit platforms")
	}
	if got := unsafe.Sizeof(node{}); got != 128 {
		t.Errorf("sizeof(node) = %d, want 128", got)
	}
	if got := unsafe.Sizeof(link{}); got != 56 {
		t.Errorf("sizeof(link) = %d, want 56", got)
	}
	if got := unsafe.Sizeof(Owner{}); got > 96 {
		t.Errorf("sizeof(Owner) = %d, want <= 96", got)
	}
}

// TestLinkPoolGCIsolation verifies that an unclosed root Owner with live
// links is never pinned by a global link freelist or shared slab.
func TestLinkPoolGCIsolation(t *testing.T) {
	makeLeaked := func() weak.Pointer[Owner] {
		s := NewSignal(0)
		o := NewDetached()
		o.Run(func() {
			for range 10 {
				Bind(s.Get, func(int) {})
			}
		})
		return weak.Make(o)
	}
	ws := make([]weak.Pointer[Owner], 8)
	for i := range ws {
		ws[i] = makeLeaked()
	}
	goruntime.GC()
	goruntime.GC()
	for i, w := range ws {
		if w.Value() != nil {
			t.Errorf("unclosed root owner %d was retained across GC", i)
		}
	}
}

// TestLinkPoolSurvivingChildRoot checks that a NewRoot child outliving its
// parent root keeps working safely after parent.Dispose, and that slabs are
// only returned to rt.freeSlabs once all links are unsubscribed.
func TestLinkPoolSurvivingChildRoot(t *testing.T) {
	s := NewSignal(1)
	var child Owner
	var got []int

	parent := NewDetached()
	parent.Run(func() {
		InitRoot(&child)
		Bind(s.Get, func(int) {})
	})
	child.Run(func() {
		Bind(s.Get, func(v int) { got = append(got, v) })
	})

	parent.Dispose()
	if p := parent.linkPool(); p == nil || p.live != 1 || !p.disposed {
		t.Fatalf("after parent.Dispose with live child: links=%+v", p)
	}

	// Allocate another root to ensure it cannot reuse parent's active slab.
	other := NewDetached()
	other.Run(func() {
		for range 300 {
			Bind(s.Get, func(int) {})
		}
	})

	s.Set(2)
	s.Set(3)
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("child binding saw %v, want [1 2 3]", got)
	}

	child.Dispose()
	if p := parent.linkPool(); p != nil {
		t.Fatalf("parent.links not released once child disposed (live=%d)", p.live)
	}
	other.Dispose()

	// Creating a new binding under a child whose ancestor root is already
	// disposed must still work and clean up when the child disposes.
	var late Owner
	InitRootUnder(&late, parent)
	lateVal := 0
	late.Run(func() {
		Bind(s.Get, func(v int) { lateVal = v })
	})
	s.Set(4)
	if lateVal != 4 {
		t.Fatalf("late child binding saw %d, want 4", lateVal)
	}
	late.Dispose()
	if p := parent.linkPool(); p != nil {
		t.Fatalf("parent.links not released after late child disposed")
	}
	Trim()
	if len(rt.freeSlabs) != 0 || rt.freeLinks != nil || rt.freeLinksN != 0 {
		t.Fatalf("Trim did not release freeSlabs/freeLinks: slabs=%d freeLinksN=%d", len(rt.freeSlabs), rt.freeLinksN)
	}
}

// TestLinkStatsPreserved checks that Stats.Links counts new links across slab
// allocations and slab reuse accurately.
func TestLinkStatsPreserved(t *testing.T) {
	s := NewSignal(0)
	for pass := range 2 {
		before := ReadStats().Links
		o := NewDetached()
		o.Run(func() {
			for range 300 {
				Bind(s.Get, func(int) {})
			}
		})
		if got := ReadStats().Links - before; got != 300 {
			t.Fatalf("pass %d: Links delta = %d, want 300", pass, got)
		}
		o.Dispose()
	}
}

// TestOwnerSBOSpillClearsInlineBuffer checks that ownedBuf handles up to its
// inline capacity without heap allocation, clears ownedBuf upon spilling to
// the heap so GC does not retain compacted items, and clears ownedBuf on
// disposeOwned.
func TestOwnerSBOSpillClearsInlineBuffer(t *testing.T) {
	s := NewSignal(0)
	o := NewDetached()
	defer o.Dispose()

	var first *Effect
	o.Run(func() {
		first = NewEffect(func() { s.Get() })
		NewEffect(func() { s.Get() })
	})
	if len(o.owned) != 2 || &o.owned[0] != &o.ownedBuf[0] {
		t.Fatalf("2 owned nodes should stay inline in ownedBuf")
	}

	// Spill past inline capacity.
	o.Run(func() {
		NewEffect(func() { s.Get() })
	})
	if len(o.owned) != 3 || &o.owned[0] == &o.ownedBuf[0] {
		t.Fatalf("3rd owned node should spill to heap slice")
	}
	for i, item := range o.ownedBuf {
		if item.n != nil || item.owner != nil {
			t.Fatalf("ownedBuf[%d] not cleared after spill: %+v", i, item)
		}
	}

	// Dispose the first effect and trigger compaction; first should become
	// collectible even while o stays alive.
	w := weak.Make(first)
	first.Dispose()
	first = nil
	o.Run(func() {
		for range 20 {
			e := NewEffect(func() {})
			e.Dispose()
		}
		NewEffect(func() {})
	})
	goruntime.GC()
	goruntime.GC()
	if w.Value() != nil {
		t.Fatal("disposed effect was retained by owner after spill and compaction")
	}
}

// TestOwnerSBODisposeOwnedClearsInline checks that disposeOwned clears inline
// slots so re-running effects do not retain old child effects, while reusing
// ownedBuf with zero slice allocations.
func TestOwnerSBODisposeOwnedClearsInline(t *testing.T) {
	tick := NewSignal(0)
	var innerRef weak.Pointer[Effect]
	o := NewDetached()
	defer o.Dispose()
	var outer *Effect
	o.Run(func() {
		outer = NewEffect(func() {
			v := tick.Get()
			e := NewEffect(func() {})
			if v == 0 {
				innerRef = weak.Make(e)
			}
		})
	})
	if outer.n.inner == nil || &outer.n.inner.owned[0] != &outer.n.inner.ownedBuf[0] {
		t.Fatal("inner owner did not use inline ownedBuf")
	}
	tick.Set(1)
	goruntime.GC()
	goruntime.GC()
	if innerRef.Value() != nil {
		t.Fatal("previous inner effect retained in inline ownedBuf after rerun")
	}
	if &outer.n.inner.owned[0] != &outer.n.inner.ownedBuf[0] {
		t.Fatal("inner owner stopped reusing inline ownedBuf after rerun")
	}
}

// TestInitRootAndEnterRun checks value-embedded Owner initialization,
// EnterRun/ExitRun panic safety, and outside-read tracking parity with Run.
func TestInitRootAndEnterRun(t *testing.T) {
	var reads atomic.Uint64
	var bodyOwners []*Owner
	Outside(&reads, func(o *Owner) { bodyOwners = append(bodyOwners, o) })
	defer Outside(nil, nil)

	parent := NewDetached()
	parent.SetScope("win-scope")
	defer parent.Dispose()

	type holder struct {
		owner Owner
	}
	h := &holder{}
	InitRootUnder(&h.owner, parent)
	if !h.owner.isRoot() || h.owner.up != parent || h.owner.depth != parent.depth+1 || h.owner.scope == nil || h.owner.scope.v != "win-scope" {
		t.Fatalf("InitRootUnder mismatch: %+v", h.owner)
	}

	// Normal EnterRun / ExitRun records an outside read as Run does.
	func() {
		rs := h.owner.EnterRun()
		defer h.owner.ExitRun(&rs, false)
		reads.Add(1)
		h.owner.ExitRun(&rs, true)
	}()
	if len(bodyOwners) != 1 || bodyOwners[0] != &h.owner {
		t.Fatalf("bodyOwners = %v, want [&h.owner]", bodyOwners)
	}

	// Panic inside EnterRun restores runtime state and does not report body.
	func() {
		defer func() { _ = recover() }()
		rs := h.owner.EnterRun()
		defer h.owner.ExitRun(&rs, false)
		reads.Add(1)
		panic("boom")
	}()
	if len(bodyOwners) != 1 {
		t.Fatalf("panicking EnterRun reported body: %v", bodyOwners)
	}
	if rt.owner != nil || rt.observer != nil || rt.owned || outBody.on {
		t.Fatalf("runtime state leaked after panicking EnterRun")
	}
	h.owner.Dispose()
}

type testElemRow struct {
	list  *[]storeTodo
	idx   int
	moved int
	store Store[storeTodo]
}

func (r *testElemRow) ElemPtr() *storeTodo { return &(*r.list)[r.idx] }
func (r *testElemRow) ElemMoved()          { r.moved++ }

// TestStoreInitElementAndAttachSource verifies value-embedded Store rows using
// ElementSource with zero per-row closures.
func TestStoreInitElementAndAttachSource(t *testing.T) {
	st := NewStore([]storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}})
	list := st.Peek()
	view := AddView(st, testStoreView{})

	r := &testElemRow{list: &list, idx: 0}
	InitElement(&r.store, view, r, KindOf[storeTodo]())

	var seen []string
	o := NewDetached()
	defer o.Dispose()
	o.Run(func() {
		title := r.store.Select(func(v *storeTodo) string { return v.Title })
		NewEffect(func() { seen = append(seen, title.Get()) })
	})

	r.store.Update(func(v *storeTodo) { v.Title = "A" })
	if r.moved != 1 || list[0].Title != "A" {
		t.Fatalf("Update via InitElement: moved=%d title=%q", r.moved, list[0].Title)
	}
	if len(seen) != 2 || seen[1] != "A" {
		t.Fatalf("seen = %v, want [a A]", seen)
	}

	Detach(&r.store, list[0])
	list[0].Title = "detached-edit"
	if got := r.store.Peek().Title; got != "A" {
		t.Fatalf("detached store returned %q, want frozen A", got)
	}
	r.store.Update(func(v *storeTodo) { v.Title = "ignored" })
	if list[0].Title != "detached-edit" {
		t.Fatal("Update on detached store mutated backing slice")
	}

	AttachSource(&r.store, r)
	if got := r.store.Peek().Title; got != "detached-edit" || len(seen) != 3 || seen[2] != "detached-edit" {
		t.Fatalf("AttachSource: peek=%q seen=%v", got, seen)
	}
}

type testStoreView struct{}

func (testStoreView) Diff() bool   { return false }
func (testStoreView) Stale() bool  { return false }
func (testStoreView) Moving() bool { return false }

type testRunner struct {
	eff    RunnerEffect
	src    *Signal[int]
	sink   *Signal[int]
	values []int
}

func (r *testRunner) RunEffect() {
	v := r.src.Get()
	u := EnterUntrack()
	defer ExitUntrack(u)
	r.values = append(r.values, v)
	r.sink.Set(v * 2)
}

// TestRunnerEffectAndUntrack verifies InitRunnerEffect tracks reads, lets the
// apply half write signals inside EnterUntrack/ExitUntrack without triggering
// WriteInOwnedScope, and disposes cleanly.
func TestRunnerEffectAndUntrack(t *testing.T) {
	writes := 0
	WriteInOwnedScope = func() { writes++ }
	defer func() { WriteInOwnedScope = nil }()

	src := NewSignal(3)
	sink := NewSignal(0)
	r := &testRunner{src: src, sink: sink}

	o := NewDetached()
	o.Run(func() {
		InitRunnerEffect(&r.eff, r)
	})
	src.Set(5)
	if writes != 0 {
		t.Fatalf("EnterUntrack allowed %d WriteInOwnedScope reports", writes)
	}
	if sink.Peek() != 10 || len(r.values) != 2 || r.values[0] != 3 || r.values[1] != 5 {
		t.Fatalf("sink=%d values=%v", sink.Peek(), r.values)
	}
	o.Dispose()
	src.Set(9)
	if sink.Peek() != 10 || len(r.values) != 2 {
		t.Fatalf("runner ran after owner dispose: sink=%d values=%v", sink.Peek(), r.values)
	}
}

// TestDisposedBoundaryStopsOuterPropagation verifies that clearing extra.bound
// on Owner.Dispose preserves the disposed-boundary sentinel for Throw, fail,
// and boundaryOf when a surviving child root (NewRoot/InitRootUnder) exists.
func TestDisposedBoundaryStopsOuterPropagation(t *testing.T) {
	outerCaught := 0
	innerCaught := 0
	outer := NewDetached()
	outer.OnError(func(err any) { outerCaught++ })
	var inner *Owner
	var childRoot Owner
	outer.Run(func() {
		inner = NewOwner()
		inner.OnError(func(err any) { innerCaught++ })
		InitRootUnder(&childRoot, inner)
	})

	sig := NewSignal(false)
	childRoot.Run(func() {
		NewEffect(func() {
			if sig.Get() {
				panic("child boom")
			}
		})
	})

	// Dispose inner boundary (clearing extra.bound) while childRoot survives.
	inner.Dispose()
	if inner.extra != nil {
		t.Fatalf("disposed inner owner retained ownerExtra: %+v", inner.extra)
	}
	childRoot.Throw("post-dispose throw")
	sig.Set(true)
	if outerCaught != 0 || innerCaught != 0 {
		t.Fatalf("disposed boundary leaked to outer/inner: outer=%d inner=%d", outerCaught, innerCaught)
	}
	childRoot.Dispose()
	outer.Dispose()
}

// TestExitRunRestoresStateWhenOutsideBodyPanics verifies ExitRun restores rt.*
// even if rt.out.body(o) panics during endBody.
func TestExitRunRestoresStateWhenOutsideBodyPanics(t *testing.T) {
	var reads atomic.Uint64
	Outside(&reads, func(o *Owner) { panic("body callback boom") })
	defer Outside(nil, nil)

	o := NewDetached()
	defer o.Dispose()
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		s := o.EnterRun()
		reads.Add(1)
		o.ExitRun(&s, true)
	}()
	if !panicked {
		t.Fatal("expected panic from rt.out.body")
	}
	if rt.owner != nil || rt.owned || rt.observer != nil {
		t.Fatalf("rt state leaked after ExitRun panic: owner=%v owned=%v observer=%v", rt.owner, rt.owned, rt.observer)
	}
}

type customEqItem struct {
	ID   int
	Tags []string
}

func (a customEqItem) Equal(b customEqItem) bool { return a.ID == b.ID && len(a.Tags) == len(b.Tags) }

type deepItem struct {
	Tags []string
}

type nilElemSrc[T any] struct {
	ptr   *T
	moved int
}

func (n *nilElemSrc[T]) ElemPtr() *T { return n.ptr }
func (n *nilElemSrc[T]) ElemMoved()  { n.moved++ }

// TestStoreElemNilAndDetachLastKinds verifies Update/Get when ElemPtr returns
// nil and DetachLast across cmpFlat, cmpEq, cmpElem, and cmpDeep.
func TestStoreElemNilAndDetachLastKinds(t *testing.T) {
	// Nil ElemPtr must read last remembered value and skip Update without corrupting snap.
	val := storeTodo{ID: 1, Title: "live"}
	src := &nilElemSrc[storeTodo]{ptr: &val}
	var st Store[storeTodo]
	InitElement(&st, nil, src, kindOf[storeTodo]())
	if !kindOf[storeTodo]().Flat() {
		t.Fatal("storeTodo should be Flat")
	}
	src.ptr = nil
	if got := st.Peek(); got != val {
		t.Fatalf("nil ElemPtr Peek = %+v, want %+v", got, val)
	}
	called := false
	st.Update(func(v *storeTodo) { called = true; v.Title = "corrupted" })
	if called || src.moved != 0 {
		t.Fatalf("Update ran on nil ElemPtr: called=%v moved=%d", called, src.moved)
	}
	src.ptr = &val
	val.Title = "updated"
	if !Diff(&st) {
		t.Fatal("Diff missed update after nil ElemPtr")
	}
	DetachLast(&st)
	if got := st.Peek().Title; got != "updated" {
		t.Fatalf("DetachLast(cmpFlat) = %q, want updated", got)
	}
	val.Title = "reattached"
	AttachSource(&st, src)
	if got := st.Peek().Title; got != "reattached" {
		t.Fatalf("AttachSource after DetachLast = %q, want reattached", got)
	}

	// cmpEq DetachLast.
	eqVal := customEqItem{ID: 7, Tags: []string{"a"}}
	eqSrc := &nilElemSrc[customEqItem]{ptr: &eqVal}
	var eqSt Store[customEqItem]
	InitElement(&eqSt, nil, eqSrc, kindOf[customEqItem]())
	DetachLast(&eqSt)
	if got := eqSt.Peek(); got.ID != 7 || len(got.Tags) != 1 {
		t.Fatalf("DetachLast(cmpEq) = %+v", got)
	}

	// cmpElem (*int) DetachLast.
	n := 42
	np := &n
	pSrc := &nilElemSrc[*int]{ptr: &np}
	var pSt Store[*int]
	InitElement(&pSt, nil, pSrc, kindOf[*int]())
	DetachLast(&pSt)
	if got := pSt.Peek(); got == nil || *got != 42 {
		t.Fatalf("DetachLast(cmpElem) = %v", got)
	}

	// cmpDeep DetachLast.
	dVal := deepItem{Tags: []string{"x", "y"}}
	dSrc := &nilElemSrc[deepItem]{ptr: &dVal}
	var dSt Store[deepItem]
	InitElement(&dSt, nil, dSrc, kindOf[deepItem]())
	DetachLast(&dSt)
	if got := dSt.Peek(); len(got.Tags) != 2 || got.Tags[1] != "y" {
		t.Fatalf("DetachLast(cmpDeep) = %+v", got)
	}

	// InitItem read-only store.
	var ro Store[int]
	InitItem(&ro, 99, kindOf[int](), nil)
	if ro.Peek() != 99 {
		t.Fatalf("InitItem Peek = %d, want 99", ro.Peek())
	}

	// InitElement with nil view and non-nil ElemPtr must not store typed-nil (*View)(nil)
	// in s.parent or panic on Update.
	liveVal := 10
	liveSrc := &nilElemSrc[int]{ptr: &liveVal}
	var nilViewSt Store[int]
	InitElement(&nilViewSt, nil, liveSrc, kindOf[int]())
	nilViewSt.Update(func(v *int) { *v = 25 })
	if liveVal != 25 || liveSrc.moved != 1 {
		t.Fatalf("nil-view InitElement Update: val=%d moved=%d, want 25 and 1", liveVal, liveSrc.moved)
	}

	// Diff, Stale, and child Field Update (touched) while ElemPtr() == nil must not
	// overwrite remembered state with zero or call ElemMoved.
	cur := storeTodo{ID: 7, Title: "keep"}
	pairSrc := &nilElemSrc[storeTodo]{ptr: &cur}
	var pairSt Store[storeTodo]
	InitElement(&pairSt, nil, pairSrc, kindOf[storeTodo]())
	titleField := pairSt.Field(func(p *storeTodo) *string { return &p.Title })
	pairSrc.ptr = nil
	if Diff(&pairSt) {
		t.Fatal("Diff returned true while ElemPtr() == nil")
	}
	if Stale(&pairSt) {
		t.Fatal("Stale returned true while ElemPtr() == nil")
	}
	titleField.Update(func(v *string) { *v = "mut" })
	if pairSrc.moved != 0 {
		t.Fatalf("touched called ElemMoved (%d) while ElemPtr() == nil", pairSrc.moved)
	}
	DetachLast(&pairSt)
	if got := pairSt.Peek(); got != (storeTodo{ID: 7, Title: "keep"}) {
		t.Fatalf("DetachLast after nil-ElemPtr Diff/touched = %+v, want {7 keep}", got)
	}

	// NewElement -> Detach -> Attach must preserve moved callback.
	movedCount := 0
	item := 5
	ne := NewElement(nil, func() *int { return &item }, kindOf[int](), func() { movedCount++ })
	Detach(ne, 5)
	if got := ne.Peek(); got != 5 {
		t.Fatalf("detached NewElement Peek = %d, want 5", got)
	}
	ne.Update(func(v *int) { *v = 6 })
	if item != 5 || movedCount != 0 {
		t.Fatalf("Update on detached NewElement mutated item=%d moved=%d", item, movedCount)
	}
	item = 11
	Attach(ne, func() *int { return &item })
	if got := ne.Peek(); got != 11 {
		t.Fatalf("reattached NewElement Peek = %d, want 11", got)
	}
	ne.Update(func(v *int) { *v = 42 })
	if item != 42 || movedCount != 1 {
		t.Fatalf("reattached NewElement Update: item=%d moved=%d, want 42 and 1", item, movedCount)
	}
}

type funcRunner func()

func (f funcRunner) RunEffect() { f() }

// TestRunnerEffectBoundaryAndZeroClosureEnterRun verifies RunnerEffect
// handles error boundaries & notReadyPanic, and verifies the zero-closure
// EnterRun / defer ExitRun(rs, false) + ExitRun(rs, true) pairing under Outside.
func TestRunnerEffectBoundaryAndZeroClosureEnterRun(t *testing.T) {
	var caught any
	waits, readies := 0, 0
	ready := NewSignal(false)
	failNow := NewSignal(false)
	runs := 0
	o := NewDetached()
	defer o.Dispose()
	o.SetBoundary(Boundary{
		Fail:  func(_ Node, err any) { caught = err },
		Wait:  func(Node) { waits++ },
		Ready: func(Node) { readies++ },
	})
	o.Run(func() {
		var eff RunnerEffect
		InitRunnerEffect(&eff, funcRunner(func() {
			runs++
			if !ready.Get() {
				panic(notReadyPanic{})
			}
			if failNow.Get() {
				panic("runner boom")
			}
		}))
	})
	if waits != 1 || readies != 0 || runs != 1 {
		t.Fatalf("RunnerEffect notReady: waits=%d readies=%d runs=%d", waits, readies, runs)
	}
	ready.Set(true)
	if waits != 1 || readies != 1 || runs != 2 {
		t.Fatalf("RunnerEffect ready clear: waits=%d readies=%d runs=%d", waits, readies, runs)
	}
	failNow.Set(true)
	if caught != "runner boom" || runs != 3 {
		t.Fatalf("RunnerEffect error boundary: caught=%v runs=%d", caught, runs)
	}

	// Zero-closure EnterRun / ExitRun(true) nested inside Owner.Run with Outside.
	// A BindOutside in the outer body after ExitRun(&rs, true) must not be
	// clobbered when the deferred ExitRun(&rs, false) runs on return.
	var reads atomic.Uint64
	var bodyOwners []*Owner
	Outside(&reads, func(owner *Owner) { bodyOwners = append(bodyOwners, owner) })
	defer Outside(nil, nil)
	o.Run(func() {
		var child Owner
		InitOwner(&child)
		func() {
			rs := child.EnterRun()
			defer child.ExitRun(&rs, false)
			reads.Add(1)
			child.ExitRun(&rs, true)
			// Now back in o's body: read and bind an outside value before
			// the deferred ExitRun(&rs, false) runs.
			at := reads.Add(1)
			if !BindOutside(at) {
				t.Error("BindOutside in outer body after ExitRun(&rs, true) returned false")
			}
		}()
	})
	if len(bodyOwners) != 1 || bodyOwners[0] == o {
		t.Fatalf("zero-closure EnterRun/ExitRun(true) bodyOwners = %v, want only child", bodyOwners)
	}

	// Verify EnterRun + defer ExitRun(&rs, false) + ExitRun(&rs, true) allocates
	// nothing on the heap.
	Outside(nil, nil)
	allocs := testing.AllocsPerRun(20, func() {
		rs := o.EnterRun()
		defer o.ExitRun(&rs, false)
		o.ExitRun(&rs, true)
	})
	if allocs != 0 {
		t.Fatalf("EnterRun/ExitRun allocated %v times per run, want 0", allocs)
	}
}

type outsideRunner struct {
	eff   RunnerEffect
	src   *Signal[int]
	reads *atomic.Uint64
	runs  int
}

func (r *outsideRunner) RunEffect() {
	_ = r.src.Get()
	u := EnterUntrack()
	defer ExitUntrack(u)
	r.reads.Add(1)
	r.runs++
}

// TestEnterUntrackSkipsOutsideSubscription verifies outside reads inside
// EnterUntrack/ExitUntrack do not subscribe the RunnerEffect, and that
// InitRunnerEffect on a disposed owner does not run.
func TestEnterUntrackSkipsOutsideSubscription(t *testing.T) {
	var reads atomic.Uint64
	changed := Outside(&reads, nil)
	defer Outside(nil, nil)

	src := NewSignal(1)
	r := &outsideRunner{src: src, reads: &reads}
	o := NewDetached()
	o.Run(func() {
		InitRunnerEffect(&r.eff, r)
	})
	if r.runs != 1 {
		t.Fatalf("initial runs = %d, want 1", r.runs)
	}
	changed()
	if r.runs != 1 {
		t.Fatalf("outside read inside EnterUntrack subscribed RunnerEffect: runs = %d", r.runs)
	}
	o.Dispose()

	// InitRunnerEffect on a disposed owner must not execute.
	r2 := &outsideRunner{src: src, reads: &reads}
	o.Run(func() {
		InitRunnerEffect(&r2.eff, r2)
	})
	if r2.runs != 0 {
		t.Fatalf("InitRunnerEffect ran on disposed owner: runs = %d", r2.runs)
	}
}

// TestInitOwnerAndLinkPoolReuseAndCaps verifies InitOwner hierarchy, reentrant
// root.Dispose while an effect runs, and slab reuse/caps on rt.freeSlabs.
func TestInitOwnerAndLinkPoolReuseAndCaps(t *testing.T) {
	Trim()
	defer Trim()

	// Reentrant root.Dispose from inside a running effect.
	s := NewSignal(0)
	root := NewDetached()
	var child Owner
	disposed := false
	root.Run(func() {
		InitOwner(&child)
		child.Run(func() {
			OnCleanup(func() { disposed = true })
			NewEffect(func() {
				if s.Get() == 1 {
					root.Dispose()
				}
			})
		})
	})
	s.Set(1)
	if !disposed || !child.isDisposed() || !root.isDisposed() {
		t.Fatalf("reentrant dispose failed: disposed=%v child=%v root=%v", disposed, child.isDisposed(), root.isDisposed())
	}

	// Slab reuse and maxFreeSlabs cap.
	for range maxFreeSlabs + 4 {
		r := NewDetached()
		sig := NewSignal(0)
		r.Run(func() {
			for range linkSlabFirst + linkSlabSecond + linkSlabSize {
				Bind(sig.Get, func(int) {})
			}
		})
		r.Dispose()
	}
	if len(rt.freeSlabs) == 0 || len(rt.freeSlabs) > maxFreeSlabs {
		t.Fatalf("len(rt.freeSlabs) = %d, want in (0, %d]", len(rt.freeSlabs), maxFreeSlabs)
	}
	before := len(rt.freeSlabs)
	r2 := NewDetached()
	sig2 := NewSignal(0)
	r2.Run(func() {
		for range linkSlabFirst + linkSlabSecond + 1 {
			Bind(sig2.Get, func(int) {})
		}
	})
	if len(rt.freeSlabs) != before-1 {
		t.Fatalf("new root did not pop cached slab: before=%d after=%d", before, len(rt.freeSlabs))
	}
	r2.Dispose()
}
