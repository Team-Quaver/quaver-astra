package fake

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// TestMainThreadAskedAsInitRuns asks from a goroutine main starts before
// App.Run while Run's Init takes the main thread: under -race, the two
// must not race.
func TestMainThreadAskedAsInitRuns(t *testing.T) {
	b := New()
	b.ClaimMainThread()
	off := make(chan bool)
	go func() { off <- b.IsMainThread() }()
	if err := b.Init(nil, platform.AppOptions{}); err != nil {
		t.Fatal(err)
	}
	if <-off {
		t.Error("a goroutine main starts passes for the main thread")
	}
	if !b.IsMainThread() {
		t.Error("main does not pass for the main thread")
	}
}

type testAppHandler struct {
	platform.AppHandler
	ready    func()
	dispatch func()
}

func (h testAppHandler) Ready() {
	if h.ready != nil {
		h.ready()
	}
}
func (h testAppHandler) Dispatch() {
	if h.dispatch != nil {
		h.dispatch()
	}
}

type testWindowHandler struct {
	platform.WindowHandler
	onSurface func(platform.SurfaceEvent) bool
}

func (h testWindowHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if h.onSurface != nil {
		return h.onSurface(ev)
	}
	return false
}

// TestRunFrameRate verifies demand-driven frame ticking: frames draw when
// requested, re-arm after settling, and Quit returns even while frames
// keep being requested.
func TestRunFrameRate(t *testing.T) {
	b := New()
	b.FrameRate = 1000

	var (
		surf       *Surface
		frames     atomic.Int32
		keepAsking atomic.Bool
	)
	frameCh := make(chan int32, 16)
	ready := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		if err := b.Init(testAppHandler{
			ready: func() {
				nw, err := b.NewWindow(&platform.WindowOptions{
					Surface: true,
					Width:   100,
					Height:  100,
				}, testWindowHandler{
					onSurface: func(ev platform.SurfaceEvent) bool {
						if ev.Kind != platform.SurfaceFrame {
							return false
						}
						n := frames.Add(1)
						if n < 3 || keepAsking.Load() {
							surf.RequestFrame()
						}
						select {
						case frameCh <- n:
						default:
						}
						return false
					},
				})
				if err != nil {
					panic(err)
				}
				surf = nw.(*Window).FakeSurface()
				surf.RequestFrame()
				close(ready)
			},
		}, platform.AppOptions{}); err != nil {
			done <- err
			return
		}
		done <- b.Run()
	}()

	wait.For(t, "fake backend ready", ready)
	// First burst: 3 frames drawn, then settled.
	for want := int32(1); want <= 3; want++ {
		if got := wait.For(t, "frame tick", frameCh); got != want {
			t.Fatalf("frame = %d, want %d", got, want)
		}
	}
	if surf.FrameRequested() {
		t.Fatal("surface still has a pending frame after settling")
	}

	// Re-arming after settling draws a 4th frame.
	surf.RequestFrame()
	if got := wait.For(t, "frame after idle", frameCh); got != 4 {
		t.Fatalf("frame after idle = %d, want 4", got)
	}

	// Continuous animation does not starve Quit.
	keepAsking.Store(true)
	surf.RequestFrame()
	wait.For(t, "animated frame before quit", frameCh)
	b.Quit()
	if err := wait.For(t, "fake backend Run to return", done); err != nil {
		t.Fatalf("Run = %v", err)
	}
}

// TestRunZeroFrameRateDoesNotTick ensures the default FrameRate == 0
// leaves frame delivery manual for existing unit tests.
func TestRunZeroFrameRateDoesNotTick(t *testing.T) {
	b := New()
	var surf *Surface
	var frames atomic.Int32
	ready := make(chan struct{})
	dispatched := make(chan struct{}, 1)
	done := make(chan error, 1)

	go func() {
		if err := b.Init(testAppHandler{
			ready: func() {
				nw, err := b.NewWindow(&platform.WindowOptions{Surface: true, Width: 100, Height: 100}, testWindowHandler{
					onSurface: func(ev platform.SurfaceEvent) bool {
						if ev.Kind == platform.SurfaceFrame {
							frames.Add(1)
						}
						return false
					},
				})
				if err != nil {
					panic(err)
				}
				surf = nw.(*Window).FakeSurface()
				surf.RequestFrame()
				close(ready)
			},
			dispatch: func() {
				select {
				case dispatched <- struct{}{}:
				default:
				}
			},
		}, platform.AppOptions{}); err != nil {
			done <- err
			return
		}
		done <- b.Run()
	}()

	wait.For(t, "fake backend ready", ready)
	b.Signal()
	wait.For(t, "dispatch", dispatched)
	b.Quit()
	if err := wait.For(t, "fake backend Run to return", done); err != nil {
		t.Fatalf("Run = %v", err)
	}
	if got := frames.Load(); got != 0 {
		t.Fatalf("frames = %d with FrameRate == 0, want 0", got)
	}
	if !surf.FrameRequested() {
		t.Fatal("manual frame request was cleared with FrameRate == 0")
	}
}
