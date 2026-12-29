package appui

import (
	"fmt"
	"image/color"
	"net/http"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// 这组回归守「关注蒙版盖在头像正圆上、圆外无残留、蒙版不挡进歌手页」。
//
// 病根（用户原话「是直接在图片上使用蒙版 Hover 啊……你这样好丑」）：
// 上一版在头像下方加了一行固定高按钮，既把卡片和歌手页头撑高，又把按钮放到了
// 头像外面。蒙版必须画在 1:1 圆头像盒内部（歌手页则画在覆盖层头像盒里），
// 用 Group+GroupHover 淡入；蒙版自身不接点击，只有正中圆形图标按钮吃点击。

func rgbSum(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }

func TestFollowSingerCardMaskHoverAndClickRouting(t *testing.T) {
	app, reqCh, _ := cardFollowFixture(t, true)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://cs1"},
			{Mid: "s2", Name: "林俊杰", Pic: "cover://cs2"},
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": true}}
	app.Covers.PutRaw("cover://cs1", solidCoverPNG(t, color.RGBA{R: 235, G: 65, B: 50, A: 255}))
	app.Covers.PutRaw("cover://cs2", solidCoverPNG(t, color.RGBA{R: 70, G: 120, B: 220, A: 255}))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card := mustFind(t, tester, "周杰伦")
	// 卡片高度必须回到「1:1 圆头像 + Gap(5) + 名字行」原高度，不能残留按钮预留行。
	wantH := card.W + 5 + fz(18)
	if d := card.H - wantH; d > 2 || d < -2 {
		t.Fatalf("卡片高度 %.1f 偏离原高度 %.1f（头像外残留了按钮行/空白）", card.H, wantH)
	}
	btn := mustFind(t, tester, "取消关注歌手")
	if absF32(btn.Center().X-(card.X+card.W/2)) > 1 || absF32(btn.Center().Y-(card.Y+card.W/2)) > 1 {
		t.Fatalf("关注图标未居中于圆头像：图标中心 %+v 头像中心 (%.1f,%.1f)", btn.Center(), card.X+card.W/2, card.Y+card.W/2)
	}

	cx := card.X + card.W/2
	// 非图标采样点：圆心上方 1/4 宽处（远离中央图标，又稳稳在圆内）；角点采样圆外方角。
	sp := ui.Point{X: cx, Y: card.Y + card.W*0.25}
	corner := ui.Point{X: card.X + 5, Y: card.Y + 5}
	px := func(p ui.Point) color.RGBA { return at(tester.Image(), int(p.X), int(p.Y)) }

	// 未悬停基准：指针停到远处。
	tester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	baseSp, baseCorner := px(sp), px(corner)

	// 1) 悬停圆内（非图标处）：圆内明显变暗，圆外方角不变暗，图标位置不动。
	tester.MoveTo(sp)
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if drop := rgbSum(baseSp) - rgbSum(px(sp)); drop < 100 {
		t.Fatalf("悬停头像圆内蒙版未明显压暗：基色和 %d → 当前 %d", rgbSum(baseSp), rgbSum(px(sp)))
	}
	if d := absDiff(rgbSum(baseCorner), rgbSum(px(corner))); d > 10 {
		t.Fatalf("圆外方角被蒙版涂黑/变化（色差 %d）——蒙版没有贴合圆", d)
	}
	afterBtn := mustFind(t, tester, "取消关注歌手")
	if afterBtn != btn {
		t.Fatalf("蒙版显隐导致图标位置/尺寸变化：%+v → %+v", btn, afterBtn)
	}

	// 指针移到图标自身：蒙版保持可见（GroupHover 不断）。
	tester.MoveTo(btn.Center())
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if drop := rgbSum(baseSp) - rgbSum(px(sp)); drop < 100 {
		t.Fatalf("指针落在图标上时蒙版淡出了（色差仅 %d）", drop)
	}

	// 2) 悬停圆外（方角、名字行）：无蒙版。
	for name, p := range map[string]ui.Point{
		"方角":  corner,
		"名字行": {X: cx, Y: card.Y + card.W + 5 + fz(9)},
	} {
		tester.MoveTo(p)
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		if d := absDiff(rgbSum(baseSp), rgbSum(px(sp))); d > 10 {
			t.Errorf("悬停%s时头像不应出蒙版（头像色差 %d）", name, d)
		}
	}

	// 3) 蒙版非图标区域点击仍进歌手页（先悬停让蒙版显现，再点非图标圆内点）。
	tester.MoveTo(sp)
	tester.Advance(200 * time.Millisecond)
	tester.ClickAt(sp)
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Fatalf("点击蒙版非图标区域后路由 = %q，期望 /singer/s1", got)
	}

	// 4) 点图标自身只走关注/取消确认，路由不变；点「取消」零请求。
	app.Router.Push("/singers")
	tester.Frame()
	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("点击蒙版中心图标失败：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点击蒙版图标冒泡成了路由跳转：%q", got)
	}
	if !app.unfollowDialogState().open.Get() {
		t.Fatal("点已关注图标应弹出取消关注确认框")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击取消失败：%v", err)
	}
	select {
	case r := <-reqCh:
		t.Fatalf("点取消不应发请求，收到 %q", r)
	default:
	}
}

