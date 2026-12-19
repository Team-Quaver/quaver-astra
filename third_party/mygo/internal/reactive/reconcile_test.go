package reactive

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"unsafe"
)

type reconcileFlat struct {
	ID    int
	Label string
	Done  bool
}

type reconcileDeep struct {
	ID   int
	Tags []string
}

type reconcileIface struct {
	ID int
	V  any
}

type customIntKey int64
type customStrKey string
type structKey struct {
	A, B int
}

// referenceReconcile is the simple map-based specification of Reconcile used
// by differential tests to verify exact behavioral equivalence.
func referenceReconcile[E any, K comparable](dst *[]E, src []E, key func(E) K) {
	old := *dst
	at := make(map[K]int, len(old))
	for i, e := range old {
		if k := key(e); k == k {
			if _, ok := at[k]; !ok {
				at[k] = i
			}
		}
	}
	t := reflect.TypeFor[E]()
	isPtr := t.Kind() == reflect.Pointer
	var et reflect.Type
	if isPtr {
		et = t.Elem()
	}
	same := func(a, b E) (eq bool) {
		if !t.Comparable() {
			return reflect.DeepEqual(a, b)
		}
		defer func() {
			if recover() != nil {
				eq = reflect.DeepEqual(a, b)
			}
		}()
		return any(a) == any(b)
	}
	merge := func(o, n E) (E, bool) {
		if !isPtr {
			if same(o, n) {
				return o, true
			}
			return n, false
		}
		op := *(*unsafe.Pointer)(unsafe.Pointer(&o))
		np := *(*unsafe.Pointer)(unsafe.Pointer(&n))
		switch {
		case op == np:
			return o, true
		case op == nil || np == nil:
			return n, false
		case reflect.DeepEqual(reflect.NewAt(et, op).Elem().Interface(), reflect.NewAt(et, np).Elem().Interface()):
			return o, true
		}
		reflect.NewAt(et, op).Elem().Set(reflect.NewAt(et, np).Elem())
		return o, false
	}

	out := make([]E, len(src))
	unchanged := len(old) == len(src)
	for i, e := range src {
		k := key(e)
		j, ok := at[k]
		if !ok {
			out[i] = e
			unchanged = false
			continue
		}
		delete(at, k)
		var kept bool
		out[i], kept = merge(old[j], e)
		if !kept || j != i {
			unchanged = false
		}
	}
	if !unchanged {
		*dst = out
	}
}

