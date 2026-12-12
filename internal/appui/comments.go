package appui

import (
	"strconv"
	"strings"
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 评论：非模态浮窗。
//
// 浮窗是一个独立窗口，父窗口是主窗口：主窗口照常可点、可滚，不被挡住；
// 主窗口关掉时浮窗跟着关。浮窗有自己的帧信号，数据回来只重建浮窗自己，
// 不去推主窗口那棵每帧重建的整页树。

const (
	// commentPageSize 是评论浮窗每页拉的条数。
	commentPageSize = 20
	// commentMaxRunes 是评论内容上限（与后端一致，超了直接本地拦下）。
	commentMaxRunes = 500
	// commentLoadMargin 是离列表底部多远就提前翻下一页（DIP）。
	commentLoadMargin = 240
)

// commentSort 是评论排序：最热 / 最新。
type commentSort int

const (
	commentSortHot commentSort = iota
	commentSortNew
)

// commentBadge 是评论数角标文案：超过 99 只显示 99。
func commentBadge(n int) string {
	if n < 0 {
		n = 0
	}
	if n > 99 {
		n = 99
	}
	return strconv.Itoa(n)
}

// pageSource 拼「页面 · 名称」形式的播放来源；没有名称时只留页面名。
func pageSource(page, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return page
	}
	return page + " · " + name
}

// commentAvatarURL 归一评论头像地址：上游部分头像还是 http，统一升到 https。
func commentAvatarURL(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

// ===== 播放来源 =====

// playOrigin 记下「这首歌是从哪个页面起播的」，评论浮窗顶部的播放来源用。
// 上一首/下一首、队列、菜单插队起的播没有来源，由 playSourceLabel 兜底。
type playOrigin struct {
	mid    string
	songID int64
	source string
}

func (a *App) setPlayOrigin(s player.Song, source string) {
	a.origin = playOrigin{mid: s.Mid, songID: s.SongID, source: source}
}

// playSourceOf 返回这首歌的起播页面；不是从页面起播的返回空串。
func (a *App) playSourceOf(s player.Song) string {
	if a.origin.source == "" || a.origin.mid != s.Mid || a.origin.songID != s.SongID {
		return ""
	}
	return a.origin.source
}

// playSourceLabel 是播放来源的展示文案。
func (a *App) playSourceLabel(s player.Song) string {
	if src := a.playSourceOf(s); src != "" {
		return src
	}
	return "播放队列"
}

// ===== 评论总数（正在播放页气泡上的角标）=====

// commentCountCache 按曲目缓存评论总数。失败也记一笔：角标在重建里被反复
// 读到，不能因为一次失败就每帧重发一次请求。
type commentCountCache struct {
	mu    sync.Mutex
	n     map[int64]int
	asked map[int64]bool
}

// commentCountOf 返回已知的评论总数（未知时返回 0），并在后台拉一次。
func (a *App) commentCountOf(songID int64) int {
	if songID == 0 || a.API == nil {
		return 0
	}
	c := &a.commentCount
	c.mu.Lock()
	if c.n == nil {
		c.n = map[int64]int{}
		c.asked = map[int64]bool{}
	}
	n, known := c.n[songID]
	asked := c.asked[songID]
	c.asked[songID] = true
	c.mu.Unlock()
	if known || asked {
		return n
	}
	go func() {
		var out backend.CommentCount
		var err error
		a.withAPILimit(func() { out, err = a.API.CommentCountOf(songID) })
		a.update(func() {
			c.mu.Lock()
			if err == nil {
				c.n[songID] = out.Response.Count
			} else {
				c.n[songID] = 0
			}
			c.mu.Unlock()
		})
	}()
	return 0
}

// rememberCommentCount 让评论浮窗拉到的总数直接喂给角标，省一次请求。
func (a *App) rememberCommentCount(songID int64, n int) {
	if songID == 0 {
		return
	}
	c := &a.commentCount
	c.mu.Lock()
	if c.n == nil {
		c.n = map[int64]int{}
		c.asked = map[int64]bool{}
	}
	c.n[songID] = n
	c.asked[songID] = true
	c.mu.Unlock()
}

// ===== 评论浮窗 =====

// commentPanel 是一个评论浮窗的状态。
type commentPanel struct {
	app    *App
	win    *mygo.Window
	ctx    *ui.Context
	song   player.Song
	source string

	frame *ui.Signal[int]
	// scroll 跨重建保留列表位置：封面/头像一张张加载完会重建列表，没有它
	// 每次都弹回顶部。
	scroll *ui.ScrollState
	// draft / sending 只驱动输入区；输入区不随列表重建（见 view）。
	draft   *ui.Signal[string]
	sending *ui.Signal[bool]

	themeKey string
	closed   bool

	sort commentSort
	// gen 每次重拉自增：切排序/重拉时在途的旧请求回来后按代号作废。
	gen         int
	loading     bool
	loaded      bool
	err         string
	page        int
	total       int
	hasMore     bool
	loadingMore bool
	comments    []backend.Comment
	// praising 记下正在提交的点赞，避免同一条被连点。
	praising map[string]bool
}

// newCommentPanel 造一份浮窗状态（窗口由 openComments 另建）。
func newCommentPanel(a *App, s player.Song, source string) *commentPanel {
	return &commentPanel{
		app:      a,
		song:     s,
		source:   source,
		frame:    ui.NewSignal(0),
		scroll:   ui.NewScrollState(),
		draft:    ui.NewSignal(""),
		sending:  ui.NewSignal(false),
		praising: map[string]bool{},
	}
}

// openComments 打开歌曲的评论浮窗。同一时刻只开一个：再开别的歌会先关掉
// 当前的。测试里没有窗口（Win 为 nil），直接什么都不做。
func (a *App) openComments(s player.Song, source string) {
	if a.Win == nil || a.API == nil || s.SongID == 0 {
		return
	}
	if a.commentWin != nil {
		a.commentWin.Close()
		a.commentWin = nil
	}
	p := newCommentPanel(a, s, source)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "评论 · " + s.DisplayName(),
		Width:     400,
		Height:    640,
		MinWidth:  320,
		MinHeight: 420,
		Frameless: true,
		// 挂在主窗口上：跟着主窗口走，主窗口关了它也关；不设 Modal，
		// 主窗口照常可点。
		Parent:          a.Win,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		BackgroundColor: WindowBackground(a.Conf),
		Content:         ui.View(p.view),
	})
	p.win = win
	a.commentWin = win
	win.OnClosed(func() {
		p.closed = true
		if a.commentWin == win {
			a.commentWin = nil
		}
	})
	p.load()
}

