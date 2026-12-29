//go:build darwin && !ios

package darwin

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

const observerMainHelperEnv = "MYGO_TEST_DARWIN_OBSERVER_MAIN"

type observerTestAppHandler struct {
	platform.AppHandler
	onCall   func(string)
	theme    int
	displays int
	locale   int
	power    []string
}

func (h *observerTestAppHandler) Dispatch() {}
func (h *observerTestAppHandler) ThemeChanged() {
	h.theme++
	if h.onCall != nil {
		h.onCall("ThemeChanged")
	}
}
func (h *observerTestAppHandler) DisplaysChanged() {
	h.displays++
	if h.onCall != nil {
		h.onCall("DisplaysChanged")
	}
}
func (h *observerTestAppHandler) LocaleChanged() {
	h.locale++
	if h.onCall != nil {
		h.onCall("LocaleChanged")
	}
}
func (h *observerTestAppHandler) PowerEvent(event string) {
	h.power = append(h.power, event)
	if h.onCall != nil {
		h.onCall("PowerEvent")
	}
}

type observerTestTrayHandler struct {
	platform.TrayHandler
	onCall     func(string)
	appearance int
	visible    []bool
}

func (h *observerTestTrayHandler) AppearanceChanged() {
	h.appearance++
	if h.onCall != nil {
		h.onCall("AppearanceChanged")
	}
}
func (h *observerTestTrayHandler) VisibleChanged(vis bool) {
	h.visible = append(h.visible, vis)
	if h.onCall != nil {
		h.onCall("VisibleChanged")
	}
}

type observerTestWindowHandler struct {
	platform.WindowHandler
	onCall func(string)
	titles []string
}

func (h *observerTestWindowHandler) TitleChanged(title string) {
	h.titles = append(h.titles, title)
	if h.onCall != nil {
		h.onCall("TitleChanged")
	}
}

func pendingMainQueueLen() int {
	mainQueueMu.Lock()
	defer mainQueueMu.Unlock()
	return len(mainQueue)
}

func runOffMain(b *Backend, fn func()) {
	var wg sync.WaitGroup
	var spawn func(hold chan struct{})
	spawn = func(hold chan struct{}) {
		defer wg.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if b.IsMainThread() {
			next := make(chan struct{})
			wg.Add(1)
			go spawn(next)
			<-next
			return
		}
		withPool(fn)
		if hold != nil {
			close(hold)
		}
	}
	wg.Add(1)
	go spawn(nil)
	wg.Wait()
}

func ensureObserverClasses() {
	if !hasClass("MyGoAppDelegate") {
		registerAppDelegate()
	}
	if !hasClass("MyGoTrayTarget") {
		registerTrayTarget()
	}
	if !hasClass("MyGoWindowDelegate") {
		registerWindowClasses()
	}
}

func TestAppDelegateObserversMarshalToMainThread(t *testing.T) {
	load()
	ensureObserverClasses()

	h := &observerTestAppHandler{}
	b := New()
	b.h = h
	previous := theBackend
	theBackend = b
	delegate := alloc("MyGoAppDelegate")
	t.Cleanup(func() {
		withPool(func() {
			drainMainQueue()
			release(delegate)
		})
		theBackend = previous
	})

	runOffMain(b, func() {
		send(delegate, "preferencesChanged:", 0)
		send(delegate, "screensChanged:", 0)
		send(delegate, "localeChanged:", 0)

		sleepNote := send(class("NSNotification"), "notificationWithName:object:", uintptr(nsString("NSWorkspaceWillSleepNotification")), 0)
		send(delegate, "mygoPowerNotification:", uintptr(sleepNote))
		unknownNote := send(class("NSNotification"), "notificationWithName:object:", uintptr(nsString("NSWorkspaceScreensDidSleepNotification")), 0)
		send(delegate, "mygoPowerNotification:", uintptr(unknownNote))

		send(delegate, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("effectiveAppearance")), 0, 0, 0)
		send(delegate, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("otherKey")), 0, 0, 0)
	})

	if h.theme != 0 || h.displays != 0 || h.locale != 0 || len(h.power) != 0 {
		t.Fatalf("callbacks ran off the main thread: theme=%d displays=%d locale=%d power=%v", h.theme, h.displays, h.locale, h.power)
	}
	if got := pendingMainQueueLen(); got != 5 {
		t.Fatalf("pending mainQueue items = %d, want 5", got)
	}

	withPool(drainMainQueue)

	if h.theme != 2 {
		t.Errorf("ThemeChanged count = %d, want 2", h.theme)
	}
	if h.displays != 1 {
		t.Errorf("DisplaysChanged count = %d, want 1", h.displays)
	}
	if h.locale != 1 {
		t.Errorf("LocaleChanged count = %d, want 1", h.locale)
	}
	if !slices.Equal(h.power, []string{"suspend"}) {
		t.Errorf("PowerEvent = %v, want [suspend]", h.power)
	}
	if got := pendingMainQueueLen(); got != 0 {
		t.Errorf("pending mainQueue items after drain = %d, want 0", got)
	}
}

