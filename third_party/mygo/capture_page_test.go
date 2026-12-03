//go:build !js

package mygo

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

func TestCapturePage(t *testing.T) {
	for _, main := range []bool{false, true} {
		name := "goroutine"
		if main {
			name = "main"
		}
		t.Run(name, func(t *testing.T) {
			w, fw := testWindow(t, WindowOptions{})
			capture := func() {
				png, err := w.CapturePage()
				if string(png) != "png" || err != nil {
					t.Errorf("CapturePage = %q, %v", png, err)
				}
			}
			if main {
				onMain(capture)
			} else {
				capture()
			}
			want := errors.New("capture failed")
			onMain(func() {
				fw.CaptureCallback = func(reply func([]byte, error)) { reply(nil, want) }
			})
			if png, err := w.CapturePage(); png != nil || !errors.Is(err, want) {
				t.Errorf("CapturePage failure = %q, %v", png, err)
			}
			w.Destroy()
			if png, err := w.CapturePage(); png != nil || !errors.Is(err, errDestroyed) {
				t.Errorf("CapturePage of a destroyed window = %q, %v", png, err)
			}
		})
	}
}

// A native capture may never answer after its window closes. A late reply
// must also fit when the main thread is still handling the closing event.
func TestCapturePageWindowCloses(t *testing.T) {
	for _, main := range []bool{false, true} {
		for _, late := range []string{"never", "same-event", "after-return"} {
			name := "goroutine/" + late
			if main {
				name = "main/" + late
			}
			t.Run(name, func(t *testing.T) {
				w, fw := testWindow(t, WindowOptions{})
				asked := make(chan func([]byte, error), 1)
				onMain(func() {
					fw.CaptureCallback = func(reply func([]byte, error)) { asked <- reply }
				})
				type result struct {
					png []byte
					err error
				}
				done := make(chan result, 1)
				capture := func() {
					png, err := w.CapturePage()
					done <- result{png, err}
				}
				if main {
					go onMain(capture)
				} else {
					go capture()
				}
				reply := wait.For(t, "the native capture request", asked)
				closed := make(chan struct{})
				postMain(func() {
					w.Destroy()
					if late == "same-event" {
						reply([]byte("late png"), nil)
					}
					close(closed)
				})
				wait.For(t, "the closing event to finish", closed)
				r := wait.For(t, "CapturePage to return after closing", done)
				if r.png != nil || !errors.Is(r.err, errDestroyed) {
					t.Errorf("CapturePage after closing = %q, %v", r.png, r.err)
				}
				if late == "after-return" {
					replied := make(chan struct{})
					postMain(func() {
						reply([]byte("late png"), nil)
						close(replied)
					})
					wait.For(t, "the late native reply to finish", replied)
				}
			})
		}
	}
}
