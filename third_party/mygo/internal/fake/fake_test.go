package fake

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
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
