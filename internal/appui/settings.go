package appui

import (
	"runtime"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/audio"
	"github.com/Team-Quaver/quaver-astra/internal/audio/fade"
	mpvaudio "github.com/Team-Quaver/quaver-astra/internal/audio/mpv"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsState struct {
	tab *ui.Signal[int]

	// 播放后端自检要 dlopen FFmpeg / 连 PipeWire，不能每帧跑也不能在视图
	// 线程同步跑；关于页按缓存展示，过期后在后台探测、回来 update 回填。
	backendStatus     audio.Status
	backendStatusAt   time.Time
	backendStatusBusy bool

	// mpv 定位结果也走同一套后台探测缓存：ProbeMPV 会碰文件系统，不能让
	// 每帧构建阻塞在磁盘/环境探测上。
	mpvInfo     mpvaudio.MPVInfo
	mpvInfoAt   time.Time
	mpvInfoBusy bool

	// 本地音乐缓存面板的状态（占用/上限/回执），见 localcache.go。
	localCache localCacheState

	// 自定义字体输入框的草稿；TextInput 需要跨帧稳定地持有可编辑字符串。
	fontDraft         string
	lyricFontDraft    string
	accentDraft       s.Color
	accentSig         *ui.Signal[s.Color]
	fontDraftSig      *ui.Signal[string]
	lyricFontDraftSig *ui.Signal[string]
	draftsLoaded      bool
	switches          map[string]*ui.Signal[bool]
	scroll            *ui.ScrollState
	scrollTab         int
}

func (st *settingsState) switchSig(label string, v bool) *ui.Signal[bool] {
	if st.switches == nil {
		st.switches = map[string]*ui.Signal[bool]{}
	}
	sig := st.switches[label]
	if sig == nil {
		sig = ui.NewSignal(v)
		st.switches[label] = sig
	}
	return sig
}

func (st *settingsState) tabSig() *ui.Signal[int] {
	if st.tab == nil {
		st.tab = ui.NewSignal(0)
	}
	return st.tab
}

type themeOption struct {
	key  string
	name string
}

var themeNames = []themeOption{
	{themeSystem, "跟随系统"},
	{themeLight, "浅色"},
	{themeDark, "深色"},
}

// 浅色/深色主题的可选变体，显示在主题按钮下方的两个下拉菜单里。跟随
// 系统时，桌面切到深色就使用「深色主题」，切回浅色就使用「浅色主题」。
var lightThemeModes = []themeOption{
	{lightPalettePaper, "暖灰纸面"},
	{lightPaletteWhite, "纯白"},
}

var darkThemeModes = []themeOption{
	{darkPaletteInk, "深墨"},
	{darkPaletteOLED, "纯黑（OLED）"},
}

var accentModeNames = []struct {
	key  string
	name string
}{
	{"default", "默认青色"},
	{"cover", "封面颜色"},
	{"system", "系统颜色"},
	{"custom", "自定义"},
}

// 设置页四个 tab 的下标。测试与快捷键录制状态判定都按名字取，
// 不要再散一遍魔法数字（多一个 tab 就把「关于」指错页）。
const (
	appearanceTab = iota
	playbackTab
	// hotkeysTab 是「设置 → 快捷键」，见 hotkeys_settings.go。
	hotkeysTab
	aboutTab
)

// mpvStatus 缓存 mpv 定位结果（5 秒），设置页两个 tab 共用。探测在后台
// goroutine 里跑，视图只读缓存值，回来再 update 重建。
func (a *App) mpvStatus() mpvaudio.MPVInfo {
	st := &a.settings
	if !st.mpvInfoBusy && (st.mpvInfoAt.IsZero() || time.Since(st.mpvInfoAt) > 5*time.Second) {
		st.mpvInfoBusy = true
		go func() {
			info := mpvaudio.MPVInfoFor()
			a.update(func() {
				st.mpvInfo = info
				st.mpvInfoAt = time.Now()
				st.mpvInfoBusy = false
			})
		}()
	}
	return st.mpvInfo
}

// ensureBackendStatus 在后台刷新 Liino 能力自检（dlopen FFmpeg + 枚举输出
// 驱动），缓存 5 秒。视图体不能同步调用 audio.NewStatus()：冷缓存下整帧都会
// 被 dlopen/设备枚举卡住。
func (a *App) ensureBackendStatus() audio.Status {
	st := &a.settings
	if !st.backendStatusBusy && (st.backendStatusAt.IsZero() || time.Since(st.backendStatusAt) > 5*time.Second) {
		st.backendStatusBusy = true
		go func() {
			status := audio.NewStatus()
			a.update(func() {
				st.backendStatus = status
				st.backendStatusAt = time.Now()
				st.backendStatusBusy = false
			})
		}()
	}
	return st.backendStatus
}

func (a *App) settingsView() {
	c := ui.Current()
	st := &a.settings
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	if !st.draftsLoaded {
		st.fontDraft = a.Conf.String("Style.FontCustom", "")
		st.lyricFontDraft = a.Conf.String("Style.LyricFontCustom", "")
		st.accentDraft = defaultAccent
		if custom, ok := parseAccentColor(a.Conf.String(accentCustomKey, "")); ok {
			st.accentDraft = custom
		}
		st.draftsLoaded = true
	}

	a.pageEnter(ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 24, 24), s.Gap(14))).Children(func() {
		ui.Text("设置").Style(s.FontSize(fz(24)), s.FontWeight(800))
		ui.Tabs(st.tabSig(), "外观", "播放", "快捷键", "关于")
		tab := ui.Untrack(func() int { return st.tabSig().Get() })
		if tab != st.scrollTab {
			st.scroll = ui.NewScrollState()
			st.scrollTab = tab
		}
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).TrackScroll(scrollState(&st.scroll)).Children(func() {
			switch tab {
			case appearanceTab:
				a.settingsAppearance(t)
			case playbackTab:
				a.settingsPlayback(t)
			case hotkeysTab:
				a.hotkeysSettings(t)
			default:
				a.settingsAbout(t)
			}
		})
	})
}

