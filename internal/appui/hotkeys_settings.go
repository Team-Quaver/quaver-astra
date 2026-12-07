package appui

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// hotkeyActionCol 是动作名列宽；hotkeyClearCol 是解绑按钮列宽。
	// 两列定宽，绑定按钮才能对齐成两条竖线，不随文案长度跳动。
	// 「退出 Astra」比播放动作长，留 150 才不会折行、把整行拉高。
	hotkeyActionCol = 150.0
	hotkeyClearCol  = 26.0
	// hotkeyCellMin 是绑定按钮的最小宽度：「媒体播放/暂停键」不短，
	// 太窄会被省略号吃掉，用户就看不出自己绑了什么。
	hotkeyCellMin = 150.0
)

// hotkeysSettings 是「设置 → 快捷键」：全局开关 + 一张两列绑定表。
//
// 交互口径与主流播放器一致：点一下绑定格进入录制，按下新的组合键即改，
// Esc 取消，右侧小叉解绑——不让用户手写 Electron 风格的 accelerator 串。
func (a *App) hotkeysSettings(t *ui.Theme) {
	// 内容比窗口高是常态（四行绑定 + 两段说明），必须可滚：
	// 不能靠用户把窗口拉到最大才能点到「恢复默认」。
	body := ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Gap(16), s.MaxWidth(680))
	a.enterBlock(0, body)
	body.Children(func() {
		a.hotkeyGlobalSwitch(t)

		ui.Divider()

		a.hotkeyTableHeader(t)
		for i, spec := range hotkeySpecs {
			a.hotkeyBindRow(t, spec, i)
		}

		ui.Divider()
		a.hotkeyHints(t)

		plainBtn("恢复默认快捷键", func() { a.resetHotkeys() })
	})
}

// hotkeyGlobalSwitch 是全局快捷键总开关与其机制说明。
func (a *App) hotkeyGlobalSwitch(t *ui.Theme) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text("全局快捷键").Style(s.FontSize(fz(14)), s.FontWeight(700))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.hotkeys.wayland {
			// Wayland：全局快捷键经门户注册，但改键与开关都交给桌面，
			// 这一页只保留说明，不提供开关和绑定格。
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("由桌面持有 · 请在系统快捷键设置中修改").
				Style(s.FontSize(fz(13)), s.TextColor(t.TextMuted))
		} else {
			a.prefRow("启用全局快捷键", a.hotkeyEnabled, func(v bool) {
				if a.Conf != nil {
					a.Conf.Set(hotkeyEnabledKey, v)
				}
				a.syncHotkeys()
			})
		}
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hotkeyPlatformNote(a.hotkeys.wayland)).Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(6))
	})
}

// hotkeyPlatformNote 说明三个平台各自怎么拿到全局快捷键，以及已知的边界。
func hotkeyPlatformNote(wayland bool) string {
	switch runtime.GOOS {
	case "darwin":
		return "全局快捷键在 Astra 不在前台时同样生效。macOS 的媒体键由系统转交，无需在这里重复绑定；需要自定义时点绑定格按下组合键即可。撞车的组合键会在下表标出。"
	case "windows":
		return "全局快捷键在 Astra 收进托盘后依然生效。与系统或其他应用撞车的组合键会在下表标出，换一个即可。"
	}
	if wayland {
		return "Wayland 会话下，后台快捷键由系统桌面管理，请到桌面的快捷键设置中修改；Astra 内的窗口快捷键不受影响。"
	}
	if runtime.GOOS == "linux" {
		return "X11 会话下全局快捷键由 Astra 直接接管；切换到 Wayland 后将经桌面门户由系统管理。撞车的组合键会在下表标出。"
	}
	return ""
}

// hotkeyTableHeader 是绑定表表头，列宽与 hotkeyBindRow 一致。
func (a *App) hotkeyTableHeader(t *ui.Theme) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("动作").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.Width(hotkeyActionCol))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.hotkeys.wayland {
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("全局（后台也生效）").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.Grow(1))
		}
		// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("窗口内（需聚焦 Astra）").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.Grow(1))
	})
}

// hotkeyBindRow 是一行：动作名 + 全局绑定格 + 窗口内绑定格。
func (a *App) hotkeyBindRow(t *ui.Theme, spec hotkeySpec, idx int) {
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(8))
	a.enterBlock(idx+1, row)
	row.Children(func() {
		label := ui.Column().Style(s.Width(hotkeyActionCol), s.Gap(2))
		label.Children(func() {
			ui.Text(spec.label).Style(s.FontSize(fz(13)))
			if spec.hint != "" {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(spec.hint).Style(s.FontSize(fz(10.5)), s.TextColor(t.TextMuted), s.MaxLines(3))
			}
		})
		// Wayland：全局快捷键仍会经门户注册，但改键交给桌面。这里不端出
		// 录制按钮，免得用户以为在本页改了就能覆盖桌面持有的那一套。
		if !a.hotkeys.wayland {
			a.hotkeyBindCell(t, scopeGlobal, spec)
		}
		a.hotkeyBindCell(t, scopeLocal, spec)
	})
}

