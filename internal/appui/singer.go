package appui

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 歌手页与专辑页（对齐主项目 views.ts 的 singerView / albumView）：
//
//	歌手页 = 信息头 + 分类标签（热歌 / 新歌 / 专辑）；三块内容进页一次拉齐，
//	标签只决定显示哪一块，切换不重新请求、不重置滚动位置。
//	专辑页 = 信息头 + 歌曲列表，是歌手页「专辑」标签卡的落点。

// joinParts 用 " · " 连接非空元信息片段。
func joinParts(parts ...string) string {
	out := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if out != "" {
			out += " · "
		}
		out += p
	}
	return out
}

// singerPicURL 歌手立绘：上游 pic 优先（http: 升级为 https:，同主项目 upPic），
// 没有立绘时兜底 T001R 头像地址（专辑封面走 T002R，两套前缀不能混）。
func singerPicURL(mid, pic string) string {
	pic = strings.TrimSpace(pic)
	if strings.HasPrefix(pic, "http:") {
		pic = "https:" + strings.TrimPrefix(pic, "http:")
	}
	if pic != "" {
		return pic
	}
	if mid == "" {
		return ""
	}
	return "https://y.gtimg.cn/music/photo_new/T001R300x300M000" + mid + ".jpg"
}

// ===== 歌手页 =====

func (st *singerState) tabSig() *ui.Signal[int] {
	if st.tab == nil {
		st.tab = ui.NewSignal(0)
	}
	return st.tab
}

type singerState struct {
	loaded   bool
	loading  bool
	err      string
	name     string // URL 带来的占位名（info/desc 就绪前显示）
	info     backend.SingerBase
	profile  backend.SingerProfile
	hot      []player.Song
	hotTotal int64 // 热歌总数（接口给的总量，比拉到的 50 条大）
	news     []player.Song
	albums   []backend.SingerAlbum
	albumN   int64
	tab      *ui.Signal[int] // 0 热歌 1 新歌 2 专辑
	expand   bool
	scroll   *ui.ScrollState // 跨重建保留滚动位置（标签切换、展开收起、后台回填）
	// sticky 是头像/标签→吸顶条的连续形变状态（见 stickybar.go）。
	sticky stickyMorph
	// arcHover 覆盖层头像圆当前是否悬停（普通字段，cov OnHover 写），给弧点击 HitTest 门控。
	arcHover bool

	hotList songListState
	newList songListState
}

// singerStateAt 取（或建）歌手页状态；每 mid 一份，往返保留数据。
func (a *App) singerStateAt(mid, name string) *singerState {
	if a.singers == nil {
		a.singers = map[string]*singerState{}
	}
	return getOrCreatePage(a.singers, &a.singerRec, mid, func() *singerState {
		return &singerState{name: name}
	})
}

// displayName 真名优先：info → desc → URL 占位名。
func (st *singerState) displayName() string {
	switch {
	case st.info.Name != "":
		return st.info.Name
	case st.profile.Name != "":
		return st.profile.Name
	case st.name != "":
		return st.name
	}
	return "歌手"
}