func TestTrayAndWindowKVOMarshalToMainThread(t *testing.T) {
	load()
	ensureObserverClasses()

	b := New()
	previous := theBackend
	theBackend = b
	trayObs := alloc("MyGoTrayTarget")
	winDel := alloc("MyGoWindowDelegate")
	buttonObj := alloc("NSObject")
	itemObj := alloc("NSObject")
	t.Cleanup(func() {
		withPool(func() {
			drainMainQueue()
			release(buttonObj)
			release(itemObj)
			release(trayObs)
			release(winDel)
		})
		theBackend = previous
	})

	th := &observerTestTrayHandler{}
	tr := &tray{b: b, h: th, dark: true, visible: true}
	b.trays[buttonObj] = tr
	b.trayItems[itemObj] = tr

	wh := &observerTestWindowHandler{}
	b.byDelegate[winDel] = &window{b: b, h: wh}

	runOffMain(b, func() {
		send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("effectiveAppearance")), uintptr(buttonObj), 0, 0)
		send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("visible")), uintptr(itemObj), 0, 0)
		send(winDel, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("title")), 0, 0, 0)
	})

	if th.appearance != 0 || len(th.visible) != 0 || len(wh.titles) != 0 {
		t.Fatalf("KVO callbacks ran off the main thread: appearance=%d visible=%v titles=%v", th.appearance, th.visible, wh.titles)
	}
	if got := pendingMainQueueLen(); got != 3 {
		t.Fatalf("pending mainQueue items = %d, want 3", got)
	}

	withPool(drainMainQueue)

	if th.appearance != 1 {
		t.Errorf("AppearanceChanged count = %d, want 1", th.appearance)
	}
	if !slices.Equal(th.visible, []bool{false}) {
		t.Errorf("VisibleChanged = %v, want [false]", th.visible)
	}
	if !slices.Equal(wh.titles, []string{""}) {
		t.Errorf("TitleChanged = %v, want [\"\"]", wh.titles)
	}
}

