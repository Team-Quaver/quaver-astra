package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPressOwnsTreeMatchesEngineButtonRules 守住「只有主键占用整树」的判据：
// 用户反馈刚打开 Astra 从歌曲右键菜单跳转到歌手/专辑/歌单页后，目标页一直
// 转圈。病根之一是根节点 ObserveInput/OnPointer 对任意按键按下都 setHold，
// 而 MyGo 的 pointerDown 对次键、中键以及 macOS 的 Ctrl+主键直接弹菜单并
// return，不记录 pressed；之后的抬起回不到窗口，hold 就永久卡在 true。判据
// 必须与引擎的 pointerDown 一致：主键才算，macOS Ctrl+主键与次键/中键都不算。
func TestPressOwnsTreeMatchesEngineButtonRules(t *testing.T) {
	cases := []struct {
		goos   string
		button int
		mods   ui.Modifiers
		want   bool
	}{
		{"linux", 0, 0, true},
		{"windows", 0, 0, true},
		{"darwin", 0, 0, true},
		{"linux", 0, ui.Ctrl, true},
		{"linux", 0, ui.Ctrl | ui.Shift, true},
		{"darwin", 0, ui.Ctrl, false},
		{"darwin", 0, ui.Ctrl | ui.Shift, false},
		{"linux", 1, 0, false},
		{"darwin", 1, 0, false},
		{"linux", 2, 0, false},
		{"windows", 2, 0, false},
	}
	for _, tc := range cases {
		if got := pressOwnsTreeOn(tc.goos, tc.button, tc.mods); got != tc.want {
			t.Errorf("pressOwnsTreeOn(%q, %d, %v) = %v，期望 %v", tc.goos, tc.button, tc.mods, got, tc.want)
		}
	}
	if pressOwnsTree(1, 0) || pressOwnsTree(2, 0) {
		t.Error("次键/中键不应占用整树：引擎不为它们记录按压，抬起回不来")
	}
	if !pressOwnsTree(0, 0) {
		t.Error("主键按下必须占用整树，按压期间才不会被重建换掉节点")
	}
}

// TestSecondaryAndMiddlePressDoNotHoldTree 守住主界面根节点的事件过滤与
// 抬起放行：之前右键打开菜单后 hold 卡死，目标页数据回来时重建被压后，
// 页面一直 spinner。这里用真实右键菜单路径钉住：次键/中键按下不置 hold；
// 主键按下仍置 hold；任意抬起（含 PointerCancel 的 Canceled 抬起）都要放行。
func TestSecondaryAndMiddlePressDoNotHoldTree(t *testing.T) {
	app, _, tester := npMenuApp(t, "")
	closeNPBar(t, app, tester)
	r := mustFind(t, tester, "正在播放")
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}

	tester.PressButton(p, 1, 1)
	if app.hold.Load() {
		t.Fatal("次键按下置了 hold：右键菜单会吃掉抬起，之后整页重建会被永久压后")
	}
	tester.ReleaseButton(p, 1)
	tester.CloseMenu()
	tester.Frame()

	tester.PressButton(p, 2, 1)
	if app.hold.Load() {
		t.Fatal("中键按下置了 hold：引擎不记录它的按压，抬起回不来")
	}
	tester.ReleaseButton(p, 2)
	tester.Frame()

	tester.PressButton(p, 0, 1)
	if !app.hold.Load() {
		t.Fatal("主键按下没有置 hold：按压期间重建会把按下的节点换掉，点击落空")
	}
	tester.CancelPress()
	if app.hold.Load() {
		t.Fatal("PointerCancel（Canceled 抬起）没有放行 hold")
	}

	// 任意抬起都无条件放行，不按按键过滤；否则次键抬起救不回任何残留 hold。
	app.setHold(true)
	tester.ReleaseButton(p, 0)
	if app.hold.Load() {
		t.Fatal("主键抬起没有放行 hold")
	}
	app.setHold(true)
	tester.ReleaseButton(p, 1)
	if app.hold.Load() {
		t.Fatal("次键抬起没有放行 hold：任意抬起都必须清掉按住守卫")
	}
}

// TestHeldRebuildRetriesUntilHoldExpires 守住「被压后的重建不会永久丢失」：
// 用户反馈右键跳转后目标页永远转圈。病根是 hold 卡在 true 时 heldInvalidate
// 只在 setHold(false) 的抬起里补，抬起若丢失就没人再补，页面停在旧树。
// 修法是压后时挂一支单次重试定时器，按拍重查守卫：真按住期间绝不重建（硬
// 规则），hold 满 10 秒自动过期后把压后的那次重建补上；多次 invalidation
// 共用同一支定时器，不叠风暴。
func TestHeldRebuildRetriesUntilHoldExpires(t *testing.T) {
	app, tester := testApp(t)
	tester.Frame()
	windowMode(app)
	tester.Frame()

	before := app.frame.Peek()
	// 模拟按下后抬起永远没回来：hold 为真且之后不再有 release。
	app.setHold(true)
	app.invalidate()
	// 重复回填也不能跳过守卫或叠出多支定时器。
	app.invalidate()
	app.invalidate()
	if app.frame.Peek() != before {
		t.Fatalf("按住期间重建了整页（frame %d → %d）", before, app.frame.Peek())
	}
	if !app.heldInvalidate.Load() {
		t.Fatal("被压后的重建没有记进 heldInvalidate")
	}

	// 没过 10 秒：重试定时器到点仍被守卫挡住，绝不重建。
	tester.Advance(3 * time.Second)
	if !app.hold.Load() {
		t.Fatal("按住未满 10 秒就提前清掉了 hold：真按住期间会允许重建")
	}
	if app.frame.Peek() != before {
		t.Fatalf("重试定时器在按住期间重建了整页（frame %d → %d）", before, app.frame.Peek())
	}
	if !app.heldInvalidate.Load() {
		t.Fatal("按住期间重试把 heldInvalidate 清掉了，重建被丢")
	}

	// 越过 10 秒过期与一个重试间隔：守卫放行，压后重建补上且只补一次。
	tester.Advance(holdTimeout - 3*time.Second + heldRetryDelay)
	if app.hold.Load() {
		t.Fatal("超过 10 秒后 hold 没有自动过期：页面仍会卡在旧树")
	}
	if app.heldInvalidate.Load() {
		t.Fatal("守卫解除后 heldInvalidate 没有被消费")
	}
	if got := app.frame.Peek(); got != before+1 {
		t.Fatalf("hold 过期后压后的重建补了 %d 次（frame %d → %d），期望恰好 1 次", got-before, before, got)
	}
}
