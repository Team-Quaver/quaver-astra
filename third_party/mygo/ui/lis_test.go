package ui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestRowMountPanicRestoresState verifies that a panic inside a For or
// ForStore row callback restores Context and reactive owner state cleanly
// and recovers cleanly when re-rendered without panicking.
func TestRowMountPanicRestoresState(t *testing.T) {
	items := NewSignalFunc([]int{1, 2, 3}, nil)
	boom := NewSignal(true)
	caught := 0
	var resetFor func()
	tt := NewTester(func() {
		Errored(func(err error, reset func()) {
			caught++
			resetFor = reset
			Text("for fallback")
		}, func() {
			For(items, self, func(i int) {
				if i == 2 && boom.Get() {
					panic("for row boom")
				}
				Textf("For %d", i)
			})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()
	if caught != 1 {
		t.Fatalf("For panic caught = %d, want 1", caught)
	}
	boom.Set(false)
	resetFor()
	tt.Frame()
	for _, want := range []string{"For 1", "For 2", "For 3"} {
		if !tt.HasText(want) {
			t.Fatalf("For recovery missing %q; texts=%v", want, tt.Texts())
		}
	}

	type item struct {
		ID   int
		Name string
	}
	st := NewStore([]item{{1, "a"}, {2, "b"}})
	boomStore := NewSignal(true)
	caughtStore := 0
	var resetStore func()
	tt2 := NewTester(func() {
		Errored(func(err error, reset func()) {
			caughtStore++
			resetStore = reset
			Text("store fallback")
		}, func() {
			ForStore(st, func(it item) int { return it.ID }, func(it *Store[item]) {
				if it.Peek().ID == 2 && boomStore.Get() {
					panic("forstore row boom")
				}
				Text(it.Select(func(v *item) string { return v.Name }))
			})
		})
	}, 400, 300)
	defer tt2.Close()
	tt2.Frame()
	if caughtStore != 1 {
		t.Fatalf("ForStore panic caught = %d, want 1", caughtStore)
	}
	boomStore.Set(false)
	resetStore()
	tt2.Frame()
	if !tt2.HasText("a") || !tt2.HasText("b") {
		t.Fatalf("ForStore recovery missing rows; texts=%v", tt2.Texts())
	}
}

type namedStr string
type namedBool bool

// TestStaticElementPropsFastPath verifies Label, Disabled, Hidden and Checked
// static fast paths (including named string/bool types) preserve precedence
// with reactive calls.
func TestStaticElementPropsFastPath(t *testing.T) {
	dynLabel := NewSignal("dynamic")
	dynDisabled := NewSignal(false)
	dynHidden := NewSignal(false)
	dynChecked := NewSignal(false)
	var b1, b2, b3, b4, b5 Element

	tt := NewTester(func() {
		Column().Children(func() {
			b1 = Button("init").Label(dynLabel).Label("static-wins")
			b2 = Button("init").Label("first").Label(dynLabel)
			b3 = Button("dis").Disabled(true).Hidden(false).Checked(true)
			b4 = Button("dyn").Disabled(dynDisabled).Hidden(dynHidden).Checked(dynChecked)
			b5 = Button("named").Label(namedStr("ns")).Disabled(namedBool(true)).Hidden(namedBool(false)).Checked(namedBool(true))
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()

	dynLabel.Set("updated")
	dynDisabled.Set(true)
	dynHidden.Set(true)
	dynChecked.Set(true)
	tt.Frame()

	e := tt.e
	if got := e.x(b1.node()).label; got != "static-wins" {
		t.Errorf("b1 label = %q, want static-wins", got)
	}
	if got := e.x(b2.node()).label; got != "updated" {
		t.Errorf("b2 label = %q, want updated", got)
	}
	if e.n(b3.node()).flags&flagDisabled == 0 || e.n(b3.node()).flags&flagHidden != 0 || e.n(b3.node()).state&stateChecked == 0 {
		t.Errorf("b3 flags/state mismatch: flags=%x state=%x", e.n(b3.node()).flags, e.n(b3.node()).state)
	}
	if e.n(b4.node()).flags&flagDisabled == 0 || e.n(b4.node()).flags&flagHidden == 0 || e.n(b4.node()).state&stateChecked == 0 {
		t.Errorf("b4 flags/state mismatch: flags=%x state=%x", e.n(b4.node()).flags, e.n(b4.node()).state)
	}
	if got := e.x(b5.node()).label; got != "ns" || e.n(b5.node()).flags&flagDisabled == 0 ||
		e.n(b5.node()).flags&flagHidden != 0 || e.n(b5.node()).state&stateChecked == 0 {
		t.Errorf("b5 named types mismatch: label=%q flags=%x state=%x", got, e.n(b5.node()).flags, e.n(b5.node()).state)
	}
}

// TestForStoreExitReviveWithEmbeddedStore ensures a leaving ForStore row with
// an Exit transition can be revived cleanly with embedded Owner and Store.
func TestForStoreExitReviveWithEmbeddedStore(t *testing.T) {
	type row struct {
		ID   int
		Name string
	}
	st := NewStore([]row{{1, "one"}, {2, "two"}})
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, func(r row) int { return r.ID }, func(r *Store[row]) {
				Box().Style(
					Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
					style.Exit(style.Opacity(0)),
				).Children(func() {
					Text(r.Select(func(v *row) string { return v.Name }))
				})
			})
		})
	}, 300, 200)
	defer tt.Close()
	tt.Frame()

	st.Update(func(l *[]row) { *l = (*l)[:1] })
	tt.Frame()
	st.Update(func(l *[]row) { *l = append(*l, row{2, "two-revived"}) })
	tt.Frame()
	if !tt.HasText("two-revived") {
		t.Fatalf("revived ForStore row did not update text; texts=%v", tt.Texts())
	}
}

// TestForSingleRowReplaceWithExit verifies that single-row replacement with
// Exit transitions replaces same-key value updates immediately without leaving
// an exiting duplicate row, while still playing Exit on different-key replacement.
func TestForSingleRowReplaceWithExit(t *testing.T) {
	type rec struct {
		ID   int
		Name string
	}
	items := NewSignalFunc([]rec{{1, "a"}, {2, "old-b"}, {3, "c"}}, nil)
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(r rec) int { return r.ID }, func(r rec) {
				Box().Style(
					Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
					style.Exit(style.Opacity(0)),
				).Children(func() {
					Text(r.Name)
				})
			})
		})
	}, 300, 200)
	defer tt.Close()
	tt.Frame()

	// Same key (ID=2), changed value: must NOT depart old row as exiting.
	items.Set([]rec{{1, "a"}, {2, "new-b"}, {3, "c"}})
	tt.Frame()
	if tt.HasText("old-b") || !tt.HasText("new-b") || len(tt.Texts()) != 3 {
		t.Fatalf("same-key replace with Exit left old text or missed update: texts=%v", tt.Texts())
	}
	// Different key (ID=2 -> ID=99): old row departs with Exit transition.
	items.Set([]rec{{1, "a"}, {99, "z"}, {3, "c"}})
	tt.Frame()
	if !tt.HasText("z") {
		t.Fatalf("different-key replace missed new row: texts=%v", tt.Texts())
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if tt.HasText("new-b") || !tt.HasText("z") {
		t.Fatalf("after Exit finished: texts=%v", tt.Texts())
	}
}