// post 把后台 goroutine 的结果切回浮窗所在的主线程，并让浮窗重建一次。
func (p *commentPanel) post(fn func()) {
	if p.win == nil || p.closed {
		return
	}
	p.win.Update(func() {
		if p.closed {
			return
		}
		fn()
		p.frame.Update(func(n int) int { return n + 1 })
	})
}

// redraw 是封面/头像加载完成后的重绘回调（封面缓存从 goroutine 里调它）。
func (p *commentPanel) redraw() { p.post(func() {}) }

// fetch 按当前排序取一页。
func (p *commentPanel) fetch(sort commentSort, songID int64, page int, lastSeq string) (backend.CommentPage, error) {
	if sort == commentSortNew {
		return p.app.API.NewComments(songID, page, commentPageSize, lastSeq)
	}
	return p.app.API.HotComments(songID, page, commentPageSize, lastSeq)
}

// load 重拉第一页（打开浮窗、换排序、发表成功后走这里）。
func (p *commentPanel) load() {
	p.gen++
	gen := p.gen
	sort := p.sort
	songID := p.song.SongID
	p.loading, p.loaded, p.err, p.page = true, false, "", 1
	p.hasMore = false
	go func() {
		var out backend.CommentPage
		var err error
		p.app.withAPILimit(func() { out, err = p.fetch(sort, songID, 1, "") })
		p.post(func() {
			if gen != p.gen {
				return // 期间又切了排序/重拉：这次结果作废
			}
			p.loading, p.loaded = false, true
			if err != nil {
				p.err = err.Error()
				return
			}
			p.comments = out.CommentList.Comments
			// 上游说还有下一页却一条没给时收手，否则会原地反复请求。
			p.hasMore = out.HasMore() && len(p.comments) > 0
			p.total = out.TotalCmNum
			p.app.rememberCommentCount(songID, out.TotalCmNum)
		})
	}()
}

