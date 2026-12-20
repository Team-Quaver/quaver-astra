package appui

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// ===== 测试夹具 =====

// fakeHotkeyRegistrar 是全局注册面的假实现：MyGo 在 App.Run 之前不允许注册
// （needsApp 直接 panic），单测只能走这个缝。
type fakeHotkeyRegistrar struct {
	mu          sync.Mutex
	registered  map[string]func()
	ids         map[string]string // accelerator → 门户条目 ID
	descs       map[string]string // accelerator → 动作说明
	unregisters int
	fail        map[string]error // accelerator → 注册失败
}

func (f *fakeHotkeyRegistrar) Register(acc, id, desc string, fn func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.registered == nil {
		f.registered = map[string]func(){}
		f.ids = map[string]string{}
		f.descs = map[string]string{}
	}
	if _, ok := f.registered[acc]; ok {
		return fmt.Errorf("mygo: shortcut %s is already registered", acc)
	}
	if err, bad := f.fail[acc]; bad {
		return err
	}
	f.registered[acc] = fn
	f.ids[acc] = id
	f.descs[acc] = desc
	return nil
}

func (f *fakeHotkeyRegistrar) UnregisterAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered = map[string]func(){}
	f.ids = map[string]string{}
	f.descs = map[string]string{}
	f.unregisters++
}

func (f *fakeHotkeyRegistrar) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.registered))
	for acc := range f.registered {
		out = append(out, acc)
	}
	slices.Sort(out)
	return out
}

func (f *fakeHotkeyRegistrar) has(acc string) bool {
	return slices.Contains(f.keys(), acc)
}

func (f *fakeHotkeyRegistrar) id(acc string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ids[acc]
}

func (f *fakeHotkeyRegistrar) desc(acc string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.descs[acc]
}

// press 模拟系统送来一次全局按键。
func (f *fakeHotkeyRegistrar) press(t *testing.T, acc string) {
	t.Helper()
	f.mu.Lock()
	fn := f.registered[acc]
	f.mu.Unlock()
	if fn == nil {
		t.Fatalf("全局快捷键 %q 没有注册（当前：%v）", acc, f.keys())
	}
	fn()
}

// hotkeyEngine 是可观测的假音频引擎：暂停态与播放次数都记下来。
type hotkeyEngine struct {
	nilEngine
	mu     sync.Mutex
	paused bool
	plays  int
	pauses int
}

func (e *hotkeyEngine) Play() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.paused, e.plays = false, e.plays+1
}

func (e *hotkeyEngine) Pause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.paused, e.pauses = true, e.pauses+1
}

func (e *hotkeyEngine) Paused() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.paused
}

func (e *hotkeyEngine) IsPlaying() bool          { return !e.Paused() }
func (e *hotkeyEngine) Duration(float64) float64 { return 269 }

