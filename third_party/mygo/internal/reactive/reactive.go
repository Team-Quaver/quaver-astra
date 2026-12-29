// Package reactive is the signal graph under package ui: signals hold
// state, memos derive values from them, and effects run when what they
// read changes. It is fine-grained, as Solid and Leptos are: a write runs
// exactly the effects that read what changed, after the memos between them
// have been brought up to date, and each at most once per flush.
//
// A write marks the direct readers of a signal dirty and queues them. The
// flush takes the queue in order of depth in the tree of owners, an
// owner's effects before what they own, which they may dispose of. A memo
// read by others is queued too: when its turn comes it computes, and only
// if its value changed are its readers marked, so that a memo whose value
// did not change stops the change there, however many read it. A memo
// that nothing reads is lazy: it computes when read. Each link from a
// reader to a source records the version of the source it saw, and a
// counter of writes (epoch) tells a memo read again whether anything
// could have changed since it last made sure. Links are reused in order
// when a reader runs again and reads the same sources, so a steady graph
// allocates nothing.
//
// A value can also be not ready, or failed: an Async before its first
// value lands, or after its source failed. Reading it in a memo or effect
// panics with that status, which the graph recovers: a memo that read it
// takes its status, which its readers read in turn, and an effect, a
// binding or a watch holds, applying nothing, until what it read lands,
// telling the boundary above it (Owner.SetBoundary) that it waits or
// failed, and again once it ran through. Only reads in a computation see
// a status; elsewhere a read gives the value as it stands.
//
// Everything runs on one goroutine, the UI's: the graph is not safe for
// concurrent use. ui posts writes from other goroutines to it.
package reactive

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

type flags uint8

const (
	// dirty says a source the node read has changed, or that a memo has
	// not computed since its computation stopped short.
	dirty flags = 1 << iota
	// queued says the node waits in the flush's queue.
	queued
	// running says the node is computing, to catch cycles.
	running
	// disposed says the node is gone: nothing marks, runs or links it.
	disposed
	// hasUnwatched says the source has a callback in rt.unwatched.
	hasUnwatched
	// cmpEqual says a Signal, Memo or Watch compares values with == without
	// allocating a per-instance equal closure.
	cmpEqual
)

// status is the state of a node's value, and of its runs, that reads
// and boundaries see.
type status uint8

const (
	// notReady says a source or memo has no value yet: an Async before
	// its first lands, or a memo that read one.
	notReady status = 1 << iota
	// errored says a source or memo holds an error (rt.errs) in place of
	// a value: an Async that failed, or a memo that read one.
	errored
	// held says an effect, binding or watch stopped at a read not ready,
	// and waits for it, applying nothing (its Loading knows).
	held
	// failed says a computation's last run panicked into an error
	// boundary, which waits for it to run through.
	failed
	// writable says a signal may be written in an owned scope
	// (Signal.OwnedWrite).
	writable
	// blocking says a computation's loading boundary was told it waits
	// for it (see hold).
	blocking
	// threw says a memo's last computation panicked, or that of a memo it
	// read did as it was made sure up to date: what read it then failed
	// with it, and hears of its next value though it is the one before.
	threw
)

// unsettled are the statuses of a computation that waited or failed,
// which its boundaries are told the end of as it runs through.
const unsettled = held | failed | blocking

// kind tells what a node is.
type kind uint8

const (
	kindSignal kind = iota
	kindMemo
	kindEffect
	// kindAsync is an Async's value: a source whose self is an
	// asyncNode.
	kindAsync
)

// sourceNode is the lightweight reactive source embedded by Signal, Store,
// Async's auxiliary signals, and at offset 0 of node (Memo/Async). Pointer
// fields sit first so GC stops scanning after ptrdata (16 bytes of 32).
type sourceNode struct {
	// subs and subsTail list the links of readers of the source.
	subs, subsTail *link
	// version changes whenever the value a source gives changes.
	version uint64
	kind    kind
	flags   flags
	status  status
}

// asNode converts a kindMemo or kindAsync sourceNode embedded at offset 0
// of a node back to its enclosing *node.
func (s *sourceNode) asNode() *node { return (*node)(unsafe.Pointer(s)) }