func TestReconcileEdgeCases(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		var dst []reconcileFlat
		Reconcile(&dst, nil, func(r reconcileFlat) int { return r.ID })
		if dst != nil {
			t.Fatalf("empty -> nil: got %v, want nil", dst)
		}
		Reconcile(&dst, []reconcileFlat{{ID: 1, Label: "a"}}, func(r reconcileFlat) int { return r.ID })
		if len(dst) != 1 || dst[0].ID != 1 {
			t.Fatalf("empty -> 1: got %v", dst)
		}
		Reconcile(&dst, nil, func(r reconcileFlat) int { return r.ID })
		if dst == nil || len(dst) != 0 {
			t.Fatalf("1 -> nil: got %#v, want non-nil empty slice", dst)
		}
	})

	t.Run("duplicate_keys_pointers", func(t *testing.T) {
		p1, p2, p3 := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 2, Title: "b"}, &storeTodo{ID: 1, Title: "dup"}
		list := []*storeTodo{p1, p2, p3}
		q1, q2, q3 := &storeTodo{ID: 1, Title: "A"}, &storeTodo{ID: 2, Title: "b"}, &storeTodo{ID: 1, Title: "DUP"}
		Reconcile(&list, []*storeTodo{q1, q2, q3}, func(x *storeTodo) int { return x.ID })
		if list[0] != p1 || p1.Title != "A" {
			t.Fatalf("first occurrence should keep p1 and update Title: got %p %q", list[0], list[0].Title)
		}
		if list[1] != p2 {
			t.Fatalf("middle entry should keep p2")
		}
		// Second occurrence of key 1 must NOT match p3; p3 stays untouched and list[2] becomes q3.
		if list[2] != q3 || p3.Title != "dup" {
			t.Fatalf("duplicate key matched second entry: list[2]=%p (want q3=%p), p3.Title=%q", list[2], q3, p3.Title)
		}
	})

	t.Run("duplicate_key_in_src_after_unique_prefix", func(t *testing.T) {
		p1, p2, p3, p4 := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 2, Title: "b"}, &storeTodo{ID: 3, Title: "c"}, &storeTodo{ID: 4, Title: "d"}
		list := []*storeTodo{p1, p2, p3, p4}
		q1, q4a, q3, q4b := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 4, Title: "D1"}, &storeTodo{ID: 3, Title: "c"}, &storeTodo{ID: 4, Title: "D2"}
		Reconcile(&list, []*storeTodo{q1, q4a, q3, q4b}, func(x *storeTodo) int { return x.ID })
		// First 4 in src (index 1) must match p4; second 4 (index 3) must stay q4b.
		if list[0] != p1 || list[1] != p4 || p4.Title != "D1" || list[2] != p3 || list[3] != q4b {
			t.Fatalf("wrong duplicate-in-src matching: %v", list)
		}
	})

	t.Run("nan_and_signed_zero_keys", func(t *testing.T) {
		type fk struct {
			K float64
			V string
		}
		p0, p1 := &fk{K: math.Copysign(0, -1), V: "neg0"}, &fk{K: 0, V: "pos0"}
		list := []*fk{p0, p1}
		q0, q1 := &fk{K: 0, V: "NEG0"}, &fk{K: 0, V: "POS0"}
		Reconcile(&list, []*fk{q0, q1}, func(x *fk) float64 { return x.K })
		// -0.0 == +0.0, so p1 is a duplicate key and must NOT be matched.
		if list[0] != p0 || p0.V != "NEG0" || list[1] != q1 || p1.V != "pos0" {
			t.Fatalf("-0/+0 duplicate handling failed: list[0]=%p(%q) list[1]=%p(%q) p1=%q", list[0], list[0].V, list[1], list[1].V, p1.V)
		}

		pn := &fk{K: math.NaN(), V: "nan"}
		nanList := []*fk{pn}
		qn := &fk{K: math.NaN(), V: "NAN"}
		Reconcile(&nanList, []*fk{qn}, func(x *fk) float64 { return x.K })
		if nanList[0] != qn || pn.V != "nan" {
			t.Fatalf("NaN key should match nothing: got %p (want %p), pn.V=%q", nanList[0], qn, pn.V)
		}
	})

	t.Run("nil_pointers_and_deep_types", func(t *testing.T) {
		p1 := &reconcileDeep{ID: 1, Tags: []string{"x"}}
		list := []*reconcileDeep{nil, p1}
		q0 := &reconcileDeep{ID: 0, Tags: []string{"z"}}
		q1 := &reconcileDeep{ID: 1, Tags: []string{"x", "y"}}
		key := func(d *reconcileDeep) int {
			if d == nil {
				return -1
			}
			return d.ID
		}
		Reconcile(&list, []*reconcileDeep{q0, q1}, key)
		if list[0] != q0 || list[1] != p1 || !slices.Equal(p1.Tags, []string{"x", "y"}) {
			t.Fatalf("nil/deep pointer reconcile failed: %v", list)
		}
		Reconcile(&list, []*reconcileDeep{nil, &reconcileDeep{ID: 1, Tags: []string{"x", "y"}}}, key)
		if list[0] != nil || list[1] != p1 {
			t.Fatalf("to-nil reconcile failed: %v", list)
		}
	})

	t.Run("interface_field_uncomparable_dynamic_value", func(t *testing.T) {
		list := []reconcileIface{{ID: 1, V: []int{1, 2}}, {ID: 2, V: "ok"}}
		src := []reconcileIface{{ID: 1, V: []int{1, 2}}, {ID: 2, V: []int{3}}}
		Reconcile(&list, src, func(x reconcileIface) int { return x.ID })
		if !reflect.DeepEqual(list, src) {
			t.Fatalf("got %#v, want %#v", list, src)
		}
	})

	t.Run("custom_and_unordered_keys", func(t *testing.T) {
		p1, p2 := &storeTodo{ID: 10, Title: "a"}, &storeTodo{ID: 5, Title: "b"}
		desc := []*storeTodo{p1, p2}
		Reconcile(&desc, []*storeTodo{{ID: 10, Title: "A"}, {ID: 5, Title: "b"}, {ID: 1, Title: "c"}},
			func(x *storeTodo) customIntKey { return customIntKey(x.ID) })
		if len(desc) != 3 || desc[0] != p1 || p1.Title != "A" || desc[1] != p2 || desc[2].ID != 1 {
			t.Fatalf("descending customIntKey append failed: %v", desc)
		}

		// Truncate leaves the slice it was given whole, and keeps no
		// pointer to the entries that went.
		was := desc
		Reconcile(&desc, []*storeTodo{{ID: 10, Title: "A"}},
			func(x *storeTodo) customIntKey { return customIntKey(x.ID) })
		if len(desc) != 1 || desc[0] != p1 || cap(desc) > 1 && desc[:2][1] != nil {
			t.Fatalf("truncated to %v, cap %d", desc, cap(desc))
		}
		if was[1] != p2 || was[2] == nil {
			t.Fatalf("truncate wrote the slice it was given: %v", was)
		}

		// Custom string keys.
		strs := []reconcileFlat{{ID: 1, Label: "a"}, {ID: 2, Label: "b"}}
		Reconcile(&strs, []reconcileFlat{{ID: 1, Label: "a"}, {ID: 2, Label: "B"}},
			func(x reconcileFlat) customStrKey { return customStrKey(fmt.Sprint(x.ID)) })
		if strs[1].Label != "B" {
			t.Fatalf("customStrKey failed: %v", strs)
		}

		// Unordered struct keys.
		sp1, sp2 := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 2, Title: "b"}
		slist := []*storeTodo{sp1, sp2}
		Reconcile(&slist, []*storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "B"}},
			func(x *storeTodo) structKey { return structKey{x.ID, 0} })
		if slist[0] != sp1 || slist[1] != sp2 || sp2.Title != "B" {
			t.Fatalf("structKey failed: %v", slist)
		}
	})

	t.Run("overlapping_slices", func(t *testing.T) {
		// old starts after src in the same backing array; naive in-place write
		// would overwrite src[1] before it is read.
		buf := []reconcileFlat{{ID: 1, Label: "a"}, {ID: 1, Label: "b"}, {ID: 1, Label: "c"}, {ID: 1, Label: "d"}}
		old := buf[1:4]
		src := buf[0:3]
		want := slices.Clone(src)
		Reconcile(&old, src, func(x reconcileFlat) int { return x.ID })
		if !slices.Equal(old, want) {
			t.Fatalf("overlapping Reconcile got %v, want %v", old, want)
		}

		// ReconcileByIndex with overlapping old > src.
		buf2 := []reconcileFlat{{ID: 1, Label: "a"}, {ID: 2, Label: "b"}, {ID: 3, Label: "c"}, {ID: 4, Label: "d"}}
		old2 := buf2[1:4]
		src2 := buf2[0:3]
		want2 := slices.Clone(src2)
		ReconcileByIndex(&old2, src2)
		if !slices.Equal(old2, want2) {
			t.Fatalf("overlapping ReconcileByIndex got %v, want %v", old2, want2)
		}

		// Append where src overlaps old's spare capacity.
		buf3 := make([]reconcileFlat, 4)
		for i := range buf3 {
			buf3[i] = reconcileFlat{ID: i, Label: fmt.Sprint(i)}
		}
		old3 := buf3[:2]
		src3 := buf3[:4]
		want3 := slices.Clone(src3)
		Reconcile(&old3, src3, func(x reconcileFlat) int { return x.ID })
		if !slices.Equal(old3, want3) {
			t.Fatalf("spare-cap overlapping append got %v, want %v", old3, want3)
		}

		// ReconcileByIndex truncate leaves the slice it was given whole.
		pa, pb := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 2, Title: "b"}
		ptrs := []*storeTodo{pa, pb}
		full := ptrs
		ReconcileByIndex(&ptrs, []*storeTodo{{ID: 1, Title: "A"}})
		if len(ptrs) != 1 || ptrs[0] != pa || pa.Title != "A" || full[1] != pb {
			t.Fatalf("ReconcileByIndex truncate failed: len=%d full=%v", len(ptrs), full)
		}
	})
}

