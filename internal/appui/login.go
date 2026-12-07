package appui

import (
	"encoding/base64"
	"fmt"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type loginState struct {
	channel  int // 0 mobile 1 qq 2 wx
	qr       *backend.QRCode
	status   string
	expired  bool
	auto     bool
	gen      uint64 // 生成批次号，防止旧轮询写新状态
	pollStop bool
	// 快速登录（本机 QQ 客户端 SSO）：available=false 是「没检测到」而非错误。
	quick        *backend.QQQuickAccount
	quickChecked bool
	quickTrying  bool
}

var loginChannels = []string{"mobile", "qq", "wx"}

func (a *App) loginView() {
	st := &a.login

	if !st.auto {
		st.auto = true
		a.detectQQQuick(st)
		a.genQR(st)
	}
	// 入场走路由页口径（motion.go）：整页淡入上浮，块间 40ms 错峰。
	a.pageEnter(ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14))).Children(func() {
		head := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(3))
		head.Children(func() {
			ui.Text("登录 QQ 音乐").Style(s.FontSize(fz(22)), s.FontWeight(800))
			ui.Text("扫码后凭证只驻留在本机后端内存中").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
		})
		a.enterBlock(0, head)

		mid := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14))
		mid.Children(func() {
			seg := ui.Row().Style(s.Gap(6), s.Padding(4), s.Radius(10), s.Background(s.Palette.SurfaceHover))
			seg.Children(func() {
				for i, ch := range []string{"手机", "QQ", "微信"} {
					idx := i
					btn := ui.ButtonBase().Style(s.Padding(6, 16), s.Radius(8))
					btn.Children(func() {
						ui.Text(ch).Style(s.FontSize(fz(13)))
					})
					if idx == st.channel {
						// TODO(mygo 1.0): .Shadow is an attribute now: put s.Style(s.Shadow(…)) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						btn.Style(s.Background(s.Palette.Surface)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.RGBA(0, 0, 0, 0.1)}))
					}
					// TODO(mygo 1.0): this handler changes st.channel, st.qr, st.expired, st.gen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					btn.OnClick(func() {
						if st.channel != idx {
							st.channel = idx
							st.qr = nil
							st.expired = false
							st.gen++
						}
					})
				}
			})

			a.quickLoginCard(st)
		})
		a.enterBlock(1, mid)

		tail := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))
		tail.Children(func() {
			a.loginQRBox(st)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.status != "" {
				ui.Text(st.status).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
			}
		})
		a.enterBlock(2, tail)
	})
}

// detectQQQuick 后台探测本机 QQ 客户端；失败或不可用都静默降级二维码。
func (a *App) detectQQQuick(st *loginState) {
	go func() {
		var acc backend.QQQuickAvailability
		var err error
		a.withAPILimit(func() { acc, err = a.API.LoginQQQuickDetect() })
		a.update(func() {
			if st.quickChecked {
				return
			}
			st.quickChecked = true
			if err == nil && acc.Available {
				st.quick = &backend.QQQuickAccount{UIN: acc.UIN, Nickname: acc.Nickname, Avatar: acc.Avatar}
			}
		})
	}()
}

// quickLoginCard 登录页顶部的「一键登录」入口：展示本机 QQ 账号，
// 点击即用 clientkey 兑换 QQ 音乐凭证，全程不打开登录页。
func (a *App) quickLoginCard(st *loginState) {
	if !st.quickChecked {
		return
	}
	if st.quick == nil {
		return
	}
	// 昵称可空（后端只保证 available=false 才不算错误），空值回退通用名；
	// 头像走 ui.Avatar，首字符兜底按字符取，不踩中文昵称的字节切片。
	name := st.quick.Nickname
	if name == "" {
		name = "QQ 用户"
	}
	// 身份卡对齐主项目 .quick-card：整卡可点，居中栅格，64px 圆头像。
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	card := ui.ButtonBase().Style(s.Width(s.Fill), s.MaxWidth(460), s.Align(s.Center), s.Gap(14), s.Padding(14, 16), s.Radius(12)).Style(hoverFade)
	card.Children(func() {
		ui.Avatar(name, a.Covers.Get(st.quick.Avatar, a.invalidate)).Style(s.Width(64), s.Height(64))
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(fz(14)), s.FontWeight(700), s.SingleLine(true), s.Ellipsis("…"))
			uin := "本机已登录 QQ"
			if st.quick.UIN != 0 {
				uin = fmt.Sprintf("QQ 号 %d", st.quick.UIN)
			}
			ui.Text(uin).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.quickTrying {
			ui.Spinner()
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Style(s.Background(s.Palette.SurfaceHover))
	}
	card.OnClick(func() {
		a.startQuickLogin(st)
	})
}

// startQuickLogin 用本机 clientkey 换 QQ 音乐凭证；clientkey 是一次性短寿命
// 凭据，失败直接提示重试，不做服务端缓存。
func (a *App) startQuickLogin(st *loginState) {
	if st.quickTrying {
		return
	}
	st.quickTrying = true
	uin := st.quick.UIN
	gen := st.gen
	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.LoginQQQuick(uin) })
		a.update(func() {
			st.quickTrying = false
			if gen != st.gen {
				return
			}
			if err != nil {
				st.status = "快速登录失败：" + err.Error()
				return
			}
			st.status = "登录成功"
			st.pollStop = true
			a.PL.RefreshUser()
			if a.Router.CanGoBack() {
				a.Router.Back()
			} else {
				a.Router.Push("/")
			}
		})
	}()
}