// setUnwatched registers fn to run when the last subscriber stops reading s.
func (s *sourceNode) setUnwatched(fn func()) {
	if rt.unwatched == nil {
		rt.unwatched = map[*sourceNode]func(){}
	}
	rt.unwatched[s] = fn
	s.flags |= hasUnwatched
}

// node is what every memo, effect and Async's main source has: a sourceNode
// at offset 0 followed by observer fields. Fits in 128 bytes.
type node struct {
	sourceNode
	// deps lists the links to the sources the node read in its last run,
	// in the order it read them; depsTail is the last one it has read so
	// far in this run, while it runs.
	deps, depsTail *link

	// self computes a memo, reporting whether its value changed, or runs
	// an effect. Nil for signals. An interface rather than a method
	// value, which would allocate.
	self computer
	// owner is what a memo or effect belongs to.
	owner *Owner
	// inner owns what a memo or effect makes while it runs, made as it
	// first makes something: most never do.
	inner *Owner
	// nextQ links the queue the node waits in.
	nextQ *node

	// run identifies the node's current or last run, which the links it
	// read through record.
	run uint64
	// queuedVersion is the version a memo had as it was queued: its
	// readers are told if it differs when its turn comes.
	queuedVersion uint64
	// checked is the epoch a memo last made sure it was up to date at.
	checked uint64
	// depth is its depth in the tree of owners, which orders a flush
	// (-1 runs before all).
	depth int32
	// flushID and reruns count the runs of an effect in one flush, to
	// stop effects that keep waking each other.
	flushID uint32
	reruns  uint32
}

// Ensure sourceNode sits at offset 0 of node so asNode() is valid.
const _ = -int(unsafe.Offsetof(node{}.sourceNode))

// computer is a memo or an effect.
type computer interface{ compute() bool }

// link is one edge from a reader to a source it read. Pointer fields are
// grouped first so GC stops scanning after the pointers.
type link struct {
	src              *sourceNode
	obs              *node
	prevSub, nextSub *link // in src.subs
	nextDep          *link // in obs.deps
	// version is the version of src that obs last saw.
	version uint64
	// run is the run of obs that last read src through this link.
	run uint64
}

// runtime is the graph's state. There is one, used from the UI's
// goroutine.
type runtime struct {
	observer *node // the memo or effect running, which reads subscribe
	// owner is what new memos, effects and owners belong to; ownerNode,
	// when owner is nil, is the memo or effect running, whose own owner
	// is made as something belongs to it (currentOwner).
	owner     *Owner
	ownerNode *node
	// untracked is set by Untrack: reads there are meant to be untracked.
	untracked bool
	// owned is set while a component's body runs, and in Untrack inside
	// one or inside a computation: a write there is reported
	// (WriteInOwnedScope), as one is while a memo or the tracked half of
	// an effect runs (observer set; see inOwned). A watch's apply, a
	// binding's write, a handler and a cleanup clear it.
	owned bool

	batch int // depth of Batch calls
	// computing counts the memos and effects running, which writes do
	// not flush in the middle of: the last to end does.
	computing int
	flushing  bool
	// after are what runs once the queue empties in the flush running
	// (AfterFlush).
	after []func()
	runs  uint64 // a counter for link.run
	// epoch counts writes, which memos read again check against.
	epoch   uint64
	flushes uint32

	// The queue: a list of nodes for each depth+1, low the lowest that
	// may hold one, count how many wait.
	heads, tails []*node
	low, count   int

	freeLinks  *link
	freeLinksN int
	freeSlabs  [][]link
	stats      Stats
	// errs are the errors of the nodes that hold one (errored); caught
	// is the one a memo's run stopped at last.
	errs      map[*node]*AsyncError
	unwatched map[*sourceNode]func()
	caught    *AsyncError
	// out is the value outside the graph it follows, if any (Outside),
	// outReads the count of its reads, and outTaken the reads runs took.
	out      *outside
	outReads *atomic.Uint64
	outTaken uint64
}

var rt = runtime{outReads: &noReads}

