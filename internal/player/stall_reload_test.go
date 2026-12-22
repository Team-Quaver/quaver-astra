package player

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// stallTestEngine 在 fakeEngine 之上补出引擎输出健康信号与会话重建钩子，
// 模拟 Liino 输出会话卡死（Start 成功但设备不拉流）与重建后恢复。
type stallTestEngine struct {
	*fakeEngine

	hmu       sync.Mutex
	frames    uint64
	buffered  time.Duration
	resets    int
	recoverAt int
	advance   uint64
	resetHook func(*stallTestEngine) error
}

func (e *stallTestEngine) OutputHealth() (uint64, time.Duration) {
	e.hmu.Lock()
	defer e.hmu.Unlock()
	// recoverAt 之后的「新会话」正常拉流：每观测一次推进一段帧数。
	if e.recoverAt > 0 && e.loadedCount() >= e.recoverAt {
		e.frames += e.advance
	}
	return e.frames, e.buffered
}

func (e *stallTestEngine) ResetSession() error {
	e.hmu.Lock()
	e.resets++
	hook := e.resetHook
	e.hmu.Unlock()
	if hook != nil {
		return hook(e)
	}
	return nil
}

func (e *stallTestEngine) resetCount() int {
	e.hmu.Lock()
	defer e.hmu.Unlock()
	return e.resets
}

func (e *stallTestEngine) setOutput(frames uint64, buffered time.Duration) {
	e.hmu.Lock()
	e.frames, e.buffered = frames, buffered
	e.hmu.Unlock()
}

func shortenStallTimers(t *testing.T) {
	t.Helper()
	oldDetect, oldGrace := stallDetectTimeout, stallSeekGrace
	stallDetectTimeout = 50 * time.Millisecond
	stallSeekGrace = 260 * time.Millisecond
	t.Cleanup(func() {
		stallDetectTimeout, stallSeekGrace = oldDetect, oldGrace
	})
}

// 等超过一个检测窗口，让 tick 能确认帧数确实没有前进。
func stallWait() { time.Sleep(stallDetectTimeout + 30*time.Millisecond) }

func newStallPlayer(t *testing.T, eng Engine) *Player {
	t.Helper()
	p := New(&liveBackend{loggedIn: true}, eng, fakePrefs{})
	t.Cleanup(func() { p.Close() })
	return p
}

func startStallSong(t *testing.T, p *Player, eng *stallTestEngine, queue ...Song) {
	t.Helper()
	if len(queue) == 0 {
		queue = []Song{{Mid: "a", SongID: 1, SongType: 1, Interval: 100}}
	}
	p.PlayList(queue, 0)
	wait(t, func() bool { return eng.loadedCount() >= 1 && !p.Loading() })
	p.tick() // 建立第一拍基线
}

// 用户反馈：界面在走、不报错、不出声；病根是 Liino 设备会话卡住后不再
// 拉流，而 player 只等自然播完，永远不会重新起播。这条守住在非暂停态
// 管道有缓冲却没有输出帧时，必须重建引擎会话并重新取流，且之后真的恢复
// 推进输出帧。
func TestStallReloadsWhenNoOutputFrames(t *testing.T) {
	shortenStallTimers(t)
	base := &fakeEngine{}
	eng := &stallTestEngine{fakeEngine: base, buffered: time.Second, recoverAt: 2, advance: 240}
	p := newStallPlayer(t, eng)
	startStallSong(t, p, eng)

	stallWait()
	p.tick()

	wait(t, func() bool {
		return eng.resetCount() == 1 && eng.loadedCount() >= 2 && !p.Loading()
	})
	if got := p.Error(); got != "" {
		t.Fatalf("stall recovery reported error: %s", got)
	}
	// 重建后新会话恢复输出帧，后续心跳不再触发第二次重载。
	beforeFrames, _ := eng.OutputHealth()
	time.Sleep(20 * time.Millisecond)
	p.tick()
	afterFrames, _ := eng.OutputHealth()
	if afterFrames <= beforeFrames {
		t.Fatalf("output frames did not advance after session rebuild: %d -> %d", beforeFrames, afterFrames)
	}
	stallWait()
	p.tick()
	if got := eng.resetCount(); got != 1 {
		t.Fatalf("healthy rebuilt session was rebuilt again: resets=%d", got)
	}
}

