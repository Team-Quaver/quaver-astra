//go:build windows

package d3d11

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/d3d11/device"
)

// The swap chain's frame latency object keeps one frame waiting ahead of
// the screen without Present blocking the main thread: DXGI signals it as
// the screen takes a frame, and a frame presents only once a wait on it
// succeeded. A frame drawn when it is not signaled yet presents later
// (pending), as a thread waiting on it has the main thread present it,
// rather than block in Present until the screen takes the last; frames
// paced by the display wait meanwhile (Ready), as they would have. Every
// present takes one wait's success, its token, so the object's count
// stays that of the frames the screen can take.
//
// All that keeps a frame a refresh or more from the screen, built ahead and
// queued. So frames that the last ones show will make the refresh without
// (frameCost.fits) build once the window manager composed the last (DwmFlush) and
// the screen has room, and present at once, with sync interval 0, to show at its
// next composition. Near the limit, waiting for composition can itself cost a
// refresh, so these frames wait for their next start and for room instead. Heavier
// frames build ahead, as the one the GPU draws meanwhile leaves the main thread
// free to build the next: they keep the display's pace, a refresh later.

// frameCost estimates what a frame costs from when it may start to when the GPU
// has drawn it, by the time the main thread took to draw it and the GPU's
// timestamps of it, which come in a frame or so later. A frame presented with
// sync interval 0 counts only the GPU time after its first use of the back
// buffer (afterFirst): its timestamps from before that include its wait for the
// buffer the window manager still shows, which is pacing, not cost. Kept after
// that use and capped at a refresh, the GPU part still tells a heavy frame does
// not fit, while the wait alone no longer holds a light one from building once
// the screen has room.
type frameCost struct {
	// queries holds the timestamps of the last frames: next is where the next
	// frame's go, and each is busy until it was read.
	queries [4]frameQuery
	next    int
	// current is the query of the frame being drawn, nil outside a timed frame.
	current *frameQuery
	// last is the query of the frame just ended, nil when the frame was not
	// timed. Render marks it after deciding how the frame presents; read leaves
	// it until the next frame.
	last *frameQuery
	// start is when the frame being built could start, and estimate the costs
	// of the last frames, the highest held and fading.
	start    time.Time
	estimate time.Duration
	// heavy tells that the estimate reached fitShare of a refresh: frames count
	// as fitting again only once it falls below fitRelease of that share, so an
	// estimate near the share does not switch between building ahead and fitting
	// every frame. stallHeavy tells that the heavy state came from a counted
	// main-thread stall: it releases at fitShare, keeping the bounded stall
	// recovery of #4127 instead of extending it with the hysteresis.
	heavy      bool
	stallHeavy bool
	// period is the display's refresh period.
	period time.Duration
	// deadline is the target start of the next frame paced by the clock.
	deadline time.Time
	// stalled records whether the last measured frame took more than two
	// refreshes on the main thread.
	stalled bool
}

type frameQuery struct {
	disjoint, t0, t1, first uintptr
	// firstSet tells that the timestamp after the frame first used the back
	// buffer was noted.
	firstSet bool
	busy     bool
	// afterFirst tells that the frame is presented with sync interval 0
	// (light, pending): the GPU time before its first back-buffer use may be
	// its wait for the buffer the window manager still shows, which is pacing,
	// not frame cost, so only the time after that use counts.
	afterFirst bool
	// main is the main thread's part of the frame, or -1 when no Ready started
	// it, as a resize's frame drawn at once: its cost is not known.
	main time.Duration
}

// countAfterFirst has the last frame drawn count only its GPU time after its
// first use of the back buffer: it is presented with sync interval 0 (Render,
// light and pending), so its wait for the buffer comes before that. Counted
// whole, the wait held the estimate above what fits during a drag, and frames
// that would build once the screen has room never got to (fits, Ready); left
// out whole, a heavy GPU frame fit and stayed on the light path, missing
// refreshes.
func (c *frameCost) countAfterFirst() {
	q := c.last
	c.last = nil
	if q != nil && q.busy {
		q.afterFirst = true
	}
}

// A frame that takes more of a refresh than fitShare may miss it when building
// late; its estimate fades by costFade a frame. Once it took that share, it
// counts as fitting again only once the estimate falls below fitRelease of the
// share: an estimate near the share would otherwise switch from building ahead
// to fitting and back as frames vary a little, missing compositions each time.
const (
	fitShare   = 3.0 / 4
	fitRelease = 0.85
	costFade   = 0.95
)

// fits reports whether frames take little enough of a refresh to build once the
// screen has room for them.
func (c *frameCost) fits() bool {
	limit := fitShare * float64(c.refreshPeriod())
	if c.heavy && !c.stallHeavy {
		limit *= fitRelease
	}
	return float64(c.estimate) < limit
}

