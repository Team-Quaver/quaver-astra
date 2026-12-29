//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func stubPostAppMessage(t *testing.T, fn func(hwnd uintptr, m uint32, w, l uintptr)) {
	t.Helper()
	prev := postAppMessage
	postAppMessage = fn
	t.Cleanup(func() { postAppMessage = prev })
}

func newExitingTestApp(t *testing.T) uintptr {
	t.Helper()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	app := createWindow(0, appClass, "", wsOverlapped, 0, 0, 0, 0, 0)
	if app == 0 {
		t.Fatal("cannot create the application window")
	}
	t.Cleanup(func() {
		if r, _, _ := procIsWindow.Call(app); r != 0 {
			procDestroyWindow.Call(app)
		}
	})
	return app
}

// Exiting destroys the windows of MyGo's classes, and with the hidden
// application window the windows others made its children, as an input
// method's helper window, so none of them is left for ExitProcess (#1896).
func TestExitingDestroysWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	app := createWindow(0, appClass, "", wsOverlapped, 0, 0, 0, 0, 0)
	win := createWindow(0, windowClass, "", wsOverlapped, 0, 0, 100, 100, 0)
	child := createWindow(0, "STATIC", "", wsChild, 0, 0, 0, 0, app)
	other := createWindow(0, "STATIC", "", wsOverlapped, 0, 0, 0, 0, 0)
	if app == 0 || win == 0 || child == 0 || other == 0 {
		t.Fatal("cannot create the windows")
	}
	defer procDestroyWindow.Call(other)
	b := &Backend{appHwnd: app}
	b.Exiting()
	for _, w := range []struct {
		name string
		hwnd uintptr
	}{{"application window", app}, {"MyGoWindow", win}, {"application window's child", child}} {
		if r, _, _ := procIsWindow.Call(w.hwnd); r != 0 {
			t.Errorf("the %s is still there", w.name)
		}
	}
	if r, _, _ := procIsWindow.Call(other); r == 0 {
		t.Error("a window of another class was destroyed")
	}
	if b.appHwnd != 0 {
		t.Error("appHwnd is still set")
	}
	b.Exiting() // once only
}

