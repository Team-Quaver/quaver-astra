package reactive

// A memo belongs to the owner it was made in, and goes when that owner
// does: from then on it keeps the last value it computed, and nothing
// tells its readers of a change ever again. Kept past its owner, on an
// object that outlives the component that made it, it is read stale,
// silently. Development builds and Tester report it two ways: a read of
// it (DisposedRead), and, since a reader may have read it for the last
// time before it went, a memo or effect still depending on it once the
// teardown that disposed it ended (DisposedDepended).

// DisposedRead, when set, is called when a memo disposed with its owner
// is read, by Get (peek false) or Peek. Reads while something is disposed
// (a cleanup) and reads by a memo, effect or body that is going too, as
// the bindings of an element playing its Exit, are not reported. ui sets
// it in development builds and Tester.
var DisposedRead func(memo Node, peek bool)

// DisposedDepended, when set, is called for a memo disposed with its
// owner that a memo or effect not going (dep) still depends on, once the
// teardown that disposed it ended: the outermost Dispose, batch or flush.
// dep read the memo while it lived, and the memo's changes will never
// reach it. A teardown that takes the memo and all its readers reports
// nothing. ui sets it in development builds and Tester.
var DisposedDepended func(memo, dep Node)

// gone is what the reports of disposed memos keep: memos, those disposed
// with readers while DisposedDepended was set, which settleGone checks
// once the teardown ends, and disposals, how many disposals run.
var gone struct {
	memos     []*node
	revived   []disposedUse
	exits     map[*Owner][]disposedUse
	disposals int
	scopes    int
}

type disposedUse struct{ memo, dep *node }

// SetOwnerExiting marks a retained exit animation. If the owner comes back,
// recheck the dependencies it kept while leaving, without forcing a read.
func SetOwnerExiting(o *Owner, exiting bool) {
	if exiting {
		if o.isDisposed() {
			return
		}
		if gone.exits == nil {
			gone.exits = make(map[*Owner][]disposedUse)
		}
		if _, ok := gone.exits[o]; !ok {
			gone.exits[o] = nil
		}
		return
	}
	gone.revived = append(gone.revived, gone.exits[o]...)
	delete(gone.exits, o)
	settleGone()
}

// DeferDisposedReports keeps dependent reports pending through one operation
// that can dispose several owners. It does not defer ordinary graph work.
func DeferDisposedReports() func() {
	gone.scopes++
	return func() {
		gone.scopes--
		settleGone()
	}
}

// readDisposed reports a read of n, a disposed memo, unless what reads it
// is going too.
func readDisposed(n *node, peek bool) {
	if gone.disposals > 0 || readerGoing() {
		return
	}
	DisposedRead(Node{n}, peek)
}

// readerGoing reports whether what runs is going: a memo or effect
// disposed, or one, or a body, whose owners are.
func readerGoing() bool {
	if n := rt.observer; n != nil {
		return n.flags&disposed != 0 || ownerGoing(n.owner)
	}
	if n := rt.ownerNode; n != nil && rt.owner == nil {
		return n.flags&disposed != 0 || ownerGoing(n.owner)
	}
	return ownerGoing(rt.owner)
}

func ownerGoing(o *Owner) bool {
	exiting, dead := ownerFate(o)
	return dead || exiting != nil
}

// ownerFate distinguishes a permanent disposal from an exit that can be
// reversed. Boundary ancestry alone doesn't make a separately owned root dead.
func ownerFate(o *Owner) (exiting *Owner, dead bool) {
	owned := true
	for ; o != nil; o = o.up {
		if owned && (o.isDisposed() || o.isDisposing()) {
			return nil, true
		}
		if exiting == nil {
			if _, ok := gone.exits[o]; ok {
				exiting = o
			}
		}
		owned = owned && !o.isRoot()
	}
	return exiting, false
}

// keepGone notes n, a memo being disposed, for settleGone, when
// something reads it still.
func keepGone(n *node) {
	if n.kind == kindMemo && n.subs != nil {
		gone.memos = append(gone.memos, n)
	}
}

// settleGone reports surviving dependencies after teardown. Those in an
// exit wait until the owner either goes or comes back.
func settleGone() {
	if gone.memos == nil && gone.revived == nil {
		return
	}
	if gone.disposals > 0 || gone.scopes > 0 || rt.batch > 0 || rt.computing > 0 || rt.flushing || rt.count > 0 {
		return
	}
	memos := gone.memos
	gone.memos = nil
	var uses []disposedUse
	add := func(u disposedUse) {
		if u.dep.flags&disposed != 0 {
			return
		}
		exiting, dead := ownerFate(u.dep.owner)
		if dead {
			return
		}
		if exiting != nil {
			gone.exits[exiting] = append(gone.exits[exiting], u)
			return
		}
		uses = append(uses, u)
	}
	for _, m := range memos {
		for l := m.subs; l != nil; l = l.nextSub {
			add(disposedUse{m, l.obs})
		}
	}
	revived := gone.revived
	gone.revived = nil
	for _, u := range revived {
		for l := u.dep.deps; l != nil; l = l.nextDep {
			if l.src == &u.memo.sourceNode {
				add(u)
				break
			}
		}
	}
	if fn := DisposedDepended; fn != nil {
		for _, u := range uses {
			fn(Node{u.memo}, Node{u.dep})
		}
	}
}

// IsMemo reports whether n is a memo.
func IsMemo(n Node) bool { return n.n != nil && n.n.kind == kindMemo }
