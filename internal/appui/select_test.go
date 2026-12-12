package appui

import "testing"

// TestDrawnSelectSurvivesInvalidate is the regression guard for the drawn
// drop-downs freezing: a player tick or a page update used to rebuild the
// whole view while the options were open, which replaced the pop-up under
// the pointer and lost the press choosing an option. The kept open signal
// and invalidate's defer keep the same options on screen, and the choice
// still goes through.
func TestDrawnSelectSurvivesInvalidate(t *testing.T) {
	app, tester := testApp(t)
	tester.Frame()

	if err := tester.Click("自动"); err != nil {
		t.Fatalf("打开托盘图标下拉失败：%v", err)
	}
	tester.Frame()

	const choice = "深色（浅色面板）"
	if !tester.HasText(choice) {
		t.Fatalf("选项没有展开：%v", tester.Texts())
	}

	// A state update while the options are open must not close or remake them.
	app.invalidate()
	tester.Frame()
	if !app.selectOpen("trayIcon").Peek() || !tester.HasText(choice) {
		t.Fatalf("一次重绘就收起了下拉：%v", tester.Texts())
	}

	if err := tester.Click(choice); err != nil {
		t.Fatalf("选择选项失败：%v", err)
	}
	tester.Frame()
	if got := app.Conf.String(trayIconKey, ""); got != "dark" {
		t.Fatalf("选择没有写回配置：%q", got)
	}
	if app.selectOpen("trayIcon").Peek() {
		t.Fatal("选择后下拉没有收起")
	}
}
