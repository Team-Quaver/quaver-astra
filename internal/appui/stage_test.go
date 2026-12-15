package appui

import (
	"image/color"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"
)

// TestClassicQRCKeepsWordSpaces 守住英文歌词的词间空格：逐字歌词里的
// 空格是独立 QRC 词，整句必须走同一份文本排版，不能按词拆成 Row 后把
// 空白词丢掉。
func TestClassicQRCKeepsWordSpaces(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	words := []player.QrcWord{
		{Time: 0, Dur: 0.9, Text: "Hayato"},
		{Time: 0.9, Dur: 0, Text: " "},
		{Time: 0.9, Dur: 2.1, Text: "Yamamoto"},
	}
	spans, starts := app.qrcWordSpans(words, []float32{1, 1, 0}, 20, karaokeColor)
	if len(spans) != 3 || len(starts) != 2 {
		t.Fatalf("英文空格词被丢弃：spans=%d starts=%d", len(spans), len(starts))
	}
	var got strings.Builder
	for _, span := range spans {
		got.WriteString(span.Text)
	}
	if got.String() != "Hayato Yamamoto" {
		t.Errorf("整句排版文本 = %q，期望保留词间空格", got.String())
	}
}

// TestQRCKanaRubyIsNotDuplicated 守住日语重复字：ruby 词的正文只在整句
// 排版里出现一次，注音作为同行的辅助文本，不额外叠一层正文。
func TestQRCKanaRubyIsNotDuplicated(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	ql := player.ParseQRC("[0,2000]震(0,1000)えて(1000,1000)\n[kana:1ふる]")[0]
	tester := ui.NewTester(func() {
		app.karaokeRubyLine(ql, true, 20, 300, style.Start, karaokeColor, false)
	}, 400, 200)
	tester.Frame()

	texts := tester.Texts()
	if len(texts) != 1 {
		t.Fatalf("ruby 行应只有一个文本元素，实测 %v", texts)
	}
	if texts[0] != "震えて ふる" {
		t.Errorf("ruby 行标签 = %q，期望正文与注音各出现一次", texts[0])
	}
}

// TestQRCKanaRubyBandHugsLyric 守住注音与正文的垂直间距：ruby 行只额外
// 占一行小字的高度，不能按正文行高再叠一层（否则注音和歌词之间会出现
// 一大片空白）。同一字号下 ruby 行高 = 正文行高 + 小字 ascent+descent。
func TestQRCKanaRubyBandHugsLyric(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	ql := player.ParseQRC("[0,2000]震(0,1000)えて(1000,1000)\n[kana:1ふる]")[0]
	const size = 20
	tester := ui.NewTester(func() {
		app.karaokeRubyLine(ql, true, size, 300, style.Start, karaokeColor, false)
	}, 400, 200)
	tester.Frame()

	r, ok := tester.Find("震えて ふる")
	if !ok {
		t.Fatalf("找不到 ruby 行；当前文本：%v", tester.Texts())
	}
	baseH := ui.ShapeText("震えて", style.Of(style.Font(app.lyricFontFamily()), style.FontSize(fz(size)), style.FontWeight(800)), 300).Height
	rm := ui.Font{Family: app.lyricFontFamily(), Size: fz(size * 0.45), Weight: 800}.Metrics()
	want := baseH + rm.Ascent + rm.Descent
	if math.Abs(float64(r.H-want)) > 1.5 {
		t.Errorf("ruby 行高 = %.1f，期望 %.1f（正文 %.1f + 注音 %.1f）——注音与正文间距过大",
			r.H, want, baseH, rm.Ascent+rm.Descent)
	}
	if r.H >= baseH*2 {
		t.Errorf("ruby 行高 = %.1f ≥ 正文两倍 %.1f：注音又占了一整行高", r.H, baseH*2)
	}
}

const testLyricFontFamily = "Quaver Test Sans"

var (
	testLyricFontOnce sync.Once
	testLyricFontErr  error
)

// registerTestLyricFont 注册一份随测试二进制带上的字体，返回 family 名。
// CI 的 Linux runner 没有装中文字体，按像素断言歌词时整行都画不出来，测试
// 会因环境而不是代码失败；ASCII 歌词 + 自带字体让这条用例保持自洽。
func registerTestLyricFont(t *testing.T) string {
	t.Helper()
	testLyricFontOnce.Do(func() {
		testLyricFontErr = ui.RegisterFont(goregular.TTF, testLyricFontFamily)
	})
	if testLyricFontErr != nil {
		t.Fatalf("注册测试字体失败：%v", testLyricFontErr)
	}
	return testLyricFontFamily
}

