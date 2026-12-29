package ui

import (
	"testing"
	"unsafe"
)

func TestNodeExtPackedSize(t *testing.T) {
	if got := unsafe.Sizeof(nodeExt{}); got > 128 {
		t.Errorf("sizeof(nodeExt) = %d, want <= 128 (packed to 128-byte size class)", got)
	}
}

// TestNodeExtPoolRecyclesAndZeroes verifies that retired nodeExt records are
// reset to sentinels, pooled up to maxFreeExt, reused on subsequent e.x calls
// with no stale fields, and released on engine.tidy.
func TestNodeExtPoolRecyclesAndZeroes(t *testing.T) {
	show := NewSignal(true)
	tt := NewTester(func() {
		Show(show.Get, func() {
			Column().Children(func() {
				for range 20 {
					Button("Hi").Direction(RightToLeft).OnClick(func() {}).Role(RoleButton).
						Description("desc").OnKey(func(KeyEvent) bool { return false })
				}
				ScrollView().Children(func() {
					Box()
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()

	e := tt.e
	if e.dirs != 20 {
		t.Fatalf("dirs = %d, want 20", e.dirs)
	}
	show.Set(false)
	tt.Frame()
	if e.dirs != 0 {
		t.Fatalf("dirs after hide = %d, want 0", e.dirs)
	}
	if len(e.freeExt) == 0 {
		t.Fatal("recycle did not pool any nodeExt records")
	}
	for i, x := range e.freeExt {
		if x == nil || x.label != "" || x.onClick != nil || x.dir != 0 || x.role != 0 || x.named ||
			x.scroll != &emptyScroll || x.acc != &emptyAcc || x.more != &emptyMore {
			t.Fatalf("freeExt[%d] was not reset to sentinels: %+v", i, x)
		}
	}
	checkZero := func(name string, ptr unsafe.Pointer, size uintptr) {
		for i, b := range unsafe.Slice((*byte)(ptr), size) {
			if b != 0 {
				t.Fatalf("sentinel %s mutated at byte %d: %#x", name, i, b)
			}
		}
	}
	checkZero("emptyScroll", unsafe.Pointer(&emptyScroll), unsafe.Sizeof(emptyScroll))
	checkZero("emptyAcc", unsafe.Pointer(&emptyAcc), unsafe.Sizeof(emptyAcc))
	checkZero("emptyMore", unsafe.Pointer(&emptyMore), unsafe.Sizeof(emptyMore))

	// Re-showing pops from freeExt with clean sentinel-backed state.
	pooled := len(e.freeExt)
	show.Set(true)
	tt.Frame()
	if len(e.freeExt) >= pooled {
		t.Fatalf("re-showing did not reuse pooled nodeExt (before=%d after=%d)", pooled, len(e.freeExt))
	}

	// Cap check: retiring more than maxFreeExt nodes never exceeds maxFreeExt,
	// and growNodes doubles all five parallel slices together.
	clear(e.freeExt)
	e.freeExt = e.freeExt[:0]
	var ids []nodeID
	for range maxFreeExt + 50 {
		id := e.alloc(kindBox)
		x := e.x(id)
		x.label = "temp"
		x.widget = struct{}{}
		x.layers = []uint64{1, 2}
		x.states = 0x55
		x.ignore = true
		x.named = true
		x.scrollOf().scrollY = 42
		x.accOf().desc = "stale"
		x.moreOf().textCut = 1
		ids = append(ids, id)
	}
	if cap(e.nodes) != cap(e.texts) || cap(e.nodes) != cap(e.tcache) || cap(e.nodes) != cap(e.ext) || cap(e.nodes) != cap(e.inks) {
		t.Fatalf("growNodes parallel caps diverged: nodes=%d texts=%d tcache=%d ext=%d inks=%d",
			cap(e.nodes), cap(e.texts), cap(e.tcache), cap(e.ext), cap(e.inks))
	}
	for _, id := range ids {
		e.retire(id)
	}
	e.recycle()
	if len(e.freeExt) != maxFreeExt {
		t.Fatalf("len(freeExt) = %d, want capped at %d", len(e.freeExt), maxFreeExt)
	}
	reusedID := e.alloc(kindBox)
	rx := e.x(reusedID)
	if rx.widget != nil || rx.layers != nil || rx.states != 0 || rx.ignore || rx.named ||
		rx.scroll.scrollY != 0 || rx.acc.desc != "" || rx.more.textCut != 0 ||
		rx.scroll != &emptyScroll || rx.acc != &emptyAcc || rx.more != &emptyMore {
		t.Fatalf("reused nodeExt leaked state: %+v", rx)
	}

	// restStyles releases pooled nodeExt records on idle.
	e.restStyles()
	if e.freeExt != nil {
		t.Fatalf("restStyles did not release freeExt: freeExt=%d", len(e.freeExt))
	}

	// tidy also releases pooled nodeExt records.
	e.retire(reusedID)
	e.recycle()
	e.tidyAsked = true
	e.tidy()
	if e.freeExt != nil {
		t.Fatalf("tidy did not release freeExt: freeExt=%d", len(e.freeExt))
	}

	// engine.close() also releases pooled nodeExt records.
	closeID := e.alloc(kindBox)
	_ = e.x(closeID)
	e.retire(closeID)
	e.recycle()
	if len(e.freeExt) == 0 {
		t.Fatal("expected pooled nodeExt before close")
	}
	tt.Close()
	if e.freeExt != nil {
		t.Fatalf("close() did not release freeExt: len=%d", len(e.freeExt))
	}

	// TextInput.Remove() + recycle + Signal.Set must NOT corrupt pooled nodeExt.
	valSig := NewSignal("init")
	var inp *TextInputElement
	tt2 := NewTester(func() {
		Column().Children(func() {
			inp = TextInput(valSig)
		})
	}, 300, 100)
	defer tt2.Close()
	tt2.Frame()
	inp.Remove()
	tt2.Frame()
	valSig.Set("after-remove")
	tt2.Frame()
	for i, x := range tt2.e.freeExt {
		if x.acc != &emptyAcc {
			t.Fatalf("removed TextInput Effect corrupted pooled freeExt[%d]: acc=%+v", i, x.acc)
		}
	}

	checkZero("emptyScroll", unsafe.Pointer(&emptyScroll), unsafe.Sizeof(emptyScroll))
	checkZero("emptyAcc", unsafe.Pointer(&emptyAcc), unsafe.Sizeof(emptyAcc))
	checkZero("emptyMore", unsafe.Pointer(&emptyMore), unsafe.Sizeof(emptyMore))
}
