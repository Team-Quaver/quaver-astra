// Package audio 是基于 Liino 的原生播放引擎。
//
// Liino（third_party/Liino）是 Quaver 的纯 Go 音频管线：解码、DSP、缓冲与
// 系统输出全部在本进程内完成，没有 mpv 子进程、没有 IPC、没有 CGO。
//
//	FFmpeg / 平台解码器 → 48 kHz float32 → DSP → 环形缓冲 → PipeWire / WASAPI / Core Audio
//
// 这就是 Liino 的 Native 模式：音频会话属于本进程（Windows 上按应用捕获
// 才能只录到 Astra 自己的声音），输出直连系统音频服务。解码后端留空，由
// Liino 按平台选择：Linux 走 decode/native（ffgo 动态加载系统 FFmpeg），
// Windows 优先 WinRT（MediaSource/AudioGraph），WMF 兜底，缺容器时再回退
// ffgo；macOS 优先 AVFoundation，缺容器时再回退 ffgo。
//
// 本包把 Liino 的 Player 适配成 player.Engine：载入/失败以事件回报，位置
// 取 Liino 的高精度时钟，其余行为与旧引擎保持一致（player 不感知后端）。
package audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/audio/fade"
	"github.com/team-quaver/liino"
	"github.com/team-quaver/liino/decode"
)

// appName 是系统混音器里显示的名字；Windows 按应用捕获依赖它保持稳定。
const appName = "Quaver Astra"

// eventBuffer 是事件订阅队列长度。事件只用来翻转少量状态位，溢出时
// Liino 会丢弃最旧的，不影响正确性。
const eventBuffer = 64

// Engine 实现 player.Engine，把 Liino 的 Player 包装为异步载入引擎。
//
// 并发模型：Liino 的 Open/Seek/SetVolume 都是非阻塞的，事件在独立
// goroutine 里汇入本地状态；所有本地字段由 mu 保护。任何方法都不会持有
// mu 去调用 Liino（避免和音频回调/解码线程互等）。
type Engine struct {
	p   *liino.Player
	cfg liino.Config // 重建会话时复用（AppName/日志/输出驱动等配置）
	// adaptiveRate/switchDeviceRate 记住运行期设置：Liino 的 Set 只改当前
	// Player，重建底层会话时必须把最新策略带给新 Player。
	adaptiveRate     bool
	switchDeviceRate bool

	// openMu 串行化载入与停止：载入代数必须在 Open 之前就确定下来，
	// 否则本地文件「事件先于 Open 返回」时 KindLoaded 会被当成旧代丢掉。
	openMu sync.Mutex

	mu           sync.Mutex
	initErr      error  // 构造失败（解码后端/配置不可用）；此后所有载入直接判死
	active       bool   // 当前是否有一次载入在等结果（Stop 后置 false）
	gen          uint64 // 当前载入代数，只采纳同代事件
	loaded       bool   // 本次载入已成形（KindLoaded）
	loadErr      string // 本次载入失败原因（空 = 正常）
	loadErrFatal bool   // 失败与音质档位无关（解码后端/输出设备不可用）
	wantPaused   bool   // 本地暂停意图（对齐旧引擎：本地 + 播放器状态取或）
	volume       float64
	formatHint   string // 下一次 Open 的容器提示（见 SetFormatHint）
	closed       bool
	obs          func()
	fade         *fade.Envelope
	fadeStarted  bool // 本次载入是否已经触发过起播淡入

	events <-chan liino.Event
	cancel func()
	done   chan struct{}
}

// Options 是音频输出时钟策略。
type Options struct {
	// AdaptiveRate 保留解码器的源采样率，不再固定重采样到 48 kHz。
	// Liino 会在换曲时按新采样率重建输出会话。
	AdaptiveRate bool
	// SwitchDeviceRate 进一步请求 PipeWire 把图/硬件时钟切到源采样率
	// （node.rate）。只有 AdaptiveRate 开启时才有意义；关闭时由 PipeWire
	// 负责重采样，启动更快、兼容性更好。
	SwitchDeviceRate bool
}

// New 构造原生引擎（默认固定 48 kHz）。它不打开音频设备：Liino 在首次
// 真正出声时才建立输出会话，因此无声卡的机器也能正常构造（载入时报错并
// 走降档/停止逻辑）。
func New() *Engine { return NewWithOptions(Options{}) }

