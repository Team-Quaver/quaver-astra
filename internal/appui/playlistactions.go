package appui

import (
	"strings"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// playlistEditState 是歌单相关的三个模态框：新建歌单、重命名与删除确认。
//
// 菜单从任意页面都能打开它（歌曲右键、歌单卡片右键、正在播放页右键），
// 所以对话框挂在主界面根视图上，而不是某个页面的 Children 里——换页时
// 对话框不能跟着页面一起消失。
type playlistEditState struct {
	createOpen *ui.Signal[bool]
	name       *ui.Signal[string]
	song       player.Song
	hasSong    bool

	renameOpen   *ui.Signal[bool]
	renameName   *ui.Signal[string]
	renameTarget backend.SonglistSummary

	deleteOpen   *ui.Signal[bool]
	deleteTarget backend.SonglistSummary
}

// playlistEdit 懒建信号：测试里手工构造的 App 不会经过 initSignals。
func (a *App) playlistEdit() *playlistEditState {
	st := &a.playlistEditState
	if st.createOpen == nil {
		st.createOpen = ui.NewSignal(false)
	}
	if st.name == nil {
		st.name = ui.NewSignal("")
	}
	if st.renameOpen == nil {
		st.renameOpen = ui.NewSignal(false)
	}
	if st.renameName == nil {
		st.renameName = ui.NewSignal("")
	}
	if st.deleteOpen == nil {
		st.deleteOpen = ui.NewSignal(false)
	}
	return st
}

// addToPlaylistItems 填充「添加到歌单」子菜单：自建歌单列表 + 新建入口。
// 歌单歌曲右键与正在播放页右键共用它，两处能力不会各自漂移。
func (a *App) addToPlaylistItems(m *ui.Menu, song player.Song) {
	pls := a.PL.Playlists()
	if len(pls) == 0 {
		m.Item("没有创建的歌单").Disabled(true)
	}
	for _, pl := range pls {
		pl := pl
		m.Item(pl.Title).OnClick(func() {
			go func() {
				var err error
				a.withAPILimit(func() {
					err = a.API.SonglistAddSong(pl.DirID, pl.ID, song.SongID, song.SongType)
				})
				a.update(func() {
					if err != nil {
						a.pendingToast = "添加失败：" + err.Error()
					} else {
						a.pendingToast = "已添加到：" + pl.Title
					}
				})
			}()
		})
	}
	m.Separator()
	m.Item("加入至新建歌单").OnClick(func() {
		song := song
		a.openNewPlaylist(&song)
	})
}

// openNewPlaylist 打开新建歌单对话框；song 非 nil 时创建成功后顺手把歌加进去。
func (a *App) openNewPlaylist(song *player.Song) {
	st := a.playlistEdit()
	st.name.Set("")
	st.hasSong = song != nil
	if song != nil {
		st.song = *song
	} else {
		st.song = player.Song{}
	}
	st.createOpen.Set(true)
}

// submitNewPlaylist 创建歌单（可能随后加歌）。对话框先收起，失败用 toast 回执。
func (a *App) submitNewPlaylist() {
	st := a.playlistEdit()
	name := strings.TrimSpace(st.name.Get())
	if name == "" {
		return
	}
	st.createOpen.Set(false)
	song, hasSong := st.song, st.hasSong
	if a.API == nil {
		return
	}
	before := map[int64]bool{}
	for _, pl := range a.PL.Playlists() {
		before[pl.ID] = true
	}
	go func() {
		var created backend.SonglistCreated
		var err error
		a.withAPILimit(func() { created, err = a.API.SonglistCreate(name) })
		if err != nil {
			a.update(func() { a.pendingToast = "新建歌单失败：" + err.Error() })
			return
		}
		// 刷新歌单缓存，歌单页与后续「添加到歌单」菜单立刻能看到新歌单。
		a.PL.ReloadPlaylists()
		if created.DirID == 0 {
			// 后端没回 dirid 时，用刷新后的列表按新增 ID 认领一次。
			for _, pl := range a.PL.Playlists() {
				if !before[pl.ID] {
					created.DirID, created.ID, created.Title = pl.DirID, pl.ID, pl.Title
					break
				}
			}
		}
		title := strings.TrimSpace(created.Title)
		if title == "" {
			title = name
		}
		if hasSong && song.SongID != 0 {
			if created.DirID == 0 {
				// 新建成功但 ReloadPlaylists 没拿到新歌单的 dirid（列表刷新失败/
				// 上游没回 ID）：不能报「已新建歌单」假装歌曲也加进去了。
				a.update(func() {
					a.pendingToast = "已新建歌单《" + title + "》，但未能加入歌曲，请手动添加"
				})
				return
			}
			var addErr error
			a.withAPILimit(func() {
				addErr = a.API.SonglistAddSong(created.DirID, created.ID, song.SongID, song.SongType)
			})
			a.update(func() {
				if addErr != nil {
					a.pendingToast = "已新建歌单《" + title + "》，但添加歌曲失败：" + addErr.Error()
				} else {
					a.pendingToast = "已新建歌单并添加：" + song.DisplayName() + " → " + title
				}
			})
			return
		}
		a.update(func() { a.pendingToast = "已新建歌单：" + title })
	}()
}

// openRenamePlaylist 打开重命名歌单对话框，输入框预填当前名称。
func (a *App) openRenamePlaylist(pl backend.SonglistSummary) {
	st := a.playlistEdit()
	st.renameTarget = pl
	st.renameName.Set(pl.Title)
	st.renameOpen.Set(true)
}

// submitRenamePlaylist 提交重命名。对话框先收起，失败用 toast 回执。
func (a *App) submitRenamePlaylist() {
	st := a.playlistEdit()
	name := strings.TrimSpace(st.renameName.Get())
	target := st.renameTarget
	if name == "" || target.ID == 0 {
		return
	}
	if name == target.Title {
		st.renameOpen.Set(false)
		return
	}
	st.renameOpen.Set(false)
	if a.API == nil {
		return
	}
	go func() {
		var renamed backend.SonglistRenamed
		var err error
		a.withAPILimit(func() { renamed, err = a.API.SonglistRename(target.ID, name) })
		// 写后校验失败时上游可能已经改名；无论成败都拉一次列表，避免页面继续
		// 展示旧标题。失败时再丢掉详情缓存，下次进入会重新取。
		a.PL.ReloadPlaylists()
		a.update(func() {
			if err != nil {
				delete(a.playlist, target.ID)
				a.pendingToast = "重命名歌单失败：" + err.Error()
				return
			}
			title := strings.TrimSpace(renamed.Title)
			if title == "" {
				title = name
			}
			if page := a.playlist[target.ID]; page != nil {
				page.info.Title = title
			}
			a.pendingToast = "已重命名歌单：" + title
		})
	}()
}

// openDeletePlaylist 打开删除歌单的确认框（自建歌单才可删）。
func (a *App) openDeletePlaylist(pl backend.SonglistSummary) {
	st := a.playlistEdit()
	st.deleteTarget = pl
	st.deleteOpen.Set(true)
}

// confirmDeletePlaylist 删除当前确认框里的自建歌单。
func (a *App) confirmDeletePlaylist() {
	st := a.playlistEdit()
	target := st.deleteTarget
	st.deleteOpen.Set(false)
	if target.DirID == 0 || a.API == nil {
		return
	}
	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.SonglistDelete(target.DirID) })
		if err == nil {
			a.PL.ReloadPlaylists()
		}
		a.update(func() {
			if err != nil {
				a.pendingToast = "删除歌单失败：" + err.Error()
				return
			}
			// 页面缓存属于视图状态，只能在主线程改。
			delete(a.playlist, target.ID)
			a.pendingToast = "已删除歌单：" + target.Title
		})
	}()
}