func (a *App) settingsAppearance(t *ui.Theme) {
	st := &a.settings
	ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.MaxWidth(560)).Children(func() {
		ui.Text("主题").Style(s.FontSize(fz(14)), s.FontWeight(700))
		cur := themeMode(a.Conf.String("Style.Theme", themeSystem))
		ui.Row().Style(s.Gap(8)).Children(func() {
			for _, th := range themeNames {
				btn := ui.ButtonBase().Style(s.Padding(8, 14), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade, s.Hover(s.Background(t.SurfaceHover)))
				btn.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						a.themeModeSwatch(t, th)
						ui.Text(th.name).Style(s.FontSize(fz(13)))
					})
				})
				if cur == th.key {
					btn.Style(s.Background(t.Accent.Alpha(0.14)))
					btn.Style(s.TextColor(t.Accent))
				}
				btn.OnClick(func() {
					a.setTheme(th.key)
				})
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.End)).Children(func() {
			a.themeVariantSetting(t, "浅色主题", lightPaletteKey, lightThemeModes)
			a.themeVariantSetting(t, "深色主题", darkPaletteKey, darkThemeModes)
		})
		ui.Text("托盘图标").Style(s.FontSize(fz(14)), s.FontWeight(700))
		trayLabels := make([]string, len(trayIconModes))
		curTrayKey := a.Conf.String(trayIconKey, "auto")
		curTrayLabel := trayIconModes[0].label
		for i, mode := range trayIconModes {
			trayLabels[i] = mode.label
			if mode.key == curTrayKey {
				curTrayLabel = mode.label
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			curTrayLabelSel := ui.NewSignal(curTrayLabel)
			open := a.selectOpen("trayIcon")
			defer a.watchSelectClose(open)
			sel := ui.SelectOpen(curTrayLabelSel, open, trayLabels).Style(s.Width(280))
			sel.OnChange(func() {
				for _, mode := range trayIconModes {
					if mode.label == curTrayLabelSel.Get() {
						a.Conf.Set(trayIconKey, mode.key)
						a.updateTrayIcon()
						break
					}
				}
			})
			ui.Text("自动会跟随桌面明暗；识别不准或图标看不清时，可手动指定。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		})

		ui.Text("高亮配色").Style(s.FontSize(fz(14)), s.FontWeight(700))
		a.accentSetting(t)

		ui.Text("字体").Style(s.FontSize(fz(14)), s.FontWeight(700))

		// 字体模式与自定义 family list。system 映射到 Fontconfig 的默认
		// sans-serif，避免 MyGo 的 system-ui 展开导致 CJK fallback 错选日文字体。
		if st.fontDraftSig == nil {
			st.fontDraftSig = ui.NewSignal(st.fontDraft)
		}
		if st.lyricFontDraftSig == nil {
			st.lyricFontDraftSig = ui.NewSignal(st.lyricFontDraft)
		}
		a.fontSettingRow(t, "界面字体", "Style.FontMode", "Style.FontCustom", st.fontDraftSig)
		a.fontSettingRow(t, "歌词字体", "Style.LyricFontMode", "Style.LyricFontCustom", st.lyricFontDraftSig)

		ui.Text("自定义字体填写字体 family 名，可用逗号写多个候选，例如「Noto Sans CJK SC, sans-serif」。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))

		// 歌词辅助行三档：翻译优先 / 音译优先 / 关闭。翻译与音译共用歌词下方
		// 那一行，互斥显示；本行缺首选那一路时自动回落另一路。
		auxIDs := []string{"off", "translation", "romanization"}
		auxLabels := []string{"关闭", "翻译优先", "音译优先"}
		curAux := a.PL.LyricAuxMode()
		curAuxLabel := auxLabels[0]
		for i, id := range auxIDs {
			if id == curAux {
				curAuxLabel = auxLabels[i]
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("歌词辅助行").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			curAuxLabelSel := ui.NewSignal(curAuxLabel)
			open := a.selectOpen("lyricAux")
			defer a.watchSelectClose(open)
			sel := ui.SelectOpen(curAuxLabelSel, open, auxLabels).Style(s.Width(280))
			sel.OnChange(func() {
				for i, label := range auxLabels {
					if label == curAuxLabelSel.Get() {
						a.PL.SetLyricAuxMode(auxIDs[i])
						break
					}
				}
			})
			ui.Text("翻译优先时缺翻译回落音译；音译优先时缺音译回落翻译。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		})

		// 正在播放页歌词动效两档：KTV 扫色 / 淡显高亮（整词渐亮）。
		motionLabels := []string{"KTV 模式", "淡显高亮模式"}
		curMotionLabel := motionLabels[0]
		if a.Conf.String("Style.LyricMotion", lyricMotionKTV) == lyricMotionFade {
			curMotionLabel = motionLabels[1]
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("歌词动效").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			curMotionLabelSel := ui.NewSignal(curMotionLabel)
			open := a.selectOpen("lyricMotion")
			defer a.watchSelectClose(open)
			sel := ui.SelectOpen(curMotionLabelSel, open, motionLabels).Style(s.Width(280))
			sel.OnChange(func() {
				if curMotionLabelSel.Get() == motionLabels[1] {
					a.Conf.Set("Style.LyricMotion", lyricMotionFade)
				} else {
					a.Conf.Set("Style.LyricMotion", lyricMotionKTV)
				}
			})
		})

		// 系统媒体控件（MPRIS）的扩展元数据 xesam:asText。QRC/TTML 解析后
		// 与 LRC 同形，切格式只重排内存歌词，不重新拉取。
		mprisLabels := []string{"LRC（带时间戳）", "纯文本"}
		curMprisLabel := mprisLabels[1]
		if a.PL.MprisLrc() {
			curMprisLabel = mprisLabels[0]
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("系统媒体控件歌词").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			curMprisLabelSel := ui.NewSignal(curMprisLabel)
			open := a.selectOpen("mprisLrc")
			defer a.watchSelectClose(open)
			sel := ui.SelectOpen(curMprisLabelSel, open, mprisLabels).Style(s.Width(280))
			sel.OnChange(func() {
				a.PL.SetMprisLrc(curMprisLabelSel.Get() == mprisLabels[0])
			})
			ui.Text("LRC 供会解析时间戳的媒体控件跟随进度；纯文本适合只按原样展示歌词的控件。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		})

		ui.Divider()

		ui.Text("关闭窗口行为").Style(s.FontSize(fz(14)), s.FontWeight(700))
		closeActions := []struct{ key, label string }{
			{"tray", "关闭窗口"},
			{"quit", "退出应用"},
		}
		closeLabels := []string{closeActions[0].label, closeActions[1].label}
		closeKey := a.Conf.String("Window.CloseAction", "tray")
		closeLabel := closeActions[0].label
		for _, action := range closeActions {
			if action.key == closeKey {
				closeLabel = action.label
				break
			}
		}
		closeLabelSel := ui.NewSignal(closeLabel)
		open := a.selectOpen("closeAction")
		defer a.watchSelectClose(open)
		cs := ui.SelectOpen(closeLabelSel, open, closeLabels).Style(s.Width(280))
		cs.OnChange(func() {
			for _, action := range closeActions {
				if action.label == closeLabelSel.Get() {
					a.Conf.Set("Window.CloseAction", action.key)
					break
				}
			}
		})
		ui.Text("「关闭窗口」收进托盘，音乐继续播放；「退出应用」关闭窗口并退出 Quaver Astra。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
	})
}

// accentSetting 提供默认青色、封面取色、GTK/系统色与自定义色四种来源。
func (a *App) accentSetting(t *ui.Theme) {
	c := ui.Current()
	mode := a.accentMode()
	ui.Row().Style(s.Gap(8)).Children(func() {
		for _, option := range accentModeNames {
			btn := ui.ButtonBase().Style(s.Padding(8, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade, s.Hover(s.Background(t.SurfaceHover)))
			btn.Children(func() { ui.Text(option.name).Style(s.FontSize(fz(12.5))) })
			if mode == option.key {
				btn.Style(s.Background(t.Accent.Alpha(0.14)))
				btn.Style(s.TextColor(t.Accent))
			}
			btn.OnClick(func() {
				a.Conf.Set(accentModeKey, option.key)
				a.invalidate()
			})
		}
	})

	switch mode {
	case "system":
		// 系统高亮色只在建这一行时取一次；外观变化会重设主题并重建设置页，
		// 这里显式 Untrack，避免被报成绑定外的信号读取。
		system := ui.Untrack(func() s.Color { return c.Preferences().Accent })
		if system.A == 0 {
			ui.Text("当前系统/GTK 主题未提供高亮色，已回退到默认青色。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		} else {
			system.A = 255
			ui.Text("已读取系统/GTK 高亮色 "+colorHex(system)).
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		}
	case "custom":
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			st := &a.settings
			if st.accentSig == nil {
				st.accentSig = ui.NewSignal(st.accentDraft)
			}
			ui.Text("自定义颜色").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			well := ui.ColorWell(st.accentSig).Label("自定义高亮颜色")
			well.OnChange(func() {
				st.accentDraft = st.accentSig.Get()
				st.accentDraft.A = 255
				a.Conf.Set(accentCustomKey, colorHex(st.accentDraft))
				a.invalidate()
			})
			ui.Text(colorHex(a.settings.accentDraft)).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		})
	}
}

// fontSettingRow 是一组字体模式选择；custom 模式展开 family list 输入框。
func (a *App) fontSettingRow(t *ui.Theme, title, modeKey, customKey string, draft *ui.Signal[string]) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(title).Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
		mode := a.Conf.String(modeKey, "system")
		label := "系统"
		options := make([]string, 0, len(fontModeNames))
		for _, option := range fontModeNames {
			options = append(options, option.label)
			if option.key == mode {
				label = option.label
			}
		}
		labelSel := ui.NewSignal(label)
		open := a.selectOpen("font:" + modeKey)
		defer a.watchSelectClose(open)
		sel := ui.SelectOpen(labelSel, open, options).Style(s.Width(280))
		sel.OnChange(func() {
			for _, option := range fontModeNames {
				if option.label == labelSel.Get() {
					a.Conf.Set(modeKey, option.key)
					a.invalidate()
					break
				}
			}
		})
		if a.Conf.String(modeKey, "system") == "custom" {
			in := ui.TextInput(draft).Placeholder("例如：Noto Sans CJK SC").Label("自定义字体 family").Style(s.Width(280))
			in.OnChange(func() {
				a.Conf.Set(customKey, draft.Get())
				a.invalidate()
			})
		}
	})
}

func (a *App) settingsPlayback(t *ui.Theme) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.MaxWidth(560)).Children(func() {
		// 播放后端：默认 Liino 进程内原生播放；MPV 作为兼容性兜底，
		// 切换立即生效（正在播放时从当前进度重新取流）。
		ui.Text("播放后端").Style(s.FontSize(fz(14)), s.FontWeight(700))
		a.prefRow("使用 MPV 作为播放后端", func() bool {
			return a.mpvBackendEnabled()
		}, a.setMPVBackend)
		if liinoExperimental() {
			ui.Text("macOS 默认使用 mpv 子进程；Liino 在 macOS 上属于实验性后端，"+
				"关闭开关后会切回 Liino，遇到播放异常可重新打开。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		} else {
			ui.Text("默认为 Quaver Liino 播放后端，以提供良好的集成，打开后使用 MPV 子进程作为播放后端（兼容模式）。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		}
		if a.mpvBackendEnabled() {
			info := a.mpvStatus()
			if info.OK {
				ui.Text("已检测到 mpv："+info.Path+"（"+info.Detail+"）").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				ui.Text(info.Detail).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			}
		}

		// 淡入淡出：起播淡入 + 暂停/停止/切歌淡出。mpv 与 Liino 共用同一套
		// 振幅包络（0s 档位就是真正的硬切）。
		ui.Text("淡入淡出").Style(s.FontSize(fz(14)), s.FontWeight(700))
		curFade := fade.Lookup(a.Conf.String(fade.ConfigKey, fade.DefaultPreset))
		fadeLabels := make([]string, 0, len(fade.Presets))
		for _, preset := range fade.Presets {
			fadeLabels = append(fadeLabels, preset.Label)
		}
		fadeLabel := curFade.Label
		fadeLabelSel := ui.NewSignal(fadeLabel)
		open := a.selectOpen("fade")
		defer a.watchSelectClose(open)
		fs := ui.SelectOpen(fadeLabelSel, open, fadeLabels).Style(s.Width(280))
		fs.OnChange(func() {
			for _, preset := range fade.Presets {
				if preset.Label == fadeLabelSel.Get() {
					a.PL.SetFadePreset(preset.Key)
					a.invalidate()
					break
				}
			}
		})
		ui.Divider()

		// PipeWire 自适应采样率只属于 Liino 的 Linux 输出；mpv 走自己的
		// 重采样配置，不在这里展示互不相干的开关。
		if runtime.GOOS == "linux" && !a.mpvBackendEnabled() {
			ui.Text("PipeWire 采样率").Style(s.FontSize(fz(14)), s.FontWeight(700))
			a.prefRow("跟随曲目采样率（自适应）", func() bool {
				return a.Conf.Bool(adaptiveRateKey, false)
			}, func(v bool) {
				a.Conf.Set(adaptiveRateKey, v)
				a.applyRatePolicy()
				a.invalidate()
			})
			ui.Text("开启后不再固定重采样到 48 kHz，解码、DSP、缓冲与 PipeWire 流都跟随当前曲目"+
				"采样率；切换在下一首生效，不会打断正在播放的声音。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(3))
			if a.Conf.Bool(adaptiveRateKey, false) {
				a.prefRow("同时切换声卡时钟（node.rate）", func() bool {
					return a.Conf.Bool(switchDeviceRateKey, false)
				}, func(v bool) {
					a.Conf.Set(switchDeviceRateKey, v)
					a.applyRatePolicy()
					a.invalidate()
				})
				ui.Text("让 PipeWire 把硬件时钟切到曲目采样率（需 default.clock.allowed-rates 允许）；"+
					"部分设备切换时会短暂停顿，关闭则由 PipeWire 重采样。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(3))
			}

			ui.Divider()
		}

		// 默认音质：id 与展示标签平行数组，平铺成按钮组而不是下拉菜单。
		ui.Text("音质").Style(s.FontSize(fz(14)), s.FontWeight(700))
		ids, labels := tierLabels(a.PL.TierTable(), nil)
		cur := a.Conf.String(player.DefaultQualityKey, "")
		if cur == "" || cur == "auto" {
			cur = a.PL.HighestAllowedQuality()
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			for i, id := range ids {
				btn := ui.ButtonBase().Style(s.Padding(8, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade, s.Hover(s.Background(t.SurfaceHover)))
				btn.Children(func() { ui.Text(labels[i]).Style(s.FontSize(fz(12.5))) })
				if id == cur {
					btn.Style(s.Background(t.Accent.Alpha(0.14)))
					btn.Style(s.TextColor(t.Accent))
				}
				btn.OnClick(func() {
					a.Conf.Set(player.DefaultQualityKey, id)
					a.invalidate()
				})
			}
		})

		a.prefRow("回退到全景声（含 7.1 / 5.1，不推荐）", func() bool { return a.Conf.Bool("Quality.FallbackToQMAtmos", false) },
			func(v bool) { a.Conf.Set("Quality.FallbackToQMAtmos", v) })
		ui.Text("关闭后自动选档与降档都跳过全景声（7.1 / 5.1），不影响臻品音质 2.0；手动选择仍然生效。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))

		ui.Divider()

		// 杂项：上报听歌时长与本地缓存，和音质/回退策略分开。
		ui.Text("杂项").Style(s.FontSize(fz(14)), s.FontWeight(700))
		a.prefRow("上报每日听歌音响力", func() bool {
			return a.Conf.Bool(player.ReportListenTimeKey, player.ReportListenTimeDefault)
		}, func(v bool) { a.Conf.Set(player.ReportListenTimeKey, v) })
		// 本地音乐缓存：播放过的整曲加密落盘（平台缓存目录下的 music/，
		// 位置可自定义），弱网重播免回源。密钥拆成磁盘半种 + 前端半种，
		// 只拿磁盘解不开。
		a.localCacheStatusRow(t)

		ui.Divider()

		// 上一首按钮
		ui.Text("上一首按钮").Style(s.FontSize(fz(14)), s.FontWeight(700))
		prevKeys := []string{"replay", "previous"}
		prevLabels := []string{"重放当前曲", "跳到上一首"}
		curPrev := a.Conf.String("Playing.PrevReplay", "replay")
		curPrevLabel := prevLabels[0]
		for i, k := range prevKeys {
			if k == curPrev {
				curPrevLabel = prevLabels[i]
			}
		}
		curPrevLabelSel := ui.NewSignal(curPrevLabel)
		openPrev := a.selectOpen("prevReplay")
		defer a.watchSelectClose(openPrev)
		ps := ui.SelectOpen(curPrevLabelSel, openPrev, prevLabels).Style(s.Width(280))
		ps.OnChange(func() {
			for i, l := range prevLabels {
				if l == curPrevLabelSel.Get() {
					a.Conf.Set("Playing.PrevReplay", prevKeys[i])
					break
				}
			}
		})

		ui.Divider()

		// 播放期间阻止系统睡眠；屏幕熄灭与锁屏策略不受影响。
		ui.Text("播放音频时睡眠禁止").Style(s.FontSize(fz(14)), s.FontWeight(700))
		a.prefRow("播放期间阻止系统睡眠", func() bool {
			return a.Conf.Bool(sleepInhibitKey, true)
		}, func(v bool) {
			a.Conf.Set(sleepInhibitKey, v)
			a.syncSleep()
		})
		ui.Text("暂停或停止即恢复正常睡眠策略；屏幕仍会按系统电源计划熄灭。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
	})
}

func (a *App) settingsAbout(t *ui.Theme) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.MaxWidth(560)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Image(appIconSVG).Fit(ui.Contain).Style(s.Width(56), s.Height(56))
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text("Quaver Astra").Style(s.FontSize(fz(16)), s.FontWeight(800))
					ui.Text("（"+a.versionLabel()+"）").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
				})
				ui.Text("现代，流畅的 Q 音第三方客户端，现已轻装上阵")
			})
		})

		ui.Divider()

		// 播放后端：默认 Liino 在进程内解码、直连系统音频；用户在设置 →
		// 播放里打开 MPV 后，这里改为展示 mpv 子进程的定位结果。
		ui.Text("播放后端").Style(s.FontSize(fz(14)), s.FontWeight(700))
		if a.mpvBackendEnabled() {
			info := a.mpvStatus()
			label := "mpv"
			if ver := a.PL.EngineVersion(); ver != "" {
				label = ver
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				dot := ui.Box().Style(s.Width(8), s.Height(8)).Style(s.Radius(4))
				if info.OK {
					dot.Style(s.Background(s.Hex("#2ea043")))
				} else {
					dot.Style(s.Background(s.Hex("#e81123")))
				}
				ui.Text(label).Style(s.FontSize(fz(13)))
				ui.Text("MPV 子进程模式").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted))
				ui.Spacer()
				ui.Text("mpv 解码 · 独立进程").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
			if info.OK {
				ui.Text(info.Path).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
				ui.Text(info.Detail).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				ui.Text(info.Detail).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(4))
			}
			if liinoExperimental() {
				ui.Text("可在设置 → 播放中随时切回 Liino（macOS 上为实验性后端）。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				ui.Text("可在设置 → 播放中随时切回 Liino。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			}
		} else {
			st := a.ensureBackendStatus()
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				dot := ui.Box().Style(s.Width(8), s.Height(8)).Style(s.Radius(4))
				if st.OK {
					dot.Style(s.Background(s.Hex("#2ea043")))
				} else {
					dot.Style(s.Background(s.Hex("#e81123")))
				}
				ui.Text("Liino").Style(s.FontSize(fz(13)))
				ui.Text("Native 原生模式").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted))
				if liinoExperimental() {
					badge := ui.Badge("实验性")
					badge.Style(s.Background(s.Hex("#d29922").Alpha(0.16))).Style(s.TextColor(s.Hex("#d29922")))
				}
				ui.Spacer()
				ui.Text("进程内解码 · 直连系统音频").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
			if st.OK {
				ui.Text("解码："+st.Decoder).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
				ui.Text("输出："+st.Driver).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				ui.Text(st.Detail).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(4))
				for _, line := range append(st.DecoderAll, st.DriverAll...) {
					ui.Text(line).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
				}
			}
			if runtime.GOOS == "linux" {
				ui.Text("Linux 需要系统安装 FFmpeg 运行库与 PipeWire 才能播放。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			}
		}

		ui.Divider()

		a.settingsUpdate(t)

		// 账号相关动作（退出登录、清除凭证）不在这里：它们属于「个人中心」，
		// 从顶栏头像进去。关于页只讲这个应用本身与更新。
	})
}