// 用户反馈：暂停/切歌加载/自然播完/拖动进度时不能因为帧数短暂不动就被
// 当成停摆重载——那会把用户主动暂停的曲目重新放出声、把 seek 打断。这条
// 守住非播放态与 seek 宽限期都不触发停摆重载。
func TestStallDoesNotTriggerOutsidePlaybackOrDuringSeek(t *testing.T) {
	shortenStallTimers(t)
	t.Run("paused", func(t *testing.T) {
		eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
		p := newStallPlayer(t, eng)
		startStallSong(t, p, eng)
		p.Pause()
		stallWait()
		p.tick()
		if eng.resetCount() != 0 || p.Error() != "" {
			t.Fatalf("paused player triggered stall reload: resets=%d err=%q", eng.resetCount(), p.Error())
		}
	})
	t.Run("loading", func(t *testing.T) {
		eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
		p := newStallPlayer(t, eng)
		startStallSong(t, p, eng)
		p.mu.Lock()
		p.loading = true
		p.mu.Unlock()
		stallWait()
		p.tick()
		p.mu.Lock()
		p.loading = false
		p.mu.Unlock()
		if eng.resetCount() != 0 || p.Error() != "" {
			t.Fatalf("loading player triggered stall reload: resets=%d err=%q", eng.resetCount(), p.Error())
		}
	})
	t.Run("ended", func(t *testing.T) {
		eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
		p := newStallPlayer(t, eng)
		startStallSong(t, p, eng)
		eng.setEOF()
		stallWait()
		p.tick()
		if eng.resetCount() != 0 {
			t.Fatalf("ended track triggered stall session rebuild: resets=%d", eng.resetCount())
		}
	})
	t.Run("seeking", func(t *testing.T) {
		eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
		p := newStallPlayer(t, eng)
		startStallSong(t, p, eng)
		p.SeekTo(0.5)
		// 还在 seek 宽限期内，即使超过普通检测窗口也不能当成停摆。
		time.Sleep(stallDetectTimeout + 30*time.Millisecond)
		p.tick()
		if eng.resetCount() != 0 || p.Error() != "" {
			t.Fatalf("seek grace triggered stall reload: resets=%d err=%q", eng.resetCount(), p.Error())
		}
	})
	t.Run("user_stop", func(t *testing.T) {
		eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
		p := newStallPlayer(t, eng)
		startStallSong(t, p, eng)
		p.ClearQueue()
		stallWait()
		p.tick()
		if eng.resetCount() != 0 || p.Error() != "" {
			t.Fatalf("user stop triggered stall reload: resets=%d err=%q", eng.resetCount(), p.Error())
		}
	})
}

// 用户反馈：不能靠无限重载把界面卡在半死状态，也不能因为设备一直不出声
// 就把整条队列自动跳光。这条守住单曲自动重载最多 2 次，仍无输出就停手，
// 留下可读中文错误并保留当前队列位置。
func TestStallReloadStopsAfterTwoAttempts(t *testing.T) {
	shortenStallTimers(t)
	eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second}
	p := newStallPlayer(t, eng)
	queue := []Song{
		{Mid: "a", SongID: 1, SongType: 1, Interval: 100},
		{Mid: "b", SongID: 2, SongType: 1, Interval: 100},
	}
	startStallSong(t, p, eng, queue...)

	for attempt := 1; attempt <= 2; attempt++ {
		before := eng.loadedCount()
		stallWait()
		p.tick()
		wait(t, func() bool {
			return eng.resetCount() == attempt && eng.loadedCount() == before+1 && !p.Loading()
		})
		// 新起播会话建立基线，下一轮停摆才会再触发。
		p.tick()
	}

	before := eng.loadedCount()
	stallWait()
	p.tick()
	if p.Error() == "" {
		t.Fatalf("stall after 2 reloads did not surface an error (loading=%v playing=%v)", p.Loading(), p.Playing())
	}
	if !strings.Contains(p.Error(), "输出") || !strings.Contains(p.Error(), "重载") {
		t.Fatalf("error is not a readable Chinese stall explanation: %q", p.Error())
	}
	if p.Index() != 0 || p.QueueLen() != 2 {
		t.Fatalf("stall give-up moved the queue: index=%d len=%d", p.Index(), p.QueueLen())
	}
	if eng.resetCount() != 2 || eng.loadedCount() != before {
		t.Fatalf("stall keep try reloading after give-up: resets=%d loaded=%d->%d", eng.resetCount(), before, eng.loadedCount())
	}
	stallWait()
	p.tick()
	if eng.resetCount() != 2 || eng.loadedCount() != before {
		t.Fatalf("after give-up tick kept retrying: resets=%d loaded=%d->%d", eng.resetCount(), before, eng.loadedCount())
	}
}

// 用户反馈：设备卡死时如果管道里本来就没有缓冲（网络/解码侧断流），
// 不该先销毁引擎会话——那是管道有货却没人拉的输出停摆才做的重活。这条
// 守住管道为空时只重新走起播链，ResetSession 次数为 0，但重载上限仍生效。
func TestStallWithEmptyBufferReloadsWithoutSessionReset(t *testing.T) {
	shortenStallTimers(t)
	eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: 0}
	p := newStallPlayer(t, eng)
	startStallSong(t, p, eng)

	for attempt := 1; attempt <= 2; attempt++ {
		before := eng.loadedCount()
		stallWait()
		p.tick()
		wait(t, func() bool {
			return eng.loadedCount() == before+1 && !p.Loading()
		})
		if got := eng.resetCount(); got != 0 {
			t.Fatalf("empty-pipe stall reset the engine session %d times, want 0", got)
		}
		p.tick()
	}
	stallWait()
	p.tick()
	if p.Error() == "" {
		t.Fatal("empty-pipe stall after 2 reloads did not surface an error")
	}
	if eng.resetCount() != 0 {
		t.Fatalf("empty-pipe stall reset session after give-up: resets=%d", eng.resetCount())
	}
}