// TestLISWorkMark verifies lisWork across empty, single, sorted, reversed,
// duplicates, negative (-1), negative index query, and generation-wraparound.
func TestLISWorkMark(t *testing.T) {
	var w lisWork
	if w.kept(-1) {
		t.Fatal("kept(-1) must be false")
	}
	w.mark([]int32{0})
	if !w.kept(0) {
		t.Fatal("single [0] not kept")
	}
	w.mark([]int32{-1})
	if w.kept(0) {
		t.Fatal("single [-1] should not be kept")
	}
	w.mark([]int32{0, 1, 2})
	for i := range 3 {
		if !w.kept(i) {
			t.Fatalf("sorted: index %d not kept", i)
		}
	}
	w.mark([]int32{3, 2, 1, 0})
	keptRev := 0
	for i := range 4 {
		if w.kept(i) {
			keptRev++
		}
	}
	if keptRev != 1 {
		t.Fatalf("reversed LIS length = %d, want 1", keptRev)
	}
	w.mark([]int32{1, 1, 2})
	keptDup := 0
	for i := range 3 {
		if w.kept(i) {
			keptDup++
		}
	}
	if keptDup != 2 {
		t.Fatalf("duplicate [1,1,2] strictly increasing LIS = %d, want 2", keptDup)
	}
	// Empty input increments gen so stale kept flags clear.
	w.mark(nil)
	if w.kept(0) {
		t.Fatal("empty mark left stale kept(0)=true")
	}
	w.mark([]int32{4, -1, 1, 3, 2, 5})
	keptCount := 0
	prev := int32(-1)
	for i, v := range []int32{4, -1, 1, 3, 2, 5} {
		if w.kept(i) {
			if v <= prev {
				t.Fatalf("non-increasing LIS: %d after %d", v, prev)
			}
			prev = v
			keptCount++
		}
	}
	if keptCount != 3 {
		t.Fatalf("LIS length = %d, want 3", keptCount)
	}
	// Generation wraparound.
	w.gen = ^uint32(0)
	w.mark([]int32{2, 1, 0})
	keptWrap := 0
	for i := range 3 {
		if w.kept(i) {
			keptWrap++
		}
	}
	if keptWrap != 1 || w.gen != 1 {
		t.Fatalf("wraparound: kept=%d gen=%d, want 1, 1", keptWrap, w.gen)
	}
}

