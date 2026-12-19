# 快捷键录制器

<!-- preview shortcut-recorder 160 -->

`ui.ShortcutRecorder` 创建一个让用户设置键盘快捷键的字段，就像应用的设置中设置显示启动器、截图或运行编辑器命令的快捷键那样。它编辑一个 `*ui.Signal[ui.KeyShortcut]`：一个键及其修饰键，零值表示没有快捷键。单击，或在它获得焦点时按 Enter 或 Space，即开始录制；接下来按下的、带有 Shift 以外修饰键的键就是快捷键，单独的功能键（F1 到 F12）也可以。

```go
launcher := ui.NewSignal(ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeySpace})
ui.ShortcutRecorder(launcher).Label("Show launcher")
```

字段按菜单绘制快捷键的方式显示它：Mac 上为“⌘⇧K”，其他平台为“Ctrl+Shift+K”；没有快捷键时，以应用的语言显示“Record Shortcut”，除非 `Placeholder` 另行设置。录制时，它显示“Press Shortcut”，随后在修饰键按下时显示已按住的修饰键。此时：

- Escape 停止录制并保留原快捷键；
- Backspace 或 Delete 清除快捷键；
- Tab 和 Shift+Tab 将焦点移到别处，从而停止录制；
- 单独的字母、数字或 Space，或只加 Shift 时，不会录制任何内容，因为这些键用于输入；
- 在别处单击，或另一个窗口来到前面，都会停止录制。

字段末端的按钮清除快捷键，录制时则停止录制；和搜索框的清空按钮一样，它不是 Tab 的停留点。

录制时按下的键既不会到达应用的菜单，也不会到达应用的快捷键（`ui.Shortcut`）：在 macOS 上，菜单的键盘等效键本会在视图看到按键之前运行，此时会让路；Windows 或 Linux 菜单栏的快捷键，以及窗口自己保留的键（Alt 打开菜单栏、F10、Alt+Space）也一样。系统为自己保留的键，如 Cmd+Tab、Alt+Tab 和其他应用的快捷键，仍由系统处理。在浏览器中，页面会得到浏览器允许页面保留的每个键：Cmd+W 和 Cmd+T 仍会关闭和打开标签页。

## 拒绝快捷键

窗口菜单或应用菜单中某一项已有的快捷键会被拒绝：字段显示“Used by “New Window””，并继续录制。`Validate` 拒绝的快捷键也一样，显示其错误信息，例如应用的另一个命令已使用的快捷键：

```go
ui.ShortcutRecorder(app.keys["palette"]).
	Validate(func(k ui.KeyShortcut) error {
		if cmd := app.commandOf(k); cmd != "" {
			return fmt.Errorf("Used by %s", cmd)
		}
		return nil
	}).
	Label("Command palette")
```

按下字段已有的快捷键会停止录制，不做更改。

## 保存和使用

`KeyShortcut.Accelerator` 将快捷键写成加速键字符串“Super+Shift+K”，`ui.ParseKeyShortcut` 可将其读回，以便保存在应用的设置中；菜单项的 `Accelerator` 和 `mygo.GlobalShortcut` 接受它，`ui.Shortcut` 则接受它的 `Mods` 和 `Key`：

```go
saved, _ := ui.ParseKeyShortcut(settings.Launcher) // 没有快捷键时为 ""
launcher := ui.NewSignal(saved)
ui.ShortcutRecorder(launcher).
	OnRecording(func(on bool) {
		// 系统会在窗口看到按键之前运行全局快捷键：暂停它，
		// 以便用户能再次录制它。
		if on {
			mygo.GlobalShortcut.Unregister(settings.Launcher)
		} else {
			settings.Launcher = launcher.Peek().Accelerator()
			mygo.GlobalShortcut.Register(settings.Launcher, showLauncher)
		}
	}).
	Label("Show launcher")
```

`OnRecording` 在录制开始和停止时运行；`Record` 从代码开始录制，就像字段旁的“更改”按钮那样。

## 辅助功能

辅助技术看到一个由字段的 `Label` 命名的按钮，其值为快捷键，屏幕阅读器按键名读出（“Command Shift K”）；按下它即开始录制。录制开始、录制到的快捷键以及快捷键被拒绝的原因都会被播报。清除按钮是单独的按钮，名为“Clear”，录制时名为“Cancel”。

在手机上，硬件键盘录制快捷键的方式与桌面相同；系统保留的键（iPad 的 Globe 键和 Cmd+Tab、Android 的 Home 键）永远不会到达应用。