// A list that the caller still holds, as all the rows a filter shows some
// of, keeps its rows as the reconciled one gets shorter or longer.
func TestReconcileLeavesCallersRows(t *testing.T) {
	id := func(x *storeTodo) int { return x.ID }
	reconciles := map[string]func(dst *[]*storeTodo, src []*storeTodo){
		"Reconcile":        func(dst *[]*storeTodo, src []*storeTodo) { Reconcile(dst, src, id) },
		"ReconcileByIndex": ReconcileByIndex[*storeTodo],
	}
	for name, reconcile := range reconciles {
		t.Run(name, func(t *testing.T) {
			all := []*storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}, {ID: 3, Title: "c"}}
			want := slices.Clone(all)

			list := all
			reconcile(&list, all[:1]) // a filter matching the first row
			if !slices.Equal(list, want[:1]) || !slices.Equal(all, want) {
				t.Errorf("shorter: list %v, the caller's rows %v, want %v", list, all, want)
			}

			all = slices.Clone(want)
			list = all[:2]
			added := &storeTodo{ID: 9, Title: "new"}
			reconcile(&list, []*storeTodo{want[0], want[1], added})
			if !slices.Equal(list, []*storeTodo{want[0], want[1], added}) || !slices.Equal(all, want) {
				t.Errorf("longer: list %v, the caller's rows %v, want %v", list, all, want)
			}
		})
	}
}