func (a *App) singerView(mid, name string) {
	st := a.singerStateAt(mid, name)
	a.ensureSinger(st, mid)
	if a.PL.LoggedIn() {
		a.ensureFollowCache()
	}
	sc := scrollState(&st.scroll)

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		var topEl ui.Element
		if st.err == "" && st.loaded {
			headURL := func() string {
				pic := st.info.Avatar
				if pic == "" {
					pic = st.profile.Pic
				}
				return singerPicURL(mid, pic)
			}
			a.stickyMorphLayer(&st.sticky, sc, st.displayName(), func() ui.Element {
				box := ui.Box().Style(style.Width(stickyCoverSize), style.Height(stickyCoverSize), style.NoShrink(true), style.Radius(stickyCoverSize/2), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center))
				box.Children(func() {
					ui.Icon(Icons["user"]).Style(style.FontSize(fz(56)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					if url := headURL(); url != "" {
						a.coverImage(url)
					}
					if a.PL.LoggedIn() {
						// 细圆弧画在覆盖层头像里随头像形变，悬停圆内才淡入；
						// 吸顶缩成小头像时弧随 p 整体淡出并关掉点击。
						arcSlot := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill))
						arcSlot.Style(ui.LiveOpacity(func() float32 {
							k := 1 - a.stickyLive(&st.sticky)*4
							if k < 0 {
								return 0
							}
							if k > 1 {
								return 1
							}
							return k
						}))
						arcSlot.Children(func() {
							a.singerAvatarArc(backend.FollowedSinger{Mid: mid, Name: st.displayName(), Pic: headURL()}, func() bool {
								// 未悬停弧透明时绝不能吃点击；吸顶缩成小头像后弧淡出也关掉点击。
								return st.arcHover && st.sticky.p < 0.2
							})
						})
					}
				})
				return box
			}, "歌手头像", stickyAvatarOpts{
				interactive: a.PL.LoggedIn(),
				onHover:     func(in bool) { st.arcHover = in },
			})
		}
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24)).TrackScroll(sc)
		sv.Children(func() {
			if st.err != "" {
				st.sticky = stickyMorph{}
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(48)).Children(func() {
					ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
					plainBtn("重试", func() {
						st.loaded, st.loading, st.err = false, false, ""
						a.invalidate()
					})
				})
				return
			}
			if !st.loaded {
				st.sticky = stickyMorph{}
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
				return
			}

			// 歌手页的右键菜单带「评论」，浮窗顶部的播放来源也从这里取。
			st.hotList.source = pageSource("歌手", st.displayName())
			st.newList.source = st.hotList.source

			// 头像 + 标签一起滚出后，只剩歌曲列表时吸顶展示小头像 + 名称；
			// 头像/标题画在固定覆盖层里连续形变，这里留占位、标签随进度淡出。
			topEl = ui.Column().Style(style.Width(style.Fill), style.Gap(16))
			topEl.Children(func() {
				a.singerHead(st, mid, &st.sticky)
				tabs := ui.Tabs(st.tabSig(), "热歌", "新歌", "专辑")
				tabs.Style(a.stickyFade(&st.sticky))
			})
			ui.Box().Style(style.Width(style.Fill), style.Height(16))

			// 内容区必须用局部 ui.Dynamic 订阅当前标签：本页经 Router.View 的
			// Untrack 边界构建（newRouteView 里 r.track() 后 Untrack(v.update)），
			// 深层 switch 读 tab 不会被根 ui.Dynamic 追踪，点标签只写信号、内容不
			// 重建；真实窗口空闲不逐帧重绘，问题被 Tester 每帧 Frame 强制整树重建
			// 掩盖。这里只让 tab.Get() 决定重建哪一块，面板内部用 Untrack 构建，
			// 避免行内播放/封面等高频读取把整个面板拖进本次重建（同 ui.TabPanels）。
			ui.Dynamic(func() {
				tab := st.tabSig().Get()
				ui.Untrack(func() struct{} {
					switch tab {
					case 1:
						st.newList.songs = st.news
						a.singerSongPanel(st.news, &st.newList, "暂无新歌", func(i int) {
							a.playFrom(st.news, i, st.newList.source)
						})
					case 2:
						a.singerAlbumPanel(st, mid)
					default:
						st.hotList.songs = st.hot
						a.singerSongPanel(st.hot, &st.hotList, "没有取到热门歌曲", func(i int) {
							a.playFrom(st.hot, i, st.hotList.source)
						})
					}
					return struct{}{}
				})
			})
		})
		a.measureStickyHead(topEl, sv, sc, &st.sticky)
	})
}

