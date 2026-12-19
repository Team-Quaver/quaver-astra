package appui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// ===== 纯函数 =====

func TestCommentBadgeCapsAt99(t *testing.T) {
	cases := map[int]string{0: "0", 1: "1", 99: "99", 100: "99", 349: "99", -3: "0"}
	for n, want := range cases {
		if got := commentBadge(n); got != want {
			t.Errorf("commentBadge(%d) = %q，期望 %q", n, got, want)
		}
	}
}

func TestPageSource(t *testing.T) {
	if got := pageSource("歌单", "每日精选"); got != "歌单 · 每日精选" {
		t.Errorf("pageSource = %q", got)
	}
	if got := pageSource("我喜欢", "  "); got != "我喜欢" {
		t.Errorf("空名称应只留页面名，实测 %q", got)
	}
}

func TestCommentAvatarURLUpgradesHTTP(t *testing.T) {
	if got := commentAvatarURL("http://thirdqq.qlogo.cn/g?b=sdk"); got != "https://thirdqq.qlogo.cn/g?b=sdk" {
		t.Errorf("http 头像应升到 https，实测 %q", got)
	}
	if got := commentAvatarURL(" https://pic6.y.qq.com/a "); got != "https://pic6.y.qq.com/a" {
		t.Errorf("https 头像应原样返回，实测 %q", got)
	}
	if got := commentAvatarURL(""); got != "" {
		t.Errorf("空头像应保持空，实测 %q", got)
	}
}

// 播放来源只对「从页面起播的那一首」有效：换曲（上一首/下一首、队列）
// 之后不能把上一页的来源安到新曲头上。
func TestPlaySourceOnlyMatchesOriginSong(t *testing.T) {
	app := &App{}
	song := player.Song{Mid: "m1", SongID: 228908}
	app.setPlayOrigin(song, "每日 30 首")
	if got := app.playSourceOf(song); got != "每日 30 首" {
		t.Errorf("playSourceOf = %q", got)
	}
	if got := app.playSourceLabel(song); got != "每日 30 首" {
		t.Errorf("playSourceLabel = %q", got)
	}
	other := player.Song{Mid: "m2", SongID: 1}
	if got := app.playSourceOf(other); got != "" {
		t.Errorf("别的歌不该继承来源，实测 %q", got)
	}
	if got := app.playSourceLabel(other); got != "播放队列" {
		t.Errorf("无来源应兜底「播放队列」，实测 %q", got)
	}
}

// ===== 评论浮窗视图 =====

func commentPanelApp(t *testing.T) *App {
	t.Helper()
	app := &App{
		API:    backend.NewClient("http://127.0.0.1:1"),
		Conf:   conf.Open(t.TempDir()),
		Covers: NewCoverCache(),
	}
	app.initSignals()
	return app
}

// 评论页：顶部封面 + 歌曲信息（名字、歌手、所属专辑、播放来源），下面每条
// 评论是头像 + 昵称 / 内容 / 靠右的点赞。
func TestCommentPanelShowsSongInfoAndComments(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", Title: "稻香", Artists: "周杰伦", Album: "叶惠美", SongID: 228908}, "每日 30 首")
	p.loaded = true
	p.comments = []backend.Comment{
		{CmID: "1!a", Nick: "hello", Content: "在听到这张专辑以前", PraiseNum: 175},
		{CmID: "1!b", Nick: "", Content: "好听", PraiseNum: 0, IsPraised: 1},
	}
	p.items.Set(p.comments)
	tester := ui.NewTester(p.view, 400, 620)
	defer tester.Close()
	tester.Frame()

	for _, want := range []string{
		"稻香", "歌手", "周杰伦", "所属专辑", "叶惠美", "播放来源", "每日 30 首",
		"hello", "在听到这张专辑以前", "175",
		"匿名用户", "好听", "点赞", "取消点赞",
		// 排序切换与发表区
		"最热", "最新", "发送评论", "评论内容",
	} {
		if !tester.HasText(want) {
			t.Errorf("评论页缺少 %q；当前帧文本：%v", want, tester.Texts())
		}
	}

	// 落点：昵称在左、点赞靠右（浮窗宽 400）。
	nick := mustFind(t, tester, "hello")
	like := mustFind(t, tester, "175")
	if nick.X > 200 {
		t.Errorf("昵称应靠左，实测 x=%.0f", nick.X)
	}
	if like.X < 250 {
		t.Errorf("点赞应靠右，实测 x=%.0f（浮窗宽 400）", like.X)
	}
	if like.Y < nick.Y {
		t.Errorf("点赞应在昵称下方：昵称 y=%.0f，点赞 y=%.0f", nick.Y, like.Y)
	}
}

