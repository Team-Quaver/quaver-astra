package appui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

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
// 自建歌单卡片右键菜单上重命名、下删除。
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
	want := []string{"重命名歌单", "删除歌单"}
	if got := tester.Menu(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("自建歌单卡片右键菜单 = %v，期望 %v", got, want)
	}
}

// TestPlaylistRenameFromCardMenu 自建歌单右键「重命名歌单」打开预填当前名称的
// 对话框；保存时只提交 tid/name，成功后同步详情缓存并回执。
func TestPlaylistRenameFromCardMenu(t *testing.T) {
	app := coverApp(t)
	app.favLists = favListsState{loaded: true}
	app.playlist[1] = &playlistState{info: backend.SonglistSummary{ID: 1, Title: "博客"}}

	var method, path string
	var got map[string]any
	seen := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		seen <- struct{}{}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true,"tid":1,"dirid":11,"name":"新博客","verified":true}}`))
	}))
	defer srv.Close()
	app.API = backend.NewClient(srv.URL)
	app.Router = ui.NewRouter("/playlists")
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()

	if err := tester.RightClick("博客"); err != nil {
		t.Fatalf("右键自建歌单卡片失败：%v", err)
	}
	if err := tester.ChooseMenuItem("重命名歌单"); err != nil {
		t.Fatalf("右键菜单缺少重命名歌单：%v", err)
	}
	st := app.playlistEdit()
	if !st.renameOpen.Get() || st.renameTarget.ID != 1 {
		t.Fatalf("重命名对话框未打开或目标不对：open=%v target=%+v", st.renameOpen.Get(), st.renameTarget)
	}
	if got := st.renameName.Get(); got != "博客" {
		t.Fatalf("重命名输入框应预填旧名称，got %q", got)
	}
	if !tester.HasText("重命名歌单") {
		t.Fatalf("重命名对话框标题缺失；当前文本：%v", tester.Texts())
	}

	st.renameName.Set("新博客")
	tester.Frame()
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存失败：%v", err)
	}
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Fatal("未收到重命名请求")
	}

	if method != http.MethodPost || path != "/songlist/rename" {
		t.Fatalf("rename request = %s %s", method, path)
	}
	if len(got) != 2 || got["tid"] != float64(1) || got["name"] != "新博客" {
		t.Fatalf("rename body = %#v，应只带 tid/name", got)
	}

	deadline := time.Now().Add(time.Second)
	foundToast := false
	for time.Now().Before(deadline) {
		tester.Frame()
		app.testMu.Lock()
		toast := app.pendingToast
		app.testMu.Unlock()
		// pendingToast 在下一帧 viewBody 被消费成 c.Toast 并清空，两处任一命中即可。
		if strings.Contains(toast, "已重命名歌单：新博客") || tester.HasText("已重命名歌单：新博客") {
			foundToast = true
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !foundToast {
		t.Fatalf("未看到成功回执「已重命名歌单：新博客」；当前文本：%v", tester.Texts())
	}
	if page := app.playlist[1]; page == nil || page.info.Title != "新博客" {
		t.Fatalf("详情页缓存标题未同步：%+v", page)
	}
}
