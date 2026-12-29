package appui

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 歌手关注态的统一维护与关注/取消关注动作。
//
// 为什么客户端要自己维护集合：上游歌手详情（/singer/{mid} 与 /desc）没有
// 「是否已关注」字段，歌手页和关注的歌手列表若各自猜状态必然互相打架。
// 这里以一份「已关注 mid 集合」为准，进歌手页/列表页时后台按 100/页翻全量
// 拉齐；乐观更新 + 失败回滚让点按立刻有反馈，且登录态变化时整体作废。

const (
	// singerFollowCachePageSize 取后端允许的单页上限 100，尽量减少全量翻页次数。
	singerFollowCachePageSize = 100
	// singerFollowCacheMaxPages 是硬上限（最多 2000 个歌手）：防止服务端 hasmore
	// 异常恒为 true 时无限翻页把内存和请求打满。
	singerFollowCacheMaxPages = 20
)

type singerFollowCache struct {
	loaded  bool
	loading bool
	// failed 标记上一次全量拉取失败：失败后不随每次视图重建立刻重试，避免接口报错
	// 时每帧再发一轮 20 页请求形成重试风暴。手动点「刷新」或登录态变化时再放开。
	failed bool
	// capped 记录全量拉取撞上 singerFollowCacheMaxPages 硬上限：此时真实关注数
	// 只知道下界（2000+），标题计数不能显示成精确值。
	capped bool
	mids   map[string]bool
	// touched 记录本次登录内本机点过关注/取关的 mid。后台全量拉取用的是请求
	// 发出时刻的旧快照，若直接整表覆盖会把用户在拉取途中刚点的关注冲掉；
	// 回填时对这些 mid 保留本机当前选择即可避免这一竞态。
	touched map[string]bool
}

type singerUnfollowDialogState struct {
	open   *ui.Signal[bool]
	target backend.FollowedSinger
}

// unfollowDialogState 懒建确认框信号：测试里直构 App 不会走 New/initSignals。
func (a *App) unfollowDialogState() *singerUnfollowDialogState {
	st := &a.unfollowDlg
	if st.open == nil {
		st.open = ui.NewSignal(false)
	}
	return st
}

func (a *App) isSingerFollowed(mid string) bool {
	return a.followCache.mids[strings.TrimSpace(mid)]
}

// ensureFollowCache 后台拉全量已关注歌手 mid 集合（只拉一次，登录态变化时重置）。
func (a *App) ensureFollowCache() {
	c := &a.followCache
	if c.loaded || c.loading || c.failed || !a.PL.LoggedIn() || a.API == nil {
		return
	}
	c.loading = true
	go func() {
		mids := map[string]bool{}
		var fetchErr error
		capped := false
		for page := 1; page <= singerFollowCacheMaxPages; page++ {
			var res backend.FollowedSingers
			var err error
			a.withAPILimit(func() { res, err = a.API.FollowedSingers(page, singerFollowCachePageSize) })
			if err != nil {
				fetchErr = err
				break
			}
			for _, sg := range res.Singers {
				if sg.Mid != "" {
					mids[sg.Mid] = true
				}
			}
			if !res.Hasmore || len(res.Singers) == 0 {
				break
			}
			if page == singerFollowCacheMaxPages {
				capped = true
			}
		}
		if capped {
			// 截断不静默：超出的歌手在歌手页会暂时显示未关注，日志留下排查线索。
			fmt.Fprintf(os.Stderr, "appui: 已关注歌手超过 %d 页（每页 %d），关注态缓存只保留前 %d 个\n",
				singerFollowCacheMaxPages, singerFollowCachePageSize, singerFollowCacheMaxPages*singerFollowCachePageSize)
		}
		a.update(func() {
			c.loading = false
			if fetchErr != nil {
				c.failed = true
				c.capped = false
				fmt.Fprintf(os.Stderr, "appui: 拉取已关注歌手集合失败（%v）\n", fetchErr)
				return
			}
			if c.mids == nil {
				c.mids = map[string]bool{}
			}
			// 本机点过开关的 mid 以本机当前乐观状态为准（含拉取途中刚完成或仍在途的操作）。
			for mid := range c.touched {
				if c.mids[mid] {
					mids[mid] = true
				} else {
					delete(mids, mid)
				}
			}
			c.mids = mids
			c.capped = capped
			c.loaded = true
		})
	}()
}

