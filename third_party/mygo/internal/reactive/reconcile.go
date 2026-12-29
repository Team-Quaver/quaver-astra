package reactive

import (
	"cmp"
	"reflect"
	"slices"
	"sync"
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
	if len(old) == 0 {
		if len(src) == 0 {
			return
		}
		out := make([]E, len(src))
		copy(out, src)
		*dst = out
		return
	}
	if len(src) == 0 {
		*dst = make([]E, 0)
		return
	}

	info := reconcileInfoOf[E]()

	// Fast path 1a: flat element type, same length. Flat values have no
	// pointer identity to preserve and merge writes value copies, so keys
	// matching in place need neither a map nor monotonicity.
	var prefix int
	var prefixMono, allMono bool
	if info.flat && len(old) == len(src) {
		prefix = len(old)
		firstDiff := -1
		for i := range old {
			ko := key(old[i])
			if ko != key(src[i]) || ko != ko {
				prefix = i
				break
			}
			if firstDiff < 0 && info.safeEq && any(old[i]) != any(src[i]) {
				firstDiff = i
			}
		}
		if prefix == len(old) {
			if info.safeEq {
				if firstDiff < 0 {
					return
				}
				out := slices.Clone(old)
				out[firstDiff] = src[firstDiff]
				for i := firstDiff + 1; i < len(src); i++ {
					if any(old[i]) != any(src[i]) {
						out[i] = src[i]
					}
				}
				*dst = out
				return
			}
			*dst = mergeSameKeys(old, src, info)
			return
		}
		if prefix > 0 && prefix >= len(old)/2 {
			allMono = isStrictlyMonotonic(old, key)
		}
	} else {
		prefix, prefixMono, allMono = scanReconcileKeys(old, src, key)

		// Fast path 1b: same length and every key matched in place with provably
		// unique (strictly monotonic) keys, safe for pointers and deep types too.
		if prefix == len(old) && len(old) == len(src) && allMono {
			*dst = mergeSameKeys(old, src, info)
			return
		}

		// Fast path 2: pure append after a provably unique matching prefix.
		// Every key in old is consumed by 0..len(old)-1, so src[len(old):]
		// can never match any remaining entry in old.
		if prefix == len(old) && len(src) > len(old) && allMono {
			*dst = mergeSlice(old, src, info)
			return
		}

		// Fast path 3: pure tail truncation after a provably unique matching
		// prefix. Because the map retains the first index of each key, unique
		// keys in old[:prefix] always match 0..prefix-1 regardless of old[prefix:].
		if prefix == len(src) && len(src) < len(old) && prefixMono {
			*dst = mergeSlice(old, src, info)
			return
		}
	}

	// General path: if all of old is strictly monotonic and at least half
	// matched as a prefix, old[:prefix] is disjoint from old[prefix:] and
	// only the suffix needs to be indexed.
	start := 0
	if prefix > 0 && allMono {
		start = prefix
	}

	// The length or a key changed. Flat values with no signed zero
	// need no identity lookup: matching an equal value gives the same
	// result as copying it. Keep the key visits in order, including
	// the suffix after a monotonic prefix. Interface keys still need
	// the map's dynamic comparability checks.
	if info.copyValues && noInterface(reflect.TypeFor[K]()) {
		for i := start; i < len(old); i++ {
			key(old[i])
		}
		for i := start; i < len(src); i++ {
			key(src[i])
		}
		out := make([]E, len(src))
		copy(out, src)
		*dst = out
		return
	}

	at := make(map[K]int, len(old)-start)
	for i := start; i < len(old); i++ {
		if k := key(old[i]); k == k {
			if _, ok := at[k]; !ok {
				at[k] = i
			}
		}
	}

	var out []E
	unchanged := len(old) == len(src)
	ensureOut := func(i int) {
		if out == nil {
			out = make([]E, len(src))
			copy(out, old[:i])
		}
	}

	for i := range start {
		v, kept := mergeEntry(old[i], src[i], info)
		if !kept {
			unchanged = false
		}
		if out != nil {
			out[i] = v
		} else if !kept {
			ensureOut(i)
			out[i] = v
		}
	}
	for i := start; i < len(src); i++ {
		e := src[i]
		k := key(e)
		j, ok := at[k]
		if !ok {
			unchanged = false
			ensureOut(i)
			out[i] = e
			continue
		}
		delete(at, k) // matched once
		v, kept := mergeEntry(old[j], e, info)
		if !kept || j != i {
			unchanged = false
		}
		if out != nil {
			out[i] = v
		} else if !kept || j != i {
			ensureOut(i)
			out[i] = v
		}
	}
	if !unchanged {
		if out == nil {
			out = make([]E, len(src))
			copy(out, old[:len(src)])
		}
		*dst = out
	}
}