// TestExitingDestroysTrays verifies that Exiting removes active tray icons
// while appHwnd is still alive, sends NIM_DELETE exactly once per added icon
// (never NIM_MODIFY), frees owned custom icons and balloon icons once without
// freeing shared temporary LoadIconW handles, and clears Backend.trays and
// Backend.notifications.
func TestExitingDestroysTrays(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	app := newExitingTestApp(t)
	var validWndOnDelete []bool
	calls := stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
		r, _, _ := procIsWindow.Call(d.Wnd)
		validWndOnDelete = append(validWndOnDelete, d.Wnd == app && r != 0)
		return true, nil
	})
	freed := stubDestroyIcon(t)

	b := &Backend{
		appHwnd:       app,
		trays:         map[uint32]*tray{},
		notifications: map[string]*notification{},
	}

	const (
		addedIcon      uintptr = 0x1001
		addedBalloon   uintptr = 0x5001
		hiddenIcon     uintptr = 0x1002
		unaddedIcon    uintptr = 0x1003
		tempShared     uintptr = 0x7777
		tempBalloon    uintptr = 0x5002
		preGoneIcon    uintptr = 0x1004
		preGoneBalloon uintptr = 0x5003
	)

	now := time.Now()
	addedTray := &tray{
		b: b, id: 1, icon: addedIcon, added: true,
		notification: "n-persist", balloon: addedBalloon, shownAt: now,
	}
	hiddenTray := &tray{
		b: b, id: 2, icon: hiddenIcon, hidden: true, added: false,
	}
	unaddedTray := &tray{
		b: b, id: 3, icon: unaddedIcon, added: false,
	}
	tempTray := &tray{
		b: b, id: 4, icon: tempShared, added: true, temporary: true,
		notification: "n-temp", balloon: tempBalloon, shownAt: now,
	}
	alreadyDestroyed := &tray{
		b: b, id: 5, icon: preGoneIcon, added: true,
		notification: "n-gone", balloon: preGoneBalloon, shownAt: now,
	}

	for _, tr := range []*tray{addedTray, hiddenTray, unaddedTray, tempTray, alreadyDestroyed} {
		b.trays[tr.id] = tr
	}
	b.notifications["n-persist"] = &notification{tray: addedTray}
	b.notifications["n-temp"] = &notification{tray: tempTray}
	b.notifications["n-gone"] = &notification{tray: alreadyDestroyed}

	// Destroy one tray beforehand so Exiting sees a mix including an
	// already-destroyed tray.
	alreadyDestroyed.Destroy()
	beforeCalls := len(*calls)
	beforeFreed := len(*freed)
	beforeValid := len(validWndOnDelete)

	b.Exiting()

	exitCalls := (*calls)[beforeCalls:]
	exitValid := validWndOnDelete[beforeValid:]
	var deletedIDs []uint32
	for i, c := range exitCalls {
		if c.msg != nimDelete {
			t.Errorf("Exiting sent notifyIcon msg %d for tray %d, want only NIM_DELETE", c.msg, c.data.ID)
		}
		if !exitValid[i] {
			t.Errorf("NIM_DELETE for tray %d saw invalid or destroyed appHwnd %#x (want live %#x)", c.data.ID, c.data.Wnd, app)
		}
		deletedIDs = append(deletedIDs, c.data.ID)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []uint32{addedTray.id, tempTray.id}) {
		t.Fatalf("Exiting deleted tray IDs = %v, want [%d %d]", deletedIDs, addedTray.id, tempTray.id)
	}

	exitFreed := slices.Clone((*freed)[beforeFreed:])
	slices.Sort(exitFreed)
	wantFreed := []uintptr{addedIcon, hiddenIcon, unaddedIcon, addedBalloon, tempBalloon}
	slices.Sort(wantFreed)
	if !slices.Equal(exitFreed, wantFreed) {
		t.Fatalf("Exiting freed icons = %#x, want %#x", exitFreed, wantFreed)
	}
	if slices.Contains(exitFreed, tempShared) {
		t.Fatalf("Exiting freed shared LoadIconW handle %#x", tempShared)
	}
	if tempTray.icon != tempShared {
		t.Errorf("tempTray.icon = %#x, want untouched shared handle %#x", tempTray.icon, tempShared)
	}

	for _, tr := range []*tray{addedTray, hiddenTray, unaddedTray, tempTray} {
		if tr.added || tr.balloon != 0 || tr.notification != "" || !tr.shownAt.IsZero() {
			t.Errorf("tray %d left stale state: added=%v balloon=%#x notification=%q shownAt=%v",
				tr.id, tr.added, tr.balloon, tr.notification, tr.shownAt)
		}
		if !tr.temporary && tr.icon != 0 {
			t.Errorf("persistent tray %d kept icon %#x", tr.id, tr.icon)
		}
	}
	if len(b.trays) != 0 || len(b.notifications) != 0 {
		t.Fatalf("Exiting left state: trays=%d notifications=%d", len(b.trays), len(b.notifications))
	}
	if b.appHwnd != 0 {
		t.Error("appHwnd is still set")
	}
	if r, _, _ := procIsWindow.Call(app); r != 0 {
		t.Error("application window is still alive")
	}
}