// requestToggleSingerFollow 按钮统一入口：未关注直接关注，已关注先弹二次确认。
func (a *App) requestToggleSingerFollow(sg backend.FollowedSinger) {
	if a.API == nil || !a.PL.LoggedIn() || strings.TrimSpace(sg.Mid) == "" {
		return
	}
	if a.isSingerFollowed(sg.Mid) {
		st := a.unfollowDialogState()
		st.target = sg
		st.open.Set(true)
		return
	}
	a.setSingerFollow(sg, true)
}

// singerUnfollowDialog 二次确认框：与歌单删除确认框一样挂在主界面根上（app.go
// 的 playlistDialogs 旁），不随路由页切换销毁。AlertDialog 的「取消」不挂
// OnClick——点取消只会关框，绝不发出任何请求。
func (a *App) singerUnfollowDialog() {
	st := a.unfollowDialogState()
	// 正文做成响应式闭包并订阅 open：AlertDialog 参数在根视图构建时求值，若传普通
	// 字符串会把建视图那一刻的空 target 名永远带在闭包里（弹框内容却在 open 变 true
	// 后才生成）。订阅 open 后每次打开都会读到最新 target 的名字。
	message := func() string {
		_ = st.open.Get()
		name := strings.TrimSpace(st.target.Name)
		if name == "" {
			name = st.target.Mid
		}
		return "确定取消关注「" + name + "」？"
	}
	ui.AlertDialog(st.open, "取消关注",
		message,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "取消关注", Destructive: true, OnClick: func() {
			target := st.target
			a.setSingerFollow(target, false)
		}},
	)
}

// setSingerFollow 乐观更新缓存与列表页状态后发请求；失败回滚并 toast 原因。
func (a *App) setSingerFollow(sg backend.FollowedSinger, follow bool) {
	mid := strings.TrimSpace(sg.Mid)
	if mid == "" || a.API == nil || !a.PL.LoggedIn() {
		return
	}
	sg.Mid = mid
	c := &a.followCache
	if c.mids == nil {
		c.mids = map[string]bool{}
	}
	if c.touched == nil {
		c.touched = map[string]bool{}
	}
	prevFollowed := c.mids[mid]
	ps := &a.followSingers
	prevList := append([]backend.FollowedSinger(nil), ps.singers...)

	// 乐观更新缓存与列表页（同步进行，视图立刻换 +/−）。
	// 未关注态直接删键，保证 len(mids) 与实际关注总数一致（不残留 false 键）。
	if follow {
		c.mids[mid] = true
	} else {
		delete(c.mids, mid)
	}
	c.touched[mid] = true
	if follow {
		if ps.loaded && !containsFollowedSinger(ps.singers, mid) {
			ps.singers = append([]backend.FollowedSinger{sg}, ps.singers...)
		}
	} else {
		ps.singers = removeFollowedSinger(ps.singers, mid)
	}
	a.invalidate()

	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.SingerFollow(mid, follow) })
		a.update(func() {
			if err != nil {
				if prevFollowed {
					c.mids[mid] = true
				} else {
					delete(c.mids, mid)
				}
				if !follow {
					// 取消关注失败：整页重载拿回服务端真实顺序与分页边界（参考 unfavPlaylist）。
					ps.gen++
					ps.loaded = false
					ps.loading = false
					ps.loadingMore = false
					ps.hasMore = false
					ps.page = 0
					ps.singers = nil
					ps.err = ""
					ps.moreFailed = false
					ps.moreErr = ""
					if ps.moreSig != nil {
						ps.moreSig.Set(false)
					}
				} else {
					ps.singers = prevList
				}
				if follow {
					a.pendingToast = "关注失败：" + err.Error()
				} else {
					a.pendingToast = "取消关注失败：" + err.Error()
				}
				return
			}
			// 成功后对齐列表切片：列表里取消关注成功一定移除卡片；关注成功在列表已加载时补进列表。
			if follow {
				if ps.loaded && !containsFollowedSinger(ps.singers, mid) {
					ps.singers = append([]backend.FollowedSinger{sg}, ps.singers...)
				}
				a.pendingToast = "已关注"
			} else {
				ps.singers = removeFollowedSinger(ps.singers, mid)
				a.pendingToast = "已取消关注"
			}
		})
	}()
}

func containsFollowedSinger(list []backend.FollowedSinger, mid string) bool {
	for _, g := range list {
		if g.Mid == mid {
			return true
		}
	}
	return false
}