// TestKVODiscardsDestroyedObjectsWithoutAddressReuse verifies that retaining
// self and object across the async main-thread handoff prevents freed window
// delegates, tray objects, or download objects from having their addresses
// reused and receiving stale KVO callbacks.
func TestKVODiscardsDestroyedObjectsWithoutAddressReuse(t *testing.T) {
	load()
	ensureObserverClasses()

	b := New()
	previous := theBackend
	theBackend = b
	trayObs := alloc("MyGoTrayTarget")
	t.Cleanup(func() {
		withPool(func() {
			drainMainQueue()
			release(trayObs)
		})
		theBackend = previous
	})

	const (
		iterations = 10
		allocChurn = 64
	)

	for iter := range iterations {
		// 1. Destroyed window delegate (self) and download object (object).
		oldDel := alloc("MyGoWindowDelegate")
		oldObj := alloc("NSObject")
		oldWinH := &observerTestWindowHandler{}
		b.byDelegate[oldDel] = &window{b: b, h: oldWinH}

		runOffMain(b, func() {
			send(oldDel, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("title")), uintptr(oldObj), 0, 0)
		})

		// Simulate closing the window and releasing its delegate and observed
		// object before the queued KVO callback runs on the main thread.
		delete(b.byDelegate, oldDel)
		release(oldDel)
		release(oldObj)

		newWinH := &observerTestWindowHandler{}
		newDels := make([]id, allocChurn)
		newObjs := make([]id, allocChurn)
		for i := range allocChurn {
			d := alloc("MyGoWindowDelegate")
			if d == oldDel {
				t.Fatalf("iter %d: new window delegate reused address %#x while KVO was queued", iter, oldDel)
			}
			newDels[i] = d
			b.byDelegate[d] = &window{b: b, h: newWinH}

			o := alloc("NSObject")
			if o == oldObj {
				t.Fatalf("iter %d: new NSObject reused address %#x while KVO was queued", iter, oldObj)
			}
			newObjs[i] = o
		}

		// 2. Destroyed tray button and status item (object).
		oldButton := alloc("NSObject")
		oldItem := alloc("NSObject")
		oldTrayH := &observerTestTrayHandler{}
		oldTray := &tray{b: b, h: oldTrayH, dark: true, visible: true}
		b.trays[oldButton] = oldTray
		b.trayItems[oldItem] = oldTray

		runOffMain(b, func() {
			send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("effectiveAppearance")), uintptr(oldButton), 0, 0)
			send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("visible")), uintptr(oldItem), 0, 0)
		})

		delete(b.trays, oldButton)
		delete(b.trayItems, oldItem)
		release(oldButton)
		release(oldItem)

		newTrayH := &observerTestTrayHandler{}
		newTray := &tray{b: b, h: newTrayH, dark: true, visible: true}
		newTrayObjs := make([]id, allocChurn)
		for i := range allocChurn {
			o := alloc("NSObject")
			if o == oldButton || o == oldItem {
				t.Fatalf("iter %d: new tray object reused address %#x while KVO was queued", iter, o)
			}
			newTrayObjs[i] = o
			b.trays[o] = newTray
			b.trayItems[o] = newTray
		}

		withPool(drainMainQueue)

		if len(oldWinH.titles) != 0 || len(newWinH.titles) != 0 {
			t.Fatalf("iter %d: stale window KVO delivered (old=%v new=%v)", iter, oldWinH.titles, newWinH.titles)
		}
		if oldTrayH.appearance != 0 || len(oldTrayH.visible) != 0 || newTrayH.appearance != 0 || len(newTrayH.visible) != 0 {
			t.Fatalf("iter %d: stale tray KVO delivered (old=%d/%v new=%d/%v)", iter, oldTrayH.appearance, oldTrayH.visible, newTrayH.appearance, newTrayH.visible)
		}

		for _, d := range newDels {
			delete(b.byDelegate, d)
			release(d)
		}
		for _, o := range newObjs {
			release(o)
		}
		for _, o := range newTrayObjs {
			delete(b.trays, o)
			delete(b.trayItems, o)
			release(o)
		}
	}
}

// TestObserversDeliverOnMainRunLoop runs a helper process on the real process
// main OS thread with a CFRunLoop dispatch source and verifies that off-main
// observer invocations actually execute their handlers on the main OS thread.
func TestObserversDeliverOnMainRunLoop(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), observerMainHelperEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("main-thread observer helper failed: %v\n%s", err, out)
	}
}

