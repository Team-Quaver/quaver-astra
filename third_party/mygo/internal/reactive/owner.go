package reactive

import "slices"

type ownerFlags uint8

const (
	ownerDisposed ownerFlags = 1 << iota
	ownerDisposing
	ownerRoot
	ownerParent
	// ownerHadFail and ownerHadWait remember whether a disposed owner held an
	// error or loading boundary after Dispose clears extra.bound for GC.
	ownerHadFail
	ownerHadWait
)

// scopeRef boxes an inherited host scope (*ui.Context) once per root owner so
// every descendant Owner stores an 8-byte pointer instead of a 16-byte any.
type scopeRef struct{ v any }

// ownerExtra holds cold per-owner state (boundaries, cleanups, root link pools
// and outside-value signals) allocated lazily so ordinary row and component
// Owners fit in 96 bytes.
type ownerExtra struct {
	bound    *Boundary
	cleanups []func()
	// out and outSig hold this root's outside-value signal (outside.go),
	// referenced weakly by out so an unclosed root goes once unreachable.
	out    *outside
	outSig *Signal[int]
	// links holds contiguous link slabs for a top-level root owner, nil on
	// non-root owners.
	links *linkPool
}

// Owner is what memos, effects and other owners belong to: a component, a
// branch of a Show, a row of a For. Disposing it disposes what it owns,
// innermost and last made first, and runs its cleanups. Pointer-containing
// fields sit in the first 80 bytes (ptrdata = 80 of 96) so GC stops scanning
// before the trailing scalar fields.
type Owner struct {
	// up is the owner it was made under, which errors go up to. When
	// ownerParent is set in flags, up is also the owning parent that disposes
	// this owner.
	up    *Owner
	extra *ownerExtra
	// scope is the host context (ui's *Context) inherited by owners and
	// entered while computations owned by this owner run.
	scope *scopeRef

	owned []ownedThing
	// ownedBuf backs owned inline for owners with at most 2 owned nodes,
	// avoiding a separate heap slice allocation per row or small component
	// while keeping Owner in the 96-byte size class.
	ownedBuf [2]ownedThing

	depth int32
	// dead counts what it owns that went on its own, which owned still
	// holds until it is compacted.
	dead  int32
	flags ownerFlags
}

func (o *Owner) isDisposed() bool  { return o.flags&ownerDisposed != 0 }
func (o *Owner) isDisposing() bool { return o.flags&ownerDisposing != 0 }
func (o *Owner) isRoot() bool      { return o.flags&ownerRoot != 0 }

func (o *Owner) parentOwner() *Owner {
	if o.flags&ownerParent != 0 {
		return o.up
	}
	return nil
}

func (o *Owner) getExtra() *ownerExtra {
	if o.extra == nil {
		o.extra = &ownerExtra{}
	}
	return o.extra
}

func (o *Owner) boundary() *Boundary {
	if o.extra == nil {
		return nil
	}
	return o.extra.bound
}

func (o *Owner) cleanupsSlice() []func() {
	if o.extra == nil {
		return nil
	}
	return o.extra.cleanups
}

func (o *Owner) linkPool() *linkPool {
	if o.extra == nil {
		return nil
	}
	return o.extra.links
}

func (o *Owner) trimExtra() {
	if x := o.extra; x != nil && x.bound == nil && len(x.cleanups) == 0 && x.out == nil && x.outSig == nil && x.links == nil {
		o.extra = nil
	}
}

// CurrentScope, EnterScope and ExitScope let the UI package associate an
// Owner with its window's Context so memos, bindings and effects owned by
// a window run with that window's Context current even when re-evaluated
// outside a frame or from another window's handler.
var (
	CurrentScope func() any
	EnterScope   func(scope any) int
	ExitScope    func(saved int)
)

func newScopeRef(scope any) *scopeRef {
	if scope == nil {
		return nil
	}
	return &scopeRef{v: scope}
}