// Values that change in a list of the same keys go in a slice of its own,
// so that the list as it was read before still tells what changed.
func TestReconcileLeavesValuesRead(t *testing.T) {
	type deep struct {
		ID   int
		Tags []string
	}
	flat := []reconcileFlat{{ID: 1, Label: "a"}, {ID: 2, Label: "b"}}
	list := flat
	Reconcile(&list, []reconcileFlat{{ID: 1, Label: "a"}, {ID: 2, Label: "B"}}, func(r reconcileFlat) int { return r.ID })
	if list[1].Label != "B" || flat[1].Label != "b" {
		t.Errorf("flat: list %v, read before %v", list, flat)
	}
	tagged := []deep{{1, []string{"a"}}, {2, []string{"b"}}}
	got := tagged
	Reconcile(&got, []deep{{1, []string{"a"}}, {2, []string{"B"}}}, func(d deep) int { return d.ID })
	if got[1].Tags[0] != "B" || tagged[1].Tags[0] != "b" {
		t.Errorf("deep: list %v, read before %v", got, tagged)
	}
}

func TestReconcileAllocations(t *testing.T) {
	const n = 200
	flatOld := make([]reconcileFlat, n)
	flatSrc := make([]reconcileFlat, n)
	for i := range n {
		flatOld[i] = reconcileFlat{ID: i, Label: fmt.Sprint("row-", i)}
		flatSrc[i] = flatOld[i]
	}
	flatKey := func(r reconcileFlat) int { return r.ID }

	// Warm up cached type info.
	Reconcile(&flatOld, flatSrc, flatKey)
	if allocs := testing.AllocsPerRun(50, func() {
		Reconcile(&flatOld, flatSrc, flatKey)
	}); allocs != 0 {
		t.Errorf("unchanged flat Reconcile allocated %v times, want 0", allocs)
	}
	// A changed value allocates the new slice alone, no map.
	if allocs := testing.AllocsPerRun(50, func() {
		flatSrc[n/2].Done = !flatSrc[n/2].Done
		Reconcile(&flatOld, flatSrc, flatKey)
	}); allocs > 1 {
		t.Errorf("flat same-order Reconcile allocated %v times, want 1", allocs)
	}

	// So do non-monotonic flat keys in the same order.
	permOld := slices.Clone(flatOld)
	permOld[0], permOld[5] = permOld[5], permOld[0]
	permSrc := slices.Clone(permOld)
	if allocs := testing.AllocsPerRun(50, func() {
		permSrc[3].Done = !permSrc[3].Done
		Reconcile(&permOld, permSrc, flatKey)
	}); allocs > 1 {
		t.Errorf("flat non-monotonic same-order Reconcile allocated %v times, want 1", allocs)
	}

	// Pointer slices with strictly monotonic keys allocate nothing.
	ptrOld := make([]*storeTodo, n)
	ptrSrc := make([]*storeTodo, n)
	for i := range n {
		ptrOld[i] = &storeTodo{ID: i, Title: fmt.Sprint("todo-", i)}
		ptrSrc[i] = &storeTodo{ID: i, Title: fmt.Sprint("todo-", i)}
	}
	ptrKey := func(x *storeTodo) int { return x.ID }
	Reconcile(&ptrOld, ptrSrc, ptrKey)
	if allocs := testing.AllocsPerRun(50, func() {
		ptrSrc[n/2].Done = !ptrSrc[n/2].Done
		Reconcile(&ptrOld, ptrSrc, ptrKey)
	}); allocs != 0 {
		t.Errorf("pointer monotonic Reconcile allocated %v times, want 0", allocs)
	}

	// An append and a tail truncate allocate the new slice alone, no map.
	growOld := make([]reconcileFlat, n, n+4)
	copy(growOld, flatOld)
	growSrc := make([]reconcileFlat, n+2)
	copy(growSrc, flatOld)
	growSrc[n] = reconcileFlat{ID: n, Label: "new1"}
	growSrc[n+1] = reconcileFlat{ID: n + 1, Label: "new2"}
	if allocs := testing.AllocsPerRun(50, func() {
		Reconcile(&growOld, growSrc, flatKey)
		Reconcile(&growOld, flatOld, flatKey)
	}); allocs > 2 {
		t.Errorf("monotonic append/truncate Reconcile allocated %v times, want 2", allocs)
	}

	// ReconcileByIndex on flat & pointer slices allocates nothing.
	ReconcileByIndex(&flatOld, flatSrc)
	if allocs := testing.AllocsPerRun(50, func() {
		flatSrc[n/2].Done = !flatSrc[n/2].Done
		ReconcileByIndex(&flatOld, flatSrc)
	}); allocs != 0 {
		t.Errorf("flat ReconcileByIndex allocated %v times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(50, func() {
		ptrSrc[n/2].Done = !ptrSrc[n/2].Done
		ReconcileByIndex(&ptrOld, ptrSrc)
	}); allocs != 0 {
		t.Errorf("pointer ReconcileByIndex allocated %v times, want 0", allocs)
	}
}

