package appui

import (
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	// commentReplyPageSize 是展开一条评论的回复后每次拉的条数。上游对回复
	// PageSize 有上限（实测 50 会直接空），20 能一次装下绝大多数回复串。
	commentReplyPageSize = 20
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
	// retry 记录失败后的短重试窗口：失败不能写成「已知 0」+ asked，
	// 否则启动时后端未就绪/一次 401 会让这首歌整个会话都静默显示 0 条；
	// 也不能每帧重发，所以冷却几秒后再试。
	retry map[int64]time.Time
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
		c.retry = map[int64]time.Time{}
	}
	n, known := c.n[songID]
	asked := c.asked[songID]
	retryAt := c.retry[songID]
	if known || asked || (!retryAt.IsZero() && time.Now().Before(retryAt)) {
		c.mu.Unlock()
		return n
	}
	c.asked[songID] = true
	c.mu.Unlock()
	go func() {
		var out backend.CommentCount
		var err error
		a.withAPILimit(func() { out, err = a.API.CommentCountOf(songID) })
		a.update(func() {
			c.mu.Lock()
			delete(c.asked, songID)
			if err == nil {
				c.n[songID] = out.Response.Count
				delete(c.retry, songID)
			} else {
				// 不写 n：角标保持未知，等短冷却后再试，而不是永久显示 0。
				c.retry[songID] = time.Now().Add(5 * time.Second)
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
		c.retry = map[int64]time.Time{}
	}
	c.n[songID] = n
	c.asked[songID] = true
	delete(c.retry, songID)
	c.mu.Unlock()
}

// ===== 评论浮窗 =====

// commentPanel 是一个评论浮窗的状态。
type commentPanel struct {
	app    *App
	win    atomic.Pointer[mygo.Window]
	ctx    *ui.Context
	song   player.Song
	source string

	// rev 只在「整块正文该重做」时自增（加载态、错误、排序、第一页）：
	// 它是正文 DynamicOn 的键。翻页追加、点赞改一行都不动它。
	rev *ui.Signal[int]
	// items 是评论列表 ui.For 跟随的数据：追加一页只挂新行，已有行原地保留。
	items *ui.Signal[[]backend.Comment]
	// more / total 驱动列表尾部的加载指示与顶部条数，不随翻页重建正文。
	more  *ui.Signal[bool]
	total *ui.Signal[int]
	// scroll 跨重建保留列表位置：封面/头像一张张加载完会重建列表，没有它
	// 每次都弹回顶部。
	scroll *ui.ScrollState
	// draft / sending 只驱动输入区；输入区不随列表重建（见 view）。
	draft   *ui.Signal[string]
	sending *ui.Signal[bool]

	themeKey string
	closed   atomic.Bool

	sort commentSort
	// gen 每次重拉自增：切排序/重拉时在途的旧请求回来后按代号作废。
	gen        int
	loading    bool
	loaded     bool
	err        string
	page       int
	hasMore    bool
	moreFailed bool // 翻页失败后停掉 Watch 自动重试，等用户点重试/重新 load
	comments   []backend.Comment
	// praising 记下正在提交的点赞，避免同一条被连点。
	praising map[string]bool
	// threads 按顶层评论 CmId 保存展开后的回复线程。行由 ui.For 按键保留，
	// 回复的展开/加载状态因此放在每行自己的信号里，只重做那一条下面的回复块，
	// 不重建整张列表。
	threads map[string]*commentThread
	// replyTo 是输入区当前回复的对象；cmID 为空表示普通评论。
	replyTo *ui.Signal[commentReplyTarget]
}

// commentReplyTarget 是输入区正在回复的对象。
type commentReplyTarget struct {
	cmID string
	nick string
}

// commentThread 是一条顶层评论的回复线程。rev 一改，只有这条评论下面的
// 回复块重做；列表本身、其它评论与输入区都不动。
type commentThread struct {
	rev      *ui.Signal[int]
	items    []backend.Comment
	expanded bool
	loading  bool
	loaded   bool
	hasMore  bool
	page     int
	err      string
}

func (t *commentThread) touch() { t.rev.Update(func(n int) int { return n + 1 }) }

// newCommentPanel 造一份浮窗状态（窗口由 openComments 另建）。
func newCommentPanel(a *App, s player.Song, source string) *commentPanel {
	return &commentPanel{
		app:      a,
		song:     s,
		source:   source,
		rev:      ui.NewSignal(0),
		items:    ui.NewSignalFunc[[]backend.Comment](nil, nil),
		more:     ui.NewSignal(false),
		total:    ui.NewSignal(0),
		scroll:   ui.NewScrollState(),
		draft:    ui.NewSignal(""),
		sending:  ui.NewSignal(false),
		praising: map[string]bool{},
		threads:  map[string]*commentThread{},
		replyTo:  ui.NewSignal(commentReplyTarget{}),
	}
}

// thread 取一条顶层评论的回复线程状态（没有就造一个）。只在主线程调用：
// 视图构建、按钮回调与后台结果切回主线程之后。
func (p *commentPanel) thread(cmID string) *commentThread {
	if p.threads == nil {
		p.threads = map[string]*commentThread{}
	}
	if t := p.threads[cmID]; t != nil {
		return t
	}
	t := &commentThread{rev: ui.NewSignal(0)}
	p.threads[cmID] = t
	return t
}

// updateUI 把后台 goroutine 的结果切回浮窗所在的主线程。win/closed 用原子
// 读写：后台 goroutine 读、主线程 openComments/OnClosed 写，不能裸字段并发。
func (p *commentPanel) updateUI(fn func()) {
	win := p.win.Load()
	if win == nil || p.closed.Load() {
		return
	}
	win.Update(func() {
		if p.closed.Load() {
			return
		}
		fn()
	})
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
	p.win.Store(win)
	a.commentWin = win
	win.OnClosed(func() {
		p.closed.Store(true)
		if a.commentWin == win {
			a.commentWin = nil
		}
	})
	p.load()
}

// data 把后台 goroutine 的结果切回浮窗所在的主线程，并让视图跟上它：
// body 为真时整块正文重做（加载态、错误、排序、第一页），否则只更新
// 列表数据，已有行由 ui.For 按键保留，翻页/点赞不会把整列表拆了重挂。
func (p *commentPanel) data(fn func(), body bool) {
	win := p.win.Load()
	if win == nil || p.closed.Load() {
		return
	}
	win.Update(func() {
		if p.closed.Load() {
			return
		}
		fn()
		p.items.Set(p.comments)
		if body {
			p.rev.Update(func(n int) int { return n + 1 })
		}
	})
}

// fetch 按当前排序取一页。
func (p *commentPanel) fetch(sort commentSort, songID int64, page int, lastSeq string) (backend.CommentPage, error) {
	if sort == commentSortNew {
		return p.app.API.NewComments(songID, page, commentPageSize, lastSeq)
	}
	return p.app.API.HotComments(songID, page, commentPageSize, lastSeq)
}

// expandReplies 展开 / 收起一条评论的回复。第一次展开拉第一页；收起只改
// 本地状态，已经拉到的回复留着，再点开不再请求。
func (p *commentPanel) expandReplies(rootCmID string, th *commentThread) {
	if th.expanded {
		th.expanded = false
		th.touch()
		return
	}
	th.expanded = true
	if th.loaded || th.loading {
		th.touch()
		return
	}
	th.touch()
	p.loadReplies(rootCmID, th, 1)
}

// loadReplies 拉一页回复。page=1 替换预览为完整回复；之后追加。
func (p *commentPanel) loadReplies(rootCmID string, th *commentThread, page int) {
	if th == nil {
		th = p.thread(rootCmID)
	}
	if th.loading {
		return
	}
	th.loading, th.err = true, ""
	th.touch()
	// 翻页带上上一页最后一条的 SeqNo（上游同时按页号与游标翻）。
	lastSeq := ""
	if page > 1 && len(th.items) > 0 {
		lastSeq = th.items[len(th.items)-1].SeqNo
	}
	go func() {
		var out backend.CommentPage
		var err error
		p.app.withAPILimit(func() { out, err = p.app.API.CommentReplies(rootCmID, page, commentReplyPageSize, lastSeq) })
		p.updateUI(func() {
			th.loading = false
			if err != nil {
				// 保留展开态，回复区里给失败原因与「重试」；收起会把它藏起来。
				th.err = err.Error()
				th.touch()
				if p.ctx != nil {
					p.ctx.Toast("回复加载失败：" + err.Error())
				}
				return
			}
			if page <= 1 {
				th.items = out.CommentList.Comments
			} else {
				th.items = append(th.items, out.CommentList.Comments...)
			}
			th.loaded = true
			th.page = page
			th.hasMore = out.HasMore() && len(out.CommentList.Comments) > 0
			// 上游回复的 HasMore 偶有不实时；有 Total 时以「已拿到的页数」为准。
			if total := out.CommentList.Total; total > 0 {
				th.hasMore = page*commentReplyPageSize < total
			}
			th.touch()
		})
	}()
}

// load 重拉第一页（打开浮窗、换排序、发表成功后走这里）。
func (p *commentPanel) load() {
	p.gen++
	gen := p.gen
	sort := p.sort
	songID := p.song.SongID
	p.loading, p.loaded, p.err, p.page = true, false, "", 1
	p.hasMore = false
	p.moreFailed = false
	// 重拉第一页（换歌/换排序/发表成功）后旧回复线程作废：行会被新数据替换，
	// 留着只会让在途请求把结果写进没人看的信号。
	p.threads = map[string]*commentThread{}
	p.replyTo.Set(commentReplyTarget{})
	go func() {
		var out backend.CommentPage
		var err error
		p.app.withAPILimit(func() { out, err = p.fetch(sort, songID, 1, "") })
		p.data(func() {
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
			p.total.Set(out.TotalCmNum)
			p.app.rememberCommentCount(songID, out.TotalCmNum)
		}, true)
	}()
}

// loadMore 翻下一页（滚到尾部附近时自动触发）。
func (p *commentPanel) loadMore() {
	if p.more.Peek() || p.moreFailed || !p.hasMore || p.loading {
		return
	}
	p.more.Set(true)
	p.err = ""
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
		p.data(func() {
			p.more.Set(false)
			if gen != p.gen {
				return
			}
			if err != nil {
				// 失败时必须停掉 Watch 的自动翻页：spinner 在 ScrollView
				// 里，more 一翻回 false 内容高度/MaxY 变化会让谓词再次成立，
				// 断网/401 时就变成无上限的请求流，把 withAPILimit 配额挤光。
				p.err = err.Error()
				p.moreFailed = true
				if p.ctx != nil {
					p.ctx.Toast("加载更多失败：" + err.Error())
				}
				// 重做正文显示失败提示与重试入口（失败极端，不动成功路径的增量列表）。
				p.rev.Update(func(n int) int { return n + 1 })
				return
			}
			p.moreFailed = false
			p.page = page
			p.comments = append(p.comments, out.CommentList.Comments...)
			p.hasMore = out.HasMore() && len(out.CommentList.Comments) > 0
			if out.TotalCmNum > 0 {
				p.total.Set(out.TotalCmNum)
			}
		}, false)
	}()
}

// setSort 换排序：重拉第一页。
func (p *commentPanel) setSort(s commentSort) {
	if p.sort == s {
		return
	}
	p.sort = s
	p.load()
	p.data(func() {}, true) // 排序按钮的选中态立刻跟上
}

// findComment 在顶层评论、预览回复与已展开的回复里找一条。
func (p *commentPanel) findComment(id string) (backend.Comment, bool) {
	for i := range p.comments {
		cm := p.comments[i]
		if cm.CmID == id {
			return cm, true
		}
		for j := range cm.SubComments {
			if cm.SubComments[j].CmID == id {
				return cm.SubComments[j], true
			}
		}
	}
	for _, th := range p.threads {
		for j := range th.items {
			if th.items[j].CmID == id {
				return th.items[j], true
			}
		}
	}
	return backend.Comment{}, false
}

// patchComment 把一条评论的改动写回它所在的位置：顶层/预览回复改 p.comments，
// 已展开的回复改线程并返回该线程（调用方据此重做回复块）。
func (p *commentPanel) patchComment(id string, fn func(*backend.Comment)) *commentThread {
	for i := range p.comments {
		cm := &p.comments[i]
		if cm.CmID == id {
			fn(cm)
			return nil
		}
		for j := range cm.SubComments {
			if cm.SubComments[j].CmID == id {
				fn(&cm.SubComments[j])
				return nil
			}
		}
	}
	for _, th := range p.threads {
		for j := range th.items {
			if th.items[j].CmID == id {
				fn(&th.items[j])
				return th
			}
		}
	}
	return nil
}

// togglePraise 点赞 / 取消点赞一条评论（需要登录；未登录时上游回 401）。
func (p *commentPanel) togglePraise(id string) {
	if p.praising[id] {
		return
	}
	cm, ok := p.findComment(id)
	if !ok {
		return
	}
	want := cm.IsPraised == 0
	p.praising[id] = true
	go func() {
		var err error
		p.app.withAPILimit(func() { err = p.app.API.CommentPraise(id, want) })
		p.data(func() {
			delete(p.praising, id)
			if err != nil {
				if p.ctx != nil {
					p.ctx.Toast("点赞失败：" + err.Error())
				}
				return
			}
			th := p.patchComment(id, func(c *backend.Comment) {
				if want {
					c.IsPraised = 1
					c.PraiseNum++
				} else {
					c.IsPraised = 0
					if c.PraiseNum > 0 {
						c.PraiseNum--
					}
				}
			})
			if th != nil {
				th.touch()
			}
		}, false)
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
	target := p.replyTo.Peek()
	go func() {
		var err error
		p.app.withAPILimit(func() { _, err = p.app.API.CommentAdd(songID, text, target.cmID) })
		p.data(func() {
			p.sending.Set(false)
			if err != nil {
				if p.ctx != nil {
					p.ctx.Toast("发表失败：" + err.Error())
				}
				return
			}
			p.draft.Set("")
			if p.ctx != nil {
				if target.cmID != "" {
					p.ctx.Toast("回复已发送")
				} else {
					p.ctx.Toast("已发表")
				}
			}
			p.sort = commentSortNew
			p.load()
		}, true)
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
		p.rev.Get()
		_ = c.Preferences()
		p.applyTheme(c)
	})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Surface)).Children(func() {
		// 头 + 排序 + 列表：只由 p.rev 决定要不要整块重做。翻页与点赞改的是
		// p.items，列表里的 For 按键保留行；图片走绑定，图到了只重绘图片。
		ui.DynamicOn(func() int { return p.rev.Get() }, func(int) {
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
			p.coverTile(p.app.songCoverURL(s, 300), 64, 10)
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
			if win := p.win.Load(); win != nil {
				win.Close()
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

// coverTile 是浮窗里的一块封面：音符占位垫底，图片绑定 p.images。图下载
// 完成只重绘这一块，不重建整个列表（以前一张封面就重挂一次整页）。
func (p *commentPanel) coverTile(url string, size, radius float32) {
	ui.ZStack().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Overflow(style.Clip)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(Icons["note"]).Style(style.FontSize(fz(26)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
		})
		if url != "" {
			p.app.coverImage(url)
		}
	})
}

// avatar 是评论头像：昵称首字垫底，头像绑在应用的封面信号上，图到了只重绘
// 这一枚，不重建列表。
func (p *commentPanel) avatar(name, raw string, size float32) {
	p.app.avatarImage(name, commentAvatarURL(raw)).Style(style.Width(size), style.Height(size))
}

// commentNick 是评论的展示昵称：上游偶尔给空，兜底「匿名用户」。
func commentNick(cm backend.Comment) string {
	nick := strings.TrimSpace(cm.Nick)
	if nick == "" {
		return "匿名用户"
	}
	return nick
}

// repliedNick 是回复指向的人：回复列表里的 RepliedComments[0] 是目标评论预览。
func repliedNick(cm backend.Comment) string {
	if len(cm.RepliedComments) == 0 {
		return ""
	}
	return strings.TrimSpace(cm.RepliedComments[0].Nick)
}

// sortRow 是排序切换（最热 / 最新）+ 评论总数。
func (p *commentPanel) sortRow() {
	ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Gap(6), style.Align(style.Center)).Children(func() {
		p.sortPill("最热", "按热度排序", commentSortHot)
		p.sortPill("最新", "按发布时间排序", commentSortNew)
		ui.Spacer()
		ui.Show(func() bool { return p.total.Get() > 0 }, func() {
			ui.Textf("共 %d 条", p.total).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		})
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
					ui.Text("评论加载失败："+p.err).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
					plainBtn("重试", func() { p.load() })
				})
			case len(p.comments) == 0:
				ui.Text("还没有评论").Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Padding(32))
			default:
				// 行按键保留：追加一页只挂新行，点赞只重做被改的那一行。
				ui.For(p.items, func(cm backend.Comment) string {
					if cm.CmID != "" {
						return cm.CmID
					}
					return cm.SeqNo
				}, func(cm backend.Comment) {
					p.row(cm, 0)
				})
				ui.Show(p.more, func() {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(6)).Children(func() { ui.Spinner() })
				})
				if p.moreFailed {
					ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8), style.Padding(12)).Children(func() {
						ui.Text("加载更多失败："+p.err).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
						plainBtn("重试加载更多", func() {
							p.moreFailed = false
							p.err = ""
							p.loadMore()
							p.rev.Update(func(n int) int { return n + 1 })
						})
					})
				}
			}
		})
	})
	// 接近尾部就翻下一页：读滚动状态是响应式的，用户一滚这里就重算。
	// apply 里可以写信号（loadMore 推 more），所以用 Watch 而不是 Effect。
	// moreFailed 也进谓词：失败后不得因为 spinner 消失、MaxY 变化又自动重试。
	ui.Watch(func() bool {
		y, max := p.scroll.Y(), p.scroll.MaxY()
		return p.hasMore && !p.moreFailed && !p.more.Peek() && !p.loading && y >= max-commentLoadMargin
	}, func(near, _ bool) {
		if near {
			p.loadMore()
		}
	})
}

