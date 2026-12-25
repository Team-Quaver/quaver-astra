//go:build !mygo_noinspector

package ui

import (
	"bytes"
	"log"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/wait"
)

// A signal read or written on a goroutine is logged with its place, once,
// and listed among the issues; on the main thread it is not.
func TestInspectorSignalsOffMain(t *testing.T) {
	n := NewSignal(0)
	tt := NewTester(func() { Textf("n %d", n) }, 1000, 600)
	defer tt.Close()
	var elsewhere atomic.Bool
	host, hook := windowsMain.Load(), reactive.UsedOffMain
	windowsMain.Store(&graphHost{
		post:   func(func()) bool { return false },
		isMain: func() bool { return !elsewhere.Load() },
	})
	reactive.UsedOffMain = nil
	seen, order := inspOffMain.seen, inspOffMain.order
	inspOffMain.seen, inspOffMain.order = nil, nil
	var logged bytes.Buffer
	w := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() {
		log.SetOutput(w)
		windowsMain.Store(host)
		reactive.UsedOffMain = hook
		inspOffMain.seen, inspOffMain.order = seen, order
	})
	attachInspector(&windowHost{e: tt.e, conn: &surface.Conn{DevTools: true}})
	in := tt.e.insp.(*inspector)

	n.Get()
	n.Set(1)
	if logged.Len() > 0 {
		t.Fatalf("logged on the main thread: %s", logged.String())
	}
	// One goroutine at a time, waited for: the test breaks nothing.
	done := make(chan struct{})
	elsewhere.Store(true)
	go func() {
		defer close(done)
		for i := range 3 {
			n.Get()
			n.Set(i + 2)
		}
	}()
	wait.For(t, "the goroutine", done)
	elsewhere.Store(false)

	lines := strings.Split(strings.TrimSpace(logged.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "reads a signal on a goroutine") || !strings.Contains(lines[1], "writes a signal on a goroutine") {
		t.Fatalf("logged %q, want one read and one write", lines)
	}
	for _, l := range lines {
		if !strings.Contains(l, "inspector_offmain_test.go:") {
			t.Errorf("%q does not name the place", l)
		}
	}
	openInspector(tt, in)
	tt.Click("Issues")
	for _, want := range []string{"A signal is read on a goroutine at ", "A signal is written on a goroutine at "} {
		found := false
		for _, s := range shownTexts(tt) {
			found = found || strings.HasPrefix(s, want)
		}
		if !found {
			t.Errorf("the Issues tab is missing %q: %q", want, shownTexts(tt))
		}
	}
}
