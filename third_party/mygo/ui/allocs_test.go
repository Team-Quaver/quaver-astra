package ui

import (
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

// allocsPerRun is testing.AllocsPerRun for the tests that count what code
// allocates, which counts what the whole process allocates: the runtime's
// cleanup goroutines allocate too, as they let go of what earlier tests
// left once a collection finds it unreachable (the engines and fonts of
// Testers' text systems, which purego's calls allocate to release), and a
// collection may come while it counts. So none comes while it counts, and
// the cleanups and finalizers of what the last one found run before.
// Parallel tests count one at a time, as each turns collections back on.
func allocsPerRun(t testing.TB, runs int, f func()) float64 {
	t.Helper()
	counting.Lock()
	defer counting.Unlock()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	// It sweeps every span before it returns, queuing the cleanups and
	// finalizers of what it found.
	runtime.GC()
	wait.Until(t, "the cleanups and finalizers queued to run", cleanupsDone)
	return testing.AllocsPerRun(runs, f)
}

var counting sync.Mutex

// cleanupsDone reports whether the runtime ran the cleanups and finalizers
// it queued.
func cleanupsDone() bool {
	s := []metrics.Sample{
		{Name: "/gc/cleanups/queued:cleanups"}, {Name: "/gc/cleanups/executed:cleanups"},
		{Name: "/gc/finalizers/queued:finalizers"}, {Name: "/gc/finalizers/executed:finalizers"},
	}
	metrics.Read(s)
	return s[1].Value.Uint64() >= s[0].Value.Uint64() && s[3].Value.Uint64() >= s[2].Value.Uint64()
}