// row 是一条评论：圆形头像 + 昵称 / 评论内容 / 回复与点赞。depth>0 是
// 子评论（回复），头像与字号都小一号，且自己下面不再展开回复。
func (p *commentPanel) row(cm backend.Comment, depth int) {
	avatarSize := float32(34)
	nickSize := float32(12.5)
	contentSize := float32(13.5)
	gap := float32(10)
	if depth > 0 {
		avatarSize, nickSize, contentSize, gap = 22, 11.5, 12.5, 8
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(gap), style.Align(style.Start)).Children(func() {
		p.avatar(cm.Nick, cm.Avatar, avatarSize)
		ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
			ui.Text(commentNick(cm)).Style(style.FontSize(fz(nickSize)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			if target := repliedNick(cm); target != "" {
				ui.Text("回复 @"+target).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.Ellipsis("…"))
			}
			ui.Text(cm.Content).Style(style.FontSize(fz(contentSize)), style.TextColor(style.Palette.Text))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween), style.Align(style.Center)).Children(func() {
				p.replyButton(cm)
				p.likeButton(cm)
			})
			if depth == 0 {
				p.replyBlock(cm)
			}
		})
	})
}

// replyButton 是评论下方的「回复」：点一下把输入区切到回复这条评论。
func (p *commentPanel) replyButton(cm backend.Comment) {
	b := ui.ButtonBase().Style(style.Padding(1, 6), style.Radius(999)).
		Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Text("回复").Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
	})
	b.Tooltip("回复 " + commentNick(cm))
	b.Label("回复 " + commentNick(cm))
	b.OnClick(func() {
		p.setReply(cm.CmID, commentNick(cm))
	})
}