// 空态与错误态不能把浮窗留成一块白板。
func TestCommentPanelEmptyAndErrorStates(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "我喜欢")
	p.loaded = true
	tester := ui.NewTester(p.view, 400, 620)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("还没有评论") {
		t.Errorf("空态应提示还没有评论；当前帧文本：%v", tester.Texts())
	}

	p.err = "连接被拒绝"
	p.rev.Update(func(n int) int { return n + 1 })
	tester.Frame()
	if !tester.HasText("评论加载失败：连接被拒绝") {
		t.Errorf("错误态应提示加载失败；当前帧文本：%v", tester.Texts())
	}
}

// 没有窗口（测试环境）时打开评论必须安静地什么都不做，不能 panic。
func TestOpenCommentsWithoutWindowIsNoop(t *testing.T) {
	app := commentPanelApp(t)
	app.openComments(player.Song{Mid: "m1", SongID: 228908}, "每日 30 首")
	if app.commentWin != nil {
		t.Error("没有主窗口时不该建浮窗")
	}
}

// 排序切换要重拉第一页；翻页只在列表尾部附近自动触发。
func TestCommentPanelSortAndPaging(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.loaded = true
	p.hasMore = true
	p.comments = []backend.Comment{{CmID: "1!a", Nick: "hello", Content: "好听"}}
	p.items.Set(p.comments)

	tester := ui.NewTester(p.view, 400, 620)
	defer tester.Close()
	tester.Frame()
	if !p.more.Peek() {
		t.Error("列表没填满视口时应自动翻下一页")
	}

	// 换排序：回到第一页重新拉。
	p.more.Set(false)
	p.setSort(commentSortNew)
	if p.sort != commentSortNew || !p.loading || p.page != 1 {
		t.Errorf("换排序后应重拉第一页：sort=%v loading=%v page=%d", p.sort, p.loading, p.page)
	}
}

// 追加一页评论只挂新行：正文的 DynamicOn 由数据修订号决定，列表用
// ui.For 按键保留已有行；图片信号同样只重绘图片，不重做列表。
func TestCommentPanelAppendsWithoutRemakingTheList(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.loaded = true
	p.comments = []backend.Comment{{CmID: "1!a", Nick: "甲", Content: "第一条"}}
	p.items.Set(p.comments)

	tester := ui.NewTester(p.view, 400, 620)
	defer tester.Close()
	tester.Frame()
	if !tester.HasText("第一条") {
		t.Fatalf("首屏缺少评论；当前文本：%v", tester.Texts())
	}

	for _, step := range []struct {
		name string
		run  func()
		seen string
	}{
		{"追加评论", func() {
			p.comments = append(p.comments, backend.Comment{CmID: "1!b", Nick: "乙", Content: "第二条"})
			p.items.Set(p.comments)
		}, "第二条"},
		{"图片到达", func() {
			app.coverSig.Update(func(n int) int { return n + 1 })
		}, ""},
	} {
		n := len(tester.Remakes())
		step.run()
		tester.Frame()
		for _, r := range tester.Remakes()[n:] {
			if r.Remade() {
				t.Errorf("%s不应重做正文：%s 重做 %d 个节点（%v）", step.name, r.At, r.Made, r.Cause)
			}
		}
		if step.seen != "" && !tester.HasText(step.seen) {
			t.Errorf("%s后缺少 %q；当前文本：%v", step.name, step.seen, tester.Texts())
		}
	}
}

// 顶层评论下面先摆上游附带的回复预览；回复多时给「共 N 条回复」入口，
// 回复指向别人的还要显示「回复 @昵称」。
func TestCommentPanelShowsReplyPreviews(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.loaded = true
	p.comments = []backend.Comment{
		{
			CmID: "1!a", Nick: "甲", Content: "顶层评论", ReplyCnt: 15,
			SubComments: []backend.Comment{{CmID: "1!r0", Nick: "乙", Content: "预览回复"}},
		},
		{
			CmID: "1!b", Nick: "丙", Content: "另一条", ReplyCnt: 1,
			SubComments: []backend.Comment{{
				CmID: "1!r1", Nick: "丁", Content: "唯一回复",
				RepliedComments: []backend.Comment{{CmID: "1!x", Nick: "戊"}},
			}},
		},
	}
	p.items.Set(p.comments)

	tester := ui.NewTester(p.view, 400, 900)
	defer tester.Close()
	tester.Frame()

	for _, want := range []string{"顶层评论", "预览回复", "共 15 条回复", "另一条", "唯一回复", "回复 @戊"} {
		if !tester.HasText(want) {
			t.Errorf("回复预览缺少 %q；当前帧文本：%v", want, tester.Texts())
		}
	}
	// 只有一条回复且已经在预览里时，不再多一个展开入口。
	if tester.HasText("共 1 条回复") {
		t.Error("预览已覆盖全部回复时不该再显示展开入口")
	}

	// 预览回复排在父评论下方，并缩进一级。
	parent := mustFind(t, tester, "顶层评论")
	preview := mustFind(t, tester, "预览回复")
	if preview.Y <= parent.Y {
		t.Errorf("回复应在父评论下方：父 y=%.0f，回复 y=%.0f", parent.Y, preview.Y)
	}
	if preview.X <= parent.X {
		t.Errorf("回复应缩进：父 x=%.0f，回复 x=%.0f", parent.X, preview.X)
	}
}

