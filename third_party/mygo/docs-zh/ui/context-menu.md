# 上下文菜单

<!-- preview context-menu 180 -->

`Element.ContextMenu` 为元素提供一个菜单：右键单击元素（macOS 上按住 Control 单击）时在单击处打开，在触摸屏上长按时也会打开；元素或其后代具有焦点时，按菜单键或 Shift+F10 则在元素下方打开。构建函数在每次菜单打开时运行，读取应用的当前状态（信号用 `Peek`：系统菜单在显示期间不会变化，而绘制的菜单会[跟随](#跟随应用的状态)它用 `Get` 读取的内容）；每个菜单项的 `OnClick` 在菜单关闭后运行：

```go
row.ContextMenu(func(m *ui.Menu) {
	m.Item("Rename").Shortcut(0, ui.KeyF2).OnClick(func() { rename(note) })
	m.Item("Pinned").Checked(note.Pinned.Peek()).OnClick(func() {
		note.Pinned.Set(!note.Pinned.Peek())
	})
	m.Submenu("Move to", func(m *ui.Menu) {
		for _, f := range folders {
			m.Item(f).OnClick(func() { move(note, f) })
		}
	})
	m.Separator()
	m.Item("Delete").Disabled(note.Locked.Peek()).OnClick(func() { deleteNote(note) })
})
```

单击由最内层带上下文菜单的元素处理。菜单由系统显示，除非窗口自己绘制菜单（[见下文](#窗口的每个菜单)），或平台没有原生弹出菜单，例如浏览器，这时 MyGo 在窗口中绘制它。

## 菜单项

`*ui.MenuItem` 上的每个方法都返回该菜单项，以便链式调用：

- `Item(label)` 添加一个普通菜单项；`OnClick(fn)` 在它被选中时运行 `fn`。
- `Checked(on)` 在 `on` 为 true 时显示对勾，用于切换的设置；`Radio(on)` 标记一组中的某一项。
- `Disabled(d)` 让菜单项变灰，无法选中。
- `Shortcut(mods, key)` 在标签旁显示快捷键；它只绘制按键，需要你自己用 `ui.Shortcut` 处理。
- `Subtitle(s)` 在标签下方显示次要文本。
- `Tooltip(s)` 在显示工具提示的系统菜单中说明该菜单项，也提供给辅助技术。
- `Separator()` 添加一条分隔线，`Submenu(label, build)` 添加一个打开子菜单的菜单项。

另有三个选项适用于在窗口中绘制的菜单（系统菜单会忽略它们）：

- `Danger()` 用 `s.Palette.Danger` 显示菜单项，用于具有破坏性的操作。辅助技术听不到颜色，所以要让标签说明菜单项做什么。
- `Trailing(s)` 在菜单项末尾、快捷键之前显示次要文本，例如文件大小。
- `m.MaxWidth(w)` 把绘制的菜单宽度限制为 `w` DIP，过长的标签以省略号截断。

菜单项还有更多功能，系统菜单和绘制的菜单都适用：

- `Icon(icon)` 在标签前显示图像：一个 `*mygo.MenuIcon`（用 `mygo.NewMenuIcon` 从 PNG 或 SVG 创建），是模板图像时按文本颜色绘制。`IconColor(c)` 在菜单项未高亮时为它着色，例如彩色标签。
- `ID(id)` 为菜单项命名，菜单显示期间重新构建时，高亮会保持在同一项上。
- `OnHighlight(f)` 在菜单项获得和失去高亮时运行，用于预览它将要做的事。
- `Content(f)` 在绘制的菜单中用你自己的元素绘制菜单项，`f` 把 `MenuItemContent.Highlighted` 作为信号读取。

`m.EditItems()` 添加菜单所在文本的编辑命令，按能否执行启用：文本输入或文本区域使用所属平台的命令（剪切、复制、粘贴、全选……），它们本身就以这些命令作为上下文菜单；可选择的文本则有复制和全选。应用在文本输入上提供自己的菜单时，可以把这些命令放回自己的菜单项之后：

```go
ui.TextInput(query).ContextMenu(func(m *ui.Menu) {
	m.Item("Search the Web").OnClick(searchWeb)
	m.Separator()
	m.EditItems()
})
```

在绘制的菜单中，按下指针、移到某个菜单项再松开即可选择它，与系统菜单一样；指针朝已打开的子菜单移动、途中经过其他菜单项时，子菜单保持打开。

用 `Element.Menu` 可以在按钮下方打开同样的菜单：见[菜单按钮](menu-button.md)。

### 无外观

`ui.ContextMenuBase(target, open)` 是无外观的上下文菜单，在用辅助键单击 `target` 处打开，按菜单键或 Shift+F10 时也会打开；像 [`MenuBase`](menu-button.md#无外观) 一样用 `Popup` 构建它。

## 在窗口中绘制

`Element.PopoverMenu` 接收同样的构建函数，并始终按主题外观在窗口中绘制菜单：

```go
card.PopoverMenu(func(m *ui.Menu) {
	m.MaxWidth(260)
	m.Item("Play Next").OnClick(func() { playNext(album) })
	m.Item("Pinned").Checked(album.Pinned.Peek()).OnClick(func() {
		album.Pinned.Set(!album.Pinned.Peek())
	})
	m.Submenu("Sort by", func(m *ui.Menu) {
		for _, by := range []string{"Title", "Artist", "Year"} {
			m.Item(by).Radio(sortBy.Peek() == by).OnClick(func() { sortBy.Set(by) })
		}
	})
	m.Separator()
	m.Item("Remove").Danger().Shortcut(0, ui.KeyDelete).Disabled(album.Locked.Peek()).OnClick(func() {
		remove(album)
	})
})
```

绘制的菜单在单击处打开（按菜单键或 Shift+F10 时在具有焦点的元素下方），超出窗口时翻转方向；它在关闭前一直占有焦点，关闭后把焦点还给原来的元素。

- Up 和 Down 在可用的菜单项之间循环，跳过分隔线和禁用的项；Home 和 Page Up 跳到第一项，End 和 Page Down 跳到最后一项；键入字母或数字会跳到匹配的标签。
- Right 打开子菜单，Left 关闭它；指针悬停在菜单项上会高亮它并打开其子菜单。
- Enter 和 Space 选择高亮的项；Escape 先关闭最上层的子菜单，再关闭菜单；Tab 和在外部按下会关闭菜单，外部的按下事件被吞掉。

### 跟随应用的状态

绘制的菜单显示期间，会跟随其构建函数用 `Get` 读取的信号：信号变化时函数再次运行，菜单显示它这时添加的菜单项。顶部那些没有变化的菜单项的行会保留，连同其 `Content` 中的内容，因此第一个菜单项 `Content` 中的输入框能在用户键入时筛选其后的菜单项，并保留自己的文本和焦点：

```go
query := ui.NewSignal("")
branch.PopoverMenuButton(func(m *ui.Menu) {
	m.Item("Filter").Content(func(ui.MenuItemContent) {
		ui.TextInput(query).Label("Filter branches")
	})
	for _, b := range branches {
		if strings.Contains(b, query.Get()) {
			m.Item(b).OnClick(func() { checkout(b) })
		}
	}
})
```

高亮留在原来的菜单项上、留在同一 `ID` 的菜单项上，或移到现在处于其位置的菜单项上；没有菜单项的菜单会关闭。菜单保持打开时的外观（`m.Style`、`m.ItemStyle`、`m.SeparatorStyle`、`m.MaxWidth`）。

### 样式

绘制的菜单立即出现和消失。`m.Style` 在主题外观之上设置菜单面板及其子菜单面板的样式：圆角、颜色或自己的动效：

```go
m.Style(s.Radius(12), ui.Animate(&ui.Transition{Animation: ui.Snappy}),
	s.Enter(s.Opacity(0), s.Scale(0.96)), s.Exit(s.Opacity(0)))
```

`m.ItemStyle` 在主题外观之上、高亮样式之下设置每个菜单项行（及其子菜单的行）的样式：更紧凑的行，或不同的圆角。`m.SeparatorStyle` 设置每条分隔线的样式，分隔线默认高 1 DIP，使用主题的 `Border` 颜色，上下各有 4 的外边距：可以改它的颜色，或用外边距让它与面板边缘留出距离。与 `m.Style` 一样，两者都作用于在它们之后创建的子菜单：

```go
m.ItemStyle(s.Padding(2, 8), s.Radius(6))
m.SeparatorStyle(s.Margin(4, 8))
```

高亮颜色来自主题的 `MenuHighlight` 和其上的文字颜色 `MenuHighlightText`；留空（零值）时分别是主题的 `Accent` 和 `AccentText`，如同系统菜单使用强调色高亮。如果希望菜单高亮像行悬停那样显示，只需设置这两个字段，窗口中绘制的每个菜单（包括文本框菜单，以及选择器和组合框的选项）都会使用它们，而按钮和勾选控件仍保留强调色：

```go
theme := ui.LightTheme()
theme.MenuHighlight, theme.MenuHighlightText = s.Palette.SurfaceHover, s.Palette.Text
c.SetTheme(theme)
```

### 窗口的每个菜单

`Context.SetMenuPresentation(ui.PopoverMenus)` 按主题外观在窗口中绘制每个 `ContextMenu` 和 `Element.Menu`（包括[代码编辑器](code-editor.md)和[富文本编辑器](rich-text-editor.md)等控件的菜单），无需改动任何菜单函数。传入 `ui.SystemMenus` 恢复默认值：

```go
c := ui.Current()
ui.Effect(func() {
	if drawnMenus.Get() {
		c.SetMenuPresentation(ui.PopoverMenus)
	} else {
		c.SetMenuPresentation(ui.SystemMenus)
	}
})
```

无论该设置是什么，`PopoverMenu` 和 `PopoverMenuButton` 始终在窗口中绘制。窗口的菜单栏、托盘菜单和 Dock 菜单仍由系统显示。

## 测试

在测试中，`tt.RightClick` 打开上下文菜单。对于系统菜单，`tt.Menu` 返回菜单项的标签，`tt.SystemMenu` 检查菜单项，`tt.ChooseMenuItem` 按路径选择，`tt.CloseMenu` 关闭菜单。对于绘制的菜单（`PopoverMenu`、`PopoverMenus` 或 `tt.SetSystemMenus(false)`），菜单项是普通元素，用 `tt.HasText` 找到，用 `tt.Click` 选择。

## 辅助功能

辅助技术看到一个由菜单项、复选菜单项和单选菜单项组成的菜单，并知道它们的勾选、禁用状态和描述。
