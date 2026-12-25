//go:build windows

package d3d11

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
)

// drawClasses draws s with a new renderer that set changes, and returns its
// pixels.
func drawClasses(t *testing.T, s *scene.Scene, set func(r *Renderer)) []byte {
	t.Helper()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	set(r)
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	pix, _ := r.readBack(t)
	return pix
}

// classIdentityCases are the scenes the shaders of classes must draw as
// the general one does, as Metal's and Vulkan's tests have them.
func classIdentityCases() []gputest.CullCase {
	cases := []gputest.CullCase{{Name: "opaque scene", Scene: gputest.OpaqueScene(900, 700)},
		{Name: "odd opaque scene", Scene: gputest.OpaqueScene(2049, 1031)},
		{Name: "odd window fills", Scene: gputest.FillScene(2049, 1031)},
		{Name: "reference scene", Scene: gputest.Scene()}, {Name: "transformed scene", Scene: gputest.TransformedScene()},
		{Name: "perspective scene", Scene: gputest.PerspectiveScene()}, {Name: "axis clip scene", Scene: gputest.AxisClipScene()},
		{Name: "continuous scene", Scene: gputest.ContinuousScene()},
		{Name: "card", Scene: gputest.BorderedCardScene(false)},
		{Name: "pixelated sprites", Scene: gputest.SpriteScene(320, 240, 1.5, 2, 30)},
		{Name: "boxes", Scene: gputest.BoxesScene(640, 400, 120, false)},
		{Name: "translated boxes", Scene: gputest.BoxesScene(640, 400, 120, true)},
		{Name: "rows", Scene: gputest.RowsScene(640, 400, 30)}}
	cases = append(cases, gputest.CullCases()...)
	for _, c := range gputest.RingCases() {
		cases = append(cases, gputest.CullCase{Name: "ring " + c.Name, Scene: c.Scene})
	}
	for i, c := range gputest.ShadowCases() {
		cases = append(cases, gputest.CullCase{Name: fmt.Sprint("shadow case ", i), Scene: gputest.ShadowPanelScene(c)})
	}
	for _, c := range gputest.MaskedCases() {
		cases = append(cases, gputest.CullCase{Name: c.Name, Scene: c.Scene})
	}
	n := len(cases)
	for _, c := range cases[:n] {
		cases = append(cases, gputest.CullCase{Name: c.Name + " (transformed)", Scene: gputest.Transformed(c.Scene)})
	}
	return cases
}

// TestClassesDrawTheSamePixels draws every scene with the shader of each
// batch's classes, small batches joined and apart (gpu.Builder.NoJoin),
// with each class drawn by the shader holding them all, and with the
// general shader. With WARP, which CI has, it requires the same bytes, as
// Metal's and Vulkan's tests do. A GPU's driver compiles each shader on its
// own and rounds them apart however strict the bytecode is (a VirtIO GPU's
// differed by a level in 190 of these draws): there, a level apart.
func TestClassesDrawTheSamePixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	probe, err := New(hiddenWindow(t, 16, 16))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	exact := probe.Software()
	probe.Release()
	variants := []struct {
		name string
		set  func(r *Renderer)
	}{
		{"joined", func(r *Renderer) {}},
		{"apart", func(r *Renderer) { r.b.NoJoin = true }},
		{"all in one", func(r *Renderer) {
			all := r.classPipeFor(classShaders[len(classShaders)-1].classes)
			for c := gpu.ClassPlain; c < gpu.NumClasses; c++ {
				r.classes[1<<c] = all
			}
		}},
	}
	for _, c := range classIdentityCases() {
		general := drawClasses(t, c.Scene, func(r *Renderer) { r.b.NoClasses = true })
		for _, v := range variants {
			pix := drawClasses(t, c.Scene, v.set)
			if n, most, at := diffStats(pix, general, c.Scene.Width); n != 0 && (exact || most > 1) {
				t.Errorf("%s, %s: %d bytes differ from the general shader's, by %d at most, at %v", c.Name, v.name, n, most, at)
			}
		}
	}
}

// diffStats returns how many bytes of a differ from b, by how much at most,
// and the pixels (x, y) and channels of the first few.
func diffStats(a, b []byte, width int) (n, most int, at []string) {
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d == 0 {
			continue
		}
		n++
		most = max(most, d, -d)
		if len(at) < 4 {
			px := i / 4
			at = append(at, fmt.Sprintf("(%d,%d)c%d %d/%d", px%width, px/width, i%4, a[i], b[i]))
		}
	}
	return
}

