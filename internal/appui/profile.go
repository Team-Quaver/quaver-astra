package appui

import (
	"fmt"
	"math"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ===== 个人中心 =====
//
// 顶栏头像的下拉浮窗，也是个人中心唯一的形态：看一眼昵称/权益就能退出登录。
// 以前点头像跳「设置」，想看账号的人被丢进一堆偏好开关，想退出登录的人反而
// 找不到按钮（它藏在「设置 → 关于」最底下）。浮窗只管账号：我是谁、
// 买到什么时候、怎么退出。

// profileState 是「个人中心」浮窗的数据态。
//
// 会员权益不塞进 player.UserInfo：那份状态顶栏每帧都要读，字段只够一个档位
// 标签；到期明细是打开浮窗才需要的东西，按其它页面的惯例由浮窗自己后台取、
// 自己缓存，退出登录时整块作废。
type profileState struct {
	// loaded 表示「这一批取数已经跑完一次」，不管成败。它同时是自动取数的
	// 闸门：失败也置位，否则视图每帧都会觉得「还没取过」而重发请求，
	// 后端一抖就变成自我 DoS。要重来由「刷新」按钮显式触发。
	loaded  bool
	loading bool
	err     string // 整块失败（连 /user/me 都拿不到）
	me      backend.UserMe
	vip     backend.VIPInfo
	// vipOK 表示 vip 里是刚取到的真数据；失败时 vipErr 给一句话原因，
	// 浮窗照常渲染身份卡，不把整块划红。
	vipOK   bool
	vipErr  string
	logging bool // 退出登录在途：按钮禁用，避免连点发两次 logout
	// logoutPending 是「logout 已经打成功、但 player 还没把登录态确认下来」的窗口期。
	// 这期间不许自动重取：凭证已经没了，请求只会撞回 401，浮窗里闪过一条
	// 「登录已过期」——而几百毫秒后登录态就落地，这句话本来就是多余的。
	// 登录态一跳变，New 里注册的 OnNotify 便整块作废浮窗状态，标志随之清掉。
	logoutPending bool
	// gen 是取数批次号。刷新/退出都会推进它，迟到的旧响应发现自己过期就直接丢弃，
	// 不会把上一位账号的权益写回新状态。
	gen uint64
}

// profilePopover 是顶栏头像的下拉浮窗，也是个人中心唯一的形态。
//
// 浮窗只保留「看一眼」需要的内容：身份、会员权益与退出登录。数据态由
// profileState 独立缓存，退出登录后整块作废。
func (a *App) profilePopover(t *ui.Theme, anchor ui.Element) {
	st := &a.profile
	loggedIn := a.PL.LoggedIn()
	if a.profileOpen.Get() {
		a.profileEnsure(st, loggedIn)
	}
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.profileOpen.Get() in a *ui.Signal and pass it
	ui.PopoverBase(anchor, a.profileOpen, func(panel ui.Element) {
		// 右缘对齐头像，340 宽的浮窗在窗口右缘也不会被裁掉。
		panel.Style(s.Width(340), s.Padding(14), s.Gap(12), s.Background(s.Palette.Surface), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 36, Spread: 0, Color: s.RGBA(0, 0, 0, 0.20)}))
		panel.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("账号信息").Style(s.FontSize(fz(13)), s.FontWeight(700))
				ui.Spacer()
				if loggedIn && !st.logoutPending {
					linkButton("刷新", func() { a.loadProfile(st) })
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.err != "" {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.err).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			}
			name, avatar, uid, tier := a.profileWho(st, loggedIn)
			a.profileIdentity(t, name, avatar, uid, tier, loggedIn, 40, 15)
			ui.Divider()
			a.profileVip(t, st, loggedIn)
			ui.Divider()
			a.profilePopoverActions(st, loggedIn)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
}

// profileEnsure 是取数闸门：未登录不发请求（/user/vip
// 会 401），测试里 API 可能为 nil，同样跳过。loaded 失败也置位，重试只
// 由「刷新」显式触发。
func (a *App) profileEnsure(st *profileState, loggedIn bool) {
	if loggedIn && a.API != nil && !st.loaded && !st.loading && !st.logging && !st.logoutPending {
		a.loadProfile(st)
	}
}

// profileWho 汇总身份卡上的四个值：昵称、头像、UID、会员档位。
func (a *App) profileWho(st *profileState, loggedIn bool) (name, avatar, uid, tier string) {
	me := a.PL.Me()
	name, avatar, tier = me.Name, me.Avatar, me.VipLabel
	if st.loaded && st.me.BaseInfo.Name != "" {
		// 取数失败时 st.me 是空壳，别拿它盖掉顶栏已经有的昵称。
		name, avatar, uid = st.me.BaseInfo.Name, st.me.BaseInfo.Avatar, st.me.BaseInfo.EncryptedUin
	}
	if st.vipOK {
		tier = vipLabel(st.vip)
	}
	if !loggedIn {
		// 退出登录后 player 里的 me 还是上一位账号的缓存，不能继续顶在浮窗上。
		name, avatar, uid, tier = "", "", "", ""
	}
	return name, avatar, uid, tier
}

// profileIdentity 是身份卡：头像、昵称、档位徽标与 UID。
func (a *App) profileIdentity(t *ui.Theme, name, avatar, uid, tier string, loggedIn bool, avatarSize, nameSize float32) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
		ui.Avatar(name, a.Covers.Get(avatar, a.invalidate)).Style(s.Width(avatarSize), s.Height(avatarSize))
		ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
			ui.Text(displayName(name, loggedIn)).Style(s.FontSize(fz(nameSize)), s.FontWeight(800), s.SingleLine(true), s.Ellipsis("…"))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				badge := ui.Badge(tierBadgeText(loggedIn, tier))
				if loggedIn && tier != "" {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					badge.Style(s.Background(t.Accent.Alpha(0.14))).Style(s.TextColor(t.Accent))
				}
				if uid != "" {
					// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("UID "+uid).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
		})
	})
}