// TestForIncrementalFlowIndexSlots directly exercises appendForSlots,
// reuseForSlotAt, and popForSlots on a plain vertical ScrollView with >= 32
// single-text For rows, including scroll clamping and narrow widths.
func TestForIncrementalFlowIndexSlots(t *testing.T) {
	rows := make([]int, 40)
	for i := range rows {
		rows[i] = i
	}
	sig := NewSignalFunc(rows, nil)
	var scroller Element
	tt := NewTester(func() {
		scroller = ScrollView().Style(style.Width(200), style.Height(150)).Children(func() {
			For(sig, self, func(i int) {
				Text(fmt.Sprintf("Row %d", i))
			})
		})
	}, 200, 150)
	defer tt.Close()
	tt.Frame()

	forGroup := tt.e.n(scroller.node()).first
	fi := tt.e.ext[forGroup].more.flow
	if fi == nil || !fi.valid || len(fi.spans) != 40 {
		t.Fatalf("expected valid flowIndex with 40 spans, got %+v", fi)
	}
	baseH := tt.e.ext[scroller.node()].scroll.contentH
	movedBefore := tt.e.moved

	// Tail append exercises appendForSlots while keeping fi valid.
	rows = append(rows, 40, 41)
	sig.Set(rows)
	tt.Frame()
	if !fi.valid || len(fi.spans) != 42 {
		t.Fatalf("after appendForSlots: valid=%v spans=%d", fi.valid, len(fi.spans))
	}
	if tt.e.ext[scroller.node()].scroll.contentH <= baseH {
		t.Fatalf("contentH did not grow after appendForSlots: before=%v after=%v", baseH, tt.e.ext[scroller.node()].scroll.contentH)
	}
	if tt.e.moved == movedBefore {
		t.Fatal("appendForSlots did not increment engine.moved")
	}

	// Single-row replacement exercises reuseForSlotAt while keeping fi valid.
	replaced := append([]int(nil), rows...)
	replaced[5] = 999
	sig.Set(replaced)
	tt.Frame()
	if !fi.valid || len(fi.spans) != 42 || !tt.HasText("Row 999") {
		t.Fatalf("after reuseForSlotAt: valid=%v spans=%d has999=%v", fi.valid, len(fi.spans), tt.HasText("Row 999"))
	}

	// Scroll to bottom, then truncate tail (popForSlots) and verify scroll clamps.
	tt.e.scrollBy(scroller.node(), 0, 10000)
	tt.Frame()
	maxBefore := tt.e.ext[scroller.node()].scroll.scrollY
	movedBefore = tt.e.moved
	sig.Set(replaced[:34])
	tt.Frame()
	if !fi.valid || len(fi.spans) != 34 {
		t.Fatalf("after popForSlots: valid=%v spans=%d", fi.valid, len(fi.spans))
	}
	if tt.e.ext[scroller.node()].scroll.scrollY >= maxBefore {
		t.Fatalf("scrollY did not clamp after popForSlots: before=%v after=%v", maxBefore, tt.e.ext[scroller.node()].scroll.scrollY)
	}
	if tt.e.moved == movedBefore {
		t.Fatal("popForSlots did not increment engine.moved")
	}
}