// SetScope associates o with a host context (e.g. a window's *ui.Context)
// inherited by child owners and entered while computations owned by o run.
func (o *Owner) SetScope(scope any) {
	if o != nil {
		o.scope = newScopeRef(scope)
	}
}

// ownedThing is a memo or effect, or an owner made with NewOwner.
type ownedThing struct {
	n     *node
	owner *Owner
}

func (t ownedThing) gone() bool {
	if t.owner != nil {
		return t.owner.isDisposed()
	}
	return t.n.flags&disposed != 0
}

// currentOwner returns what new memos, effects and owners belong to:
// the current owner, or that of the memo or effect running, made now.
func currentOwner() *Owner {
	if rt.owner != nil {
		return rt.owner
	}
	n := rt.ownerNode
	if n == nil {
		return nil
	}
	if n.inner == nil {
		var scope *scopeRef
		if n.owner != nil {
			scope = n.owner.scope
		}
		var f ownerFlags
		if n.flags&disposed != 0 {
			f = ownerDisposed
		}
		n.inner = &Owner{depth: n.depth, up: n.owner, scope: scope, flags: f}
	}
	rt.owner = n.inner
	return n.inner
}

// own makes t belong to p.
func (p *Owner) own(t ownedThing) {
	if p.owned == nil {
		p.owned = p.ownedBuf[:0]
	} else if p.dead > 16 && int(p.dead)*2 > len(p.owned) {
		// More gone than not: drop them, so that a long-lived owner of
		// short-lived things does not hold them all.
		live := p.owned[:0]
		for _, o := range p.owned {
			if !o.gone() {
				live = append(live, o)
			}
		}
		clear(p.owned[len(live):])
		p.owned, p.dead = live, 0
	}
	if len(p.owned) == len(p.ownedBuf) && len(p.owned) > 0 && &p.owned[0] == &p.ownedBuf[0] {
		// Spill from inline buffer to heap and clear ownedBuf so GC does
		// not retain nodes later compacted out of the heap slice.
		next := make([]ownedThing, len(p.owned)+1, len(p.ownedBuf)*2)
		copy(next, p.owned)
		next[len(p.owned)] = t
		clear(p.ownedBuf[:])
		p.owned = next
		return
	}
	p.owned = append(p.owned, t)
}

// InitOwner initializes an embedded Owner in place belonging to the
// current owner, or as a root when there is none, as NewOwner does.
// o must be a fresh zero Owner.
func InitOwner(o *Owner) {
	if p := currentOwner(); p != nil {
		o.up, o.depth, o.scope, o.flags = p, p.depth+1, p.scope, ownerParent
		if p.isDisposed() {
			o.flags |= ownerDisposed
			return
		}
		p.own(ownedThing{owner: o})
	} else if CurrentScope != nil {
		o.scope = newScopeRef(CurrentScope())
	}
}

// NewOwner returns an owner belonging to the current one, or a root when
// there is none.
func NewOwner() *Owner {
	o := &Owner{}
	InitOwner(o)
	return o
}

// InitRoot initializes an embedded Owner in place belonging to none, as
// NewRoot does: its maker disposes it. o must be a fresh zero Owner.
func InitRoot(o *Owner) {
	o.flags = ownerRoot
	if p := currentOwner(); p != nil {
		o.up, o.depth, o.scope = p, p.depth+1, p.scope
	} else if CurrentScope != nil {
		o.scope = newScopeRef(CurrentScope())
	}
}

// InitRootUnder initializes an embedded Owner in place as a root made
// under parent (or the current owner when parent is nil), avoiding a
// closure around parent.Run. o must be a fresh zero Owner.
func InitRootUnder(o *Owner, parent *Owner) {
	o.flags = ownerRoot
	if parent != nil {
		o.up, o.depth, o.scope = parent, parent.depth+1, parent.scope
		return
	}
	if p := currentOwner(); p != nil {
		o.up, o.depth, o.scope = p, p.depth+1, p.scope
	} else if CurrentScope != nil {
		o.scope = newScopeRef(CurrentScope())
	}
}