// NewWithOptions 按给定的采样率策略构造原生引擎。
func NewWithOptions(opts Options) *Engine { return newEngine(defaultConfig(opts)) }

func defaultConfig(opts Options) liino.Config {
	cfg := liino.Config{
		// Decoder 留空 = 按源自动选择：Linux 的 native（ffgo）、Windows 的
		// WinRT/WMF、macOS 的 AVF，OS 解不了的容器再回退 ffgo。显式写
		// "ffgo" 可把整条链钉死在 native 后端（见 liino.decode.native）。
		AppName:          appName,
		StreamName:       appName,
		AdaptiveRate:     opts.AdaptiveRate,
		SwitchDeviceRate: opts.SwitchDeviceRate,
		// 淡入淡出由适配层统一做（与 mpv 同一套包络）。Liino 自己的
		// Stop 淡出会让 0s 档位仍然淡出 120ms，所以这里关掉。
		FadeOut: 0,
	}
	if os.Getenv("QAA_AUDIO_LOG") != "" {
		// 排障开关：把 Liino/FFmpeg 的诊断原样写到 stderr（Linux 发布版
		// 的 stderr 由 crashlog 同步落到 run.log 并镜像到终端）。
		cfg.Log = func(msg string) { fmt.Fprintln(os.Stderr, "audio:", msg) }
		return cfg
	}
	// 默认静音：拖动进度时 FLAC 的帧重同步告警是预期行为（Liino 会跳过
	// 损坏帧继续播），不能让它每拖一次就刷一遍终端。Log 非 nil 时 Liino
	// 会接管 FFmpeg 回调；没有 libffshim 的机器由 silenceFFmpegLogs 兜底。
	cfg.Log = func(string) {}
	silenceFFmpegLogs()
	return cfg
}

// newEngine 是测试钩子：允许换成 null 输出或无网络配置。
func newEngine(cfg liino.Config) *Engine {
	e := &Engine{
		volume:           1,
		done:             make(chan struct{}),
		cfg:              cfg,
		adaptiveRate:     cfg.AdaptiveRate,
		switchDeviceRate: cfg.SwitchDeviceRate,
	}
	e.fade = fade.New(e.applyFadeLevel)
	p, err := liino.New(cfg)
	if err != nil {
		e.initErr = fmt.Errorf("liino: %w", err)
		e.fade.Close()
		if e.done != nil {
			close(e.done)
		}
		return e
	}
	e.p = p
	events, cancel := p.Events(eventBuffer)
	e.events, e.cancel = events, cancel
	go e.loop(events, e.done)
	return e
}

// loop 把 Liino 事件折叠成本地状态。只采纳当前代次的事件：换歌后排队的
// 上一条载入尾巴（旧的 failed/loaded）不会污染新一次判断。事件通道和
// done 显式传入：ResetSession 换掉旧会话后，旧 loop 可能还没退出，不能再
// 去读 e.events/e.done 的最新字段。
func (e *Engine) loop(events <-chan liino.Event, done chan struct{}) {
	defer close(done)
	for ev := range events {
		e.handle(ev)
	}
}

func (e *Engine) handle(ev liino.Event) {
	e.mu.Lock()
	if e.closed || !e.active || ev.Gen < e.gen {
		e.mu.Unlock()
		return
	}
	// Liino 在「初始 seek 失败」时会自行在目标位置重建解码器（reopenIf），
	// 这会递增载入代次。那不是换歌，而是同一次载入的延续，必须跟上去；
	// 旧载入的尾巴代次只会更小，已经被上面的 < 挡掉。
	if ev.Gen > e.gen {
		e.gen = ev.Gen
	}
	notify := false
	startFade := false
	switch ev.Kind {
	case liino.KindLoaded:
		e.loaded = true
		e.loadErr, e.loadErrFatal = "", false
		notify = true
		// 解码器打开即开始淡入；真正的设备出声只比这晚一个 preroll。
		if !e.wantPaused && !e.fadeStarted {
			e.fadeStarted = true
			startFade = true
		}
	case liino.KindFailed:
		e.loadErr = ev.Err
		e.loadErrFatal = fatalError(ev.Err)
		notify = true
	case liino.KindPlaying, liino.KindPaused, liino.KindReady, liino.KindEnded, liino.KindDeviceChanged:
		if ev.Kind == liino.KindPlaying && !e.wantPaused && !e.fadeStarted {
			e.fadeStarted = true
			startFade = true
		}
		notify = true
	}
	fn := e.obs
	e.mu.Unlock()
	if startFade {
		e.fade.RampTo(1, e.fade.In(), nil)
	}
	if notify && fn != nil {
		fn()
	}
}

