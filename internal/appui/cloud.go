// 微云音乐网盘：授权、网盘库列表、刮削与播放。
//
// 数据全部来自内嵌后端：GET /cloud/library 合并 QQ 云盘匹配结果与本地
// 刮削状态；播放走 /stream/resolve 的 cloud_file_id 分支，QMCv1 解密与
// Range 中继都在后端完成。前端只负责把条目转换成播放器曲目。
package appui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type cloudState struct {
	loaded  bool
	loading bool
	// reloadPending 表示加载途中又请求了刷新（例如刚导入歌词/封面）。
	// 在途请求可能拿的是导入前的快照，结束后必须再拉一次。
	reloadPending bool
	err           string

	items []backend.CloudItem
	// songs 是 items 的播放器曲目缓存：条目回填时一次转换好，视图每帧
	// 直接用，避免每帧对整库重复 cloudSong。与 items 同下标平行。
	songs  []player.Song
	stats  backend.CloudStats
	scrape backend.CloudScrapeState

	status   backend.WeiyunStatus
	statusAt time.Time

	// 网页授权：authURL 打开后后台轮询，直到确认、过期或出错。
	authURL     string
	authExpires time.Time
	authPolling bool
	authMsg     string

	// 手动令牌输入草稿（TextInput 需要跨帧稳定持有）。
	tokenDraft *ui.Signal[string]

	scrapePolling bool
	// list 复用歌曲列表那套虚拟列表状态（行高见 cloudRowHeight），
	// 定位/回顶才能走同一份 listState 缓动与浮钮口径。
	list songListState
	// scroll 是整页滚动状态：页头随页面滚走，列表不再自己滚。
	scroll *ui.ScrollState

	// 手动编辑曲目信息（后端 /cloud/meta/set，编辑后刮削不再覆盖）。
	edit cloudEditState

	// 列表内搜索/排序的显示态（见 songview.go）：viewItems/viewRows 是
	// 当前显示的条目及其「显示行 → 原始下标」映射，默认档 + 空搜索时为
	// nil（恒等）；行渲染、右键菜单与播放队列都作用在显示序列上。
	viewItems []backend.CloudItem
	viewRows  []int
}

type cloudEditState struct {
	open          *ui.Signal[bool]
	key           string
	title, artist *ui.Signal[string]
	album         *ui.Signal[string]
}

func (st *cloudState) draft() *ui.Signal[string] {
	if st.tokenDraft == nil {
		st.tokenDraft = ui.NewSignal("")
	}
	return st.tokenDraft
}

// newCloudEditState 只建一次编辑的三路草稿信号；open 由 st.editOpen() 稳定
// 持有、openEdit 负责挂回并置 true——不能每次编辑换一个 open 信号实例，否则
// 根上的 DialogBase 订阅不到新实例，监听关框的 Watch 也会订阅错对象。
func newCloudEditState(key, title, artist, album string) cloudEditState {
	return cloudEditState{
		key:    key,
		title:  ui.NewSignal(title),
		artist: ui.NewSignal(artist),
		album:  ui.NewSignal(album),
	}
}

// editOpen 返回「编辑曲目信息」对话框稳定的开合信号（懒建一次，默认关闭）。
func (st *cloudState) editOpen() *ui.Signal[bool] {
	if st.edit.open == nil {
		st.edit.open = ui.NewSignal(false)
	}
	return st.edit.open
}

// openEdit 用给定草稿打开「编辑曲目信息」。DialogBase 常驻主界面根上并订阅
// open 信号，Set(true) 直接推入模态层，不需要整页 invalidate。
func (st *cloudState) openEdit(key, title, artist, album string) {
	open := st.editOpen()
	st.edit = newCloudEditState(key, title, artist, album)
	st.edit.open = open
	open.Set(true)
}

// setItems 在条目回填处同步更新播放器曲目缓存，视图里不再每帧全量转换。
func (st *cloudState) setItems(items []backend.CloudItem) {
	st.items = items
	songs := make([]player.Song, len(items))
	for i := range items {
		songs[i] = cloudSong(items[i])
	}
	st.songs = songs
}

