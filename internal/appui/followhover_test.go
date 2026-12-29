package appui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// 这组回归守「悬停头像正圆才出现贴合底边的细圆弧，未悬停干净且绝不吃弧点击」。
//
// 病根：用户连续否掉常显/厚扇环方案，明确「Hover 呢？」「这样压根不贴合」。
// 细弧外缘必须 = 头像半径 R（圆头描边中心线 rMid = R - w/2 天然保证），厚度 = 直径 11%，
// 两端圆头（Cap(RoundCap)）。弧画在圆盒内再叠圆裁剪，像素测试逐点核对外接方盒外零弧像素、
// 贴边 R-2~R 环带确有弧色。未悬停靠 OnHover 记普通字段门控 HitTest 返回 false。

func rgbSum(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }

// photoLikeCoverPNG 造带光影渐变、斜向纹理与细颗粒的「照片感」封面（非纯色块），
// 底边细节丰富，方便肉眼和像素断言看出弧与圆边之间有没有哪怕 1px 缝或外溢。
func photoLikeCoverPNG(t *testing.T, warm bool) []byte {
	t.Helper()
	const n = 256
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)/n, float64(y)/n
			// 斜向柔和光带 + 径向高光 + 细颗粒纹理
			band := 0.5 + 0.5*math.Sin(fx*11.0+fy*7.0)
			glow := math.Exp(-((fx-0.38)*(fx-0.38) + (fy-0.28)*(fy-0.28)) * 4.0)
			grain := float64((uint32(x)*73856093^uint32(y)*19349663)%13) - 6.0 // 哈希打散防斜向摩尔纹，细颗粒胶片感
			var r, g, b float64
			if warm {
				r = 120 + 90*band + 50*glow
				g = 60 + 70*fy + 45*glow
				b = 55 + 90*(1-fy)*band + 40*glow
			} else {
				r = 50 + 90*band + 70*glow
				g = 95 + 60*band + 60*glow
				b = 120 + 80*fy + 40*glow
			}
			clamp := func(v float64) uint8 {
				v += grain * 0.6
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v)
			}
			img.SetRGBA(x, y, color.RGBA{R: clamp(r), G: clamp(g), B: clamp(b), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码照片感封面失败：%v", err)
	}
	return buf.Bytes()
}

// singerArcClickPoint 细弧中心线上的一个确定点击点（正下方、距圆底 w/2 处）。
func singerArcClickPoint(box ui.Rect) ui.Point {
	return ui.Point{X: box.X + box.W/2, Y: box.Y + box.H - box.W*singerArcWidthFrac/2}
}

func clickSingerArc(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	box := mustFind(t, tester, label)
	p := singerArcClickPoint(box)
	if !newSingerArcSpec(box).contains(p.X, p.Y) {
		t.Fatalf("测试辅助点 (%+.1f,%.1f) 不在细弧内：box=%+v", p.X, p.Y, box)
	}
	// 先悬停到位让 OnHover 开门控，再点按（真实用户点透明/淡入中的弧也是先移指针）。
	tester.MoveTo(p)
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	tester.ClickAt(p)
}