// ReconcileByIndex makes *dst hold src's entries, matching them by
// position, as Solid 2's reconcile(value, null): the entry at index i
// takes src[i]'s value where it differs, a pointer keeping its identity.
// It is for data of a fixed shape that changes in place, as a dashboard's.
func ReconcileByIndex[E any](dst *[]E, src []E) {
	old := *dst
	if len(src) == 0 {
		if len(old) != 0 {
			*dst = make([]E, 0)
		}
		return
	}
	if len(old) == 0 {
		out := make([]E, len(src))
		copy(out, src)
		*dst = out
		return
	}
	info := reconcileInfoOf[E]()
	if len(old) == len(src) && safeInPlace(old, src) {
		mergeSliceInPlace(old, src, info)
		return
	}
	*dst = mergeSlice(old, src, info)
}

// reconcileInfo caches reflection-derived comparison rules per element type.
type reconcileInfo struct {
	isPtr      bool
	copyValues bool
	flat       bool
	comparable bool
	safeEq     bool // comparable with no interface fields: == never panics
	elem       reflect.Type
	elemEq     func(a, b unsafe.Pointer) bool
}

var reconcileInfos sync.Map // map[reflect.Type]*reconcileInfo

func reconcileInfoOf[E any]() *reconcileInfo {
	t := reflect.TypeFor[E]()
	if v, ok := reconcileInfos.Load(t); ok {
		return v.(*reconcileInfo)
	}
	info := &reconcileInfo{
		isPtr:      t.Kind() == reflect.Pointer,
		flat:       flatType(t),
		comparable: t.Comparable(),
	}
	info.copyValues = info.flat && info.comparable && !hasSignedZero(t)
	if info.comparable {
		info.safeEq = info.flat || noInterface(t)
	}
	if info.isPtr {
		et := t.Elem()
		info.elem = et
		if flatType(et) {
			info.elemEq = equalFunc(et)
		} else {
			info.elemEq = func(a, b unsafe.Pointer) bool {
				return reflect.DeepEqual(reflect.NewAt(et, a).Elem().Interface(), reflect.NewAt(et, b).Elem().Interface())
			}
		}
	}
	actual, _ := reconcileInfos.LoadOrStore(t, info)
	return actual.(*reconcileInfo)
}

// Equal floats can have different signs of zero. Keep the old value
// of an equal keyed entry for those types, including nested fields.
func hasSignedZero(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128:
		return true
	case reflect.Array:
		return hasSignedZero(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if hasSignedZero(t.Field(i).Type) {
				return true
			}
		}
	}
	return false
}

// noInterface reports whether t contains no interface types, so == on a
// comparable type cannot panic on dynamic uncomparable values.
func noInterface(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array:
		return t.Len() == 0 || noInterface(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if !noInterface(t.Field(i).Type) {
				return false
			}
		}
		return true
	}
	return true
}

// mergeSlice returns src's entries, merged with those of old at the same
// indexes, in a slice of its own: the caller may hold old's array too, as
// all the rows a filter shows some of, so a list that gets shorter or
// longer neither clears the entries that went nor appends in old's array.
func mergeSlice[E any](old, src []E, info *reconcileInfo) []E {
	out := make([]E, len(src))
	n := min(len(old), len(src))
	for i := range n {
		out[i], _ = mergeEntry(old[i], src[i], info)
	}
	copy(out[n:], src[n:])
	return out
}

