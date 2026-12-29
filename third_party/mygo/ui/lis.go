package ui

import "reflect"

// lisWork holds reusable integer workspaces for O(k log k) longest increasing
// subsequence computation used by keyed list reconciliation (For, ForStore).
// Keep flags are generation-stamped so clearing costs O(1) with zero allocs.
type lisWork struct {
	pilesVal []int32
	pilesPos []int32
	pred     []int32
	keepGen  []uint32
	gen      uint32
}

// mark computes the longest strictly increasing subsequence of non-negative
// positions in oldPos and marks those indices as kept for this generation.
func (w *lisWork) mark(oldPos []int32) {
	w.gen++
	if w.gen == 0 {
		clear(w.keepGen)
		w.gen = 1
	}
	n := len(oldPos)
	if n == 0 {
		return
	}
	if cap(w.keepGen) < n {
		c := max(cap(w.keepGen)*2, n)
		w.pilesVal = make([]int32, c)
		w.pilesPos = make([]int32, c)
		w.pred = make([]int32, c)
		w.keepGen = make([]uint32, c)
	}
	pilesVal := w.pilesVal[:n]
	pilesPos := w.pilesPos[:n]
	pred := w.pred[:n]
	keepGen := w.keepGen[:n]
	gen := w.gen

	pileCount := 0
	for i, val := range oldPos {
		if val < 0 {
			continue
		}
		lo, hi := 0, pileCount
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if pilesVal[mid] < val {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		pilesVal[lo] = val
		pilesPos[lo] = int32(i)
		if lo > 0 {
			pred[i] = pilesPos[lo-1]
		} else {
			pred[i] = -1
		}
		if lo == pileCount {
			pileCount++
		}
	}
	if pileCount > 0 {
		for k := pilesPos[pileCount-1]; k >= 0; k = pred[k] {
			keepGen[k] = gen
		}
	}
}

// kept reports whether index i belongs to the last computed LIS.
func (w *lisWork) kept(i int) bool {
	return i >= 0 && i < len(w.keepGen) && w.keepGen[i] == w.gen
}

// maxRetainedForScratch bounds per-window transient list-reconciliation scratch
// kept between updates so small/medium lists avoid reallocations while huge
// reorders never pin hundreds of kilobytes of idle scratch.
const maxRetainedForScratch = 256

// forScratch holds transient reconciliation workspaces shared by all For and
// ForStore lists in an engine. Callers check out via takeForScratch and return
// via putForScratch so nested For/ForStore mounts remain reentrant.
type forScratch struct {
	order  []nodeID
	oldPos []int32
	added  []nodeID
	lis    lisWork
}

func (e *engine) takeForScratch() forScratch {
	s := e.forScratch
	e.forScratch = forScratch{}
	return s
}

func (e *engine) putForScratch(s forScratch) {
	if cap(s.order) > maxRetainedForScratch {
		s.order = nil
	} else {
		s.order = s.order[:0]
	}
	if cap(s.oldPos) > maxRetainedForScratch {
		s.oldPos = nil
	} else {
		s.oldPos = s.oldPos[:0]
	}
	if cap(s.added) > maxRetainedForScratch {
		s.added = nil
	} else {
		s.added = s.added[:0]
	}
	if cap(s.lis.keepGen) > maxRetainedForScratch {
		s.lis = lisWork{}
	}
	e.forScratch = s
}

// noNaNKey reports whether keys of type K can never be NaN (so k == k always
// holds and identical flat items always map to equal non-NaN keys).
func noNaNKey[K comparable]() bool {
	switch reflect.TypeFor[K]().Kind() {
	case reflect.Bool, reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}
