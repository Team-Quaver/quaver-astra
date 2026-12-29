package reactive

// Selector tells many readers whether a source equals their key, waking
// only the readers whose answer changed: when the selection of a list of
// 3,000 rows moves, two rows run, not 3,000. It updates before the
// effects of the flush, so that what reads both the source and a key's
// answer sees them agree.
type Selector[K comparable] struct {
	src     Reader[K]
	current K
	entries map[K]*Signal[bool]
	effect  *Effect
}

// NewSelector returns a selector of src, belonging to the current owner.
func NewSelector[K comparable](src Reader[K]) *Selector[K] {
	s := &Selector[K]{src: src, entries: map[K]*Signal[bool]{}}
	s.current = src.Peek()
	s.effect = newPreEffect(func() {
		k := src.Get()
		if k == s.current {
			return
		}
		prev := s.current
		s.current = k
		if e := s.entries[prev]; e != nil {
			e.Set(false)
		}
		if e := s.entries[k]; e != nil {
			e.Set(true)
		}
	})
	return s
}

// Is reports whether the source equals k, and subscribes the running memo
// or effect to that answer alone.
func (s *Selector[K]) Is(k K) bool {
	if rt.observer == nil {
		track(nil) // reports an untracked read, as any read
		return k == s.current
	}
	return entry(s.entries, k, k == s.current).Get()
}

// entry returns the signal of k in entries, made with v if there is none;
// it goes from entries once nothing reads it.
func entry[K comparable](entries map[K]*Signal[bool], k K, v bool) *Signal[bool] {
	e := entries[k]
	if e == nil {
		// The selector's pre-effect writes it, which runs where a write
		// of the app's would not belong.
		e = NewSignal(v).OwnedWrite()
		e.n.setUnwatched(func() {
			if entries[k] == e {
				delete(entries, k)
			}
		})
		entries[k] = e
	}
	return e
}
