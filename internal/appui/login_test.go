package appui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// loginStub 是登录页依赖的最小后端：只接 QQ 快速登录探测与手机二维码。
type loginStub struct {
	t           *testing.T
	available   bool
	detectHits  atomic.Int32
	qrHits      atomic.Int32
	statusEvent atomic.Int32
}

func (s *loginStub) server() *httptest.Server {
	s.t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any = map[string]any{}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/login/qq-quick":
			s.detectHits.Add(1)
			if s.available {
				data = map[string]any{"available": true, "uin": 12345, "nickname": "Ne0W0r1d", "avatar": ""}
			} else {
				data = map[string]any{"available": false}
			}
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/login/qrcode/"):
			if strings.HasSuffix(r.URL.Path, "/status") {
				data = map[string]any{"event": s.statusEvent.Load(), "done": false}
				break
			}
			ch := strings.TrimPrefix(r.URL.Path, "/login/qrcode/")
			s.qrHits.Add(1)
			// 1x1 透明 PNG，避免 Covers 解码失败后一直转圈。
			data = map[string]any{
				"qr_type": ch, "identifier": "qr-" + ch, "mimetype": "image/png",
				"data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
			}
		default:
			s.t.Errorf("未预期的登录请求 %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"unexpected"}`))
			return
		}
		raw, _ := json.Marshal(data)
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":` + string(raw) + `}`))
	}))
}

func loginTestApp(t *testing.T, stub *loginStub) (*App, *ui.Tester) {
	t.Helper()
	srv := stub.server()
	t.Cleanup(srv.Close)
	p := player.New(nil, nilEngine{}, &nullPrefs{})
	app := &App{
		PL:            p,
		API:           backend.NewClient(srv.URL),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/login"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	t.Cleanup(func() {
		// 停掉二维码轮询 goroutine，避免它在测试结束后继续打已经关掉的 server。
		app.testMu.Lock()
		app.login.gen++
		app.login.pollStop = true
		app.testMu.Unlock()
	})
	return app, tester
}

// TestLoginPrefersQuickLogin：登录页先探测本机 QQ，检测到账号时展示
// 快速登录卡，不提前生成二维码；二维码只作为下方可选入口，点了才出来。
func TestLoginPrefersQuickLogin(t *testing.T) {
	stub := &loginStub{t: t, available: true}
	_, tester := loginTestApp(t, stub)
	waitText(t, tester, "Ne0W0r1d")
	if stub.detectHits.Load() == 0 {
		t.Fatal("登录页应优先探测本机 QQ 登录状态")
	}
	if got := stub.qrHits.Load(); got != 0 {
		t.Fatalf("检测到本机 QQ 时不该提前获取二维码，实得 %d 次", got)
	}
	if tester.HasText("请使用手机扫码") {
		t.Fatal("快速登录阶段不该同时展示二维码")
	}
	if err := tester.Click("使用二维码登录"); err != nil {
		t.Fatalf("找不到二维码登录入口：%v", err)
	}
	for i := 0; i < 300 && stub.qrHits.Load() == 0; i++ {
		tester.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	waitText(t, tester, "请使用手机扫码")
	if got := stub.qrHits.Load(); got != 1 {
		t.Fatalf("点击二维码登录后应获取一次二维码，实得 %d 次", got)
	}
	if tester.HasText("一键登录") {
		t.Fatal("切到二维码登录后不该还挂着快速登录卡")
	}
}

// TestLoginFallsBackToQRWhenQuickUnavailable：本机 QQ 没登录时不展示
// 快速登录卡，探测完成后自动让二维码出来，且未扫码时不能显示「已扫码」。
func TestLoginFallsBackToQRWhenQuickUnavailable(t *testing.T) {
	stub := &loginStub{t: t, available: false}
	_, tester := loginTestApp(t, stub)
	waitText(t, tester, "请使用手机扫码")
	if stub.detectHits.Load() == 0 {
		t.Fatal("应先探测本机 QQ 是否登录")
	}
	if got := stub.qrHits.Load(); got != 1 {
		t.Fatalf("没检测到本机 QQ 后应自动获取二维码，实得 %d 次", got)
	}
	if tester.HasText("一键登录") || tester.HasText("QQ 号 12345") {
		t.Fatal("没检测到本机 QQ 时不该展示快速登录卡")
	}
	if tester.HasText("已扫码") {
		t.Fatalf("还没扫码就显示已扫码；当前文本：%v", tester.Texts())
	}
}

// TestApplyQRStatusWaitingIsNotScanned 守住 QQ/手机/微信共用的二维码事件
// 语义：event=1 是等待扫码，event=2 才是已扫码待确认。把 1 写成「已扫码」
// 就是用户看到的「我还没扫码呢怎么就已扫码了」。
func TestApplyQRStatusWaitingIsNotScanned(t *testing.T) {
	st := loginState{mode: loginQR, status: "请使用手机扫码"}
	applyQRStatus(&st, backend.QRStatus{Event: 1})
	if st.status != "请使用手机扫码" || strings.Contains(st.status, "已扫码") {
		t.Fatalf("event=1 应为等待扫码，实得 %q", st.status)
	}
	applyQRStatus(&st, backend.QRStatus{Event: 2})
	if st.status != "已扫码，请在手机上确认" {
		t.Fatalf("event=2 应为已扫码待确认，实得 %q", st.status)
	}
}

// TestLoginQRHandlersRespondOnFirstClick 守住保留式 UI 下的点击响应：
// 切换登录方式（手机/QQ/微信）与「使用本机 QQ 快速登录」都必须在点击
// 当帧自己 invalidate，不能等下一次网络回包或轮询碰巧重建。用窗口口径
// （frameLoopOff）和不下发任何请求的静态状态跑，避免 Tester 默认每帧
// 强制重建把漏 invalidate 掩盖掉。
func TestLoginQRHandlersRespondOnFirstClick(t *testing.T) {
	p := player.New(nil, nilEngine{}, &nullPrefs{})
	app := &App{
		PL:            p,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/login"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.login = loginState{
		auto:    true,
		mode:    loginQR,
		channel: 0,
		status:  "请使用手机扫码",
		quick:   &backend.QQQuickAccount{UIN: 12345, Nickname: "Neo"},
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Frame()
	windowMode(app)
	tester.Advance(2 * time.Second)
	settled := app.frame.Peek()
	tester.Frame()
	if got := app.frame.Peek(); got != settled {
		t.Fatalf("动画结束后仍每帧重建（frame %d→%d），测不出点击是否触发重建", settled, got)
	}

	if err := tester.Click("QQ"); err != nil {
		t.Fatalf("点不到 QQ 登录方式：%v", err)
	}
	tester.Frame()
	if !tester.HasText("获取二维码失败：后端不可用") {
		t.Fatalf("点击切换登录方式后应立即重建并进入新状态；当前文本：%v", tester.Texts())
	}

	if err := tester.Click("使用本机 QQ 快速登录"); err != nil {
		t.Fatalf("点不到「使用本机 QQ 快速登录」：%v", err)
	}
	tester.Frame()
	if !tester.HasText("一键登录") {
		t.Fatalf("点击一次就应切回快速登录；当前文本：%v", tester.Texts())
	}
}