// hotkeyApp 造一个只用来跑快捷键的 App：真 conf、假注册面、可控引擎。
func hotkeyApp(t *testing.T) (*App, *fakeHotkeyRegistrar, *hotkeyEngine) {
	t.Helper()
	dir := t.TempDir()
	eng := &hotkeyEngine{}
	app := &App{
		PL:            player.New(npBackend{}, eng, conf.Open(dir)),
		Conf:          conf.Open(dir),
		Router:        ui.NewRouter("/settings"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		albums:        map[string]*albumState{},
		singers:       map[string]*singerState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	app.settings.draftsLoaded = true
	app.hotkeys.reg = &fakeHotkeyRegistrar{fail: map[string]error{}}
	// 播放会安排会话防抖落盘并异步写播放历史；测试结束不关 App 的话，
	// 这些写入会撞上 t.TempDir 的 RemoveAll（directory not empty），
	// 会话计时器还会在清理后把目录重新建出来。
	t.Cleanup(app.Close)
	return app, app.hotkeys.reg.(*fakeHotkeyRegistrar), eng
}

// waitPlaying 等异步起播把 playing 拉起来/落下去。
func waitPlaying(t *testing.T, p *player.Player, want bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if p.Playing() == want && !p.Loading() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("播放状态没到 playing=%v（当前 playing=%v loading=%v err=%q）", want, p.Playing(), p.Loading(), p.Error())
}

// cmdOrCtrl 是 CmdOrCtrl 在本机展开后的修饰键名。
func cmdOrCtrl() string {
	if runtime.GOOS == "darwin" {
		return "Super"
	}
	return "Ctrl"
}

// ===== 解析与展示 =====

func TestParseHotkeyCanonical(t *testing.T) {
	cc := cmdOrCtrl()
	cases := []struct{ raw, want string }{
		{"CmdOrCtrl+Alt+P", cc + "+Alt+P"},
		{"ctrl+alt+p", "Ctrl+Alt+P"},
		{"Ctrl+Alt+,", "Ctrl+Alt+,"},
		{"Ctrl+Alt+.", "Ctrl+Alt+."},
		{"Shift+CmdOrCtrl+k", cc + "+Shift+K"},
		{"Command+Shift+Space", "Super+Shift+Space"},
		{"Win+D", "Super+D"},
		{"MediaPlayPause", "MediaPlayPause"},
		{"F8", "F8"},
		{"Ctrl+Alt++", "Ctrl+Alt++"},
		{"Alt+PageDown", "Alt+PageDown"},
		{"  Ctrl + Alt + Enter  ", "Ctrl+Alt+Enter"},
	}
	for _, tc := range cases {
		bind, err := parseHotkey(tc.raw)
		if err != nil {
			t.Errorf("parseHotkey(%q) 报错：%v", tc.raw, err)
			continue
		}
		if got := bind.String(); got != tc.want {
			t.Errorf("parseHotkey(%q).String() = %q，期望 %q", tc.raw, got, tc.want)
		}
		// 规范形式必须能再解一遍且结果不变（配置往返稳定）。
		again, err := parseHotkey(bind.String())
		if err != nil || again.String() != tc.want {
			t.Errorf("规范形式 %q 再解析失败：%v (%q)", bind.String(), err, again.String())
		}
	}
}

func TestParseHotkeyRejects(t *testing.T) {
	cases := []struct{ raw, why string }{
		{"", "空值"},
		{"   ", "只有空格"},
		{"P", "单绑字母会劫走打字"},
		{"Space", "单绑空格会抢按钮激活"},
		{"Enter", "单绑回车会抢默认按钮"},
		{"Ctrl+P+Q", "中间段不是修饰键"},
		{"Ctrl++Alt", "切分不清"},
		{"Ctrl+Alt+", "末段为空"},
		{"Ctrl+Ctrl+P", "修饰键重复"},
		{"Ctrl+不存在的键", "未知按键"},
	}
	for _, tc := range cases {
		if _, err := parseHotkey(tc.raw); err == nil {
			t.Errorf("parseHotkey(%q)（%s）应当报错，实际通过", tc.raw, tc.why)
		}
	}
}

func TestHotkeyToUIRejectsMediaKeys(t *testing.T) {
	// 媒体键不作为普通按键送达窗口：只能绑全局。
	for _, acc := range []string{"MediaPlayPause", "MediaNextTrack", "MediaPreviousTrack", "VolumeMute"} {
		bind, err := parseHotkey(acc)
		if err != nil {
			t.Fatalf("parseHotkey(%q)：%v", acc, err)
		}
		if _, _, err := bind.toUI(); err == nil {
			t.Errorf("%s 应当不能作为窗口内快捷键", acc)
		} else if !strings.Contains(err.Error(), "全局") {
			t.Errorf("%s 的错误文案应指向全局一列：%v", acc, err)
		}
	}

	// 普通键换算：修饰键与按键都要对上 MyGo 原生 UI 的常量。
	bind, err := parseHotkey("Ctrl+Alt+,")
	if err != nil {
		t.Fatal(err)
	}
	mods, key, err := bind.toUI()
	if err != nil {
		t.Fatal(err)
	}
	if mods != ui.Ctrl|ui.Alt || key != ui.KeyComma {
		t.Errorf("toUI() = (%v, %v)，期望 (Ctrl|Alt, KeyComma)", mods, key)
	}

	// 录制回来的串要能和解析器对上（round-trip）。
	name, recErr := hotkeyFromEvent(ui.KeyEvent{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyF5})
	if recErr != nil || name != "Ctrl+Shift+F5" {
		t.Errorf("hotkeyFromEvent = %q / %v，期望 Ctrl+Shift+F5", name, recErr)
	}
	if _, err := hotkeyFromEvent(ui.KeyEvent{Mods: ui.Ctrl, Key: ui.KeyUnknown}); err == nil {
		t.Error("只按修饰键（KeyUnknown）应当报错，让录制继续等下一个键")
	}
	if _, err := hotkeyFromEvent(ui.KeyEvent{Mods: 0, Key: ui.KeyA}); err == nil {
		t.Error("不带修饰键的字母不该被录进来")
	}
}

func TestHotkeyDisplay(t *testing.T) {
	cases := []struct{ acc, want string }{
		{"MediaPlayPause", "媒体播放/暂停键"},
		{"MediaPreviousTrack", "媒体上一曲键"},
		{"Ctrl+Alt+,", "Ctrl+Alt+,"},
		{"", ""},
		{"乱写的旧配置", "乱写的旧配置"}, // 解不开就原样显示，用户才改得掉
	}
	for _, tc := range cases {
		if got := hotkeyDisplay(tc.acc); got != tc.want {
			t.Errorf("hotkeyDisplay(%q) = %q，期望 %q", tc.acc, got, tc.want)
		}
	}
	// 修饰键顺序按平台习惯：macOS 用 ⌃⇧⌘ 符号，其余用 Ctrl+Alt+Shift+Win/Super。
	got := hotkeyDisplay("Super+Ctrl+Alt+Shift+P")
	want := "Ctrl+Alt+Shift+Super+P"
	switch runtime.GOOS {
	case "darwin":
		want = "⌃⇧⌘P"
	case "windows":
		want = "Ctrl+Alt+Shift+Win+P"
	}
	if got != want {
		t.Errorf("hotkeyDisplay(全修饰键) = %q，期望 %q（%s）", got, want, runtime.GOOS)
	}
	if got := hotkeyDisplay("Ctrl+Alt+Space"); got != "Ctrl+Alt+空格" && runtime.GOOS != "darwin" {
		t.Errorf("具名键应显示中文名，实际 %q", got)
	}
}

// ===== 注册与冲突 =====

func TestSyncHotkeysDefaults(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.syncHotkeys()

	// 全局出厂默认是一组明确的 Ctrl+Alt 组合（不再用媒体键）。
	cc := cmdOrCtrl()
	want := []string{cc + "+Alt+Down", cc + "+Alt+Left", cc + "+Alt+P", cc + "+Alt+Right", cc + "+Alt+Up"}
	if got := reg.keys(); !slices.Equal(got, want) {
		t.Errorf("全局注册 = %v，期望 %v", got, want)
	}
	// 播放三键窗口内默认与全局同键，被系统截走的同动作绑定不重复登记；
	// 音量窗口内是 Ctrl+上/下，与全局的 Ctrl+Alt+上/下不撞车，再加上「退出」，
	// 全局开着时共有 3 条窗口内绑定。全局不可用时播放键会顶上来
	//（见 TestSyncHotkeysGlobalDisabledKeepsLocal）。
	if len(app.hotkeys.local) != 3 {
		t.Errorf("窗口内绑定 = %d 条，期望 3 条（退出 + 音量上下）", len(app.hotkeys.local))
	}
	cmd := ui.Ctrl
	if runtime.GOOS == "darwin" {
		cmd = ui.Super
	}
	for _, b := range app.hotkeys.local {
		switch b.action {
		case hkQuit:
			if b.mods != cmd || b.key != ui.KeyQ {
				t.Errorf("退出快捷键 = %+v，期望 %s+Q", b, cmdOrCtrl())
			}
		case hkVolumeUp:
			if b.mods != cmd || b.key != ui.KeyUp {
				t.Errorf("增大音量窗口内快捷键 = %+v，期望 %s+Up", b, cmdOrCtrl())
			}
		case hkVolumeDown:
			if b.mods != cmd || b.key != ui.KeyDown {
				t.Errorf("减小音量窗口内快捷键 = %+v，期望 %s+Down", b, cmdOrCtrl())
			}
		default:
			t.Errorf("同键全局绑定生效时不该重复登记窗口内绑定：%+v", b)
		}
	}
	for _, acc := range want {
		if !reg.has(acc) {
			t.Errorf("默认少了全局绑定 %s", acc)
		}
	}
	if n := len(app.hotkeys.notes); n != 0 {
		t.Errorf("默认配置不该有问题提示，实际 %d 条：%v", n, app.hotkeys.notes)
	}
	// 双向动作之外没有残留的单向「播放/暂停」动作。
	for _, suffix := range []string{"Play", "Pause"} {
		if _, ok := hotkeySpecOf(hotkeyAction(strings.ToLower(suffix))); ok {
			t.Errorf("单向动作 %s 应当已经移除", suffix)
		}
	}
}

func TestSyncHotkeysGlobalDisabledKeepsLocal(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.Conf.Set(hotkeyEnabledKey, false)
	app.syncHotkeys()

	if len(reg.keys()) != 0 {
		t.Errorf("关掉开关后仍注册了全局快捷键：%v", reg.keys())
	}
	if len(app.hotkeys.local) != 6 {
		t.Errorf("窗口内快捷键不该被全局开关关掉，实际 %d 条", len(app.hotkeys.local))
	}
}

// TestWaylandSessionDetection 是会话判定的取值表。判定顺序本身是功能：
// 桌面写的 XDG_SESSION_TYPE 最权威，GDK_BACKEND=x11 是「强制走 X11」的逃生门，
// 只有啥都没标时才拿 WAYLAND_DISPLAY 当线索。
func TestWaylandSessionDetection(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("会话判定只在 Linux 有意义")
	}
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"门户 Wayland", map[string]string{"XDG_SESSION_TYPE": "wayland"}, true},
		{"大写也要认", map[string]string{"XDG_SESSION_TYPE": "Wayland"}, true},
		{"X11 会话", map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": "wayland-1"}, false},
		{"X11 优先于 wayland-1 残留", map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": "wayland-0"}, false},
		{"只有 WAYLAND_DISPLAY", map[string]string{"WAYLAND_DISPLAY": "wayland-1"}, true},
		{"GDK 强制 X11", map[string]string{"GDK_BACKEND": "x11", "WAYLAND_DISPLAY": "wayland-1"}, false},
		// 会话类型是登录器写的，压不过：Wayland 会话里 GDK_BACKEND=x11 只是转去
		// XWayland，抓键只在 XWayland 窗口有焦点时生效，照样不是「全局」。
		{"GDK 强制 X11 压不住 wayland 会话类型", map[string]string{"GDK_BACKEND": "x11", "XDG_SESSION_TYPE": "wayland"}, true},
		{"纯 X11 无变量", map[string]string{}, false},
		{"显式覆盖最高优先级", map[string]string{"QAA_SESSION_TYPE": "x11", "XDG_SESSION_TYPE": "wayland"}, false},
		{"未知会话类型落到线索", map[string]string{"XDG_SESSION_TYPE": "tty", "WAYLAND_DISPLAY": "wayland-2"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("QAA_SESSION_TYPE", "")
			t.Setenv("XDG_SESSION_TYPE", "")
			t.Setenv("GDK_BACKEND", "")
			t.Setenv("WAYLAND_DISPLAY", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if got := waylandSession(); got != tc.want {
				t.Errorf("waylandSession() = %v，期望 %v（%v）", got, tc.want, tc.env)
			}
		})
	}
}

// TestSyncHotkeysWaylandRegistersGlobal 检查 Wayland 会话仍把全局快捷键送去
// 注册面：MyGo 在 RegisterHotkey 里会改走 XDG GlobalShortcuts 门户，由桌面
// 建会话并代持。注册照做，只是设置页不展示「全局」列。
func TestSyncHotkeysWaylandRegistersGlobal(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.hotkeys.wayland = true
	// 开关照旧是「开」：Wayland 不靠关掉总开关来绕过注册。
	app.syncHotkeys()

	cc := cmdOrCtrl()
	want := []string{cc + "+Alt+Down", cc + "+Alt+Left", cc + "+Alt+P", cc + "+Alt+Right", cc + "+Alt+Up"}
	if got := reg.keys(); !slices.Equal(got, want) {
		t.Errorf("Wayland 会话下全局注册 = %v，期望 %v", got, want)
	}
	if reg.unregisters == 0 {
		t.Error("注册前也要先撤干净，否则会留下上一个会话的半套绑定")
	}
	// 全局占住了五个默认键，同动作同键的播放键窗口内绑定不重复登记；
	// 音量窗口内用 Ctrl+上/下，再加上「退出」，共 3 条。
	if len(app.hotkeys.local) != 3 {
		t.Errorf("窗口内绑定 = %d 条，期望 3 条（退出 + 音量上下）", len(app.hotkeys.local))
	}
	// 注册不是错误：设置页只是不展示全局一列，不该留逐条的问题提示。
	if n := len(app.hotkeys.notes); n != 0 {
		t.Errorf("Wayland 注册不该产生绑定级提示，实际 %d 条：%v", n, app.hotkeys.notes)
	}
	app.closeHotkeys()
	if len(reg.keys()) != 0 {
		t.Errorf("退出后仍挂着全局快捷键：%v", reg.keys())
	}
}

// TestGlobalHotkeyPortalMetadata 检查送进桌面门户的条目带稳定的动作 ID 与
// 动作名：用户反馈门户确认框里列出的条目是一串组合键（Ctrl+Alt+Left），
// 分不清每个条目干什么，改键后桌面也认不回同一条目。病根是注册时只传了
// accelerator；这条测试守住每个动作的 ID、说明与组合键解耦。
func TestGlobalHotkeyPortalMetadata(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.syncHotkeys()

	ids := map[string]bool{}
	for _, spec := range hotkeySpecs {
		if spec.id == "" {
			t.Errorf("动作「%s」缺少稳定条目 ID", spec.label)
		}
		if ids[spec.id] {
			t.Errorf("条目 ID %q 重复", spec.id)
		}
		ids[spec.id] = true
		if spec.action == hkQuit {
			continue // 退出只给窗口内，不进全局注册面
		}
		bind, err := parseHotkey(spec.globalDefault)
		if err != nil {
			t.Fatalf("默认绑定 %q 解不开：%v", spec.globalDefault, err)
		}
		acc := bind.String()
		if got := reg.id(acc); got != spec.id {
			t.Errorf("%s 的条目 ID = %q，期望 %q", acc, got, spec.id)
		}
		if got := reg.desc(acc); got != spec.label {
			t.Errorf("%s 的条目说明 = %q，期望 %q", acc, got, spec.label)
		}
		if reg.id(acc) == acc || reg.desc(acc) == acc {
			t.Errorf("%s 的条目信息不应只是组合键本身（id=%q desc=%q）", acc, reg.id(acc), reg.desc(acc))
		}
	}

	// 改键不换条目：桌面凭同一个 ID 保留用户选过的键。
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Prev"), "Ctrl+Alt+J")
	app.syncHotkeys()
	if got := reg.id("Ctrl+Alt+J"); got != "previous-track" {
		t.Errorf("改键后条目 ID = %q，期望仍是 previous-track", got)
	}
	if got := reg.desc("Ctrl+Alt+J"); got != "上一曲" {
		t.Errorf("改键后条目说明 = %q，期望仍是「上一曲」", got)
	}
}

// TestGlobalHotkeyVolumeAdjust 检查 Ctrl+Alt+上/下 的音量快捷键：每次 5%、
// 夹在 0..1、静音时调音量会解除静音。
func TestGlobalHotkeyVolumeAdjust(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.syncHotkeys()
	up := cmdOrCtrl() + "+Alt+Up"
	down := cmdOrCtrl() + "+Alt+Down"

	app.PL.SetVolume(0.5)
	reg.press(t, up)
	if got := app.PL.Volume(); math.Abs(got-0.55) > 1e-9 {
		t.Errorf("增大音量后 = %.3f，期望 0.55", got)
	}
	reg.press(t, down)
	if got := app.PL.Volume(); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("减小音量后 = %.3f，期望 0.5", got)
	}

	app.PL.SetVolume(0.98)
	reg.press(t, up)
	if got := app.PL.Volume(); got != 1 {
		t.Errorf("音量上限应夹到 1，实际 %.3f", got)
	}
	app.PL.SetVolume(0.02)
	reg.press(t, down)
	if got := app.PL.Volume(); got != 0 {
		t.Errorf("音量下限应夹到 0，实际 %.3f", got)
	}

	app.PL.SetVolume(0.4)
	app.PL.ToggleMute()
	reg.press(t, up)
	if app.PL.Muted() {
		t.Error("静音时按增大音量应当解除静音")
	}
	if got := app.PL.Volume(); math.Abs(got-0.45) > 1e-9 {
		t.Errorf("解除静音后音量 = %.3f，期望 0.45", got)
	}
}

// TestSyncHotkeysWaylandOccupiesGlobalKeys 检查 Wayland 下全局绑定真的占住键：
// 与全局不同动作同键的窗口内绑定要让路并给出提示；tooltip 退回仍然生效的
// 那条全局绑定。
func TestSyncHotkeysWaylandOccupiesGlobalKeys(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	app.hotkeys.wayland = true
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Next"), "Ctrl+Alt+J")
	app.Conf.Set(hotkeyConfKey(scopeLocal, "PlayPause"), "Ctrl+Alt+J")
	app.syncHotkeys()

	note := app.hotkeyNote(scopeLocal, hotkeySpecs[0])
	if note == "" || !strings.Contains(note, "窗口内不会触发") {
		t.Errorf("全局占住的键，窗口内应当提示撞车，实际：%q", note)
	}
	for _, b := range app.hotkeys.local {
		if b.action == hkPlayPause {
			t.Error("被全局占住的窗口内绑定不应登记")
		}
	}
	if tip := app.hotkeyTip(hkPlayPause); !strings.Contains(tip, "Ctrl+Alt+P") {
		t.Errorf("tooltip 应取仍然生效的全局绑定，实际 %q", tip)
	}
}

func TestSyncHotkeysSameKeyAcrossScopes(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	// 把窗口内的「播放/暂停」和全局的「下一曲」绑到同一个组合键。
	// 媒体键那种「只能全局」的绑定另有专门断言，这里要的是两域都能用的键。
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Next"), "Ctrl+Alt+J")
	app.Conf.Set(hotkeyConfKey(scopeLocal, "PlayPause"), "ctrl+alt+j")
	app.syncHotkeys()

	note := app.hotkeyNote(scopeLocal, hotkeySpecs[0])
	if note == "" || !strings.Contains(note, "窗口内不会触发") {
		t.Fatalf("同键冲突应当提示，实际：%q", note)
	}
	for _, b := range app.hotkeys.local {
		if b.action == hkPlayPause {
			t.Error("冲突的窗口内绑定应当被跳过，否则会留一条按了没反应的快捷键")
		}
	}

	// 关掉全局开关之后，按键不再被系统截走，同一条窗口内绑定重新可用。
	app.Conf.Set(hotkeyEnabledKey, false)
	app.syncHotkeys()
	var revived bool
	for _, b := range app.hotkeys.local {
		if b.action == hkPlayPause {
			revived = true
		}
	}
	if !revived {
		t.Error("全局关闭后，同键的窗口内绑定应当恢复生效")
	}
}
func TestSyncHotkeysDuplicateInScope(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Prev"), "Ctrl+Alt+J")
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Next"), "ctrl+alt+j") // 同一键，只是大小写不同
	app.syncHotkeys()

	// 后声明的一条（specs[2] = 下一曲）让位并给出提示。
	note := app.hotkeyNote(scopeLocal, hotkeySpecs[2])
	if note == "" || !strings.Contains(note, "同一个组合键") {
		t.Fatalf("同作用域重复应当提示后一条，实际：%q", note)
	}
	var hasPrev bool
	for _, b := range app.hotkeys.local {
		if b.action == hkPrev {
			hasPrev = true
		}
	}
	if !hasPrev {
		t.Error("重复时应当保留先声明的一条")
	}
}
func TestSyncHotkeysRegisterFailureFreesLocal(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	// 全局和窗口内绑同一个普通键；系统把全局注册拒了（别的应用先占了）。
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "PlayPause"), "Ctrl+Alt+P")
	reg.fail["Ctrl+Alt+P"] = errors.New("mygo: Ctrl+Alt+P is already a global shortcut of another app")
	app.syncHotkeys()

	note := app.hotkeyNote(scopeGlobal, hotkeySpecs[0])
	if !strings.Contains(note, "已被其他应用占用") {
		t.Fatalf("全局注册失败要报得明白，实际：%q", note)
	}
	// 系统既然没真的截走按键，窗口内这条就该照常生效。
	var hasLocal bool
	for _, b := range app.hotkeys.local {
		if b.action == hkPlayPause {
			hasLocal = true
		}
	}
	if !hasLocal {
		t.Error("全局注册失败时，同键的窗口内绑定不应被禁掉")
	}
	if reg.has("Ctrl+Alt+P") {
		t.Error("失败的绑定不应算作已注册")
	}

	// 媒体键只能出现在全局一列。
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Next"), "MediaNextTrack")
	app.syncHotkeys()
	if note := app.hotkeyNote(scopeLocal, hotkeySpecs[2]); !strings.Contains(note, "只能绑到全局") {
		t.Errorf("窗口内绑媒体键应当提示改用全局，实际：%q", note)
	}
}
func TestSyncHotkeysBadConfigOnlyNotes(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Next"), "喵")
	app.syncHotkeys()

	if note := app.hotkeyNote(scopeGlobal, hotkeySpecs[2]); note == "" {
		t.Error("坏配置应当有提示")
	}
	if reg.has("喵") {
		t.Error("坏配置不该送去注册")
	}
	// 其余默认绑定照常。
	if !reg.has(cmdOrCtrl() + "+Alt+P") {
		t.Errorf("一条坏配置不该影响其他绑定：%v", reg.keys())
	}
}