// TestForAndForStoreLISReorderAndEdgeKeys verifies LIS reordering preserves
// mounted row identities for both For and ForStore, plus duplicate/NaN keys
// and Pick-backed ForStore.
func TestForAndForStoreLISReorderAndEdgeKeys(t *testing.T) {
	mounts := 0
	sig := NewSignalFunc([]int{1, 2, 3, 4, 5}, nil)
	tt := NewTester(func() {
		Column().Children(func() {
			For(sig, self, func(i int) {
				mounts++
				Textf("F%d", i)
			})
		})
	}, 200, 200)
	defer tt.Close()
	tt.Frame()
	if mounts != 5 {
		t.Fatalf("initial For mounts = %d, want 5", mounts)
	}
	sig.Set([]int{5, 1, 2, 3, 4})
	tt.Frame()
	if mounts != 5 {
		t.Fatalf("LIS reorder remounted For rows: mounts = %d, want 5", mounts)
	}
	if got := tt.Texts(); len(got) != 5 || got[0] != "F5" || got[4] != "F4" {
		t.Fatalf("For reorder order = %v", got)
	}

	// ForStore with Pick, LIS reorder, and duplicate/NaN float keys.
	type entry struct {
		K    float64
		Name string
		Keep bool
	}
	st := NewStore([]entry{{1, "a", true}, {2, "b", true}, {3, "c", false}, {4, "d", true}})
	picked := Pick(st, func(l []entry) []int {
		var ix []int
		for i, e := range l {
			if e.Keep {
				ix = append(ix, i)
			}
		}
		return ix
	})
	storeMounts := 0
	tt2 := NewTester(func() {
		Column().Children(func() {
			ForStore(picked, func(e entry) float64 { return e.K }, func(r *Store[entry]) {
				storeMounts++
				Text(r.Select(func(v *entry) string { return v.Name }))
			})
		})
	}, 200, 200)
	defer tt2.Close()
	tt2.Frame()
	if storeMounts != 3 {
		t.Fatalf("initial Pick ForStore mounts = %d, want 3", storeMounts)
	}
	// Reorder kept rows without remounting.
	st.Update(func(l *[]entry) {
		*l = []entry{{4, "d", true}, {1, "a", true}, {2, "b", true}}
	})
	tt2.Frame()
	if storeMounts != 3 {
		t.Fatalf("ForStore LIS reorder remounted rows: %d", storeMounts)
	}
	// Duplicate & NaN keys handled safely.
	st.Update(func(l *[]entry) {
		*l = []entry{{1, "a1", true}, {1, "a2", true}, {math.NaN(), "nan", true}}
	})
	tt2.Frame()
	if !tt2.HasText("nan") {
		t.Fatalf("ForStore NaN/dup keys failed: texts=%v", tt2.Texts())
	}
}

// TestForPrefixSuffixNestedAndThemedSlots verifies For tail append/truncate,
// single-row replace, bulk clear, NaN keys, nested For reentrancy, and
// scrollForParent rejecting Themed scopes.
func TestForPrefixSuffixNestedAndThemedSlots(t *testing.T) {
	items := NewSignalFunc([]int{1, 2, 3, 4}, nil)
	nested := NewSignalFunc([]int{10, 20}, nil)
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, self, func(i int) {
				Row().Children(func() {
					Textf("outer-%d", i)
					For(nested, self, func(j int) {
						Textf("in-%d-%d", i, j)
					})
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	tt.Frame()

	// Tail append, single-row replace, tail truncate, bulk clear.
	items.Set([]int{1, 2, 3, 4, 5})
	tt.Frame()
	if !tt.HasText("outer-5") || !tt.HasText("in-5-20") {
		t.Fatalf("tail append with nested For failed: texts=%v", tt.Texts())
	}
	items.Set([]int{1, 2, 99, 4, 5})
	tt.Frame()
	if !tt.HasText("outer-99") || tt.HasText("outer-3") {
		t.Fatalf("single-row replace failed: texts=%v", tt.Texts())
	}
	items.Set([]int{1, 2})
	tt.Frame()
	if tt.HasText("outer-99") || !tt.HasText("outer-2") {
		t.Fatalf("tail truncate failed: texts=%v", tt.Texts())
	}
	items.Set(nil)
	tt.Frame()
	if len(tt.Texts()) != 0 {
		t.Fatalf("bulk clear left texts=%v", tt.Texts())
	}

	// NaN float keys must not break cleanState fast paths.
	nanList := NewSignalFunc([]float64{1.0, math.NaN(), 2.0}, nil)
	ttNan := NewTester(func() {
		Column().Children(func() {
			For(nanList, func(v float64) float64 { return v }, func(v float64) {
				Textf("f=%.0f", v)
			})
		})
	}, 200, 200)
	defer ttNan.Close()
	ttNan.Frame()
	nanList.Set([]float64{1.0, 2.0})
	ttNan.Frame()

	// ScrollView inside Themed with larger FontSize must NOT let appendForSlots
	// lay out appended rows with the window's root theme metrics.
	bigTheme := *LightTheme()
	bigTheme.FontSize = 28
	rows := make([]int, 40)
	for i := range rows {
		rows[i] = i
	}
	listSig := NewSignalFunc(rows, nil)
	ttThemed := NewTester(func() {
		Themed(&bigTheme).Children(func() {
			ScrollView().Style(style.Width(300), style.Height(200)).Children(func() {
				For(listSig, self, func(i int) {
					Text(fmt.Sprintf("Row %d", i))
				})
			})
		})
	}, 300, 200)
	defer ttThemed.Close()
	ttThemed.Frame()
	r0, ok0 := ttThemed.Find("Row 0")
	if !ok0 {
		t.Fatal("Row 0 not found")
	}
	listSig.Set(append(rows[:len(rows):len(rows)], 40))
	ttThemed.Frame()
	r40, ok40 := ttThemed.Find("Row 40")
	if !ok40 {
		t.Fatal("Row 40 not found")
	}
	if math.Abs(float64(r40.H-r0.H)) > 1 {
		t.Fatalf("Themed appendForSlots row height mismatch: row0=%.1f row40=%.1f", r0.H, r40.H)
	}
}

// TestForStoreFlatSnapShrink verifies ForStore flatSnap shrinks cleanly without
// corrupting subsequent updates.
func TestForStoreFlatSnapShrink(t *testing.T) {
	type rec struct {
		ID   int
		Name string
	}
	initRows := make([]rec, 100)
	for i := range initRows {
		initRows[i] = rec{ID: i, Name: fmt.Sprintf("R%d", i)}
	}
	st := NewStore(initRows)
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, func(r rec) int { return r.ID }, func(r *Store[rec]) {
				Text(r.Select(func(v *rec) string { return v.Name }))
			})
		})
	}, 300, 200)
	defer tt.Close()
	tt.Frame()

	st.Update(func(l *[]rec) { *l = (*l)[:3] })
	tt.Frame()
	st.Update(func(l *[]rec) { (*l)[1].Name = "R1-edit" })
	tt.Frame()
	if !tt.HasText("R1-edit") || tt.HasText("R50") {
		t.Fatalf("ForStore flatSnap shrink/update failed: texts=%v", tt.Texts())
	}
}