func runObserverMainThreadHelper() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	load()
	ensureObserverClasses()

	b := New()
	if !b.IsMainThread() {
		return fmt.Errorf("helper must run on the process main OS thread")
	}

	var cfRunLoopRunInMode func(mode uintptr, seconds float64, returnAfterSourceHandled bool) int32
	var cfRunLoopStop func(rl uintptr)
	purego.RegisterLibFunc(&cfRunLoopRunInMode, libCF, "CFRunLoopRunInMode")
	purego.RegisterLibFunc(&cfRunLoopStop, libCF, "CFRunLoopStop")
	p, err := purego.Dlsym(libCF, "kCFRunLoopDefaultMode")
	if err != nil {
		return err
	}
	kCFRunLoopDefaultMode := **(**uintptr)(unsafe.Pointer(&p))

	const wantOffMainCallbacks = 8
	var (
		delivered  int
		offMainErr error
	)
	checkMain := func(name string) {
		if !b.IsMainThread() && offMainErr == nil {
			offMainErr = fmt.Errorf("%s executed off the main OS thread", name)
		}
		delivered++
		if delivered >= wantOffMainCallbacks {
			cfRunLoopStop(b.mainLoop)
		}
	}

	ah := &observerTestAppHandler{onCall: checkMain}
	th := &observerTestTrayHandler{onCall: checkMain}
	wh := &observerTestWindowHandler{onCall: checkMain}

	b.h = ah
	theBackend = b

	b.mainLoop = cfRunLoopGetMain()
	var ctx [10]uintptr
	ctx[9] = dispatchCallback
	b.source = cfRunLoopSourceCreate(0, 0, unsafe.Pointer(&ctx[0]))
	cfRunLoopAddSource(b.mainLoop, b.source, kCFRunLoopCommonModes)

	delegate := alloc("MyGoAppDelegate")
	trayObs := alloc("MyGoTrayTarget")
	winDel := alloc("MyGoWindowDelegate")
	buttonObj := alloc("NSObject")
	itemObj := alloc("NSObject")
	defer withPool(func() {
		release(buttonObj)
		release(itemObj)
		release(winDel)
		release(trayObs)
		release(delegate)
	})

	tr := &tray{b: b, h: th, dark: true, visible: true}
	b.trays[buttonObj] = tr
	b.trayItems[itemObj] = tr
	b.byDelegate[winDel] = &window{b: b, h: wh}

	// Trigger every observer from a non-main OS thread and let the main
	// CFRunLoop source wake up and execute the handlers on the main thread.
	done := make(chan struct{})
	go func() {
		defer close(done)
		runOffMain(b, func() {
			send(delegate, "preferencesChanged:", 0)
			send(delegate, "screensChanged:", 0)
			send(delegate, "localeChanged:", 0)
			sleepNote := send(class("NSNotification"), "notificationWithName:object:", uintptr(nsString("NSWorkspaceWillSleepNotification")), 0)
			send(delegate, "mygoPowerNotification:", uintptr(sleepNote))
			send(delegate, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("effectiveAppearance")), 0, 0, 0)
			send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("effectiveAppearance")), uintptr(buttonObj), 0, 0)
			send(trayObs, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("visible")), uintptr(itemObj), 0, 0)
			send(winDel, "observeValueForKeyPath:ofObject:change:context:", uintptr(nsString("title")), 0, 0, 0)
		})
	}()

	cfRunLoopRunInMode(kCFRunLoopDefaultMode, 5, false)
	<-done

	if offMainErr != nil {
		return offMainErr
	}
	if delivered != wantOffMainCallbacks {
		return fmt.Errorf("delivered %d callbacks on main run loop, want %d", delivered, wantOffMainCallbacks)
	}
	if ah.theme != 2 || ah.displays != 1 || ah.locale != 1 || !slices.Equal(ah.power, []string{"suspend"}) {
		return fmt.Errorf("unexpected app handler counts: theme=%d displays=%d locale=%d power=%v", ah.theme, ah.displays, ah.locale, ah.power)
	}
	if th.appearance != 1 || !slices.Equal(th.visible, []bool{false}) {
		return fmt.Errorf("unexpected tray handler counts: appearance=%d visible=%v", th.appearance, th.visible)
	}
	if !slices.Equal(wh.titles, []string{""}) {
		return fmt.Errorf("unexpected window handler titles: %v", wh.titles)
	}

	// Verify that calling an observer already on the main OS thread runs
	// synchronously without queueing onto mainQueue.
	ah.onCall = nil
	withPool(func() {
		send(delegate, "preferencesChanged:", 0)
	})
	if ah.theme != 3 {
		return fmt.Errorf("main-thread preferencesChanged: theme=%d, want 3 (synchronous)", ah.theme)
	}
	if got := pendingMainQueueLen(); got != 0 {
		return fmt.Errorf("main-thread preferencesChanged: queued %d items, want 0", got)
	}
	return nil
}