// syncSongs 返回与 items 对齐的曲目缓存。正常路径由 setItems 维护；直接
// 塞 items 的测试/旧路径在长度不一致时补建一次。
func (st *cloudState) syncSongs() []player.Song {
	if len(st.songs) != len(st.items) {
		st.setItems(st.items)
	}
	return st.songs
}

func (a *App) cloudView() {
	st := &a.cloud
	a.ensureCloud()
	songs := st.syncSongs()
	sc := scrollState(&st.scroll)
	st.list.pageScroll = sc
	st.list.list.scroll = sc
	st.list.list.rowH = cloudRowHeight

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		// 已授权且有内容时走正式歌单版式；未登录 / 未授权 / 空态 / 错误态
		// 仍保留原来的标题行与提示，不把授权面板藏进歌单头里。
		formal := a.PL.LoggedIn() && st.err == "" && !(st.loading && !st.loaded) && len(st.items) > 0 && st.status.Configured
		if !formal {
			st.list.sticky = stickyMorph{}
			// 非正式版式不出控件，也不沿用上次的过滤/排序显示态。
			st.viewItems, st.viewRows = nil, nil
			st.list.viewRows, st.list.viewSongs = nil, nil
		}
		// 浮钮先建：点击落在本帧时，后面的 List 才能在同一帧消费滚动请求。
		if a.PL.LoggedIn() && st.err == "" && !(st.loading && !st.loaded) && len(st.items) > 0 {
			st.list.songs = songs
			st.list.list.rowH = cloudRowHeight
			atTop := func() bool { return sc.Y() <= 1 }
			atTopSig := a.listAtTopSignal(&st.list.listActionsAtTop, atTop)
			a.trackListAtTop(atTopSig, atTop)
			ui.Dynamic(func() {
				if formal {
					applyCloudView(st)
				}
				a.songListActions(st.list.displaySongs(), atTopSig,
					func(idx int) { a.scrollSongListToRow(&st.list, idx) },
					func() { a.scrollSongListToTop(&st.list) })
			})
		}

		if formal {
			a.stickyMorphLayer(&st.list.sticky, sc, "音乐网盘", func() ui.Element {
				return virtualPlaylistCover("cloud", stickyCoverSize)
			}, "音乐网盘封面", stickyAvatarOpts{}, func() { a.stickyDockLayer(&st.list.sticky, sc, &st.list.view) })
		}
		var head ui.Element
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24)).TrackScroll(sc)
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.list.pageRect = b
				st.list.viewport = b.H
				st.list.list.viewport = b.H
			}
		})
		sv.Children(func() {
			if formal {
				meta := ""
				if n := st.stats.Total; n > 0 {
					meta = strconv.Itoa(n) + " 个文件"
				} else {
					meta = strconv.Itoa(len(st.items)) + " 个文件"
				}
				var play func()
				play = func() {
					// 队列按当前显示顺序（过滤/排序后的列表）起播。
					for _, it := range st.displayItems() {
						if it.Playable {
							a.playCloudSong(st, it)
							return
						}
					}
				}
				extra := func() {
					plainBtn("刷新", func() { a.refreshCloud(st) })
					if st.stats.Total > 0 || len(st.items) > 0 {
						plainBtn("刮削全部", func() { a.startCloudScrape(st, nil, true) })
					}
				}
				head = a.virtualPlaylistHeader("音乐网盘", meta, "cloud", play, extra, &st.list.sticky)
				stickyDockGap(true)
			} else {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text("音乐网盘").Style(style.FontSize(fz(24)), style.FontWeight(800))
					if n := st.stats.Total; n > 0 {
						ui.Textf("%d 个文件", n).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
					}
					ui.Spacer()
					linkButton("刷新", func() {
						a.refreshCloud(st)
					})
					if st.stats.Total > 0 {
						linkButton("刮削全部", func() { a.startCloudScrape(st, nil, true) })
					}
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(14))
			}

			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				if !a.PL.LoggedIn() {
					a.cloudNotice("登录 QQ 音乐后才能读取网盘列表。", "去登录", func() {
						a.Router.Push("/login")
					})
					return
				}

				// 微云 MCP 令牌是独立授权：QQ 登录只决定列表，播放还需要它。
				a.cloudAuthPanel(st)

				if st.loading && !st.loaded {
					ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
					return
				}
				if st.err != "" {
					ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(12))
					linkButton("重试", func() {
						a.refreshCloud(st)
					})
					return
				}
				if len(st.items) == 0 {
					ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(48)).Children(func() {
						ui.Icon(Icons["cloud"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted))
						ui.Text("网盘里还没有音乐文件").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
					})
					return
				}

				a.cloudScrapeLine(st)
				// 列表子树包 Dynamic：打字与点排序只重建列表，不重建吸顶
				// 覆盖层里的控件/输入框（见 songview.go）。
				ui.Dynamic(func() {
					if formal {
						applyCloudView(st)
					}
					a.cloudList(st)
				})
			})
		})
		if head.Valid() {
			a.measureStickyHead(head, sv, sc, &st.list.sticky)
		}
	})
}