// TestKTVSweepSurvivesFollowingRows 守住 KTV 扫色的取值时机：绘制回调在帧末
// 才执行，而 a.karaBuf 是跨行复用的。当前句建完之后列表还会建后面的行，把
// 同一块 fills 覆盖成全 0；扫色边界若留到绘制时再算，当前句就只剩基底在
// 词尾翻亮，看起来就是「整词直接亮起来」。
func TestKTVSweepSurvivesFollowingRows(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	family := registerTestLyricFont(t)
	app.Conf.Set("Style.LyricFontMode", "custom")
	app.Conf.Set("Style.LyricFontCustom", family)

	const size = 40
	// 位置取 0：首词是 -1..1，进度正好一半；其余词在很远的将来，进度为 0。
	ql := player.QrcLine{
		Time: -1, Dur: 3, Text: "MMMM",
		Words: []player.QrcWord{{Time: -1, Dur: 2, Text: "MMMM"}},
	}
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		ql.Text += s
		ql.Words = append(ql.Words, player.QrcWord{Time: 10, Dur: 1, Text: s})
	}
	// 同样 8 个词，正好复用同一块 a.karaBuf 并覆盖成 0。
	tail := player.QrcLine{Time: 10, Dur: 2, Text: "aaaaaaaa"}
	for i := 0; i < 8; i++ {
		tail.Words = append(tail.Words, player.QrcWord{Time: 10, Dur: 1, Text: "a"})
	}

	tester := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Background(style.Hex("#10141a"))).Children(func() {
			app.karaokeRubyLine(ql, true, size, 400, style.Start, karaokeColor, false)
			app.karaokeRubyLine(tail, false, size, 400, style.Start, karaokeColor, false)
		})
	}, 500, 260)
	tester.Frame()

	r, ok := tester.Find(ql.Text)
	if !ok {
		t.Fatalf("找不到扫色行；当前文本：%v", tester.Texts())
	}
	wordW := ui.ShapeText("MMMM", style.Of(style.Font(family), style.FontSize(fz(size)), style.FontWeight(800)), 400).Width
	if wordW <= 0 {
		t.Fatalf("测试字体没有排出版本宽度（wordW=%.1f）", wordW)
	}
	img := tester.Image()
	maxLum := func(x0, x1 int) int {
		best := 0
		for x := x0; x < x1; x++ {
			for y := int(r.Y) + 1; y < int(r.Y+r.H)-1; y++ {
				if px := at(img, x, y); int(px.R) > best {
					best = int(px.R)
				}
			}
		}
		return best
	}
	// 两侧各离边界 0.15 个词宽，避开羽化带（0.16em ≈ 6.4px）与抗锯齿，
	// 只看真正的已唱/未唱区。
	left := maxLum(int(r.X+wordW*0.15), int(r.X+wordW*0.35))
	right := maxLum(int(r.X+wordW*0.65), int(r.X+wordW*0.85))
	if left < 200 {
		t.Errorf("当前词左半最亮像素 = %d，扫色层没有画出来（预期 >200）", left)
	}
	if left-right < 60 {
		t.Errorf("当前词左/右最亮 %d/%d：边界没有落在词内，像是整词直接翻亮", left, right)
	}
}

// TestQRCKanaRubyUsesLightThemeInk 守住浅色模式下 Ruby/注音的可读性：
// 注音必须跟正文走主题墨色，而不是写死白色。这里在浅色底上用浅色页的
// karaokeDim/karaokeLit 配色画一行带注音的歌词，注音带里必须有明显的深色
// 落墨；旧实现写死白色（alpha .52/.78）时这片区域与浅底几乎同色。
func TestQRCKanaRubyUsesLightThemeInk(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	family := registerTestLyricFont(t)
	app.Conf.Set("Style.LyricFontMode", "custom")
	app.Conf.Set("Style.LyricFontCustom", family)
	light := npPageFor(npThemeFor(false))

	ql := player.ParseQRC("[0,2000]震(0,1000)えて(1000,1000)\n[kana:1AB]")[0]
	if !ql.HasRuby() {
		t.Fatal("测试 QRC 没有解析出注音")
	}
	tester := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(light.base)).Children(func() {
			app.karaokeRubyLine(ql, true, 40, 360, style.Start, func(fill float32) style.Color {
				if fill >= 1 {
					return light.karaokeLit
				}
				return light.karaokeDim
			}, false)
		})
	}, 420, 180)
	tester.Frame()

	r, ok := tester.Find(ql.Text + " AB")
	if !ok {
		t.Fatalf("找不到 ruby 行；当前文本：%v", tester.Texts())
	}
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	dark := 0
	// 注音占行顶那一窄条（正文从 r.Y + rubyH 开始）；只数这一条里的深色像素。
	bandBottom := int(r.Y + r.H*0.42)
	for y := int(r.Y) + 1; y < bandBottom; y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			px := at(img, x, y)
			if colorLuminance(style.RGB(px.R, px.G, px.B)) < 0.4 {
				dark++
			}
		}
	}
	if dark < 8 {
		t.Errorf("浅色模式下注音带深色像素只有 %d 个：注音很可能仍是白字压在浅底上", dark)
	}
}