// NewRoot returns an owner belonging to none: its maker disposes it.
func NewRoot() *Owner {
	o := &Owner{}
	InitRoot(o)
	return o
}

// NewDetached returns an owner made under none, whatever runs as it is
// made: a window's, whose life is its own. Its maker disposes it; what
// it makes looks up no boundary outside it, and Root stops at it.
func NewDetached() *Owner { return &Owner{} }

// OnError has o take the panics of the memos and effects it owns, and of
// what they own in turn, with fn, rather than letting them unwind: an
// error boundary shows a fallback in place of what failed. The innermost
// owner with a handler takes a panic; one no owner takes goes on. fn runs
// untracked, outside the computation that failed, which stays as it was
// and runs again when what it read changes. It is SetBoundary with Fail
// alone.
func (o *Owner) OnError(fn func(err any)) {
	o.getExtra().bound = &Boundary{Fail: func(_ Node, err any) { fn(err) }}
}

// Boundary is what an owner does with the failures and the waits of the
// memos and effects it owns, and of what they own in turn: an error
// boundary takes Fail and Recover, a loading boundary Wait and Ready.
// The innermost owner with a hook takes what it is for. The hooks run
// untracked, outside the computation they are about; a boundary changes
// what it shows through a signal of its own (Signal.OwnedWrite), which a
// watch outside it follows.
type Boundary struct {
	// Fail takes what a computation n under the owner panicked with: an
	// *AsyncError when it read a source that failed. n is the zero Node
	// for an error thrown at the owner (Throw). A failure no owner takes
	// goes on as a panic.
	Fail func(n Node, err any)
	// Recover says that n, which failed, ran through, or went.
	Recover func(n Node)
	// Wait says that n, an effect, a binding or a watch, read a value not
	// ready and holds, applying nothing until it lands.
	Wait func(n Node)
	// Ready says that n, which waited, ran through, failed, or went.
	Ready func(n Node)
}

// SetBoundary has o take the failures and waits of what it owns with b's
// hooks.
func (o *Owner) SetBoundary(b Boundary) { o.getExtra().bound = &b }

// Node is a memo or an effect as a boundary knows it: comparable, to keep
// in a set.
type Node struct{ n *node }

// Retry runs n again, and has the sources it read that failed (a memo, an
// Async) ask again: an error boundary's reset. An Async asks with the same
// key.
func (n Node) Retry() { Retry(n) }

// Retry runs nodes again, as Node.Retry does each, in one batch: a source
// that several of them read, or that one reads through several memos,
// asks again once, and each node runs once, after all asked.
func Retry(nodes ...Node) {
	seen := map[*node]bool{}
	Batch(func() {
		var sources []*node
		for _, n := range nodes {
			if n.n == nil || n.n.flags&disposed != 0 || seen[n.n] {
				continue
			}
			seen[n.n] = true
			sources = appendRetrySources(sources, n.n, seen)
			n.n.flags |= dirty
			switch n.n.kind {
			case kindEffect:
				enqueue(n.n)
			case kindMemo:
				if n.n.subs != nil && n.n.flags&queued == 0 {
					n.n.queuedVersion = n.n.version
					enqueue(n.n)
				}
			}
		}
		// A retry can flush the queue and change the links we just walked.
		for _, src := range sources {
			if src.flags&disposed == 0 && src.status&errored != 0 {
				src.self.(asyncNode).retry()
			}
		}
	})
}

// appendRetrySources collects the failed Asyncs n read, each once, and
// marks failed memos to compute when read next.
func appendRetrySources(sources []*node, n *node, seen map[*node]bool) []*node {
	for l := n.deps; l != nil; l = l.nextDep {
		src := l.src
		if src.status&errored == 0 {
			continue
		}
		sn := src.asNode()
		if seen[sn] {
			continue
		}
		seen[sn] = true
		switch src.kind {
		case kindAsync:
			sources = append(sources, sn)
		case kindMemo:
			sources = appendRetrySources(sources, sn, seen)
			src.flags |= dirty
		}
	}
	return sources
}