// TestScrollForParentRejectsAutoSizedPercentScrollView verifies that a
// ScrollView with Percent height inside an auto-sized Column (whose outer
// height depends on content) does not skip relayout on tail append/pop.
func TestScrollForParentRejectsAutoSizedPercentScrollView(t *testing.T) {
	rows := make([]int, 35)
	for i := range rows {
		rows[i] = i
	}
	sig := NewSignalFunc(rows, nil)
	var scroller Element
	tt := NewTester(func() {
		Column().Style(style.Width(200)).Children(func() {
			scroller = ScrollView().Style(style.Width(200), style.Height(style.Percent(50))).Children(func() {
				For(sig, self, func(i int) {
					Text(fmt.Sprintf("Item %d", i))
				})
			})
		})
	}, 200, 2000)
	defer tt.Close()
	tt.Frame()

	hBefore := tt.e.n(scroller.node()).h
	sig.Set(append(rows[:len(rows):len(rows)], 35, 36, 37, 38, 39))
	tt.Frame()
	hAfter := tt.e.n(scroller.node()).h
	if hAfter <= hBefore {
		t.Fatalf("auto-height percent ScrollView did not grow after append: before=%.1f after=%.1f", hBefore, hAfter)
	}
}

// TestForStoreRemovedRowPeekWhileStale verifies that reading a ForStore row's
// store after its item is deleted from the backing slice but before ForStore
// reconciles (e.g. within the same Batch / click handler) returns the row's
// last remembered item instead of a zero value (which would nil-deref *T).
func TestForStoreRemovedRowPeekWhileStale(t *testing.T) {
	type item struct {
		ID   int
		Name string
	}
	st := NewStore([]*item{{1, "a"}, {2, "b"}})
	var row2 *Store[*item]
	var peeked *item
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, func(it *item) int { return it.ID }, func(r *Store[*item]) {
				if r.Peek().ID == 2 {
					row2 = r
				}
				Text(r.Select(func(v **item) string { return (*v).Name }))
			})
			Button("Delete").OnClick(func() {
				st.Update(func(l *[]*item) { *l = (*l)[:1] })
				peeked = row2.Peek()
			})
		})
	}, 200, 200)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	if peeked == nil || peeked.Name != "b" {
		t.Fatalf("removed row Peek while stale = %+v, want &{2 b}", peeked)
	}
}
