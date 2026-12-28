package appui

import (
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/egoist/mygo/ui"
)

// imeMarkedText 读取窗口当前上报给输入法的组合（marked/preedit）文本。
// 注意 TextInputState().Text 只是已提交段落，不含组合；组合必须经 Client 的
// MarkedRange + TextForRange 读取，这也是系统输入法读取文档的同一口径。
func imeMarkedText(tt *ui.Tester) (string, bool) {
	c := tt.TextInputState().Client
	if c == nil {
		return "", false
	}
	r, ok := c.MarkedRange()
	if !ok {
		return "", false
	}
	s, _ := c.TextForRange(r)
	return s, true
}

// 用户反馈：「重命名歌单」对话框里用中文输入法打字，拼音/候选刚出来就被清掉，
// 上屏后还会混进残留的拼音字母（如「旧名字nini你ni」）。
// 病根：根 ui.Dynamic 订阅 a.frame，后台回填/歌词外的整页 invalidate 会把根上的
// ui.DialogBase 连同 TextInput 一起重建；新 textEdit 的 clientEditor 指针变了，
// Linux SetTextInput 据此立刻 clientComposition.Reset() + gtkIMContextReset()，
// 组合被丢弃、光标被重置，退役编辑器的组合残留又另行提交进信号。
// 这条测试守住：窗口口径下，重命名框开着且正在组合时，任何整页重建入口与帧推进
// 都不换掉输入框、不丢组合；选字上屏文本精确；关框后压后的重建会补上、不饿死。
func TestRenamePlaylistDialogKeepsIMEComposition(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true // 窗口口径：Tester 不再每帧强制整树重建
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()

	app.openRenamePlaylist(backend.SonglistSummary{ID: 1, Title: "旧名字"})
	tt.Frame()

	if active, noIM := tt.TextInputActive(); !active || noIM {
		t.Fatalf("打开重命名框后 TextInputActive = (%v, %v)，期望 (true, false)", active, noIM)
	}
	if !tt.Focused("歌单名称") {
		t.Fatal("打开重命名框后焦点不在「歌单名称」输入框上")
	}

	tt.Compose("ni", 2)
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("Compose 后组合文本 = %q, %v，期望 \"ni\", true", got, ok)
	}
	clientBefore := tt.TextInputState().Client
	frameBefore := app.frame.Peek()

	// 组合期间模拟后台回填（a.update → invalidate）与各类整页重建入口。
	app.update(func() { app.pendingToast = "" })
	tt.Frame()
	app.invalidate()
	tt.Frame()
	app.invalidateAsync()
	tt.Frame()
	app.signalChangedOnView()
	tt.Frame()
	app.invalidateNow()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	if got := app.frame.Peek(); got != frameBefore {
		t.Fatalf("对话框开着时根 frame 被重建：%d → %d，期望保持不动", frameBefore, got)
	}
	if clientAfter := tt.TextInputState().Client; clientAfter != clientBefore {
		t.Fatalf("对话框开着时输入框 Client 被换掉：%p → %p", clientBefore, clientAfter)
	}
	if active, noIM := tt.TextInputActive(); !active || noIM {
		t.Fatalf("重建风暴后 TextInputActive = (%v, %v)，期望 (true, false)", active, noIM)
	}
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("重建风暴后组合文本 = %q, %v，期望仍为 \"ni\", true", got, ok)
	}

	tt.Type("你")
	if got := app.playlistEdit().renameName.Peek(); got != "旧名字你" {
		t.Fatalf("选字上屏后 renameName = %q，期望 %q", got, "旧名字你")
	}
	if _, ok := imeMarkedText(tt); ok {
		t.Fatal("上屏后仍有未结束的 IME 组合")
	}

	// 再留一笔待补重建，验证点「取消」关框后会被补回来，不会永久停旧。
	app.invalidate()
	tt.Frame()
	if !app.dialogPending.Load() {
		t.Fatal("关框前应有被压后的整页重建记在 dialogPending")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("点击「取消」失败：%v", err)
	}
	tt.Frame()
	if app.playlistEdit().renameOpen.Peek() {
		t.Fatal("点击「取消」后重命名对话框未关闭")
	}
	if app.dialogPending.Load() {
		t.Fatal("对话框关闭后 dialogPending 未消费")
	}
	if got := app.frame.Peek(); got <= frameBefore {
		t.Fatalf("关框后未补上压后的重建：frame 仍停在 %d", got)
	}
}

