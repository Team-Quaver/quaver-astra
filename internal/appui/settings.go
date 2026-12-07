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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type settingsState struct {
	tab *ui.Signal[int]

	// 播放后端自检要 dlopen FFmpeg / 连 PipeWire，不能每帧跑；关于页
	// 缓存几秒，重新进入或设备变化时再刷新。
	backendStatus   audio.Status
	backendStatusAt time.Time

	// mpv 定位结果也走同一套节流：ProbeMPV 会碰文件系统，不能每帧跑。
	mpvInfo   mpvaudio.MPVInfo
	mpvInfoAt time.Time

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

var themeNames = []struct {
	key  string
	name string
}{{"system", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}}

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

// mpvStatus 缓存 mpv 定位结果（5 秒），设置页两个 tab 共用。
func (a *App) mpvStatus() mpvaudio.MPVInfo {
	st := &a.settings
	if st.mpvInfoAt.IsZero() || time.Since(st.mpvInfoAt) > 5*time.Second {
		st.mpvInfo = mpvaudio.MPVInfoFor()
		st.mpvInfoAt = time.Now()
	}
	return st.mpvInfo
}

func (a *App) settingsView() {
	c := ui.Current()
	st := &a.settings
	t := c.Theme()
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
		// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep st.tabSig().Get() in a *ui.Signal and pass it
		ui.Tabs(st.tabSig(), "外观", "播放", "快捷键", "关于")
		if st.tabSig().Get() != st.scrollTab {
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			st.scroll = ui.NewScrollState()
			st.scrollTab = st.tabSig().Get()
		}
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).TrackScroll(scrollState(&st.scroll)).Children(func() {
			switch st.tabSig().Get() {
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
		cur := a.Conf.String("Style.Theme", "system")
		ui.Row().Style(s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, th := range themeNames {
				// TODO(mygo 1.0): .Style(s.BorderWidth(t.Border)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
				btn := ui.ButtonBase().Style(s.Padding(8, 14), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade)
				btn.Children(func() { ui.Text(th.name).Style(s.FontSize(fz(13))) })
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if cur == th.key {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					btn.Style(s.Background(t.Accent.Alpha(0.14)))
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					btn.Style(s.TextColor(t.Accent))
				} else if false {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					btn.Style(s.Background(t.SurfaceHover))
				}
				btn.OnClick(func() {
					a.setTheme(th.key)
				})
			}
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
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curTrayLabel in a *ui.Signal and pass it
			curTrayLabelSel := ui.NewSignal(curTrayLabel)
			sel := ui.Select(curTrayLabelSel, trayLabels).Style(s.Width(280))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			sel.OnChange(func() {
				for _, mode := range trayIconModes {
					if mode.label == curTrayLabelSel.Get() {
						a.Conf.Set(trayIconKey, mode.key)
						a.updateTrayIcon()
						break
					}
				}
			})
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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

		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("歌词辅助行").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curAuxLabel in a *ui.Signal and pass it
			curAuxLabelSel := ui.NewSignal(curAuxLabel)
			sel := ui.Select(curAuxLabelSel, auxLabels).Style(s.Width(280))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			sel.OnChange(func() {
				for i, label := range auxLabels {
					if label == curAuxLabelSel.Get() {
						a.PL.SetLyricAuxMode(auxIDs[i])
						break
					}
				}
			})
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("歌词动效").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curMotionLabel in a *ui.Signal and pass it
			curMotionLabelSel := ui.NewSignal(curMotionLabel)
			sel := ui.Select(curMotionLabelSel, motionLabels).Style(s.Width(280))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("系统媒体控件歌词").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curMprisLabel in a *ui.Signal and pass it
			curMprisLabelSel := ui.NewSignal(curMprisLabel)
			sel := ui.Select(curMprisLabelSel, mprisLabels).Style(s.Width(280))
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			sel.OnChange(func() {
				a.PL.SetMprisLrc(curMprisLabelSel.Get() == mprisLabels[0])
			})
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep closeLabel in a *ui.Signal and pass it
		closeLabelSel := ui.NewSignal(closeLabel)
		cs := ui.Select(closeLabelSel, closeLabels).Style(s.Width(280))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		cs.OnChange(func() {
			for _, action := range closeActions {
				if action.label == closeLabelSel.Get() {
					a.Conf.Set("Window.CloseAction", action.key)
					break
				}
			}
		})
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("「关闭窗口」收进托盘，音乐继续播放；「退出应用」关闭窗口并退出 Quaver Astra。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
	})
}

// accentSetting 提供默认青色、封面取色、GTK/系统色与自定义色四种来源。
func (a *App) accentSetting(t *ui.Theme) {
	c := ui.Current()
	mode := a.accentMode()
	ui.Row().Style(s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, option := range accentModeNames {
			// TODO(mygo 1.0): .Style(s.BorderWidth(t.Border)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
			btn := ui.ButtonBase().Style(s.Padding(8, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border)).Style(hoverFade)
			btn.Children(func() { ui.Text(option.name).Style(s.FontSize(fz(12.5))) })
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if mode == option.key {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Style(s.Background(t.Accent.Alpha(0.14)))
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				btn.Style(s.TextColor(t.Accent))
			} else if false {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Style(s.Background(t.SurfaceHover))
			}
			btn.OnClick(func() {
				a.Conf.Set(accentModeKey, option.key)
				a.invalidate()
			})
		}
	})

	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch mode {
	case "system":
		system := c.Preferences().Accent
		if system.A == 0 {
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("当前系统/GTK 主题未提供高亮色，已回退到默认青色。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		} else {
			system.A = 255
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("已读取系统/GTK 高亮色 "+accentHex(system)).
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		}
	case "custom":
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			st := &a.settings
			if st.accentSig == nil {
				st.accentSig = ui.NewSignal(st.accentDraft)
			}
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("自定义颜色").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
			well := ui.ColorWell(st.accentSig).Label("自定义高亮颜色")
			well.OnChange(func() {
				st.accentDraft = st.accentSig.Get()
				st.accentDraft.A = 255
				a.Conf.Set(accentCustomKey, accentHex(st.accentDraft))
				a.invalidate()
			})
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(accentHex(a.settings.accentDraft)).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted))
		})
	}
}

