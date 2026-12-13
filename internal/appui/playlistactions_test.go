package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSongMenuNewPlaylistEntry 钉住「添加到歌单 ▸ 加入至新建歌单」：入口在
// 每首歌的右键菜单里，点击后会打开新建对话框并记住要加入的歌。
func TestSongMenuNewPlaylistEntry(t *testing.T) {
	app, _, tester := menuTestApp(t)

	if err := tester.RightClick("稻香"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("添加到歌单", "加入至新建歌单"); err != nil {
		t.Fatalf("没有「加入至新建歌单」入口：%v", err)
	}
	tester.Frame()

	st := app.playlistEdit()
	if !st.createOpen.Get() {
		t.Fatal("点「加入至新建歌单」后应打开新建歌单对话框")
	}
	if !st.hasSong || st.song.Mid != "m1" {
		t.Fatalf("对话框应记住当前歌曲，got hasSong=%v mid=%q", st.hasSong, st.song.Mid)
	}
	if !tester.HasText("新建歌单") {
		t.Errorf("对话框标题缺失；当前文本：%v", tester.Texts())
	}
}

// TestPlaylistsPageNewAndDeleteEntry 歌单页「我创建的歌单」右侧有新建入口，
// 自建歌单卡片右键可删除。
func TestPlaylistsPageNewAndDeleteEntry(t *testing.T) {
	app := coverApp(t)
	app.favLists = favListsState{loaded: true}
	tester := ui.NewTester(app.playlistsView, testWinW, testWinH)
	tester.Frame()

	if !tester.HasText("新建歌单") {
		t.Fatalf("「我创建的歌单」右侧缺少新建歌单入口；当前文本：%v", tester.Texts())
	}

	if err := tester.RightClick("博客"); err != nil {
		t.Fatalf("右键自建歌单卡片失败：%v", err)
	}
	want := []string{"删除歌单"}
	if got := tester.Menu(); len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("自建歌单卡片右键菜单 = %v，期望 %v", got, want)
	}
}