func (c *frameCost) pacingThreshold() time.Duration {
	return c.period * 9 / 20
}

// nextStart keeps consecutive frames a refresh apart without adding the time
// it took to wake the main thread every frame. After a break, start afresh
// rather than trying to catch up with the missed refreshes.
func (c *frameCost) nextStart(start time.Time) time.Time {
	p := c.refreshPeriod()
	if d := start.Sub(c.deadline); c.deadline.IsZero() || d < 0 || d > p/2 {
		c.deadline = start
	}
	c.deadline = c.deadline.Add(p)
	return c.deadline
}

// refreshPeriod returns the display's refresh period, a 60 Hz one when it is not
// known.
func (c *frameCost) refreshPeriod() time.Duration {
	if c.period == 0 {
		return minRefresh
	}
	return c.period
}

// makeQueries makes the queries, reporting whether it could: frames otherwise
// count as not fitting.
func (c *frameCost) makeQueries(device uintptr) bool {
	const queryTimestamp, queryTimestampDisjoint = 2, 3
	make1 := func(kind uint32, out *uintptr) bool {
		desc := [2]uint32{kind, 0}
		return !failed(call(device, devCreateQuery, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(out))))
	}
	for i := range c.queries {
		q := &c.queries[i]
		if !make1(queryTimestampDisjoint, &q.disjoint) || !make1(queryTimestamp, &q.t0) || !make1(queryTimestamp, &q.t1) || !make1(queryTimestamp, &q.first) {
			c.release()
			return false
		}
	}
	return true
}

func (c *frameCost) release() {
	for i := range c.queries {
		q := &c.queries[i]
		free(&q.first)
		free(&q.t1)
		free(&q.t0)
		free(&q.disjoint)
		q.firstSet = false
		q.afterFirst = false
		q.busy = false
	}
	c.current = nil
	c.last = nil
	c.heavy = false
	c.stallHeavy = false
	c.deadline = time.Time{}
	c.stalled = false
}

// begin notes that the GPU starts drawing a frame, unless all queries wait to be
// read, which skips timing it. It comes after the frame's clear: the GPU reaches
// that once the window manager gave the buffer back, which is no work of the
// frame's, up to a refresh after the last.
func (c *frameCost) begin(ctx uintptr) *frameQuery {
	c.last = nil
	q := &c.queries[c.next]
	if q.disjoint == 0 || q.busy {
		return nil
	}
	q.firstSet = false
	q.afterFirst = false
	ctxCall(ctx, ctxBegin, q.disjoint)
	ctxCall(ctx, ctxEnd, q.t0)
	c.current = q
	return q
}

// firstDraw notes the GPU's timestamp right after the frame first used the back
// buffer: its first draw, or the copy reading it for a backdrop, before the
// backdrop passes. A frame presented with sync interval 0 may have waited for
// the buffer before that; the time from this timestamp to the end leaves the
// wait out, while the frame's draws and passes still count.
func (c *frameCost) firstDraw(ctx uintptr) {
	q := c.current
	if q == nil || q.first == 0 || q.firstSet {
		return
	}
	ctxCall(ctx, ctxEnd, q.first)
	q.firstSet = true
}

// end notes that the GPU finishes drawing the frame of q and, for its main
// thread's part, that it took since start, which only this frame takes.
func (c *frameCost) end(ctx uintptr, q *frameQuery) {
	ctxCall(ctx, ctxEnd, q.t1)
	ctxCall(ctx, ctxEnd, q.disjoint)
	q.busy = true
	q.main = c.took()
	c.current = nil
	c.last = q
	c.next = (c.next + 1) % len(c.queries)
}

// took returns how long the main thread took on the frame since start, and
// forgets start: a frame no Ready started, as the ones a resize draws at once,
// would count all the time since the last that one did, seconds of a drag, and
// have frames build ahead long after. Its cost is not known (-1).
func (c *frameCost) took() time.Duration {
	if c.start.IsZero() {
		return -1
	}
	d := time.Since(c.start)
	c.start = time.Time{}
	return d
}

