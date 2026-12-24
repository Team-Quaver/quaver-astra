package appui

import (
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// loginMode 登录页当前阶段：先探测本机 QQ，没检测到才退回二维码；
// 用户也可以在探测/快速登录阶段主动选择二维码。
type loginMode int

const (
	loginDetecting loginMode = iota
	loginQuick
	loginQR
)

type loginState struct {
	channel  int // 0 mobile 1 qq 2 wx
	mode     loginMode
	qr       *backend.QRCode
	status   string
	loading  bool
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
		st.mode = loginDetecting
		a.detectQQQuick(st)
	}
	// 入场走路由页口径（motion.go）：整页淡入上浮，块间 40ms 错峰。
	a.pageEnter(ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14))).Children(func() {
		head := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(3))
		head.Children(func() {
			ui.Text("登录 QQ 音乐").Style(s.FontSize(fz(22)), s.FontWeight(800))
			ui.Text("凭证只驻留在本机后端内存中").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
		})
		a.enterBlock(0, head)

		mid := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(14))
		switch st.mode {
		case loginDetecting:
			mid.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text("正在检测本机 QQ 登录状态…").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
				})
				// 探测还没回来时也允许直接改用二维码，不必等本机 QQ 探测超时。
				linkButton("使用二维码登录", func() {
					a.enterQR(st)
					a.invalidate()
				})
			})
		case loginQuick:
			mid.Children(func() {
				a.quickLoginCard(st)
				linkButton("使用二维码登录", func() {
					a.enterQR(st)
					a.invalidate()
				})
			})
		default:
			mid.Children(func() {
				a.loginQRChannels(st)
				a.loginQRBox(st)
			})
		}
		a.enterBlock(1, mid)

		tail := ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))
		tail.Children(func() {
			if st.status != "" {
				ui.Text(st.status).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
			}
			if st.mode == loginQR && st.quick != nil {
				linkButton("使用本机 QQ 快速登录", func() {
					a.enterQuick(st)
					a.invalidate()
				})
			}
		})
		a.enterBlock(2, tail)
	})
}

// resetLogin 整块作废登录页状态（退出/换账号/登录态跳变时调用）。
// 保留并推进 gen：上一轮还在飞的探测、取码与轮询回调看到 gen 变了就丢弃，
// 不会把旧账号或「登录成功」写回新一次打开的登录页。
func (a *App) resetLogin() {
	next := a.login.gen + 1
	a.login = loginState{gen: next}
}

// enterQR 切到二维码登录并立即取码；旧探测结果回来时只更新 st.quick，
// 不会把用户已经选好的二维码界面顶回快速登录。
func (a *App) enterQR(st *loginState) {
	st.mode = loginQR
	st.status = ""
	st.qr = nil
	st.expired = false
	a.genQR(st)
}

// enterQuick 从二维码切回本机 QQ 快速登录，顺带停掉二维码轮询。
func (a *App) enterQuick(st *loginState) {
	st.mode = loginQuick
	st.status = ""
	st.qr = nil
	st.expired = false
	st.loading = false
	st.gen++
	st.pollStop = true
}

// detectQQQuick 后台探测本机 QQ 客户端；失败或不可用都静默降级二维码。
func (a *App) detectQQQuick(st *loginState) {
	gen := st.gen
	go func() {
		var acc backend.QQQuickAvailability
		var err error
		if a.API != nil {
			a.withAPILimit(func() { acc, err = a.API.LoginQQQuickDetect() })
		} else {
			err = errors.New("后端不可用")
		}
		a.update(func() {
			if gen != st.gen || st.quickChecked {
				return
			}
			st.quickChecked = true
			if err == nil && acc.Available {
				st.quick = &backend.QQQuickAccount{UIN: acc.UIN, Nickname: acc.Nickname, Avatar: acc.Avatar}
				if st.mode == loginDetecting {
					st.mode = loginQuick
				}
				return
			}
			// 没检测到本机 QQ（或探测失败）：停在检测阶段就直接让二维码出来。
			if st.mode == loginDetecting {
				a.enterQR(st)
			}
		})
	}()
}

// quickLoginCard 登录页的「一键登录」入口：展示本机 QQ 账号，
// 点击即用 clientkey 兑换 QQ 音乐凭证，全程不打开登录页。
func (a *App) quickLoginCard(st *loginState) {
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
	card := ui.ButtonBase().Style(s.Width(s.Fill), s.MaxWidth(460), s.Align(s.Center), s.Gap(14), s.Padding(14, 16), s.Radius(12)).Style(hoverFade, s.Hover(s.Background(s.Palette.SurfaceHover)))
	card.Children(func() {
		a.avatarImage(name, st.quick.Avatar).Style(s.Width(64), s.Height(64))
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(fz(14)), s.FontWeight(700), s.SingleLine(true), s.Ellipsis("…"))
			uin := "本机已登录 QQ"
			if st.quick.UIN != 0 {
				uin = fmt.Sprintf("QQ 号 %d", st.quick.UIN)
			}
			ui.Text(uin).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		if st.quickTrying {
			ui.Spinner()
		} else {
			ui.Text("一键登录").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		}
	})
	card.OnClick(func() {
		a.startQuickLogin(st)
		a.invalidate()
	})
}

