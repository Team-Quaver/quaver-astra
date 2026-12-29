package appui

import "testing"

// TestTopMenuIconsUseQuaverShapes 守住顶栏菜单图标与 Quaver 同款：
// 无限电台是 ∞ 形，每日 30 首是日历。这里不做像素快照，只防图标名
// 被改回旧图后测试仍悄悄通过。
func TestTopMenuIconsUseQuaverShapes(t *testing.T) {
	for _, item := range navItems {
		if item.icon != "guess" && item.icon != "daily" {
			continue
		}
		body := iconBodies[item.icon]
		if body == "" {
			t.Fatalf("顶栏图标 %q 缺失", item.icon)
		}
	}
	if iconBodies["daily"] == iconBodies["guess"] {
		t.Fatal("无限电台与每日 30 首使用了同一枚图标")
	}
}

// TestSingerNavIconIsNotBareUser 守住顶栏「关注的歌手」图标：必须用「人像 + 音符」，
// 不能退回裸 user（右上角未登录头像/登录正是 user，17px 下两者被当成同一个个人中心）。
// 同时不能与音符 note、红心 heart 的图形重复。
func TestSingerNavIconIsNotBareUser(t *testing.T) {
	found := false
	for _, item := range navItems {
		if item.path != "/singers" {
			continue
		}
		found = true
		if item.icon == "user" || item.icon == "" {
			t.Fatalf("顶栏「关注的歌手」图标不能再用 user，got %q", item.icon)
		}
		body := iconBodies[item.icon]
		if body == "" {
			t.Fatalf("顶栏「关注的歌手」图标 body 不存在：%q", item.icon)
		}
		for _, other := range []string{"user", "note", "heart"} {
			if body == iconBodies[other] {
				t.Errorf("「关注的歌手」图标与 %q 完全相同", other)
			}
		}
		if Icons[item.icon] == nil {
			t.Errorf("Icons 中缺少解析后的图标 %q", item.icon)
		}
	}
	if !found {
		t.Fatal("navItems 里找不到 /singers 入口")
	}
	// 卡片头像占位与空态仍保留 user，语义是缺失头像，不受顶栏图标更换影响。
	if iconBodies["user"] == "" || Icons["user"] == nil {
		t.Fatal("卡片占位/空态仍需保留 user 图标")
	}
}
