//go:build unix

package mygo

import (
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

// systemEndsProcess is true where the system, not the user, ends apps
// (iOS, Android): there SIGTERM is the system ending the process, which
// must be gone before its grace runs out or it is killed (and reported as
// a crash). A phone's quit leaves the process to the system, so SIGTERM
// cannot go through Quit there.
var systemEndsProcess = runtime.GOOS == "ios" || runtime.GOOS == "android"

// termGrace is how long the app has to finish once the system sent
// SIGTERM, before it ends without finishing: a main thread that is stuck
// (seen waiting on the Objective-C runtime lock while the Mac pages its
// libraries back in) must not keep the process past the system's grace.
var termGrace = 2 * time.Second

// quitOnSignals makes SIGINT and SIGTERM quit the application like Quit, so
// quit listeners run (and can cancel). A second signal exits right away.
// Where the system ends apps, SIGTERM ends the process instead.
func quitOnSignals() {
	ch := make(chan os.Signal, 1)
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGTERM} {
		// Keep signals ignored by the parent, e.g. SIGINT for background jobs.
		if !signal.Ignored(s) {
			signal.Notify(ch, s)
		}
	}
	go func() {
		s := <-ch
		if systemEndsProcess && s == syscall.SIGTERM {
			endBySystem()
			return
		}
		App.Quit()
		s = <-ch
		os.Exit(128 + int(s.(syscall.Signal)))
	}()
}

// endBySystem runs what the system's own termination runs (the session's
// end, then finish) on the main thread, waits for it at most termGrace,
// and ends the process by SIGTERM, as the system asked.
func endBySystem() {
	done := make(chan struct{})
	if postMain(func() {
		defer close(done)
		appHandler{}.Terminating()
	}) {
		select {
		case <-done:
		case <-time.After(termGrace):
		}
	}
	dieBySIGTERM()
}

// dieBySIGTERM ends the process by SIGTERM's default action: no atexit
// handlers, which could wait on the lock a stuck main thread holds.
func dieBySIGTERM() {
	signal.Reset(syscall.SIGTERM)
	_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	// The signal is delivered asynchronously.
	time.Sleep(time.Second)
	os.Exit(128 + int(syscall.SIGTERM))
}