func TestReconcileDifferentialRandomized(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261214, 3701))

	t.Run("pointers_and_identity", func(t *testing.T) {
		key := func(x *storeTodo) int { return x.ID }
		var got, ref []*storeTodo
		nextID := 1

		makeItem := func(id int) *storeTodo {
			return &storeTodo{ID: id, Title: fmt.Sprintf("t%d", rng.IntN(6)), Done: rng.IntN(2) == 0}
		}

		for step := range 400 {
			var srcGot, srcRef []*storeTodo
			op := rng.IntN(8)
			switch op {
			case 0: // identical copy (same order, unchanged)
				for _, p := range got {
					cp := *p
					srcGot = append(srcGot, &cp)
					cp2 := *p
					srcRef = append(srcRef, &cp2)
				}
			case 1: // mutate 1-3 items in same order
				for _, p := range got {
					cp := *p
					if rng.IntN(5) == 0 {
						cp.Title = fmt.Sprintf("u%d", step)
						cp.Done = !cp.Done
					}
					cp2 := cp
					srcGot = append(srcGot, &cp)
					srcRef = append(srcRef, &cp2)
				}
			case 2: // append 1-3 strictly increasing keys
				for _, p := range got {
					cp := *p
					cp2 := cp
					srcGot = append(srcGot, &cp)
					srcRef = append(srcRef, &cp2)
				}
				for range 1 + rng.IntN(3) {
					id := nextID
					nextID++
					a := makeItem(id)
					b := *a
					srcGot = append(srcGot, a)
					srcRef = append(srcRef, &b)
				}
			case 3: // truncate tail
				keep := 0
				if len(got) > 0 {
					keep = rng.IntN(len(got) + 1)
				}
				for i := range keep {
					cp := *got[i]
					cp2 := cp
					srcGot = append(srcGot, &cp)
					srcRef = append(srcRef, &cp2)
				}
			case 4: // insert/edit near end
				for i, p := range got {
					if i == len(got)*3/4 && rng.IntN(2) == 0 {
						id := nextID
						nextID++
						a := makeItem(id)
						b := *a
						srcGot = append(srcGot, a)
						srcRef = append(srcRef, &b)
					}
					cp := *p
					cp2 := cp
					srcGot = append(srcGot, &cp)
					srcRef = append(srcRef, &cp2)
				}
			case 5: // random shuffle + random dup/new keys
				n := rng.IntN(16)
				for range n {
					id := rng.IntN(10)
					a := makeItem(id)
					b := *a
					srcGot = append(srcGot, a)
					srcRef = append(srcRef, &b)
				}
			case 6: // strictly descending fresh slice
				n := rng.IntN(12)
				for i := range n {
					id := 100 - i*2
					a := makeItem(id)
					b := *a
					srcGot = append(srcGot, a)
					srcRef = append(srcRef, &b)
				}
			case 7: // empty
			}

			// Snapshot original pointers & titles in got/ref to verify identity.
			gotMap := make(map[*storeTodo]int, len(got))
			for i, p := range got {
				gotMap[p] = i
			}
			refMap := make(map[*storeTodo]int, len(ref))
			for i, p := range ref {
				refMap[p] = i
			}
			gotSnap := slices.Clone(got)
			refSnap := slices.Clone(ref)

			Reconcile(&got, srcGot, key)
			referenceReconcile(&ref, srcRef, key)

			if len(got) != len(ref) {
				t.Fatalf("step %d (op %d): len got=%d ref=%d", step, op, len(got), len(ref))
			}
			for i := range got {
				if *got[i] != *ref[i] {
					t.Fatalf("step %d (op %d) idx %d: got=%+v ref=%+v", step, op, i, *got[i], *ref[i])
				}
				gi, gReused := gotMap[got[i]]
				ri, rReused := refMap[ref[i]]
				if gReused != rReused || (gReused && gi != ri) {
					t.Fatalf("step %d (op %d) idx %d: pointer reuse mismatch got=(%v,%d) ref=(%v,%d)",
						step, op, i, gReused, gi, rReused, ri)
				}
			}
			// Check every old pointer (including unreferenced duplicates) has identical state.
			for i := range gotSnap {
				if *gotSnap[i] != *refSnap[i] {
					t.Fatalf("step %d (op %d) old[%d]: got=%+v ref=%+v", step, op, i, *gotSnap[i], *refSnap[i])
				}
			}
		}
	})

	t.Run("flat_and_float_keys", func(t *testing.T) {
		type item struct {
			K float64
			V int
		}
		key := func(x item) float64 { return x.K }
		pool := []float64{-2, math.Copysign(0, -1), 0, 1.5, 2.5, 4, math.NaN()}
		var got, ref []item
		for step := range 400 {
			n := rng.IntN(12)
			src := make([]item, n)
			for i := range src {
				src[i] = item{K: pool[rng.IntN(len(pool))], V: rng.IntN(5)}
			}
			Reconcile(&got, src, key)
			referenceReconcile(&ref, src, key)
			if len(got) != len(ref) {
				t.Fatalf("step %d: len got=%d ref=%d", step, len(got), len(ref))
			}
			for i := range got {
				if got[i].V != ref[i].V || (math.IsNaN(got[i].K) != math.IsNaN(ref[i].K)) || (!math.IsNaN(got[i].K) && got[i].K != ref[i].K) {
					t.Fatalf("step %d idx %d: got=%+v ref=%+v", step, i, got[i], ref[i])
				}
			}
		}
	})
}