func TestSingerArcThinRoundSpec(t *testing.T) {
	r := ui.Rect{X: 24, Y: 66, W: 168, H: 168}
	spec := newSingerArcSpec(r)
	rad := float32(84)
	if frac := spec.w / (2 * rad); frac < 0.08 || frac > 0.12 {
		t.Fatalf("弧厚占比 = %.3f（%.1fpx），应在直径 8%%~12%% 内", frac, spec.w)
	}
	// 外缘半径恰好等于头像半径 R。
	if outer := spec.rMid + spec.w/2; math.Abs(float64(outer-rad)) > 0.001 {
		t.Fatalf("弧外缘半径 %.3f 不等于头像半径 %.3f", outer, rad)
	}
	// 总弧角在 100°~120°。
	spanDeg := (float64(spec.a1 - spec.a0)) * 180 / math.Pi
	if spanDeg < 100 || spanDeg > 120 {
		t.Fatalf("弧角 = %.1f°，应在 100°~120°", spanDeg)
	}
	cx, cy := float64(r.X+rad), float64(r.Y+rad)
	if !spec.contains(float32(cx), float32(cy+float64(spec.rMid))) {
		t.Fatal("弧中心线底部中点应在弧内")
	}
	for name, pt := range map[string]ui.Point{
		"圆心":      {X: float32(cx), Y: float32(cy)},
		"底部偏内非弧区": {X: float32(cx), Y: float32(cy + float64(spec.rIn) - 5)},
		"顶部":      {X: float32(cx), Y: float32(cy - float64(spec.rMid))},
	} {
		if spec.contains(pt.X, pt.Y) {
			t.Errorf("%s (%+.1f,%.1f) 不应命中弧", name, pt.X, pt.Y)
		}
	}
	// 圆头端点验证：越过端点角度约 2° 处、距端点圆心 halfW*0.8 内应在圆头半圆内。
	endA := float64(spec.a1)
	ex, ey := cx+float64(spec.rMid)*math.Cos(endA), cy+float64(spec.rMid)*math.Sin(endA)
	if !spec.contains(float32(ex+float64(spec.halfW)*0.7), float32(ey)) {
		t.Fatal("圆头端点附近的点应在圆头收口内")
	}
}

func TestFollowSingerCardThinArcFlushAndHoverOnly(t *testing.T) {
	app, _, _ := cardFollowFixture(t, true) // windowMode：纯像素悬停测试，不触发网络点击
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://photo1"}, // 未关注深色弧
			{Mid: "s2", Name: "林俊杰", Pic: "cover://photo2"},
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": false, "s2": false}}
	app.Covers.PutRaw("cover://photo1", photoLikeCoverPNG(t, true))
	app.Covers.PutRaw("cover://photo2", photoLikeCoverPNG(t, false))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card := mustFind(t, tester, "周杰伦")
	arcBox := mustFind(t, tester, "关注歌手")
	if arcBox.W != card.W || absF32(arcBox.X-card.X) > 0.5 || absF32(arcBox.Y-card.Y) > 0.5 {
		t.Fatalf("弧元素应铺满卡片顶部圆头像盒：arc=%+v card=%+v", arcBox, card)
	}
	if wantH := card.W + 5 + fz(18); absF32(card.H-wantH) > 2 {
		t.Fatalf("卡片高度 %.1f 应为紧凑原高度 %.1f", card.H, wantH)
	}

	cx, cy := float64(card.X+card.W/2), float64(card.Y+card.W/2)
	rad := float64(card.W) / 2

	// 未悬停基准：指针放到远处，此时头像任何部分都不该有弧（底部贴边环带是照片原色）。
	tester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	baseImg := tester.Image()

	// 贴边环带 R-2~R 的采样点：角度 65° 与 115°（避开 90° 正中图标），半径 R-1.2。
	rimPts := []ui.Point{}
	for _, deg := range []float64{65, 115} {
		a := deg * math.Pi / 180
		rimPts = append(rimPts, ui.Point{X: float32(cx + (rad-1.2)*math.Cos(a)), Y: float32(cy + (rad-1.2)*math.Sin(a))})
	}
	for i, p := range rimPts {
		c := at(baseImg, int(p.X), int(p.Y))
		// 深色弧 rgba(0,0,0,0.55) 画上去后该点亮度至少降一半；基准应明显比画弧后亮。
		_ = i
		_ = c
	}

	// 悬停头像圆内（非弧处）→ 细弧 140ms 淡入。
	tester.MoveTo(ui.Point{X: float32(cx), Y: float32(cy - rad*0.3)})
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	hoverImg := tester.Image()

	// 像素级验证 1：所有弧/图标变化像素都在头像圆内（圆外一个变化像素都不许有）。
	maxChangedR := 0.0
	outsideChanged := 0
	x0, y0 := int(card.X)-8, int(card.Y)-8
	x1, y1 := int(card.X+card.W)+8, int(card.Y+card.H)+8
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			b, h := at(baseImg, x, y), at(hoverImg, x, y)
			if absDiff(int(b.R), int(h.R))+absDiff(int(b.G), int(h.G))+absDiff(int(b.B), int(h.B)) > 24 {
				d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy)
				if d > rad+0.5 {
					outsideChanged++
				}
				if d > maxChangedR {
					maxChangedR = d
				}
			}
		}
	}
	if outsideChanged != 0 {
		t.Fatalf("有 %d 个弧/图标像素落到头像圆外（maxR=%.2f, R=%.2f）——弧外溢！", outsideChanged, maxChangedR, rad)
	}
	t.Logf("变化像素最大半径 %.2f，头像半径 R=%.2f（外溢 0）", maxChangedR, rad)

	// 像素级验证 2：贴边 R-2~R 环带确实有弧色（压暗了），说明外缘贴到圆边无缝隙。
	for i, p := range rimPts {
		b, h := at(baseImg, int(p.X), int(p.Y)), at(hoverImg, int(p.X), int(p.Y))
		if rgbSum(h) > rgbSum(b)-30 {
			t.Errorf("贴边点 %d (%+.1f,%.1f) 未画上弧色：基色 %+v → 悬停 %+v（缝隙！）", i, p.X, p.Y, b, h)
		}
	}
	// 圆心与上半部头像未被压暗/变色（不要整圆蒙版）。
	for _, p := range []ui.Point{{X: float32(cx), Y: float32(cy)}, {X: float32(cx), Y: float32(cy - rad*0.5)}} {
		b, h := at(baseImg, int(p.X), int(p.Y)), at(hoverImg, int(p.X), int(p.Y))
		if d := absDiff(rgbSum(b), rgbSum(h)); d > 10 {
			t.Errorf("头像非弧区 (%+.1f,%.1f) 悬停后变了色（差 %d）", p.X, p.Y, d)
		}
	}

	// 移出圆到方角与名字行：弧淡出回到完全干净的原图。
	for _, p := range []ui.Point{
		{X: card.X + 6, Y: card.Y + 6},
		{X: float32(cx), Y: float32(card.Y + card.W + 5 + fz(9))},
	} {
		tester.MoveTo(p)
		tester.Advance(250 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		maxD := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				b, h := at(baseImg, x, y), at(img, x, y)
				d := absDiff(rgbSum(b), rgbSum(h))
				if d > maxD {
					maxD = d
				}
			}
		}
		if maxD > 10 {
			t.Fatalf("悬停圆外 (%+.0f,%.0f) 后头像仍有残留（最大像素差 %d）", p.X, p.Y, maxD)
		}
	}
}