// fatalError 区分「这条流打不开」与「整个后端没起来」。
//
// 前者（404/410、坏的容器、CDN 超时）应该交给 player 降档重试；后者
// （没装 FFmpeg、解码后端不可用、player 已关闭）换多少档都救不回来，
// 必须让 player 停止自动跳歌。
func fatalError(msg string) bool {
	m := strings.ToLower(msg)
	for _, frag := range []string{
		"no decoder backend",
		"backend unavailable",
		"no audio driver",
		"driver unavailable",
		"player closed",
		"invalid config",
		"unsupported platform",
	} {
		if strings.Contains(m, frag) {
			return true
		}
	}
	return false
}

// SetFormatHint 记下下一次 Open 的容器提示（resolve 的 mime 优先，档位 id
// 兜底）。中继 URL（/stream/<token>）没有文件后缀，平台解码器（WinRT/WMF）
// 只能靠它选容器；FFmpeg 自己会探测，提示只是省掉一次误判。空串 = 不给提示。
//
// 提示只服务「下一次 Open」：OpenURL 取走即清空，绝不让上一首的容器名留到
// 下一首——错误的容器提示会把一条本来能探测出来的流钉死成打不开。
func (e *Engine) SetFormatHint(mime, tier string) {
	e.mu.Lock()
	e.formatHint = decodeFormatHint(mime, tier)
	e.mu.Unlock()
}

// decodeFormatHint 把 mime 收口成 Liino 的容器提示（"ogg"/"flac"/"mp3"…）。
//
// mime 是第一依据，档位 id 是第二依据（mime 偶尔缺失，或被 CDN 写成
// application/octet-stream）。认不出来就留空：宁可让解码器自己探测，也不要
// 给一个错的容器名把能播的流钉死。对齐上游 Quaver Music 的 liino-runtime。
func decodeFormatHint(mime, tier string) string {
	m := strings.ToLower(mime)
	switch {
	case strings.Contains(m, "ogg"), strings.Contains(m, "opus"):
		return "ogg"
	case strings.Contains(m, "flac"):
		return "flac"
	case strings.Contains(m, "mpeg"), strings.Contains(m, "mp3"):
		return "mp3"
	// mp4/m4a 是容器，不能映射成 "aac"（FFmpeg 的 aac demuxer 只认
	// ADTS 裸流；把它强制给 MP4/M4A 容器会直接 av_find_input_format 失败，
	// 把本来能探测出来的流钉死）。用 mov demuxer 的完整短名，WinRT 只把
	// 它当元数据上报，不受影响。裸 AAC 才给 "aac"。
	case strings.Contains(m, "mp4"), strings.Contains(m, "m4a"):
		return "mov,mp4,m4a,3gp,3g2,mj2"
	case strings.Contains(m, "aac"):
		return "aac"
	case strings.Contains(m, "wav"):
		return "wav"
	}
	switch t := strings.ToLower(tier); {
	case strings.Contains(t, "ogg"):
		return "ogg"
	case t == "atmos71":
		// 臻品全景声 7.1 实际是 12 声道 Opus（见 internal/streaminfo 的容器矩阵）
		return "ogg"
	case t == "flac", t == "master", t == "atmos2", t == "atmos51":
		return "flac"
	case t == "320", t == "128":
		return "mp3"
	}
	return ""
}