// 用户反馈：「网盘 → 编辑曲目信息」里改曲名/歌手/专辑时中文输入法无法组字，
// 拼音一闪即没。病根与重命名框相同（根重建换掉 TextInput 导致 IME 会话被重置），
// 且这里原实现每次打开都换一个新 open 信号、靠 a.invalidate() 挂对话框。
// 这条测试守住：openEdit 只凭稳定 open 信号即可开框并聚焦首输入框；组合期间
// 经历后台回填、invalidate/invalidateAsync/signalChangedOnView/invalidateOverlayData
// 后组合仍在、Client 不换；提交值精确，按 Escape 关框并补做压后重建。
func TestCloudEditDialogKeepsIMEComposition(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true
	app.Router = ui.NewRouter("/cloud")
	app.cloud.loaded = true
	app.cloud.statusAt = time.Now()
	app.cloud.setItems([]backend.CloudItem{{Key: "k1", FileID: "f1", Title: "旧曲名", Artist: "原歌手", Album: "旧专辑"}})
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()

	app.cloud.openEdit("k1", "旧曲名", "原歌手", "旧专辑")
	tt.Frame()
	if _, ok := tt.Find("编辑曲目信息"); !ok {
		t.Fatal("openEdit 后未找到「编辑曲目信息」对话框（不依赖额外 invalidate）")
	}
	if active, noIM := tt.TextInputActive(); !active || noIM {
		t.Fatalf("打开编辑曲目信息框后 TextInputActive = (%v, %v)，期望 (true, false)", active, noIM)
	}
	if !tt.Focused("曲名") {
		t.Fatal("打开编辑曲目信息框后焦点不在「曲名」输入框上")
	}

	tt.Compose("ni", 2)
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("Compose 后组合文本 = %q, %v，期望 \"ni\", true", got, ok)
	}
	clientBefore := tt.TextInputState().Client
	frameBefore := app.frame.Peek()

	app.update(func() { app.cloud.statusAt = time.Now() })
	tt.Frame()
	app.invalidateAsync()
	tt.Frame()
	app.signalChangedOnView()
	tt.Frame()
	app.invalidateOverlayData(app.npQInfoOpen) // open 未开：走普通后台回填路径
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if got := app.frame.Peek(); got != frameBefore {
		t.Fatalf("网盘编辑框开着时根 frame 被重建：%d → %d", frameBefore, got)
	}
	if clientAfter := tt.TextInputState().Client; clientAfter != clientBefore {
		t.Fatalf("网盘编辑框开着时曲名输入框 Client 被换掉：%p → %p", clientBefore, clientAfter)
	}
	if got, ok := imeMarkedText(tt); !ok || got != "ni" {
		t.Fatalf("后台回填后曲名组合文本 = %q, %v，期望仍为 \"ni\", true", got, ok)
	}

	tt.Type("你")
	if got := app.cloud.edit.title.Peek(); got != "旧曲名你" {
		t.Fatalf("选字上屏后曲名 = %q，期望 %q", got, "旧曲名你")
	}
	// 歌手字段也能正常切过去编辑，确认三个输入框都是同一棵存活树里的元素。
	if err := tt.Focus("歌手"); err != nil {
		t.Fatalf("聚焦「歌手」输入框失败：%v", err)
	}
	tt.Compose("hao", 3)
	tt.Type("好")
	if got := app.cloud.edit.artist.Peek(); got != "原歌手好" {
		t.Fatalf("歌手输入框提交结果 = %q，期望 %q", got, "原歌手好")
	}

	// 按 Escape 走 MyGo 模态层自身的关闭路径（不经按钮回调），压后重建也要补上。
	app.invalidate()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.cloud.editOpen().Peek() {
		t.Fatal("按 Escape 后编辑曲目信息对话框未关闭")
	}
	if app.dialogPending.Load() {
		t.Fatal("Escape 关框后 dialogPending 未消费")
	}
	if got := app.frame.Peek(); got <= frameBefore {
		t.Fatalf("Escape 关框后未补上压后的重建：frame 仍停在 %d", got)
	}
}

// 「新建歌单」与重命名共用 playlistDialogs 与同一套 TextInput 写法，用户反馈同源。
// 这条测试守住它同样不被组合期间的整页重建打断，且「创建」提交拿到正确文本。
func TestCreatePlaylistDialogKeepsIMEComposition(t *testing.T) {
	app := loggedApp(t)
	app.frameLoopOff = true
	tt := ui.NewTester(app.View, 1100, 760)
	tt.Frame()

	app.openNewPlaylist(nil)
	tt.Frame()
	if active, noIM := tt.TextInputActive(); !active || noIM {
		t.Fatalf("打开新建歌单框后 TextInputActive = (%v, %v)，期望 (true, false)", active, noIM)
	}
	tt.Compose("ge", 2)
	clientBefore := tt.TextInputState().Client
	frameBefore := app.frame.Peek()

	app.invalidate()
	app.invalidateAsync()
	app.update(func() {})
	tt.Frame()

	if app.frame.Peek() != frameBefore || tt.TextInputState().Client != clientBefore {
		t.Fatal("新建歌单组合期间根树或输入框被重建")
	}
	tt.Type("曲")
	if got := app.playlistEdit().name.Peek(); got != "曲" {
		t.Fatalf("新建歌单上屏后 name = %q，期望 %q", got, "曲")
	}

	// API 为 nil 时 submitNewPlaylist 在关框后直接返回，不触网，正好测真实按钮链路。
	if err := tt.Click("创建"); err != nil {
		t.Fatalf("点击「创建」失败：%v", err)
	}
	tt.Frame()
	if app.playlistEdit().createOpen.Peek() {
		t.Fatal("点击「创建」后新建歌单对话框未关闭")
	}
}