// read takes in the timestamps that came, oldest first, without waiting.
func (c *frameCost) read(ctx uintptr) {
	const doNotFlush = 1
	for range c.queries {
		// The oldest is the one after the last begun.
		q := &c.queries[c.next]
		for i := range c.queries {
			q = &c.queries[(c.next+i)%len(c.queries)]
			if q.busy {
				break
			}
		}
		if !q.busy {
			return
		}
		if q == c.last {
			// The frame just drawn presents only after Render decides how;
			// leaving its query until the next frame lets countAfterFirst mark
			// it before its timestamps are read.
			return
		}
		var clock struct {
			Frequency uint64
			Disjoint  int32
			_         int32
		}
		var t0, t1, tf uint64
		if ctxCall(ctx, ctxGetData, q.disjoint, uintptr(unsafe.Pointer(&clock)), unsafe.Sizeof(clock), doNotFlush) != 0 ||
			ctxCall(ctx, ctxGetData, q.t0, uintptr(unsafe.Pointer(&t0)), 8, doNotFlush) != 0 ||
			ctxCall(ctx, ctxGetData, q.t1, uintptr(unsafe.Pointer(&t1)), 8, doNotFlush) != 0 {
			return
		}
		firstOK := q.firstSet && ctxCall(ctx, ctxGetData, q.first, uintptr(unsafe.Pointer(&tf)), 8, doNotFlush) == 0
		q.busy = false
		q.firstSet = false
		gpuOK := clock.Disjoint == 0 && clock.Frequency != 0 && t1 >= t0
		var gpu time.Duration
		switch {
		case q.afterFirst:
			ok := gpuOK && firstOK && t1 >= tf
			if ok {
				gpu = time.Duration(float64(t1-tf) / float64(clock.Frequency) * float64(time.Second))
			}
			gpu = c.gpuAfterFirst(gpu, ok)
		case gpuOK:
			gpu = time.Duration(float64(t1-t0) / float64(clock.Frequency) * float64(time.Second))
		}
		if _, counted := q.cost(gpu, gpuOK); counted {
			c.sample(q.main, gpu)
		}
		q.afterFirst = false
	}
}

// gpuAfterFirst returns the GPU time to count for a frame presented with sync
// interval 0: the time after its first back-buffer use when its timestamps
// came, capped at the display's refresh period (a frame that takes longer than
// a refresh is heavy either way), and 0 otherwise.
func (c *frameCost) gpuAfterFirst(gpu time.Duration, ok bool) time.Duration {
	if !ok {
		return 0
	}
	if p := c.refreshPeriod(); gpu > p {
		return p
	}
	return gpu
}

// cost returns what the frame of q costs and whether it counts at all: the
// main thread's part and gpu otherwise. gpu is the GPU time counted (after the
// first back-buffer use for afterFirst frames, 0 when no timestamp came). An
// afterFirst frame still counts the main thread's part when its GPU timestamps
// did not come; another frame counts nothing then (gpuOK false).
func (q *frameQuery) cost(gpu time.Duration, gpuOK bool) (time.Duration, bool) {
	switch {
	case q.main < 0:
		return 0, false
	case q.afterFirst:
		return q.main + gpu, true
	case !gpuOK:
		return 0, false
	}
	return q.main + gpu, true
}

// sample keeps a single main-thread stall from making fitting frames build
// ahead for refreshes after it ends. Count the GPU work even then, and the
// full (bounded) cost of consecutive stalls or frames that already do not fit.
func (c *frameCost) sample(main, gpuTime time.Duration) {
	stall := c.period > 0 && main > 2*c.period
	filtered := stall && !c.stalled && c.estimate > 0 && c.fits()
	if filtered {
		main = 0
	}
	c.stalled = stall
	c.add(main + gpuTime)
	if stall && !filtered && c.heavy {
		c.stallHeavy = true
	}
}

func (c *frameCost) updateHeavy() {
	base := fitShare * float64(c.refreshPeriod())
	if c.heavy {
		release := base
		if !c.stallHeavy {
			release *= fitRelease
		}
		if float64(c.estimate) < release {
			c.heavy = false
			c.stallHeavy = false
		}
		return
	}
	if float64(c.estimate) >= base {
		c.heavy = true
		c.stallHeavy = false
	}
}

// add takes in what a frame cost, bounded by one refresh so an outlier or a
// heavy burst that ended does not hold frames in Sync 1 for dozens of refreshes.
func (c *frameCost) add(cost time.Duration) {
	if p := c.refreshPeriod(); cost > p {
		cost = p
	}
	c.estimate = max(cost, time.Duration(float64(c.estimate)*costFade))
	c.updateHeavy()
}

// setPeriod records a measured refresh period, clearing pacing history if it changed.
func (c *frameCost) setPeriod(p time.Duration) {
	if p == 0 {
		return
	}
	changed := p != c.period
	if changed {
		c.deadline = time.Time{}
		c.stalled = false
	}
	c.period = p
	if changed {
		c.updateHeavy()
	}
}

// readPeriod reads the display's refresh period from the window manager; it
// stays what it was when that fails.
func (c *frameCost) readPeriod() {
	c.setPeriod(dwmPeriod())
}