func TestSyncHotkeysRebuildsFromScratch(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.syncHotkeys()
	first := reg.unregisters

	app.Conf.Set(hotkeyConfKey(scopeGlobal, "PlayPause"), "")
	app.syncHotkeys()

	if reg.unregisters <= first {
		t.Error("每次同步都应先撤干净再重注册（Wayland 门户一次会话绑全部）")
	}
	if reg.has(cmdOrCtrl() + "+Alt+P") {
		t.Errorf("解绑后不应还挂着播放/暂停的全局键：%v", reg.keys())
	}
}

// ===== 动作分发 =====

func TestGlobalHotkeyDispatch(t *testing.T) {
	app, reg, eng := hotkeyApp(t)
	app.PL.EnqueueMany([]player.Song{{Mid: "a", SongID: 1, Interval: 269}, {Mid: "b", SongID: 2, Interval: 269}})
	// 自带一套与平台无关的绑定：默认值是媒体键，macOS 上根本注册不了。
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "PlayPause"), "Ctrl+Alt+U")
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Prev"), "Ctrl+Alt+I")
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Next"), "Ctrl+Alt+O")
	app.syncHotkeys()

	// 起播：全局播放键在没有当前曲时从队列第一首开始。
	reg.press(t, "Ctrl+Alt+U")
	waitPlaying(t, app.PL, true)

	reg.press(t, "Ctrl+Alt+O")
	if idx := app.PL.Index(); idx != 1 {
		t.Errorf("下一曲后 index = %d，期望 1", idx)
	}
	// 换曲的载入是异步的：等它落定，否则后面的暂停会被起播回调覆盖。
	waitPlaying(t, app.PL, true)

	reg.press(t, "Ctrl+Alt+I")
	if idx := app.PL.Index(); idx != 0 {
		t.Errorf("上一曲后 index = %d，期望 0", idx)
	}
	waitPlaying(t, app.PL, true)

	// 切换：播放 ↔ 暂停真的来回走。
	reg.press(t, "Ctrl+Alt+U")
	waitPlaying(t, app.PL, false)
	if pauses := eng.pauses; pauses == 0 {
		t.Error("暂停没有落到引擎")
	}
	reg.press(t, "Ctrl+Alt+U")
	waitPlaying(t, app.PL, true)
}