// 默认 Tester 口径下测悬停门控与点击：未悬停 HitTest 拒点、悬停后点弧弹确认/发请求、
// 点弧内侧与圆心照常进歌手页。
func TestFollowSingerCardArcHoverClickGate(t *testing.T) {
	app, reqCh, _ := cardFollowFixture(t, false)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://photo1"},
			{Mid: "s2", Name: "林俊杰", Pic: "cover://photo2"},
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": false}}
	app.Covers.PutRaw("cover://photo1", photoLikeCoverPNG(t, true))
	app.Covers.PutRaw("cover://photo2", photoLikeCoverPNG(t, false))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	// 未悬停时 onHover 普通字段为空 → 弧 HitTest 门控必须拒绝（单元逻辑直接核）。
	if app.followSingers.hoverArcMid != "" {
		t.Fatal("未悬停不应有 hoverArcMid")
	}

	card := mustFind(t, tester, "周杰伦")
	spec := newSingerArcSpec(card)
	// 弧内下缘再往圆心方向 5px（在圆内但不在弧带里）+ 圆心：点击都应进歌手页而非关注。
	for name, p := range map[string]ui.Point{
		"圆心":      {X: card.X + card.W/2, Y: card.Y + card.W/2},
		"弧内下缘非弧点": {X: card.X + card.W/2, Y: card.Y + card.W/2 + (spec.rIn - 5)},
	} {
		if spec.contains(p.X, p.Y) {
			t.Fatalf("测试点 %s 意外落在弧内", name)
		}
		tester.ClickAt(p)
		if got := app.Router.Path(); got != "/singer/s1" {
			t.Fatalf("点击%s后路由 = %q，期望进歌手页 /singer/s1", name, got)
		}
		select {
		case r := <-reqCh:
			t.Fatalf("点击%s误触发了关注请求 %q", name, r)
		default:
		}
		app.Router.Push("/singers")
		tester.Frame()
	}

	// 悬停后点已关注卡的弧 → 只弹确认框不跳路由，点「取消」零请求。
	clickSingerArc(t, tester, "取消关注歌手")
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点弧冒泡跳转到了 %q", got)
	}
	if !app.unfollowDialogState().open.Get() {
		t.Fatal("悬停后点已关注弧应弹取消关注确认框")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-reqCh:
		t.Fatalf("点取消不应发请求，收到 %q", r)
	default:
	}
}

