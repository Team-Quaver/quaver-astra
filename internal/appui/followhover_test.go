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

// 这组回归守「头像底部圆弧状态条：始终可见、不靠 hover、只有弧可点、弧外照进歌手页」。
//
// 病根（用户连续否掉按钮行/窄触发/整圆蒙版后的原话「放在底部一个圆弧状态不行吗？不要整体 Hover 啊」）：
// 关注状态必须一眼贴在头像底边可见（未关注深弧白 +、已关注强调色弧白 −），不能等悬停才压暗整圆，
// 也不能让圆心或弧外区域误触发关注。圆弧用扇环 path 画，并用同一条 path 做 HitTest。

func rgbSum(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }

// singerArcClickPoint 取圆头像盒底部扇环内的一个确定点击点（距圆心 0.7R 正下方，
// 扇环内径 0.6R、外径 R，落在弧带内且绝不等于圆心）。
func singerArcClickPoint(box ui.Rect) ui.Point {
	return ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2 + box.W*0.35}
}

// clickSingerArc 点击 label 对应的第一个弧元素里的弧内点（而不是全圆盒的中心）。
func clickSingerArc(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	box := mustFind(t, tester, label)
	p := singerArcClickPoint(box)
	if !avatarArcPath(box).Contains(p.X, p.Y) {
		t.Fatalf("测试辅助点 (%+.1f,%.1f) 不在圆弧扇环内：box=%+v", p.X, p.Y, box)
	}
	tester.ClickAt(p)
}

func TestAvatarArcPathShape(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 168, H: 168}
	cx, cy := r.X+84, r.Y+84
	p := avatarArcPath(r)
	if !p.Contains(cx, cy+0.8*84) {
		t.Fatal("扇环底部正下方中点应在弧内")
	}
	for name, pt := range map[string]ui.Point{
		"圆心":   {X: cx, Y: cy},
		"顶部":   {X: cx, Y: cy - 0.8*84},
		"左侧中腰": {X: cx - 0.8*84, Y: cy},
		"弧上内缘": {X: cx, Y: cy + 0.5*84}, // 高于内半径 0.6R，属于圆心区域而非弧带
	} {
		if p.Contains(pt.X, pt.Y) {
			t.Errorf("%s (%+.0f,%+.0f) 不应被圆弧覆盖", name, pt.X, pt.Y)
		}
	}
}

func TestFollowSingerCardArcAlwaysVisibleAndClickRouting(t *testing.T) {
	app, reqCh, _ := cardFollowFixture(t, false)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://cs1"}, // 已关注 → 强调色弧 −
			{Mid: "s2", Name: "林俊杰", Pic: "cover://cs2"}, // 未关注 → 深色弧 +
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": false}}
	app.Covers.PutRaw("cover://cs1", solidCoverPNG(t, color.RGBA{R: 235, G: 65, B: 50, A: 255}))
	app.Covers.PutRaw("cover://cs2", solidCoverPNG(t, color.RGBA{R: 70, G: 120, B: 220, A: 255}))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card1 := mustFind(t, tester, "周杰伦")
	mustFind(t, tester, "林俊杰")
	if wantH := card1.W + 5 + fz(18); absF32(card1.H-wantH) > 2 {
		t.Fatalf("卡片高度 %.1f 偏离紧凑高度 %.1f", card1.H, wantH)
	}
	arc1 := mustFind(t, tester, "取消关注歌手")
	arc2 := mustFind(t, tester, "关注歌手")

	// 1) 不悬停时弧可见，且两种状态颜色一眼可辨。
	arcSample := func(box ui.Rect) ui.Point {
		p := ui.Point{X: box.X + box.W*0.37, Y: box.Y + box.H*0.87}
		if !avatarArcPath(box).Contains(p.X, p.Y) {
			t.Fatalf("弧内采样点不在弧内：box=%+v", box)
		}
		return p
	}
	s1, s2 := arcSample(arc1), arcSample(arc2)
	c1Arc := at(tester.Image(), int(s1.X), int(s1.Y))
	c2Arc := at(tester.Image(), int(s2.X), int(s2.Y))
	if absDiff(rgbSum(c1Arc), rgbSum(c2Arc)) < 80 {
		t.Fatalf("已关注弧与未关注弧颜色太接近（%+v vs %+v），状态不够一眼可辨", c1Arc, c2Arc)
	}

	// 2) 头像非弧区域不被压暗，且悬停任意位置像素无变化（不要整体 Hover）。
	center1 := ui.Point{X: card1.X + card1.W/2, Y: card1.Y + card1.W/2}
	top1 := ui.Point{X: center1.X, Y: card1.Y + card1.W*0.25}
	corner1 := ui.Point{X: card1.X + 5, Y: card1.Y + 5}
	baselineArc := at(tester.Image(), int(s1.X), int(s1.Y))
	baseTop := at(tester.Image(), int(top1.X), int(top1.Y))
	baseCenter := at(tester.Image(), int(center1.X), int(center1.Y))
	baseCorner := at(tester.Image(), int(corner1.X), int(corner1.Y))

	for name, p := range map[string]ui.Point{
		"圆心":  center1,
		"弧上":  s1,
		"方角":  corner1,
		"名字行": {X: center1.X, Y: card1.Y + card1.W + 5 + fz(9)},
	} {
		tester.MoveTo(p)
		tester.Advance(200 * time.Millisecond)
		tester.Frame()
		if d := absDiff(rgbSum(baseTop), rgbSum(at(tester.Image(), int(top1.X), int(top1.Y)))); d > 8 {
			t.Errorf("悬停%s后上半头像颜色变了（差 %d）——出现了整体压暗/hover 效果", name, d)
		}
		if d := absDiff(rgbSum(baseCenter), rgbSum(at(tester.Image(), int(center1.X), int(center1.Y)))); d > 8 {
			t.Errorf("悬停%s后圆心颜色变了（差 %d）", name, d)
		}
		if d := absDiff(rgbSum(baselineArc), rgbSum(at(tester.Image(), int(s1.X), int(s1.Y)))); d > 8 {
			t.Errorf("悬停%s后圆弧颜色变了（差 %d）——弧必须始终可见不随 hover 变", name, d)
		}
		if d := absDiff(rgbSum(baseCorner), rgbSum(at(tester.Image(), int(corner1.X), int(corner1.Y)))); d > 8 {
			t.Errorf("悬停%s后圆外方角色变了（差 %d）", name, d)
		}
	}

	// 3) 圆心（及弧外区域）点击进歌手页，圆心不再是关注热区。
	tester.ClickAt(center1)
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Fatalf("点击头像圆心后路由 = %q，期望 /singer/s1", got)
	}

	// 4) 未关注卡（林俊杰）点弧直接发关注 POST 且不跳路由。
	app.Router.Push("/singers")
	tester.Frame()
	clickSingerArc(t, tester, "关注歌手")
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点弧不应触发卡片路由跳转，got %q", got)
	}
	select {
	case r := <-reqCh:
		if r != "POST /singer/s2/follow" {
			t.Fatalf("点未关注卡圆弧请求 = %q，期望 POST /singer/s2/follow", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点未关注卡圆弧未发出 POST 请求")
	}
	waitFollowToast(t, tester, "已关注")

	// 5) 点已关注卡（周杰伦）的弧：弹取消关注确认框，路由不变，点「取消」零请求。
	for {
		select {
		case <-reqCh:
			continue
		default:
		}
		break
	}
	p1 := singerArcClickPoint(arc1)
	if !avatarArcPath(arc1).Contains(p1.X, p1.Y) {
		t.Fatal("弧1点击点不在弧内")
	}
	tester.ClickAt(p1)
	tester.Frame()
	if !app.unfollowDialogState().open.Get() {
		t.Fatal("点已关注歌手圆弧应弹出取消关注确认框")
	}
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点弧不应跳转路由，got %q", got)
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击确认框取消失败：%v", err)
	}
	tester.Frame()
	select {
	case r := <-reqCh:
		t.Fatalf("点取消不应发请求，收到 %q", r)
	default:
	}
}

