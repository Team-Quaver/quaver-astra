package video

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestFailedStays checks that a video AVFoundation gives no picture for
// stays failed, its player paused, as the watching goroutine polls it
// on, and as the app plays it again or changes its rate: the poll after
// the one that failed it made it ready again, with its error, and a
// looping one that played to its end without a picture played again.
// It opens each from a file, which AVFoundation reads as its container.
func TestFailedStays(t *testing.T) {
	for _, v := range []struct {
		name string
		data []byte
	}{{"vp9.mp4", vp9MP4}, {"h264.avi", h264AVI}} {
		t.Run(v.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), v.name)
			if err := os.WriteFile(path, v.data, 0o644); err != nil {
				t.Fatal(err)
			}
			eng, err := newEngine(source{url: fileURL(path), path: path})
			if err != nil {
				t.Fatal(err)
			}
			e := eng.(*avEngine)
			t.Cleanup(func() { e.Close() })
			e.SetMuted(true)
			e.SetLoop(true)
			e.Play()
			wait.Until(t, "a picture or an error", func() bool {
				_, _, ok := e.Frame(time.Now())
				st, _ := e.State()
				return ok || st == ui.VideoFailed
			})
			if st, _ := e.State(); st != ui.VideoFailed {
				t.Skip("the system plays it")
			}
			check := func(after string) {
				t.Helper()
				defer pooled()()
				e.mu.Lock()
				e.poll()
				e.mu.Unlock()
				if st, err := e.State(); st != ui.VideoFailed || err == nil {
					t.Errorf("after %s: state %v, err %v; want failed", after, st, err)
				}
				if r := msgFloat32(e.player, sel("rate")); r != 0 {
					t.Errorf("after %s: the player plays at %v", after, r)
				}
			}
			check("another poll")
			e.Play()
			check("Play")
			e.SetRate(2)
			check("SetRate")
		})
	}
}

// TestEndBeforeSeekPassedOver checks that an end of a playthrough before
// a seek, which AVFoundation says after the seek started, as it is not
// done or once it is, does not end the video as it plays on from where it
// was sought: on a busy machine a video that played to its end, sought to
// its start and played again stopped at once.
func TestEndBeforeSeekPassedOver(t *testing.T) {
	t.Run("as the seek is not done", func(t *testing.T) {
		e := openedPaused(t)
		// On the main queue, where AVFoundation completes the seek, which
		// is not done before the block returns.
		onMainQueue(t, func() {
			defer pooled()()
			e.Seek(0)
			sayEnd(e)
			e.Play()
			e.mu.Lock()
			e.poll()
			e.mu.Unlock()
		})
		if st, _ := e.State(); st == ui.VideoEnded {
			t.Fatal("an end said as it sought ended it as it played again")
		}
	})
	t.Run("once the seek is done", func(t *testing.T) {
		e := openedPaused(t)
		e.Seek(600 * time.Millisecond)
		wait.Until(t, "the picture sought, green", func() bool {
			e.Frame(time.Now())
			return near(centre(e), green)
		})
		defer pooled()()
		sayEnd(e)
		e.Play()
		e.mu.Lock()
		e.poll()
		e.mu.Unlock()
		if st, _ := e.State(); st == ui.VideoEnded {
			t.Fatalf("an end said once it sought ended it as it played again, at %v", e.Position())
		}
	})
	// AVFoundation may say only that end, of a playthrough as the seek
	// was not done, and none as the video plays on from where it was
	// sought, past its end: the video ends there all the same. The engine
	// hears no more ends from AVFoundation, for the test to say which.
	t.Run("said once, as the seek is not done", func(t *testing.T) {
		e := openedPaused(t)
		onMainQueue(t, func() {
			defer pooled()()
			e.Seek(0)
			sayEnd(e)
			stopHearingEnds(e)
			e.Play()
		})
		wait.Until(t, "the end", func() bool { st, _ := e.State(); return st == ui.VideoEnded })
	})
	t.Run("said once, once the seek is done", func(t *testing.T) {
		e := openedPaused(t)
		e.Seek(600 * time.Millisecond)
		wait.Until(t, "the picture sought, green", func() bool {
			e.Frame(time.Now())
			return near(centre(e), green)
		})
		onMainQueue(t, func() {
			defer pooled()()
			sayEnd(e)
			stopHearingEnds(e)
			e.Play()
		})
		wait.Until(t, "the end", func() bool { st, _ := e.State(); return st == ui.VideoEnded })
	})
}