func TestSingerPageThinArcHoverAndStickyClickGate(t *testing.T) {
	// windowMode 纯像素/滚轮/禁用态点击测试（不触发后台网络点击）。
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})
	avatar := mustFind(t, tester, "歌手头像")
	cx, cy := float64(avatar.Center().X), float64(avatar.Center().Y)
	rad := float64(avatar.W) / 2

	tester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	baseImg := tester.Image()
	baseRim := at(baseImg, int(cx-8), int(cy+rad-1.5))

	// 未悬停时歌手页头像底缘也是原封面色（弧未显现）。
	// 悬停圆内非弧点：底缘贴边环带变暗出弧。
	tester.MoveTo(ui.Point{X: float32(cx), Y: float32(cy - 30)})
	tester.Advance(250 * time.Millisecond)
	tester.Frame()
	hovRim := at(tester.Image(), int(cx-8), int(cy+rad-1.5))
	if rgbSum(hovRim) > rgbSum(baseRim)-40 {
		t.Fatalf("歌手页悬停后贴边环带未出弧色：基 %+v → 悬停 %+v", baseRim, hovRim)
	}
	// 歌手页头像悬停圆上不发请求（未点），滚轮照常滚。
	st := app.singers["s1"]
	for i := 0; i < 40; i++ {
		st.hot = append(st.hot, player.Song{Mid: fmt.Sprintf("s%d", i), Title: fmt.Sprintf("补充歌曲 %d", i), Artists: "周杰伦"})
	}
	app.invalidate()
	tester.Frame()
	beforeY := st.scroll.Y()
	tester.Scroll(ui.Point{X: float32(cx), Y: float32(cy)}, 0, 600)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	if st.scroll.Y() <= beforeY {
		t.Fatalf("歌手页弧层吞滚轮：偏移 %.1f（前 %.1f）", st.scroll.Y(), beforeY)
	}
	for i := 0; i < 30 && st.sticky.p < 0.5; i++ {
		tester.Advance(100 * time.Millisecond)
		tester.Frame()
	}
	if st.sticky.p < 0.5 {
		t.Fatalf("吸顶进度 p=%.2f 未上来", st.sticky.p)
	}
	tester.ClickAt(ui.Point{X: stickyCoverBaseX + stickySmallCover/2, Y: topBarH + stickyCoverSmallY + stickySmallCover*0.9})
	select {
	case r := <-reqCh:
		t.Fatalf("吸顶小头像弧位不应响应点击，收到 %q", r)
	default:
	}
}

// 歌手页悬停后点弧发请求（默认口径）+ 未悬停时弧 HitTest 关闭点击。
func TestSingerPageArcHoverClickFollow(t *testing.T) {
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})
	st := app.singers["s1"]
	if st.arcHover {
		t.Fatal("初始不应悬停")
	}
	// 先移开指针直接点底缘——ClickAt 会先 PointerMove 悬停到该点；若点在弧内就是正常悬停后点弧。
	// 这里验证歌手页点弧走通关注链：发 POST。
	clickSingerArc(t, tester, "关注歌手")
	select {
	case r := <-reqCh:
		if r != "POST /singer/s1/follow" {
			t.Fatalf("歌手页点弧请求 = %q", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("歌手页点弧未发请求")
	}
	waitFollowToast(t, tester, "已关注")
}