// TestLocalQuitHotkey 检查窗口内的退出键：默认 Ctrl+Q，按下后走应用退出流程。
func TestLocalQuitHotkey(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	var quit int
	app.hotkeys.quit = func() { quit++ }
	app.syncHotkeys()

	mod := ui.Ctrl
	if runtime.GOOS == "darwin" {
		mod = ui.Super
	}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Key(mod, ui.KeyQ)
	tester.Frame()
	if quit != 1 {
		t.Errorf("%s+Q 应触发退出一次，实际 %d 次", cmdOrCtrl(), quit)
	}
}
func TestLocalHotkeyFiresAndYieldsToRecorder(t *testing.T) {
	app, _, eng := hotkeyApp(t)
	// 这一条测的是窗口内作用域：关掉全局，让默认同键的窗口内绑定真正顶上。
	app.Conf.Set(hotkeyEnabledKey, false)
	app.settings.tabSig().Set(hotkeysTab)
	app.invalidate()
	app.syncHotkeys()
	app.PL.EnqueueMany([]player.Song{{Mid: "a", SongID: 1, Interval: 269}})

	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()

	tester.Key(ui.Ctrl|ui.Alt, ui.KeyP) // 播放/暂停
	waitPlaying(t, app.PL, true)
	tester.Frame()
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	waitPlaying(t, app.PL, false)

	tester.Key(ui.Ctrl|ui.Alt, ui.KeyRight) // 下一曲（默认 Ctrl+Alt+→）
	if app.PL.QueueLen() == 0 {
		t.Fatal("队列应当还在")
	}
	// 换曲的载入是异步的，等它落定再断言：否则「在播」会在下一行才成立。
	waitPlaying(t, app.PL, true)

	// 窗口内音量快捷键默认是 Ctrl+上/下（macOS 上为 ⌘+上/下）。
	cmd := ui.Ctrl
	if runtime.GOOS == "darwin" {
		cmd = ui.Super
	}
	app.PL.SetVolume(0.5)
	tester.Key(cmd, ui.KeyUp)
	if got := app.PL.Volume(); math.Abs(got-0.55) > 1e-9 {
		t.Errorf("窗口内 Ctrl+Up 后音量 = %.3f，期望 0.55", got)
	}
	tester.Key(cmd, ui.KeyDown)
	if got := app.PL.Volume(); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("窗口内 Ctrl+Down 后音量 = %.3f，期望 0.5", got)
	}

	// 录制中：窗口内快捷键整段让路，否则按键永远进不了录制控件。
	app.startRecording(scopeLocal, hotkeySpecs[1])
	app.invalidate()
	tester.Frame()
	before := eng.plays
	playingBefore := app.PL.Playing()
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	tester.Frame()
	if eng.plays != before || app.PL.Playing() != playingBefore {
		t.Error("录制期间窗口内快捷键不应该触发")
	}

	// 离开「快捷键」tab 时录制状态自动收尾：不然所有窗口内快捷键都被压住。
	app.settings.tabSig().Set(aboutTab)
	app.invalidate()
	tester.Frame()
	if app.hotkeys.record != nil {
		t.Error("切走 tab 后录制状态应当清空")
	}
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	waitPlaying(t, app.PL, false)
}

