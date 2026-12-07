package appui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// diagEnabled 打开诊断：播放中长时间没有新帧时，把 goroutine 栈写进日志
// （也就是崩溃落盘那份 run.log），用来区分“主线程卡住”和“根本没在画帧”。
// 平时关闭，只有 QUAVER_DIAG=1 时才跑，不会影响正常使用。
var diagEnabled = os.Getenv("QUAVER_DIAG") == "1"

// startFreezeWatchdog 每秒看一次帧计数：正在播放却连续 5 秒没有新帧，
// 说明界面卡住了（或者窗口被判定为不可见而停止绘制），此时 dump 一次
// goroutine 栈；恢复出帧后重新计数，最多 30 秒 dump 一次。
func (a *App) startFreezeWatchdog() {
	if !diagEnabled || a.frame == nil {
		return
	}
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last := -1
		idle := 0
		var lastDump time.Time
		for range tick.C {
			frames := ui.Untrack(func() int { return a.frame.Get() })
			playing := a.PL != nil && a.PL.Playing()
			fmt.Fprintf(os.Stderr, "[diag] tick frames=%d playing=%v\n", frames, playing)
			if frames != last {
				if idle > 0 {
					fmt.Fprintf(os.Stderr, "[diag] 界面恢复出帧（停了约 %d 秒）\n", idle)
				}
				last, idle = frames, 0
				continue
			}
			if !playing {
				idle = 0
				continue
			}
			idle++
			if idle != 5 || time.Since(lastDump) < 30*time.Second {
				continue
			}
			lastDump = time.Now()
			// 窗口被别的窗口盖住时 MyGo 会主动停止出帧，这是正常行为；
			// 记下可见性/最小化状态，日志才能区分“被遮住”和“真卡死”。
			visible, minimized := true, false
			if a.Win != nil {
				visible, minimized = a.Win.IsVisible(), a.Win.IsMinimized()
			}
			fmt.Fprintf(os.Stderr, "[diag] 播放中连续 5 秒没有新帧：frames=%d visible=%v minimized=%v，转储 goroutine 栈\n", frames, visible, minimized)
			_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
		}
	}()
}

// diagNoteInvalidate 统计 invalidate 频率与调用者：每秒打印一次前几名，
// 找出是谁在每帧触发整棵视图重建。只在 QUAVER_DIAG=1 时被调用。
var (
	diagInvMu   sync.Mutex
	diagInvN    int
	diagInvFreq = map[string]int{}
	diagInvLast = time.Now()
)

func diagNoteInvalidate() {
	var pcs [10]uintptr
	n := runtime.Callers(2, pcs[:])
	var key string
	if n > 1 {
		it := runtime.CallersFrames(pcs[1:n])
		for i := 0; i < 6; i++ {
			fr, more := it.Next()
			if i > 0 {
				key += " <- "
			}
			key += filepath.Base(fr.Function) + ":" + lineOf(fr)
			if !more {
				break
			}
		}
	}
	diagInvMu.Lock()
	diagInvN++
	diagInvFreq[key]++
	if time.Since(diagInvLast) < time.Second {
		diagInvMu.Unlock()
		return
	}
	total := diagInvN
	type kv struct {
		k string
		v int
	}
	var top []kv
	for k, v := range diagInvFreq {
		top = append(top, kv{k, v})
	}
	diagInvN, diagInvFreq, diagInvLast = 0, map[string]int{}, time.Now()
	diagInvMu.Unlock()
	sort.Slice(top, func(i, j int) bool { return top[i].v > top[j].v })
	fmt.Fprintf(os.Stderr, "[diag] invalidate %d 次/秒\n", total)
	for i := 0; i < len(top) && i < 4; i++ {
		fmt.Fprintf(os.Stderr, "[diag]   %4d  %s\n", top[i].v, top[i].k)
	}
}

func lineOf(f runtime.Frame) string {
	return fmt.Sprintf("%s:%d", filepath.Base(f.File), f.Line)
}

var (
	diagNotifyMu  sync.Mutex
	diagNotifyN   int
	diagNotifyLas = time.Now()
)

func diagNoteNotify() {
	diagNotifyMu.Lock()
	defer diagNotifyMu.Unlock()
	diagNotifyN++
	if time.Since(diagNotifyLas) >= time.Second {
		fmt.Fprintf(os.Stderr, "[diag] notify %d 次/秒\n", diagNotifyN)
		diagNotifyN, diagNotifyLas = 0, time.Now()
	}
}

var (
	diagBuildMu   sync.Mutex
	diagBuildN    int
	diagBuildSum  time.Duration
	diagBuildMax  time.Duration
	diagBuildLast = time.Now()
)

// diagNoteBuild 统计整棵视图重建的次数与耗时（诊断用）。
func diagNoteBuild(d time.Duration) {
	if !diagEnabled {
		return
	}
	diagBuildMu.Lock()
	defer diagBuildMu.Unlock()
	diagBuildN++
	diagBuildSum += d
	if d > diagBuildMax {
		diagBuildMax = d
	}
	if time.Since(diagBuildLast) >= time.Second {
		fmt.Fprintf(os.Stderr, "[diag] rebuild %d 次/秒  平均 %.1fms  最慢 %.1fms  占用 %.0f%%\n",
			diagBuildN,
			float64(diagBuildSum.Microseconds())/1000/float64(diagBuildN),
			float64(diagBuildMax.Microseconds())/1000,
			100*float64(diagBuildSum)/float64(time.Since(diagBuildLast)))
		diagBuildN, diagBuildSum, diagBuildMax, diagBuildLast = 0, 0, 0, time.Now()
	}
}
