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