// mergeSameKeys returns old, whose entries have the keys of src's at the
// same indexes, merged with them: old itself while its entries stay, as
// pointers do whatever they point to, else a copy with the new ones. What
// read old before, as a memo of it, then tells the two apart.
func mergeSameKeys[E any](old, src []E, info *reconcileInfo) []E {
	out := old
	copied := false
	set := func(i int, v E) {
		if !copied {
			out, copied = slices.Clone(old), true
		}
		out[i] = v
	}
	if !info.isPtr && info.safeEq {
		for i := range src {
			if any(old[i]) != any(src[i]) {
				set(i, src[i])
			}
		}
		return out
	}
	for i := range src {
		if v, kept := mergeEntry(old[i], src[i], info); !kept && (!info.isPtr || any(v) != any(old[i])) {
			set(i, v)
		}
	}
	return out
}

func mergeSliceInPlace[E any](old, src []E, info *reconcileInfo) {
	if !info.isPtr && info.safeEq {
		for i := range src {
			if any(old[i]) != any(src[i]) {
				old[i] = src[i]
			}
		}
		return
	}
	for i := range src {
		if v, kept := mergeEntry(old[i], src[i], info); !kept {
			old[i] = v
		}
	}
}

func mergeEntry[E any](o, n E, info *reconcileInfo) (E, bool) {
	if !info.isPtr {
		if sameEntry(o, n, info) {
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
	case info.elemEq(op, np):
		return o, true
	}
	reflect.NewAt(info.elem, op).Elem().Set(reflect.NewAt(info.elem, np).Elem())
	return o, false
}

func sameEntry[E any](a, b E, info *reconcileInfo) (eq bool) {
	if info.safeEq {
		return any(a) == any(b)
	}
	if !info.comparable {
		return reflect.DeepEqual(a, b)
	}
	defer func() {
		if recover() != nil {
			eq = reflect.DeepEqual(a, b)
		}
	}()
	return any(a) == any(b)
}

// scanReconcileKeys finds the longest matching key prefix of old and src
// (excluding NaN keys) and checks whether old's keys are strictly monotonic
// (ascending or descending), which proves uniqueness without a map.
func scanReconcileKeys[E any, K comparable](old, src []E, key func(E) K) (prefix int, prefixMono, allMono bool) {
	nOld, nSrc := len(old), len(src)
	minN := min(nOld, nSrc)
	kind := reflect.TypeFor[K]().Kind()
	ordered := isOrderedKeyKind(kind)

	var prev K
	dir := 0 // 0: undecided, 1: ascending, -1: descending, 2: broken
	prefix = minN
	prefixMono = true
	for i := range minN {
		ko := key(old[i])
		if ko != ko {
			prefix = i
			prefixMono = dir != 2
			return prefix, prefixMono, false
		}
		nextDir := dir
		if i > 0 {
			if !ordered {
				nextDir = 2
			} else if nextDir != 2 {
				c := cmpKey(kind, prev, ko)
				if c == 0 {
					nextDir = 2
				} else if nextDir == 0 {
					nextDir = c
				} else if nextDir != c {
					nextDir = 2
				}
			}
		}
		if ko != key(src[i]) {
			prefix = i
			prefixMono = dir != 2
			// Only scan the rest of old for allMono if a large prefix matched
			// so shrinking the map is worth the extra key pass.
			if prefix == 0 || prefix < nOld/2 || nextDir == 2 {
				return prefix, prefixMono, false
			}
			dir = nextDir
			prev = ko
			for j := i + 1; j < nOld; j++ {
				kj := key(old[j])
				if kj != kj {
					return prefix, prefixMono, false
				}
				c := cmpKey(kind, prev, kj)
				if c == 0 || (dir != 0 && dir != c) {
					return prefix, prefixMono, false
				}
				if dir == 0 {
					dir = c
				}
				prev = kj
			}
			return prefix, prefixMono, true
		}
		dir = nextDir
		prev = ko
	}
	prefixMono = dir != 2
	if nOld == minN {
		return prefix, prefixMono, prefixMono
	}
	// len(src) < len(old) and every src[i] matched old[i]; Fast path 3 only
	// needs prefixMono, so skip scanning old[minN:].
	return prefix, prefixMono, false
}

// isStrictlyMonotonic reports whether every key in s is non-NaN and strictly
// ascending or strictly descending.
func isStrictlyMonotonic[E any, K comparable](s []E, key func(E) K) bool {
	if len(s) == 0 {
		return true
	}
	prev := key(s[0])
	if prev != prev {
		return false
	}
	if len(s) == 1 {
		return true
	}
	kind := reflect.TypeFor[K]().Kind()
	if !isOrderedKeyKind(kind) {
		return false
	}
	dir := 0
	for i := 1; i < len(s); i++ {
		k := key(s[i])
		if k != k {
			return false
		}
		c := cmpKey(kind, prev, k)
		if c == 0 || (dir != 0 && dir != c) {
			return false
		}
		if dir == 0 {
			dir = c
		}
		prev = k
	}
	return true
}

func isOrderedKeyKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64, reflect.String:
		return true
	}
	return false
}