// cloudNotice 是一条带动作的提示。
func (a *App) cloudNotice(msg, action string, fn func()) {
	ui.Row().Style(style.Width(style.Fill), style.Padding(12, 14), style.Radius(10), style.Background(style.Palette.
		SurfaceHover.Alpha(0.55)), style.Align(style.Center), style.Gap(10)).Children(func() {
		ui.Text(msg).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Grow(1))
		if action != "" {
			plainBtn(action, fn)
		}
	})
}

func (a *App) ensureCloud() {
	st := &a.cloud
	if st.loading || st.loaded {
		return
	}
	if a.API == nil {
		st.loaded = true
		return
	}
	st.loading = true
	go func() {
		var status backend.WeiyunStatus
		var lib backend.CloudLibrary
		var libErr error
		a.withAPILimit(func() { status, _ = a.API.WeiyunStatus() })
		a.withAPILimit(func() { lib, libErr = a.API.CloudLibrary() })
		a.update(func() {
			st.loading = false
			st.loaded = true
			st.status = status
			st.statusAt = time.Now()
			if libErr != nil {
				st.err = libErr.Error()
				return
			}
			st.err = ""
			st.setItems(lib.Items)
			st.stats = lib.Stats
			st.scrape = lib.Scrape
			if lib.Scrape.Running {
				a.pollCloudScrape(st)
			}
			if st.reloadPending {
				st.reloadPending = false
				a.refreshCloud(st)
			}
		})
	}()
}

// refreshCloud 让网盘库重新拉取；加载中则记一笔，结束后立即补拉，
// 避免导入的歌词/封面被在途的旧快照盖掉。
func (a *App) refreshCloud(st *cloudState) {
	st.loaded = false
	if st.loading {
		st.reloadPending = true
		return
	}
	a.ensureCloud()
	a.invalidate()
}

