package reactive

import (
	"slices"
	"sync/atomic"
	"weak"
)

// outside is a value kept outside the graph and read from any goroutine,
// as the language a catalog's messages are said in (i18n.Locale), which
// the graph follows by counting its reads (Outside): runtime.outReads
// counts them, and runtime.outTaken counts the reads the runs that ended
// took as theirs, a run owning the reads made while it ran but for those
// of the runs and bodies inside it.
type outside struct {
	// global is the source for unowned memos and effects that read the
	// value; roots holds per-root-Owner signals weakly so an unclosed
	// root (as a Tester's) is not kept alive by its outside reads.
	global *Signal[int]
	roots  []weak.Pointer[Signal[int]]
	// body hears of a component's body that read the value, which a
	// change will not make again (Outside).
	body func(o *Owner)
}

// noReads stands for the reads of an outside value while the graph
// follows none: nothing adds to it.
var noReads atomic.Uint64

// outsideMark is where a run or a body began, of the reads of the
// outside value: the reads not taken then. The reads the run makes, but
// for those of the runs inside it, are those not taken as it ends less
// its mark; taking them all leaves as many not taken as it began with.
type outsideMark uint64

func markOutside() outsideMark { return outsideMark(rt.outReads.Load() - rt.outTaken) }

// ownOutside returns how many of the reads made since m are the run's
// own, not of the runs and bodies inside it, and takes them all as the
// run's.
func ownOutside(m outsideMark) uint64 {
	r := rt.outReads.Load()
	own := r - rt.outTaken - uint64(m)
	rt.outTaken = r - uint64(m)
	return own
}

// Outside has the graph follow a value kept outside it and read from any
// goroutine, as the language catalogs say their messages in: whatever
// reads the value adds to reads, which is safe from any goroutine as a
// signal is not. A memo or effect whose run saw reads grow, but for the
// growth of the runs inside it, depends on the value: the function
// Outside returns, called on the graph's goroutine as the value
// changes, runs it again. A read on another goroutine as the run went
// makes it depend on the value too, which costs it a run when the value
// changes and nothing else. A component's body that read the value runs
// once and is not run again: body hears of it, with the owner it ran
// in, so that what made it can make it anew. Untrack's reads count for
// nothing. It is set once, before the graph is used; nil reads follows
// none again, for tests.
func Outside(reads *atomic.Uint64, body func(o *Owner)) (changed func()) {
	if reads == nil {
		rt.out, rt.outReads = nil, &noReads
		return nil
	}
	x := &outside{global: NewSignal(0), body: body}
	rt.out, rt.outReads = x, reads
	return func() {
		Batch(func() {
			x.global.Set(x.global.Peek() + 1)
			n := 0
			for _, w := range x.roots {
				if s := w.Value(); s != nil {
					s.Set(s.Peek() + 1)
					x.roots[n] = w
					n++
				}
			}
			clear(x.roots[n:])
			x.roots = x.roots[:n]
		})
	}
}

// BindOutside tells that the component's body running bound what it
// made of a read of the outside value, the read that made reads at least
// at: what it made follows the value in a binding of its own, as a
// message said once and shown as it was said is said again (ui), so the
// read is no reason to make the body anew. It reports whether the read
// counts as one of the body's own: made as it ran, and while it has more
// of its own reads than it bound. Called again for a read it bound, it
// binds that read twice: call it once per read.
func BindOutside(at uint64) bool {
	b := &outBody
	if rt.out == nil || !b.on || !InBody() || at <= b.start {
		return false
	}
	if own := rt.outReads.Load() - rt.outTaken - uint64(b.mark); own <= b.bound {
		return false
	}
	b.bound++
	return true
}

// signalFor returns the outside-value signal for obs: its root owner's
// own signal when owned (held weakly by x), or global when unowned.
func (x *outside) signalFor(obs *node) *Signal[int] {
	if obs.owner == nil {
		return x.global
	}
	root := obs.owner.Root()
	ex := root.getExtra()
	if ex.out != x || ex.outSig == nil {
		ex.out = x
		ex.outSig = NewSignal(0)
		x.roots = append(slices.DeleteFunc(x.roots, func(w weak.Pointer[Signal[int]]) bool {
			return w.Value() == nil
		}), weak.Make(ex.outSig))
	}
	return ex.outSig
}

// endOutside makes obs, whose run began at m and ends, depend on the
// outside value where it read it.
func (x *outside) end(obs *node, m outsideMark) {
	if ownOutside(m) > 0 && obs.flags&disposed == 0 {
		x.signalFor(obs).Get()
	}
}

// Root returns the owner o was made under, and that one's, up to the
// first, which was made under none: a window's, for what its view made.
func (o *Owner) Root() *Owner {
	for o.up != nil {
		o = o.up
	}
	return o
}

// InBody reports whether a component's body runs, which makes elements
// once, outside any memo or effect and not in Untrack: what it reads it
// reads once.
func InBody() bool { return rt.observer == nil && rt.owned && !rt.untracked }
