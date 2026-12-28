package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 用户反馈：顶栏搜索框里用中文输入法打字，刚拼出的拼音/候选经常一闪就没；
// 尤其选字上屏后紧接着拼下一个音节，约 180ms 后新组合被清空。
// 病根：搜索浮窗建在根 ui.Dynamic 下，任何 invalidate/a.update 回填/invalidateAsync/
// signalChangedOnView/建议计时器（syncSearchHints 的 c.After(searchHintDelay, a.invalidate)）
// 都会整页重建、换掉 SearchField（新 textEdit → 新 Client，Linux SetTextInput 据此
// clientComposition.Reset + gtkIMContextReset）。此外 syncSearchHints 在视图体里
// a.searchDraft.Get() 让根 Dynamic 直接订阅草稿，上屏重建绕过 rebuildOnView 守卫。
// 这条测试守住：窗口口径下组字期间各重建入口都不 bump frame、不换 Client、不丢组合；
// 上屏后再拼下一音节，经历 200ms 建议计时器后组合仍在、上屏文本精确无残留。
func TestSearchFieldKeepsIMECompositionAcrossRebuilds(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()

	app.searchOpen.Set(true)
	tt.Frame()
	if active, noIM := tt.TextInputActive(); !active || noIM {
		t.Fatalf("打开搜索浮窗后 TextInputActive = (%v, %v)，期望 (true, false)", active, noIM)
	}
	if !tt.Focused("搜索音乐") {
		t.Fatal("打开搜索浮窗后焦点不在「搜索音乐」输入框上")
	}

	triggers := []struct {
		name string
		fn   func(tt *ui.Tester)
	}{
		{"invalidate", func(tt *ui.Tester) { app.invalidate() }},
		{"update-backfill", func(tt *ui.Tester) { app.update(func() { app.pendingToast = "" }) }},
		{"invalidateAsync", func(tt *ui.Tester) { app.invalidateAsync() }},
		{"signalChangedOnView", func(tt *ui.Tester) { app.signalChangedOnView() }},
		{"invalidateNow", func(tt *ui.Tester) { app.invalidateNow() }},
	}
	for _, tr := range triggers {
		t.Run(tr.name, func(t *testing.T) {
			_ = tt.Focus("搜索音乐")
			tt.Compose("ni", 2)
			if got, ok := imeMarkedText(tt); !ok || got != "ni" {
				t.Fatalf("Compose 后组合 = %q, %v，期望 \"ni\", true", got, ok)
			}
			c0 := tt.TextInputState().Client
			f0 := app.frame.Peek()

			tr.fn(tt)
			tt.Frame()

			if got := app.frame.Peek(); got != f0 {
				t.Fatalf("%s 期间组字时根 frame 被 bump：%d → %d", tr.name, f0, got)
			}
			if got := tt.TextInputState().Client; got != c0 {
				t.Fatalf("%s 组字时搜索输入框 Client 被换掉：%p → %p", tr.name, c0, got)
			}
			if got, ok := imeMarkedText(tt); !ok || got != "ni" {
				t.Fatalf("%s 后组合丢失：marked=%q(%v)，期望 \"ni\", true", tr.name, got, ok)
			}
			// 放弃组合：Watch 会把这一笔压后的重建补上，下一轮用新 Client 重新聚焦。
			tt.Compose("", 0)
			tt.Frame()
		})
	}

	// 真实时序链：先上屏「你」（syncSearchHints 排下 180ms 建议计时器），紧接着
	// 拼第二个音节「hao」，推进超过 180ms——建议计时器触发的 invalidate 不能清掉它。
	_ = tt.Focus("搜索音乐")
	tt.Compose("ni", 2)
	tt.Type("你")
	tt.Frame()
	if app.searchDraft.Peek() != "你" {
		t.Fatalf("第一次上屏后 searchDraft = %q，期望 \"你\"", app.searchDraft.Peek())
	}
	tt.Compose("hao", 3)
	cSecond := tt.TextInputState().Client
	fSecond := app.frame.Peek()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.TextInputState().Client != cSecond || app.frame.Peek() != fSecond {
		t.Fatal("上屏后第二音节的组字被 180ms 建议计时器重建换掉")
	}
	if got, ok := imeMarkedText(tt); !ok || got != "hao" {
		t.Fatalf("建议计时器后第二音节组合 = %q, %v，期望 \"hao\", true", got, ok)
	}
	tt.Type("好")
	if got := app.searchDraft.Peek(); got != "你好" {
		t.Fatalf("连续上屏结果 = %q，期望 \"你好\"（无拼音残留/叠字）", got)
	}
}