// 录了但没按（用户转头去点别处、焦点跑了）不能把窗口内快捷键永久压住。
func TestRecordingTimesOut(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	app.settings.tabSig().Set(hotkeysTab)
	app.invalidate()
	app.Conf.Set(hotkeyEnabledKey, false) // 让默认同键的窗口内绑定生效
	app.PL.EnqueueMany([]player.Song{{Mid: "a", SongID: 1, Interval: 269}})
	app.syncHotkeys()

	tester := ui.NewTester(app.View, 1200, 1100)
	tester.Frame()
	app.startRecording(scopeLocal, hotkeySpecs[1])
	app.invalidate()
	tester.Frame()
	if app.hotkeys.record == nil {
		t.Fatal("刚进入录制就被清了")
	}

	app.hotkeys.recordAt = time.Unix(1_000_000, 0).Add(-2 * hotkeyRecordTimeout)
	app.invalidate()
	tester.Frame()
	if app.hotkeys.record != nil {
		t.Error("超时后录制态应当自动结束")
	}
	// 结束后窗口内快捷键立刻恢复。
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	waitPlaying(t, app.PL, true)
}

func TestRecorderCapturesAndClearsBinding(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.settings.tabSig().Set(hotkeysTab)
	app.invalidate()
	app.syncHotkeys()

	// 快捷键页比默认窗口高，用够高的视口，保证「恢复默认」在可视区内可点。
	tester := ui.NewTester(app.View, 1200, 1100)
	tester.Frame()

	if err := tester.Click("窗口内快捷键：上一曲"); err != nil {
		t.Fatalf("点不到录制格：%v", err)
	}
	tester.Frame()
	if !app.recording(scopeLocal, hotkeySpecs[1]) {
		t.Fatal("点击后应进入录制")
	}
	if !tester.HasText("按下新快捷键") {
		t.Errorf("录制态没有提示文案：%v", tester.Texts())
	}

	// 录制期间的按键不该再被窗口快捷键吃掉。
	tester.Key(ui.Ctrl|ui.Alt, ui.KeyR)
	if got := app.Conf.String(hotkeyConfKey(scopeLocal, "Prev"), ""); got != "Ctrl+Alt+R" {
		t.Errorf("录到的绑定 = %q，期望 Ctrl+Alt+R（conf=%v）", got, app.Conf.String(hotkeyConfKey(scopeLocal, "Prev"), ""))
	}
	if app.hotkeys.record != nil {
		t.Error("录完应退出录制态")
	}
	tester.Frame()
	if !tester.HasText("Ctrl+Alt+R") {
		t.Errorf("表格里没显示新绑定：%v", tester.Texts())
	}

	// Esc 取消，不改配置。
	if err := tester.Click("全局快捷键：上一曲"); err != nil {
		t.Fatalf("点不到全局录制格：%v", err)
	}
	tester.Frame()
	tester.Key(0, ui.KeyEscape)
	if app.hotkeys.record != nil {
		t.Error("Esc 应当取消录制")
	}
	if app.Conf.String(hotkeyConfKey(scopeGlobal, "Prev"), "") != "" {
		t.Error("取消录制不该写配置")
	}

	// 解绑按钮 + 恢复默认。
	if err := tester.Click("清除全局快捷键：播放/暂停"); err != nil {
		t.Fatalf("点不到解绑按钮：%v", err)
	}
	tester.Frame()
	if reg.has(cmdOrCtrl() + "+Alt+P") {
		t.Error("解绑后全局注册应当撤掉")
	}
	if err := tester.Click("恢复默认快捷键"); err != nil {
		t.Fatalf("点不到恢复默认：%v", err)
	}
	tester.Frame()
	if def := hotkeySpecs[0].globalDefault; def != "" {
		bind, err := parseHotkey(def)
		if err != nil {
			t.Fatalf("默认绑定 %q 解不开：%v", def, err)
		}
		if !reg.has(bind.String()) {
			t.Errorf("恢复默认后应重新绑定 %s：%v", bind.String(), reg.keys())
		}
	} else if len(reg.keys()) == 0 {
		t.Errorf("恢复默认后全局配置不该全空：%v", reg.keys())
	}
}

