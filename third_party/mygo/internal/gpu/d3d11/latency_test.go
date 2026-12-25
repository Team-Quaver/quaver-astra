//go:build windows

package d3d11

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/wait"
)

var (
	procCreateSemaphore  = kernel32.NewProc("CreateSemaphoreW")
	procReleaseSemaphore = kernel32.NewProc("ReleaseSemaphore")
)

// TestFrameLatencyTokens checks the frame latency object's tokens, with a
// semaphore standing in for DXGI's: a present is ready when the object is
// signaled, holding its token until a present takes it; otherwise a
// goroutine waits for it and calls on; a present drawn at once waits for
// that goroutine; and each present takes one, so the count stays the
// frames the screen can take.
func TestFrameLatencyTokens(t *testing.T) {
	h, _, err := procCreateSemaphore.Call(0, 0, 8, 0)
	if h == 0 {
		t.Fatal(err)
	}
	l := latency{handle: h}
	defer l.release()
	signal := func() { procReleaseSemaphore.Call(h, 1, 0) }

	if l.ready() {
		t.Fatal("ready before the screen took a frame")
	}
	woke := make(chan struct{}, 2)
	l.waitThen(func() { woke <- struct{}{} })
	l.waitThen(func() { woke <- struct{}{} }) // the same wait
	if l.ready() {
		t.Fatal("ready while waiting")
	}
	signal()
	wait.For(t, "the wait's end", woke)
	if len(woke) != 0 {
		t.Fatal("one wait called on twice")
	}
	if !l.ready() || !l.ready() {
		t.Fatal("not ready with the token")
	}
	// A present takes it: the next is not ready.
	l.take()
	if l.ready() {
		t.Fatal("ready after a present took the token")
	}
	// A present drawn at once waits for the goroutine waiting.
	l.waitThen(nil)
	go signal()
	l.take()
	if l.token || l.waiting {
		t.Fatalf("after a present drawn at once: token %v, waiting %v", l.token, l.waiting)
	}
	// Signaled when asked: ready at once, with no goroutine.
	signal()
	if !l.ready() || l.waiting {
		t.Fatal("not ready at once when signaled")
	}
	l.take()
	// Every success taken: the count is back to none.
	if l.waitObject(0) {
		t.Fatal("the object's count drifted")
	}
}

// TestLapsedWaitPresentsAtOnce checks that a present whose goroutine's
// wait on the object timed out, as it does while the window shows
// nowhere, takes no token and does not wait for one again on the main
// thread, which would stall it a whole timeout more for each such frame.
// The object, signaled before the present, tells whether it waited: a wait
// takes the object's count, which stays for none.
func TestLapsedWaitPresentsAtOnce(t *testing.T) {
	defer func(ms uintptr) { latencyTimeout = ms }(latencyTimeout)
	latencyTimeout = 20
	h, _, err := procCreateSemaphore.Call(0, 0, 8, 0)
	if h == 0 {
		t.Fatal(err)
	}
	l := latency{handle: h}
	defer l.release()

	woke := make(chan struct{}, 1)
	l.waitThen(func() { woke <- struct{}{} })
	wait.For(t, "the wait's timeout", woke)
	procReleaseSemaphore.Call(h, 1, 0)
	l.take()
	if l.token || l.lapsed {
		t.Fatalf("after the present: token %v, lapsed %v", l.token, l.lapsed)
	}
	if !l.waitObject(0) {
		t.Fatal("the present waited on the object again after a lapsed wait")
	}
	// The next present that the screen has room for takes its token as
	// before.
	procReleaseSemaphore.Call(h, 1, 0)
	if !l.ready() {
		t.Fatal("not ready when signaled")
	}
	l.take()
	if l.waitObject(0) {
		t.Fatal("the object's count drifted")
	}
}

// TestUnchangedFrameWaitsForRefresh checks that a frame that changes
// nothing, and so presents nothing, still has the next wait for the
// display (Ready), until the refresh it waits for comes: an animation
// whose frames move less than a pixel keeps the display's pace rather
// than draw as fast as the main thread can (#608).
func TestUnchangedFrameWaitsForRefresh(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	refresh := make(chan struct{})
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	awaitRefresh = func(_, _ time.Duration) { <-refresh }

	s := gputest.NewChanging(1).Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	if r.ctx1 == 0 {
		t.Skip("no Direct3D 11.1")
	}
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	r.cost.estimate = time.Hour // frames that go through the frame latency object
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	for r.pending {
		wait.For(t, "the first frame's present", posted)() // once the screen has room
	}
	if !r.Ready(func() {}) {
		t.Fatal("not ready after a frame presented")
	}
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	if r.redrew != redrewNothing {
		t.Fatal("the same scene drew again")
	}
	woke := make(chan struct{}, 2)
	if r.Ready(func() { woke <- struct{}{} }) {
		t.Fatal("ready at once after a frame that changed nothing")
	}
	// The next frame that changes nothing waits for the same refresh.
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	refresh <- struct{}{}
	wait.For(t, "the refresh's end", posted)()
	wait.For(t, "the wake", woke)
	if !r.Ready(func() { woke <- struct{}{} }) {
		t.Fatal("not ready after the refresh")
	}
	if len(woke) != 0 || len(posted) != 0 {
		t.Fatal("woken twice")
	}
}