// singerHead 信息头：圆形立绘 + 名称/元信息/简介 + 行动区（与歌单页同一套骨架，
// 主项目 mountHead 的歌手版：artRound）。头像与标题画在 stickyMorphLayer
// 里，这里留同尺寸占位；meta/简介/按钮随展开进度淡出。
func (a *App) singerHead(st *singerState, mid string, m *stickyMorph) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Start)).Children(func() {
		// 头部几何回到加关注功能之前：滚动内容里只有原 168×168 占位盒，头像下方无任何按钮/预留行；
		// 关注蒙版直接画在覆盖层头像盒里（见 singerView 的 cover 回调）。
		stickyCoverSlot()
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() {
			stickyTitleSlot()
			metaCol := ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Style(a.stickyFade(m))
			metaCol.Children(func() {
				meta := joinParts(
					st.metaForeign(),
					st.profile.Area,
					st.profile.Birthday,
					metaCount("歌曲", st.songTotal()),
					metaCount("专辑", st.albumN),
				)
				ui.Text(meta).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))

				if st.profile.Desc != "" {
					lines := 2
					toggle := "展开"
					if st.expand {
						lines = 0
						toggle = "收起"
					}
					body := ui.Text(st.profile.Desc).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
					if lines > 0 {
						body = body.Style(style.MaxLines(lines), style.Ellipsis("…"))
					}
					linkButton(toggle, func() {
						st.expand = !st.expand
						a.invalidate()
					})
				}

				ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
					if len(st.hot) > 0 {
						primaryBtn("播放热歌", func() { a.playFrom(st.hot, 0, st.hotList.source) })
					}
					if len(st.news) > 0 {
						plainBtn("播放新歌", func() { a.playFrom(st.news, 0, st.newList.source) })
					}
				})
			})
		})
	})
}

// metaForeign 外文名只在与展示名不同时才进元信息。
func (st *singerState) metaForeign() string {
	if st.profile.ForeignName != "" && st.profile.ForeignName != st.displayName() {
		return st.profile.ForeignName
	}
	return ""
}

func (st *singerState) songTotal() int64 {
	if n := st.hotTotal; n > 0 {
		return n
	}
	return int64(len(st.hot))
}

// metaCount 形如「歌曲 128」的计数片段（0 计数不显示）。
func metaCount(label string, n int64) string {
	if n <= 0 {
		return ""
	}
	return label + " " + strconv.FormatInt(n, 10)
}

// singerSongPanel 歌曲面板（整页滚动，行数固定 50/30 无需虚拟化）。
func (a *App) singerSongPanel(songs []player.Song, st *songListState, empty string, play func(i int)) {
	if len(songs) == 0 {
		ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
		return
	}
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		for i := range songs {
			a.songRow(st, i, play)
		}
	})
}

func (a *App) singerAlbumPanel(st *singerState, mid string) {
	if len(st.albums) == 0 {
		ui.Text("暂无专辑").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text("共 "+strconv.FormatInt(st.albumN, 10)+" 张").Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
	})
	responsiveGrid(albumCardMinW, albumGridGapX, playlistGridGapY, func() {
		for i := range st.albums {
			a.albumCard(st.albums[i])
		}
	})
}

// 歌手页专辑网格的轨道参数：与搜索专辑卡同一基准（最小 150、列距 16），
// 行距沿用全站卡片网格统一的 playlistGridGapY。
const (
	albumCardMinW = 150
	albumGridGapX = 16
)

// albumCard 专辑卡（最小 150 宽，卡面同 searchAlbumCard；落点是专辑页）。
// 卡宽由歌手专辑网格的 auto-fill 轨道在布局期决定，封面 1:1 跟随轨道宽，
// 因此缩放窗口只重排不重建。标题必须单行省略：两行标题会把同排卡片撑高，
// 垂直对齐后封面就高低不齐。
func (a *App) albumCard(al backend.SingerAlbum) {
	card := ui.Column().Style(style.NoShrink(true), style.Gap(6))
	card.Children(func() {
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(10), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			})
			if url := coverURL(al.Pmid, al.Mid, 300); url != "" {
				a.coverImage(url)
			}
		})
		ui.Text(al.Name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"), style.LineHeight(1.35))
		ui.Text(joinParts(al.AlbumType, al.TimePublic)).
			Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
	card.OnClick(func() {
		a.Router.Push("/album/" + al.Mid + "?name=" + url.QueryEscape(al.Name))
	})
}