// 展开后换成完整回复列表，并给「加载更多 / 收起」入口。
func TestCommentPanelExpandedReplies(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.loaded = true
	p.comments = []backend.Comment{{
		CmID: "1!a", Nick: "甲", Content: "顶层评论", ReplyCnt: 2,
		SubComments: []backend.Comment{{CmID: "1!r0", Nick: "乙", Content: "预览回复"}},
	}}
	p.items.Set(p.comments)

	th := p.thread("1!a")
	th.expanded, th.loaded, th.page, th.hasMore = true, true, 1, true
	th.items = []backend.Comment{
		{CmID: "1!r0", Nick: "乙", Content: "完整回复一"},
		{CmID: "1!r1", Nick: "丁", Content: "完整回复二"},
	}
	th.touch()

	tester := ui.NewTester(p.view, 400, 900)
	defer tester.Close()
	tester.Frame()

	for _, want := range []string{"完整回复一", "完整回复二", "加载更多回复", "收起回复"} {
		if !tester.HasText(want) {
			t.Errorf("展开的回复缺少 %q；当前帧文本：%v", want, tester.Texts())
		}
	}
	if tester.HasText("预览回复") {
		t.Error("展开后应显示完整回复，不再重复预览")
	}
}

// 点「回复」后发出去的评论必须带 reply_cm_id，而不是当普通评论发。
func TestCommentSendReplyCarriesTarget(t *testing.T) {
	got := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got <- body
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"SubCode":0,"AddedCmId":"1!new"}}`))
	}))
	defer srv.Close()

	app := commentPanelApp(t)
	app.API = backend.NewClient(srv.URL)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.draft.Set("回复内容")
	p.setReply("1!root", "甲")
	p.send()

	select {
	case body := <-got:
		if body["reply_cm_id"] != "1!root" {
			t.Fatalf("回复应带 reply_cm_id：%#v", body)
		}
		if body["content"] != "回复内容" {
			t.Fatalf("content = %#v", body["content"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("没有发出评论请求")
	}
}

// 空内容不该发请求：发评论的入口在草稿为空时什么都不做。
func TestCommentSendIgnoresEmptyDraft(t *testing.T) {
	app := commentPanelApp(t)
	p := newCommentPanel(app, player.Song{Mid: "m1", Name: "稻香", SongID: 228908}, "每日 30 首")
	p.send()
	if p.sending.Peek() {
		t.Error("空草稿不应进入发送中状态")
	}
}

// 正在播放页：红心左边的评论气泡，评论数是贴在图标右上角的角标
// （超过 99 只显示 99）。
func TestNowPlayingCommentBubbleBadge(t *testing.T) {
	pl := player.New(npBackend{}, loadEngine{}, &nullPrefs{})
	pl.PlayList([]player.Song{{
		Mid: "m1", Name: "晴天", Title: "晴天", Artists: "周杰伦",
		Album: "叶惠美", AlbumMid: "al1", SongID: 228908, Interval: 269,
	}}, 0)
	app := &App{
		PL:            pl,
		API:           backend.NewClient("http://127.0.0.1:1"),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		npOpen:        ui.NewSignal(true),
		probedMid:     "m1",
		daily:         songListState{loaded: true},
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	app.rememberCommentCount(228908, 349)

	tester := ui.NewTester(app.View, testWinW, testWinH)
	defer tester.Close()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	bubble := mustFind(t, tester, "评论")
	badge := mustFind(t, tester, "评论数")
	if !tester.HasText("99") {
		t.Errorf("349 条评论的角标应显示 99；当前帧文本：%v", tester.Texts())
	}
	// 角标贴在气泡图标的右上角，而不是页面右上角。
	if badge.Center().X < bubble.Center().X || badge.Center().Y > bubble.Center().Y {
		t.Errorf("角标应在气泡右上角：气泡 %+v，角标 %+v", bubble, badge)
	}
	// 气泡在红心左边。
	heart := mustFind(t, tester, "收藏")
	if bubble.X >= heart.X {
		t.Errorf("气泡应在红心左边：气泡 x=%.0f，红心 x=%.0f", bubble.X, heart.X)
	}
}
