package ui

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"
)

// What Dynamic and DynamicOn make anew is counted where it is made, in
// Testers (Tester.Remakes) and windows with developer tools (the
// inspector's Issues): by the place of the code that made the boundary,
// each frame. Every run of one makes its elements in an owner of its own
// and disposes what showed: nodes, owners, sizes and Enter states start
// over, the focus alone carried by its path. A key equal by identity
// alone, as a memo returning a copy of the same contents, makes it all
// anew on each update, which nothing else shows.
//
// A Tester's host holds it, or a window's inspector, and the engine reaches
// it only where inspectorBuilt (remakeLog): builds without the inspector
// (mygo_noinspector) link none of it, its types included.

// inspRemakes returns the remakeLog of a window's inspector (inspector.go).
var inspRemakes func(e *engine) *remakeLog

// remakeLog returns what counts the remakes of the window: a Tester's, or
// its inspector's, if it has one.
func (e *engine) remakeLog() *remakeLog {
	if h, ok := e.host.(*testHost); ok {
		return h.remakes
	}
	if inspRemakes != nil {
		return inspRemakes(e)
	}
	return nil
}

// RemakeCause is why a Dynamic or DynamicOn made its elements.
type RemakeCause uint8

const (
	// RemakeMount is its first run: it showed nothing before.
	RemakeMount RemakeCause = iota
	// RemakeRead is a Dynamic made anew as a signal its function read
	// changed.
	RemakeRead
	// RemakeKey is a DynamicOn made anew as its key changed.
	RemakeKey
	// RemakeSameKey is a DynamicOn made anew as its key changed, though
	// it prints the same as the one before: equal by identity alone, as a
	// new pointer to the same contents. A pointer key is its pointee's
	// identity, which a key may follow on purpose (the node a header is
	// made for): one is reported only as the copy a memo makes, a pointer
	// new to the boundary printing as the one before, three times in a
	// row. It
	// is a hint, checked on some of the runs of each place only.
	RemakeSameKey
)

func (c RemakeCause) String() string {
	switch c {
	case RemakeMount:
		return "mount"
	case RemakeRead:
		return "read"
	case RemakeKey:
		return "key"
	case RemakeSameKey:
		return "same key"
	}
	return fmt.Sprintf("RemakeCause(%d)", uint8(c))
}

// A Remake is what a Dynamic or DynamicOn made in a frame: its runs since
// the frame before, and the nodes they made, as the frame laid them out.
type Remake struct {
	// At is where the app called Dynamic or DynamicOn, file:line.
	At string
	// Frame is the frame that laid it out (Stats.Frames).
	Frame int
	// Cause is why the last of its runs made the elements: RemakeMount
	// for a first run, which replaced nothing.
	Cause RemakeCause
	// Runs is how many runs went through since the frame before, which is
	// one but where what it reads changed more than once.
	Runs int
	// Made is how many nodes the runs made, with those the frame mounted
	// in them as it laid them out (a list's rows).
	Made int
	// Retired is how many nodes of what showed went at once, and Exiting
	// how many went playing their Exit, which stay until it ends.
	Retired, Exiting int
	// Inside is where the Dynamic or DynamicOn was called whose run of
	// the same frame made this one's group: its Made counts these nodes
	// too. Empty for one that is in none.
	Inside string
}

// Remade reports whether the runs replaced elements shown.
func (r Remake) Remade() bool { return r.Cause != RemakeMount }

// remakeBudget is how many nodes the replacements of a place may make
// time after time before the inspector lists it: remakeStreak times in a
// row, each at most remakeWindow after the one before, by the frames'
// clock. Frames are drawn as something changes, so the window is a time,
// not a count of frames: a page switched now and then makes a lot, once,
// however few frames went between.
const (
	remakeBudget = 100
	remakeStreak = 3
	remakeWindow = 250 * time.Millisecond
)

// remakeLog is what an engine's Dynamics and DynamicOns did.
type remakeLog struct {
	e *engine
	// record says runs keeps every Remake, as a Tester's does
	// (Tester.Remakes); a window's inspector keeps none, as its Issues
	// need only what the places did.
	record bool
	runs   []Remake
	// sites are the places of the code that made boundaries, in order,
	// and stacks the place of each call stack that made one, by its
	// program counters, so that a place is found once.
	sites  map[string]*remakeSite
	stacks map[string]*remakeSite
	pcs    [32]uintptr
	order  []*remakeSite
	// pending are the boundaries that ran since the last frame, and at
	// those of them still there as it ends, by the node they are in.
	pending []*remakeDyn
	at      map[nodeID]*remakeDyn
	// budget is remakeBudget, but in tests.
	budget int
	// mine tells the nodes that are not the view's, the inspector's.
	mine func(nodeID) bool
	// warn, if set, tells each place once that its key prints the same,
	// or that it went over the budget time after time.
	warn func(s *remakeSite, msg string)
}

