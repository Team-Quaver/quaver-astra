package ui

import (
	"runtime"
	"strings"
	"sync"
)

// testTurns are the tests that have the signals' graph, which is the
// process's (one reactive graph, used on one goroutine at a time): a stack
// of a test and the subtests of it that took a turn as it held one, the
// last of them using the graph now.
var testTurns struct {
	mu      sync.Mutex
	changed *sync.Cond
	held    []testTurn
}

// testTurn is a test that has the graph, and how many times it took it.
type testTurn struct {
	name  string
	times int
}

// TakeTurn has the test t, which runs in parallel with others
// (t.Parallel), use the signals' graph alone until it ends: Testers,
// Recorders and signals. It waits for the tests that took it before to
// end. Tests that run in parallel use the same graph, the process's, so
// each one that makes a Tester, a Recorder or a signal calls it first:
//
//	func TestCounter(t *testing.T) {
//		t.Parallel()
//		ui.TakeTurn(t)
//		tt := ui.NewTester(counter, 200, 100)
//		…
//	}
//
// Such tests run in turn, while those that do not use the graph run
// beside them; tests that do not call t.Parallel run one at a time and
// need no turn. A subtest takes a turn while its test holds one, and
// keeps it from the test's other subtests. A test whose subtests run in
// parallel takes no turn itself, as they could not run until it ends.
//
// t is a *testing.T or *testing.B (testing.TB).
func TakeTurn(t interface {
	Name() string
	Cleanup(func())
}) {
	name := t.Name()
	p := &testTurns
	p.mu.Lock()
	if p.changed == nil {
		p.changed = sync.NewCond(&p.mu)
	}
	for {
		n := len(p.held)
		if n > 0 && p.held[n-1].name == name {
			p.held[n-1].times++
			break
		}
		if n == 0 || strings.HasPrefix(name, p.held[n-1].name+"/") {
			p.held = append(p.held, testTurn{name: name, times: 1})
			break
		}
		p.changed.Wait()
	}
	p.mu.Unlock()
	t.Cleanup(func() { endTurn(name) })
}

// endTurn gives back a turn the test name took.
func endTurn(name string) {
	p := &testTurns
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.held)
	if n == 0 || p.held[n-1].name != name {
		// A subtest that took a turn ends before its test does.
		panic("ui: the turn of " + name + " ended while another test had the graph")
	}
	if p.held[n-1].times--; p.held[n-1].times == 0 {
		p.held = p.held[:n-1]
		p.changed.Broadcast()
	}
}

// testersBusy is the goroutine making Testers' frames, as deep as they
// nest (a Tester made in a view of another's): one at a time, as tests
// run one at a time, or in turn (TakeTurn).
var testersBusy struct {
	mu    sync.Mutex
	g     uint64
	depth int
	// stack holds the start of a stack trace, which tells the goroutine
	// (goroutineID).
	stack [32]byte
}

// testerBusy marks a Tester's frame as under way, and returns the
// function marking it done. A Tester of another goroutine making one at
// the same time panics, telling why: tests that run in parallel, and do
// not take turns, share the signals' graph.
func testerBusy() func() {
	b := &testersBusy
	b.mu.Lock()
	g := goroutineID(b.stack[:])
	if b.depth > 0 && b.g != g {
		b.mu.Unlock()
		panic("ui: Testers of two tests ran at once: tests that run in parallel (t.Parallel) and use Testers, Recorders or signals call ui.TakeTurn(t) first, as the signals' graph is the process's")
	}
	b.g = g
	b.depth++
	b.mu.Unlock()
	return testerDone
}

func testerDone() {
	b := &testersBusy
	b.mu.Lock()
	b.depth--
	b.mu.Unlock()
}

// goroutineID returns the number of the calling goroutine, as its stack
// trace begins ("goroutine 18 [running]:"), written in buf: one that
// outlives the call, so that finding it allocates nothing.
func goroutineID(buf []byte) uint64 {
	n := runtime.Stack(buf, false)
	var id uint64
	for _, c := range buf[len("goroutine "):n] {
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + uint64(c-'0')
	}
	return id
}