// TestExitingTrayDeleteFailureCleansLocalState verifies that a failing
// Shell_NotifyIconW(NIM_DELETE) during Exiting still releases all local tray
// and notification resources and clears Backend.trays and Backend.notifications.
func TestExitingTrayDeleteFailureCleansLocalState(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	app := newExitingTestApp(t)
	var sawLiveWnd int
	calls := stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
		if msg == nimDelete && d.Wnd == app {
			if r, _, _ := procIsWindow.Call(d.Wnd); r != 0 {
				sawLiveWnd++
			}
		}
		return false, errors.New("shell unavailable")
	})
	freed := stubDestroyIcon(t)

	b := &Backend{
		appHwnd:       app,
		trays:         map[uint32]*tray{},
		notifications: map[string]*notification{},
	}

	const (
		persistIcon    uintptr = 0x2001
		persistBalloon uintptr = 0x6001
		tempShared     uintptr = 0x7778
		tempBalloon    uintptr = 0x6002
	)

	now := time.Now()
	persist := &tray{
		b: b, id: 1, icon: persistIcon, added: true,
		notification: "fail-p", balloon: persistBalloon, shownAt: now,
	}
	temp := &tray{
		b: b, id: 2, icon: tempShared, added: true, temporary: true,
		notification: "fail-t", balloon: tempBalloon, shownAt: now,
	}
	b.trays[persist.id] = persist
	b.trays[temp.id] = temp
	b.notifications["fail-p"] = &notification{tray: persist}
	b.notifications["fail-t"] = &notification{tray: temp}

	b.Exiting()

	if len(*calls) != 2 || sawLiveWnd != 2 {
		t.Fatalf("NIM_DELETE attempts = %d (live appHwnd = %d), want 2 and 2", len(*calls), sawLiveWnd)
	}
	for _, c := range *calls {
		if c.msg != nimDelete {
			t.Errorf("unexpected notifyIcon msg %d, want NIM_DELETE", c.msg)
		}
	}

	gotFreed := slices.Clone(*freed)
	slices.Sort(gotFreed)
	wantFreed := []uintptr{persistIcon, persistBalloon, tempBalloon}
	slices.Sort(wantFreed)
	if !slices.Equal(gotFreed, wantFreed) {
		t.Fatalf("freed icons = %#x, want %#x (must not free shared %#x)", gotFreed, wantFreed, tempShared)
	}
	if persist.added || persist.icon != 0 || persist.balloon != 0 || persist.notification != "" || !persist.shownAt.IsZero() {
		t.Fatalf("persistent tray left stale state: %+v", persist)
	}
	if temp.added || temp.icon != tempShared || temp.balloon != 0 || temp.notification != "" || !temp.shownAt.IsZero() {
		t.Fatalf("temporary tray left stale state: %+v", temp)
	}
	if len(b.trays) != 0 || len(b.notifications) != 0 {
		t.Fatalf("Exiting left state after NIM_DELETE failure: trays=%d notifications=%d", len(b.trays), len(b.notifications))
	}
	if b.appHwnd != 0 {
		t.Error("appHwnd is still set")
	}
	if r, _, _ := procIsWindow.Call(app); r != 0 {
		t.Error("application window is still alive")
	}
}

// TestExitingRepeatAndWrongThreadNoSideEffects checks that calling Exiting on
// a non-owning thread has zero side effects (preserving trays, notifications,
// posting, and appHwnd), and that repeating Exiting after it succeeds on the
// owning thread is a no-op.
func TestExitingRepeatAndWrongThreadNoSideEffects(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ownerTID := currentThreadID()

	app := newExitingTestApp(t)
	calls := stubNotifyIcon(t, nil)
	freed := stubDestroyIcon(t)
	var posted atomic.Int32
	stubPostAppMessage(t, func(hwnd uintptr, _ uint32, _, _ uintptr) {
		if hwnd == app {
			posted.Add(1)
		}
	})

	b := &Backend{
		appHwnd:       app,
		trays:         map[uint32]*tray{},
		notifications: map[string]*notification{},
	}
	const (
		iconHandle    uintptr = 0x3001
		balloonHandle uintptr = 0x7001
	)
	tr := &tray{
		b: b, id: 1, icon: iconHandle, added: true,
		notification: "stay", balloon: balloonHandle, shownAt: time.Now(),
	}
	b.trays[tr.id] = tr
	b.notifications["stay"] = &notification{tray: tr}

	// Wrong-thread Exiting must do nothing.
	otherTIDCh := make(chan uint32, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		tid := currentThreadID()
		b.Exiting()
		otherTIDCh <- tid
	}()
	if otherTID := <-otherTIDCh; otherTID == ownerTID {
		t.Fatalf("wrong-thread goroutine unexpectedly ran on owner thread %d", ownerTID)
	}
	if len(*calls) != 0 || len(*freed) != 0 {
		t.Fatalf("wrong-thread Exiting touched tray resources: calls=%d freed=%d", len(*calls), len(*freed))
	}
	if b.exiting || b.postClosed || b.appHwnd != app {
		t.Fatalf("wrong-thread Exiting mutated backend state: exiting=%v postClosed=%v appHwnd=%#x",
			b.exiting, b.postClosed, b.appHwnd)
	}
	if r, _, _ := procIsWindow.Call(app); r == 0 {
		t.Fatal("wrong-thread Exiting destroyed appHwnd")
	}
	if len(b.trays) != 1 || len(b.notifications) != 1 || !tr.added || tr.icon != iconHandle || tr.balloon != balloonHandle {
		t.Fatalf("wrong-thread Exiting mutated tray/notification state: trays=%d notifications=%d tray=%+v",
			len(b.trays), len(b.notifications), tr)
	}
	// Background posting must still work after wrong-thread Exiting.
	b.Wake()
	if posted.Load() != 1 {
		t.Fatalf("Wake after wrong-thread Exiting posted %d times, want 1", posted.Load())
	}

	// Owning-thread Exiting performs full cleanup once.
	b.Exiting()
	afterCalls, afterFreed := len(*calls), len(*freed)
	if afterCalls != 1 || afterFreed != 2 {
		t.Fatalf("first Exiting calls=%d freed=%d, want 1 and 2", afterCalls, afterFreed)
	}

	// Repeat Exiting on owning thread and wrong thread must be a no-op.
	b.Exiting()
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		b.Exiting()
		close(done)
	}()
	<-done
	if len(*calls) != afterCalls || len(*freed) != afterFreed {
		t.Fatalf("repeat Exiting had side effects: calls %d->%d freed %d->%d",
			afterCalls, len(*calls), afterFreed, len(*freed))
	}
}