// themeSwatchCircle 是设置页主题区里的圆形颜色预览（16px 圆）。
func themeSwatchCircle(t *ui.Theme) ui.Element {
	return ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(999), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(t.Border))
}

// themeModeSwatch 是主题模式按钮前的圆形预览：跟随系统 = 半黑半白硬边圆；
// 浅色 = 当前所选浅色变体的底色；深色 = 当前所选深色变体的底色。颜色全部
// 取自 theme.go 的调色板。
func (a *App) themeModeSwatch(t *ui.Theme, opt themeOption) ui.Element {
	swatch := themeSwatchCircle(t)
	swatch.Label("主题预览：" + opt.name)
	switch opt.key {
	case themeSystem:
		swatch.Style(ui.GradientFill(ui.LinearGradient{
			Stops: []ui.GradientStop{
				{Color: palWhite.bg, At: 0},
				{Color: palWhite.bg, At: 0.5},
				{Color: palOLED.bg, At: 0.5},
				{Color: palOLED.bg, At: 1},
			},
			Angle: 90,
		}))
	case themeLight:
		if a.lightPalette() == lightPaletteWhite {
			swatch.Style(s.Background(palWhite.bg))
		} else {
			swatch.Style(s.Background(palLight.bg))
		}
	case themeDark:
		if a.darkPalette() == darkPaletteOLED {
			swatch.Style(s.Background(palOLED.bg))
		} else {
			swatch.Style(s.Background(palDark.bg))
		}
	}
	return swatch
}