// OpenURL 异步载入 url，并从 startFrac（0..1）处开始。
//
// 与旧引擎一致：命令立刻返回，结果通过 Loaded / LoadError 回报。
func (e *Engine) OpenURL(url string, startFrac, dur float64, autoplay bool) error {
	e.openMu.Lock()
	defer e.openMu.Unlock()

	e.mu.Lock()
	// 取走即清空：哪怕这次 Open 因引擎已关闭/初始化失败提前返回，也不能
	// 把提示留给下一次载入（错误的容器提示会把能探测出来的流钉死）。
	hint := e.formatHint
	e.formatHint = ""
	if e.closed {
		e.mu.Unlock()
		return errors.New("音频引擎已关闭")
	}
	if e.initErr != nil {
		err := e.initErr
		e.mu.Unlock()
		return err
	}
	p := e.p
	e.mu.Unlock()

	// Open 会做一次 nextLoad()，所以本次载入的代数就是当前代数 + 1。
	// 在调用前就登记，才能接住本地文件「loaded 事件先于 Open 返回」的情况。
	// 取代数不持 mu：p.Snapshot 要拿 Liino 的锁，不能嵌进我们的锁里。
	gen := p.Snapshot().Generation + 1

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errors.New("音频引擎已关闭")
	}
	e.active = true
	e.gen = gen
	e.loaded = false
	e.loadErr, e.loadErrFatal = "", false
	e.wantPaused = !autoplay
	e.fadeStarted = false
	e.mu.Unlock()

	at := startFrac * dur
	if at < 0.5 {
		at = 0
	}
	// 新流从静音起步；同时作废上一首排队中的「淡出后 stop」，否则它
	// 会在新歌挂上之后把会话拆掉。
	e.fade.BeginLoad()
	err := p.Open(context.Background(), decode.Source{URI: url, Format: hint}, liino.OpenOptions{
		StartAt:  time.Duration(at * float64(time.Second)),
		AutoPlay: autoplay,
	})
	if err != nil {
		e.mu.Lock()
		e.active = false
		e.loadErr = err.Error()
		e.loadErrFatal = fatalError(err.Error())
		e.mu.Unlock()
		return err
	}
	return nil
}

// Play 恢复播放。
func (e *Engine) Play() {
	e.mu.Lock()
	if e.closed || e.initErr != nil {
		e.mu.Unlock()
		return
	}
	e.wantPaused = false
	e.fadeStarted = true
	p := e.p
	e.mu.Unlock()
	e.fade.RampTo(1, e.fade.In(), nil)
	_ = p.Play()
}

// Pause 暂停，但保留设备会话（恢复无缺口）。与主项目一致：先把输出
// 淡出，到 0 再真正冻结设备；期间按播放会取消这次暂停并淡回来。
func (e *Engine) Pause() {
	e.mu.Lock()
	if e.closed || e.initErr != nil {
		e.mu.Unlock()
		return
	}
	e.wantPaused = true
	e.fadeStarted = false
	e.mu.Unlock()
	e.fade.RampTo(0, e.fade.Out(), func() {
		e.mu.Lock()
		still := !e.closed && e.wantPaused
		cur := e.p
		e.mu.Unlock()
		if still && cur != nil {
			_ = cur.Pause()
		}
	})
}

// OutputHealth 报告当前 Liino 会话已经交给设备的帧数与管道里缓冲的时长。
//
// 选 Snapshot 而不是 Clock：两者读的都是同一个 pulled 计数
// （Clock.Frames == Snapshot.FramesWritten），但 Snapshot 在同一次持锁里
// 同时给出 FramesWritten 与 Buffered，判断「管道有货但设备不拉」时不会
// 把两次读数错开。seek/换曲会重置 pulled，调用方（player）负责在 seek 与
// 起播时重置自己的基线，不能把归零当停摆。
func (e *Engine) OutputHealth() (uint64, time.Duration) {
	e.mu.Lock()
	p, closed := e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return 0, 0
	}
	snap := p.Snapshot()
	return snap.FramesWritten, snap.Buffered
}