// TestClassPipelines checks what batches draw with: only the shaders holding
// subpixel glyphs blend with a second color, and the shaders of a set of
// classes are those of the first set holding it.
func TestClassPipelines(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 16, 16))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	vs, ps, blend := r.pipeline(&gpu.Batch{Class: gpu.ClassPlain})
	if vs == r.vs || ps == r.ps || blend != r.overBlend {
		t.Fatal("a plain fill does not draw with its class's shaders, blended by its alpha")
	}
	if _, _, blend := r.pipeline(&gpu.Batch{Class: gpu.ClassPlain, Hole: true}); blend != r.overHoleBlend {
		t.Fatal("a plain hole does not blend by its alpha")
	}
	if _, _, blend := r.pipeline(&gpu.Batch{Class: gpu.ClassSubpixel}); blend != r.blend {
		t.Fatal("a subpixel glyph does not blend with a second color")
	}
	if vs, ps, blend := r.pipeline(&gpu.Batch{}); vs != r.vs || ps != r.ps || blend != r.blend {
		t.Fatal("the general class does not draw with the general shader")
	}
	if _, ps, _ := r.pipeline(&gpu.Batch{Joined: 1<<gpu.ClassPlain | 1<<gpu.ClassShadow}); ps == r.ps {
		t.Fatal("joined batches draw with the general shader")
	}
	// A set no shaders are made for draws with those of the set holding all.
	_, ps1, blend1 := r.pipeline(&gpu.Batch{Joined: 1<<gpu.ClassFill | 1<<gpu.ClassGlyph})
	_, ps2, _ := r.pipeline(&gpu.Batch{Joined: 1<<gpu.ClassImage | 1<<gpu.ClassShadow})
	if ps1 == r.ps || ps1 != ps2 || blend1 != r.blend {
		t.Fatal("the set holding all classes does not draw what no other holds")
	}
}

// TestFrameCostFits checks that a frame that takes much of a refresh has the
// next ones build ahead, and that later ones of little cost end that.
func TestFrameCostFits(t *testing.T) {
	c := frameCost{period: 16 * time.Millisecond}
	if !c.fits() {
		t.Fatal("no frames yet, and frames do not fit")
	}
	c.add(2 * time.Millisecond)
	if !c.fits() {
		t.Fatal("a frame of 2 ms of 16 does not fit")
	}
	c.add(14 * time.Millisecond)
	if c.fits() {
		t.Fatal("a frame of 14 ms of 16 fits")
	}
	frames := 0
	for ; !c.fits(); frames++ {
		c.add(2 * time.Millisecond)
	}
	if frames < 2 || frames > 60 {
		t.Fatalf("%d frames after a heavy one until frames fit", frames)
	}
	unknown := frameCost{}
	if unknown.refreshPeriod() != minRefresh {
		t.Fatal("no default refresh period")
	}
}

// TestFrameCostHeavyHysteresis checks that once frames took fitShare of a
// refresh, they count as fitting again only after their estimate falls clearly
// below it, so an estimate near the share does not switch between building
// ahead and fitting every frame.
func TestFrameCostHeavyHysteresis(t *testing.T) {
	c := frameCost{period: 16 * time.Millisecond}
	c.add(13 * time.Millisecond)
	if c.fits() {
		t.Fatal("a frame of 13 ms of 16 fits")
	}
	c.add(11 * time.Millisecond)
	if c.fits() {
		t.Fatal("an estimate of 11 ms of 16 fits right after a heavy one")
	}
	frames := 0
	for ; !c.fits(); frames++ {
		if frames > 60 {
			t.Fatal("frames never fit again after the heavy one")
		}
		c.add(2 * time.Millisecond)
	}
	c.add(11 * time.Millisecond)
	if !c.fits() {
		t.Fatal("a frame of 11 ms of 16 does not fit once the estimate fell")
	}
}

// TestFrameCostWithoutReady checks that a frame no Ready started, as a resize's
// drawn at once, counts no main-thread time: counted from the last frame Ready
// started, a drag of seconds would have frames build ahead long after it.
func TestFrameCostWithoutReady(t *testing.T) {
	var c frameCost
	c.start = time.Now().Add(-3 * time.Second)
	if d := c.took(); d < 3*time.Second {
		t.Fatalf("a frame Ready started took %v", d)
	}
	if d := c.took(); d >= 0 {
		t.Fatalf("the next frame, which no Ready started, took %v", d)
	}
}