// themeVariantColor 返回浅色/深色变体选项前的圆形色块颜色。
func themeVariantColor(key string) s.Color {
	switch key {
	case lightPalettePaper:
		return palLight.bg
	case lightPaletteWhite:
		return palWhite.bg
	case darkPaletteInk:
		return palDark.bg
	case darkPaletteOLED:
		return palOLED.bg
	}
	return palLight.bg
}

// themeVariantSwatch 是变体列表选项前的圆形色块。
func themeVariantSwatch(t *ui.Theme, opt themeOption) ui.Element {
	swatch := themeSwatchCircle(t)
	swatch.Label("主题变体色块：" + opt.name)
	swatch.Style(s.Background(themeVariantColor(opt.key)))
	return swatch
}

// themeVariantSetting 是浅色/深色主题的变体列表：每个选项前带对应底色
// 的圆形色块，选中态与主题模式按钮一致（强调色底 + 强调色字）。
func (a *App) themeVariantSetting(t *ui.Theme, title, key string, modes []themeOption) {
	curKey := a.Conf.String(key, modes[0].key)
	ui.Column().Style(s.Width(220), s.Gap(6)).Children(func() {
		ui.Text(title).Style(s.FontSize(fz(13)), s.TextColor(t.TextMuted))
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			for _, mode := range modes {
				m := mode
				btn := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade, s.Hover(s.Background(t.SurfaceHover)))
				btn.Label(m.name)
				btn.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						themeVariantSwatch(t, m)
						ui.Text(m.name).Style(s.FontSize(fz(12.5)))
					})
				})
				if m.key == curKey {
					btn.Style(s.Background(t.Accent.Alpha(0.14)))
					btn.Style(s.TextColor(t.Accent))
				}
				btn.OnClick(func() {
					a.setThemePalette(key, m.key)
				})
			}
		})
	})
}

