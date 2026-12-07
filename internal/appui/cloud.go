// 微云音乐网盘：授权、网盘库列表、刮削与播放。
//
// 数据全部来自内嵌后端：GET /cloud/library 合并 QQ 云盘匹配结果与本地
// 刮削状态；播放走 /stream/resolve 的 cloud_file_id 分支，QMCv1 解密与
// Range 中继都在后端完成。前端只负责把条目转换成播放器曲目。
package appui

import (
	"os"
	"path/filepath"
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

	items  []backend.CloudItem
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
	list          listState

	// 手动编辑曲目信息（后端 /cloud/meta/set，编辑后刮削不再覆盖）。
	edit cloudEditState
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

func newCloudEditState(key, title, artist, album string) cloudEditState {
	return cloudEditState{
		open:   ui.NewSignal(true),
		key:    key,
		title:  ui.NewSignal(title),
		artist: ui.NewSignal(artist),
		album:  ui.NewSignal(album),
	}
}

func (a *App) cloudView() {
	st := &a.cloud
	a.ensureCloud()

	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(14))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("音乐网盘").Style(style.FontSize(fz(24)), style.FontWeight(800))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

		if !a.PL.LoggedIn() {
			a.cloudNotice("登录 QQ 音乐后才能读取网盘列表。", "去登录", func() {
				a.Router.Push("/login")
			})
			return
		}

		// 微云 MCP 令牌是独立授权：QQ 登录只决定列表，播放还需要它。
		a.cloudAuthPanel(st)

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.loading && !st.loaded {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.err != "" {
			ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(12))
			linkButton("重试", func() {
				a.refreshCloud(st)
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.items) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(48)).Children(func() {
				ui.Icon(Icons["cloud"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted))
				ui.Text("网盘里还没有音乐文件").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
			})
			return
		}

		a.cloudScrapeLine(st)
		a.cloudList(st)
		a.cloudEditDialog(st)
	})
}

// cloudNotice 是一条带动作的提示。
func (a *App) cloudNotice(msg, action string, fn func()) {
	// TODO(mygo 1.0): .Style(style.Background(style.Palette.SurfaceHover.Alpha(0.55))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			st.items = lib.Items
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

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

	// TODO(mygo 1.0): .Style(style.Background(style.Palette.SurfaceHover.Alpha(0.5))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(14), style.Radius(10), style.Background(style.Palette.
		SurfaceHover.Alpha(0.5)), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		ui.Text("连接微云").Style(style.FontSize(fz(14)), style.FontWeight(700))
		ui.Text("授权后即可播放网盘文件；令牌只保存在本机。").
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))

		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			primaryBtn("打开授权页面", func() { a.startWeiyunAuth(st) })
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.authPolling {
				ui.Spinner()
				ui.Text("等待网页确认…").Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !st.authExpires.IsZero() && time.Now().Before(st.authExpires) {
			ui.Text("授权码有效期至 "+st.authExpires.Local().Format("15:04:05")).
				Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.authMsg != "" {
			ui.Text(st.authMsg).Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted), style.MaxLines(2))
		}

		ui.Divider()
		ui.Text("已有令牌？直接粘贴保存。").
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep st.tokenDraft in a *ui.Signal and pass it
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
	c := ui.Current()
	if st.authPolling {
		return
	}
	var start backend.WeiyunAuthStart
	var err error
	a.withAPILimit(func() { start, err = a.API.WeiyunAuthStart() })
	if err != nil {
		st.authMsg = "发起授权失败：" + err.Error()
		return
	}
	st.authURL = start.URL
	st.authExpires = time.Now().Add(time.Duration(start.ExpiresInSec) * time.Second)
	st.authMsg = ""
	if c != nil && start.URL != "" {
		c.OpenURL(start.URL)
	}
	a.pollWeiyunAuth(st, start.ExpiresInSec)
}