// stopHearingEnds stops the engine hearing that its item played to its
// end, as Close does.
func stopHearingEnds(e *avEngine) {
	send(send(class("NSNotificationCenter"), "defaultCenter"), "removeObserver:name:object:",
		endObserver, objc.ID(avPlayedToEnd), e.item)
}

// openedPaused opens rgb.mp4 in an engine, which stands paused at its
// first picture once the watching goroutine read its video track.
func openedPaused(t *testing.T) *avEngine {
	t.Helper()
	eng, err := newEngine(source{data: rgbMP4})
	if err != nil {
		t.Fatal(err)
	}
	e := eng.(*avEngine)
	t.Cleanup(func() { e.Close() })
	e.SetMuted(true)
	wait.Until(t, "the first picture", func() bool {
		_, _, ok := e.Frame(time.Now())
		return ok && e.interval.Load() != 0
	})
	return e
}

// sayEnd says the engine's item played to its end, as AVFoundation does.
func sayEnd(e *avEngine) {
	send(send(class("NSNotificationCenter"), "defaultCenter"), "postNotificationName:object:",
		objc.ID(avPlayedToEnd), e.item)
}

// TestPictureStaysWhileSeeking checks that the picture showing stays until
// a seek is done, and that the first after it is the one sought. The
// output's pictures as a seek is not done may be of the time before it,
// and nothing tells those from the one sought: on a busy machine a video
// sought to its start and played went on from where it stood, then
// jumped back as the seek was done, and a paused one showed a picture
// from before the seek in place of the one sought.
func TestPictureStaysWhileSeeking(t *testing.T) {
	e := openedPaused(t)
	onMainQueue(t, func() {
		e.Seek(900 * time.Millisecond)
		e.Play()
		wait.Until(t, "a picture as the seek is not done", func() bool {
			defer pooled()()
			return e.outputHasPicture()
		})
		if _, changed, _ := e.Frame(time.Now()); changed {
			t.Errorf("showed a picture, %v, as the seek was not done", centre(e))
		}
	})
	wait.Until(t, "a picture once the seek is done", func() bool {
		_, changed, _ := e.Frame(time.Now())
		return changed
	})
	if c := centre(e); !near(c, blue) {
		t.Errorf("the first picture once the seek was done is %v, not the one sought, blue", c)
	}
}

// centre is the colour at the centre of the picture the engine's Frame
// last returned.
func centre(e *avEngine) color.RGBA {
	if e.buf == 0 {
		return color.RGBA{}
	}
	s := &scene.Surface{Format: scene.SurfaceNV12, Matrix: matrixOf(e.buf), Native: e.buf}
	w, h := e.w, e.h
	b := pixelBufferPixels(s, nil, w, h)
	if len(b) < w*h*4 {
		return color.RGBA{}
	}
	i := (h/2*w + w/2) * 4
	return color.RGBA{b[i], b[i+1], b[i+2], b[i+3]}
}

// onMainQueue runs fn on the main queue and waits for it.
func onMainQueue(t *testing.T, fn func()) {
	t.Helper()
	sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	mainQueue, err := purego.Dlsym(sys, "_dispatch_main_q")
	if err != nil {
		t.Fatal(err)
	}
	var dispatchSync func(queue uintptr, block objc.Block)
	purego.RegisterLibFunc(&dispatchSync, sys, "dispatch_sync")
	block := objc.NewBlock(func(objc.Block) { fn() })
	defer block.Release()
	dispatchSync(mainQueue, block)
}