// Throw gives err to the innermost owner from o up that takes errors
// (OnError), as a panic of a memo or effect o owns, and panics with it
// when none does: for a panic caught elsewhere, as in the body of a
// component, that belongs to o's error boundary.
func (o *Owner) Throw(err any) {
	if !handleError(o, Node{}, err) {
		panic(err)
	}
}

// handleError gives err to the innermost owner from o up that takes
// errors, and reports whether one did. A failure under a boundary that is
// going goes with what failed, untold.
func handleError(o *Owner, n Node, err any) bool {
	for ; o != nil; o = o.up {
		if o.flags&ownerHadFail != 0 {
			return true
		}
		if b := o.boundary(); b != nil && b.Fail != nil {
			if o.isDisposed() || o.isDisposing() {
				return true
			}
			fn := b.Fail
			Untrack(func() struct{} { fn(n, err); return struct{}{} })
			return true
		}
	}
	return false
}

// boundaryOf returns the innermost owner from o up with a loading
// boundary's hooks (wait) or an error boundary's, nil when none or when
// it is disposed or going.
func boundaryOf(o *Owner, wait bool) *Owner {
	for ; o != nil; o = o.up {
		if wait && o.flags&ownerHadWait != 0 || !wait && o.flags&ownerHadFail != 0 {
			return nil
		}
		if b := o.boundary(); b != nil && (wait && b.Wait != nil || !wait && b.Fail != nil) {
			if o.isDisposed() || o.isDisposing() {
				return nil
			}
			return o
		}
	}
	return nil
}

// A computation (an effect, a binding, a watch, a memo the flush ran) is
// in one of three states, which its boundaries follow: ran through (no
// status), waiting for a value not ready (held, effects only), or failed
// (failed). Every run ends in one of them, as Solid 2's computations end
// ready, pending or errored: hold, fail and settled move it, telling the
// error boundary as it enters and leaves failed. Apart, blocking says its
// loading boundary was told it waits (Boundary.Wait): while it is held,
// and while it failed into an error boundary outside the loading one,
// which shows nothing of the loading boundary's content (Solid 2's
// loading boundary behind an error fallback has not shown its content).

// hold marks n, which read a value not ready, as waiting: a failure it
// had is over, and its loading boundary waits for it.
func hold(n *node) {
	if n.status&failed != 0 {
		recovered(n)
	}
	n.status |= held
	block(n)
}

// fail gives a panic of n's run to its error boundary, and reports
// whether one took it. n waits no more, an error being an answer, unless
// the error boundary is outside its loading boundary, which then still
// waits for n to run through.
func fail(n *node, err any) bool {
	var load *Owner
	for o := n.owner; o != nil; o = o.up {
		b := o.boundary()
		hasWait := o.flags&ownerHadWait != 0 || b != nil && b.Wait != nil
		hasFail := o.flags&ownerHadFail != 0 || b != nil && b.Fail != nil
		if !hasWait && !hasFail {
			continue
		}
		if hasWait && load == nil {
			load = o
		}
		if !hasFail {
			continue
		}
		n.status &^= held
		if n.kind == kindMemo && n.status&failed == 0 {
			failedMemos = append(failedMemos, n)
		}
		n.status |= failed
		if load != nil && load != o {
			block(n)
		} else {
			unblock(n)
		}
		return handleError(o, Node{n}, err)
	}
	return false
}

// settled says that n, which waited or failed, ran through, or went.
func settled(n *node) {
	n.status &^= held
	if n.status&failed != 0 {
		recovered(n)
	}
	unblock(n)
}

// recovered says that n failed no more.
func recovered(n *node) {
	n.status &^= failed
	if n.kind == kindMemo {
		failedMemos = slices.DeleteFunc(failedMemos, func(m *node) bool { return m == n })
	}
	if o := boundaryOf(n.owner, false); o != nil && o.boundary().Recover != nil {
		fn := o.boundary().Recover
		Untrack(func() struct{} { fn(Node{n}); return struct{}{} })
	}
}