// TestSkippedFrameWaitsForRefresh checks that a frame the toolkit did not
// render, as it changed nothing, has the next wait for the display's
// refresh (SkipFrame) as a frame rendered that changed nothing does
// (#3359).
func TestSkippedFrameWaitsForRefresh(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	refresh := make(chan struct{})
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	awaitRefresh = func(_, _ time.Duration) { <-refresh }

	s := gputest.NewChanging(1).Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	r.cost.estimate = time.Hour // frames that go through the frame latency object
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	for r.pending {
		wait.For(t, "the first frame's present", posted)() // once the screen has room
	}
	if !r.Ready(func() {}) {
		t.Fatal("not ready after a frame presented")
	}
	r.SkipFrame()
	woke := make(chan struct{}, 2)
	if r.Ready(func() { woke <- struct{}{} }) {
		t.Fatal("ready at once after a frame skipped")
	}
	// The next frame skipped waits for the same refresh.
	r.SkipFrame()
	refresh <- struct{}{}
	wait.For(t, "the refresh's end", posted)()
	wait.For(t, "the wake", woke)
	if !r.Ready(func() { woke <- struct{}{} }) {
		t.Fatal("not ready after the refresh")
	}
	if len(woke) != 0 || len(posted) != 0 {
		t.Fatal("woken twice")
	}
}

func TestFrameCostAfterStall(t *testing.T) {
	for _, hz := range []int{60, 144} {
		p := time.Second / time.Duration(hz)
		// Single main-thread stall during light work (< 45%).
		c := frameCost{period: p}
		c.sample(p/4, p/10)
		c.sample(45*time.Millisecond, p/10)
		if !c.fits() || c.estimate >= c.pacingThreshold() {
			t.Fatalf("%d Hz: one stall changed how light frames are paced: est=%v", hz, c.estimate)
		}
		// Single main-thread stall during clock-paced medium work (45%..75%).
		c = frameCost{period: p}
		c.sample(p/2, p/10)
		c.sample(45*time.Millisecond, p/10)
		if !c.fits() {
			t.Fatalf("%d Hz: one stall pushed fitting medium frames into Sync 1: est=%v", hz, c.estimate)
		}
		// GPU stall is still counted, but capped at one refresh so recovery is bounded.
		c.sample(p/4, p/10)
		c.sample(366*time.Millisecond, 5*p)
		if c.estimate != p {
			t.Fatalf("%d Hz: GPU cost after a stall = %v, want %v", hz, c.estimate, p)
		}
		// Consecutive main-thread stalls enter Sync 1 and recover within 6 light frames.
		c = frameCost{period: p, estimate: p / 4}
		c.sample(2*p+1, p/10)
		c.sample(3*p, p/10)
		if c.fits() || c.estimate != p {
			t.Fatalf("%d Hz: consecutive stalls est=%v, want %v (!fits)", hz, c.estimate, p)
		}
		frames := 0
		for ; !c.fits(); frames++ {
			c.sample(p/4, p/10)
		}
		if frames != 6 {
			t.Fatalf("%d Hz: recovered in %d frames after capped stall, want 6", hz, frames)
		}
	}
}

func TestFrameCostCountsFullSample(t *testing.T) {
	const p = 10 * time.Millisecond
	for _, c := range []frameCost{
		{estimate: p / 4}, // Unknown display period.
		{period: p},       // No prior measurement.
		{period: p, estimate: p},
	} {
		c.sample(3*p, p/10)
		if c.estimate != c.refreshPeriod() {
			t.Fatalf("expected capped full sample %v, got %v", c.refreshPeriod(), c.estimate)
		}
	}
	c := frameCost{period: p, estimate: p / 4}
	c.sample(2*p, p/10)
	if c.estimate != p {
		t.Fatalf("expected capped sample at two-refresh boundary %v, got %v", p, c.estimate)
	}
}

// TestNextFrameStart uses synthetic times, including delayed wakes and a rest.
func TestNextFrameStart(t *testing.T) {
	base := time.Unix(1, 0)
	for _, hz := range []int{60, 90, 120, 144, 240} {
		p := time.Second / time.Duration(hz)
		c := frameCost{period: p}
		first := base.Add(p)
		if got := c.nextStart(base); got != first {
			t.Fatalf("%d Hz: first target %v", hz, got)
		}
		if got := c.nextStart(first.Add(p / 2)); got != first.Add(p) {
			t.Fatalf("%d Hz: wake delay accumulated", hz)
		}
		for _, start := range []time.Time{base.Add(time.Second), base, first.Add(p/2 + 1)} {
			if got := c.nextStart(start); got != start.Add(p) {
				t.Fatalf("%d Hz: failed to restart at %v", hz, start)
			}
		}
	}
}