// outBody is what the component's body running read of the outside
// value, while the graph follows one (Outside): kept apart from rt, whose
// hot fields it would move nothing of, but would grow.
var outBody bodyReads

// bodyReads is what a component's body read of the outside value: where
// it began, of the reads (outReads then, and its mark), and how many of
// its own reads it bound (BindOutside). on says a body counts its reads.
type bodyReads struct {
	on    bool
	start uint64
	mark  outsideMark
	bound uint64
}

// Stats counts the graph's work, for tests and budgets that count work
// instead of timing it.
type Stats struct {
	// Effects is how many times effects ran, and Memos how many times
	// memos computed.
	Effects, Memos int
	// Links is how many links were made (reused ones are not counted).
	Links int
}

// ReadStats returns the counts so far.
func ReadStats() Stats { return rt.stats }

// UntrackedRead, when set, is called when a signal or memo is read with an
// owner but outside any memo or effect: in a component's body, which runs
// once, so the read will never update. Peek and Untrack read without
// calling it. ui sets it in development builds and Tester.
var UntrackedRead func()

// WriteInOwnedScope, when set, is called when a signal is written while a
// component's body, a memo, an effect or the compute half of a watch or
// binding runs: an owned scope, which should only read. Writes belong in
// event handlers and in a watch's apply; Untrack does not make a write
// there any less owned, as it changes what is tracked, not who runs. A
// signal made for writes in such scopes says so (Signal.OwnedWrite). ui
// sets it in development builds and Tester.
var WriteInOwnedScope func()

// inOwned reports whether what runs is an owned scope, where writes are
// reported: a component's body, a memo or an effect's tracked half, and
// Untrack inside them.
func inOwned() bool { return rt.owned || rt.observer != nil }

// checkWrite reports a write of n in an owned scope, unless n allows it.
func checkWrite(n *sourceNode) {
	if n.status&writable == 0 && WriteInOwnedScope != nil {
		WriteInOwnedScope()
	}
}

// CheckWrite reports a write in an owned scope, as of a signal: for what
// writes outside the graph's types, as ui.Refresh.
func CheckWrite() {
	if inOwned() && WriteInOwnedScope != nil {
		WriteInOwnedScope()
	}
}

// UsedOffMain, when set, is called as a signal, memo, async, set or store
// is written, or read with Get outside any memo or effect, or a memo read
// with Peek, which may compute it. It reports whether that is on another
// goroutine than the main one, and tells of it then: the graph is the main
// one's, unguarded, and what another does to it breaks it, to panic later
// in a use that did nothing wrong. A read while a memo or effect runs, the
// hot path, is not asked about: a goroutine that keeps reading meets the
// other sooner or later. ui sets it in development builds.
var UsedOffMain func(write bool) bool

// offMain asks UsedOffMain about a use of the graph.
func offMain(write bool) bool {
	return DisposedMemoDiagnostics && UsedOffMain != nil && UsedOffMain(write)
}

// Tracking reports whether a memo or effect is running whose reads it
// follows: a getter that reads a signal for them alone, and is read as a
// snapshot elsewhere, reads it only then, which reports no untracked read.
func Tracking() bool { return rt.observer != nil }

// track subscribes the running reader to src.
func track(src *sourceNode) {
	obs := rt.observer
	if obs == nil {
		if offMain(false) {
			return
		}
		if (rt.owner != nil || rt.ownerNode != nil) && !rt.untracked && UntrackedRead != nil {
			UntrackedRead()
		}
		return
	}
	if obs.flags&disposed != 0 {
		// Gone while it ran: what it reads after holds nothing.
		return
	}
	// Read again in this run, right after: nothing to do.
	if t := obs.depsTail; t != nil && t.src == src {
		return
	}
	// The link the last run made next is reused when it is to the same
	// source, which is the steady case.
	var next *link
	if obs.depsTail == nil {
		next = obs.deps
	} else {
		next = obs.depsTail.nextDep
	}
	if next != nil && next.src == src {
		next.version = src.version
		next.run = obs.run
		obs.depsTail = next
		return
	}
	// Read already in this run, but not right before.
	if t := src.subsTail; t != nil && t.obs == obs && t.run == obs.run {
		return
	}
	l := rt.newLink(obs)
	l.src, l.obs, l.version, l.run = src, obs, src.version, obs.run
	l.nextDep = next
	if obs.depsTail == nil {
		obs.deps = l
	} else {
		obs.depsTail.nextDep = l
	}
	obs.depsTail = l
	l.prevSub = src.subsTail
	if src.subsTail == nil {
		src.subs = l
	} else {
		src.subsTail.nextSub = l
	}
	src.subsTail = l
}