// cloudAuthPanel 显示微云授权状态；未授权时展开授权入口。
func (a *App) cloudAuthPanel(st *cloudState) {
	if !st.authPolling && (st.statusAt.IsZero() || time.Since(st.statusAt) > 3*time.Second) {
		// 已授权时只低频刷新状态，不阻塞列表；授权轮询期间不重复查。
		st.statusAt = time.Now()
		go func() {
			var latest backend.WeiyunStatus
			var err error
			a.withAPILimit(func() { latest, err = a.API.WeiyunStatus() })
			if err == nil {
				a.update(func() {
					st.status = latest
					st.statusAt = time.Now()
				})
			}
		}()
	}

	if st.status.Configured {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Icon(Icons["cloud"]).Style(style.FontSize(fz(14)), style.TextColor(style.Palette.Accent))
			ui.Text("微云已连接").Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
			ui.Spacer()
			linkButton("断开授权", func() {
				go func() {
					_, err := a.API.WeiyunAuthClear()
					a.update(func() {
						if err != nil {
							st.authMsg = "断开失败：" + err.Error()
							return
						}
						st.status.Configured = false
						st.authMsg = "已断开微云授权"
					})
				}()
			})
		})
		if st.authMsg != "" {
			ui.Text(st.authMsg).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		}
		return
	}

	ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(14), style.Radius(10), style.Background(style.Palette.
		SurfaceHover.Alpha(0.5)), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		ui.Text("连接微云").Style(style.FontSize(fz(14)), style.FontWeight(700))
		ui.Text("授权后即可播放网盘文件；令牌只保存在本机。").
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))

		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			primaryBtn("打开授权页面", func() { a.startWeiyunAuth(st) })
			if st.authPolling {
				ui.Spinner()
				ui.Text("等待网页确认…").Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			}
		})
		if !st.authExpires.IsZero() && time.Now().Before(st.authExpires) {
			ui.Text("授权码有效期至 "+st.authExpires.Local().Format("15:04:05")).
				Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		}
		if st.authMsg != "" {
			ui.Text(st.authMsg).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted), style.MaxLines(2))
		}

		ui.Divider()
		ui.Text("已有令牌？直接粘贴保存。").
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			in := ui.TextInput(st.draft())
			in.Placeholder("粘贴微云 MCP 令牌")
			in.Label("微云令牌")
			in.OnSubmit(func() {
				if strings.TrimSpace(st.draft().Get()) != "" {
					a.saveWeiyunToken(st)
				}
			})
			in.Style(style.Width(320))
			plainBtn("保存令牌", func() { a.saveWeiyunToken(st) })
		})
	})
}

func (a *App) startWeiyunAuth(st *cloudState) {
	if st.authPolling {
		return
	}
	// 先把按钮切进「等待网页确认…」再去请求：和同文件其它网络动作一样
	// 把 HTTP 放到后台 goroutine，同步 WeiyunAuthStart 会让按钮看起来像死了。
	c := ui.Current()
	st.authPolling = true
	st.authMsg = ""
	a.invalidate()
	go func() {
		var start backend.WeiyunAuthStart
		var err error
		a.withAPILimit(func() { start, err = a.API.WeiyunAuthStart() })
		if err != nil {
			a.update(func() {
				st.authPolling = false
				st.authMsg = "发起授权失败：" + err.Error()
			})
			return
		}
		a.update(func() {
			st.authURL = start.URL
			st.authExpires = time.Now().Add(time.Duration(start.ExpiresInSec) * time.Second)
			if c != nil && start.URL != "" {
				c.Post(func() { c.OpenURL(start.URL) })
			}
		})
		a.pollWeiyunAuth(st, start.ExpiresInSec)
	}()
}

// pollWeiyunAuth 每 2 秒询问一次后端授权是否完成；409 是「网页上还没点」。
// 调用方已把 st.authPolling 置位，在请求授权的同一个后台协程里接着跑。
func (a *App) pollWeiyunAuth(st *cloudState, expiresInSec int) {
	deadline := time.Now().Add(time.Duration(expiresInSec) * time.Second)
	for {
		time.Sleep(2 * time.Second)
		err := a.API.WeiyunAuthPoll()
		if err == nil {
			a.update(func() {
				st.authPolling = false
				st.authMsg = "微云授权完成"
				st.status.Configured = true
				st.statusAt = time.Now()
				st.setItems(nil)
				a.refreshCloud(st)
			})
			return
		}
		if backend.WeiyunAuthPending(err) {
			if time.Now().After(deadline) {
				a.update(func() {
					st.authPolling = false
					st.authMsg = "授权码已过期，请重新发起授权。"
				})
				return
			}
			continue
		}
		a.update(func() {
			st.authPolling = false
			st.authMsg = "授权失败：" + err.Error()
		})
		return
	}
}

func (a *App) saveWeiyunToken(st *cloudState) {
	token := strings.TrimSpace(st.draft().Get())
	if token == "" {
		st.authMsg = "令牌不能为空"
		return
	}
	go func() {
		_, err := a.API.WeiyunAuthSet(token, "")
		a.update(func() {
			if err != nil {
				st.authMsg = "保存失败：" + err.Error()
				return
			}
			st.draft().Set("")
			st.authMsg = "令牌已保存"
			st.status.Configured = true
			st.statusAt = time.Now()
			a.refreshCloud(st)
		})
	}()
}