func TestSingerPageMaskHoverOnOverlayAndScroll(t *testing.T) {
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})

	avatar := mustFind(t, tester, "歌手头像")
	btn := mustFind(t, tester, "关注歌手")
	// 蒙版与图标在覆盖层头像盒内：图标中心与头像中心重合，而不是排在头像下面。
	if absF32(btn.Center().X-avatar.Center().X) > 1 || absF32(btn.Center().Y-avatar.Center().Y) > 1 {
		t.Fatalf("歌手页关注图标未居中于覆盖层头像：图标中心 %+v 头像中心 %+v", btn.Center(), avatar.Center())
	}

	sp := ui.Point{X: avatar.Center().X, Y: avatar.Y + 24} // 圆内非图标点
	corner := ui.Point{X: avatar.X + 5, Y: avatar.Y + 5}
	px := func(p ui.Point) color.RGBA { return at(tester.Image(), int(p.X), int(p.Y)) }

	tester.MoveTo(ui.Point{X: testWinW - 10, Y: testWinH - 10})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	baseSp, baseCorner := px(sp), px(corner)

	// 悬停圆内：覆盖层头像被蒙版压暗（证明蒙版画在覆盖层上面而不是被滚动内容盖住）。
	tester.MoveTo(sp)
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if drop := rgbSum(baseSp) - rgbSum(px(sp)); drop < 100 {
		t.Fatalf("歌手页覆盖层头像蒙版未压暗头像：基色和 %d → %d", rgbSum(baseSp), rgbSum(px(sp)))
	}
	if d := absDiff(rgbSum(baseCorner), rgbSum(px(corner))); d > 10 {
		t.Fatalf("歌手页蒙版溢出圆外方角（角点色差 %d）", d)
	}

	// 移出圆外：蒙版消失。
	tester.MoveTo(corner)
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if d := absDiff(rgbSum(baseSp), rgbSum(px(sp))); d > 10 {
		t.Fatalf("悬停圆外时歌手页头像蒙版未消失（色差 %d）", d)
	}

	// 指针落在图标上蒙版保持可见；歌手页头像（含蒙版非图标区）不可点、不发关注请求。
	tester.MoveTo(sp)
	tester.Advance(200 * time.Millisecond)
	tester.MoveTo(btn.Center())
	tester.Advance(100 * time.Millisecond)
	tester.Frame()
	if drop := rgbSum(baseSp) - rgbSum(px(sp)); drop < 100 {
		t.Fatalf("歌手页指针落在图标上时蒙版应保持可见（当前压暗 %d）", drop)
	}
	tester.ClickAt(sp)
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Fatalf("歌手页蒙版非图标区点击不应跳路由，got %q", got)
	}
	select {
	case r := <-reqCh:
		t.Fatalf("点歌手页蒙版非图标区不应发关注请求，收到 %q", r)
	default:
	}

	// 蒙版/图标不能吞滚轮：给足行让页面可滚动，指针在头像圆上滚轮页面仍滚动。
	st := app.singers["s1"]
	for i := 0; i < 40; i++ {
		st.hot = append(st.hot, player.Song{Mid: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("补充歌曲 %d", i), Artists: "周杰伦"})
	}
	app.invalidate()
	tester.Frame()
	beforeY := st.scroll.Y()
	tester.Scroll(ui.Point{X: avatar.Center().X, Y: avatar.Y + 24}, 0, 600)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	if st.scroll.Y() <= beforeY {
		t.Fatalf("歌手页蒙版吞掉了滚轮：滚动偏移 %.1f（前 %.1f）", st.scroll.Y(), beforeY)
	}
	// 吸顶缩成小头像（p 增大）后蒙版整体淡出：再悬停小头像不应盖深色蒙版，点中心也不触发关注。
	for i := 0; i < 30 && st.sticky.p < 0.5; i++ {
		tester.Advance(100 * time.Millisecond)
		tester.Frame()
	}
	if st.sticky.p < 0.5 {
		t.Fatalf("滚动后吸顶进度 p=%.2f 未上来，无法验证小头像蒙版隐藏", st.sticky.p)
	}
	// 清空之前成功关注留下的 toast 文本干扰（像素只看小头像区域），基线先移到非头像处取小圆像素。
	tester.MoveTo(ui.Point{X: testWinW - 10, Y: testWinH - 10})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	smallPt := ui.Point{X: stickyCoverBaseX + stickySmallCover/2, Y: topBarH + stickyCoverSmallY + stickySmallCover/2}
	smallBase := px(smallPt)
	tester.MoveTo(smallPt)
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if d := absDiff(rgbSum(smallBase), rgbSum(px(smallPt))); d > 15 {
		t.Fatalf("吸顶小头像上不应再显示蒙版（悬停前后色差 %d）", d)
	}
	tester.ClickAt(smallPt)
	select {
	case r := <-reqCh:
		t.Fatalf("吸顶小头像蒙版已淡出时不应再响应图标点击，收到 %q", r)
	default:
	}
}

// TestSingerPageOverlayIconClickSendsFollow 在默认 Tester 口径（不并发驱动后台重建）下
// 验证覆盖层蒙版里的图标按钮自身可点：点「关注歌手」直接发 POST 关注。
func TestSingerPageOverlayIconClickSendsFollow(t *testing.T) {
	_, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})
	if err := tester.Click("关注歌手"); err != nil {
		t.Fatalf("点击歌手页覆盖层关注图标失败：%v", err)
	}
	select {
	case r := <-reqCh:
		if r != http.MethodPost+" /singer/s1/follow" {
			t.Fatalf("关注请求 = %q", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点击覆盖层关注图标未发出 POST 请求")
	}
}