// remakeSite is what the boundaries made at a place of the code did.
type remakeSite struct {
	at string
	// mounts and replaced count runs: first ones, and the others.
	mounts, replaced int
	// made, retired and exiting count the nodes of replacements in no
	// other of the same frame.
	made, retired, exiting int
	// checks counts the key changes, sameKey those that printed the
	// same.
	checks, sameKey int
	// overAt is when its replacements last went over the budget, by the
	// frames' clock, streak how many times they did in a row up to it,
	// each within remakeWindow of the one before, longest the most,
	// lastMade what they made then.
	overAt                    time.Time
	streak, longest, lastMade int
	// warned are the warnings it gave: 1 for the key, 2 for the budget.
	warned uint8
}

// remakeDyn is the record of a boundary.
type remakeDyn struct {
	log  *remakeLog
	site *remakeSite
	d    *dynamic
	// cause is why its next run is, as keyed tells.
	cause RemakeCause
	// leaves are the children of what showed leaving, as its run ends.
	leaves []remakeLeave
	// mark is how many boundaries were pending as its run started: those
	// after are what the run made.
	mark int
	// For a pointer key (keyedPointer): changes counts its changes,
	// sameAt is the last that went to a new pointer printing as the one
	// before (0 for none), sameRun how many did in a row up to it, and
	// keys are the last pointers it had.
	changes, sameAt, sameRun int
	keys                     [8]uintptr
	nextKey                  int
	// What it did since the last frame: pend says it is pending.
	pend    bool
	runs    int
	last    RemakeCause
	made    int
	retired int
	exiting int
}

type remakeLeave struct {
	id nodeID
	n  int
}

func newRemakeLog(e *engine) *remakeLog {
	return &remakeLog{e: e, sites: map[string]*remakeSite{}, stacks: map[string]*remakeSite{}, at: map[nodeID]*remakeDyn{}, budget: remakeBudget}
}

// track returns the record of d, made where the app called Dynamic or
// DynamicOn.
func (l *remakeLog) track(d *dynamic) *remakeDyn {
	// The place is found by the program counters of the calls that made
	// it, the few nearest first, as unwinding a deep stack costs: the
	// rows of a list, made by the same calls, find it allocating nothing.
	// A stack whose nearest calls are all package ui's (nil) is unwound
	// whole.
	n := runtime.Callers(2, l.pcs[:remakeNear])
	s, ok := l.stacks[string(pcKey(l.pcs[:n]))]
	if !ok {
		var at string
		if at, ok = dynamicSite(l.pcs[:n]); ok {
			s = l.site(at)
		}
		l.stacks[string(pcKey(l.pcs[:n]))] = s
	}
	if s == nil {
		n = runtime.Callers(2, l.pcs[:])
		at, _ := dynamicSite(l.pcs[:n])
		s = l.site(at)
	}
	return &remakeDyn{log: l, site: s, d: d}
}

// remakeNear is how many calls up a place is looked for first: past
// newDynamic, dynamicOn, dynamicOnKey and DynamicOn, the app's call.
const remakeNear = 5

// pcKey returns the bytes of pcs, a key of a map that indexing with
// string(pcKey(pcs)) copies nothing of.
func pcKey(pcs []uintptr) []byte {
	if len(pcs) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&pcs[0])), len(pcs)*int(unsafe.Sizeof(pcs[0])))
}

// site returns the record of the place at.
func (l *remakeLog) site(at string) *remakeSite {
	s := l.sites[at]
	if s == nil {
		s = &remakeSite{at: at}
		l.sites[at] = s
		l.order = append(l.order, s)
	}
	return s
}

