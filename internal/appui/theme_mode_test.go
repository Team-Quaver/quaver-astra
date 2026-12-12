package appui

import "testing"

// TestSettingsThemeModes 锁住设置页的主题入口：明暗三选一，以及浅色/深色
// 主题各自的下拉菜单。点击会走 mygo.Theme.SetSource 的 onMain，在无 GUI
// 主循环的测试里会阻塞，所以这里只确认控件都在；主题变体本身由
// TestThemeVariants 验证。
func TestSettingsThemeModes(t *testing.T) {
	_, tester := testApp(t)
	tester.Frame()
	for _, label := range []string{"跟随系统", "浅色", "深色", "浅色主题", "深色主题", "暖灰纸面", "深墨"} {
		mustFind(t, tester, label)
	}
}