func TestFramePacingRange(t *testing.T) {
	const p = 10 * time.Millisecond
	start := time.Unix(1, 0)
	var r Renderer
	r.cost.period = p
	r.cost.estimate = p * 9 / 20
	r.paceNext(start)
	if !r.cost.deadline.IsZero() {
		t.Fatal("timed a frame without a waitable swap chain")
	}
	r.lat.handle = 1 // No calls to DXGI: this renderer has no post function.
	r.cost.period = 0
	r.cost.estimate = minRefresh / 2
	r.paceNext(start)
	if !r.cost.deadline.IsZero() {
		t.Fatal("timed a frame without a measured refresh period")
	}
	r.cost.period, r.cost.estimate = p, p*9/20
	r.paceNext(start)
	if r.cost.deadline != start.Add(p) {
		t.Fatal("frame at lower bound did not use the clock")
	}
	r.paceNext(time.Time{})
	if !r.cost.deadline.IsZero() {
		t.Fatal("timed a frame without Ready")
	}
	r.paceNext(start)
	r.cost.estimate--
	r.paceNext(start)
	if !r.cost.deadline.IsZero() {
		t.Fatal("light frame kept the target")
	}
	r.cost.estimate = p * 3 / 4
	if r.cost.fits() {
		t.Fatal("heavy frame entered light path")
	}
	defer func(old func() time.Duration) { dwmPeriod = old }(dwmPeriod)
	dwmPeriod = func() time.Duration { return p / 2 }
	r.cost.nextStart(start)
	r.cost.stalled = true
	r.cost.readPeriod()
	if !r.cost.deadline.IsZero() || r.cost.stalled {
		t.Fatal("refresh rate changed without resetting pacing history")
	}
	r.cost.nextStart(start)
	r.cost.stalled = true
	r.cost.release()
	if !r.cost.deadline.IsZero() || r.cost.stalled {
		t.Fatal("release did not clear pacing history")
	}
}

// TestFrameCostAfterFirstStall checks that sync-0 GPU timing (gpuAfterFirst),
// single-stall filtering (sample), hysteresis (heavy), and refresh-rate
// changes (setPeriod) work together without holding fitting frames in sync 1.
func TestFrameCostAfterFirstStall(t *testing.T) {
	const p = 10 * time.Millisecond
	c := frameCost{period: p}
	c.add(3 * time.Millisecond)

	// Single main-thread stall on an afterFirst frame: main is ignored, only
	// gpuAfterFirst counts, so fitting frames stay in the light path.
	gpu := c.gpuAfterFirst(2*time.Millisecond, true)
	c.sample(3*p, gpu)
	if !c.fits() {
		t.Fatal("single stall on afterFirst frame pushed fitting frames out of light path")
	}

	// Consecutive stall counts in full (capped at p) and marks heavy, and
	// still recovers within six light frames as #4127 requires.
	c.sample(3*p, gpu)
	if c.fits() || !c.heavy {
		t.Fatal("consecutive stall did not mark frameCost heavy")
	}
	frames := 0
	for ; !c.fits(); frames++ {
		if frames > 6 {
			t.Fatal("did not recover within 6 light frames after bounded stall")
		}
		c.sample(2*time.Millisecond, time.Millisecond)
	}
	if frames != 6 {
		t.Fatalf("recovered in %d light frames after bounded stall, want 6", frames)
	}

	// Moving to a slower refresh rate clears stale heavy state when the
	// existing estimate fits comfortably under the new period.
	c.add(8 * time.Millisecond)
	if !c.heavy {
		t.Fatal("8 ms of 10 ms did not mark heavy")
	}
	c.setPeriod(20 * time.Millisecond)
	if c.heavy || !c.fits() {
		t.Fatal("setPeriod to slower refresh kept stale heavy state")
	}
}

// TestWaitRefreshUsesDisplayPeriod checks that waitRefresh (and SkipFrame)
// paces at the display's measured refresh period rather than a fixed 60 Hz
// interval, so high-refresh displays do not drop to 60 Hz or trigger afterRest
// after a single unchanged frame.
func TestWaitRefreshUsesDisplayPeriod(t *testing.T) {
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	bounds := make(chan [2]time.Duration, 1)
	awaitRefresh = func(least, most time.Duration) {
		bounds <- [2]time.Duration{least, most}
	}

	posted := make(chan func(), 2)
	var r Renderer
	r.post = func(f func()) { posted <- f }
	r.refreshedLater = func() { r.post(r.refreshed) }
	r.awaitLater = r.refresher.await
	defer r.refresher.stop()

	for _, p := range []time.Duration{0, time.Second / 75, time.Second / 144} {
		r.cost.period = p
		want := p
		if want == 0 {
			want = minRefresh
		}
		r.SkipFrame()
		got := wait.For(t, "the wait bounds", bounds)
		wait.For(t, "the refresh callback", posted)()
		if got != [2]time.Duration{want / 2, 4 * want} {
			t.Fatalf("period %v: awaitRefresh bounds %v, want %v", p, got, [2]time.Duration{want / 2, 4 * want})
		}
	}
}