// linkPool grows slabs adaptively (16 -> 64 -> 256 links) so small roots
// (such as Counter or dialogs) allocate under 1 KB while large mounts still
// amortize in 256-link slabs. maxFreeSlabs and maxFreeLinks tightly cap idle
// retention; Trim releases both completely when windows idle or close.
const (
	linkSlabFirst  = 16
	linkSlabSecond = 64
	linkSlabSize   = 256
	maxFreeSlabs   = 16
	maxFreeLinks   = 64
)

// Trim releases cached empty link slabs and unowned links back to the Go
// runtime when windows settle idle or close. Active roots keep their own
// linkPool intact.
func Trim() {
	clear(rt.freeSlabs)
	rt.freeSlabs = nil
	rt.freeLinks = nil
	rt.freeLinksN = 0
}

// linkPool holds contiguous link slabs owned by one top-level root Owner.
// Links created for observers under that root return to its pool on
// unsubscribe, so an unclosed root (such as a Tester) is never kept alive
// by a global freelist. Once the root is disposed and live reaches zero,
// full-sized slabs are cleared and donated to rt.freeSlabs for future roots.
type linkPool struct {
	free     *link
	slabs    [][]link
	cur      []link
	live     int
	disposed bool
}

func (r *runtime) newLink(obs *node) *link {
	r.stats.Links++
	if obs.owner != nil {
		root := obs.owner.Root()
		p := root.linkPool()
		if p == nil {
			p = &linkPool{disposed: root.isDisposed()}
			root.getExtra().links = p
		}
		p.live++
		if l := p.free; l != nil {
			p.free = l.nextDep
			l.nextDep = nil
			return l
		}
		if len(p.cur) > 0 {
			l := &p.cur[0]
			p.cur = p.cur[1:]
			return l
		}
		var slab []link
		if len(p.slabs) >= 2 && len(r.freeSlabs) > 0 {
			n := len(r.freeSlabs) - 1
			slab = r.freeSlabs[n]
			r.freeSlabs[n] = nil
			r.freeSlabs = r.freeSlabs[:n]
		} else {
			sz := linkSlabSize
			if len(p.slabs) == 0 {
				sz = linkSlabFirst
			} else if len(p.slabs) == 1 {
				sz = linkSlabSecond
			}
			slab = make([]link, sz)
		}
		p.slabs = append(p.slabs, slab)
		p.cur = slab[1:]
		return &slab[0]
	}
	if l := r.freeLinks; l != nil {
		r.freeLinks = l.nextDep
		r.freeLinksN--
		l.nextDep = nil
		return l
	}
	return &link{}
}

// releaseLinkPool marks o's linkPool as disposed and, once every link
// allocated from it has been unsubscribed, clears its full-sized slabs and
// returns them to r.freeSlabs.
func (r *runtime) releaseLinkPool(o *Owner) {
	p := o.linkPool()
	if p == nil {
		return
	}
	p.disposed = true
	if p.live != 0 {
		return
	}
	o.extra.links = nil
	for _, slab := range p.slabs {
		if len(slab) == linkSlabSize && len(r.freeSlabs) < maxFreeSlabs {
			clear(slab)
			r.freeSlabs = append(r.freeSlabs, slab)
		}
	}
	p.free = nil
	p.cur = nil
	p.slabs = nil
	if o.isDisposed() {
		o.trimExtra()
	}
}