// loadMore 翻下一页（滚到尾部附近时自动触发）。
func (p *commentPanel) loadMore() {
	if p.loadingMore || !p.hasMore || p.loading {
		return
	}
	p.loadingMore = true
	gen := p.gen
	sort := p.sort
	page := p.page + 1
	last := ""
	if n := len(p.comments); n > 0 {
		last = p.comments[n-1].SeqNo
	}
	songID := p.song.SongID
	go func() {
		var out backend.CommentPage
		var err error
		p.app.withAPILimit(func() { out, err = p.fetch(sort, songID, page, last) })
		p.post(func() {
			if gen != p.gen {
				return
			}
			p.loadingMore = false
			if err != nil {
				p.err = err.Error()
				return
			}
			p.page = page
			p.comments = append(p.comments, out.CommentList.Comments...)
			p.hasMore = out.HasMore() && len(out.CommentList.Comments) > 0
			if out.TotalCmNum > 0 {
				p.total = out.TotalCmNum
			}
		})
	}()
}

// setSort 换排序：重拉第一页。
func (p *commentPanel) setSort(s commentSort) {
	if p.sort == s {
		return
	}
	p.sort = s
	p.load()
	p.post(func() {}) // 排序按钮的选中态立刻跟上
}

// togglePraise 点赞 / 取消点赞一条评论（需要登录；未登录时上游回 401）。
func (p *commentPanel) togglePraise(id string) {
	if p.praising[id] {
		return
	}
	want := true
	found := false
	for i := range p.comments {
		if p.comments[i].CmID == id {
			want = p.comments[i].IsPraised == 0
			found = true
			break
		}
	}
	if !found {
		return
	}
	p.praising[id] = true
	go func() {
		var err error
		p.app.withAPILimit(func() { err = p.app.API.CommentPraise(id, want) })
		p.post(func() {
			delete(p.praising, id)
			if err != nil {
				if p.ctx != nil {
					p.ctx.Toast("点赞失败：" + err.Error())
				}
				return
			}
			for i := range p.comments {
				if p.comments[i].CmID != id {
					continue
				}
				if want {
					p.comments[i].IsPraised = 1
					p.comments[i].PraiseNum++
				} else {
					p.comments[i].IsPraised = 0
					if p.comments[i].PraiseNum > 0 {
						p.comments[i].PraiseNum--
					}
				}
			}
		})
	}()
}

// send 发表评论（需要登录）。成功后清空输入、切到「最新」并重拉第一页——
// 自己的评论在热评里未必立刻出现。
func (p *commentPanel) send() {
	if p.sending.Peek() {
		return
	}
	text := strings.TrimSpace(p.draft.Peek())
	if text == "" {
		return
	}
	if len([]rune(text)) > commentMaxRunes {
		if p.ctx != nil {
			p.ctx.Toast("评论内容最长 " + strconv.Itoa(commentMaxRunes) + " 字")
		}
		return
	}
	p.sending.Set(true)
	songID := p.song.SongID
	go func() {
		var err error
		p.app.withAPILimit(func() { _, err = p.app.API.CommentAdd(songID, text, "") })
		p.post(func() {
			p.sending.Set(false)
			if err != nil {
				if p.ctx != nil {
					p.ctx.Toast("发表失败：" + err.Error())
				}
				return
			}
			p.draft.Set("")
			if p.ctx != nil {
				p.ctx.Toast("已发表")
			}
			p.sort = commentSortNew
			p.load()
		})
	}()
}

