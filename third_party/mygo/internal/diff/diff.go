// Package diff compares sequences: the lines of two texts, or the words
// of two lines. It finds the changes with the histogram algorithm of git
// (xhistogram.c), which anchors on lines that occur rarely and so keeps
// the matches people expect in source code, falling back to Myers's O(ND)
// algorithm, with xdiff's cost limit, where every line repeats too often.
// Groups of changed lines are then slid to start and end where blank
// lines and indentation make them read as whole blocks, with git's indent
// heuristic.
package diff

// Hunk is a change: the elements A0 to A1 of the old sequence replaced by
// B0 to B1 of the new one. A0 == A1 is an insertion before A0, B0 == B1 a
// deletion.
type Hunk struct{ A0, A1, B0, B1 int }

// Ints compares two sequences of interned elements, equal elements having
// equal values, and returns the hunks turning a into b, in order.
func Ints(a, b []int32) []Hunk {
	return intsWithDense(a, b, denseIDCount(a, b))
}

func intsWithDense(a, b []int32, numIDs int) []Hunk {
	d := differ{a: a, b: b, numIDs: numIDs}
	d.histogram(0, len(a), 0, len(b), 0)
	return d.hunks()
}

// denseIDCount returns max(a, b)+1 when all elements are non-negative and
// dense enough for a flat slice indexed by element ID, or 0 to use a map.
func denseIDCount(a, b []int32) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	limit := int32(min(2*(len(a)+len(b))+256, 1<<20))
	var maxID int32 = -1
	for _, v := range a {
		if v < 0 || v >= limit {
			return 0
		}
		if v > maxID {
			maxID = v
		}
	}
	for _, v := range b {
		if v < 0 || v >= limit {
			return 0
		}
		if v > maxID {
			maxID = v
		}
	}
	return int(maxID) + 1
}

// Lines compares the lines of two texts and returns the hunks of lines
// turning a into b, slid to read as blocks of code.
func Lines(a, b []string) []Hunk {
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for len(a)-s > p && len(b)-s > p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	if p+s == len(a) && len(a) == len(b) {
		return nil
	}
	aMid, bMid := a[p:len(a)-s], b[p:len(b)-s]
	marks := make([]bool, len(a)+len(b))
	da, db := marks[:len(a):len(a)], marks[len(a):]
	if len(aMid) == 0 || len(bMid) == 0 {
		for i := p; i < len(a)-s; i++ {
			da[i] = true
		}
		for i := p; i < len(b)-s; i++ {
			db[i] = true
		}
	} else {
		ia, ib, numIDs := internCount(aMid, bMid, nil)
		d := differ{
			a:      ia,
			b:      ib,
			da:     da[p : len(a)-s],
			db:     db[p : len(b)-s],
			numIDs: numIDs,
		}
		d.histogram(0, len(ia), 0, len(ib), 0)
	}
	compact(da, db, nil, a)
	compact(db, da, nil, b)
	return hunksFromMarks(da, db)
}

// LinesBy compares lines by key and uses the original lines to score
// where to start and end each block.
func LinesBy(a, b []string, key func(string) string) []Hunk {
	ia, ib, numIDs := internCount(a, b, key)
	return lineHunks(a, b, ia, ib, numIDs)
}

func lineHunks(a, b []string, ia, ib []int32, numIDs int) []Hunk {
	d := differ{a: ia, b: ib, numIDs: numIDs}
	d.histogram(0, len(ia), 0, len(ib), 0)
	if d.da == nil {
		return nil
	}
	compact(d.da, d.db, ia, a)
	compact(d.db, d.da, ib, b)
	return d.hunks()
}

// Intern numbers the distinct strings of a and b, equal strings sharing a
// number.
func Intern(a, b []string) ([]int32, []int32) {
	ia, ib, _ := internCount(a, b, nil)
	return ia, ib
}

func internCount(a, b []string, key func(string) string) ([]int32, []int32, int) {
	hint := min(max(len(a), len(b)), 256)
	ids := make(map[string]int32, hint)
	buf := make([]int32, len(a)+len(b))
	ia, ib := buf[:len(a):len(a)], buf[len(a):]
	if key == nil {
		for i, v := range a {
			id, ok := ids[v]
			if !ok {
				id = int32(len(ids))
				ids[v] = id
			}
			ia[i] = id
		}
		for i, v := range b {
			id, ok := ids[v]
			if !ok {
				id = int32(len(ids))
				ids[v] = id
			}
			ib[i] = id
		}
	} else {
		for i, v := range a {
			v = key(v)
			id, ok := ids[v]
			if !ok {
				id = int32(len(ids))
				ids[v] = id
			}
			ia[i] = id
		}
		for i, v := range b {
			v = key(v)
			id, ok := ids[v]
			if !ok {
				id = int32(len(ids))
				ids[v] = id
			}
			ib[i] = id
		}
	}
	return ia, ib, len(ids)
}

// differ marks the elements of a and b that the hunks change.
type differ struct {
	a, b       []int32
	da, db     []bool  // changed elements
	next, cnt  []int32 // histogram scratch, by position in a
	numIDs     int     // > 0 when all IDs in a and b are in [0, numIDs)
	dense      []denseRec
	gen        uint32
	recs       map[int32]record
	recsCap    int
	myersV     []int
	myersExtra int
}

type record struct{ first, count int32 }

type denseRec struct {
	gen   uint32
	first int32
	count int32
}

func (d *differ) mark(a0, a1, b0, b1 int) {
	if a0 == a1 && b0 == b1 {
		return
	}
	if d.da == nil {
		marks := make([]bool, len(d.a)+len(d.b))
		d.da, d.db = marks[:len(d.a):len(d.a)], marks[len(d.a):]
	}
	for i := a0; i < a1; i++ {
		d.da[i] = true
	}
	for i := b0; i < b1; i++ {
		d.db[i] = true
	}
}

// hunks turns the marks into hunks.
func (d *differ) hunks() []Hunk {
	if d.da == nil {
		return nil
	}
	return hunksFromMarks(d.da, d.db)
}

func hunksFromMarks(da, db []bool) []Hunk {
	var out []Hunk
	i, j := 0, 0
	for i < len(da) || j < len(db) {
		if i < len(da) && j < len(db) && !da[i] && !db[j] {
			i++
			j++
			continue
		}
		h := Hunk{A0: i, B0: j}
		for i < len(da) && da[i] {
			i++
		}
		for j < len(db) && db[j] {
			j++
		}
		h.A1, h.B1 = i, j
		if h.A0 == h.A1 && h.B0 == h.B1 {
			// Unpaired unchanged elements cannot happen; never loop.
			if i < len(da) {
				i++
			}
			if j < len(db) {
				j++
			}
			continue
		}
		out = append(out, h)
	}
	return out
}