// unsubscribe takes l out of its source's subscribers and frees it.
func (r *runtime) unsubscribe(l *link) {
	src, obs := l.src, l.obs
	if l.prevSub == nil {
		src.subs = l.nextSub
	} else {
		l.prevSub.nextSub = l.nextSub
	}
	if l.nextSub == nil {
		src.subsTail = l.prevSub
	} else {
		l.nextSub.prevSub = l.prevSub
	}
	if obs.owner != nil {
		root := obs.owner.Root()
		if p := root.linkPool(); p != nil {
			*l = link{nextDep: p.free}
			p.free = l
			p.live--
			if p.live == 0 && p.disposed {
				r.releaseLinkPool(root)
			}
		} else {
			*l = link{}
		}
	} else if r.freeLinksN < maxFreeLinks {
		*l = link{nextDep: r.freeLinks}
		r.freeLinks = l
		r.freeLinksN++
	} else {
		*l = link{}
	}
	if src.subs == nil && src.flags&hasUnwatched != 0 {
		if fn := r.unwatched[src]; fn != nil {
			delete(r.unwatched, src)
			src.flags &^= hasUnwatched
			fn()
		}
	}
	if len(failedMemos) > 0 && src.kind == kindMemo {
		settleUnread()
	}
}

// saved is what a run of a node puts back as it ends.
type saved struct {
	observer  *node
	owner     *Owner
	ownerNode *node
	out       outsideMark
	scope     int
}

// begin starts a run of obs: the reads that follow are tracked to it, and
// what it makes belongs to it.
func begin(obs *node) saved {
	s := saved{observer: rt.observer, owner: rt.owner, ownerNode: rt.ownerNode, scope: -1}
	if EnterScope != nil && obs.owner != nil && obs.owner.scope != nil {
		s.scope = EnterScope(obs.owner.scope.v)
	}
	if rt.out != nil {
		s.out = markOutside()
	}
	rt.observer, rt.owner, rt.ownerNode = obs, obs.inner, obs
	rt.runs++
	obs.run = rt.runs
	obs.depsTail = nil
	obs.flags |= running
	obs.flags &^= dirty
	rt.computing++
	return s
}

// end finishes a run of obs: the dependencies it did not read again go,
// whether it ran through or stopped short (ok false), as Solid's do: a run
// that stopped at a read, not ready, failed or panicking, depends on what
// it read up to there, and on nothing it did not reach. One that stopped
// short stays dirty, to run again.
func end(obs *node, s saved, ok bool) {
	if x := rt.out; x != nil {
		x.end(obs, s.out)
	}
	var stale *link
	if obs.depsTail == nil {
		stale, obs.deps = obs.deps, nil
	} else {
		stale, obs.depsTail.nextDep = obs.depsTail.nextDep, nil
	}
	for stale != nil {
		next := stale.nextDep
		rt.unsubscribe(stale)
		stale = next
	}
	if !ok && obs.flags&disposed == 0 {
		obs.flags |= dirty
	}
	obs.depsTail = nil
	obs.flags &^= running
	rt.computing--
	rt.observer, rt.owner, rt.ownerNode = s.observer, s.owner, s.ownerNode
	if s.scope >= 0 {
		ExitScope(s.scope)
	}
	if obs.flags&disposed != 0 {
		// Disposed as it ran: what it read since holds it no longer.
		unlinkDeps(obs)
	}
	if rt.computing == 0 && rt.batch == 0 && !rt.flushing && rt.count > 0 {
		// Writes made while it ran, as an effect made at mount writes.
		flush()
	}
	if DisposedMemoDiagnostics && (gone.memos != nil || gone.revived != nil) {
		settleGone()
	}
}

// enqueue puts n in the queue at its depth.
func enqueue(n *node) {
	if n.flags&queued != 0 {
		return
	}
	n.flags |= queued
	i := max(int(n.depth)+1, 0)
	for len(rt.heads) <= i {
		rt.heads = append(rt.heads, nil)
		rt.tails = append(rt.tails, nil)
	}
	n.nextQ = nil
	if rt.tails[i] == nil {
		rt.heads[i] = n
	} else {
		rt.tails[i].nextQ = n
	}
	rt.tails[i] = n
	if i < rt.low || rt.count == 0 {
		rt.low = i
	}
	rt.count++
}