// TestExitingStopsBackgroundPosts verifies both deterministic in-flight
// interleaving (Exiting waits for an active PostMessageW to finish before
// destroying appHwnd, and drops all subsequent posts) and high-contention
// concurrent post/Signal/Wake/postApp calls across Exiting without deadlocks
// or PostMessageW calls on a destroyed appHwnd.
func TestExitingStopsBackgroundPosts(t *testing.T) {
	for _, tc := range []struct {
		name string
		send func(b *Backend)
	}{
		{"post", func(b *Backend) { b.post(func() {}) }},
		{"Signal", func(b *Backend) { b.Signal() }},
		{"Wake", func(b *Backend) { b.Wake() }},
		{"postApp", func(b *Backend) { b.postApp(wmAppNetwork, 0, 0) }},
	} {
		t.Run("inflight/"+tc.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			app := newExitingTestApp(t)
			b := &Backend{appHwnd: app}

			enteredPost := make(chan struct{})
			releasePost := make(chan struct{})
			var postCalls atomic.Int32
			errCh := make(chan error, 4)

			stubPostAppMessage(t, func(hwnd uintptr, m uint32, w, l uintptr) {
				n := postCalls.Add(1)
				if n == 1 {
					close(enteredPost)
					<-releasePost
				}
				if hwnd != app {
					errCh <- fmt.Errorf("postAppMessage saw hwnd=%#x, want %#x", hwnd, app)
				}
				if r, _, _ := procIsWindow.Call(hwnd); r == 0 {
					errCh <- fmt.Errorf("postAppMessage(%s) saw destroyed appHwnd %#x", tc.name, hwnd)
				}
				// Exercise real Win32 PostMessageW while appHwnd is guaranteed alive.
				postMessage(hwnd, m, w, l)
			})

			senderDone := make(chan struct{})
			go func() {
				defer close(senderDone)
				tc.send(b)
			}()
			<-enteredPost

			exitingDone := make(chan struct{})
			helperDone := make(chan struct{})
			go func() {
				defer close(helperDone)
				// Wait until Exiting enters b.postMu.Lock(), which causes
				// TryRLock to return false without sleeping.
				for b.postMu.TryRLock() {
					b.postMu.RUnlock()
					select {
					case <-exitingDone:
						errCh <- errors.New("Exiting returned without waiting for in-flight PostMessageW")
						close(releasePost)
						return
					default:
						runtime.Gosched()
					}
				}
				if r, _, _ := procIsWindow.Call(app); r == 0 {
					errCh <- errors.New("appHwnd was destroyed while PostMessageW was in flight")
				}
				close(releasePost)
			}()

			b.Exiting()
			close(exitingDone)
			<-senderDone
			<-helperDone

			close(errCh)
			for err := range errCh {
				t.Error(err)
			}
			if got := postCalls.Load(); got != 1 {
				t.Fatalf("in-flight postCalls = %d, want 1", got)
			}

			// All subsequent background posts must be dropped silently.
			b.signaled.Store(false)
			b.post(func() {})
			b.Signal()
			b.Wake()
			if b.postApp(wmAppNetwork, 0, 0) {
				t.Error("postApp returned true after Exiting")
			}
			if got := postCalls.Load(); got != 1 {
				t.Fatalf("postCalls after Exiting = %d, want 1", got)
			}
			b.postedMu.Lock()
			queued := len(b.posted)
			b.postedMu.Unlock()
			if queued != 0 {
				t.Fatalf("b.posted has %d queued funcs after Exiting, want 0", queued)
			}
		})
	}

	t.Run("concurrent", func(t *testing.T) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		app := newExitingTestApp(t)
		b := &Backend{
			appHwnd:       app,
			trays:         map[uint32]*tray{},
			notifications: map[string]*notification{},
		}
		b.trays[1] = &tray{b: b, id: 1, added: true}

		var (
			inFlight       atomic.Int32
			afterPostClose atomic.Bool
			postErrors     atomic.Int32
			trayErr        atomic.Bool
		)
		stubNotifyIcon(t, func(msg uint32, d *notifyIconData) (bool, error) {
			// notifyIcon runs in Exiting right after postClosed is locked in
			// and before DestroyWindow: zero postAppMessage calls may be
			// active or start from this point on.
			if inFlight.Load() != 0 {
				trayErr.Store(true)
			}
			afterPostClose.Store(true)
			if msg != nimDelete || d.Wnd != app {
				trayErr.Store(true)
			}
			if r, _, _ := procIsWindow.Call(d.Wnd); r == 0 {
				trayErr.Store(true)
			}
			return true, nil
		})
		stubPostAppMessage(t, func(hwnd uintptr, _ uint32, _, _ uintptr) {
			inFlight.Add(1)
			defer inFlight.Add(-1)
			if afterPostClose.Load() || hwnd != app {
				postErrors.Add(1)
				return
			}
			if r, _, _ := procIsWindow.Call(hwnd); r == 0 {
				postErrors.Add(1)
			}
		})

		const warmup = 50
		var (
			wg           sync.WaitGroup
			readyWG      sync.WaitGroup
			exitReturned atomic.Bool
		)
		workers := []func(beforeExit bool){
			func(beforeExit bool) {
				b.post(func() {})
				if beforeExit {
					b.postedMu.Lock()
					b.posted = nil
					b.postedMu.Unlock()
				}
			},
			func(bool) {
				b.signaled.Store(false)
				b.Signal()
			},
			func(bool) { b.Wake() },
			func(bool) { b.postApp(wmAppNetwork, 0, 0) },
		}
		readyWG.Add(len(workers))
		for _, work := range workers {
			wg.Go(func() {
				for range warmup {
					work(true)
				}
				readyWG.Done()
				for !exitReturned.Load() {
					work(false)
					runtime.Gosched()
				}
				for range warmup {
					work(false)
				}
			})
		}

		// Wait until every worker has actively hammered posts, then exit.
		readyWG.Wait()
		b.Exiting()
		exitReturned.Store(true)
		wg.Wait()

		if trayErr.Load() {
			t.Error("Exiting ran tray cleanup while postAppMessage was still active or with invalid appHwnd")
		}
		if n := postErrors.Load(); n != 0 {
			t.Errorf("%d postAppMessage calls ran after Exiting closed posting or on a destroyed appHwnd", n)
		}
		if !afterPostClose.Load() {
			t.Error("Exiting did not run tray cleanup")
		}
		// One final post after all workers joined must also leave b.posted empty.
		b.post(func() {})
		b.postedMu.Lock()
		queued := len(b.posted)
		b.postedMu.Unlock()
		if queued != 0 {
			t.Errorf("b.posted has %d queued funcs after Exiting, want 0", queued)
		}
	})
}

type sessionRecorder struct {
	platform.AppHandler
	terminated bool
}

func (h *sessionRecorder) Terminating() { h.terminated = true }

func TestEndSessionCloseApp(t *testing.T) {
	// WM_QUIT belongs to this thread. Consume it before the next case.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var m msg
	takeQuit := func() bool {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, wmQuit, wmQuit, pmRemove)
		return r != 0 && m.Message == wmQuit
	}
	takeQuit() // create the thread's message queue
	check := func(confirmed, flags uintptr, wantQuit bool) {
		t.Helper()
		h := &sessionRecorder{}
		b := Backend{h: h}
		b.appMessage(wmEndSession, confirmed, flags)
		if got := takeQuit(); got != wantQuit {
			t.Errorf("WM_QUIT = %v, want %v", got, wantQuit)
		}
		if want := confirmed != 0; h.terminated != want {
			t.Errorf("Terminating called = %v, want %v", h.terminated, want)
		}
	}
	check(0, endSessionCloseApp, false) // canceled
	check(1, 0, false)                  // shutdown
	check(1, 0x80000000, false)         // logoff
	check(1, endSessionCloseApp, true)
	check(1, endSessionCloseApp|0x40000000, true) // also critical
}