func (a *App) cloudScrapeLine(st *cloudState) {
	sc := st.scrape
	if sc.Running {
		done := sc.Processed
		total := sc.Total
		if total <= 0 {
			total = st.stats.Total
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Spinner()
			ui.Textf("刮削中 %d / %d", done, total).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			if sc.Matched > 0 || sc.Unmatched > 0 {
				ui.Textf("匹配 %d · 未匹配 %d", sc.Matched, sc.Unmatched).
					Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			}
		})
		return
	}
	if st.stats.Scraped > 0 || st.stats.WithCover > 0 || st.stats.WithLyric > 0 {
		ui.Textf("已刮削 %d · 有封面 %d · 有歌词 %d · 可播 %d",
			st.stats.Scraped, st.stats.WithCover, st.stats.WithLyric, st.stats.Playable).
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
	}
	if sc.LastError != "" {
		ui.Text("上次刮削："+sc.LastError).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted), style.MaxLines(2))
	}
}

func (a *App) startCloudScrape(st *cloudState, keys []string, all bool) {
	if st.scrape.Running {
		return
	}
	force := keys != nil
	go func() {
		started, err := a.API.CloudScrapeStart(keys, all, force)
		a.update(func() {
			if err != nil {
				st.authMsg = "刮削失败：" + err.Error()
				return
			}
			if started {
				st.scrape.Running = true
				a.pollCloudScrape(st)
			}
		})
	}()
}

func (a *App) pollCloudScrape(st *cloudState) {
	if st.scrapePolling {
		return
	}
	st.scrapePolling = true
	go func() {
		for {
			time.Sleep(800 * time.Millisecond)
			var sc backend.CloudScrapeState
			var err error
			a.withAPILimit(func() { sc, err = a.API.CloudScrapeStatus() })
			if err != nil {
				a.update(func() {
					st.scrapePolling = false
					st.authMsg = "查询刮削进度失败：" + err.Error()
				})
				return
			}
			a.update(func() { st.scrape = sc })
			if !sc.Running {
				a.update(func() {
					st.scrapePolling = false
					// 刮削会改写标题/封面/歌词，结束后重新拉一次库。
					a.refreshCloud(st)
					a.reloadCloudLyric("")
				})
				return
			}
		}
	}()
}

// cloudRowHeight 是网盘行的固定行高（序号/封面/两行文字），与 ui.List 的
// RowHeight、定位偏移计算同一口径。
const cloudRowHeight = 58.0

func (a *App) cloudList(st *cloudState) {
	c := ui.Current()
	st.syncSongs()
	items := st.displayItems()
	if len(items) == 0 {
		msg := "网盘里还没有音乐文件"
		if st.list.viewRows != nil {
			msg = "没有匹配的歌曲"
		}
		ui.Text(msg).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
		return
	}
	songs := st.displaySongs()
	st.list.songs = songs
	st.list.list.rowH = cloudRowHeight
	a.advanceSongListScroll(&st.list)

	activate := func(it backend.CloudItem) {
		if !it.Playable {
			c.Toast("这条网盘记录没有可用的 file_id")
			return
		}
		a.playCloudSong(st, it)
	}
	lst := ui.List(items, func(it backend.CloudItem) string { return it.Key }, func(it backend.CloudItem, r ui.ListRow) {
		// 行里读一次行号，外层整页重建时再取；不需要订阅索引信号。
		idx := ui.Untrack(func() int { return r.Index() })
		ui.Untrack(func() ui.Element { return a.cloudRow(st, idx, it) })
		el := r.Element()
		el.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 {
				a.rowPressed(it.Key, func() { activate(it) })
			}
		})
		a.keepPress(el)
	})
	lst.MadeWhileShown(func(backend.CloudItem) bool { return true })
	lst.OnActivate(func(it backend.CloudItem) {
		if a.rowActivatedRecently() {
			return
		}
		activate(it)
	})
	// 整页滚动：列表按全部行高撑开，滚动交给外层 ScrollView，页头才能
	// 随页面滚走并出现吸顶条。
	lst.Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).RowHeight(cloudRowHeight)
	// 和 songList 一样：List 的虚拟行 Size reader 恒为 0，只能读布局后的
	// Bounds；布局前为 0，不能覆盖上一帧量到的值。
	ui.Effect(func() {
		lst.Size().Get()
		ui.Current().Size().Get()
		if b := lst.Bounds(); b.H > 0 && st.list.pageRect.H > 0 {
			y := ui.Untrack(func() float32 {
				if st.list.pageScroll == nil {
					return 0
				}
				return st.list.pageScroll.Y()
			})
			st.list.pageTop = b.Y - st.list.pageRect.Y + y
			st.list.viewport = st.list.pageRect.H
			st.list.list.viewport = st.list.pageRect.H
		}
	})
}