// TestFittingFrameWaitsForComposition checks a frame that fits: it presents at
// once, with nothing left pending, and the next waits for the window manager's
// composition, whose end wakes it, once the screen has room.
func TestFittingFrameWaitsForComposition(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	composed := make(chan struct{})
	bounds := make(chan [2]time.Duration, 1)
	awaitRefresh = func(least, most time.Duration) {
		bounds <- [2]time.Duration{least, most}
		<-composed
	}
	defer func(ms uintptr) { latencyTimeout = ms }(latencyTimeout)
	latencyTimeout = 50 // a window that never shows signals no room

	s := gputest.NewChanging(1).Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	r.cost.period = 16 * time.Millisecond
	// However the first frame got there, the second is what the test is about.
	for r.lat.ready(); !r.lat.ready(); {
		r.lat.waitThen(func() { posted <- func() {} })
		wait.For(t, "room", posted)()
	}
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	if r.pending {
		t.Fatal("a frame that fits waits to present")
	}
	if q := &r.cost.queries[(r.cost.next+len(r.cost.queries)-1)%len(r.cost.queries)]; !q.busy || !q.afterFirst || !q.firstSet {
		t.Fatal("a frame presented with sync interval 0 does not count the GPU time after its first draw")
	}
	if b := wait.For(t, "the wait for the composition", bounds); b != [2]time.Duration{8 * time.Millisecond, 32 * time.Millisecond} {
		t.Fatalf("waits within %v", b)
	}
	woke := make(chan struct{}, 1)
	if r.Ready(func() { woke <- struct{}{} }) {
		t.Fatal("the next frame is ready before the composition")
	}
	close(composed)
	for len(woke) == 0 {
		wait.For(t, "the composition's end, then room", posted)()
	}
	r.cost.estimate = time.Hour // the second frame builds ahead
	if !r.Ready(func() {}) {
		t.Fatal("a frame that does not fit waits before it builds")
	}
}

// TestFrameThatWaitedDoesNotKeepNextOnesWaiting checks that a frame that fits but
// waited to present, as the screen had no room as it drew, has the next wait for
// the composition: woken at once, that would draw before the screen has room and
// wait too, and so would every one after it, each a refresh late for good.
func TestFrameThatWaitedDoesNotKeepNextOnesWaiting(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	composed := make(chan struct{})
	awaitRefresh = func(_, _ time.Duration) { <-composed }
	defer func(ms uintptr) { latencyTimeout = ms }(latencyTimeout)
	latencyTimeout = 50 // a window that never shows signals no room

	s := gputest.NewChanging(1).Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	woke := make(chan struct{}, 1)
	r.wake = func() { woke <- struct{}{} }
	r.pending = true
	r.presentPending()
	if !r.refreshing {
		t.Fatal("the next frame does not wait for the composition")
	}
	if len(woke) != 0 {
		t.Fatal("the next frame woke before the composition")
	}
	close(composed)
	for len(woke) == 0 {
		wait.For(t, "the composition's end, then room", posted)()
	}
}

// TestPendingFramePresentsAtOnce checks that a frame that waited to present
// (pending) presents with sync interval 0: the screen had no room as it drew
// and the latency object let it in, so a Present that waits for a vertical
// blank shows it a refresh late, and frames drawn as fast as the main thread
// can go two refreshes apart for good.
func TestPendingFramePresentsAtOnce(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	awaitRefresh = func(_, _ time.Duration) {}
	defer func(ms uintptr) { latencyTimeout = ms }(latencyTimeout)
	latencyTimeout = 50 // a window that never shows signals no room

	s := gputest.NewChanging(1).Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	var syncs []uintptr
	defer func(f func(_, _, _ uintptr, _ *presentParameters) uintptr) { presentCall = f }(presentCall)
	present := presentCall
	presentCall = func(sc, sync, flags uintptr, params *presentParameters) uintptr {
		syncs = append(syncs, sync)
		return present(sc, sync, flags, params)
	}
	r.wake = func() {}
	r.pending = true
	r.presentPending()
	if len(syncs) != 1 || syncs[0] != 0 {
		t.Fatalf("a pending frame presented with sync intervals %v, want [0]", syncs)
	}
}

