package appui

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"

	"github.com/egoist/mygo/ui"
)

// TestHoldObservesChildPressAndClearsOnRelease 回归 T2.1：根 Column 上的
// OnPointer 收不到子控件按压（pointerTo 只派发给命中的节点），hold 守卫曾
// 形同虚设；改用 ObserveInput 后，按在子控件上也能进入 hold、重建被压后，
// 松手后必须清掉 hold 并补上被压后的重建（否则界面永久不再更新）。
func TestHoldObservesChildPressAndClearsOnRelease(t *testing.T) {
	app := loggedApp(t)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	defer tester.Close()
	tester.Frame()
	windowMode(app)
	tester.Frame()

	r, ok := tester.Find("播放")
	if !ok {
		t.Fatalf("找不到「播放」标签：%v", tester.Texts())
	}
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tester.PressButton(p, 0, 1)
	if !app.hold.Load() {
		t.Fatal("按在子控件上后 hold 没有置位：根 OnPointer 不冒泡，必须用 ObserveInput")
	}
	before := app.frame.Peek()
	app.invalidate()
	if app.frame.Peek() != before {
		t.Fatalf("按住期间 invalidation 触发了重建（frame %d → %d）", before, app.frame.Peek())
	}
	tester.ReleaseButton(p, 0)
	if app.hold.Load() {
		t.Fatal("松手后 hold 仍为 true：之后所有重建都会被压后")
	}
	if app.frame.Peek() == before {
		t.Fatal("松手后没有补上被压后的重建")
	}
}

// TestCommentCountFailureIsNotCachedAsZero 回归 T3.3/P3-3：评论数请求失败
// 曾经把 n=0 + asked=true 永久缓存，启动时后端未就绪/一次 401 就让整会话的
// 角标静默显示 0 且不重试。失败后应保持未知、短冷却后重试，成功才钉住。
func TestCommentCountFailureIsNotCachedAsZero(t *testing.T) {
	var calls atomic.Int32
	var served atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !served.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"not ready"}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"response":{"count":77,"count_view":"77"}}}`))
	}))
	defer srv.Close()

	app := &App{API: backend.NewClient(srv.URL), Conf: conf.Open(t.TempDir())}
	app.initSignals()

	if got := app.commentCountOf(123); got != 0 {
		t.Fatalf("未知时应返回 0，实得 %d", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 1 {
		if time.Now().After(deadline) {
			t.Fatal("评论数请求没有发出")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 等失败落地（asked 清掉、retry 写入）。
	for {
		app.commentCount.mu.Lock()
		asked := app.commentCount.asked[123]
		_, hasRetry := app.commentCount.retry[123]
		known := len(app.commentCount.n) > 0
		app.commentCount.mu.Unlock()
		if !asked && hasRetry && !known {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("失败结果被缓存成了已知 0（asked=%v known=%v retry=%v）", asked, known, hasRetry)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 冷却期内不重复请求。
	app.commentCountOf(123)
	time.Sleep(20 * time.Millisecond)
	if got := calls.Load(); got != 1 {
		t.Fatalf("冷却期内重复请求了 %d 次", got-1)
	}
	// 冷却结束后重试，成功一次后写回并恢复「已知」。
	served.Store(true)
	app.commentCount.mu.Lock()
	app.commentCount.retry[123] = time.Now().Add(-time.Second)
	app.commentCount.mu.Unlock()
	app.commentCountOf(123)
	for {
		if got := app.commentCountOf(123); got == 77 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("失败后不会重试：评论数仍是未知")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
