//go:build !js

package mygo

import (
	"image"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Recorders make their frames on the main thread while windows of package
// ui show, which use the signals' graph there: a window's frames and a
// Recorder's on other goroutines take turns (run with -race).
func TestRecordersWhileWindowShows(t *testing.T) {
	shown := ui.NewSignal(0)
	_, _, s := contentWindow(t, func() { ui.Textf("window %d", shown) })

	const recorders, frames = 3, 20
	var wg sync.WaitGroup
	errs := make(chan string, recorders*frames)
	for i := range recorders {
		wg.Go(func() {
			n := ui.NewSignal(0)
			var offMain int
			r := ui.NewRecorder(func() {
				ui.Dynamic(func() {
					if !isMainThread() {
						offMain++
					}
					ui.Textf("recorder %d: %d", i, n)
				})
			}, ui.RecorderOptions{Width: 120, Height: 40})
			defer r.Close()
			for f := range frames {
				if sc := r.Frame(time.Duration(f)*time.Second/30, func() { n.Set(f) }); sc == nil {
					errs <- "a frame made no scene"
				}
			}
			if offMain > 0 {
				errs <- "a Recorder's view ran off the main thread"
			}
		})
	}
	// The window goes on drawing frames as they make theirs.
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for i := 0; ; i++ {
		select {
		case <-done:
			close(errs)
			for e := range errs {
				t.Error(e)
			}
			return
		default:
		}
		onMain(func() { shown.Set(i) })
		frame(s)
	}
}

// recordingDecoder decodes frames a Recorder makes, as plugins/render's
// player does. Its first Next after gate is set tells entered, and waits
// for gate to close before it makes its frame.
type recordingDecoder struct {
	rec     *ui.Recorder
	n       *ui.Signal[int]
	next    int
	gate    chan struct{}
	entered chan struct{}
}

func (d *recordingDecoder) Next() (ui.VideoFrame, error) {
	if g := d.gate; g != nil {
		d.gate = nil
		d.entered <- struct{}{}
		<-g
	}
	i := d.next
	d.rec.Frame(time.Duration(i)*time.Second/30, func() { d.n.Set(i) })
	d.next++
	return ui.VideoFrame{Image: image.NewRGBA(image.Rect(0, 0, 4, 4)), Duration: time.Second / 30}, nil
}

func (d *recordingDecoder) Rewind() error { d.next = 0; return nil }

// Close closes the Recorder, as the player closes, once its goroutine is
// done.
func (d *recordingDecoder) Close() error { d.rec.Close(); return nil }

// A player whose decoder makes a Recorder's frames, on its goroutine,
// waits for the main thread, which seeking waits for in turn: the main
// thread makes the goroutine's frame meanwhile.
func TestRecordingPlayerSeeksWhileDecoding(t *testing.T) {
	n := ui.NewSignal(0)
	d := &recordingDecoder{n: n, entered: make(chan struct{})}
	d.rec = ui.NewRecorder(func() { ui.Textf("%d", n) }, ui.RecorderOptions{Width: 40, Height: 20})
	p, err := ui.NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	defer onMain(p.Close)
	gate := make(chan struct{})
	d.gate = gate
	// Its first frame starts decoding ahead, on the player's goroutine.
	contentWindow(t, func() { ui.Video(p).Style(style.Width(40), style.Height(40)) })
	// A timer's post to the main thread starts it: it can't be waited for
	// there.
	wait.For(t, "the player's goroutine to decode", d.entered)
	sought := make(chan struct{})
	go func() {
		defer close(sought)
		onMain(func() {
			// The goroutine is about to make a frame, which waits for the
			// main thread, busy seeking.
			close(gate)
			p.Seek(0)
		})
	}()
	wait.Until(t, "the seek", func() bool {
		select {
		case <-sought:
			return true
		default:
			return false
		}
	})
}