// TestFrameCostCountsGPUAfterFirstDraw checks that a frame presented with sync
// interval 0 counts the GPU time after its first draw (afterFirst), not the
// wait for the buffer before it, and still counts the main thread's part when
// its GPU timestamps did not come.
func TestFrameCostCountsGPUAfterFirstDraw(t *testing.T) {
	main := 3 * time.Millisecond
	gpu := 13 * time.Millisecond
	after := 4 * time.Millisecond
	if c, ok := (&frameQuery{main: main}).cost(gpu, true); !ok || c != main+gpu {
		t.Fatalf("a frame that drew whole costs %v (%v), want %v", c, ok, main+gpu)
	}
	if _, ok := (&frameQuery{main: main}).cost(gpu, false); ok {
		t.Fatal("a frame whose timestamps did not come counts")
	}
	if _, ok := (&frameQuery{main: -1}).cost(gpu, true); ok {
		t.Fatal("a frame no Ready started counts")
	}
	sync0 := &frameQuery{main: main, afterFirst: true}
	if c, ok := sync0.cost(after, true); !ok || c != main+after {
		t.Fatalf("a sync 0 frame costs %v (%v), want %v", c, ok, main+after)
	}
	if c, ok := sync0.cost(0, true); !ok || c != main {
		t.Fatalf("a sync 0 frame without a first-draw timestamp costs %v (%v), want %v", c, ok, main)
	}
	if c, ok := sync0.cost(0, false); !ok || c != main {
		t.Fatalf("a sync 0 frame without GPU timestamps costs %v (%v), want %v", c, ok, main)
	}

	// countAfterFirst marks the frame that ended last, the one just drawn,
	// and only it, also when the queries wrapped around.
	var cost frameCost
	cost.queries[0].busy, cost.queries[1].busy = true, true
	cost.next = 2
	cost.last = &cost.queries[1]
	cost.countAfterFirst()
	if !cost.queries[1].afterFirst || cost.queries[0].afterFirst {
		t.Fatal("countAfterFirst did not mark the last frame ended, and only it")
	}
	cost.next = 0
	cost.queries[3].busy = true
	cost.last = &cost.queries[3]
	cost.countAfterFirst()
	if !cost.queries[3].afterFirst {
		t.Fatal("countAfterFirst missed the frame ended before the queries wrapped")
	}
	// A frame that was not timed leaves last nil: countAfterFirst must not
	// mark an older busy query as if the frame just drawn had presented it.
	var untimed frameCost
	untimed.queries[0].busy = true
	untimed.next = 1
	untimed.countAfterFirst()
	if untimed.queries[0].afterFirst {
		t.Fatal("countAfterFirst marked an earlier frame when the frame just drawn was not timed")
	}
}

// TestFrameCostGPUAfterFirstCappedAtRefresh checks that the GPU time counted
// after the first draw is capped at the display's refresh period: a frame that
// takes longer than a refresh is heavy, and a timestamp that spans more must
// not make the estimate grow without bound.
func TestFrameCostGPUAfterFirstCappedAtRefresh(t *testing.T) {
	c := frameCost{period: 16 * time.Millisecond}
	if g := c.gpuAfterFirst(4*time.Millisecond, true); g != 4*time.Millisecond {
		t.Fatalf("GPU after first draw %v, want 4ms", g)
	}
	if g := c.gpuAfterFirst(20*time.Millisecond, true); g != 16*time.Millisecond {
		t.Fatalf("GPU after first draw %v, want the 16ms refresh", g)
	}
	if g := c.gpuAfterFirst(4*time.Millisecond, false); g != 0 {
		t.Fatalf("GPU after first draw without timestamps %v, want 0", g)
	}
	var unknown frameCost
	if g := unknown.gpuAfterFirst(20*time.Millisecond, true); g != minRefresh {
		t.Fatalf("GPU after first draw %v, want the default %v", g, minRefresh)
	}
}