func (a *App) cloudRow(st *cloudState, i int, it backend.CloudItem) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	cur, _ := a.PL.Current()
	isCur := cur.CloudKey != "" && cur.CloudKey == it.Key
	playing := isCur && a.PL.Playing()
	row := ui.Row().Style(style.Width(style.Fill), style.Height(cloudRowHeight), style.Padding(0, 10, 0, 10), style.Gap(12), style.Align(style.Center), style.Radius(8), hoverFade).Label(cloudDisplayTitle(it))
	row.Children(func() {
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if playing {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(15)), style.TextColor(style.Palette.Accent), style.AlignSelf(style.Center))
			} else {
				ui.Textf("%02d", i+1).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			}
		})
		ui.Box().Style(style.Width(44), style.Height(44), style.Radius(6), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(Icons["note"]).Style(style.FontSize(fz(18)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			if url := a.cloudCoverURL(it, 300); url != "" {
				a.coverImage(url)
			}
		})
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(cloudDisplayTitle(it)).Style(style.FontSize(fz(14)), style.SingleLine(true), style.Ellipsis("…"))
			sub := it.Artist
			if it.Album != "" {
				sub += " · " + it.Album
			}
			if sub == "" {
				sub = it.FileName
			}
			ui.Text(sub).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		})
		a.cloudBadge(t, it)
		dur := 0.0
		if it.Song != nil {
			dur = it.Song.Duration()
		}
		ui.Text(fmtTime(dur)).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.Width(44), style.TextAlign(style.End))
	})
	if isCur {
		row.Style(style.Background(a.rowTint(t)))
	} else {
		row.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("播放").OnClick(func() {
			a.playCloudSong(st, it)
		})
		if it.Playable {
			m.Item("下一首播放").OnClick(func() {
				a.PL.EnqueueNext(cloudSong(it))
				c.Toast("已插队：" + cloudDisplayTitle(it))
			})
			m.Item("加入队列").OnClick(func() {
				a.PL.EnqueueMany([]player.Song{cloudSong(it)})
				c.Toast("已加入队列")
			})
		}
		m.Separator()
		m.Item("编辑曲目信息").OnClick(func() {
			st.openEdit(it.Key, it.Title, it.Artist, it.Album)
		})
		m.Item("重新刮削此条").OnClick(func() {
			a.startCloudScrape(st, []string{it.Key}, false)
		})
		m.Item("导入歌词文件…").OnClick(func() {
			a.importCloudLyric(st, it)
		})
		m.Item("恢复自动刮削的歌词").OnClick(func() {
			if it.LyricImport {
				a.revertCloudLyric(st, it)
			}
		})
		m.Item("导入封面图片…").OnClick(func() {
			a.importCloudCover(st, it)
		})
	})
	return row
}

func (a *App) cloudBadge(t *ui.Theme, it backend.CloudItem) {
	label := ""
	fg := t.TextMuted
	switch {
	case !it.Playable:
		label, fg = "不可播", style.Hex("#e81123")
	case it.PlaybackState == "blocked":
		label, fg = "已阻止", style.Hex("#e81123")
	case it.Matched == 2:
		label = "未匹配"
	case it.ScrapedAt > 0:
		label = "已刮削"
		fg = t.Accent
	}
	if label == "" {
		return
	}
	ui.Row().Style(style.Padding(2, 8), style.Radius(999), style.BorderWidth(1), style.BorderColor(fg.Alpha(0.45)), style.Margin(0, 6, 0, 0)).Children(func() {
		ui.Text(label).Style(style.FontSize(fz(10.5)), style.FontWeight(700), style.TextColor(fg))
	})
}