// hotkeyBindCell 是一格的纵向小组：上面「绑定按钮 + 解绑」，下面问题提示。
// 提示必须在同一列里，否则它会变成行的第三个兄弟，把表格挤歪。
func (a *App) hotkeyBindCell(t *ui.Theme, scope hotkeyScope, spec hotkeySpec) {
	col := ui.Column().Style(s.Grow(1), s.Gap(3))
	col.Children(func() {
		a.hotkeyBindButton(t, scope, spec)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if note := a.hotkeyNote(scope, spec); note != "" {
			ui.Text(note).Style(s.FontSize(fz(10.5)), s.TextColor(s.Hex("#e81123")), s.MaxLines(3))
		}
	})
}

// hotkeyBindButton 渲染一格绑定，外加它的解绑按钮。
func (a *App) hotkeyBindButton(t *ui.Theme, scope hotkeyScope, spec hotkeySpec) {
	recording := a.recording(scope, spec)
	shown := hotkeyDisplay(a.hotkeyRaw(scope, spec))

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .Style(s.BorderWidth(t.Border)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		cell := ui.ButtonBase().Key(hotkeyConfKey(scope, spec.suffix)).
			Style(s.Padding(6, 10), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Border), s.Align(s.Center), s.Gap(6), s.Grow(1), s.MinWidth(hotkeyCellMin)).Style(hoverFade).
			Label(hotkeyBindLabel(scope, spec))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if !recording && false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			cell.Style(s.Background(t.SurfaceHover))
		}
		if recording {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			cell.Style(s.Background(t.Accent.Alpha(0.14)))
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			cell.Style(s.BorderWidth(1), s.BorderColor(t.Accent))
			// Focus 每帧调用，把键盘留在这格上：HandleInput 只在元素
			// 持有键盘焦点时收得到按键。
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			cell.AutoFocus()
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			cell.OnKey(func(ev ui.KeyEvent) bool { return a.captureHotkey(scope, spec, ev) })
		}

		cell.Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case recording:
				// TODO(mygo 1.0): .Style(s.TextColor(t.Accent)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("按下新快捷键…").Style(s.FontSize(fz(12)), s.FontWeight(600), s.TextColor(t.Accent), s.SingleLine(true), s.Ellipsis("…"))
			case shown != "":
				ui.Text(shown).Style(s.FontSize(fz(12)), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"))
			default:
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("未绑定").Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.SingleLine(true))
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		cell.OnClick(func() {
			if !recording {
				a.toggleRecording(scope, spec)
				a.invalidate() // 立刻重画：录制态要马上看起来像被按下了
			}
		})

		// 解绑按钮：占位常驻（只在有绑定时画图标），避免表格随绑定左右跳动。
		x := ui.ButtonBase().Style(s.Width(hotkeyClearCol), s.Height(24)).Style(s.Radius(6)).Label(hotkeyClearLabel(scope, spec))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if shown != "" && !recording {
			x.Children(func() {
				// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icons["clear"]).Style(s.FontSize(fz(12)), s.TextColor(t.TextMuted), s.AlignSelf(s.Center))
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if false {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				x.Style(s.Background(t.SurfaceHover))
			}
			x.Tooltip(hotkeyClearLabel(scope, spec))
			x.OnClick(func() {
				a.clearHotkey(scope, spec)
			})
		}
	})
}

// hotkeyBindLabel / hotkeyClearLabel 是给录制按钮与解绑按钮的可访问名：
// 同一行里「未绑定」在两列重复出现，读屏和 UI 测试都只能靠标签定位。
func hotkeyBindLabel(scope hotkeyScope, spec hotkeySpec) string {
	return scope.String() + "快捷键：" + spec.label
}

func hotkeyClearLabel(scope hotkeyScope, spec hotkeySpec) string {
	return "清除" + scope.String() + "快捷键：" + spec.label
}

// captureHotkey 是录制控件的按键入口，返回是否吃掉这次事件。
//
// 录制期间不能再让窗口快捷键把按键截走，所以 App.localHotkeys 在
// record 非空时整段跳过注册（见 hotkeys.go 与 mygo/ui/input.go 的 keyDown）。
// 只按修饰键或按到不支持的键时吞掉事件、继续等下一个键；Esc 取消。
func (a *App) captureHotkey(scope hotkeyScope, spec hotkeySpec, ev ui.KeyEvent) bool {
	if !a.recording(scope, spec) {
		return false
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 {
		a.hotkeys.record = nil
		a.invalidate()
		return true
	}
	acc, err := hotkeyFromEvent(ev)
	if err != nil {
		a.invalidate()
		return true
	}
	a.setHotkey(scope, spec, acc)
	a.invalidate()
	return true
}

// hotkeyHints 是表尾的使用说明：冲突口径与媒体键限制。
func (a *App) hotkeyHints(t *ui.Theme) {
	// 两段说明各自成组（标题贴正文，组与组之间留白），不然第二条的标题
	// 会像是第一条正文的续行。
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text("同键时全局优先").Style(s.FontSize(fz(12)), s.FontWeight(700))
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("同一动作在两列用同一组键是默认形态：全局生效时由全局接管，全局不可用时窗口内顶上。不同动作撞车时窗口内不会触发，并会在上表标注。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(4))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text("媒体键只能作全局快捷键").Style(s.FontSize(fz(12)), s.FontWeight(700))
			// TODO(mygo 1.0): .Style(s.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("播放/暂停、上一曲、下一曲等媒体键只能绑到「全局」一列。").
				Style(s.FontSize(fz(11.5)), s.TextColor(t.TextMuted), s.MaxLines(3))
		})
	})
}