// pollWeiyunAuth 每 2 秒询问一次后端授权是否完成；409 是「网页上还没点」。
func (a *App) pollWeiyunAuth(st *cloudState, expiresInSec int) {
	if st.authPolling {
		return
	}
	st.authPolling = true
	a.invalidate()
	go func() {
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
					st.items = nil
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
	}()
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.stats.Scraped > 0 || st.stats.WithCover > 0 || st.stats.WithLyric > 0 {
		ui.Textf("已刮削 %d · 有封面 %d · 有歌词 %d · 可播 %d",
			st.stats.Scraped, st.stats.WithCover, st.stats.WithLyric, st.stats.Playable).
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

func (a *App) cloudList(st *cloudState) {
	c := ui.Current()
	t := c.Theme()
	if len(st.items) == 0 {
		ui.Text("网盘里还没有音乐文件").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
		return
	}
	sc := ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).TrackScroll(st.list.state())
	sc.Children(func() {
		for i := range st.items {
			i := i
			it := st.items[i]
			row := ui.Row().Style(style.Width(style.Fill), style.Height(58), style.Padding(0, 10, 0, 10), style.Gap(12), style.Align(style.Center), style.Radius(8)).Label(cloudDisplayTitle(it)).Style(hoverFade)
			cur, _ := a.PL.Current()
			isCur := cur.CloudKey != "" && cur.CloudKey == it.Key
			playing := isCur && a.PL.Playing()
			row.Children(func() {
				ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					if playing {
						ui.Icon(Icons["note"]).Style(style.FontSize(fz(15)), style.TextColor(style.Palette.Accent), style.AlignSelf(style.Center))
					} else {
						ui.Textf("%02d", i+1).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					}
				})
				if art := a.Covers.Get(a.cloudCoverURL(it, 300), a.invalidate); art != nil {
					ui.Image(art).Fit(ui.Cover).Style(style.Width(44), style.Height(44), style.Radius(6))
				} else {
					ui.Box().Style(style.Width(44), style.Height(44), style.Radius(6), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(Icons["note"]).Style(style.FontSize(fz(18)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					})
				}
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
			}
			row.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerPress || ev.Clicks != 2 {
					return
				}
				if !it.Playable {
					c.Toast("这条网盘记录没有可用的 file_id")
					return
				}
				a.playCloudSong(st, it)
			})
			row.ContextMenu(func(m *ui.Menu) {
				m.Item("播放").OnClick(func() {
					a.playCloudSong(st, it)
				})
				if it.Playable {
					song := cloudSong(it)
					m.Item("下一首播放").OnClick(func() {
						a.PL.EnqueueNext(song)
						c.Toast("已插队：" + cloudDisplayTitle(it))
					})
					m.Item("加入队列").OnClick(func() {
						a.PL.EnqueueMany([]player.Song{song})
						c.Toast("已加入队列")
					})
				}
				m.Separator()
				m.Item("编辑曲目信息").OnClick(func() {
					st.edit = newCloudEditState(it.Key, it.Title, it.Artist, it.Album)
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
		}
	})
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
	// TODO(mygo 1.0): .Style(style.BorderWidth(fg.Alpha(0.45))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(2, 8), style.Radius(999), style.BorderWidth(1), style.BorderColor(fg.Alpha(0.45)), style.Margin(0, 6, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .Style(style.TextColor(fg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(fz(10.5)), style.FontWeight(700), style.TextColor(fg))
	})
}

// playCloudSong 用「网盘中所有可播条目」作为队列起播，保证下一首仍有歌。
func (a *App) playCloudSong(st *cloudState, it backend.CloudItem) {
	songs := make([]player.Song, 0, len(st.items))
	start := 0
	for _, item := range st.items {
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
	ed := &st.edit
	if !ed.open.Get() {
		return
	}

	ui.DialogBase(ed.open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.45)))
		panel.Style(style.Width(420), style.Padding(18), style.Gap(12), style.Background(style.Palette.Surface), style.Radius(14),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 12, Blur: 36, Color: style.RGBA(0, 0, 0, 0.28)}))
		panel.Children(func() {
			ui.Text("编辑曲目信息").Style(style.FontSize(fz(15)), style.FontWeight(800))
			ui.TextInput(ed.title).Placeholder("曲名").Label("曲名").Style(style.Width(style.Fill))
			ui.TextInput(ed.artist).Placeholder("歌手").Label("歌手").Style(style.Width(style.Fill))
			ui.TextInput(ed.album).Placeholder("专辑").Label("专辑").Style(style.Width(style.Fill))
			ui.Row().Style(style.Justify(style.End), style.Gap(8)).Children(func() {
				plainBtn("取消", func() { ed.open.Set(false) })
				primaryBtn("保存", func() {
					key, title, artist, album := ed.key, ed.title.Get(), ed.artist.Get(), ed.album.Get()
					ed.open.Set(false)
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
	a.PL.ReloadLyric()
}

var (
	errCloudLyricTooLarge = uiError("歌词文件超过 512 KiB")
	errCloudCoverTooLarge = uiError("封面文件超过 8 MiB")
)

// uiError 是给本地校验用的轻量错误（后端限制的同一口径）。
type uiError string

func (e uiError) Error() string { return string(e) }