// playCloudSong 用「当前显示的网盘可播条目」作为队列起播（过滤/排序后
// 按显示顺序），保证下一首仍有歌。
func (a *App) playCloudSong(st *cloudState, it backend.CloudItem) {
	items := st.displayItems()
	songs := make([]player.Song, 0, len(items))
	start := 0
	for _, item := range items {
		if !item.Playable {
			continue
		}
		if item.Key == it.Key {
			start = len(songs)
		}
		songs = append(songs, cloudSong(item))
	}
	if len(songs) == 0 {
		return
	}
	a.playListNow(songs, start)
}

// cloudSong 把网盘条目转换成播放器曲目。Mid 用 "cloud:"+key 保证队列内
// 唯一，且不会与 QQ 曲库 mid 撞车；取流时后端只看 CloudFileID。
func cloudSong(it backend.CloudItem) player.Song {
	out := player.Song{
		Mid:           "cloud:" + it.Key,
		Name:          it.Title,
		Title:         it.Title,
		Artists:       it.Artist,
		Album:         it.Album,
		AlbumMid:      it.AlbumMid,
		AlbumPmid:     it.AlbumPmid,
		CloudFileID:   it.FileID,
		CloudKey:      it.Key,
		CloudName:     it.FileName,
		CloudHasCover: it.HasCover,
	}
	if it.Song != nil {
		out.Interval = it.Song.Duration()
		out.SongID = songIDOf(*it.Song)
		out.SongType = int64(it.Song.Type)
		for _, g := range it.Song.Singer {
			out.Singers = append(out.Singers, player.Singer{ID: g.ID, Mid: g.Mid, Name: g.Name})
		}
		if out.Artists == "" {
			out.Artists = it.Song.Artists()
		}
		if out.Album == "" {
			out.Album = it.Song.AlbumName()
		}
		if out.AlbumMid == "" && it.Song.Album != nil {
			out.AlbumMid = it.Song.Album.Mid
			out.AlbumPmid = it.Song.Album.Pmid
		}
	}
	if out.Title == "" {
		out.Title = it.FileName
	}
	if out.Artists == "" {
		out.Artists = "未知歌手"
	}
	return out
}

func songIDOf(s backend.Song) int64 {
	if s.ID != "" {
		if v, err := s.ID.Int64(); err == nil {
			return v
		}
	}
	return 0
}

func cloudDisplayTitle(it backend.CloudItem) string {
	if it.Title != "" {
		return it.Title
	}
	return it.FileName
}

// cloudCoverURL 优先用后端刮削/导入的封面，没有时回退曲库专辑封面。
func (a *App) cloudCoverURL(it backend.CloudItem, size int) string {
	if (it.HasCover || a.cloudCoverJustImported(it.Key)) && it.Key != "" && a.API != nil {
		return a.API.CloudCoverURL(it.Key)
	}
	return coverURL(it.AlbumPmid, it.AlbumMid, size)
}