// dynamicSite returns where the app called Dynamic or DynamicOn, of the
// stack of pcs: the first call out of package ui (but its tests) and the
// graph, or, for one package ui makes deep in its own calls, where it
// called it; found reports whether a call out of package ui was there.
func dynamicSite(pcs []uintptr) (at string, found bool) {
	frames := runtime.CallersFrames(pcs)
	first := ""
	for {
		f, more := frames.Next()
		if f.PC != 0 && !strings.Contains(f.Function, "internal/reactive.") && (!strings.Contains(f.Function, "mygo/ui.") || strings.HasSuffix(f.File, "_test.go")) {
			return fmt.Sprintf("%s:%d", f.File, f.Line), true
		}
		if first == "" && f.PC != 0 && !strings.Contains(f.Function, "mygo/ui.Dynamic") && !strings.Contains(f.Function, "mygo/ui.dynamicOn") && !strings.Contains(f.Function, "mygo/ui.newDynamic") {
			first = fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		if !more {
			if first == "" {
				return "an unknown place", false
			}
			return first, false
		}
	}
}

// keyed tells that DynamicOn d's key changed from prev to k while it
// showed what prev made.
func (l *remakeLog) keyed(d *dynamic, prev, k any) {
	r := d.rk
	r.cause = RemakeKey
	s := r.site
	s.checks++
	if !printable(k) {
		return
	}
	if reflect.TypeOf(k).Kind() == reflect.Pointer {
		l.keyedPointer(r, prev, k)
		return
	}
	// Printed only on the first change of each place, then the 2nd, 4th,
	// 8th: a key with a lot in it is printed a few times only.
	if s.checks&(s.checks-1) != 0 || !printsSame(prev, k) {
		return
	}
	l.sameKey(r)
}

// keyedPointer tells that the pointer key of r changed from prev to k.
// Two pointers printing the same are two things that look alike, which
// a key may tell apart on purpose (a pane's node, beside another that
// looks the same), or a copy of the same thing (a memo returning a new
// pointer to the same contents), which makes all anew on each update.
// The copy is new each time and comes on every change: it is told by a
// pointer the boundary never had, printing as the one before, on
// sameKeyRun changes in a row. Going back and forth among things that
// look alike, or once to one, is no copy. Printed on the 1st, 2nd, 4th
// and 8th change and so on, and on the two after each.
func (l *remakeLog) keyedPointer(r *remakeDyn, prev, k any) {
	r.changes++
	n := r.changes
	from, to := keyPointer(prev), keyPointer(k)
	fresh := to != 0 && from != 0 && !slices.Contains(r.keys[:], to)
	r.remember(from)
	r.remember(to)
	pow2 := func(i int) bool { return i > 0 && i&(i-1) == 0 }
	if !fresh || !pow2(n) && !pow2(n-1) && !pow2(n-2) || !printsSame(prev, k) {
		return
	}
	if r.sameAt != 0 && r.sameAt == n-1 {
		r.sameRun++
	} else {
		r.sameRun = 1
	}
	r.sameAt = n
	if r.sameRun >= sameKeyRun {
		l.sameKey(r)
	}
}

// keyPointer returns the pointer key k is, or 0 for a key of another
// kind: a key of an interface type may be nil, or a value, before or
// after it is a pointer.
func keyPointer(k any) uintptr {
	if v := reflect.ValueOf(k); v.Kind() == reflect.Pointer {
		return v.Pointer()
	}
	return 0
}

// sameKeyRun is how many changes in a row a pointer key goes to a new
// pointer printing as the one before, before it is told as a copy.
const sameKeyRun = 3

// remember notes p as a key r had, of the last few.
func (r *remakeDyn) remember(p uintptr) {
	if p == 0 || slices.Contains(r.keys[:], p) {
		return
	}
	r.keys[r.nextKey] = p
	r.nextKey = (r.nextKey + 1) % len(r.keys)
}

// printsSame reports whether a and b, keys, print the same (%#v).
func printsSame(a, b any) (same bool) {
	untracked(func() { same = fmt.Sprintf("%#v", a) == fmt.Sprintf("%#v", b) })
	return same
}

// sameKey tells that r's key changed to one that prints the same.
func (l *remakeLog) sameKey(r *remakeDyn) {
	s := r.site
	r.cause = RemakeSameKey
	s.sameKey++
	if l.warn != nil && s.warned&1 == 0 {
		s.warned |= 1
		l.warn(s, sameKeyText(s))
	}
}

// printable reports whether k may print the same as a key == tells from
// it: a pointer, or a value holding one, as a struct or an array. Keys of
// other kinds print alike only when equal.
func printable(k any) bool {
	t := reflect.TypeOf(k)
	if t == nil {
		return false
	}
	switch t.Kind() {
	case reflect.Pointer, reflect.Struct, reflect.Array:
		return true
	}
	return false
}

// starting tells that a run of d starts: the boundaries pending from now
// on until it ends are what it made.
func (l *remakeLog) starting(d *dynamic) {
	d.rk.mark = len(l.pending)
}

// leaving tells that k, a child of what d showed, leaves as d made its
// elements anew: at once, or playing its Exit.
func (l *remakeLog) leaving(d *dynamic, k nodeID) {
	r := d.rk
	r.leaves = append(r.leaves, remakeLeave{k, l.e.subtreeSize(k)})
}

// ran tells that a run of d went through: its first (mount), or one in
// place of what showed.
func (l *remakeLog) ran(d *dynamic, mount bool) {
	r, e := d.rk, l.e
	if !r.pend {
		r.pend = true
		r.runs, r.made, r.retired, r.exiting = 0, 0, 0, 0
		// Before those its run made, which ran first: in the order of
		// the tree, outermost first.
		l.pending = slices.Insert(l.pending, min(r.mark, len(l.pending)), r)
	}
	again := r.runs > 0
	r.runs++
	cause := RemakeMount
	if !mount {
		cause = r.cause
		if cause == RemakeMount {
			cause = RemakeRead
			if !d.tracked {
				// Run again with the same key, as an Errored resets it.
				cause = RemakeKey
			}
		}
	}
	r.cause, r.last = RemakeMount, cause
	for _, lv := range r.leaves {
		if e.n(lv.id).flags&flagExiting != 0 {
			r.exiting += lv.n
		} else {
			r.retired += lv.n
		}
		if again {
			// Made by a run since the last frame, which counts it as made
			// though no frame laid it out.
			r.made += lv.n
		}
	}
	r.leaves = r.leaves[:0]
}

// subtreeSize returns how many nodes id's subtree has.
func (e *engine) subtreeSize(id nodeID) int {
	n := 1
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		n += e.subtreeSize(c)
	}
	return n
}