// setTheme 写回外观设置。
//
// 关键：应用自己的明暗由 App.appearance（读 Style.Theme）决定，不走
// mygo.Theme.IsDark()。根因是 mygo 的 Linux 后端：
//
//	SetSource("light") 只清了 GTK 的 gtk-application-prefer-dark-theme，
//	紧接着 IsDark() 又去问 XDG portal 的 color-scheme——深色桌面上 portal
//	说是深色，于是「强制浅色」被 portal 覆盖，浅色模式完全无法生效
//	（darwin / windows 后端没有这个问题）。
//
// 所以这里对桌面说的 SetSource 只是「尽力而为」（让原生窗口底色/标题栏
// 尽量跟上），真正的明暗一律看 a.appearance / a.dark。
func (a *App) setTheme(key string) {
	a.Conf.Set("Style.Theme", key)
	a.themeChanged()
}

// setThemePalette 写回浅色或深色主题的变体（纯白 / 纯黑 OLED）。
func (a *App) setThemePalette(key, value string) {
	a.Conf.Set(key, value)
	a.themeChanged()
}

// themeChanged 在主题模式或变体变化后刷新原生窗口底色、封面取色与界面。
func (a *App) themeChanged() {
	a.ApplyThemeSource()
	// 托盘图标不跟应用主题走，但部分平台的兜底路径会读 MyGo 的明暗；
	// 切换后重新评估一次，避免图标停在旧外观。
	a.updateTrayIcon()
	// 明暗切换后封面取色结果要按新明暗重新映射。
	if res, ok := a.tint.result(); ok {
		a.tint.set(res, a.appearance())
	}
	_ = a.ApplyWindowBackground()
	a.invalidate()
}