// TestDwmFlushShared checks that waits for a refresh share the call under
// way: at most one thread waits, whatever frames come meanwhile.
func TestDwmFlushShared(t *testing.T) {
	// A call to DwmFlush under way from another test returns first.
	if done := inFlightFlush(); done != nil {
		wait.For(t, "the window manager", done)
	}
	var calls atomic.Int32
	returns := make(chan struct{})
	defer func(f func()) { dwmFlushCall = f }(dwmFlushCall)
	dwmFlushCall = func() {
		calls.Add(1)
		<-returns
	}
	a, b := newEvent(false), newEvent(false)
	defer closeHandle(a)
	defer closeHandle(b)
	if !joinFlush(a) || !joinFlush(b) {
		t.Fatal("no thread calls DwmFlush")
	}
	close(returns)
	told := make(chan struct{})
	go func() {
		waitHandle(a, waitInfinite)
		waitHandle(b, waitInfinite)
		close(told)
	}()
	wait.For(t, "both waits told that the call returned", told)
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d calls to DwmFlush for two waits", n)
	}
}

// TestFrameAfterRestKeepsDisplayPace checks that the frame after a rest,
// presented more than two refreshes after the one before it, as the first
// frame of a drag after an idle window is, presents with sync interval 1:
// presented with interval 0 it shows a refresh late, the window manager
// having composed nothing meanwhile, and the frames built after it miss
// each composition too. The frames that follow it present with interval 0
// again.
func TestFrameAfterRestKeepsDisplayPace(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func(f func(_, _ time.Duration)) { awaitRefresh = f }(awaitRefresh)
	awaitRefresh = func(_, _ time.Duration) {}
	defer func(ms uintptr) { latencyTimeout = ms }(latencyTimeout)
	latencyTimeout = 50 // a window that never shows signals no room

	m := gputest.NewChanging(1)
	s := m.Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	posted := make(chan func(), 4)
	r.SetPost(func(f func()) { posted <- f })
	// A long refresh keeps the test clear of how fast the machine draws and
	// presents: a frame on the display's pace comes well within two of them,
	// even on a software device.
	r.cost.period = 100 * time.Millisecond
	period := r.cost.refreshPeriod()

	// Rest bounds.
	if r.afterRest() {
		t.Fatal("a rest before any frame presented")
	}
	r.shownAt = time.Now().Add(-2*period - time.Millisecond)
	if !r.afterRest() {
		t.Fatal("no rest more than two refreshes after the last frame presented")
	}
	r.shownAt = time.Now().Add(-period)
	if r.afterRest() {
		t.Fatal("a rest one refresh after the last frame presented")
	}
	r.shownAt = time.Time{}

	var syncs []uintptr
	defer func(f func(_, _, _ uintptr, _ *presentParameters) uintptr) { presentCall = f }(presentCall)
	present := presentCall
	presentCall = func(sc, sync, flags uintptr, params *presentParameters) uintptr {
		syncs = append(syncs, sync)
		return present(sc, sync, flags, params)
	}
	// frame presents a new scene, giving it the room the screen would have
	// had: a token on the latency object. ago is when the frame before it
	// presented, zero for the first frame, none before it.
	frame := func(ago time.Duration) {
		if ago > 0 {
			r.shownAt = time.Now().Add(-ago)
		} else {
			r.shownAt = time.Time{}
		}
		r.lat.mu.Lock()
		r.lat.token = true
		r.lat.mu.Unlock()
		if err := r.Render(m.Scene()); err != nil {
			t.Fatal(err)
		}
	}
	frame(0) // the first frame
	wait.For(t, "the composition's end", posted)()
	frame(time.Millisecond) // a refresh after the last one presented
	wait.For(t, "the composition's end", posted)()
	if len(syncs) != 2 || syncs[0] != 0 || syncs[1] != 0 {
		t.Fatalf("frames on the display's pace presented with sync intervals %v, want [0 0]", syncs)
	}
	// The window sat idle: the last frame presented many refreshes ago.
	r.cost.deadline = time.Unix(1, 0)
	frame(time.Second)
	if !r.cost.deadline.IsZero() {
		t.Fatal("the frame after a rest kept the previous pacing deadline")
	}
	if len(syncs) != 3 || syncs[2] != 1 {
		t.Fatalf("the frame after a rest presented with sync intervals %v, want 1 for it", syncs)
	}
	if r.pending {
		t.Fatal("the frame after a rest waits to present")
	}
	frame(time.Millisecond) // on the display's pace again
	wait.For(t, "the composition's end", posted)()
	if len(syncs) != 4 || syncs[3] != 0 {
		t.Fatalf("the frame following the rest's presented with sync intervals %v, want 0 for it", syncs)
	}
}