// probeEngine 在每次引擎调用时检查 player 的 p.mu 是否被当前调用链持有：
// TryLock 短时间拿不到说明引擎调用发生在播放器锁内，正是 FFI 线程被音频
// 驱动阻塞、UI 卡死的来源。它覆盖起播后 Play/Pause、停播 Stop、停摆会话
// 重建与重新取流 OpenURL。
type probeEngine struct {
	*stallTestEngine
	p          *Player
	vmu        sync.Mutex
	violations []string
}

func (e *probeEngine) check(name string) {
	if e.p == nil {
		return
	}
	deadline := time.Now().Add(30 * time.Millisecond)
	for {
		if e.p.mu.TryLock() {
			e.p.mu.Unlock()
			return
		}
		if time.Now().After(deadline) {
			e.vmu.Lock()
			e.violations = append(e.violations, name)
			e.vmu.Unlock()
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func (e *probeEngine) OpenURL(url string, startFrac, dur float64, autoplay bool) error {
	e.check("OpenURL")
	return e.stallTestEngine.OpenURL(url, startFrac, dur, autoplay)
}
func (e *probeEngine) Play()  { e.check("Play"); e.stallTestEngine.Play() }
func (e *probeEngine) Pause() { e.check("Pause"); e.stallTestEngine.Pause() }
func (e *probeEngine) Stop()  { e.check("Stop"); e.stallTestEngine.Stop() }
func (e *probeEngine) ResetSession() error {
	e.check("ResetSession")
	return e.stallTestEngine.ResetSession()
}
func (e *probeEngine) OutputHealth() (uint64, time.Duration) {
	e.check("OutputHealth")
	return e.stallTestEngine.OutputHealth()
}
func (e *probeEngine) takeViolations() []string {
	e.vmu.Lock()
	defer e.vmu.Unlock()
	out := append([]string(nil), e.violations...)
	e.violations = nil
	return out
}

// 用户反馈：卡顿/切歌时界面冻结。病根是 player 在持有 p.mu 时调用引擎
// （起播后的 Play/Pause、停播 Stop、停摆重载的 ResetSession/OpenURL）；
// 引擎打开/关闭设备可能阻塞，整条 UI 线程跟着停。这条守住这些路径的
// 引擎调用都在 p.mu 之外。
func TestPlayerEngineCallsOutsidePlayerLock(t *testing.T) {
	shortenStallTimers(t)
	eng := &stallTestEngine{fakeEngine: &fakeEngine{}, buffered: time.Second, recoverAt: 2, advance: 240}
	probe := &probeEngine{stallTestEngine: eng}
	p := newStallPlayer(t, probe)
	probe.p = p

	startStallSong(t, p, eng)
	if got := probe.takeViolations(); len(got) != 0 {
		t.Fatalf("engine called while holding p.mu during start: %v", got)
	}
	p.Pause()
	p.Play()
	if got := probe.takeViolations(); len(got) != 0 {
		t.Fatalf("engine called while holding p.mu during pause/play: %v", got)
	}
	// 续播打开了 seek 同样的宽限期，等它过去再建立新的停摆基线。
	time.Sleep(stallSeekGrace)
	p.tick()
	stallWait()
	p.tick()
	wait(t, func() bool {
		return eng.resetCount() == 1 && eng.loadedCount() >= 2 && !p.Loading()
	})
	if got := probe.takeViolations(); len(got) != 0 {
		t.Fatalf("engine called while holding p.mu during stall reload: %v", got)
	}

	p.ClearQueue()
	if got := probe.takeViolations(); len(got) != 0 {
		t.Fatalf("engine called while holding p.mu during stop: %v", got)
	}
}

// 用户反馈：载入失败收手时界面也会冻结。failWithErr 收手路径原先在
// p.mu 内调用 eng.Stop()，设备/驱动阻塞时 UI 线程跟着停。这条守住失败
// 收手的 Stop 也在锁外，且错误仍能正常显示。
func TestFailWithErrStopsEngineOutsideLock(t *testing.T) {
	base := &fakeEngine{
		fatalURL: map[string]string{
			"http://x/bad/320": "输出设备拒绝打开",
		},
	}
	eng := &stallTestEngine{fakeEngine: base, buffered: time.Second}
	probe := &probeEngine{stallTestEngine: eng}
	p := newStallPlayer(t, probe)
	probe.p = p
	p.PlayList([]Song{{Mid: "bad", SongID: 9, SongType: 1, Interval: 100}}, 0)
	wait(t, func() bool { return p.Error() != "" && !p.Loading() })
	if got := p.Error(); !strings.Contains(got, "输出设备拒绝打开") {
		t.Fatalf("unexpected failure message: %q", got)
	}
	if got := probe.takeViolations(); len(got) != 0 {
		t.Fatalf("engine called while holding p.mu during failure stop: %v", got)
	}
}