// countMade returns how many nodes the group id holds but those leaving.
func (e *engine) countMade(id nodeID) int {
	n := 0
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.n(c).flags&flagExiting == 0 {
			n += e.subtreeSize(c)
		}
	}
	return n
}

// staying reports whether id is in the tree, not leaving.
func (e *engine) staying(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&(flagExiting|flagRemoved) != 0 {
			return false
		}
	}
	return true
}

// frameEnd counts what the frame laid out of what the runs made, as a
// list's rows, which it mounts as it lays out.
func (l *remakeLog) frameEnd() {
	if len(l.pending) == 0 {
		return
	}
	e := l.e
	frame := e.stats.Frames
	// What went since with what held it, and the inspector's own, are
	// left out: a run of the boundary around counts what went.
	live := l.pending[:0]
	for _, r := range l.pending {
		r.pend = false
		if id := r.d.group.node(); id != 0 && e.staying(id) && (l.mine == nil || !l.mine(id)) {
			live = append(live, r)
		}
	}
	for _, r := range live {
		l.at[r.d.id] = r
	}
	for _, r := range live {
		id := r.d.id
		inside := ""
		// The nearest run around it, whose Made counts its nodes.
		for a := e.n(id).parent; a != 0; a = e.n(a).parent {
			if o := l.at[a]; o != nil {
				inside = o.site.at
				break
			}
		}
		made := r.made + e.countMade(id)
		l.add(Remake{At: r.site.at, Frame: frame, Cause: r.last, Runs: r.runs, Made: made, Retired: r.retired, Exiting: r.exiting, Inside: inside}, r.site, e.now)
	}
	clear(l.at)
	clear(l.pending)
	l.pending = l.pending[:0]
}

// add records rm, laid out by the frame of now, and what s, its place,
// did.
func (l *remakeLog) add(rm Remake, s *remakeSite, now time.Time) {
	if l.record {
		l.runs = append(l.runs, rm)
	}
	if !rm.Remade() {
		s.mounts += rm.Runs
		return
	}
	s.replaced += rm.Runs
	if rm.Inside != "" {
		return
	}
	s.made += rm.Made
	s.retired += rm.Retired
	s.exiting += rm.Exiting
	if rm.Made <= l.budget {
		return
	}
	if !s.overAt.IsZero() && now.Sub(s.overAt) <= remakeWindow {
		s.streak++
	} else {
		s.streak = 1
	}
	s.overAt, s.lastMade = now, rm.Made
	s.longest = max(s.longest, s.streak)
	if s.streak >= remakeStreak && l.warn != nil && s.warned&2 == 0 {
		s.warned |= 2
		l.warn(s, overBudgetText(s, l.budget))
	}
}

// issues returns what the inspector's Issues list of the places: those
// whose key printed the same, and those over the budget time after time.
func (l *remakeLog) issues() []string {
	var out []string
	for _, s := range l.order {
		if s.sameKey > 0 {
			out = append(out, sameKeyText(s))
		}
		if s.longest >= remakeStreak {
			out = append(out, overBudgetText(s, l.budget))
		}
	}
	return out
}

func sameKeyText(s *remakeSite) string {
	return fmt.Sprintf("A DynamicOn at %s made its elements anew as its key changed, though the new key prints the same as the old: "+
		"they are equal by identity alone, as a new pointer to the same contents (a memo returning a copy), new on each change. "+
		"Key it by a value, or keep the same pointer while nothing changed; if it follows identity on purpose, ignore this.", s.at)
}

func overBudgetText(s *remakeSite, budget int) string {
	return fmt.Sprintf("A Dynamic or DynamicOn at %s made its elements anew %d times in a row, each within %v of the one before, more than %d nodes each time (%d the last time, %d replacements in all): "+
		"what decides what it shows changes on each update. Key it on that alone (DynamicOn), and bind the rest.",
		s.at, s.longest, remakeWindow, budget, s.lastMade, s.replaced)
}
