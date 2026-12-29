package appui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestToplistArtExactAndFallback 守排行榜虚位封面的查表口径：
// 已知榜单走 EXACT 的专属图标/色相；「国风热歌榜」不能因为含「热歌」被
// 压成热歌榜的封面，也不能误命中首页四个主榜。
func TestToplistArtExactAndFallback(t *testing.T) {
	hot := toplistArtFor("热歌榜")
	guofeng := toplistArtFor("国风热歌榜")
	if hot.icon == guofeng.icon || hot.color == guofeng.color {
		t.Fatalf("国风热歌榜与热歌榜撞脸：%+v vs %+v", guofeng, hot)
	}
	if got := featuredToplistRank("国风热歌榜"); got != -1 {
		t.Fatalf("国风热歌榜不应命中主榜，rank=%d", got)
	}
	if got := featuredToplistRank("  热歌榜 "); got != 1 {
		t.Fatalf("trim 后精确匹配热歌榜应排第 1，实际 %d", got)
	}
	for i, title := range []string{"飙升榜", "热歌榜", "新歌榜", "流行指数榜"} {
		if got := featuredToplistRank(title); got != i {
			t.Errorf("%s 主榜顺序 = %d，期望 %d", title, got, i)
		}
	}

	// 未知榜单落到关键词规则；完全没线索的走兜底指南针。
	rocket := toplistArtFor("城市飙升特别榜")
	if rocket.icon != toplistArtIcons["rocket"] {
		t.Errorf("「飙升」关键词没有落到火箭图标")
	}
	fb := toplistArtFor("某个没见过的榜")
	if fb.icon != toplistArtIcons["compass"] || fb.color != toplistArtFallback.color {
		t.Errorf("未知榜单没有落到兜底封面：%+v", fb)
	}

	// EXACT 里的每个榜都要有可解析的图标（不是 nil），且 1.6 描边 SVG 走
	// 同一套 COL 占位符机制。
	for title, art := range toplistArtExact {
		if art.icon == nil {
			t.Errorf("%s 缺少图标", title)
		}
	}
	if body := toplistArtBodies["newSong"]; !strings.Contains(body, "COL") {
		t.Errorf("newSong 图标的填色路径应走 COL 占位符：%q", body)
	}
}

func TestToplistArtGradientDerivesFromColor(t *testing.T) {
	art := toplistArtFor("飙升榜")
	g := toplistArtGradient(art.color)
	if g.Angle != 135 {
		t.Fatalf("封面渐变角度 = %v，期望 135（左上亮右下暗）", g.Angle)
	}
	if g.From == g.To || g.From == art.color || g.To == art.color {
		t.Fatalf("封面渐变应由榜单色混白/黑得到：from=%v to=%v base=%v", g.From, g.To, art.color)
	}
}

// TestToplistArtIconsRender 守榜单封面的白色图标真的画出来：
// 曾经根节点的 stroke="COL" 没被替换，所有纯描边图标（火箭/火焰/柱状图/
// 指南针…）在封面上完全不可见，只剩一块渐变；只有带 fill 的新歌音符能看见。
func TestToplistArtIconsRender(t *testing.T) {
	for name, icon := range toplistArtIcons {
		view := func() {
			ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.Hex("#ff0000"))).Children(func() {
				ui.Icon(icon).Style(style.FontSize(32), style.TextColor(style.Hex("#ffffff")), style.AlignSelf(style.Center))
			})
		}
		tester := ui.NewTester(view, 40, 40)
		tester.Frame()
		img := tester.Image()
		if img == nil {
			t.Fatalf("%s：无法取得渲染结果", name)
		}
		n := 0
		for y := 0; y < 40; y++ {
			for x := 0; x < 40; x++ {
				c := at(img, x, y)
				if int(c.G) > 100 && int(c.B) > 100 {
					n++
				}
			}
		}
		if n < 8 {
			t.Errorf("榜单图标 %s 没有画出白色落墨（只有 %d 像素）", name, n)
		}
	}
}