// applyTheme 给浮窗铺应用自己的主题。浮窗是另一个窗口，不会继承主窗口的
// 主题；也不走主窗口 applyTheme 的 themeKey 记账（那是主窗口的）。
func (p *commentPanel) applyTheme(c *ui.Context) {
	mode := themeMode(p.app.Conf.String("Style.Theme", themeSystem))
	dark := c.SystemDark()
	if forced, ok := forcedDark(mode); ok {
		dark = forced
	}
	key := mode + "|" + strconv.FormatBool(dark) + "|" + p.app.lightPalette() + "|" + p.app.darkPalette() + "|" + strconv.FormatFloat(float64(c.Preferences().TextScale), 'f', 3, 32)
	if key == p.themeKey {
		return
	}
	p.themeKey = key
	if _, forced := forcedDark(mode); forced {
		base := ui.LightTheme()
		if dark {
			base = ui.DarkTheme()
		}
		c.SetTheme(p.app.buildThemeFor(dark, base))
		return
	}
	c.SetThemes(p.app.buildThemeFor(false, ui.LightTheme()), p.app.buildThemeFor(true, ui.DarkTheme()))
}

// view 是浮窗的视图：只在窗口建好时跑一次。
//
// 配色一律用 style.Palette 的主题色（令牌在绘制时解析）：浮窗在打开期间
// 换了明暗外观，不重建的部分（根底色、输入区）也能跟着变。
func (p *commentPanel) view() {
	c := ui.Current()
	p.ctx = c
	// 主题写在 Effect 里：视图读主题，写主题不能放在会读它的视图体里。
	ui.Effect(func() {
		p.frame.Get()
		_ = c.Preferences()
		p.applyTheme(c)
	})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface)).Children(func() {
		// 头 + 排序 + 列表：数据变了才重建。
		ui.Dynamic(func() {
			p.frame.Get()
			p.body()
		})
		// 输入区只建一次，不随列表重建：否则打字时输入框会被换掉、丢焦点。
		p.composer()
	})
}

func (p *commentPanel) body() {
	ui.Column().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		p.header()
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))
		p.sortRow()
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))
		p.list()
	})
}

// header 是浮窗顶部：封面 + 歌曲信息（名字、歌手、所属专辑、播放来源）+ 关闭。
func (p *commentPanel) header() {
	s := p.song
	ui.Row().Style(style.Width(style.Fill), style.Padding(14, 12, 12, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
		// 左半边拖着走：浮窗没有系统标题栏，整条头部就是它的拖拽区。
		// 双击不最大化（浮窗不是主窗口，OnWindowDoubleClick 接管掉系统的行为）。
		ui.Row().DragWindow().OnWindowDoubleClick(func() {}).Style(style.Grow(1), style.Gap(12), style.Align(style.Center)).Children(func() {
			art := p.app.Covers.Get(p.app.songCoverURL(s, 300), p.redraw)
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(style.Width(64), style.Height(64), style.Radius(10))
			} else {
				ui.Box().Style(style.Width(64), style.Height(64), style.Radius(10), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["note"]).Style(style.FontSize(fz(26)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				})
			}
			ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
				ui.Text(s.DisplayName()).Style(style.FontSize(fz(15)), style.FontWeight(700), style.SingleLine(true), style.Ellipsis("…"))
				commentInfoRow("歌手", s.Artists)
				commentInfoRow("所属专辑", s.Album)
				commentInfoRow("播放来源", p.source)
			})
		})
		closeBtn := ui.ButtonBase().Style(style.Width(28), style.Height(28), style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).
			Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
		closeBtn.Children(func() {
			ui.Icon(Icons["clear"]).Style(style.FontSize(fz(14)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
		})
		closeBtn.Tooltip("关闭评论")
		closeBtn.Label("关闭评论")
		closeBtn.OnClick(func() {
			if p.win != nil {
				p.win.Close()
			}
		})
	})
}

// commentInfoRow 是头部的一行「标签 + 值」；值为空时整行不建。
func commentInfoRow(label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(value).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.Text), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"))
	})
}

// sortRow 是排序切换（最热 / 最新）+ 评论总数。
func (p *commentPanel) sortRow() {
	ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Gap(6), style.Align(style.Center)).Children(func() {
		p.sortPill("最热", "按热度排序", commentSortHot)
		p.sortPill("最新", "按发布时间排序", commentSortNew)
		ui.Spacer()
		if p.total > 0 {
			ui.Textf("共 %d 条", p.total).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		}
	})
}

