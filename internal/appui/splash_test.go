package appui

import (
	"image/png"

	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// splashTestNow is the Tester's clock: its first frame is at
// time.Unix(1_000_000, 0), not the wall clock.
var splashTestNow = time.Unix(1_000_000, 0)

// TestSplashHiddenWithoutAttach：测试里直接构造的 App 未走 Attach，
// splashAt 为零值，启动画面恒不显示——首帧与既有定妆照不能被遮盖。
func TestSplashHiddenWithoutAttach(t *testing.T) {
	app, tester := testApp(t)
	tester.Frame()
	if app.splashDone {
		t.Fatal("splashAt 为零值时不应把 splashDone 置真")
	}
	if _, found := tester.Find("启动画面"); found {
		t.Fatal("splashAt 为零值时不应渲染启动画面")
	}
}

// TestSplashLifecycle：起算后进入时间轴（找得到启动画面层与署名字样），
// 时间轴走完后 splashDone 置真、层彻底撤掉。
func TestSplashLifecycle(t *testing.T) {
	app, tester := testApp(t)
	app.splashAt = splashTestNow.Add(-3 * time.Second) // 3.0s：字标与署名均已出现，未到淡出
	app.invalidate()
	tester.Frame()
	if _, found := tester.Find("启动画面"); !found {
		t.Fatal("时间轴中段应渲染启动画面层")
	}
	if !tester.HasText("Built by Team Quaver") {
		t.Fatal("时间轴中段应出现 Built by Team Quaver")
	}
	if app.splashDone {
		t.Fatal("3.0s 处不应已结束（淡出 4.0s 才开始）")
	}

	app.splashAt = splashTestNow.Add(-(splashFadeDelay + splashFadeDur + time.Second))
	app.invalidate()
	tester.Frame()
	tester.Frame()
	if !app.splashDone {
		t.Fatal("时间轴走完后应把 splashDone 置真")
	}
	if _, found := tester.Find("启动画面"); found {
		t.Fatal("splashDone 后不应再渲染启动画面层")
	}
}

// TestSplashWarmsMainBehindSplash：内容动画结束后，主界面先建在启动画面
// 背后；淡出撤层时不用再当场冷启动一整页，也就不会闪出空底色。
func TestSplashWarmsMainBehindSplash(t *testing.T) {
	app, tester := testApp(t)
	app.splashAt = splashTestNow.Add(-splashWarmDelay)
	app.invalidate()
	tester.Frame()
	if !app.splashWarmed {
		t.Fatal("内容动画结束后应在启动画面背后先建主界面")
	}
	if _, found := tester.Find("启动画面"); !found {
		t.Fatal("暖场时启动画面仍应盖在最上")
	}
	if _, found := tester.Find("播放进度"); !found {
		t.Fatal("暖场时应已建出主界面（播放条）")
	}
	if !app.splashFadeAt.IsZero() {
		t.Fatal("暖场那一帧不应已经开始淡出")
	}
}

// TestSplashFadeThenRemove：暖场之后淡出按绘制期时钟走完，层被撤掉，
// 全程启动画面仍在主界面之上。
func TestSplashFadeThenRemove(t *testing.T) {
	app, tester := testApp(t)
	app.splashAt = splashTestNow.Add(-splashWarmDelay)
	app.invalidate()
	tester.Frame() // 暖场，并排下 4.0s 的淡出启动定时器
	tester.Advance(splashFadeDelay - splashWarmDelay + splashFadeDur + 100*time.Millisecond)
	if app.splashFadeAt.IsZero() {
		t.Fatal("淡出应在暖场之后起算")
	}
	if !app.splashDone {
		t.Fatal("淡出结束后应撤层")
	}
	if _, found := tester.Find("启动画面"); found {
		t.Fatal("撤层后不应再渲染启动画面")
	}
}

// TestSplashSkip：Escape 把时钟拨到淡出起点，跳过后续动画。
func TestSplashSkip(t *testing.T) {
	app, tester := testApp(t)
	app.splashAt = splashTestNow.Add(-time.Second) // 1.0s：动画进行中
	app.invalidate()
	tester.Frame()
	if _, found := tester.Find("启动画面"); !found {
		t.Fatal("应找到启动画面层")
	}
	before := app.splashAt
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if before.Sub(app.splashAt) < 2*time.Second {
		t.Fatalf("Escape 没有把启动时钟拨到淡出起点：只早了 %v", before.Sub(app.splashAt))
	}
}

// TestSplashShots 把启动画面的几个关键帧导出成 PNG 定妆照（与
// TestUIShots 同一环境变量门控）：淡入中、星星亮起、字标形成、完整画面、淡出中。
func TestSplashShots(t *testing.T) {
	dir := os.Getenv("QUAVER_SHOTS_DIR")
	if dir == "" {
		t.Skip("设置 QUAVER_SHOTS_DIR 以导出启动画面定妆照")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	frames := []struct {
		name   string
		offset time.Duration
	}{
		{"splash-1-logo.png", 450 * time.Millisecond},
		{"splash-2-star.png", 1200 * time.Millisecond},
		{"splash-3-wordmark.png", 2600 * time.Millisecond},
		{"splash-4-full.png", 3500 * time.Millisecond},
		{"splash-5-fade.png", 4300 * time.Millisecond},
	}
	for _, mode := range []string{"light", "dark"} {
		for _, f := range frames {
			app, _ := testApp(t)
			app.Conf.Set("Style.Theme", mode)
			// 固定相对帧时钟，慢机器上也不会把关键帧渲染成后续阶段。
			tester := ui.NewTester(func() {
				c := ui.Current()
				app.splashAt = c.Now().Add(-f.offset)
				// 淡出现在从 splashFadeAt 起算（暖场之后才起表）：定妆照
				// 要续上原来的时间轴，关键帧才是「播到 4.3s」的样子。
				if f.offset > splashFadeDelay {
					app.splashFadeAt = c.Now().Add(-(f.offset - splashFadeDelay))
				}
				app.invalidate()
				app.View()
			}, 1000, 700)
			out, err := os.Create(filepath.Join(dir, mode+"-"+f.name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(out, tester.Image()); err != nil {
				out.Close()
				t.Fatal(err)
			}
			if err := out.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSplashThemeModes(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(func() {
		c := ui.Current()
		app.splashAt = c.Now().Add(-3500 * time.Millisecond)
		app.invalidate()
		app.View()
	}, 1000, 700)
	// 在同一个视图内切换，既覆盖强制主题优先级，也覆盖系统实时变化。
	for _, tc := range []struct {
		mode                 string
		systemDark, wantDark bool
	}{
		{"light", true, false}, {"dark", false, true},
		{"system", true, true}, {"system", false, false},
	} {
		app.Conf.Set("Style.Theme", tc.mode)
		app.invalidate()
		tester.SetDark(tc.systemDark)
		app.invalidate()
		tester.Frame()
		want := splashColors(tc.wantDark)
		if got := tester.Image().RGBAAt(4, 4); got.R != want.bg.R || got.G != want.bg.G || got.B != want.bg.B {
			t.Fatalf("mode=%s systemDark=%v 背景=%v，期望 %v", tc.mode, tc.systemDark, got, want.bg)
		}
		if app.dark.Load() != tc.wantDark {
			t.Fatal("Splash 与应用主题不同步")
		}
		if !tester.HasText("Built by Team Quaver") {
			t.Fatal("主题切换丢失署名")
		}
	}
}

func TestSplashPaletteContrastAndLogo(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := splashColors(dark)
		for name, color := range map[string]s.Color{"title": p.ink, "credit": p.credits} {
			if ratio := contrastRatio(color, p.bg); ratio < 4.5 {
				t.Errorf("dark=%v %s 对比度=%.2f，期望至少 4.5", dark, name, ratio)
			}
		}
		if ratio := contrastRatio(p.accent, p.bg); ratio < 3 {
			t.Errorf("dark=%v 手写字/星星对比度=%.2f，期望至少 3", dark, ratio)
		}
		im := ui.Render(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.bg)).Children(func() {
				ui.Image(p.logo).Style(s.Width(512), s.Height(512))
			})
		}, 512, 512, 1)
		// 母版 (60,60) 落在奶油底板内部，透明派生图不能在此留下色块。
		for _, xy := range [][2]int{{60, 60}, {256, 450}} {
			got := im.RGBAAt(xy[0], xy[1])
			if got.R != p.bg.R || got.G != p.bg.G || got.B != p.bg.B {
				t.Errorf("dark=%v 图标残留底板：(%d,%d)=%v", dark, xy[0], xy[1], got)
			}
		}
		// 音符实心区：检查深色图标确实被提亮，而非只改了窗口背景。
		got := im.RGBAAt(150, 290)
		want := s.Hex("#525da1")
		if dark {
			want = s.Hex("#9ba5eb")
		}
		if got.R != want.R || got.G != want.G || got.B != want.B {
			t.Errorf("dark=%v 音符=%v，期望 %v", dark, got, want)
		}
	}
}

func TestSplashWordmarkScale(t *testing.T) {
	app, _ := testApp(t)
	tester := ui.NewTester(func() {
		c := ui.Current()
		app.splashAt = c.Now().Add(-3500 * time.Millisecond)
		app.invalidate()
		app.View()
	}, 940, 600)
	for _, scale := range []float32{1, 1.5, 2} {
		tester.SetPreferences(ui.Preferences{TextScale: scale})
		q, qOK := tester.Find("Quaver")
		a, aOK := tester.Find("Astra")
		if !qOK || !aOK {
			t.Fatal("缺少字标")
		}
		if q.X < 0 || q.X+q.W > a.X || a.X+a.W > 940 {
			t.Errorf("scale=%v 字标重叠或越界：Quaver=%v Astra=%v", scale, q, a)
		}
	}
}