// fontSettingRow 是一组字体模式选择；custom 模式展开 family list 输入框。
func (a *App) fontSettingRow(t *ui.Theme, title, modeKey, customKey string, draft *ui.Signal[string]) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep label in a *ui.Signal and pass it
		labelSel := ui.NewSignal(label)
		sel := ui.Select(labelSel, options).Style(s.Width(280))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		sel.OnChange(func() {
			for _, option := range fontModeNames {
				if option.label == labelSel.Get() {
					a.Conf.Set(modeKey, option.key)
					a.invalidate()
					break
				}
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if liinoExperimental() {
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("macOS 默认使用 mpv 子进程；Liino 在 macOS 上属于实验性后端，"+
				"关闭开关后会切回 Liino，遇到播放异常可重新打开。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		} else {
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("默认由 Liino 在进程内解码并直连系统音频；打开后改用 mpv 子进程，"+
				"适合系统 FFmpeg/PipeWire 缺失或需要 mpv 缓存与重连能力的场景。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.mpvBackendEnabled() {
			info := a.mpvStatus()
			if info.OK {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("已检测到 mpv："+info.Path+"（"+info.Detail+"）").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep fadeLabel in a *ui.Signal and pass it
		fadeLabelSel := ui.NewSignal(fadeLabel)
		fs := ui.Select(fadeLabelSel, fadeLabels).Style(s.Width(280))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		fs.OnChange(func() {
			for _, preset := range fade.Presets {
				if preset.Label == fadeLabelSel.Get() {
					a.PL.SetFadePreset(preset.Key)
					a.invalidate()
					break
				}
			}
		})
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("起播从静音升到当前音量；切歌、暂停与停止时先淡出。MPV 与 Liino 均生效。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))

		ui.Divider()

		// PipeWire 自适应采样率只属于 Liino 的 Linux 输出；mpv 走自己的
		// 重采样配置，不在这里展示互不相干的开关。
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if runtime.GOOS == "linux" && !a.mpvBackendEnabled() {
			ui.Text("PipeWire 采样率").Style(s.FontSize(fz(14)), s.FontWeight(700))
			a.prefRow("跟随曲目采样率（自适应）", func() bool {
				return a.Conf.Bool(adaptiveRateKey, false)
			}, func(v bool) {
				a.Conf.Set(adaptiveRateKey, v)
				a.applyRatePolicy()
				a.invalidate()
			})
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("让 PipeWire 把硬件时钟切到曲目采样率（需 default.clock.allowed-rates 允许）；"+
					"部分设备切换时会短暂停顿，关闭则由 PipeWire 重采样。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(3))
			}

			ui.Divider()
		}

		// 默认音质：id 与展示标签平行数组
		ids, labels := tierLabels(a.PL.TierTable(), nil)
		cur := a.Conf.String("Quality.DefaultQuality", "")
		if cur == "" || cur == "auto" {
			cur = a.PL.HighestAllowedQuality()
		}
		curLabel := ""
		if len(labels) > 0 {
			curLabel = labels[0]
		}
		for i, id := range ids {
			if id == cur {
				curLabel = labels[i]
			}
		}
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curLabel in a *ui.Signal and pass it
		curLabelSel := ui.NewSignal(curLabel)
		sel := ui.Select(curLabelSel, labels).Style(s.Width(280))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		sel.OnChange(func() {
			for i, l := range labels {
				if l == curLabelSel.Get() {
					a.Conf.Set("Quality.DefaultQuality", ids[i])
					break
				}
			}
		})

		a.prefRow("回退到全景声（含 7.1 / 5.1，不推荐）", func() bool { return a.Conf.Bool("Quality.FallbackToQMAtmos", false) },
			func(v bool) { a.Conf.Set("Quality.FallbackToQMAtmos", v) })
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("关闭后自动选档与降档都跳过全景声（7.1 / 5.1），不影响臻品音质 2.0；手动选择仍然生效。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))

		a.prefRow("上报每日听歌音响力", func() bool {
			return a.Conf.Bool("Playing.ReportListenTime", true)
		}, func(v bool) { a.Conf.Set("Playing.ReportListenTime", v) })
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("只统计真实出声时间：整曲累计，切歌/停止/退出时一次提交（分片上报会被记成多条听歌记录）；关闭后立即停止累计。").
			Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))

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
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep curPrevLabel in a *ui.Signal and pass it
		curPrevLabelSel := ui.NewSignal(curPrevLabel)
		ps := ui.Select(curPrevLabelSel, prevLabels).Style(s.Width(280))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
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
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
					// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("（"+a.versionLabel()+"）").Style(s.FontSize(fz(12.5)), s.TextColor(t.TextMuted))
				})
				ui.Text("现代，流畅的 Q 音第三方客户端，现已轻装上阵")
			})
		})

		ui.Divider()

		// 播放后端：默认 Liino 在进程内解码、直连系统音频；用户在设置 →
		// 播放里打开 MPV 后，这里改为展示 mpv 子进程的定位结果。
		ui.Text("播放后端").Style(s.FontSize(fz(14)), s.FontWeight(700))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.mpvBackendEnabled() {
			info := a.mpvStatus()
			label := "mpv"
			if ver := a.PL.EngineVersion(); ver != "" {
				label = ver
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				dot := ui.Box().Style(s.Width(8), s.Height(8)).Style(s.Radius(4))
				if info.OK {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					dot.Style(s.Background(s.Hex("#2ea043")))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					dot.Style(s.Background(s.Hex("#e81123")))
				}
				ui.Text(label).Style(s.FontSize(fz(13)))
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("MPV 子进程模式").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted))
				ui.Spacer()
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("mpv 解码 · 独立进程").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
			if info.OK {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(info.Path).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(info.Detail).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(info.Detail).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(4))
			}
			if liinoExperimental() {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("可在设置 → 播放中随时切回 Liino（macOS 上为实验性后端）。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("可在设置 → 播放中随时切回 Liino。").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
			}
		} else {
			if a.settings.backendStatusAt.IsZero() || time.Since(a.settings.backendStatusAt) > 5*time.Second {
				a.settings.backendStatus = audio.NewStatus()
				a.settings.backendStatusAt = time.Now()
			}
			st := a.settings.backendStatus
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				dot := ui.Box().Style(s.Width(8), s.Height(8)).Style(s.Radius(4))
				if st.OK {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					dot.Style(s.Background(s.Hex("#2ea043")))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					dot.Style(s.Background(s.Hex("#e81123")))
				}
				ui.Text("Liino").Style(s.FontSize(fz(13)))
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("Native 原生模式").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted))
				if liinoExperimental() {
					badge := ui.Badge("实验性")
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					badge.Style(s.Background(s.Hex("#d29922").Alpha(0.16))).Style(s.TextColor(s.Hex("#d29922")))
				}
				ui.Spacer()
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("进程内解码 · 直连系统音频").
					Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
			})
			if st.OK {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("解码："+st.Decoder).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("输出："+st.Driver).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(2))
			} else {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.Detail).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.MaxLines(4))
				for _, line := range append(st.DecoderAll, st.DriverAll...) {
					// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(2))
				}
			}
			if runtime.GOOS == "linux" {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		ui.Switch(v, label).OnChange(func() { set(v.Get()) })
	})
}