// startQuickLogin 用本机 clientkey 换 QQ 音乐凭证；clientkey 是一次性短寿命
// 凭据，失败直接提示重试，不做服务端缓存。
// 返回的 done 在后台协程把回填、跳转和重建都收尾后关闭：测试若在播放器
// 状态就位后就退出，遗留协程还会写 Router 信号，和下一个用例的 Tester
// 在 MyGo 全局响应式运行时上并发（-race 报 rt.epoch 竞争）。
func (a *App) startQuickLogin(st *loginState) <-chan struct{} {
	done := make(chan struct{})
	if st.quickTrying {
		close(done)
		return done
	}
	st.quickTrying = true
	uin := st.quick.UIN
	gen := st.gen
	go func() {
		defer close(done)
		var err error
		if a.API != nil {
			a.withAPILimit(func() { err = a.API.LoginQQQuick(uin) })
		} else {
			err = errors.New("后端不可用")
		}
		a.update(func() {
			if gen != st.gen {
				return
			}
			st.quickTrying = false
			if err != nil {
				st.status = "快速登录失败：" + err.Error()
				return
			}
			st.status = "登录成功"
			st.pollStop = true
			a.PL.RefreshUserAfterAuthChange()
			if a.Router.CanGoBack() {
				a.Router.Back()
			} else {
				a.Router.Push("/")
			}
		})
	}()
	return done
}

// loginQRChannels 是二维码登录方式切换条（手机 / QQ / 微信）。
func (a *App) loginQRChannels(st *loginState) {
	seg := ui.Row().Style(s.Gap(6), s.Padding(4), s.Radius(10), s.Background(s.Palette.SurfaceHover))
	seg.Children(func() {
		for i, ch := range []string{"手机", "QQ", "微信"} {
			idx := i
			btn := ui.ButtonBase().Style(s.Padding(6, 16), s.Radius(8))
			btn.Children(func() {
				ui.Text(ch).Style(s.FontSize(fz(13)))
			})
			if idx == st.channel {
				btn.Style(s.Background(s.Palette.Surface)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.RGBA(0, 0, 0, 0.1)}))
			}
			btn.OnClick(func() {
				if st.channel != idx {
					st.channel = idx
					a.genQR(st)
					// 保留式 UI 不会自动重绘：切渠道后的选中态与加载态要靠
					// 这次 invalidate 立刻落地，等网络回包才重建会像点不动。
					a.invalidate()
				}
			})
		}
	})
}

func (a *App) loginQRBox(st *loginState) {
	boxStyle := func() ui.Element {
		return ui.Box().Style(s.Width(220), s.Height(220)).Style(s.Radius(12), s.Background(s.Palette.SurfaceHover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center))
	}
	switch {
	case st.loading:
		boxStyle().Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Spinner()
				ui.Text("正在获取二维码…").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
			})
		})
	case st.qr == nil && !st.expired:
		boxStyle().Children(func() {
			ui.Button("生成二维码").OnClick(func() {
				a.genQR(st)
				a.invalidate()
			})
		})
	case st.expired:
		boxStyle().Children(func() {
			ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text("二维码已过期").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
				ui.Button("重新生成").OnClick(func() {
					st.expired = false
					a.genQR(st)
					a.invalidate()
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
	return a.Covers.Get("login-qr-"+st.qr.Identifier, a.coverRedrawAsync(a.invalidate))
}

// genQR 请求二维码并启动轮询。
func (a *App) genQR(st *loginState) {
	st.gen++
	st.pollStop = false
	gen := st.gen
	st.qr = nil
	st.expired = false
	ch := loginChannels[st.channel]
	st.status = "正在获取二维码…"
	if a.API == nil {
		st.loading = false
		st.status = "获取二维码失败：后端不可用"
		return
	}
	st.loading = true
	go func() {
		var qr backend.QRCode
		var err error
		a.withAPILimit(func() { qr, err = a.API.LoginQR(ch) })
		a.update(func() {
			if gen != st.gen {
				return
			}
			st.loading = false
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

// applyQRStatus 把后端 QR 事件落到界面文案。
// 注意后端事件号沿用上游 web 层：1=等待扫码（EventScan），
// 2=已扫码待确认（EventConf）。把 1 写成「已扫码」就是幽灵扫码的根因，
// 手机、QQ、微信三条通道共用这套事件号。
func applyQRStatus(st *loginState, status backend.QRStatus) {
	switch status.Event {
	case 1:
		st.status = "请使用手机扫码"
	case 2:
		st.status = "已扫码，请在手机上确认"
	case 3:
		// 过期/拒绝后二维码已经作废：停掉轮询，不再每 2 秒打一次
		// /login/qr/status，用户点「重新生成」由 genQR 复位。
		st.expired = true
		st.pollStop = true
		st.status = ""
	case 4:
		st.expired = true
		st.pollStop = true
		st.status = "已拒绝登录，请重新生成"
	}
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
		stopped := false
		a.update(func() {
			if gen != st.gen || st.pollStop {
				stopped = true
				return
			}
			if err != nil {
				return
			}
			applyQRStatus(st, status)
			if status.Done && status.Event == 0 {
				st.status = "登录成功"
				st.pollStop = true
				a.PL.RefreshUserAfterAuthChange()
				if a.Router.CanGoBack() {
					a.Router.Back()
				} else {
					a.Router.Push("/")
				}
			}
		})
		if stopped || (err == nil && status.Done) {
			return
		}
	}
}
