package appui

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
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
	tester := ui.NewTester(func(c *ui.Context) {
		app.karaokeRubyLine(c, ql, true, 20, 300, ui.Start, karaokeColor, false)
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
	tester := ui.NewTester(func(c *ui.Context) {
		app.karaokeRubyLine(c, ql, true, size, 300, ui.Start, karaokeColor, false)
	}, 400, 200)
	tester.Frame()

	r, ok := tester.Find("震えて ふる")
	if !ok {
		t.Fatalf("找不到 ruby 行；当前文本：%v", tester.Texts())
	}
	_, baseH := ui.ShapeText("震えて", ui.Font{Family: app.lyricFontFamily(), Size: fz(size), Weight: 800}, 300).Size()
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

// TestKTVSweepSurvivesFollowingRows 守住 KTV 扫色的取值时机：绘制回调在帧末
// 才执行，而 a.karaBuf 是跨行复用的。当前句建完之后列表还会建后面的行，把
// 同一块 fills 覆盖成全 0；扫色边界若留到绘制时再算，当前句就只剩基底在词尾
// 翻亮（日语单字词看起来就是「直接亮起来」），注音却仍按自己的时间轴推进。
func TestKTVSweepSurvivesFollowingRows(t *testing.T) {
	app, _ := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})

	// 位置取 0：首词是 -1..1，进度正好一半；其余词在很远的将来，进度为 0。
	ql := player.QrcLine{
		Time: -1, Dur: 3, Text: "口あいうえおかき",
		Words: []player.QrcWord{
			{Time: -1, Dur: 2, Text: "口", Ruby: []player.RubySpan{{Time: -1, Dur: 2, Text: "くち"}}},
		},
	}
	for _, s := range []string{"あ", "い", "う", "え", "お", "か", "き"} {
		ql.Words = append(ql.Words, player.QrcWord{Time: 10, Dur: 1, Text: s})
	}
	// 同样 8 个词，正好复用同一块 a.karaBuf 并覆盖成 0。
	tail := player.QrcLine{Time: 10, Dur: 2, Text: "ああああああああ"}
	for i := 0; i < 8; i++ {
		tail.Words = append(tail.Words, player.QrcWord{Time: 10, Dur: 1, Text: "あ"})
	}

	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Padding(8).Background(ui.Hex("#10141a")).Children(func() {
			app.karaokeRubyLine(c, ql, true, 40, 400, ui.Start, karaokeColor, false)
			app.karaokeRubyLine(c, tail, false, 40, 400, ui.Start, karaokeColor, false)
		})
	}, 500, 260)
	tester.Frame()

	r, ok := tester.Find("口あいうえおかき くち")
	if !ok {
		t.Fatalf("找不到扫色行；当前文本：%v", tester.Texts())
	}
	img := tester.Image()
	maxLum := func(x0, x1 int) int {
		best := 0
		for x := x0; x < x1; x++ {
			for y := int(r.Y+r.H) - 36; y < int(r.Y+r.H)-3; y++ {
				if px := at(img, x, y); int(px.R) > best {
					best = int(px.R)
				}
			}
		}
		return best
	}
	left := maxLum(int(r.X)+2, int(r.X)+20)
	// 边界后有两条羽化亮带（0.16em ≈ 6.4px），右侧取样从词尾前 10px 开始，
	// 避开羽化带，只看真正的未唱区。
	right := maxLum(int(r.X)+30, int(r.X)+38)
	if left < 200 {
		t.Errorf("当前词左半最亮像素 = %d，扫色层没有画出来（预期 >200）", left)
	}
	if left-right < 60 {
		t.Errorf("当前词左/右最亮 %d/%d：边界没有落在词内，像是整词直接翻亮", left, right)
	}
}