// failedMemos are the memos that failed in their turn of a flush.
var failedMemos []*node

// settleUnread settles the failed memos that no effect reads any more,
// itself or through other memos: nothing would compute them again, nor
// end their failure.
func settleUnread() {
	for {
		i := slices.IndexFunc(failedMemos, func(m *node) bool { return !watched(m) })
		if i < 0 {
			return
		}
		settled(failedMemos[i])
	}
}

// watched reports whether an effect reads memo m, itself or through other
// memos.
func watched(m *node) bool {
	for l := m.subs; l != nil; l = l.nextSub {
		if l.obs.kind != kindMemo || watched(l.obs) {
			return true
		}
	}
	return false
}

// block tells n's loading boundary that it waits for n.
func block(n *node) {
	if n.status&blocking != 0 {
		return
	}
	n.status |= blocking
	if o := boundaryOf(n.owner, true); o != nil {
		fn := o.boundary().Wait
		Untrack(func() struct{} { fn(Node{n}); return struct{}{} })
	}
}

// unblock tells n's loading boundary that it waits for n no more.
func unblock(n *node) {
	if n.status&blocking == 0 {
		return
	}
	n.status &^= blocking
	if o := boundaryOf(n.owner, true); o != nil && o.boundary().Ready != nil {
		fn := o.boundary().Ready
		Untrack(func() struct{} { fn(Node{n}); return struct{}{} })
	}
}

// RunState holds the reactive runtime state saved by Owner.EnterRun
// and restored by Owner.ExitRun.
type RunState struct {
	observer  *node
	owner     *Owner
	ownerNode *node
	outer     bodyReads
	untracked bool
	owned     bool
	counted   bool
	done      bool
}

// EnterRun enters o as the current owner, as Owner.Run does, returning
// the previous state for ExitRun. Callers on hot mount paths use it to
// avoid allocating a closure per row.
//
// Pair EnterRun with ExitRun using a pointer to the RunState so ExitRun
// is idempotent when called both on the normal path and from a defer:
//
//	rs := o.EnterRun()
//	defer o.ExitRun(&rs, false)
//	...
//	o.ExitRun(&rs, true)
func (o *Owner) EnterRun() RunState {
	s := RunState{
		observer:  rt.observer,
		owner:     rt.owner,
		ownerNode: rt.ownerNode,
		untracked: rt.untracked,
		owned:     rt.owned,
	}
	rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = nil, o, nil, false, true
	if rt.out != nil {
		s.counted = true
		s.outer = beginBody()
	}
	return s
}

// ExitRun restores the state saved by EnterRun. ok is true when the
// body completed without panicking. Calling ExitRun more than once on
// the same RunState is a no-op.
func (o *Owner) ExitRun(s *RunState, ok bool) {
	if s.done {
		return
	}
	s.done = true
	if s.counted {
		if ok {
			defer func() {
				rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = s.observer, s.owner, s.ownerNode, s.untracked, s.owned
			}()
			endBody(o, s.outer)
			return
		}
		outBody = s.outer
	}
	rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = s.observer, s.owner, s.ownerNode, s.untracked, s.owned
}

// Run runs fn with o as the current owner, and without tracking: what fn
// makes belongs to o, and what it reads subscribes nothing. What fn makes
// with a disposed o is disposed at once. fn is a component's body, even
// made by a watch's apply or in Untrack: a read there is reported
// (UntrackedRead), as it would never update.
func (o *Owner) Run(fn func()) {
	prevObs, prevOwner, prevNode, prevUntracked, prevOwned := rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned
	rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = nil, o, nil, false, true
	defer func() {
		rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = prevObs, prevOwner, prevNode, prevUntracked, prevOwned
	}()
	x := rt.out
	if x == nil {
		fn()
		return
	}
	outer := beginBody()
	ok := false
	defer func() {
		if !ok {
			outBody = outer
		}
	}()
	fn()
	ok = true
	endBody(o, outer)
}