// tierLabels 把档位表摊平成「id 列表 + 展示标签列表」，供默认音质选择器与
// 档位弹出菜单共用。
// available 非 nil 时只保留该曲实际拥有的档位；nil 表示详情还没拿到，
// 先退回完整档位表。
func tierLabels(tt *player.TierTable, available []string) ([]string, []string) {
	tiers := []player.Tier{
		{ID: "flac", Label: "FLAC 无损", Rank: 40},
		{ID: "320", Label: "320K MP3", Rank: 20},
		{ID: "128", Label: "128K MP3", Rank: 10},
	}
	if tt != nil && len(tt.Tiers) > 0 {
		tiers = tt.Tiers
	}
	ids := make([]string, 0, len(tiers))
	labels := make([]string, 0, len(tiers))
	var allowed map[string]bool
	if available != nil {
		allowed = make(map[string]bool, len(available))
		for _, id := range available {
			allowed[id] = true
		}
	}
	for _, tier := range tiers {
		if allowed != nil && !allowed[tier.ID] {
			continue
		}
		ids = append(ids, tier.ID)
		label := tier.Label
		if tier.Locked {
			label += " 🔒"
		}
		labels = append(labels, label)
	}
	return ids, labels
}

// prefRow 是一行“标签 + 开关”。
func (a *App) prefRow(label string, get func() bool, set func(bool)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.FontSize(fz(13)), s.Grow(1))
		v := a.settings.switchSig(label, get())
		// 开关自己不再画一遍名字：左边那行文字就是它的名字，重复一遍只是把
		// 同一句话念两回。Label 只留给读屏与测试的按名查找。
		ui.Switch(v, "").Label(label).OnChange(func() { set(v.Get()) })
	})
}
