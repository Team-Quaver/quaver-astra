package reactive

import (
	"reflect"
	"unsafe"
)

// Reconcile makes *dst hold src's entries in src's order, matching them
// with the entries of *dst by key, as Solid 2's reconcile(value, key): an
// entry whose key was there keeps its identity (a pointer stays the one
// it was, and takes the new value only where it differs), so that what
// reads an unchanged entry wakes for nothing. It is for data fetched
// again and replaced wholesale, in a store's Update. When nothing
// changed, *dst is left as it was. Keys not equal to themselves, as a
// NaN, and the second and later entries of a key, match nothing.
func Reconcile[E any, K comparable](dst *[]E, src []E, key func(E) K) {
	old := *dst
	at := make(map[K]int, len(old))
	for i, e := range old {
		if k := key(e); k == k {
			if _, ok := at[k]; !ok {
				at[k] = i
			}
		}
	}
	merge := mergeFunc[E]()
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
		delete(at, k) // matched once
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

// ReconcileByIndex makes *dst hold src's entries, matching them by
// position, as Solid 2's reconcile(value, null): the entry at index i
// takes src[i]'s value where it differs, a pointer keeping its identity.
// It is for data of a fixed shape that changes in place, as a dashboard's.
func ReconcileByIndex[E any](dst *[]E, src []E) {
	old := *dst
	merge := mergeFunc[E]()
	if len(old) == len(src) {
		for i := range src {
			old[i], _ = merge(old[i], src[i])
		}
		return
	}
	out := make([]E, len(src))
	for i := range src {
		if i < len(old) {
			out[i], _ = merge(old[i], src[i])
		} else {
			out[i] = src[i]
		}
	}
	*dst = out
}

// mergeFunc returns how Reconcile gives an entry, o, a new value, n: the
// entry, and whether it kept its value. A pointer stays o, and takes
// what n points to where that differs.
func mergeFunc[E any]() func(o, n E) (E, bool) {
	t := reflect.TypeFor[E]()
	if t.Kind() != reflect.Pointer {
		same := sameFunc[E](t)
		return func(o, n E) (E, bool) {
			if same(o, n) {
				return o, true
			}
			return n, false
		}
	}
	et := t.Elem()
	var eq func(a, b unsafe.Pointer) bool
	if flatType(et) {
		eq = equalFunc(et)
	} else {
		eq = func(a, b unsafe.Pointer) bool {
			return reflect.DeepEqual(reflect.NewAt(et, a).Elem().Interface(), reflect.NewAt(et, b).Elem().Interface())
		}
	}
	return func(o, n E) (E, bool) {
		op := *(*unsafe.Pointer)(unsafe.Pointer(&o))
		np := *(*unsafe.Pointer)(unsafe.Pointer(&n))
		switch {
		case op == np:
			return o, true
		case op == nil || np == nil:
			return n, false
		case eq(op, np):
			return o, true
		}
		reflect.NewAt(et, op).Elem().Set(reflect.NewAt(et, np).Elem())
		return o, false
	}
}

// sameFunc returns how Reconcile tells a value unchanged: with == where
// it compares (and an interface in it holds what does), else as
// reflect.DeepEqual.
func sameFunc[E any](t reflect.Type) func(a, b E) bool {
	if !t.Comparable() {
		return func(a, b E) bool { return reflect.DeepEqual(a, b) }
	}
	return func(a, b E) (eq bool) {
		defer func() {
			if recover() != nil {
				eq = reflect.DeepEqual(a, b)
			}
		}()
		return any(a) == any(b)
	}
}
