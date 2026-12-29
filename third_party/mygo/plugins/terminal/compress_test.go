package terminal

import (
	"bytes"
	"testing"
	"testing/synctest"
	"time"
)

func compressionState(x *Terminal) (c *compression, timer *time.Timer, activity uint64, read bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	c = x.compression
	if c == nil {
		return nil, nil, 0, false
	}
	return c, c.timer, c.activity, c.read
}

// The timer runs on synctest's clock. No frames (or real time) pass
// while the terminal is in the background.
func TestCompressScrollback(t *testing.T) {
	loadLib(t)
	synctest.Test(t, func(t *testing.T) {
		x, err := New(Options{Conn: newPipe(), NoBlink: true})
		if err != nil {
			t.Fatal(err)
		}
		defer x.Close()
		tt := newTester(func() { show(x) }, 720, 360)
		x.Feed([]byte(lines(0, 8000, "\x1b[32m中文\x1b[0m line ")))
		x.ScrollToRow(500)
		tt.Frame()
		// Ask the library whether this history takes more than one
		// step on this platform. Reading it back unpacks it again.
		x.mu.Lock()
		more := x.term.Compress()
		x.mu.Unlock()
		x.Text()
		tt.Close()
		c, timer, _, _ := compressionState(x)
		if c == nil || timer == nil {
			t.Fatal("no idle wait on unmount")
		}
		advance := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
		}
		advance(compressionIdle / 2)
		_, _, activity, _ := compressionState(x)
		x.Feed([]byte("one more\r\n"))
		before := x.Viewport()
		advance(compressionIdle / 2)
		_, timer, nextActivity, _ := compressionState(x)
		if nextActivity == activity || timer == nil {
			t.Fatal("output did not renew the idle wait")
		}
		want := x.Text()
		history := x.History()
		// One timer sees the reads. The next starts the pass.
		advance(2 * compressionIdle)
		_, timer, _, _ = compressionState(x)
		if more && timer == nil {
			t.Fatal("no continuation after the first step")
		}
		// A read during a pass restarts the idle wait too.
		if timer != nil {
			x.Text()
			advance(compressionStep)
			_, timer, _, read := compressionState(x)
			if read || timer == nil {
				t.Fatal("the next step missed a read")
			}
		}
		advance(2 * compressionIdle)
		if _, timer, _, _ := compressionState(x); timer != nil {
			t.Fatal("still scheduling after an idle pass")
		}
		if after := x.Viewport(); after != before {
			t.Fatalf("compression moved the viewport from %+v to %+v", before, after)
		}
		if x.Text() != want {
			t.Fatal("compression changed text")
		}
		if _, timer, _, _ := compressionState(x); timer == nil {
			t.Fatal("reading back the text did not schedule compression again")
		}
		advance(2 * compressionIdle)
		if !bytes.Equal(x.History(), history) {
			t.Fatal("compression changed the VT history")
		}
		if _, timer, _, _ := compressionState(x); timer == nil {
			t.Fatal("exporting history did not schedule compression again")
		}
		advance(2 * compressionIdle)
		if _, timer, _, _ := compressionState(x); timer != nil {
			t.Fatal("history export did not settle")
		}
		// Scrolling or reading a selection after a pass unpacks pages too.
		x.ScrollToRow(100)
		if _, timer, _, _ := compressionState(x); timer == nil {
			t.Fatal("ScrollToRow did not schedule compression again")
		}
		advance(2 * compressionIdle)
		x.mu.Lock()
		if sel, ok := x.term.SelectAll(); ok {
			x.term.SetSelection(&sel)
		}
		x.mu.Unlock()
		if got := x.Selection(); !got.Selected || got.Text == "" {
			t.Fatal("missing selection text after compression")
		}
		if _, timer, _, _ := compressionState(x); timer == nil {
			t.Fatal("reading selection did not schedule compression again")
		}
		advance(2 * compressionIdle)
		if _, timer, _, _ := compressionState(x); timer != nil {
			t.Fatal("selection read did not settle")
		}
		x.Feed([]byte("new output\r\n"))
		if _, timer, _, _ := compressionState(x); timer == nil {
			t.Fatal("output after a completed pass did not schedule another")
		}
		next := newTester(func() { show(x) }, 720, 360)
		defer next.Close()
		if c, _, _, _ := compressionState(x); c != nil {
			t.Fatal("compressing with a view")
		}
	})
}

// A late callback must not touch a remounted terminal, a new timer on
// the same terminal, or the freed emulator.
func TestCompressionLifetime(t *testing.T) {
	loadLib(t)
	synctest.Test(t, func(t *testing.T) {
		x, err := New(Options{Conn: newPipe()})
		if err != nil {
			t.Fatal(err)
		}
		defer x.Close()
		x.Feed([]byte(lines(0, 4000, "history ")))
		if c, _, _, _ := compressionState(x); c != nil {
			t.Fatal("scheduled on a terminal never shown")
		}
		mount := func() *tester { return newTester(func() { show(x) }, 640, 360) }
		old := mount()
		next := mount()
		old.Close()
		if c, _, _, _ := compressionState(x); c != nil {
			t.Fatal("the old window started compression after a move")
		}
		x.Feed([]byte("\x1b[?1049hfull screen"))
		next.Close()
		c, cTimer, _, _ := compressionState(x)
		if c == nil || cTimer == nil {
			t.Fatal("missed scrollback behind the alternate screen")
		}
		next = mount()
		x.compress(c)
		if cTimer.Stop() {
			t.Fatal("old timer still armed after remount")
		}
		next.Close()
		last, lastTimer, _, _ := compressionState(x)
		if last == nil || last == c {
			t.Fatal("reused the old compression")
		}
		x.compress(c)
		if cTimer.Stop() {
			t.Fatal("old timer restarted after another unmount")
		}
		x.Close()
		x.compress(last)
		if got, _, _, _ := compressionState(x); lastTimer.Stop() || got != nil {
			t.Fatal("still compressing after Close")
		}
	})
}