// dequeue takes the first node of the lowest depth waiting.
func dequeue() *node {
	for rt.heads[rt.low] == nil {
		rt.low++
	}
	n := rt.heads[rt.low]
	rt.heads[rt.low] = n.nextQ
	if n.nextQ == nil {
		rt.tails[rt.low] = nil
	}
	n.nextQ = nil
	n.flags &^= queued
	rt.count--
	return n
}

// mark marks a reader of something that changed.
func mark(obs *node) {
	if obs.flags&disposed != 0 {
		return
	}
	switch obs.kind {
	case kindEffect:
		obs.flags |= dirty
		enqueue(obs)
	case kindMemo:
		// A memo dirty already and not queued is lazy, or one whose
		// computation panicked in its turn (an error boundary took it):
		// with readers, its turn comes again, as an effect's would. A memo
		// that read a value not ready is clean, and computes again only
		// as here.
		obs.flags |= dirty
		if obs.subs != nil && obs.flags&queued == 0 {
			// Its turn computes it, and tells its readers only if its
			// value changed.
			obs.queuedVersion = obs.version
			enqueue(obs)
		}
	}
}

// notify marks the readers of memo m that have not seen its value.
func notify(m *node) {
	for l := m.subs; l != nil; l = l.nextSub {
		if l.version != m.version {
			mark(l.obs)
		}
	}
}

// refresh brings a memo up to date: it computes when a source of it
// changed since it last did, and only then.
func refresh(m *node) {
	if m.flags&disposed != 0 {
		return
	}
	if m.flags&running != 0 {
		panic("reactive: a memo reads itself")
	}
	if m.flags&dirty == 0 {
		if m.checked == rt.epoch {
			return
		}
		changed := false
		for l := m.deps; l != nil; l = l.nextDep {
			if l.src.kind == kindMemo {
				// threw stays if this panics, as m's readers then fail.
				was := m.status & threw
				m.status |= threw
				refresh(l.src.asNode())
				m.status = m.status&^threw | was
			}
			if l.version != l.src.version {
				changed = true
				break
			}
		}
		if !changed {
			m.checked = rt.epoch
			return
		}
	}
	old := m.version
	if DisposedMemoDiagnostics && DisposedDepended != nil {
		defer DeferDisposedReports()()
	}
	if m.self.compute() {
		m.version++
	}
	m.checked = rt.epoch
	if m.version != old && m.subs != nil && m.flags&queued == 0 {
		// Its readers that have not read it since learn of it in its
		// turn.
		m.queuedVersion = old
		enqueue(m)
	}
}

// refreshCaught refreshes a memo in its turn of a flush, giving a panic of
// its computation to the owners that take errors (Owner.OnError), as an
// effect's.
func refreshCaught(m *node) {
	defer catch(m)
	refresh(m)
}

// changed is called after a signal's value changed.
func changed(src *sourceNode) {
	offMain(true)
	src.version++
	rt.epoch++
	for l := src.subs; l != nil; l = l.nextSub {
		mark(l.obs)
	}
	if rt.batch == 0 && rt.computing == 0 && !rt.flushing {
		flush()
	}
}

func enterBatch() { rt.batch++ }

func exitBatch() {
	rt.batch--
	if rt.batch == 0 && rt.computing == 0 {
		flush()
	}
	if DisposedMemoDiagnostics && (gone.memos != nil || gone.revived != nil) {
		settleGone()
	}
}

// Batch runs fn and then the effects its writes woke, once each. Event
// handlers batch already (Handle); it is for the graph's own writes of
// several signals at once.
func Batch(fn func()) {
	enterBatch()
	defer exitBatch()
	fn()
}

// Handle runs fn as an event handler: untracked, outside any owned scope,
// so that it may write, and with its writes batched: what they woke runs
// once, as fn returns, or at a Flush inside it.
func Handle(fn func()) {
	prevObs, prevUntracked, prevOwned := rt.observer, rt.untracked, rt.owned
	rt.observer, rt.untracked, rt.owned = nil, true, false
	rt.batch++
	defer func() {
		rt.observer, rt.untracked, rt.owned = prevObs, prevUntracked, prevOwned
		rt.batch--
		if rt.batch == 0 && rt.computing == 0 {
			flush()
		}
		if DisposedMemoDiagnostics && (gone.memos != nil || gone.revived != nil) {
			settleGone()
		}
	}()
	fn()
}