// beginBody begins counting the reads of the outside value of a
// component's body, and returns what counted the body around it.
func beginBody() bodyReads {
	outer := outBody
	outBody = bodyReads{on: true, start: rt.outReads.Load(), mark: markOutside()}
	return outer
}

// endBody ends the body that began counting its reads with beginBody,
// which made what it made in o: where it read the outside value more
// than it bound (BindOutside), the outside value hears of it.
func endBody(o *Owner, outer bodyReads) {
	b := outBody
	outBody = outer
	if ownOutside(b.mark) > b.bound && rt.out != nil && rt.out.body != nil && o != nil {
		rt.out.body(o)
	}
}

// ownerNow returns what what is made now belongs to, without making the
// owner of the memo or effect running, nil for none.
func ownerNow() *Owner {
	if rt.owner != nil {
		return rt.owner
	}
	if n := rt.ownerNode; n != nil {
		if n.inner != nil {
			return n.inner
		}
		return n.owner
	}
	return nil
}

// Within runs fn with o as the current owner, tracked as the code around
// it is: what fn makes belongs to o, and what it reads subscribes the
// memo or effect running. It is for an effect that makes what lasts past
// its next run, as ui.Dynamic keeps what it showed until a run makes the
// next.
func (o *Owner) Within(fn func()) {
	prev := rt.owner
	rt.owner = o
	defer func() { rt.owner = prev }()
	fn()
}

// Body is what EnterBody puts aside, for ExitBody: counted says it
// began counting the body's reads of the outside value, outer what
// counted before.
type Body struct {
	untracked, owned, counted bool
	outer                     bodyReads
}

// EnterBody marks what runs from now as a component's body, which makes
// elements once: a read there is reported (UntrackedRead) even where
// Untrack or a watch's apply runs it, as a Show's branch is made, and so
// is a write (WriteInOwnedScope). It returns what ExitBody puts back.
//
// A body that runs in no other, nor in a memo or effect, as a Show's
// branch made as its condition changes, counts its reads of the outside
// value as Owner.Run's does.
func EnterBody() Body {
	prev := Body{untracked: rt.untracked, owned: rt.owned}
	rt.untracked, rt.owned = false, true
	if rt.out != nil && !outBody.on && rt.observer == nil {
		prev.counted, prev.outer = true, beginBody()
	}
	return prev
}

// ExitBody ends what EnterBody began.
func ExitBody(prev Body) {
	rt.untracked, rt.owned = prev.untracked, prev.owned
	if prev.counted {
		endBody(ownerNow(), prev.outer)
	}
}

// Dispose disposes what o owns and runs its cleanups. It is safe to call
// more than once. A cleanup that panics, of o or of what it owns, keeps
// nothing else from going: the first panic goes on once all has.
func (o *Owner) Dispose() {
	if o.isDisposed() {
		return
	}
	defer func() {
		o.flags |= ownerDisposed
		clear(o.ownedBuf[:])
		o.owned = nil
		if x := o.extra; x != nil {
			x.cleanups = nil
			if x.bound != nil {
				if x.bound.Fail != nil {
					o.flags |= ownerHadFail
				}
				if x.bound.Wait != nil {
					o.flags |= ownerHadWait
				}
				x.bound = nil
			}
			if x.links != nil {
				rt.releaseLinkPool(o)
			}
			o.trimExtra()
		}
		if p := o.parentOwner(); p != nil && !p.isDisposing() {
			p.dead++
		}
		if DisposedMemoDiagnostics && gone.exits != nil {
			delete(gone.exits, o)
		}
		if DisposedMemoDiagnostics && (gone.memos != nil || gone.revived != nil) {
			settleGone()
		}
	}()
	o.disposeOwned()
}

