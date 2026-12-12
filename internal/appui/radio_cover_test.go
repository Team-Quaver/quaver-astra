package appui

import (
	"image/color"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestRadioClosedCoverIsThemedGradient 钉住无限电台关闭态的封面：不再借用
// 推荐歌单的图片，而是主题强调色在浅色模式落入纸白、深色模式落入近黑，
// 中间保留无限图标。首页卡片右侧已换成快捷跳转，关闭态封面只出现在电台
// 页的主舞台上，所以这里按住自动开台、直接渲染 /guess。打开后的曲目封面
// 走另一条分支，不在这里断言。
func TestRadioClosedCoverIsThemedGradient(t *testing.T) {
	cases := []struct {
		name      string
		mode      string
		dark      bool
		corner    func(float64) bool
		cornerMsg string
	}{
		{
			name: "浅色模式落到白底", mode: "light", dark: true,
			corner:    func(l float64) bool { return l > 0.75 },
			cornerMsg: "浅色模式的渐变外缘应是亮白",
		},
		{
			name: "深色模式落到黑底", mode: "dark", dark: false,
			corner:    func(l float64) bool { return l < 0.05 },
			cornerMsg: "深色模式的渐变外缘应是近黑",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := homeNavApp(t)
			app.Conf.Set("Style.Theme", tc.mode)
			app.invalidate()
			// 电台页进场会自动开台；钉住关闭态就把它按住，让封面分支稳定。
			app.guess = guessState{autoStarted: true}
			tester := ui.NewTester(app.View, 1280, 900)
			// 桌面外观故意与强制主题相反，确认封面认的是应用设置。
			tester.SetDark(tc.dark)
			app.Router.Push("/guess")
			tester.Frame()
			// 推进时间让 260ms 的整页入场播完：动画第一帧整页 Opacity(0)，
			// 直接采样会取到全透明像素。
			tester.Advance(300 * time.Millisecond)
			tester.Frame()

			r, ok := tester.Find("无限电台封面")
			if !ok {
				t.Fatalf("没有找到关闭态封面；当前帧文本：%v", tester.Texts())
			}
			img := tester.Image()
			corner := img.RGBAAt(int(r.X)+10, int(r.Y)+10)
			if l := relativeLuminance(toUIColor(corner)); !tc.corner(l) {
				t.Errorf("%s：外缘亮度 %.3f，采样色 %v", tc.cornerMsg, l, corner)
			}

			// 图标正中会盖住渐变，取图标右侧的环带：仍应保留强调色的青蓝。
			// 电台页的封面是 252 见方、92px 的无限图标，采样点要在图标外
			// （半径约 46）又在渐变 0.5 渐变档（半径 126×0.5=63）附近。
			ring := img.RGBAAt(int(r.X+r.W*0.5)+52, int(r.Y+r.H*0.5))
			if int(ring.B) < int(ring.R)+24 || int(ring.G) < int(ring.R)+24 {
				t.Errorf("封面内圈没有主题强调色，采样色 %v", ring)
			}
		})
	}
}

// TestHomeRadioCardFollowsTheme 钉住首页电台卡的卡面：浅色主题不该再在
// 纸色首页上压一整块黑，深色主题也不该退回旧 hero 的硬编码颜色。
func TestHomeRadioCardFollowsTheme(t *testing.T) {
	cases := []struct {
		name   string
		mode   string
		bright bool
	}{
		{"浅色主题卡面是浅色", "light", true},
		{"深色主题卡面是深色", "dark", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, tester := homeNavApp(t)
			app.Conf.Set("Style.Theme", tc.mode)
			app.invalidate()
			tester.Frame()

			r, ok := tester.Find("无限电台卡片")
			if !ok {
				t.Fatalf("没有找到首页无限电台卡片；当前帧文本：%v", tester.Texts())
			}
			// 采样信息区右上角：远离封套渐变、按钮光晕与描边。
			px := tester.Image().RGBAAt(int(r.X+r.W-16), int(r.Y+16))
			l := relativeLuminance(toUIColor(px))
			if tc.bright && l < 0.5 {
				t.Errorf("浅色主题下卡面亮度 %.3f（%v），仍是一块深色", l, px)
			}
			if !tc.bright && l > 0.2 {
				t.Errorf("深色主题下卡面亮度 %.3f（%v），过亮", l, px)
			}
		})
	}
}

func toUIColor(c color.RGBA) s.Color { return s.RGB(c.R, c.G, c.B) }