// Flush runs now what the writes so far woke: inside a handler, which
// otherwise runs it as it returns, it is how the handler sees the effects
// and bindings of its writes applied. In a memo or an effect, or while a
// flush runs, it does nothing: what waits runs once they end.
func Flush() {
	if rt.computing == 0 && !rt.flushing {
		flush()
	}
}

// maxReruns bounds the runs of one effect in one flush: more are effects
// that keep waking each other.
const maxReruns = 10_000

// flush runs what waits, owners before what they own, until nothing does.
// A panic in an effect leaves what still waits queued, for the next
// flush.
func flush() {
	if rt.flushing || rt.count == 0 {
		return
	}
	rt.flushing = true
	rt.flushes++
	defer func() {
		rt.flushing = false
		if DisposedMemoDiagnostics && (gone.memos != nil || gone.revived != nil) {
			settleGone()
		}
	}()
	for {
		drain()
		if len(rt.after) == 0 {
			return
		}
		// What waited for the queue to empty, which may wake more, and
		// add more after it. One that panics leaves the rest for the
		// next flush.
		for i := 0; i < len(rt.after); i++ {
			if fn := rt.after[i]; fn != nil {
				rt.after[i] = nil
				fn()
			}
		}
		rt.after = rt.after[:0]
	}
}

// Flushing reports whether a flush runs: what effects and bindings run
// in it, which AfterFlush may then defer work to the end of.
func Flushing() bool { return rt.flushing }

// AfterFlush runs fn once the flush running has run all that waits, as
// part of it: what the effects of a flush each change of something, done
// once for all of them. Out of a flush, fn runs now.
func AfterFlush(fn func()) {
	if !rt.flushing {
		fn()
		return
	}
	rt.after = append(rt.after, fn)
}

// drain runs what waits in the queue, owners before what they own, until
// nothing does.
func drain() {
	for rt.count > 0 {
		n := dequeue()
		if n.flags&disposed != 0 {
			continue
		}
		switch n.kind {
		case kindMemo:
			before := n.queuedVersion
			refreshCaught(n)
			if n.version != before {
				notify(n)
			}
		case kindEffect:
			if n.flags&dirty == 0 {
				continue
			}
			if n.flushID != rt.flushes {
				n.flushID, n.reruns = rt.flushes, 0
			}
			if n.reruns++; n.reruns > maxReruns {
				clearQueue()
				panic("reactive: effects keep waking each other")
			}
			n.self.compute()
		}
	}
}

// clearQueue drops what waits.
func clearQueue() {
	for rt.count > 0 {
		n := dequeue()
		n.flags &^= dirty
	}
}

// Untrack runs fn without tracking what it reads.
func Untrack[T any](fn func() T) T {
	// Still an owned scope where it was one: Untrack changes what is
	// tracked, not who runs.
	prevObs, prevUntracked, prevOwned := rt.observer, rt.untracked, rt.owned
	rt.owned = inOwned()
	rt.observer, rt.untracked = nil, true
	defer func() { rt.observer, rt.untracked, rt.owned = prevObs, prevUntracked, prevOwned }()
	// What it reads of the outside value is no one's.
	if rt.out == nil {
		return fn()
	}
	m := markOutside()
	v := fn()
	ownOutside(m)
	return v
}

// unlinkDeps drops every dependency of obs.
func unlinkDeps(obs *node) {
	for l := obs.deps; l != nil; {
		next := l.nextDep
		rt.unsubscribe(l)
		l = next
	}
	obs.deps, obs.depsTail = nil, nil
}

func (k kind) String() string {
	switch k {
	case kindSignal:
		return "signal"
	case kindMemo:
		return "memo"
	case kindEffect:
		return "effect"
	case kindAsync:
		return "async"
	}
	return fmt.Sprintf("kind(%d)", uint8(k))
}