// profilePopoverActions 是浮窗页脚：退出登录与清除本机保存的凭证。
func (a *App) profilePopoverActions(st *profileState, loggedIn bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		if loggedIn {
			out := ui.Button("退出登录")
			out.Disabled(st.logging)
			// TODO(mygo 1.0): this handler changes a.profileOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			out.OnClick(func() {
				// 登录态一跳变，头像就换回「登录」图标；浮窗没有必要继续挂着。
				a.profileOpen.Set(false)
				a.profileLogout(st)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.logging {
				ui.Spinner()
			}
		} else {
			primaryBtn("去登录", func() {
				a.profileOpen.Set(false)
				a.Router.Push("/login")
			})
		}
		ui.Spacer()
		if a.Vault != nil && a.Vault.HasSaved() {
			linkButton("清除已保存的凭证", func() {
				if err := a.Vault.Clear(); err != nil {
					a.pendingToast = "清除凭证失败：" + err.Error()
					return
				}
				a.pendingToast = "已清除保存的凭证"
			})
		}
	})
}

// profileVip 是「会员权益」区块：逐档列出各自的到期时间。
//
// 三个档位分开写，不合并成一行「最高档到 X 到期」：超级会员、豪华绿钻、绿钻
// 是彼此独立的权益，到期日不同，合并显示会谎报其中两档的有效期。
func (a *App) profileVip(t *ui.Theme, st *profileState, loggedIn bool) {
	c := ui.Current()
	ui.Text("会员权益").Style(s.FontSize(fz(14)), s.FontWeight(700))
	if !loggedIn {
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("登录后查看账号的会员档位与到期时间").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.loading && !st.loaded {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Spinner()
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在获取会员权益…").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.vipErr != "" {
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(st.vipErr).Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
		return
	}
	benefits := st.vip.Benefits()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(benefits) == 0 {
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("当前账号没有生效中的会员权益，部分高音质档位可能无法播放").
			Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		return
	}
	now := c.Now()
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, b := range benefits {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(b.Label).Style(s.FontSize(fz(13)), s.FontWeight(600), s.Width(90), s.NoShrink(true))
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(vipExpiryText(b, now)).Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted), s.Grow(1))
		})
	}
}