// cloudEditDialog 手动修正曲名/歌手/专辑。后端会把这条记录标记为已编辑，
// 后续自动刮削不再覆盖。
func (a *App) cloudEditDialog(st *cloudState) {
	// open 信号常驻稳定，DialogBase 无条件挂载：开合完全交给 open 信号与
	// MyGo 的 showLayer Watch，不依赖根树重建来挂/摘对话框（开着时根重建已被压后）。
	open := st.editOpen()
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		ed := st.edit // 值拷贝拿定本层草稿的信号指针，不被后续替换串扰
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.45)))
		panel.Style(style.Width(420), style.Padding(18), style.Gap(12), style.Background(style.Palette.Surface), style.Radius(14),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 12, Blur: 36, Color: style.RGBA(0, 0, 0, 0.28)}))
		panel.Children(func() {
			ui.Text("编辑曲目信息").Style(style.FontSize(fz(15)), style.FontWeight(800))
			ui.TextInput(ed.title).Placeholder("曲名").Label("曲名").Style(style.Width(style.Fill))
			ui.TextInput(ed.artist).Placeholder("歌手").Label("歌手").Style(style.Width(style.Fill))
			ui.TextInput(ed.album).Placeholder("专辑").Label("专辑").Style(style.Width(style.Fill))
			ui.Row().Style(style.Justify(style.End), style.Gap(8)).Children(func() {
				plainBtn("取消", func() { open.Set(false) })
				primaryBtn("保存", func() {
					key, title, artist, album := ed.key, ed.title.Get(), ed.artist.Get(), ed.album.Get()
					open.Set(false)
					go func() {
						err := a.API.CloudMetaSet(key, title, artist, album)
						a.update(func() {
							if err != nil {
								st.authMsg = "保存失败：" + err.Error()
								return
							}
							a.refreshCloud(st)
						})
					}()
				})
			})
		})
	})
}

// importCloudLyric 选一个本地歌词文件导入（明文 LRC/QRC/TTML）。
func (a *App) importCloudLyric(st *cloudState, it backend.CloudItem) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "选择歌词文件",
			Filters: []mygo.FileFilter{{Name: "歌词", Extensions: []string{"lrc", "qrc", "ttml", "txt"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err == nil && len(data) > 512<<10 {
			err = errCloudLyricTooLarge
		}
		if err == nil {
			_, err = a.API.CloudLyricImport(it.Key, filepath.Base(paths[0]), data)
		}
		a.update(func() {
			if err != nil {
				st.authMsg = "导入歌词失败：" + err.Error()
				return
			}
			st.authMsg = "歌词已导入"
			a.refreshCloud(st)
			a.reloadCloudLyric(it.Key)
		})
	}()
}

func (a *App) revertCloudLyric(st *cloudState, it backend.CloudItem) {
	go func() {
		err := a.API.CloudLyricRevert(it.Key)
		a.update(func() {
			if err != nil {
				st.authMsg = "恢复歌词失败：" + err.Error()
				return
			}
			st.authMsg = "已恢复自动刮削歌词"
			a.refreshCloud(st)
			a.reloadCloudLyric(it.Key)
		})
	}()
}

// importCloudCover 选一张本地图片作为自定义封面。
func (a *App) importCloudCover(st *cloudState, it backend.CloudItem) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:   "选择封面图片",
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "gif", "webp"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(paths[0])
		if err == nil && len(data) > 8<<20 {
			err = errCloudCoverTooLarge
		}
		if err == nil {
			err = a.API.CloudCoverImport(it.Key, filepath.Base(paths[0]), data)
		}
		a.update(func() {
			if err != nil {
				st.authMsg = "导入封面失败：" + err.Error()
				return
			}
			st.authMsg = "封面已导入"
			a.noteCloudCoverImported(it.Key)
			a.refreshCloud(st)
			a.invalidate()
		})
	}()
}

// reloadCloudLyric 让正在播放的网盘曲目重新取歌词。导入/恢复歌词后，
// Player 里缓存的还是旧歌词，不刷新就要等下一首才看到变化。key 为空
// 表示不限定条目（刮削完成时整库都可能更新）。
func (a *App) reloadCloudLyric(key string) {
	cur, ok := a.PL.Current()
	if !ok || cur.CloudKey == "" {
		return
	}
	if key != "" && cur.CloudKey != key {
		return
	}
	// 新歌词的行数/时间轴可能变了，强制下一次构建重新跟一次当前句。
	a.lastLyricLine = -2
	a.lastInterludeOK, a.lastInterludeAnchor = false, 0
	a.PL.ReloadLyric()
}

var (
	errCloudLyricTooLarge = uiError("歌词文件超过 512 KiB")
	errCloudCoverTooLarge = uiError("封面文件超过 8 MiB")
)

// uiError 是给本地校验用的轻量错误（后端限制的同一口径）。
type uiError string

func (e uiError) Error() string { return string(e) }