// singerAlbumPageSize 是歌手专辑接口的单页大小。专辑总数没有可靠上限，
// 必须按页拉完；只取第一页会让后发行的专辑（例如周杰伦《太阳之子》）漏出
// 歌手页的「专辑」标签。
const singerAlbumPageSize = 30

type singerAlbumPageFunc func(page, num int) (backend.SingerAlbums, error)

// fetchAllSingerAlbums 按页拉取完整歌手专辑列表。优先用响应 total 判断终点，
// total 缺失时继续请求，遇到空页或不再增加新专辑的页面即停止。
// 后续分页失败时保留已经取到的专辑，避免网络抖动把整个「专辑」标签清空。
// 返回前统一按发行日期倒序重排：上游分页顺序并不是发行时间顺序，主项目
// albumCardsHtml 也是在拉全分页后再排序。
func fetchAllSingerAlbums(fetch singerAlbumPageFunc, pageSize int) (out backend.SingerAlbums, err error) {
	defer func() { sortSingerAlbumsNewestFirst(out.AlbumList) }()
	if pageSize <= 0 {
		pageSize = singerAlbumPageSize
	}
	first, err := fetch(1, pageSize)
	if err != nil {
		return first, err
	}

	out = first
	out.AlbumList = append([]backend.SingerAlbum(nil), first.AlbumList...)
	seen := make(map[string]struct{}, len(out.AlbumList))
	for _, album := range out.AlbumList {
		seen[singerAlbumKey(album)] = struct{}{}
	}
	if out.Total <= 0 {
		out.Total = first.Total
	}

	for page := 2; ; page++ {
		if out.Total > 0 && int64(len(out.AlbumList)) >= out.Total {
			break
		}
		next, err := fetch(page, pageSize)
		if err != nil {
			return out, err
		}
		before := len(out.AlbumList)
		for _, album := range next.AlbumList {
			key := singerAlbumKey(album)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out.AlbumList = append(out.AlbumList, album)
		}
		if out.Total <= 0 {
			out.Total = next.Total
		}
		if len(next.AlbumList) == 0 || len(out.AlbumList) == before || len(next.AlbumList) < pageSize {
			break
		}
	}
	return out, nil
}

// sortSingerAlbumsNewestFirst 按发行日期从新到旧归一化专辑顺序。
// 没有可解析日期的条目保持原有相对顺序并沉到最后，避免脏数据扰乱整排。
func sortSingerAlbumsNewestFirst(albums []backend.SingerAlbum) {
	if len(albums) < 2 {
		return
	}
	type rankedAlbum struct {
		album backend.SingerAlbum
		at    int64
		known bool
	}
	ranked := make([]rankedAlbum, len(albums))
	for i := range albums {
		ranked[i].album = albums[i]
		if t, ok := singerAlbumReleaseTime(albums[i].TimePublic); ok {
			ranked[i].at, ranked[i].known = t.Unix(), true
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].known != ranked[j].known {
			return ranked[i].known
		}
		if !ranked[i].known {
			return false
		}
		return ranked[i].at > ranked[j].at
	})
	for i := range ranked {
		albums[i] = ranked[i].album
	}
}