// 风险（加守卫后）：把组字压后写成「开着浮窗就压后」或漏补压后重建，会把搜索建议
// 功能压死或让组字结束后的建议停在旧值。这里同时守住「不组合时立即刷新」与
// 「组合期间来的回填先压着、组合结束立刻补上显示」两条。
func TestSearchHintsRefreshWhenNotComposingAndAfterCompose(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()

	app.searchOpen.Set(true)
	app.searchDraft.Set("周")
	app.searchHint = searchHintState{kw: "周", items: []string{"旧建议", "周杰伦 晴天"}, done: true}
	app.invalidate() // 窗口口径下普通字段赋值须请求一次重建
	tt.Frame()
	if !tt.HasText("旧建议") {
		t.Fatal("初始建议未渲染（测试夹具失效）")
	}

	// 1) 不在组合时：普通 invalidate 应立即整页重建，建议刷新照常生效。
	app.searchHint.items = []string{"即时建议"}
	app.invalidate()
	tt.Frame()
	if !tt.HasText("即时建议") {
		t.Fatal("未组字时 invalidate 没有立即刷新建议列表（守卫误伤正常刷新）")
	}

	// 2) 组字期间的后台回填被压后，不抢换输入框；组合一结束立即补做，建议跟上。
	app.searchHint.items = []string{"旧建议"}
	tt.Focus("搜索音乐")
	tt.Compose("ni", 2)
	c0 := tt.TextInputState().Client
	app.update(func() {
		app.searchHint.items = []string{"组字后补上的建议"}
	})
	tt.Frame()
	if !app.composingPending.Load() {
		t.Fatal("组字期间的回填没有记入 composingPending")
	}
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("建议回填打断了组字：marked=%q(%v)", got, ok)
	}
	if tt.TextInputState().Client != c0 {
		t.Fatal("建议回填期间输入框 Client 被换掉")
	}
	// 组合取消（Esc/放弃候选）后草稿仍是「周」，新建议应立即显示出来。
	tt.Compose("", 0)
	tt.Frame()
	if app.composingPending.Load() {
		t.Fatal("组合结束后 composingPending 未消费")
	}
	if !tt.HasText("组字后补上的建议") {
		t.Fatalf("组合结束后压后的建议重建没有补上；文本：%v", tt.Texts())
	}
}

// 保险回归：组合态压后绝不能卡死整页——浮窗关闭（或引用随浮窗销毁）后立即不再
// 压后；输入法异常一直不清组字态时，超过 composingHoldMax 也须无条件放行，且
// 放行后的后续重建照常即时生效（不因残留引用/计时卡死）。
func TestSearchComposingGuardReleasesOnCloseAndTimeout(t *testing.T) {
	t.Run("close-popover", func(t *testing.T) {
		app := loggedApp(t)
		app.frameLoopOff = true
		tt := ui.NewTester(app.View, 1100, 760)
		tt.Frame()
		app.searchOpen.Set(true)
		tt.Frame()
		tt.Compose("ni", 2)
		app.invalidate()
		tt.Frame()
		if !app.composingPending.Load() {
			t.Fatal("组字中 invalidate 应被压后")
		}

		app.searchOpen.Set(false)
		tt.Frame()
		if app.searchInput.Load() != nil {
			t.Fatal("浮窗关闭后 searchInput 引用未清理")
		}
		if app.composingInput() || app.composingPending.Load() {
			t.Fatalf("浮窗关闭后守卫仍在压后：composingInput=%v pending=%v", app.composingInput(), app.composingPending.Load())
		}
		f0 := app.frame.Peek()
		app.invalidate()
		tt.Frame()
		if app.frame.Peek() == f0 {
			t.Fatal("浮窗关闭后 invalidate 仍未恢复即时重建")
		}
	})

	t.Run("hold-upper-bound-and-recover", func(t *testing.T) {
		app := loggedApp(t)
		app.frameLoopOff = true
		tt := ui.NewTester(app.View, 1100, 760)
		tt.Frame()
		app.searchOpen.Set(true)
		tt.Frame()
		tt.Compose("ni", 2)
		f0 := app.frame.Peek()
		app.invalidate()
		tt.Frame()
		if app.frame.Peek() != f0 {
			t.Fatal("上限前组字中的重建不该放行")
		}

		// 连续触发 invalidate 不重置计时起点；推进超过上限后由重查定时器放行。
		deadline := tt.Now().Add(composingHoldMax + time.Second)
		released := false
		for tt.Now().Before(deadline) {
			app.invalidate()
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			if app.frame.Peek() > f0 {
				released = true
				break
			}
		}
		if !released {
			t.Fatalf("组字压后超过 %v 仍未放行", composingHoldMax)
		}

		// 放行后后续重建必须立即生效（即使旧引用曾卡住组字态）。
		f1 := app.frame.Peek()
		app.invalidate()
		tt.Frame()
		if app.frame.Peek() == f1 {
			t.Fatal("到点放行后后续重建仍被卡住")
		}
	})
}

// 用 GTK 输入法真实走的 client 接口（SetMarkedText 预编辑 → ReplaceText 上屏 →
// 下一轮 SetMarkedText）验证：组字不被中间任何事件打断，上屏后下一音节 preedit 能正常建立。
func TestSearchFieldClientPreeditCommitChain(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()
	app.searchOpen.Set(true)
	tt.Frame()
	if err := tt.Focus("搜索音乐"); err != nil {
		t.Fatal(err)
	}

	client := tt.TextInputState().Client
	client.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
	// 组字中混入一次普通整页重建请求，不能打断当前 Client 上的 marked text。
	app.invalidate()
	tt.Frame()
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("client 组字被打断：%q(%v)", got, ok)
	}
	client.ReplaceText(nil, "你")
	tt.Frame()
	if app.searchDraft.Peek() != "你" {
		t.Fatalf("client 上屏后 searchDraft = %q，期望 \"你\"", app.searchDraft.Peek())
	}

	// 下一帧拿当前有效 Client 组下一音节，再经历一次建议计时推进。
	cur := tt.TextInputState().Client
	if cur == nil {
		t.Fatal("上屏后下一帧搜索输入框 Client 为 nil")
	}
	cur.SetMarkedText(nil, "hao", ui.TextInputRange{Start: 3, End: 3})
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got, ok := imeMarkedText(tt); !ok || got != "hao" {
		t.Fatalf("上屏后下一音节 preedit 丢失：%q(%v)", got, ok)
	}
}
