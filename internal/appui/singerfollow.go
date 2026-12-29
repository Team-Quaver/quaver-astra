package appui

import (
	"fmt"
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

	singerCardMaskIconSize = 32
	singerPageMaskIconSize = 40
)

type singerFollowCache struct {
	loaded  bool
	loading bool
	// failed 标记上一次全量拉取失败：失败后不随每次视图重建立刻重试，避免接口报错
	// 时每帧再发一轮 20 页请求形成重试风暴。手动点「刷新」或登录态变化时再放开。
	failed bool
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
	c.mids[mid] = follow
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
				c.mids[mid] = prevFollowed
				if !follow {
					// 取消关注失败：整页重载拿回服务端真实顺序与分页边界（参考 unfavPlaylist）。
					ps.loaded = false
					ps.loading = false
					ps.loadingMore = false
					ps.hasMore = false
					ps.page = 0
					ps.singers = nil
					ps.err = ""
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

// avatarCircleHitTest 把悬停/点击组的命中收窄到 1:1 圆盒的内切正圆。
// Radius 只控制画出来的圆角/圆裁剪，引擎命中默认仍是矩形（e.holds 只看 r.Contains），
// 所以方盒四角必须靠 HitTest 排除。图标小按钮（正方形）套它同样得到圆形点击区。
func avatarCircleHitTest(x, y float32, r ui.Rect) bool {
	rad := min(r.W, r.H) / 2
	if rad <= 0 {
		return false
	}
	dx, dy := x-(r.X+r.W/2), y-(r.Y+r.H/2)
	return dx*dx+dy*dy <= rad*rad
}

// singerAvatarMask 盖在圆头像上的悬停蒙版：与头像同圆、铺满整张图的半透明深色蒙版
// （rgba(0,0,0,0.55)，与歌单卡悬停播放钮同口径），140ms 淡入；正中只有白色 +/− 图标。
// 蒙版本身不接输入（普通 Box，无 OnClick/背景按钮），指针穿过它落到圆盒上：
// 在列表卡上点蒙版非图标区照常进歌手页；只有正中央的圆形图标按钮可点。
// canClick 非 nil 且返回 false 时图标不响应点击（例如歌手页吸顶缩成小头像、蒙版已淡出时）。
func (a *App) singerAvatarMask(sg backend.FollowedSinger, iconSize float32, canClick func() bool) {
	followed := a.isSingerFollowed(sg.Mid)
	icon, label := "plus", "关注歌手"
	if followed {
		icon, label = "minus", "取消关注歌手"
	}
	mask := ui.Box().Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0),
		style.Width(style.Fill), style.Height(style.Fill),
		style.Radius(999), style.Background(style.RGBA(0, 0, 0, 0.55)),
		style.Align(style.Center), style.Justify(style.Center),
	)
	// 悬停淡入沿用歌单卡悬停播放钮的 140ms 过渡：读 GroupHover 不重建视图。
	// 按钮在蒙版内部、也在头像圆组内部，指针移到图标上时 GroupHover 不会断开。
	mask.Style(style.Opacity(0), style.GroupHover(style.Opacity(1)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}))
	mask.Children(func() {
		btn := ui.ButtonBase().Style(
			style.Width(iconSize), style.Height(iconSize), style.Radius(iconSize/2),
			style.Align(style.Center), style.Justify(style.Center),
		).HitTest(func(x, y float32, r ui.Rect) bool {
			if canClick != nil && !canClick() {
				return false
			}
			return avatarCircleHitTest(x, y, r)
		})
		btn.Label(label)
		btn.Tooltip(label)
		btn.Children(func() {
			ui.Icon(Icons[icon]).Style(style.FontSize(fz(iconSize)), style.TextColor(style.Hex("#ffffff")), style.AlignSelf(style.Center))
		})
		btn.OnClick(func() { a.requestToggleSingerFollow(sg) })
		a.keepPress(btn)
	})
}