// ResetSession 丢弃当前 Liino Player（连同卡住的输出会话）并换一个全新
// 的实例。player 侧检测到「非暂停态长时间没有输出帧」时用它做兜底：
// Liino 旧实现里停掉的设备会话还会被下一次 Open 复用，单纯重新 OpenURL
// 可能仍在同一个坏会话里打转；换新 Player 才能保证建立全新的输出会话。
//
// 旧事件循环必须先停干净再启新循环：旧 Player 的 Gen 可能比新 Player
// 的上限还大，若残留事件进入 handle 会把新一次载入的状态写坏。
func (e *Engine) ResetSession() error {
	e.openMu.Lock()
	defer e.openMu.Unlock()

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return errors.New("音频引擎已关闭")
	}
	if e.initErr != nil {
		err := e.initErr
		e.mu.Unlock()
		return err
	}
	oldP, oldCancel, oldDone := e.p, e.cancel, e.done
	cfg := e.cfg
	cfg.AdaptiveRate = e.adaptiveRate
	cfg.SwitchDeviceRate = e.switchDeviceRate
	vol := e.volume
	// 先摘掉旧会话的本地状态与事件订阅：旧 loop 的尾巴不能写进新会话。
	e.p = nil
	e.events = nil
	e.cancel = nil
	e.done = nil
	e.active = false
	e.loaded = false
	e.loadErr, e.loadErrFatal = "", false
	e.fadeStarted = false
	e.gen = 0
	e.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}
	if oldDone != nil {
		// unsubscribe 会关闭事件通道，loop 不需要设备或网络就能退出；
		// 这里必须等它退出，才能在之后安全接受新会话的事件。
		<-oldDone
	}
	if oldP != nil {
		// Close 可能卡在网络读或设备关闭上；新会话由调用方重新 OpenURL 建立，
		// 旧会话放到后台回收，不能把播放器心跳连同 UI 一起停住。
		go func() { _ = oldP.Close() }()
	}

	np, err := liino.New(cfg)
	if err != nil {
		e.mu.Lock()
		e.initErr = fmt.Errorf("liino: %w", err)
		done := make(chan struct{})
		e.done = done
		close(done)
		e.mu.Unlock()
		return e.initErr
	}
	events, cancel := np.Events(eventBuffer)
	done := make(chan struct{})

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		cancel()
		_ = np.Close()
		return errors.New("音频引擎已关闭")
	}
	e.p = np
	e.events = events
	e.cancel = cancel
	e.done = done
	e.initErr = nil
	e.mu.Unlock()
	go e.loop(events, done)

	// 新会话沿用当前用户音量与淡入淡出包络，不继承旧会话的坏状态。
	np.SetVolume(vol * e.fade.Level())
	return nil
}

// Paused 报告是否暂停（本地意图与播放器状态取或）。
func (e *Engine) Paused() bool {
	e.mu.Lock()
	paused, p, closed := e.wantPaused, e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return paused
	}
	return paused || p.State() == liino.StatePaused
}

// IsPlaying 报告是否正在真实出声。
func (e *Engine) IsPlaying() bool {
	e.mu.Lock()
	p, closed := e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return false
	}
	return p.State() == liino.StatePlaying
}

// Ended 报告当前曲目是否播完。载入后发生的解码/设备故障同样视为结束，
// 让 player 的 200ms 心跳能推进队列而不是卡在一首已经死掉的曲子上。
func (e *Engine) Ended() bool {
	e.mu.Lock()
	p, closed, loaded := e.p, e.closed, e.loaded
	e.mu.Unlock()
	if closed || p == nil {
		return false
	}
	switch p.State() {
	case liino.StateEnded:
		return true
	case liino.StateFailed:
		return loaded
	}
	return false
}

// Position 当前可听位置（秒）。Liino 的时钟已经减掉输出延迟，歌词与进度条
// 不会因为 5 秒预解码缓冲而超前。
func (e *Engine) Position() float64 {
	e.mu.Lock()
	p, closed := e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return 0
	}
	return p.Clock().Position.Seconds()
}

// Duration 当前曲目时长（秒）；元数据尚未就绪时回退到已知值。
func (e *Engine) Duration(fallback float64) float64 {
	e.mu.Lock()
	p, closed := e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return fallback
	}
	if d := p.Snapshot().Duration.Seconds(); d > 0 {
		return d
	}
	return fallback
}

// SeekTo 跳到 frac（0..1）× dur 秒。Liino 的 seek 是异步的，失败会自行
// 在目标位置重建解码器（见 liino.rebuildAfterSeek）。
func (e *Engine) SeekTo(frac, dur float64) {
	e.fade.FinishFadeOut()
	e.mu.Lock()
	p, closed := e.p, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return
	}
	sec := clamp01(frac) * dur
	if sec < 0 {
		sec = 0
	}
	_ = p.SeekTo(sec)
}

// SetVolume 设置线性音量 0..1。
func (e *Engine) SetVolume(v float64) {
	v = clamp01(v)
	e.mu.Lock()
	if e.closed || e.initErr != nil {
		e.mu.Unlock()
		return
	}
	e.volume = v
	p := e.p
	e.mu.Unlock()
	p.SetVolume(v * e.fade.Level())
}

// applyFadeLevel 是包络回调：用户音量 × 当前包络才是真正送到设备的增益。
func (e *Engine) applyFadeLevel(level float64) {
	e.mu.Lock()
	p, vol, closed := e.p, e.volume, e.closed
	e.mu.Unlock()
	if closed || p == nil {
		return
	}
	p.SetVolume(vol * level)
}