// cmpOrd compares two ordered values, returning -1 if x < y, 1 if x > y,
// and 0 if equal (or either is NaN, so NaN breaks monotonicity).
func cmpOrd[T cmp.Ordered](x, y T) int {
	if x < y {
		return -1
	}
	if x > y {
		return 1
	}
	return 0
}

// cmpKey compares two non-NaN ordered keys of the same reflect.Kind, returning
// -1 if a < b, 1 if a > b, and 0 if equal (or NaN).
func cmpKey[K comparable](kind reflect.Kind, a, b K) int {
	switch kind {
	case reflect.Int:
		return cmpOrd(*(*int)(unsafe.Pointer(&a)), *(*int)(unsafe.Pointer(&b)))
	case reflect.Int64:
		return cmpOrd(*(*int64)(unsafe.Pointer(&a)), *(*int64)(unsafe.Pointer(&b)))
	case reflect.Int32:
		return cmpOrd(*(*int32)(unsafe.Pointer(&a)), *(*int32)(unsafe.Pointer(&b)))
	case reflect.Uint:
		return cmpOrd(*(*uint)(unsafe.Pointer(&a)), *(*uint)(unsafe.Pointer(&b)))
	case reflect.Uint64:
		return cmpOrd(*(*uint64)(unsafe.Pointer(&a)), *(*uint64)(unsafe.Pointer(&b)))
	case reflect.Uint32:
		return cmpOrd(*(*uint32)(unsafe.Pointer(&a)), *(*uint32)(unsafe.Pointer(&b)))
	case reflect.Uintptr:
		return cmpOrd(*(*uintptr)(unsafe.Pointer(&a)), *(*uintptr)(unsafe.Pointer(&b)))
	case reflect.String:
		return cmpOrd(*(*string)(unsafe.Pointer(&a)), *(*string)(unsafe.Pointer(&b)))
	case reflect.Float64:
		return cmpOrd(*(*float64)(unsafe.Pointer(&a)), *(*float64)(unsafe.Pointer(&b)))
	case reflect.Float32:
		return cmpOrd(*(*float32)(unsafe.Pointer(&a)), *(*float32)(unsafe.Pointer(&b)))
	case reflect.Int16:
		return cmpOrd(*(*int16)(unsafe.Pointer(&a)), *(*int16)(unsafe.Pointer(&b)))
	case reflect.Int8:
		return cmpOrd(*(*int8)(unsafe.Pointer(&a)), *(*int8)(unsafe.Pointer(&b)))
	case reflect.Uint16:
		return cmpOrd(*(*uint16)(unsafe.Pointer(&a)), *(*uint16)(unsafe.Pointer(&b)))
	case reflect.Uint8:
		return cmpOrd(*(*uint8)(unsafe.Pointer(&a)), *(*uint8)(unsafe.Pointer(&b)))
	}
	return 0
}

// safeInPlace reports whether writing old[i] = src[i] in ascending order
// cannot overwrite an unread element of src.
func safeInPlace[E any](old, src []E) bool {
	if len(old) == 0 || len(src) == 0 || &old[0] == &src[0] {
		return true
	}
	return disjointSlices(old, src)
}

func disjointSlices[E any](a, b []E) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	var zero E
	sz := unsafe.Sizeof(zero)
	if sz == 0 {
		return true
	}
	aLo := uintptr(unsafe.Pointer(&a[0]))
	bLo := uintptr(unsafe.Pointer(&b[0]))
	aHi := aLo + uintptr(len(a))*sz
	bHi := bLo + uintptr(len(b))*sz
	return aHi <= bLo || bHi <= aLo
}