// singerAlbumReleaseTime 解析接口的 time_public（通常为 2006-01-02，
// 也兼容带时分秒的写法）。解析失败时交由调用方把该条目排到最后。
func singerAlbumReleaseTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if len(s) > len("2006-01-02") {
		s = s[:len("2006-01-02")]
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// singerAlbumKey 跨页去重。mid 是稳定标识；极少数条目缺 mid 时退化为专辑
// 展示属性，既能识别重复页，也不会把同名的不同版本误合并。
func singerAlbumKey(album backend.SingerAlbum) string {
	if album.Mid != "" {
		return "mid:" + album.Mid
	}
	return strings.Join([]string{"brief", album.Pmid, album.Name, album.TranName, album.AlbumType, album.TimePublic, album.SingerName}, "\x00")
}

// ensureSinger 五路并拉（info / desc / 热歌 / 新歌 / 专辑）：简介与专辑失败
// 不阻塞主内容，热歌是页面主体，拉不到才算整页失败。
func (a *App) ensureSinger(st *singerState, mid string) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	go func() {
		var (
			info    backend.SingerBase
			profile backend.SingerProfile
			hot     backend.SingerSongs
			news    backend.SingerSongs
			albums  backend.SingerAlbums
			hotErr  error
		)
		var wg sync.WaitGroup
		wg.Add(5)
		go func() { defer wg.Done(); a.withAPILimit(func() { info, _ = a.API.SingerInfo(mid) }) }()
		go func() { defer wg.Done(); a.withAPILimit(func() { profile, _ = a.API.SingerDesc(mid) }) }()
		go func() { defer wg.Done(); a.withAPILimit(func() { hot, hotErr = a.API.SingerSongs(mid, 1, 50, 1) }) }()
		go func() { defer wg.Done(); a.withAPILimit(func() { news, _ = a.API.SingerSongs(mid, 1, 30, 2) }) }()
		go func() {
			defer wg.Done()
			albums, _ = fetchAllSingerAlbums(func(page, num int) (backend.SingerAlbums, error) {
				var result backend.SingerAlbums
				var err error
				a.withAPILimit(func() { result, err = a.API.SingerAlbums(mid, page, num) })
				return result, err
			}, singerAlbumPageSize)
		}()
		wg.Wait()
		a.update(func() {
			st.loading = false
			st.loaded = true
			if hotErr != nil {
				st.err = hotErr.Error()
				return
			}
			st.info = info
			st.profile = profile
			st.hot = toPlayerSongs(hot.SongList)
			st.hotTotal = hot.TotalNum
			// 最新发布与热门同列风格：去掉与热门完全重合的条目
			//（order=2 是按发行时间倒序，头部往往就是热门歌）。
			seen := map[string]bool{}
			for _, s := range st.hot {
				seen[s.Mid] = true
			}
			st.news = st.news[:0]
			for _, s := range toPlayerSongs(news.SongList) {
				if !seen[s.Mid] {
					st.news = append(st.news, s)
				}
			}
			st.albums = albums.AlbumList
			st.albumN = albums.Total
			if st.albumN <= 0 {
				st.albumN = int64(len(st.albums))
			}
		})
	}()
}

// ===== 专辑页 =====

type albumState struct {
	loaded      bool
	loading     bool
	err         string
	name        string // URL 占位名
	info        backend.AlbumInfo
	singers     []backend.AlbumSinger
	songs       []player.Song
	total       int64
	page        int
	hasMore     bool
	expand      bool
	loadingMore bool
	list        songListState
	scroll      *ui.ScrollState
}

func (a *App) albumStateAt(mid, name string) *albumState {
	if a.albums == nil {
		a.albums = map[string]*albumState{}
	}
	return getOrCreatePage(a.albums, &a.albumRec, mid, func() *albumState {
		return &albumState{name: name}
	})
}

func (st *albumState) displayName() string {
	if st.info.Name != "" {
		return st.info.Name
	}
	if st.name != "" {
		return st.name
	}
	return "专辑"
}

// artistName 专辑归属歌手：detail 的 singer 字符串 → singers 列表 → 首曲歌手。
func (st *albumState) artistName() string {
	if s := strings.TrimSpace(st.info.Singer); s != "" {
		return s
	}
	if len(st.singers) > 0 {
		names := make([]string, 0, len(st.singers))
		for _, g := range st.singers {
			if g.Name != "" {
				names = append(names, g.Name)
			}
		}
		return strings.Join(names, "/")
	}
	if len(st.songs) > 0 {
		return st.songs[0].Artists
	}
	return ""
}

