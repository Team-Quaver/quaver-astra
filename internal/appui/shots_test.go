package appui

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"
	"github.com/Team-Quaver/quaver-astra/internal/streaminfo"

	"github.com/egoist/mygo/ui"
)

// TestUIShots 把正在播放页与浮层离屏渲染成 PNG 定妆照，写进
// $QUAVER_SHOTS_DIR。无显示服务的环境（CI/无头容器）没有别的目视验证手段，
// 改完 UI 想看实际效果就靠它：
//
//	QUAVER_SHOTS_DIR=.workbuddy/shots go test ./internal/appui/ -run TestUIShots
//
// 未设环境变量时跳过，不拖慢常规测试。
type shotRadioBackend struct{ loggedBackend }

func (shotRadioBackend) GuessSongs(int) ([]player.Song, error) {
	return []player.Song{
		{Mid: "r1", Title: "夜に駆ける", Artists: "YOASOBI", Album: "THE BOOK"},
		{Mid: "r2", Title: "群青", Artists: "YOASOBI", Album: "THE BOOK"},
		{Mid: "r3", Title: "花に亡霊", Artists: "ヨルシカ", Album: "盗作"},
	}, nil
}

func TestUIShots(t *testing.T) {
	dir := os.Getenv("QUAVER_SHOTS_DIR")
	if dir == "" {
		t.Skip("设置 QUAVER_SHOTS_DIR 以导出 UI 定妆照")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shot := func(tester *ui.Tester, name string) {
		tester.Frame()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tester.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// 顶栏：搜索以「按钮 + 浮窗」存在，菜单按钮只留图标。
	_, searchTester := testApp(t)
	if err := searchTester.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	shot(searchTester, "topbar-search.png")

	// 设置 - 关于（产品图标在介绍文案左侧）
	about, aboutTester := testApp(t)
	about.settings.tabSig().Set(aboutTab)
	shot(aboutTester, "settings-about.png")

	// 播放历史：本机记录按最近播放排序，右侧是最近播放时间。
	_, _, historyTester := historyTestApp(t)
	historyTester.Frame()
	if err := historyTester.Click("播放历史"); err != nil {
		t.Fatal(err)
	}
	shot(historyTester, "history.png")

	// 个人中心浮窗（头像下拉：身份、权益、退出登录）。
	_, popTester, _ := profileApp(t, `{"svip":1,"svip_start":"2024-06-01","svip_end":"2027-01-01",`+
		`"identity":{"vip":1,"vip_end":"2026-10-24","huge_vip":0,"level":12}}`)
	waitText(t, popTester, "到期（还剩")
	shot(popTester, "profile-popover.png")

	// 正在播放页（歌词跟随态，默认右栏）。
	base, baseTester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	base.PL.SeekTo(2.0 / 269)
	// 整页开合是按帧时钟推进的（见 npProg）：Tester 的时钟只由 Advance 走，
	// 靠 time.Sleep 等不到动画落定。
	baseTester.Advance(450 * time.Millisecond)
	shot(baseTester, "np-lyrics.png")

	// 间奏点（AMLL 的呼吸 Count-in 倒计时指示器）：长间奏中锚定行下方三颗圆点。
	interlude, interludeTester := npTestAppLyrics(t, color.RGBA{R: 96, G: 148, B: 210, A: 255},
		"[0,2000]願い この手を伸ばすように叫んで\n[12000,2000]次のフレーズ", "[00:00.00]心有所愿 只为竭力伸出手而发出呐喊")
	interlude.PL.SetShowTranslation(true)
	interlude.PL.SeekTo(6.0 / 269)
	interludeTester.Advance(450 * time.Millisecond)
	shot(interludeTester, "np-interlude.png")

	// 整个控制条即进度条：拖拽预览时已播放底色铺满条高，时间同步预览。
	progressApp, progressTester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	progressApp.seekDragging.Store(true)
	progressApp.seekFrac = 0.42
	progressTester.Advance(450 * time.Millisecond)
	shot(progressTester, "np-progress.png")

	// 外观设置。
	appearance, appearanceTester := testApp(t)
	appearance.settings.tabSig().Set(appearanceTab)
	shot(appearanceTester, "settings-appearance.png")

	// 振假名 + 翻译辅助行。
	kanaQRC := "[0,1800]君(0,900)の(900,900)名(1800,1200)は(3000,700)\n[kana:1きみ1な1な]"
	kanaApp, kanaTester := npTestAppLyrics(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, kanaQRC, "[00:00.00]你的名字")
	kanaApp.PL.SetShowTranslation(true)
	kanaTester.Advance(450 * time.Millisecond)
	shot(kanaTester, "np-kana.png")

	// ⋮ 菜单
	_, _, tester := npMenuApp(t, testQRCXML)
	if err := tester.Click("更多操作"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(450 * time.Millisecond)
	shot(tester, "np-menu.png")

	// 音质胶囊浮窗（流信息已就位的形态）
	app2, _, tester2 := npMenuApp(t, testQRCXML)
	app2.npQInfo.seed("test://stream", &streaminfo.Info{
		Codec: "FLAC", SampleRate: 48000, BitDepth: 24, Bitrate: 1411, Channels: 2,
	})
	if err := tester2.Click("音质"); err != nil {
		t.Fatal(err)
	}
	tester2.Advance(450 * time.Millisecond)
	shot(tester2, "np-qinfo.png")

	// 正在播放页右栏的完整播放队列。
	qapp, qtester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	qapp.npQueue = true
	qapp.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", AlbumPmid: "001Qu4I30VtaFH", Interval: 299},
		{Mid: "m3", Title: "夜曲", Artists: "周杰伦", AlbumPmid: "001Qu4I30VtaFH", Interval: 227},
		{Mid: "m4", Title: "搁浅", Artists: "周杰伦", AlbumPmid: "001Qu4I30VtaFH", Interval: 261},
		{Mid: "m5", Title: "以父之名", Artists: "周杰伦", AlbumPmid: "001Qu4I30VtaFH", Interval: 342},
	})
	qtester.Advance(450 * time.Millisecond)
	shot(qtester, "np-queue.png")

	// 首页：无限电台 + 新歌 + 推荐 + AI 歌单 + 排行榜。
	homeApp := loggedApp(t)
	homeApp.Router = ui.NewRouter("/")
	homeApp.home = homeState{
		loaded: true,
		recs: []backend.SonglistSummary{
			{ID: 1, Title: "今日循环", Picurl: "", Listennum: 328000},
			{ID: 2, Title: "深夜通勤", Picurl: "", Listennum: 182000},
			{ID: 3, Title: "华语新声", Picurl: "", Listennum: 92000},
			{ID: 4, Title: "独立摇滚", Picurl: "", Listennum: 76000},
		},
		newsong: []player.Song{
			{Mid: "n1", Title: "自由的你", Artists: "G.E.M.邓紫棋"},
			{Mid: "n2", Title: "以我之见", Artists: "谭维维"},
			{Mid: "n3", Title: "醒时歌", Artists: "周传雄/希林娜依高"},
		},
		ai:       []backend.SonglistSummary{{ID: 11, Title: "AI · 雨夜 Synthwave"}, {ID: 12, Title: "AI · 清晨 Neo Soul"}},
		aiLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "精选",
			Toplists: []backend.ToplistSummary{
				{ID: 4, Title: "热歌榜", UpdateTips: "每日更新"},
				{ID: 26, Title: "新歌榜", UpdateTips: "每日更新"},
			},
		}},
		topLoaded: true,
	}
	shot(ui.NewTester(homeApp.View, 1280, 1400), "home.png")
	navTester := ui.NewTester(homeApp.View, 1280, 1400)
	navTester.MoveTo(ui.Point{X: 1263, Y: 681})
	navTester.Advance(260 * time.Millisecond)
	shot(navTester, "home-quick-nav.png")

	// 首页排行榜（巅峰榜）：四个主榜 Top5 卡片，宽屏两列。
	shotHome := featuredFixtureApp(t)
	cn := []string{"一", "二", "三", "四", "五"}
	featSongs := func(prefix string) []player.Song {
		out := make([]player.Song, 5)
		for i := range out {
			out[i] = player.Song{
				Mid: prefix + string(rune('a'+i)), Title: prefix + " 第" + cn[i] + "首",
				Artists: []string{"周杰伦", "林俊杰", "邓紫棋", "陈奕迅", "五月天"}[i], Interval: float64(200 + i*17),
			}
		}
		return out
	}
	shotHome.home.topFeat = map[string]*homeToplistFeature{
		"飙升榜":   {title: "飙升榜", id: 1, songs: featSongs("飙升"), loaded: true},
		"热歌榜":   {title: "热歌榜", id: 2, songs: featSongs("热歌"), loaded: true},
		"新歌榜":   {title: "新歌榜", id: 3, songs: featSongs("新歌"), loaded: true},
		"流行指数榜": {title: "流行指数榜", id: 4, songs: featSongs("流行"), loaded: true},
	}
	shot(ui.NewTester(shotHome.View, 1280, 1800), "home-toplists.png")

	// 排行榜详情：与歌单同一套页头/吸顶形变版式，期次下拉放在吸顶 dock 槽位。
	toplistShotSongs := listActionSongs(24)
	toplistShot := &App{
		PL:     player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:   conf.Open(t.TempDir()),
		Router: ui.NewRouter("/toplist/26"),
		Covers: NewCoverCache(),
		toplists: map[int64]*toplistState{26: {
			loaded: true, page: 1,
			info: backend.ToplistInfo{
				ID: 5, Title: "内地榜", Songnum: 300, Listennum: 12340000,
				Period: "2026_52", UpdateType: 0, UpdateTime: "2026-12-24", UpdateTips: "每周更新",
				History: backend.ToplistHistory{
					Year:      []int{2026},
					SubPeriod: [][]int{[]int{52, 51, 50, 49, 48, 47, 46, 45, 44, 43}},
				},
			},
			songs: toplistShotSongs,
		}},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	setToplistPeriodOptions(toplistShot.toplists[26], toplistShot.toplists[26].info)
	toplistShot.initSignals()
	toplistShot.PL.PlayList(toplistShotSongs, 3)
	toplistTester := ui.NewTester(toplistShot.View, testWinW, testWinH)
	toplistTester.Frame()
	toplistTester.Frame()
	shot(toplistTester, "toplist-detail.png")
	// 期次弹层展开在覆盖层 dock 里：截一张确认弹层不被吸顶覆盖层裁切/遮挡。
	if err := toplistTester.Click("选择榜单期次"); err == nil {
		toplistTester.Frame()
		shot(toplistTester, "toplist-period-open.png")
		toplistTester.Key(0, ui.KeyEscape)
		toplistTester.Frame()
	}
	// 吸顶态：期次下拉收进吸顶条右侧。
	ts := toplistShot.toplists[26]
	ts.scroll.ScrollTo(0, ts.sticky.headBottom-stickyBarHeight)
	toplistTester.Frame()
	settleSticky(t, toplistTester)
	shot(toplistTester, "toplist-detail-sticky.png")

	// 四个虚拟歌单页：正式歌单版式头部 + 歌曲列表。
	dailyApp := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		daily:         songListState{loaded: true, songs: listActionSongs(12)},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	dailyApp.initSignals()
	shot(ui.NewTester(dailyApp.View, testWinW, testWinH), "virtual-daily.png")

	likedShotApp, _, likedShotTester := likedListApp(t, listActionSongs(12))
	shot(likedShotTester, "virtual-liked.png")

	histShotApp, _, histShotTester := historyTestApp(t)
	histShotTester.Frame()
	if err := histShotTester.Click("播放历史"); err != nil {
		t.Fatal(err)
	}
	histShotTester.Advance(400 * time.Millisecond)
	shot(histShotTester, "virtual-history.png")
	_ = histShotApp

	_, _, cloudShotTester := cloudListApp(t, cloudTestItems(12))
	shot(cloudShotTester, "virtual-cloud.png")

	// 吸顶连续形变：顶部 p=0、半程 p≈0.5、完全吸顶 p=1、列表底部四张。
	stickyApp, _, stickyTester := likedListApp(t, listActionSongs(40))
	windowMode(stickyApp)
	stickyTester.Frame()
	stickyTester.Frame()
	shot(stickyTester, "sticky-0.png")
	span := stickyApp.liked.sticky.headBottom - stickyBarHeight
	stickyApp.liked.pageScroll.ScrollTo(0, span*0.5)
	stickyTester.Frame()
	stickyTester.Advance(700 * time.Millisecond)
	shot(stickyTester, "sticky-half.png")
	stickyApp.liked.pageScroll.ScrollTo(0, span)
	stickyTester.Frame()
	stickyTester.Advance(700 * time.Millisecond)
	shot(stickyTester, "sticky-full.png")
	stickyApp.liked.pageScroll.ScrollTo(0, stickyApp.liked.pageScroll.MaxY())
	stickyTester.Frame()
	stickyTester.Advance(700 * time.Millisecond)
	shot(stickyTester, "sticky-bottom.png")
	_ = likedShotApp

	// 跟手性：连续滚动（每 16ms 40px）过程中的几帧。Tester 的 ScrollState
	// 在呈现后回写，Effect 更新进度后下一帧才进场景；这里每步滚动后补画
	// 一帧，导出「当前滚动偏移对应已更新形变」的画面。
	followApp, _, followTester := likedListApp(t, listActionSongs(40))
	windowMode(followApp)
	followTester.Frame()
	followTester.Frame()
	for _, name := range []string{"follow-mid40-1.png", "follow-mid40-2.png", "follow-mid40-3.png", "follow-mid40-4.png"} {
		followTester.Scroll(ui.Point{X: 500, Y: 350}, 0, 40)
		followTester.Frame()
		shot(followTester, name)
	}

	// 歌手页（圆形头像）的吸顶形变落点。
	singerShotApp, singerShotTester, singerShotSt := singerScrollFixture(t)
	windowMode(singerShotApp)
	singerShotTester.Frame()
	singerShotSt.scroll.ScrollTo(0, singerShotSt.sticky.headBottom-stickyBarHeight)
	singerShotTester.Frame()
	singerShotTester.Advance(700 * time.Millisecond)
	shot(singerShotTester, "sticky-singer-full.png")

	// 设置页主题区：模式圆预览与浅/深变体色块。
	themeShotApp, themeShotTester := testApp(t)
	themeShotApp.settings.tabSig().Set(appearanceTab)
	shot(ui.NewTester(themeShotApp.View, 1280, 1000), "settings-theme.png")
	_ = themeShotTester

	// 播放条红心：已收藏为实心中性色（列表行与正在播放页仍是实心红）。
	heartShotApp, heartShotTester := heartsTestApp(t, "/settings")
	heartShotApp.PL.PlayList([]player.Song{{Mid: "m1", Title: "稻香", Artists: "周杰伦", Interval: 239}}, 0)
	heartShotApp.invalidate()
	shot(heartShotTester, "playerbar-heart-loved.png")

	// 猜你喜欢：无限电台主舞台。
	radioBackend := shotRadioBackend{}
	radioPlayer := player.New(radioBackend, nilEngine{}, &nullPrefs{})
	radioPlayer.StartRadio(false)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if radioPlayer.RadioActive() && radioPlayer.QueueLen() > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	radioApp := &App{
		PL:            radioPlayer,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/guess"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	radioApp.initSignals()
	shot(ui.NewTester(radioApp.View, testWinW, testWinH), "guess-radio.png")

	// 歌单页：我创建的歌单 + 我收藏的歌单。
	cov := coverApp(t)
	cov.Router = ui.NewRouter("/playlists")
	cov.favLists = favListsState{loaded: true}
	shot(ui.NewTester(cov.View, testWinW, testWinH), "playlists.png")

	// 关注的歌手页：真实纹理「照片」头像 + 底部细圆弧（悬停圆才淡入，未悬停头像完全干净）。
	favSingers := []backend.FollowedSinger{
		{Mid: "s1", Name: "周杰伦", Pic: "cover://fs1"},
		{Mid: "s2", Name: "林俊杰", Pic: "cover://fs2"},
		{Mid: "s3", Name: "陈奕迅", Pic: "cover://fs3"},
		{Mid: "s4", Name: "邓紫棋", Pic: "cover://fs4"},
		{Mid: "s5", Name: "五月天", Pic: "cover://fs5"},
		{Mid: "s6", Name: "孙燕姿", Pic: "cover://fs6"},
	}
	favMids := map[string]bool{"s1": true, "s2": false, "s3": true, "s4": false, "s5": true, "s6": false}
	newFollowShotApp := func() (*App, *ui.Tester) {
		fa := coverApp(t)
		fa.singers = map[string]*singerState{}
		seedSinger(fa)
		fa.singers["s1"].info.Avatar = ""
		fa.singers["s1"].profile.Pic = ""
		fa.Covers.PutRaw(singerPicURL("s1", ""), photoLikeCoverPNG(t, true))
		for i := range favSingers {
			if i%2 == 0 {
				fa.Covers.PutRaw(favSingers[i].Pic, brightPhotoCoverPNG(t))
			} else {
				fa.Covers.PutRaw(favSingers[i].Pic, darkPhotoCoverPNG(t))
			}
		}
		fa.followSingers = followSingersState{loaded: true, page: 1, singers: favSingers}
		fa.followCache = singerFollowCache{loaded: true, mids: favMids}
		windowMode(fa)
		fa.Router = ui.NewRouter("/singers")
		ft := ui.NewTester(fa.View, testWinW, testWinH)
		ft.Frame()
		ft.Advance(500 * time.Millisecond)
		ft.Frame()
		return fa, ft
	}
	// 放大导出工具：最近邻整数倍放大头像底部外接区（含圆外四角边缘）检查贴合。
	zoomSave := func(name string, src image.Image, r ui.Rect, scale int) {
		dst := image.NewRGBA(image.Rect(0, 0, int(r.W)*scale, int(r.H)*scale))
		for y := 0; y < dst.Bounds().Dy(); y++ {
			for x := 0; x < dst.Bounds().Dx(); x++ {
				dst.Set(x, y, src.At(int(r.X)+x/scale, int(r.Y)+y/scale))
			}
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, dst); err != nil {
			t.Fatal(err)
		}
	}

	// 1) 未悬停：所有头像干净无弧。
	_, fsCleanTester := newFollowShotApp()
	fsCleanTester.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	fsCleanTester.Advance(250 * time.Millisecond)
	shot(fsCleanTester, "followsingers.png")

	// 2) 悬停圆内：第一张卡底部细弧淡入贴边。
	_, fsHoverTester := newFollowShotApp()
	fsCard := mustFind(t, fsHoverTester, "周杰伦")
	fsHoverTester.MoveTo(ui.Point{X: fsCard.X + fsCard.W/2, Y: fsCard.Y + fsCard.W*0.3})
	fsHoverTester.Advance(250 * time.Millisecond)
	shot(fsHoverTester, "followsingers-hover.png")
	// 细弧贴合 4x / 8x 放大图（裁底部区域并外扩 6px 圆外边缘）。
	cardCrop := ui.Rect{X: float32(int(fsCard.X)) - 6, Y: float32(int(fsCard.Y + fsCard.W*0.74)), W: float32(int(fsCard.W)) + 12, H: float32(int(fsCard.W*0.26)) + 12}
	zoomSave("arc-zoom-card-4x.png", fsHoverTester.Image(), cardCrop, 4)
	zoomSave("arc-zoom-card-8x.png", fsHoverTester.Image(), cardCrop, 8)

	// 3) 悬停圆外（方角/名字行）：第一张卡弧淡出消失、头像恢复干净。
	fsHoverTester.MoveTo(ui.Point{X: fsCard.X + 6, Y: fsCard.Y + 6})
	fsHoverTester.Advance(250 * time.Millisecond)
	shot(fsHoverTester, "followsingers-hover-outside.png")

	// 亮/暗纹理照片封面 × 已关注/未关注 四种组合全图 + 4x/8x 底部放大图（半透明强调色 vs 深色）。
	comboSingers := []backend.FollowedSinger{
		{Mid: "cb1", Name: "亮封已关注", Pic: "cover://cb1"},
		{Mid: "cb2", Name: "亮封未关注", Pic: "cover://cb2"},
		{Mid: "cd3", Name: "暗封已关注", Pic: "cover://cd3"},
		{Mid: "cd4", Name: "暗封未关注", Pic: "cover://cd4"},
	}
	comboCovers := map[string][]byte{}
	for _, g := range comboSingers {
		switch g.Mid {
		case "cb1", "cb2":
			comboCovers[g.Pic] = brightPhotoCoverPNG(t)
		default:
			comboCovers[g.Pic] = darkPhotoCoverPNG(t)
		}
	}
	newComboTester := func() *ui.Tester {
		ca := coverApp(t)
		ca.followSingers = followSingersState{loaded: true, page: 1, singers: comboSingers}
		ca.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"cb1": true, "cb2": false, "cd3": true, "cd4": false}}
		for u, raw := range comboCovers {
			ca.Covers.PutRaw(u, raw)
		}
		windowMode(ca)
		ca.Router = ui.NewRouter("/singers")
		ct := ui.NewTester(ca.View, testWinW, testWinH)
		ct.Frame()
		ct.Advance(500 * time.Millisecond)
		ct.Frame()
		return ct
	}
	for _, c := range []struct {
		key, label string
	}{
		{"bright-followed", "亮封已关注"},
		{"bright-unfollowed", "亮封未关注"},
		{"dark-followed", "暗封已关注"},
		{"dark-unfollowed", "暗封未关注"},
	} {
		ct := newComboTester()
		cardR := mustFind(t, ct, c.label)
		ct.MoveTo(ui.Point{X: cardR.X + cardR.W/2, Y: cardR.Y + cardR.W*0.3})
		ct.Advance(250 * time.Millisecond)
		shot(ct, "arc-"+c.key+".png")
		crop := ui.Rect{X: float32(int(cardR.X)) - 6, Y: float32(int(cardR.Y + cardR.W*0.74)), W: float32(int(cardR.W)) + 12, H: float32(int(cardR.W*0.26)) + 12}
		zoomSave("arc-zoom-"+c.key+"-4x.png", ct.Image(), crop, 4)
		zoomSave("arc-zoom-"+c.key+"-8x.png", ct.Image(), crop, 8)
	}

	// 4) 歌手页悬停：覆盖层 168 头像底部细弧贴边出现（已关注强调色弧白 −）；另出未悬停干净对照。
	sfa2, sft2 := newFollowShotApp()
	sfa2.followCache.mids["s1"] = true
	sfa2.Router.Push("/singer/s1?name=周杰伦")
	sft2.Frame()
	sft2.Advance(500 * time.Millisecond)
	sft2.Frame()
	sft2.MoveTo(ui.Point{X: testWinW - 5, Y: testWinH - 5})
	sft2.Advance(250 * time.Millisecond)
	shot(sft2, "singer-arc-clean.png")

	sav, svt := newFollowShotApp()
	sav.followCache.mids["s1"] = true
	sav.Router.Push("/singer/s1?name=周杰伦")
	svt.Frame()
	svt.Advance(500 * time.Millisecond)
	svt.Frame()
	savAvatar := mustFind(t, svt, "歌手头像")
	svt.MoveTo(ui.Point{X: savAvatar.Center().X, Y: savAvatar.Y + 45})
	svt.Advance(250 * time.Millisecond)
	shot(svt, "singer-arc-hover.png")
	singerCrop := ui.Rect{X: float32(int(savAvatar.X)) - 6, Y: float32(int(savAvatar.Y + savAvatar.H*0.74)), W: float32(int(savAvatar.W)) + 12, H: float32(int(savAvatar.H*0.26)) + 12}
	zoomSave("arc-zoom-singer-4x.png", svt.Image(), singerCrop, 4)
	zoomSave("arc-zoom-singer-8x.png", svt.Image(), singerCrop, 8)

	// 歌手页取消关注确认框沿用同一全局弹窗。
	sav.followCache.mids["s1"] = true
	sav.invalidate()
	unfollowSt := sav.unfollowDialogState()
	unfollowSt.target = backend.FollowedSinger{Mid: "s1", Name: "周杰伦"}
	unfollowSt.open.Set(true)
	svt.Frame()
	shot(svt, "singer-unfollow-dialog.png")

	// 设置 - 快捷键：一格处于录制态，绑定态与录制态同框
	hk, _, _ := hotkeyApp(t)
	hk.settings.tabSig().Set(hotkeysTab)
	hk.syncHotkeys()
	hkTester := ui.NewTester(hk.View, 1280, 900)
	hkTester.Frame()
	time.Sleep(500 * time.Millisecond)
	hk.hotkeys.record = &hotkeyTarget{scope: scopeLocal, action: hkNext}
	shot(hkTester, "settings-hotkeys.png")

	// 设置 - 快捷键（问题态）：同键冲突 + 注册被拒，看提示会不会把表格挤歪
	hk2, reg2, _ := hotkeyApp(t)
	hk2.settings.tabSig().Set(hotkeysTab)
	hk2.Conf.Set(hotkeyConfKey(scopeGlobal, "PlayPause"), "Ctrl+Alt+P")
	hk2.Conf.Set(hotkeyConfKey(scopeLocal, "PlayPause"), "Ctrl+Alt+P")
	reg2.fail["Ctrl+Alt+P"] = errors.New("mygo: Ctrl+Alt+P is already a global shortcut of another app")
	hk2.syncHotkeys()
	hk2Tester := ui.NewTester(hk2.View, 1280, 900)
	hk2Tester.Frame()
	time.Sleep(500 * time.Millisecond)
	shot(hk2Tester, "settings-hotkeys-notes.png")

	// 设置 - 播放：本地音乐缓存面板（开关、上限、缓存位置）。后端用真的内嵌
	// 服务，位置行显示的是实际生效目录，而不是测试桩里的假路径。
	cacheSrv, err := backend.Start(t.TempDir(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cacheSrv.Shutdown)
	cacheShots := localCacheAppAt(t, cacheSrv.BaseURL())
	cacheShots.settings.tabSig().Set(playbackTab)
	cacheShots.Conf.Set(localCacheKey, true)
	cacheTester := ui.NewTester(cacheShots.View, 1280, 1400)
	cacheTester.Frame()
	for i := 0; i < 60 && !cacheTester.HasText("缓存位置"); i++ {
		cacheTester.Scroll(ui.Point{X: 640, Y: 700}, 0, 240)
		cacheTester.Frame()
	}
	shot(cacheTester, "settings-cache-dir.png")
}