func (p *commentPanel) sortPill(text, label string, sort commentSort) {
	active := p.sort == sort
	b := ui.ButtonBase().Style(style.Padding(4, 12), style.Radius(999)).Label(label).
		Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
	color := style.Palette.TextMuted
	if active {
		b.Style(style.Background(style.Palette.Selection))
		color = style.Palette.Accent
	}
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(fz(12)), style.FontWeight(600), style.TextColor(color))
	})
	b.Tooltip(label)
	b.OnClick(func() {
		p.setSort(sort)
	})
}

// list 是评论列表：加载态 / 空态 / 错误态 / 评论行。滚到尾部附近自动翻页。
func (p *commentPanel) list() {
	ui.ScrollView().TrackScroll(p.scroll).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, 14, 16, 14), style.Gap(16)).Children(func() {
			switch {
			case p.loading && len(p.comments) == 0:
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(40)).Children(func() { ui.Spinner() })
			case len(p.comments) == 0 && p.err != "":
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10), style.Padding(32)).Children(func() {
					ui.Text("评论加载失败：" + p.err).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
					plainBtn("重试", func() { p.load() })
				})
			case len(p.comments) == 0:
				ui.Text("还没有评论").Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Padding(32))
			default:
				for i := range p.comments {
					p.row(p.comments[i])
				}
				if p.loadingMore {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(6)).Children(func() { ui.Spinner() })
				}
			}
		})
	})
	// 接近尾部就翻下一页：读滚动状态是响应式的，用户一滚这里就重跑。
	ui.Effect(func() {
		y, max := p.scroll.Y(), p.scroll.MaxY()
		if p.hasMore && !p.loadingMore && !p.loading && y >= max-commentLoadMargin {
			p.loadMore()
		}
	})
}

// row 是一条评论：圆形头像 + 昵称 / 评论内容 /（靠右）点赞。
func (p *commentPanel) row(cm backend.Comment) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
		ui.Avatar(cm.Nick, p.app.Covers.Get(commentAvatarURL(cm.Avatar), p.redraw)).Style(style.Width(34), style.Height(34))
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			nick := strings.TrimSpace(cm.Nick)
			if nick == "" {
				nick = "匿名用户"
			}
			ui.Text(nick).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(cm.Content).Style(style.FontSize(fz(13.5)), style.TextColor(style.Palette.Text))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				p.likeButton(cm)
			})
		})
	})
}

// likeButton 是一条评论的点赞：已赞用实心图标与强调色。
func (p *commentPanel) likeButton(cm backend.Comment) {
	praised := cm.IsPraised != 0
	icon, col := "thumb", style.Palette.TextMuted
	label := "点赞"
	if praised {
		icon, col = "thumbFill", style.Palette.Accent
		label = "取消点赞"
	}
	if p.praising[cm.CmID] {
		col = style.Palette.TextMuted
	}
	b := ui.ButtonBase().Style(style.Padding(4, 8), style.Radius(999), style.Gap(5), style.Align(style.Center)).
		Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(14)), style.TextColor(col), style.AlignSelf(style.Center))
		ui.Text(strconv.Itoa(cm.PraiseNum)).Style(style.FontSize(fz(12)), style.TextColor(col))
	})
	b.Tooltip(label)
	b.Label(label)
	id := cm.CmID
	b.OnClick(func() {
		p.togglePraise(id)
	})
}

// composer 是底部的发表区：输入框 + 发送。输入框随内容长到 4 行，
// Cmd/Ctrl+Enter 或点「发送」提交。
func (p *commentPanel) composer() {
	loggedIn := p.app.PL != nil && p.app.PL.LoggedIn()
	placeholder := "说点什么…"
	if !loggedIn {
		placeholder = "登录后可以发表评论"
	}
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(style.Palette.Border))
	ui.Row().Style(style.Width(style.Fill), style.Padding(10, 12, 12, 12), style.Gap(8), style.Align(style.End)).Children(func() {
		area := ui.TextArea(p.draft).Lines(1, 4).Placeholder(placeholder).OnSubmit(func() { p.send() })
		area.Label("评论内容").Style(style.Grow(1), style.MinHeight(0))
		if !loggedIn {
			area.Disabled(true)
		}
		send := ui.PrimaryButton("发送").Label("发送评论").
			Disabled(func() bool { return p.sending.Get() || strings.TrimSpace(p.draft.Get()) == "" })
		send.OnClick(func() { p.send() })
	})
}