func (a *App) albumView(mid, name string) {
	st := a.albumStateAt(mid, name)
	a.ensureAlbum(st, mid)
	// 专辑页信息头已经有专辑封面，歌曲行再重复同一张封面只会显得冗杂。
	st.list.hideCover = true

	a.pageEnter(ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(16)).TrackScroll(scrollState(&st.scroll))).Children(func() {
		if st.err != "" {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(48)).Children(func() {
				ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				plainBtn("重试", func() {
					st.loaded, st.loading, st.err = false, false, ""
					a.invalidate()
				})
			})
			return
		}
		if !st.loaded {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			return
		}

		// 专辑页的右键菜单带「评论」，浮窗顶部的播放来源也从这里取。
		st.list.source = pageSource("专辑", st.displayName())

		// 信息头（同歌单页骨架）
		ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(168), style.Height(168)).Style(style.NoShrink(true), style.Radius(14), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Label("专辑封面").Children(func() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(48)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				if url := coverURL(st.info.Pmid, mid, 300); url != "" {
					a.coverImage(url)
				}
			})
			ui.Column().Style(style.Grow(1), style.Gap(8)).Children(func() {
				ui.Text(st.displayName()).Style(style.FontSize(fz(26)), style.FontWeight(800), style.MaxLines(2), style.Ellipsis("…"))
				ui.Text(joinParts(
					st.artistName(),
					st.info.TimePublic,
					metaCount("歌曲", st.songTotal()),
					st.info.AlbumType,
				)).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				if st.info.Desc != "" {
					lines := 2
					toggle := "展开"
					if st.expand {
						lines = 0
						toggle = "收起"
					}
					body := ui.Text(st.info.Desc).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
					if lines > 0 {
						body = body.Style(style.MaxLines(lines), style.Ellipsis("…"))
					}
					linkButton(toggle, func() {
						st.expand = !st.expand
						a.invalidate()
					})
				}
				ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
					if len(st.songs) > 0 {
						primaryBtn("播放全部", func() { a.playFrom(st.songs, 0, st.list.source) })
					}
				})
			})
		})

		// 歌曲行：整页滚动，虚拟列表按视口只建可见行，触底翻页由 songList
		// 统一驱动（不再在视图体里直接读 ScrollState 决定是否起请求）。
		st.list.songs = st.songs
		st.list.hasMore = st.hasMore
		st.list.loading = st.loading
		a.songList(&st.list, func(page int) {
			st.loadingMore = true
			st.page = page
			go a.loadAlbumPage(st, mid, page)
		}, func(i int) { a.playFrom(st.songs, i, st.list.source) })
		if st.loadingMore {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
		}
	})
}

func (st *albumState) songTotal() int64 {
	if n := st.total; n > 0 {
		return n
	}
	return int64(len(st.songs))
}

func (a *App) ensureAlbum(st *albumState, mid string) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.page = 1
	go func() {
		var (
			detail backend.AlbumDetail
			songs  backend.AlbumSongs
			dErr   error
			sErr   error
		)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); a.withAPILimit(func() { detail, dErr = a.API.AlbumDetail(mid) }) }()
		go func() { defer wg.Done(); a.withAPILimit(func() { songs, sErr = a.API.AlbumSongs(mid, 1, 100) }) }()
		wg.Wait()
		a.update(func() {
			st.loading = false
			st.loaded = true
			// 歌曲是页面主体；详情失败只影响头部（名称回退 URL 占位名）。
			if sErr != nil {
				st.err = sErr.Error()
				return
			}
			_ = dErr
			st.info = detail.Album
			st.singers = detail.Singers
			st.songs = toPlayerSongs(songs.SongList)
			st.total = songs.TotalNum
			st.hasMore = int64(len(st.songs)) < st.total
			st.list.songs = st.songs
			st.list.hasMore = st.hasMore
			st.list.fetching = false
		})
	}()
}

func (a *App) loadAlbumPage(st *albumState, mid string, page int) {
	go func() {
		var d backend.AlbumSongs
		var err error
		a.withAPILimit(func() { d, err = a.API.AlbumSongs(mid, page, 100) })
		a.update(func() {
			st.loadingMore = false
			st.list.fetching = false
			if err != nil {
				return
			}
			st.songs = append(st.songs, toPlayerSongs(d.SongList)...)
			st.hasMore = int64(len(st.songs)) < st.total
			st.list.songs = st.songs
			st.list.hasMore = st.hasMore
		})
	}()
}