// TestSingerPageArcClickSendsFollow 歌手页点弧发关注（默认 Tester 口径，后台 a.update 安全）+ 圆心不可点。
func TestSingerPageArcClickSendsFollow(t *testing.T) {
	_, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})
	avatar := mustFind(t, tester, "歌手头像")

	tester.ClickAt(avatar.Center())
	select {
	case r := <-reqCh:
		t.Fatalf("点歌手页头像圆心不应发请求，收到 %q", r)
	default:
	}

	clickSingerArc(t, tester, "关注歌手")
	select {
	case r := <-reqCh:
		if r != "POST /singer/s1/follow" {
			t.Fatalf("歌手页点弧请求 = %q，期望 POST /singer/s1/follow", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("歌手页点弧未发出请求")
	}
	waitFollowToast(t, tester, "已关注")
}

// TestSingerPageArcWheelAndStickyFade 滚轮转发与吸顶小头像弧淡出：windowMode 下不点可发请求的弧。
func TestSingerPageArcWheelAndStickyFade(t *testing.T) {
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})
	avatar := mustFind(t, tester, "歌手头像")
	center := avatar.Center()

	st := app.singers["s1"]
	for i := 0; i < 40; i++ {
		st.hot = append(st.hot, player.Song{Mid: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("补充歌曲 %d", i), Artists: "周杰伦"})
	}
	app.invalidate()
	tester.Frame()
	beforeY := st.scroll.Y()
	tester.Scroll(ui.Point{X: center.X, Y: center.Y}, 0, 600)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	if st.scroll.Y() <= beforeY {
		t.Fatalf("歌手页弧层吞掉了滚轮：滚动偏移 %.1f（前 %.1f）", st.scroll.Y(), beforeY)
	}
	for i := 0; i < 30 && st.sticky.p < 0.5; i++ {
		tester.Advance(100 * time.Millisecond)
		tester.Frame()
	}
	if st.sticky.p < 0.5 {
		t.Fatalf("滚动后吸顶进度 p=%.2f 未上来", st.sticky.p)
	}
	tester.ClickAt(ui.Point{X: stickyCoverBaseX + stickySmallCover/2, Y: topBarH + stickyCoverSmallY + stickySmallCover*0.8})
	select {
	case r := <-reqCh:
		t.Fatalf("吸顶小头像上的弧不应响应点击，收到 %q", r)
	default:
	}
}