func BenchmarkReconcile3000Unchanged(b *testing.B) {
	old := make([]reconcileFlat, 3000)
	src := make([]reconcileFlat, 3000)
	for i := range old {
		old[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
		src[i] = old[i]
	}
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for b.Loop() {
		Reconcile(&old, src, key)
	}
}

func BenchmarkReconcile3000OneChanged(b *testing.B) {
	old := make([]reconcileFlat, 3000)
	var srcs [2][]reconcileFlat
	for k := range srcs {
		srcs[k] = make([]reconcileFlat, 3000)
	}
	for i := range old {
		old[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
		srcs[0][i] = old[i]
		srcs[1][i] = old[i]
	}
	srcs[0][1500].Label = "Changed 0"
	srcs[1][1500].Label = "Changed 1"
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		Reconcile(&old, srcs[i%2], key)
	}
}

func BenchmarkReconcile3000FreshStrings(b *testing.B) {
	old := make([]reconcileFlat, 3000)
	var srcs [2][]reconcileFlat
	for k := range srcs {
		srcs[k] = make([]reconcileFlat, 3000)
	}
	for i := range old {
		old[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
		// Distinct string backing storage per slice, as JSON unmarshaling produces.
		srcs[0][i] = reconcileFlat{ID: i, Label: string([]byte(old[i].Label))}
		srcs[1][i] = reconcileFlat{ID: i, Label: string([]byte(old[i].Label))}
	}
	srcs[0][1500].Label = "Changed 0"
	srcs[1][1500].Label = "Changed 1"
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		Reconcile(&old, srcs[i%2], key)
	}
}

func BenchmarkReconcile3000PointersOneChanged(b *testing.B) {
	old := make([]*storeTodo, 3000)
	var srcs [2][]*storeTodo
	for k := range srcs {
		srcs[k] = make([]*storeTodo, 3000)
	}
	for i := range old {
		lbl := fmt.Sprintf("Todo %d", i)
		old[i] = &storeTodo{ID: i, Title: lbl}
		srcs[0][i] = &storeTodo{ID: i, Title: lbl}
		srcs[1][i] = &storeTodo{ID: i, Title: lbl}
	}
	srcs[0][1500].Title = "Changed 0"
	srcs[1][1500].Title = "Changed 1"
	key := func(x *storeTodo) int { return x.ID }
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		Reconcile(&old, srcs[i%2], key)
	}
}