// loadProfile 后台取个人信息与会员权益。两个请求分开判错：名字拿不到才整块
// 报错，权益拿不到只在权益区块里说明——身份卡该照常显示。
func (a *App) loadProfile(st *profileState) {
	st.gen++
	gen := st.gen
	st.loading = true
	go func() {
		var me backend.UserMe
		var vip backend.VIPInfo
		var meErr, vipErr error
		a.withAPILimit(func() { me, meErr = a.API.UserMe() })
		a.withAPILimit(func() { vip, vipErr = a.API.UserVIP() })
		a.update(func() {
			if gen != st.gen {
				return
			}
			st.loading = false
			st.loaded = true
			if meErr != nil {
				st.err = "个人信息获取失败：" + profileErrText(meErr) + "（可点右上角刷新重试）"
				return
			}
			st.err = ""
			st.me = me
			if vipErr != nil {
				st.vip, st.vipOK = backend.VIPInfo{}, false
				st.vipErr = "会员权益获取失败：" + profileErrText(vipErr)
				return
			}
			st.vip, st.vipOK, st.vipErr = vip, true, ""
		})
	}()
}

// profileLogout 退出登录：清掉浮窗缓存，并让 player 重新确认登录态（顶栏、
// 我喜欢、歌单都跟着回到未登录形态）。
func (a *App) profileLogout(st *profileState) {
	if st.logging {
		return
	}
	st.logging = true
	// 批次号 +1 并交给回调比对：在途的取数请求回来后会被判为过期丢弃。
	st.gen++
	gen := st.gen
	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.Logout() })
		a.update(func() {
			if gen != st.gen {
				return
			}
			// 整块作废：未登录的浮窗不许残留上一位账号的档位与到期时间。
			// gen 归零后本回调之后的旧批次一律失效；重新取数交给 OnNotify 在
			// 登录态落地时接管（那时 logoutPending 也一起被清掉）。
			*st = profileState{}
			if err != nil {
				a.pendingToast = "退出登录失败：" + err.Error()
				return
			}
			st.logoutPending = true
			a.pendingToast = "已退出登录"
			a.PL.RefreshUser()
		})
	}()
}

// profileErrText 把后端错误写成人话；401（凭证过期/已退出）单独措辞，
// 让用户知道该重新扫码，而不是以为「会员功能坏了」。
func profileErrText(err error) string {
	if backend.Unauthorized(err) {
		return "登录已过期，请重新登录"
	}
	return err.Error()
}

// displayName 给未登录/昵称为空的账号一个兜底标题，避免整块只剩一个空徽标。
func displayName(name string, loggedIn bool) string {
	if name != "" {
		return name
	}
	if loggedIn {
		return "QQ 音乐用户"
	}
	return "未登录"
}

// tierBadgeText 是档位徽标的文案；未登录不显示档位。
func tierBadgeText(loggedIn bool, tier string) string {
	if !loggedIn {
		return "未登录"
	}
	if tier == "" {
		return "普通用户"
	}
	return tier
}

// vipZone 是权益时间的时区：上游给的是北京时间墙钟，Typhoeus 也按它解析
// （modules.ParseVipTime 固定在 +08:00）。到期日必须在这个时区里读，换台
// 时区的机器上 .Local() 会把「11-04 到期」显示成 11-03，凭空少一天。
var vipZone = time.FixedZone("CST+8", 8*60*60)

// vipExpiryText 把一项权益的到期时间写成一行中文。
//
// 天数向上取整：上游的日期型到期值算到当日 23:59:59（见 backend.VIPInfo.Benefits），
// 截断会把「今天晚些时候到期」说成「已过期半天」。拿不到到期时间时如实写明，
// 不猜「永久」。
func vipExpiryText(b backend.VipBenefit, now time.Time) string {
	if !b.HasEnd {
		return "未提供到期时间"
	}
	d := b.End.Sub(now)
	date := b.End.In(vipZone).Format("2006-01-02")
	if d <= 0 {
		return date + " 已到期"
	}
	if days := int(math.Ceil(d.Hours() / 24)); days > 1 {
		return fmt.Sprintf("%s 到期（还剩 %d 天）", date, days)
	}
	return date + " 到期（今日到期）"
}