func TestCloseHotkeysUnregisters(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.syncHotkeys()
	app.closeHotkeys()
	if len(reg.keys()) != 0 {
		t.Errorf("退出后仍挂着全局快捷键：%v", reg.keys())
	}
	if len(app.hotkeys.local) != 0 {
		t.Error("退出后窗口内绑定表应清空")
	}
	app.closeHotkeys() // 幂等
}

func TestHotkeyTipPrefersEffectiveBinding(t *testing.T) {
	app, _, _ := hotkeyApp(t)
	app.syncHotkeys()

	// 窗口内那条默认就有：用户在窗口里按键，生效的是它，tooltip 就该报它。
	if got := app.hotkeyTip(hkPlayPause); got != "（Ctrl+Alt+P）" {
		t.Errorf("tooltip = %q，期望（Ctrl+Alt+P）", got)
	}
	// 两个作用域都没绑：不带后缀，别在按钮上写「（）」占位。
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Quit"), "")
	app.syncHotkeys()
	if got := app.hotkeyTip(hkQuit); got != "" {
		t.Errorf("未绑定的动作不该有 tooltip 后缀，实际 %q", got)
	}
	// 只绑全局时退回全局那条（这里显式换成媒体键，便于与窗口内默认区分）。
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Prev"), "")
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Prev"), "MediaPreviousTrack")
	app.syncHotkeys()
	if got := app.hotkeyTip(hkPrev); got != "（媒体上一曲键）" {
		t.Errorf("tooltip = %q，期望（媒体上一曲键）", got)
	}
	// 全局开关关掉之后它并不生效，后缀也要跟着消失。
	app.Conf.Set(hotkeyEnabledKey, false)
	app.syncHotkeys()
	if got := app.hotkeyTip(hkPrev); got != "" {
		t.Errorf("全局关闭后不该再报全局键，实际 %q", got)
	}
}

