package ui

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Timers are the view's clock: an animation loop is a timer that schedules
// the next frame, and a chain that keeps rescheduling itself faster than the
// window can paint saturates the main thread while looking like a freeze.
// MYGO_TIMER_STATS=1 prints, once a second, how many timers were scheduled,
// grouped by delay and by the code that scheduled them, so such a chain can
// be found by name.
// 环境在 main 里才设得上，包初始化时读不到：第一次调度时再问一次。
var timerStatsOn = sync.OnceValue(func() bool { return os.Getenv("MYGO_TIMER_STATS") == "1" })

type timerStatKey struct {
	delay time.Duration
	where string
}

var timerStats struct {
	sync.Mutex
	counts map[timerStatKey]int
	total  int
	since  time.Time
}

// noteTimer records a scheduled timer for MYGO_TIMER_STATS.
func noteTimer(d time.Duration) {
	if !timerStatsOn() {
		return
	}
	// 0: noteTimer, 1: schedule, 2: After, 3: the code that asked for it.
	where := "?"
	pcs := make([]uintptr, 8)
	if n := runtime.Callers(3, pcs[:]); n > 0 {
		it := runtime.CallersFrames(pcs[:n])
		fr, _ := it.Next() // schedule
		fr, _ = it.Next()
		fr, more := it.Next() // the caller of After
		if more || fr.Function != "" {
			where = shortName(fr.Function) + " " + trimFile(fr.File) + ":" + fmt.Sprint(fr.Line)
		}
	}

	timerStats.Lock()
	defer timerStats.Unlock()
	if timerStats.counts == nil {
		timerStats.counts = map[timerStatKey]int{}
		timerStats.since = time.Now()
	}
	timerStats.counts[timerStatKey{bucket(d), where}]++
	timerStats.total++
	now := time.Now()
	if now.Sub(timerStats.since) < time.Second {
		return
	}
	secs := now.Sub(timerStats.since).Seconds()
	type row struct {
		k timerStatKey
		n int
	}
	rows := make([]row, 0, len(timerStats.counts))
	for k, n := range timerStats.counts {
		rows = append(rows, row{k, n})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].n > rows[j].n })
	fmt.Fprintf(os.Stderr, "[timer] %d scheduled in %.1fs (%.0f/s)\n", timerStats.total, secs, float64(timerStats.total)/secs)
	for i, r := range rows {
		if i == 8 {
			break
		}
		fmt.Fprintf(os.Stderr, "[timer]   %5.0f/s  %s  %s\n", float64(r.n)/secs, r.k.delay, r.k.where)
	}
	timerStats.counts = map[timerStatKey]int{}
	timerStats.total = 0
	timerStats.since = now
}

func bucket(d time.Duration) time.Duration {
	switch {
	case d < 20*time.Millisecond:
		return 16 * time.Millisecond
	case d < 40*time.Millisecond:
		return 33 * time.Millisecond
	default:
		return d.Round(10 * time.Millisecond)
	}
}

func trimFile(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

func shortName(fn string) string {
	if i := strings.LastIndex(fn, "/"); i >= 0 {
		fn = fn[i+1:]
	}
	return fn
}