// SetFade 设置起播淡入 / 淡出时长。立即生效：淡入途中改成关闭会马上
// 回到满音量，淡出途中不打断 pending 动作。
func (e *Engine) SetFade(in, out time.Duration) {
	if e.fade == nil {
		return
	}
	e.fade.SetDurations(in, out)
}

// SetStartVolume 是 player 的启动期快路径：Liino 在构造时就持有 Player，
// 不需要等后台启动握手，直接落到输出增益即可。
func (e *Engine) SetStartVolume(v float64) { e.SetVolume(v) }

// Stop 停止当前曲目并卸载数据源。先淡出再真正 Stop；这段窗口里若已经
// 来了新的 OpenURL，新流会把这次 Stop 作废（见 BeginLoad），否则延迟的
// stop 会把刚挂好的新歌拆掉。
func (e *Engine) Stop() {
	// 与 OpenURL 共用一把锁：停止期间旧代的 loaded/failed 事件一律不采纳。
	e.openMu.Lock()

	e.mu.Lock()
	if e.closed || e.initErr != nil {
		e.mu.Unlock()
		e.openMu.Unlock()
		return
	}
	e.active = false
	e.loaded = false
	e.loadErr, e.loadErrFatal = "", false
	e.wantPaused = false
	e.fadeStarted = false
	stopGen := e.gen
	e.mu.Unlock()
	e.openMu.Unlock()

	e.fade.RampTo(0, e.fade.Out(), func() {
		e.openMu.Lock()
		e.mu.Lock()
		same := !e.closed && !e.active && e.gen == stopGen
		cur := e.p
		e.mu.Unlock()
		if same && cur != nil {
			_ = cur.Stop()
		}
		e.openMu.Unlock()
	})
}

// Loaded 报告本次载入是否已成形（解码器成功打开）。这是「这一档能不能播」
// 的权威信号，不依赖时长元数据。
func (e *Engine) Loaded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loaded
}

// LoadError 返回本次载入失败的原因；空串表示当前无失败。
func (e *Engine) LoadError() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadErr
}

// LoadErrorFatal 报告 LoadError 是否与音质档位无关。
func (e *Engine) LoadErrorFatal() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadErrFatal
}

// OnObserve 注册状态变化回调。只在载入/播放/暂停/结束/故障等粗粒度
// 状态上触发，不随逐帧事件重绘。
func (e *Engine) OnObserve(fn func()) {
	e.mu.Lock()
	e.obs = fn
	e.mu.Unlock()
}

// Version 返回 Liino 库版本（设置页展示用）。
func (e *Engine) Version() string { return liino.Version }

// SetAdaptiveRate 切换「跟随源采样率」。与 Liino 的语义一致，设置只影响
// 下一次 Open：正在播放的曲目不会被重定时，避免在解码/设备回调之下换时钟。
func (e *Engine) SetAdaptiveRate(on bool) {
	e.mu.Lock()
	p, closed := e.p, e.closed
	if !closed {
		e.adaptiveRate = on
		e.cfg.AdaptiveRate = on
	}
	e.mu.Unlock()
	if closed || p == nil {
		return
	}
	p.SetAdaptiveRate(on)
}

// SetSwitchDeviceRate 切换「同时移动 PipeWire 硬件时钟」。同样在下一首
// 生效；关闭后仍保留源采样率，由 PipeWire 图重采样。
func (e *Engine) SetSwitchDeviceRate(on bool) {
	e.mu.Lock()
	p, closed := e.p, e.closed
	if !closed {
		e.switchDeviceRate = on
		e.cfg.SwitchDeviceRate = on
	}
	e.mu.Unlock()
	if closed || p == nil {
		return
	}
	p.SetSwitchDeviceRate(on)
}

// Available 报告引擎是否可用（构造成功且未关闭）。
func (e *Engine) Available() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.initErr == nil && !e.closed
}

// Close 停止播放并释放设备会话。幂等，应用退出时调用。
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	e.active = false
	p, cancel := e.p, e.cancel
	e.mu.Unlock()

	if e.fade != nil {
		e.fade.Close()
	}
	if cancel != nil {
		cancel() // 关闭事件通道，loop 退出（done 随之关闭）
	}
	if p != nil {
		_ = p.Close()
	}
	select {
	case <-e.done:
	case <-time.After(2 * time.Second):
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