func removeFollowedSinger(list []backend.FollowedSinger, mid string) []backend.FollowedSinger {
	out := make([]backend.FollowedSinger, 0, len(list))
	for _, g := range list {
		if g.Mid != mid {
			out = append(out, g)
		}
	}
	return out
}

// avatarCircleHitTest 1:1 圆头像盒的内切圆命中：Group 悬停只认圆，圆外方角/名字行不触发。
func avatarCircleHitTest(x, y float32, r ui.Rect) bool {
	rad := min(r.W, r.H) / 2
	if rad <= 0 {
		return false
	}
	dx, dy := x-(r.X+r.W/2), y-(r.Y+r.H/2)
	return dx*dx+dy*dy <= rad*rad
}

// singerArcSpec 是细圆弧的统一几何参数：Draw 的描边中心线、宽度、圆头半角与 HitTest 全读它。
// 厚度 = 直径的 11%（在 8%~12% 区间内偏中段，18.5px 细弧容得下清晰的白色小图标）；
// 中心线半径 rMid = R - w/2，描边外缘恰好 = R（与头像圆同圆心同半径，严丝合缝不外溢），
// 圆头半圆也以 rMid 为圆心，最远点距圆心恰好 rMid + w/2 = R（两端圆头同样不出圆）。
type singerArcSpec struct {
	cx, cy float32
	rMid   float32 // 中心线半径 = R - w/2
	w      float32 // 描边厚度 = 直径 * 11%
	halfW  float32
	rIn    float32 // 内缘半径 = R - w（图标盒顶对齐用）
	a0, a1 float32 // 弧度起止角（3 点钟为零、顺时针，底部 pi/2 对称）
}

const (
	// singerArcWidthFrac 弧厚占头像直径的比例（11%，在 8%~12% 内）。
	singerArcWidthFrac = 0.11
	// singerFollowedArcAlpha 已关注强调色弧的不透明度：0.55 与未关注弧一致，半透明透底。
	singerFollowedArcAlpha = 0.55
	// 弧角：总角 110°（100°~120° 内）。
	singerArcHalfAngle    = 55.0 * math.Pi / 180
	singerArcGlyphBoxSize = 20
	singerArcGlyphWhiteW  = 2.6
	singerArcGlyphHaloW   = 4.4
)

func newSingerArcSpec(r ui.Rect) singerArcSpec {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := min(r.W, r.H) / 2
	w := float32(singerArcWidthFrac) * 2 * rad
	return singerArcSpec{
		cx: cx, cy: cy,
		rMid:  rad - w/2,
		w:     w,
		halfW: w / 2,
		rIn:   rad - w,
		a0:    float32(math.Pi/2 - singerArcHalfAngle),
		a1:    float32(math.Pi/2 + singerArcHalfAngle),
	}
}

// contains 精确判断点 (x,y) 是否落在「中心线圆弧 + 两端圆头半圆」覆盖区内：
// 角度在弧角范围内比径向距离，越出端点角度则比两端圆头圆心的距离——与圆头描边完全等价。
func (s singerArcSpec) contains(x, y float32) bool {
	dx, dy := x-s.cx, y-s.cy
	ang := math.Atan2(float64(dy), float64(dx))
	if ang >= float64(s.a0) && ang <= float64(s.a1) {
		d := math.Hypot(float64(dx), float64(dy))
		return math.Abs(d-float64(s.rMid)) <= float64(s.halfW)
	}
	for _, a := range []float64{float64(s.a0), float64(s.a1)} {
		ex := s.cx + s.rMid*float32(math.Cos(a))
		ey := s.cy + s.rMid*float32(math.Sin(a))
		if math.Hypot(float64(x-ex), float64(y-ey)) <= float64(s.halfW) {
			return true
		}
	}
	return false
}