// setReply / clearReply 维护输入区的回复对象。
func (p *commentPanel) setReply(cmID, nick string) {
	if cmID == "" {
		return
	}
	p.replyTo.Set(commentReplyTarget{cmID: cmID, nick: nick})
}

func (p *commentPanel) clearReply() {
	p.replyTo.Set(commentReplyTarget{})
}

// replyBlock 是一条顶层评论下面的回复区：默认先摆上游附带的预览（通常一条），
// 有更多回复时给入口，点开展开完整列表；展开后的状态放在线程信号里，只有
// 这一块重做，列表其它行与输入区不动。
func (p *commentPanel) replyBlock(cm backend.Comment) {
	total := cm.ReplyCnt
	if total < len(cm.SubComments) {
		total = len(cm.SubComments)
	}
	if total == 0 {
		return
	}
	th := p.thread(cm.CmID)
	ui.DynamicOn(func() int { return th.rev.Get() }, func(int) {
		ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(10), style.Radius(10), style.Background(style.Palette.SurfaceHover)).Children(func() {
			switch {
			case !th.expanded:
				for _, sub := range cm.SubComments {
					p.row(sub, 1)
				}
				if total > len(cm.SubComments) {
					p.replyLink("共 "+strconv.Itoa(total)+" 条回复", func() {
						p.expandReplies(cm.CmID, th)
					})
				}
			case th.loading && !th.loaded:
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(4)).Children(func() { ui.Spinner() })
			case th.err != "" && !th.loaded:
				ui.Text("回复加载失败："+th.err).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
				p.replyLink("重试", func() { p.loadReplies(cm.CmID, th, 1) })
			default:
				for _, sub := range th.items {
					p.row(sub, 1)
				}
				if th.loaded && len(th.items) == 0 && th.err == "" {
					ui.Text("还没有回复").Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
				}
				if th.err != "" {
					ui.Text("回复加载失败："+th.err).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
					p.replyLink("重试", func() { p.loadReplies(cm.CmID, th, th.page+1) })
				}
				if th.loading {
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(4)).Children(func() { ui.Spinner() })
				}
				if th.hasMore && !th.loading && th.err == "" {
					p.replyLink("加载更多回复", func() { p.loadReplies(cm.CmID, th, th.page+1) })
				}
				p.replyLink("收起回复", func() {
					th.expanded = false
					th.touch()
				})
			}
		})
	})
}

// replyLink 是回复区里的文字按钮（共 N 条回复 / 加载更多 / 收起 / 重试）。
func (p *commentPanel) replyLink(label string, onClick func()) {
	b := ui.ButtonBase().Style(style.Padding(1, 4), style.Radius(999)).
		Style(hoverFade, style.Hover(style.Background(style.Palette.Selection)))
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.Accent), style.FontWeight(600))
	})
	b.OnClick(onClick)
	b.Label(label)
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
	// 回复对象：点任意一条评论的「回复」后贴在输入区上方，可取消。
	ui.DynamicOn(func() commentReplyTarget { return p.replyTo.Get() }, func(target commentReplyTarget) {
		if target.cmID == "" {
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12, 0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("回复 @"+target.nick).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.Accent), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
			cancel := ui.ButtonBase().Style(style.Padding(1, 6), style.Radius(999)).
				Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
			cancel.Children(func() {
				ui.Text("取消").Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
			})
			cancel.Label("取消回复")
			cancel.Tooltip("取消回复")
			cancel.OnClick(func() { p.clearReply() })
		})
	})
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