func (a *App) loginQRBox(st *loginState) {
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case st.qr == nil && !st.expired:
		ui.Box().Style(s.Width(220), s.Height(220)).Style(s.Radius(12), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Button("生成二维码").OnClick(func() {
				a.genQR(st)
			})
		})
	case st.expired:
		ui.Box().Style(s.Width(220), s.Height(220)).Style(s.Radius(12), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text("二维码已过期").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
				// TODO(mygo 1.0): this handler changes st.expired, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button("重新生成").OnClick(func() {
					st.expired = false
					a.genQR(st)
				})
			})
		})
	default:
		box := ui.Box().Style(s.Width(220), s.Height(220)).Style(s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip), s.Background(s.Palette.Surface))
		bmp := a.loginBmp(st)
		box.Children(func() {
			if bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8))
			} else {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			}
		})
	}
}

func (a *App) loginBmp(st *loginState) *ui.Bitmap {
	if st.qr == nil || len(st.qr.Data) == 0 {
		return nil
	}
	// genQR 已把解码后的位图写进 Covers 缓存
	return a.Covers.Get("login-qr-"+st.qr.Identifier, a.invalidate)
}

// genQR 请求二维码并启动轮询。
func (a *App) genQR(st *loginState) {
	st.gen++
	st.pollStop = false
	gen := st.gen
	ch := loginChannels[st.channel]
	st.status = "正在获取二维码…"
	go func() {
		var qr backend.QRCode
		var err error
		a.withAPILimit(func() { qr, err = a.API.LoginQR(ch) })
		a.update(func() {
			if gen != st.gen {
				return
			}
			if err != nil {
				st.status = "获取二维码失败：" + err.Error()
				return
			}
			st.qr = &qr
			st.status = "请使用手机扫码"
			// 二维码位图直接进 Covers 缓存
			if raw, derr := base64.StdEncoding.DecodeString(qr.Data); derr == nil {
				a.Covers.PutRaw("login-qr-"+qr.Identifier, raw)
			}
		})
		if err != nil {
			return
		}
		a.pollQR(st, ch, qr.Identifier, gen)
	}()
}

func (a *App) pollQR(st *loginState, ch, identifier string, gen uint64) {
	tk := time.NewTicker(2 * time.Second)
	defer tk.Stop()
	for range tk.C {
		done := false
		a.update(func() { done = gen != st.gen || st.pollStop })
		if done {
			return
		}
		var status backend.QRStatus
		var err error
		a.withAPILimit(func() { status, err = a.API.LoginQRStatus(ch, identifier) })
		a.update(func() {
			if gen != st.gen || st.pollStop {
				return
			}
			if err != nil {
				return
			}
			switch status.Event {
			case 1:
				st.status = "已扫码，请在手机上确认"
			case 2:
				st.status = "等待确认…"
			case 3:
				st.expired = true
				st.status = ""
			case 4:
				st.expired = true
				st.status = "已拒绝登录，请重新生成"
			}
			if status.Done && status.Event == 0 {
				st.status = "登录成功"
				st.pollStop = true
				a.PL.RefreshUser()
				if a.Router.CanGoBack() {
					a.Router.Back()
				} else {
					a.Router.Push("/")
				}
			}
		})
		if err == nil && status.Done {
			return
		}
	}
}