// dwmPeriod returns the display's refresh period as the window manager
// tells it, 0 when it does not; tests replace it.
var dwmPeriod = func() time.Duration {
	// DWM_TIMING_INFO, packed: its size, then the refresh rate's numerator and
	// denominator.
	var info [292]byte
	*(*uint32)(unsafe.Pointer(&info[0])) = uint32(len(info))
	if hr, _, _ := procDwmGetCompositionTimingInfo.Call(0, uintptr(unsafe.Pointer(&info[0]))); failed(hr) {
		return 0
	}
	num, den := *(*uint32)(unsafe.Pointer(&info[4])), *(*uint32)(unsafe.Pointer(&info[8]))
	if num == 0 || den == 0 {
		return 0
	}
	return time.Duration(float64(time.Second) * float64(den) / float64(num))
}

var (
	kernel32          = syscall.NewLazyDLL(device.SystemDir() + `\kernel32.dll`)
	procWaitForObject = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle   = kernel32.NewProc("CloseHandle")
)

// latencyTimeout is the longest a wait on the object takes, in
// milliseconds: the screen takes a frame each refresh, but takes none while
// the window shows nowhere, when a frame presents without its token.
var latencyTimeout uintptr = 1000

const (
	waitObject0 = 0
	// swapChainWaitable is DXGI_SWAP_CHAIN_FLAG_FRAME_LATENCY_WAITABLE_OBJECT.
	swapChainWaitable = 0x40
)

type latency struct {
	// handle is the object, 0 without one: frames then present at once.
	handle uintptr

	mu sync.Mutex
	// token tells that a wait succeeded that no present took yet; waiting
	// that the thread waiting for room (w, waiter.go) waits on the
	// object, each end of which ended tells (made once, holding one), and
	// then what it calls; lapsed that its wait timed out, so the present
	// it calls on does not wait again, on the main thread.
	token, waiting, lapsed bool
	ended                  chan struct{}
	then                   func()
	w                      waiter
	// await is l.waitOnce, bound once.
	await func()
}

// waitObject waits on the object, at most ms milliseconds, and reports
// whether it was signaled.
func (l *latency) waitObject(ms uintptr) bool {
	// SyscallN, not Call: making Call's error allocates.
	r, _, _ := syscall.SyscallN(procWaitForObject.Addr(), l.handle, ms)
	return r == waitObject0
}

// ready reports whether a present can take its token at once, waiting for
// nothing.
func (l *latency) ready() bool {
	if l.handle == 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.token && !l.waiting {
		l.token = l.waitObject(0)
	}
	// A wait that lapsed is a present that waits for nothing (take).
	return l.token || l.lapsed
}

// waitThen has a thread wait for the object and call then, on that
// thread, once it is signaled (or after latencyTimeout).
func (l *latency) waitThen(then func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.then = then
	if l.waiting {
		return
	}
	l.waiting = true
	if l.await == nil {
		l.await, l.ended = l.waitOnce, make(chan struct{}, 1)
	}
	if !l.w.wake(l.await) {
		// No thread: a goroutine waits.
		go l.waitOnce()
	}
}

// waitOnce waits for the object, and calls on what waitThen was given.
func (l *latency) waitOnce() {
	signaled := l.waitObject(latencyTimeout)
	l.mu.Lock()
	l.token = l.token || signaled
	l.lapsed = !l.token
	l.waiting = false
	then := l.then
	l.then = nil
	select {
	case l.ended <- struct{}{}:
	default: // an end no one waited for is told already
	}
	l.mu.Unlock()
	if then != nil {
		then()
	}
}

// waitEnded returns, l.mu held, once no thread waits on the object.
func (l *latency) waitEnded() {
	for l.waiting {
		l.mu.Unlock()
		<-l.ended
		l.mu.Lock()
	}
}

// take takes the token a present needs, waiting for it on the calling
// thread (a resize's frame, one waited for): at most latencyTimeout, after
// which the frame presents without one. A present whose thread's wait
// timed out already waited as long, while the window shows nowhere, and
// presents without waiting again.
func (l *latency) take() {
	if l.handle == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waitEnded()
	if !l.token && !l.lapsed {
		l.waitObject(latencyTimeout)
	}
	l.token, l.lapsed = false, false
}

// release waits for a thread waiting on the object, ends it, and closes
// the object.
func (l *latency) release() {
	if l.handle == 0 {
		return
	}
	l.mu.Lock()
	l.then = nil
	l.waitEnded()
	l.mu.Unlock()
	l.w.stop()
	procCloseHandle.Call(l.handle)
	l.handle, l.token = 0, false
}
