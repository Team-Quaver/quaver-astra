//go:build windows

package d3d11

import (
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// What frames wait for, the window manager's composition (awaitRefresh)
// and room in the swap chain (latency), is waited on by threads that stay:
// the main thread wakes one through an event, and it tells the main thread
// through post once its wait is over. A goroutine started for each wait,
// as each frame waits once or twice, had the Go scheduler wake a thread or
// two to run it and to run what it readied, each spinning a while for more
// work: some 0.1 ms of CPU a frame at 60 Hz. A thread here sleeps in the
// system's waits alone, from one frame to the next.

var (
	procCreateEvent         = kernel32.NewProc("CreateEventW")
	procSetEvent            = kernel32.NewProc("SetEvent")
	procCreateWaitableTimer = kernel32.NewProc("CreateWaitableTimerExW")
	procSetWaitableTimer    = kernel32.NewProc("SetWaitableTimer")
)

const waitInfinite = 0xFFFFFFFF

// newEvent returns a new unsignaled event, auto-reset unless manual, or 0
// when the system has none to give.
func newEvent(manual bool) uintptr {
	m := uintptr(0)
	if manual {
		m = 1
	}
	h, _, _ := syscall.SyscallN(procCreateEvent.Addr(), 0, m, 0, 0)
	return h
}

func setEvent(h uintptr)    { syscall.SyscallN(procSetEvent.Addr(), h) }
func closeHandle(h uintptr) { syscall.SyscallN(procCloseHandle.Addr(), h) }

// waitHandle waits for h at most ms milliseconds (waitInfinite for no
// bound), and reports whether it was signaled.
func waitHandle(h, ms uintptr) bool {
	r, _, _ := syscall.SyscallN(procWaitForObject.Addr(), h, ms)
	return r == waitObject0
}

// waiter is a thread that runs a function each time it is woken, until
// stopped: a goroutine locked to it, which sleeps in a wait on an event.
type waiter struct {
	mu sync.Mutex
	// t is the thread, nil until woken first or once stopped.
	t *waiterThread
}

type waiterThread struct {
	// event wakes the thread; stopped, under the waiter's mu, ends it.
	event   uintptr
	stopped bool
}

// wake has the thread run run, starting it unless it runs: run is then
// what it runs each time, until stopped. It reports whether it could, as
// it cannot when the system has no event to give.
func (w *waiter) wake(run func()) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.t == nil {
		ev := newEvent(false)
		if ev == 0 {
			return false
		}
		w.t = &waiterThread{event: ev}
		go w.loop(w.t, run)
	}
	setEvent(w.t.event)
	return true
}

func (w *waiter) loop(t *waiterThread, run func()) {
	// A goroutine that ends locked ends its thread.
	runtime.LockOSThread()
	for {
		waitHandle(t.event, waitInfinite)
		w.mu.Lock()
		stopped := t.stopped
		w.mu.Unlock()
		if stopped {
			closeHandle(t.event)
			return
		}
		run()
	}
}

// stop has the thread end once what it runs returned, not waiting for it.
func (w *waiter) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t := w.t; t != nil {
		w.t = nil
		t.stopped = true
		setEvent(t.event) // the thread closes it as it ends
	}
}

// dwmFlush is the call to DwmFlush under way, which every wait for a
// refresh shares, one that outlasted its bounds included: a window manager
// that takes its time holds one thread, not one for each frame meanwhile.
// The thread that calls it stays (flushes), woken through request, and
// signals the events of the waits, waiters, as the call returns.
var dwmFlush struct {
	sync.Mutex
	once    sync.Once
	request uintptr
	// busy says a call is under way, or asked for.
	busy    bool
	waiters []uintptr
}

// joinFlush has event signaled once DwmFlush returns, calling it unless a
// call is under way already, and reports whether it could.
func joinFlush(event uintptr) bool {
	dwmFlush.Lock()
	defer dwmFlush.Unlock()
	dwmFlush.once.Do(func() {
		if dwmFlush.request = newEvent(false); dwmFlush.request != 0 {
			go flushes()
		}
	})
	if dwmFlush.request == 0 {
		return false
	}
	dwmFlush.waiters = append(dwmFlush.waiters, event)
	if !dwmFlush.busy {
		dwmFlush.busy = true
		setEvent(dwmFlush.request)
	}
	return true
}

// leaveFlush forgets event, whose wait ended: once it returns, the thread
// calling DwmFlush signals it no more, and it can be closed.
func leaveFlush(event uintptr) {
	dwmFlush.Lock()
	defer dwmFlush.Unlock()
	if i := slices.Index(dwmFlush.waiters, event); i >= 0 {
		dwmFlush.waiters = slices.Delete(dwmFlush.waiters, i, i+1)
	}
}

// flushes calls DwmFlush each time it is asked to, and signals the waits
// for it once it returned.
func flushes() {
	runtime.LockOSThread()
	for {
		waitHandle(dwmFlush.request, waitInfinite)
		dwmFlushCall()
		dwmFlush.Lock()
		for _, ev := range dwmFlush.waiters {
			setEvent(ev)
		}
		dwmFlush.waiters = dwmFlush.waiters[:0]
		dwmFlush.busy = false
		dwmFlush.Unlock()
	}
}

// awaitComposed returns once the window manager composed, or after most.
func awaitComposed(most time.Duration) {
	ev := newEvent(false)
	if ev == 0 {
		time.Sleep(most)
		return
	}
	defer closeHandle(ev)
	if !joinFlush(ev) {
		time.Sleep(most)
		return
	}
	waitHandle(ev, uintptr(max(most.Milliseconds(), 1)))
	leaveFlush(ev)
}

// sleepFor sleeps d, with a high resolution timer where the system has
// one: Sleep's resolution is the system's tick, as much as 15.6 ms.
func sleepFor(d time.Duration) {
	const highResolution, timerAllAccess = 0x2, 0x1F0003
	t, _, _ := syscall.SyscallN(procCreateWaitableTimer.Addr(), 0, 0, highResolution, timerAllAccess)
	if t == 0 {
		time.Sleep(d)
		return
	}
	defer closeHandle(t)
	due := -int64(d / 100) // relative, in 100 ns
	if r, _, _ := syscall.SyscallN(procSetWaitableTimer.Addr(), t, uintptr(unsafe.Pointer(&due)), 0, 0, 0, 0); r == 0 {
		time.Sleep(d)
		return
	}
	waitHandle(t, waitInfinite)
}
