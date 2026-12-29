package reactive

// Set is a set of keys whose readers follow only what they asked about:
// Has(k) follows whether k is in it, so that adding or taking out a key
// wakes the readers of that key alone, as Selector does for one value.
// Len and Keys follow the whole set. It is the selection of a list whose
// user chooses several rows, or the items of a tree that are open.
type Set[K comparable] struct {
	keys    map[K]struct{}
	entries map[K]*Signal[bool]
	// all changes whenever the set does, for Len and Keys.
	all Signal[struct{}]
}

// NewSet returns a set holding keys.
func NewSet[K comparable](keys ...K) *Set[K] {
	s := &Set[K]{keys: make(map[K]struct{}, len(keys)), entries: map[K]*Signal[bool]{}}
	s.all.n = sourceNode{kind: kindSignal}
	for _, k := range keys {
		s.keys[k] = struct{}{}
	}
	return s
}

// SetRevision returns the revision of s without subscribing to changes.
func SetRevision[K comparable](s *Set[K]) uint64 { return s.all.n.version }

// Has reports whether k is in the set, and subscribes the running memo or
// effect to that answer alone.
func (s *Set[K]) Has(k K) bool {
	_, in := s.keys[k]
	if rt.observer == nil {
		track(nil) // reports an untracked read, as any read
		return in
	}
	return entry(s.entries, k, in).Get()
}

// PeekHas reports whether k is in the set, subscribing nothing.
func (s *Set[K]) PeekHas(k K) bool {
	_, in := s.keys[k]
	return in
}

// Len returns how many keys the set holds, and follows the whole set.
func (s *Set[K]) Len() int {
	s.all.Get()
	return len(s.keys)
}

// PeekLen returns how many keys the set holds, subscribing nothing.
func (s *Set[K]) PeekLen() int { return len(s.keys) }

// Keys returns the keys of the set, in no order, and follows the whole
// set.
func (s *Set[K]) Keys() []K {
	s.all.Get()
	return s.PeekKeys()
}

// PeekKeys returns the keys of the set, in no order, subscribing nothing.
func (s *Set[K]) PeekKeys() []K {
	out := make([]K, 0, len(s.keys))
	for k := range s.keys {
		out = append(out, k)
	}
	return out
}

// Set puts k in the set, or takes it out, and reports whether that
// changed the set.
func (s *Set[K]) Set(k K, in bool) bool {
	if inOwned() {
		checkWrite(&s.all.n)
	}
	if _, was := s.keys[k]; was == in {
		return false
	}
	if in {
		s.keys[k] = struct{}{}
	} else {
		delete(s.keys, k)
	}
	enterBatch()
	defer exitBatch()
	if e := s.entries[k]; e != nil {
		e.Set(in)
	}
	changed(&s.all.n) // reported above
	return true
}

// Add puts k in the set.
func (s *Set[K]) Add(k K) { s.Set(k, true) }

// Delete takes k out of the set.
func (s *Set[K]) Delete(k K) { s.Set(k, false) }

// Toggle puts k in the set or takes it out.
func (s *Set[K]) Toggle(k K) {
	_, in := s.keys[k]
	s.Set(k, !in)
}

// Clear takes every key out of the set and reports whether it held any.
// It wakes the readers of the keys it held, and of the whole set.
func (s *Set[K]) Clear() bool {
	if inOwned() {
		checkWrite(&s.all.n)
	}
	if len(s.keys) == 0 {
		return false
	}
	enterBatch()
	defer exitBatch()
	for k := range s.keys {
		if e := s.entries[k]; e != nil {
			e.Set(false)
		}
	}
	clear(s.keys)
	changed(&s.all.n) // reported above
	return true
}

// Replace makes keys the set's only keys. It wakes the readers of the
// keys that came or went, and of the whole set if it changed.
func (s *Set[K]) Replace(keys ...K) {
	if inOwned() {
		checkWrite(&s.all.n)
	}
	enterBatch()
	defer exitBatch()
	next := make(map[K]struct{}, len(keys))
	for _, k := range keys {
		next[k] = struct{}{}
	}
	diff := false
	for k := range s.keys {
		if _, in := next[k]; !in {
			diff = true
			if e := s.entries[k]; e != nil {
				e.Set(false)
			}
		}
	}
	for k := range next {
		if _, was := s.keys[k]; !was {
			diff = true
			if e := s.entries[k]; e != nil {
				e.Set(true)
			}
		}
	}
	s.keys = next
	if diff {
		changed(&s.all.n) // reported above
	}
}
