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

// 这组回归守「关注/取消关注只在头像圆上 Hover，且不影响点进歌手页」。
//
// 病根（用户原话）：旧版列表卡片把 .Group() 放在整张卡上、按钮挂在右下角，
// 结果悬停名字行或卡片四角都会亮按钮，且位置像「跟在旁边的另一个按钮」；
// 歌手页把 Group 放在「占位盒 + 按钮行」整列上，左列空白和按钮行也会触发。
// MyGo 的 Radius 只管画不管命中（e.holds 只看矩形），必须用 Group+HitTest 限圆，
// 并给按钮叠加自身 Hover(Opacity(1)) 防止从头像移向按钮途中淡出。

func TestFollowSingerCardCircleOnlyHoverAndClickRouting(t *testing.T) {
	app, reqCh, _ := cardFollowFixture(t, true)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://cs1"},
			{Mid: "s2", Name: "林俊杰", Pic: "cover://cs2"},
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": true}}
	// 预置纯色头像位图：不触发任何异步拉图/封面回写 goroutine。
	app.Covers.PutRaw("cover://cs1", solidCoverPNG(t, color.RGBA{R: 210, G: 80, B: 60, A: 255}))
	app.Covers.PutRaw("cover://cs2", solidCoverPNG(t, color.RGBA{R: 70, G: 120, B: 210, A: 255}))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card := mustFind(t, tester, "周杰伦")
	btn := mustFind(t, tester, "取消关注歌手")
	if d := (btn.X + btn.W/2) - (card.X + card.W/2); d > 1 || d < -1 {
		t.Fatalf("卡片按钮未在头像正下方居中：btn 中心 x=%.1f 卡中心 x=%.1f", btn.X+btn.W/2, card.X+card.W/2)
	}

	// 基准图：指针停在远离卡片的空白处，按钮不可见。
	tester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	baseImg := tester.Image()

	btnDiffAt := func(label string, p ui.Point) int {
		tester.MoveTo(p)
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		return pixelDiffCount(baseImg, tester.Image(), btn)
	}
	assertHidden := func(label string, p ui.Point) {
		t.Helper()
		if d := btnDiffAt(label, p); d > 4 {
			t.Errorf("悬停%s (%+.0f,%.0f) 不应显现按钮，按钮区变了 %d 像素", label, p.X, p.Y, d)
		}
	}
	assertShown := func(label string, p ui.Point) {
		t.Helper()
		if d := btnDiffAt(label, p); d < 60 {
			t.Errorf("悬停%s (%+.0f,%.0f) 应显现按钮，按钮区只变了 %d 像素", label, p.X, p.Y, d)
		}
	}

	// 1) 圆外区域一律不显现：方形四角（圆外）、按钮行两侧空白、名字行。
	assertHidden("头像方盒左上角（圆外）", ui.Point{X: card.X + 6, Y: card.Y + 6})
	assertHidden("头像方盒右下角（圆外）", ui.Point{X: card.X + card.W - 6, Y: card.Y + card.W - 6})
	assertHidden("按钮行左侧空白", ui.Point{X: card.X + 12, Y: btn.Center().Y})
	nameY := card.Y + card.W + 4 + singerFollowRowHeight + 12
	assertHidden("名字行", ui.Point{X: card.X + card.W/2, Y: nameY})

	// 2) 圆内悬停显现；移到按钮上仍保持可见。
	assertShown("头像圆内（上部）", ui.Point{X: card.X + card.W/2, Y: card.Y + 24})
	assertShown("头像圆心", ui.Point{X: card.X + card.W/2, Y: card.Y + card.W/2})
	assertShown("按钮自身", btn.Center())

	// 3) 点头像圆照常进歌手页（悬停组 HitTest 不挡卡片 OnClick）。
	tester.ClickAt(ui.Point{X: card.X + card.W/2, Y: card.Y + card.W/2})
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Fatalf("点击卡片头像后路由 = %q，期望 /singer/s1", got)
	}

	// 回到列表，点按钮自身只开取消关注确认框、不跳转歌手页，点取消零请求。
	app.Router.Push("/singers")
	tester.Frame()
	tester.MoveTo(btn.Center())
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("点击卡片关注按钮失败：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点击关注按钮冒泡成了路由跳转：当前路由 %q", got)
	}
	if !app.unfollowDialogState().open.Get() {
		t.Fatal("已关注卡片点按钮应弹出二次确认框")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击确认框取消失败：%v", err)
	}
	select {
	case r := <-reqCh:
		t.Fatalf("点取消不应发请求，收到 %q", r)
	default:
	}
}

func TestSingerPageFollowCircleOnlyHoverAndScroll(t *testing.T) {
	app, tester, _ := singerFollowViewFixture(t, map[string]bool{}, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})

	avatar := mustFind(t, tester, "歌手头像")
	btn := mustFind(t, tester, "关注歌手")
	if btn.Y < avatar.Y+avatar.H || (btn.X+btn.W/2) < avatar.X || (btn.X+btn.W/2) > avatar.X+avatar.W {
		t.Fatalf("歌手页按钮未在头像下方居中：btn=%+v avatar=%+v", btn, avatar)
	}

	tester.MoveTo(ui.Point{X: testWinW - 10, Y: testWinH - 10})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	baseImg := tester.Image()

	btnDiffAt := func(p ui.Point) int {
		tester.MoveTo(p)
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		return pixelDiffCount(baseImg, tester.Image(), btn)
	}

	// 圆外：168 方盒左上角（圆外）、按钮行左侧空白都不显现。
	for name, p := range map[string]ui.Point{
		"168 方盒左上角（圆外）": {X: avatar.X + 6, Y: avatar.Y + 6},
		"168 方盒右下角（圆外）": {X: avatar.X + avatar.W - 6, Y: avatar.Y + avatar.H - 6},
		"按钮行左侧空白":       {X: avatar.X + 10, Y: btn.Center().Y},
	} {
		if d := btnDiffAt(p); d > 4 {
			t.Errorf("悬停%s不应显现按钮，变了 %d 像素", name, d)
		}
	}
	// 圆内显现、按钮自身悬停保持可见。
	if d := btnDiffAt(ui.Point{X: avatar.X + avatar.W/2, Y: avatar.Y + 24}); d < 60 {
		t.Fatalf("悬停歌手页头像圆内应显现按钮，只变了 %d 像素", d)
	}
	if d := btnDiffAt(btn.Center()); d < 60 {
		t.Fatalf("移到歌手页关注按钮上按钮应保持可见，只变了 %d 像素", d)
	}

	// 悬停层不能吞滚轮：给足歌曲行让页面可滚动，指针停在头像圆上滚轮，页面仍向下滚动。
	st := app.singers["s1"]
	for i := 0; i < 40; i++ {
		st.hot = append(st.hot, player.Song{Mid: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("补充歌曲 %d", i), Artists: "周杰伦"})
	}
	app.invalidate()
	tester.Frame()
	beforeY := st.scroll.Y()
	tester.Scroll(ui.Point{X: avatar.X + avatar.W/2, Y: avatar.Y + avatar.H/2}, 0, 200)
	tester.Frame()
	if st.scroll.Y() <= beforeY {
		t.Fatalf("头像圆悬停层吞掉了滚轮：滚动偏移 %.1f 未前进（前 %.1f）", st.scroll.Y(), beforeY)
	}
}
