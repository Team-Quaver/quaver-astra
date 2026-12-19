package style

import (
	"runtime"
	"testing"
)

// The same tracks make the same TrackList while one is held, and the
// lists no style holds go: Tracks holds them weakly.
func TestTracksWeak(t *testing.T) {
	a := Tracks(Fixed(220), Fr(1))
	if b := Tracks(Fixed(220), Fr(1)); a != b {
		t.Fatal("the same tracks made two TrackLists")
	}
	if c := Tracks(Fixed(221), Fr(1)); a == c {
		t.Fatal("other tracks made the same TrackList")
	}
	for i := range 1000 {
		Tracks(Fixed(float32(1000 + i)))
	}
	// Until the entries' cleanups ran: each GC queues those of the lists
	// it collected, and they run on a goroutine of the runtime.
	for i := 0; ; i++ {
		runtime.GC()
		trackLists.Lock()
		n := len(trackLists.m)
		trackLists.Unlock()
		if n < 100 {
			break
		}
		if i == 1000 {
			t.Fatalf("%d lists of tracks kept after their TrackLists went", n)
		}
		runtime.Gosched()
	}
	if b := Tracks(Fixed(220), Fr(1)); a != b {
		t.Fatal("a held TrackList's tracks made another")
	}
}