// disposeOwned disposes what o owns and runs its cleanups, keeping o.
// They run untracked, belonging to no owner, whatever runs as o goes. A
// cleanup that panics does not keep the others from running, nor what o
// owns from going; the first panic goes on once they have (lastFirst).
func (o *Owner) disposeOwned() {
	if len(o.owned) == 0 && len(o.cleanupsSlice()) == 0 {
		return
	}
	o.flags |= ownerDisposing
	if DisposedMemoDiagnostics {
		gone.disposals++
	}
	prevObs, prevOwner, prevNode, prevUntracked, prevOwned := rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned
	rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = nil, nil, nil, true, false
	defer func() {
		o.flags &^= ownerDisposing
		if DisposedMemoDiagnostics {
			gone.disposals--
		}
		rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = prevObs, prevOwner, prevNode, prevUntracked, prevOwned
	}()
	if len(o.owned) == 0 {
		o.runCleanups()
		return
	}
	// What it owns goes first, and then its cleanups run.
	lastFirst(2, func(step int) {
		if step == 1 {
			lastFirst(len(o.owned), func(i int) { o.owned[i].dispose() })
			return
		}
		clear(o.owned)
		o.owned, o.dead = o.owned[:0], 0
		o.runCleanups()
	})
}

// runCleanups runs the cleanups of o, the last first.
func (o *Owner) runCleanups() {
	if o.extra == nil || len(o.extra.cleanups) == 0 {
		return
	}
	cleanups := o.extra.cleanups
	o.extra.cleanups = nil
	lastFirst(len(cleanups), func(i int) { cleanups[i]() })
	clear(cleanups)
	if o.extra != nil && o.extra.cleanups == nil {
		o.extra.cleanups = cleanups[:0]
	}
}

// lastFirst calls fn with n-1 down to 0. One that panics keeps none of the
// others from running: they do on top of its panic, not after recovering
// it, so that what recovers it at last, as an error boundary or an app's
// crash log, finds in the stack where it was. What else panics is dropped.
func lastFirst(n int, fn func(i int)) {
	if n == 1 {
		fn(0)
		return
	}
	defer func() {
		for n > 0 {
			n--
			quietly(fn, n)
		}
	}()
	for n > 0 {
		n--
		fn(n)
	}
}

// quietly calls fn with i, dropping its panic.
func quietly(fn func(i int), i int) {
	defer func() { recover() }()
	fn(i)
}

// dispose disposes t.
func (t ownedThing) dispose() {
	if t.owner != nil {
		t.owner.Dispose()
	} else {
		disposeNode(t.n)
	}
}

// adopt makes n, a memo or effect, belong to the current owner, and
// reports false when that owner is disposed: n is then disposed at once,
// and does not run.
func adopt(n *node) bool {
	p := currentOwner()
	if p == nil {
		return true
	}
	n.owner, n.depth = p, p.depth+1
	if p.isDisposed() {
		n.flags |= disposed
		return false
	}
	p.own(ownedThing{n: n})
	return true
}

// disposeNode disposes a memo or effect.
func disposeNode(n *node) {
	if n.flags&disposed != 0 {
		return
	}
	n.flags |= disposed
	n.flags &^= dirty
	if DisposedMemoDiagnostics && DisposedDepended != nil {
		keepGone(n)
	}
	if n.flags&running == 0 {
		unlinkDeps(n)
	}
	if n.status&(held|failed|blocking) != 0 {
		// Its boundaries wait for it no more.
		settled(n)
	}
	if n.status&errored != 0 {
		delete(rt.errs, n)
	}
	if p := n.owner; p != nil && !p.isDisposing() {
		p.dead++
	}
	// What it made while running goes with it.
	if n.inner != nil {
		n.inner.Dispose()
	}
	if n.kind == kindEffect {
		if d, ok := n.self.(effectDisposer); ok {
			d.disposeEffect()
		}
	}
}

// OnCleanup runs fn when the current owner is disposed, or before the
// effect or memo it is part of runs again.
func OnCleanup(fn func()) {
	if o := currentOwner(); o != nil {
		x := o.getExtra()
		x.cleanups = append(x.cleanups, fn)
	}
}

// CurrentOwner returns the current owner, or nil.
func CurrentOwner() *Owner { return currentOwner() }