func BenchmarkReconcile3000AppendAndTruncate(b *testing.B) {
	base := make([]reconcileFlat, 3000)
	for i := range base {
		base[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
	}
	grown := append(slices.Clone(base), reconcileFlat{ID: 3000, Label: "Row 3000"})
	old := make([]reconcileFlat, 3000, 3002)
	copy(old, base)
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for b.Loop() {
		Reconcile(&old, grown, key)
		Reconcile(&old, base, key)
	}
}

func BenchmarkReconcile3000InsertNearEnd(b *testing.B) {
	base := make([]reconcileFlat, 3000)
	for i := range base {
		base[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
	}
	withInsert := make([]reconcileFlat, 0, 3001)
	withInsert = append(withInsert, base[:2950]...)
	withInsert = append(withInsert, reconcileFlat{ID: 9999, Label: "Inserted"})
	withInsert = append(withInsert, base[2950:]...)
	old := slices.Clone(base)
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for b.Loop() {
		Reconcile(&old, withInsert, key)
		Reconcile(&old, base, key)
	}
}

func BenchmarkReconcile3000Shuffled(b *testing.B) {
	base := make([]reconcileFlat, 3000)
	for i := range base {
		base[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
	}
	rev := slices.Clone(base)
	slices.Reverse(rev)
	old := slices.Clone(base)
	key := func(r reconcileFlat) int { return r.ID }
	b.ReportAllocs()
	for b.Loop() {
		Reconcile(&old, rev, key)
		Reconcile(&old, base, key)
	}
}

func BenchmarkReconcileByIndex3000(b *testing.B) {
	old := make([]reconcileFlat, 3000)
	var srcs [2][]reconcileFlat
	for k := range srcs {
		srcs[k] = make([]reconcileFlat, 3000)
	}
	for i := range old {
		old[i] = reconcileFlat{ID: i, Label: fmt.Sprintf("Row %d", i)}
		srcs[0][i] = old[i]
		srcs[1][i] = old[i]
	}
	srcs[0][1500].Label = "Changed 0"
	srcs[1][1500].Label = "Changed 1"
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		ReconcileByIndex(&old, srcs[i%2])
	}
}

func TestReconcileFlatSnapshots(t *testing.T) {
	key := func(r reconcileFlat) int { return r.ID }
	for _, tc := range []struct {
		name       string
		start, end int
	}{
		{"unchanged", 1, 4}, {"overlap", 0, 3}, {"grow", 0, 4}, {"shrink", 2, 4}, {"one", 1, 4}, {"reorder", 1, 4}, {"duplicate", 1, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			all := []reconcileFlat{{ID: 0}, {ID: 1}, {ID: 2}, {ID: 3}}
			old := all[1:]
			src := all[tc.start:tc.end]
			switch tc.name {
			case "one":
				src = slices.Clone(old)
				src[1].Label = "changed"
			case "reorder":
				src = slices.Clone(old)
				slices.Reverse(src)
			case "duplicate":
				src = slices.Clone(old)
				src[2].ID = 1
			case "unchanged":
				src = slices.Clone(old)
			}
			before, input := slices.Clone(all), slices.Clone(src)
			got := old
			Reconcile(&got, src, key)
			if !slices.Equal(got, input) || !slices.Equal(all, before) || !slices.Equal(src, input) {
				t.Fatal("wrong result or modified input")
			}
			if tc.name == "unchanged" {
				if &got[0] != &old[0] {
					t.Fatal("replaced unchanged rows")
				}
				return
			}
			for i := range got {
				got[i].Label = "edited"
			}
			if !slices.Equal(all, before) || !slices.Equal(src, input) {
				t.Fatal("result aliases a caller's rows")
			}
		})
	}
}

func TestReconcilePreservesEqualSignedZero(t *testing.T) {
	type row struct {
		ID    int
		Value [1]float64
	}
	dst := []row{{ID: 1, Value: [1]float64{math.Copysign(0, -1)}}, {ID: 2}}
	src := []row{{ID: 2}, {ID: 1}}
	Reconcile(&dst, src, func(r row) int { return r.ID })
	if dst[1].ID != 1 || !math.Signbit(dst[1].Value[0]) {
		t.Fatal("lost sign of matched zero")
	}
}

func TestReconcileFlatKeyOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  []int
		want []int
	}{
		{"same", []int{1, 2, 3}, []int{1, 1, 2, 2, 3, 3}},
		{"reverse", []int{3, 2, 1}, []int{1, 3, 1, 2, 3, 3, 2, 1}},
		{"grow", []int{1, 2, 3, 4}, []int{1, 1, 2, 2, 3, 3}},
		{"shrink", []int{1, 2}, []int{1, 1, 2, 2}},
		{"suffix", []int{1, 2, 4}, []int{1, 1, 2, 2, 3, 4, 1, 2, 3, 3, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := []int{1, 2, 3}
			var calls []int
			Reconcile(&old, tc.src, func(i int) int { calls = append(calls, i); return i })
			if !slices.Equal(calls, tc.want) {
				t.Fatalf("key calls %v, want %v", calls, tc.want)
			}
		})
	}
}

func TestReconcileReorderedCapacity(t *testing.T) {
	rows := make([]int, 33)
	for i := range rows {
		rows[i] = i
	}
	src := slices.Clone(rows)
	slices.Reverse(src)
	Reconcile(&rows, src, func(i int) int { return i })
	if cap(rows) != len(src) {
		t.Fatalf("capacity %d, want %d", cap(rows), len(src))
	}
}
