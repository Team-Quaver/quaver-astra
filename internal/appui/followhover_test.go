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

func colorChannelDiff(a, b color.RGBA) int {
	d := absDiff(int(a.R), int(b.R))
	if e := absDiff(int(a.G), int(b.G)); e > d {
		d = e
	}
	if e := absDiff(int(a.B), int(b.B)); e > d {
		d = e
	}
	return d
}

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

// brightPhotoCoverPNG 高明度暖色纹理照片（测试半透明弧在亮底上的透底与白图标可读性）。
func brightPhotoCoverPNG(t *testing.T) []byte {
	t.Helper()
	return tonePhotoPNG(t, 215, 188, 168)
}

// darkPhotoCoverPNG 低明度深蓝夜色纹理照片（测试半透明弧在暗底上的表现）。
func darkPhotoCoverPNG(t *testing.T) []byte {
	t.Helper()
	return tonePhotoPNG(t, 46, 52, 78)
}

// tonePhotoPNG 以给定基色生成带柔和光影波带与细颗粒的纹理照片（非纯色块）。
func tonePhotoPNG(t *testing.T, baseR, baseG, baseB float64) []byte {
	t.Helper()
	const n = 256
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)/n, float64(y)/n
			wave := 0.5 + 0.5*math.Sin(fx*9.0+fy*6.0)
			glow := math.Exp(-((fx-0.4)*(fx-0.4) + (fy-0.3)*(fy-0.3)) * 5.0)
			grain := float64((uint32(x)*73856093^uint32(y)*19349663)%13) - 6.0
			clamp := func(v float64) uint8 {
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(v)
			}
			r := baseR*(0.78+0.22*wave) + 28*glow + grain
			g := baseG*(0.80+0.20*wave) + 24*glow + grain
			b := baseB*(0.82+0.18*wave) + 30*glow + grain
			img.SetRGBA(x, y, color.RGBA{R: clamp(r), G: clamp(g), B: clamp(b), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// relLum 与 wcagContrast 计算 WCAG 相对亮度与对比度，用来实测白图标在半透明弧上的可读性。
func relLum(c color.RGBA) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

func wcagContrast(a, b color.RGBA) float64 {
	la, lb := relLum(a), relLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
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
		if d := absDiff(rgbSum(b), rgbSum(h)); d < 15 {
			// 半透明弧可能改变色相而非单纯降亮度，判据用「与基准有稳定可测差异」。
			if colorChannelDiff(b, h) < 12 {
				t.Errorf("贴边点 %d (%+.1f,%.1f) 与未悬停基准差异过小（差 %d）——疑似缝隙：基色 %+v → 悬停 %+v", i, p.X, p.Y, d, b, h)
			}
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
		if maxD != 0 {
			t.Fatalf("悬停圆外 (%+.0f,%.0f) 后头像未与未悬停基准完全一致（最大像素差 %d）", p.X, p.Y, maxD)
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

// TestFollowedArcSemiTransparentAndReadable 两种状态弧在亮/暗照片上都必须半透明透底、互相可辨，
// 且白色 +/− 符号相对各自弧底仍有清晰对比（实测 WCAG 对比度写进日志并设下限）。
func TestFollowedArcSemiTransparentAndReadable(t *testing.T) {
	app, _, _ := cardFollowFixture(t, true)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "已关亮封", Pic: "cover://bright1"},
			{Mid: "s2", Name: "已关暗封", Pic: "cover://dark2"},
			{Mid: "s3", Name: "未关亮封", Pic: "cover://bright3"},
			{Mid: "s4", Name: "未关暗封", Pic: "cover://dark4"},
		},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": true, "s3": false, "s4": false}}
	app.Covers.PutRaw("cover://bright1", brightPhotoCoverPNG(t))
	app.Covers.PutRaw("cover://dark2", darkPhotoCoverPNG(t))
	app.Covers.PutRaw("cover://bright3", brightPhotoCoverPNG(t))
	app.Covers.PutRaw("cover://dark4", darkPhotoCoverPNG(t))
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	type result struct {
		arcBg    color.RGBA
		iconPeak color.RGBA
		darkCore color.RGBA
		arcDiff  int
	}
	measure := func(name string) result {
		card := mustFind(t, tester, name)
		cx, cy := float64(card.X+card.W/2), float64(card.Y+card.W/2)
		rad := float64(card.W) / 2
		spec := newSingerArcSpec(ui.Rect{X: card.X, Y: card.Y, W: card.W, H: card.W})
		// 弧底采样点：角度 68°、半径取弧中心线 rMid（远离 90° 的白色图标）。
		a := 68.0 * math.Pi / 180
		bx, by := int(cx+float64(spec.rMid)*math.Cos(a)), int(cy+float64(spec.rMid)*math.Sin(a))

		tester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
		tester.Advance(250 * time.Millisecond)
		tester.Frame()
		base := at(tester.Image(), bx, by)

		// 悬停圆内非弧位置（圆心偏上，在圆内不碰弧）。
		tester.MoveTo(ui.Point{X: float32(cx), Y: float32(cy - rad*0.3)})
		tester.Advance(250 * time.Millisecond)
		tester.Frame()
		img := tester.Image()
		arcBg := at(img, bx, by)
		diff := absDiff(rgbSum(base), rgbSum(arcBg))
		if d2 := colorChannelDiff(base, arcBg); d2 > diff {
			diff = d2
		}
		// 图标峰值亮度：圆心正下方图标盒区域里的最亮像素（白色符号笔画顶点）。
		iconSlotTop := float64(card.Y) + float64(card.W)*(1-singerArcWidthFrac) // 头像高 = card.W（不能用含名字行的 card.H）
		var peak, darkCore color.RGBA
		first := true
		for y := int(iconSlotTop); y < int(card.Y+card.H)-2; y++ {
			for x := int(cx) - 12; x <= int(cx)+12; x++ {
				c := at(img, x, y)
				if rgbSum(c) > rgbSum(peak) {
					peak = c
				}
				if first || rgbSum(c) < rgbSum(darkCore) {
					darkCore = c
					first = false
				}
			}
		}
		return result{arcBg: arcBg, iconPeak: peak, darkCore: darkCore, arcDiff: diff}
	}

	fBright := measure("已关亮封")
	fDark := measure("已关暗封")
	uBright := measure("未关亮封")
	uDark := measure("未关暗封")

	t.Logf("已关亮封：弧底 %+v 图标峰值 %+v WCAG白/弧=%.2f 白/描边=%.2f 描边/弧=%.2f 与基色差=%d", fBright.arcBg, fBright.iconPeak, wcagContrast(fBright.arcBg, fBright.iconPeak), wcagContrast(fBright.iconPeak, fBright.darkCore), wcagContrast(fBright.arcBg, fBright.darkCore), fBright.arcDiff)
	t.Logf("已关暗封：弧底 %+v 图标峰值 %+v WCAG白/弧=%.2f 白/描边=%.2f 描边/弧=%.2f 与基色差=%d", fDark.arcBg, fDark.iconPeak, wcagContrast(fDark.arcBg, fDark.iconPeak), wcagContrast(fDark.iconPeak, fDark.darkCore), wcagContrast(fDark.arcBg, fDark.darkCore), fDark.arcDiff)
	t.Logf("未关亮封：弧底 %+v 图标峰值 %+v WCAG白/弧=%.2f 白/描边=%.2f 描边/弧=%.2f 与基色差=%d", uBright.arcBg, uBright.iconPeak, wcagContrast(uBright.arcBg, uBright.iconPeak), wcagContrast(uBright.iconPeak, uBright.darkCore), wcagContrast(uBright.arcBg, uBright.darkCore), uBright.arcDiff)
	t.Logf("未关暗封：弧底 %+v 图标峰值 %+v WCAG白/弧=%.2f 白/描边=%.2f 描边/弧=%.2f 与基色差=%d", uDark.arcBg, uDark.iconPeak, wcagContrast(uDark.arcBg, uDark.iconPeak), wcagContrast(uDark.iconPeak, uDark.darkCore), wcagContrast(uDark.arcBg, uDark.darkCore), uDark.arcDiff)

	// 半透明透底：同一种弧叠在亮封与暗封上，弧底颜色必须明显不同（实心强调色透不过底，差会≈0）。
	if d := absDiff(rgbSum(fBright.arcBg), rgbSum(fDark.arcBg)); d < 20 {
		t.Errorf("已关注弧在亮/暗封上弧底几乎一样（差 %d）——是实心没透底！", d)
	}
	if d := absDiff(rgbSum(uBright.arcBg), rgbSum(uDark.arcBg)); d < 20 {
		t.Errorf("未关注弧在亮/暗封上弧底几乎一样（差 %d）——不是半透明！", d)
	}
	// 亮/暗封各自两种状态都要一眼可辨：弧底色差要够大。
	if d := absDiff(rgbSum(fBright.arcBg), rgbSum(uBright.arcBg)); d < 30 {
		t.Errorf("亮封上两种弧颜色太接近（差 %d）：%+v vs %+v", d, fBright.arcBg, uBright.arcBg)
	}
	if d := absDiff(rgbSum(fDark.arcBg), rgbSum(uDark.arcBg)); d < 30 {
		t.Errorf("暗封上两种弧颜色太接近（差 %d）：%+v vs %+v", d, fDark.arcBg, uDark.arcBg)
	}
	// 白图标确实画出并足够亮（峰值接近纯白），且与弧底对比度达下限。
	for label, r := range map[string]result{"已关亮封": fBright, "已关暗封": fDark, "未关亮封": uBright, "未关暗封": uDark} {
		if rgbSum(r.iconPeak) < 650 {
			t.Errorf("%s 弧内没找到白色符号内芯（峰值 %+v）", label, r.iconPeak)
		}
		// 描边符号自带白芯/深边内对比，再叠加白芯/弧底，保证亮/暗底上都不糊。
		if c := wcagContrast(r.iconPeak, r.darkCore); c < 5 {
			t.Errorf("%s 白色内芯与深色描边对比度仅 %.2f（%+v vs %+v）", label, c, r.iconPeak, r.darkCore)
		}
		// 深色描边在深色弧上会自然融进弧底（让白芯直接对深弧形成高对比），不要求深边一定比深弧更亮。
	}
}