// playlistDialogs 建三个全局模态框。新建/重命名框沿用网盘编辑框的样式
// （Surface + 圆角 + 柔和阴影）；删除是可撤销不了的确认，交给 AlertDialog
// 统一处理默认按钮与 Escape。
func (a *App) playlistDialogs() {
	st := a.playlistEdit()

	ui.DialogBase(st.createOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.45)))
		panel.Style(s.Width(400), s.Padding(18), s.Gap(12), s.Background(s.Palette.Surface), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.28)}))
		panel.Children(func() {
			ui.Text("新建歌单").Style(s.FontSize(fz(15)), s.FontWeight(800))
			if st.hasSong {
				ui.Text("创建后会把《"+st.song.DisplayName()+"》加入这个歌单").Style(s.FontSize(fz(11.5)), s.TextColor(s.Palette.TextMuted))
			}
			input := ui.TextInput(st.name)
			input.Placeholder("歌单名称").Label("歌单名称").Style(s.Width(s.Fill))
			input.OnSubmit(func() { a.submitNewPlaylist() })
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				plainBtn("取消", func() { st.createOpen.Set(false) })
				primaryBtn("创建", func() { a.submitNewPlaylist() })
			})
		})
	})

	ui.DialogBase(st.renameOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.45)))
		panel.Style(s.Width(400), s.Padding(18), s.Gap(12), s.Background(s.Palette.Surface), s.Radius(14),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Shadow(s.BoxShadow{Y: 12, Blur: 36, Color: s.RGBA(0, 0, 0, 0.28)}))
		panel.Children(func() {
			ui.Text("重命名歌单").Style(s.FontSize(fz(15)), s.FontWeight(800))
			input := ui.TextInput(st.renameName)
			input.Placeholder("歌单名称").Label("歌单名称").Style(s.Width(s.Fill))
			input.OnSubmit(func() { a.submitRenamePlaylist() })
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				plainBtn("取消", func() { st.renameOpen.Set(false) })
				primaryBtn("保存", func() { a.submitRenamePlaylist() })
			})
		})
	})

	ui.AlertDialog(st.deleteOpen, "删除歌单",
		"确定删除「"+st.deleteTarget.Title+"」？删除后不可恢复。",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: "删除", Destructive: true, OnClick: a.confirmDeletePlaylist},
	)
}