// centerline 生成中心线圆弧路径（圆头 Cap(RoundCap)，供 StrokePath 描边）。
func (s singerArcSpec) centerline() *ui.Path {
	p := new(ui.Path).Cap(ui.RoundCap)
	p.MoveTo(s.cx+s.rMid*float32(math.Cos(float64(s.a0))), s.cy+s.rMid*float32(math.Sin(float64(s.a0))))
	step := (float64(s.a1) - float64(s.a0)) / 2
	for i := 0; i < 2; i++ {
		as := float64(s.a0) + float64(i)*step
		ae := float64(s.a0) + float64(i+1)*step
		k := float32(float64(s.rMid) * (4.0 / 3.0) * math.Tan(step/4))
		x0, y0 := s.cx+s.rMid*float32(math.Cos(as)), s.cy+s.rMid*float32(math.Sin(as))
		x1, y1 := s.cx+s.rMid*float32(math.Cos(ae)), s.cy+s.rMid*float32(math.Sin(ae))
		// 切向 ( -sin a, cos a )：圆在屏幕坐标下顺时针走向的切线方向
		t0x, t0y := -float32(math.Sin(as)), float32(math.Cos(as))
		t1x, t1y := -float32(math.Sin(ae)), float32(math.Cos(ae))
		p.CubeTo(x0+k*t0x, y0+k*t0y, x1-k*t1x, y1-k*t1y, x1, y1)
	}
	return p
}

// singerAvatarArc 悬停头像圆时 140ms 淡入的细圆弧状态条（画在圆头像盒内并被圆裁剪兜底）。
// 未关注深色弧白 +、已关注主题强调色弧白 −；只画这一条细弧，头像其余部分不变色不压暗。
// 只有弧可点：canClick 必须同时检查「当前已悬停（未悬停时弧透明，绝不能吃点击）」。
func (a *App) singerAvatarArc(sg backend.FollowedSinger, canClick func() bool) {
	followed := a.isSingerFollowed(sg.Mid)
	label := "关注歌手"
	// 两种弧统一 alpha 0.55 半透明：头像照片能透过弧看出来；已关注用主题强调色 + alpha，
	// 不再用实心 Accent 盖住照片。与未关注弧同一透明度，一亮一暗叠在照片上仍能一眼区分。
	arcCol := style.RGBA(0, 0, 0, 0.55) // 未关注：半透明深色弧（保持原 rgba(0,0,0,0.55) 不变）
	if followed {
		arcCol = style.Palette.Accent.Alpha(singerFollowedArcAlpha)
		label = "取消关注歌手"
	}
	arc := ui.ButtonBase().Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0),
		style.Width(style.Fill), style.Height(style.Fill),
	)
	arc.Draw(func(p *ui.Painter, r ui.Rect) {
		spec := newSingerArcSpec(r)
		p.StrokePath(spec.centerline(), spec.w, arcCol)
	})
	arc.HitTest(func(x, y float32, r ui.Rect) bool {
		if canClick != nil && !canClick() {
			return false
		}
		return newSingerArcSpec(r).contains(x, y)
	})
	// 140ms 淡入淡出：GroupHover 原生过渡，不触发视图重建。
	arc.Style(style.Opacity(0), style.GroupHover(style.Opacity(1)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}))
	arc.Label(label)
	arc.Tooltip(label)
	// 图标放在细弧正中（底部 11% 高度带中心 = 圆心线 rMid 处）。半透明白图标在亮青/亮封上
	// 单靠调 alpha 提不高对比（Accent 本身亮度高），所以画「极轻深色外描边 + 白内芯」两层笔画。
	iconTopPct := float32((1 - singerArcWidthFrac) * 100)
	glyphBoxSize := fz(singerArcGlyphBoxSize)
	arc.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(iconTopPct)), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Box().Style(style.Width(glyphBoxSize), style.Height(glyphBoxSize)).Draw(func(p *ui.Painter, r ui.Rect) {
				g := singerArcGlyphPath(r, followed)
				p.StrokePath(g, singerArcGlyphHaloW, style.RGBA(0, 0, 0, 0.65))
				p.StrokePath(g, singerArcGlyphWhiteW, style.Hex("#ffffff"))
			})
		})
	})
	arc.OnClick(func() { a.requestToggleSingerFollow(sg) })
	a.keepPress(arc)
}

// singerArcGlyphPath 画细弧里的 + / − 笔画中心线（圆头线帽，1 或 2 个子路径一次描边避免重叠加深）。
func singerArcGlyphPath(r ui.Rect, followed bool) *ui.Path {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	arm := r.W * 0.28 // 半臂长：全宽 ≈ 0.56 盒宽，加外描边后也稳在 11% 弧厚内
	p := new(ui.Path).Cap(ui.RoundCap)
	if followed {
		p.MoveTo(cx-arm, cy)
		p.LineTo(cx+arm, cy)
	} else {
		p.MoveTo(cx-arm, cy)
		p.LineTo(cx+arm, cy)
		p.MoveTo(cx, cy-arm)
		p.LineTo(cx, cy+arm)
	}
	return p
}