// TestSettingsPageHidesGlobalColumnOnWayland 是设置页的实测：Wayland 下
// 「全局」这一列（表头、录制格、解绑按钮、总开关）整段不出现，窗口内照常
// 能点；但全局绑定仍会通过门户注册，tooltip 也照常报出生效的那条。
func TestSettingsPageHidesGlobalColumnOnWayland(t *testing.T) {
	app, reg, _ := hotkeyApp(t)
	app.settings.tabSig().Set(hotkeysTab)
	app.invalidate()
	app.hotkeys.wayland = true
	// 全局绑一条媒体键、窗口内解掉：tooltip 应当报出这条仍然生效的全局绑定。
	app.Conf.Set(hotkeyConfKey(scopeGlobal, "Prev"), "MediaPreviousTrack")
	app.Conf.Set(hotkeyConfKey(scopeLocal, "Prev"), "")
	app.syncHotkeys()

	tester := ui.NewTester(app.View, 1200, 1100)
	tester.Frame()

	if tester.HasText("全局（后台也生效）") {
		t.Error("Wayland 下不该还有「全局」表头")
	}
	for _, label := range []string{"全局快捷键：播放/暂停", "清除全局快捷键：播放/暂停"} {
		if err := tester.Click(label); err == nil {
			t.Errorf("Wayland 下「%s」不该点得到", label)
		}
	}
	if !tester.HasText("由桌面持有") {
		t.Errorf("没有说明全局快捷键交给桌面：%v", tester.Texts())
	}
	if tester.HasText("启用全局快捷键") {
		t.Error("Wayland 下不该留一个和桌面冲突的总开关")
	}
	// 窗口内那一列必须还在，否则这个页面就没有可编辑的东西了。
	if err := tester.Click("窗口内快捷键：播放/暂停"); err != nil {
		t.Errorf("点不到窗口内录制格：%v", err)
	}
	// 全局绑定仍然注册，tooltip 要报出这条生效的媒体键。
	if tip := app.hotkeyTip(hkPrev); tip != "（媒体上一曲键）" {
		t.Errorf("tooltip 应报出生效的全局绑定，实际 %q", tip)
	}
	if !reg.has("MediaPreviousTrack") {
		t.Errorf("Wayland 下全局绑定应当送去注册：%v", reg.keys())
	}
}
