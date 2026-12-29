# 辅助功能

辅助技术，例如 macOS 上的 VoiceOver、Linux 上的 Orca，以及 Windows 上的“讲述人”或 NVDA，会像读取其他应用一样读取窗口中的原生 UI：控件及其角色、名称、值和状态，文本，以及能获得焦点的元素，并随内容变化而更新。它们也会像键盘和指针那样操作这些元素：聚焦元素、按下按钮、滚动到条目、步进滑块和步进器、展开和折叠树的条目，以及编辑或选择文本输入中的内容。

MyGo 只在辅助技术请求时才构建辅助功能树，因此不使用辅助技术时，应用不必为它付出任何开销。

## 名称和键

控件会自己描述自己，`ui.Text` 读作以其内容命名的文本。没有可见文本的控件，例如滑块、文本输入或只有图标的按钮，需要一个 `Label`，[测试](testing.md)也靠它找到这些控件。`Label` 接受一个字符串，或者一个返回字符串的信号、memo 或函数：

```go
ui.Slider(volume, 0, 100).Label("Volume")
ui.TextInput(query).Placeholder("Search").Label("Search")
ui.Box().Style(s.Width(24), s.Height(24)).Draw(drawIcon).Label("Unread messages")
```

`Element.Key` 为[自动化插件](../plugins/automation.md)给元素命名，插件的客户端借此在多次运行中找到它，就像找到 `For`、`List`、`Table` 和 `Tree` 中带键的行一样：

```go
ui.Button("Add").Key("add").OnClick(add)
```

## 角色

元素是文本、能获得焦点或可点击，或者设置了 `Role` 或 `Label` 时，就会出现在辅助功能树中。内置控件会设置自己的角色；对于自行绘制成控件的自定义元素，设置 `Role`：

```go
ui.Box().Style(s.Width(36), s.Height(20)).
	Focusable().Role(ui.RoleSwitch).Label("Wi-Fi").Checked(wifi).
	OnClick(func() { wifi.Set(!wifi.Peek()) })
```

`package ui` 中可用的角色：

- **控件：** `RoleButton`、`RoleToggleButton`、`RoleLink`、`RoleCheckBox`、`RoleSwitch`、`RoleRadio`、`RoleRadioGroup`、`RoleSlider`、`RoleStepper`、`RoleProgress`、`RoleMeter`、`RoleTextField`、`RoleDisclosure`、`RolePopUpButton`、`RoleComboBox`、`RoleMenuButton`、`RoleColorWell`。
- **结构与导航：** `RoleGroup`、`RoleText`、`RoleHeading`、`RoleImage`、`RoleScroll`、`RoleSeparator`、`RoleSplitter`、`RoleToolbar`、`RoleNavigation`、`RoleTabList`、`RoleTab`、`RoleTabPanel`、`RoleStatus`、`RoleLog`、`RoleTimer`、`RoleAlert`、`RoleArticle`。
- **地标：** `RoleRegion`（用 `Label` 命名）、`RoleMain`、`RoleBanner`、`RoleContentInfo`、`RoleComplementary`、`RoleSearch`、`RoleForm`，屏幕阅读器会列出它们，供用户在其间跳转。
- **集合：** `RoleList`、`RoleListItem`、`RoleListBox`、`RoleOption`、`RoleTable`、`RoleRow`、`RoleCell`、`RoleColumnHeader`、`RoleRowHeader`、`RoleTree`、`RoleTreeItem`、`RoleTreeGrid`、`RoleGrid`。列表框的选项是可选择的，`Checked`（或 `AccessSelected`）表示选中了哪一项。
- **浮层与菜单：** `RoleDialog`、`RoleAlertDialog`、`RolePopup`、`RoleTooltip`、`RoleMenu`、`RoleMenuBar`、`RoleMenuItem`、`RoleMenuItemCheckBox`、`RoleMenuItemRadio`。
- **文稿编辑：** `RoleDeletion`、`RoleInsertion`，用于从文稿中删除或添加到文稿中的内容，例如差异的各行，或划掉的旧价格：

```go
ui.Row().Style(s.Gap(6)).Children(func() {
	ui.Text("$40").Style(s.Strikethrough(true), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleDeletion)
	ui.Text("$30").Role(ui.RoleInsertion)
})
```

按钮、复选框、开关、单选按钮、滑块、标签页、图像、菜单项等元素的子元素只起展示作用，与 ARIA 中一样：这样的元素读作一个整体，没有 `Label` 时以其中的文本命名，因此显示一个图标和“Save”的按钮读作按钮“Save”，而不是一个按钮加一段文本。

## 状态与可见性

元素会自动报告自己的交互状态：

- `Focusable()` 把元素标记为可聚焦，并把它放进 Tab 键顺序。
- `Disabled(v)` 把元素及其内部的元素标记为禁用，使它们不再接收焦点和输入，应用它们的 `Disabled` 样式，并以一半的不透明度显示。`v` 可以是 `bool`、信号、memo 或函数。
- `Checked(v)` 把复选框、开关、单选按钮、切换按钮或菜单项标记为选中，并应用它的 `Checked` 样式。
- `Hidden(v)` 把元素及其子元素从布局、绘制、输入和辅助技术中隐藏，同时把它们的状态保留在内存中。
- 模态浮层（`ui.Dialog` 和 `ui.AlertDialog`）打开期间，会对辅助技术隐藏它们后面的一切。
- `AccessHidden(v)` 让元素及其内部的元素在仍然显示的同时不出现在辅助功能树中，与 HTML 的 `aria-hidden` 相同：例如正在滑出的页面，或一叠卡片中最前面那张后面的卡片。
- `IgnoreInput(v)` 让指针和键盘越过元素及其内部的元素，它们仍会显示，也仍会被读出：例如只在指针悬停于行上时才显示的删除按钮。同时设置 `AccessHidden` 时，它们完全惰性。
- `AccessDisabled(v)` 告诉辅助技术元素及其内部的元素不可用，与 HTML 的 `aria-disabled` 相同，但它们仍接收焦点和指针：例如表单无效时的提交按钮，它的 `Tooltip` 说明原因。
- `AccessSelected(v)` 表示选项、标签页、行或单元格已被选中，但不把它显示为 `Checked`；在选项上，它取代 `Checked`。行或单元格这样表示时，它们所在的表格或网格就是选择它们的容器，如同 ARIA 的 grid 持有其单元格的 `aria-selected`。
- `PositionInSet(pos, size)` 给出元素在整个集合中的位置，用于只创建可见条目的列表（“第 12 项，共 50 项”）。列表框的选项、菜单的菜单项和标签列表的标签没有设置时，会像浏览器那样在同类的兄弟元素中计数。
- `Controls(target)` 指明元素所控制的元素，例如展开按钮所控制的区域；屏幕阅读器会提示用户跳转过去。
- `Lang(tag)` 设置元素内部文本的语言，是一个 BCP 47 标签，文本栈会按这种语言绘制文本，例如把日语的汉字与中文区分开。
- `LabelledBy(label)` 用另一个元素为元素命名，例如表单中输入框旁的标签；`Description(text)` 和 `DescribedBy(desc)` 给出名称之外的说明，例如名称之后读出的帮助文本：组件中的每次调用各占一行，事件处理函数中的调用共用一行。
- `Invalid(v)` 表示输入的内容无效，`ErrorMessage(msg)` 指向说明原因的元素。
- `ActiveDescendant(child)` 指出字段保持焦点时高亮的选项，例如组合框的选项（`ComboboxBase` 会自己设置）。
- `Sort(dir)` 说明表格的行按该元素作为表头的那一列以什么顺序排序。

```go
ui.Button("Delete").OnClick(remove).IgnoreInput(func() bool { return !hovered.Get() })
ui.Column().AccessHidden(leaving).Children(oldPage)
ui.Text("直").Lang("ja")
```

## 自己的元素的状态和属性

内置控件自己说明它们的状态和属性。画成你自己的控件的元素用下面这些方法说明它们，与 Web 上 ARIA 的状态和属性相同；它们说明的内容优先于控件对自身的说明：

- `Expanded(v)` 表示元素打开的内容正在显示（`aria-expanded`），例如按钮的弹出层或标题下方的区域。
- `Busy(v)` 表示元素的内容即将变化（`aria-busy`），例如正在加载的区域：屏幕阅读器会等它不再忙碌后再读出它；指针在它上方显示 `s.CursorProgress`，除非指针下的元素设置了自己的光标。
- `Value(v)` 是辅助技术读出的值，例如按钮显示的选项，或用文字表示的范围值（`aria-valuetext`）。
- `Range(lo, hi, now)` 给出你自己的滑块、进度条、仪表或步进器的范围和值，`Step(step)` 给出按键移动它的步长。
- `Level(n)` 是标题的级别，或树中条目的深度，从 1 开始。
- `Current(kind)` 表示元素是周围元素中的当前项（`aria-current`）：`CurrentPage`、`CurrentStep`、`CurrentLocation`、`CurrentDate`、`CurrentTime`、`CurrentItem` 或 `CurrentNone`。
- `RoleDescription(s)` 用用户的语言为角色命名，例如一组幻灯片组成的“carousel”（`aria-roledescription`）。
- `HasPopup(kind)` 是元素打开的弹出层的类型：`PopupMenu`、`PopupListBox`、`PopupTree`、`PopupGrid`、`PopupDialog` 或 `PopupNone`。菜单按钮（`MenuButton`、`Element.Menu`、`MenuBase`、`Element.MenuBase`）自己声明 `PopupMenu`。
- `Orientation(o)` 表示元素沿 `ui.Vertical` 或 `ui.Horizontal` 方向排列（`aria-orientation`）；它只做说明。
- `KeyShortcuts(mods, key)` 指出按下或聚焦元素的按键（`aria-keyshortcuts`），写法与平台菜单相同；用 `Shortcut` 处理该按键。每个按键调用一次。
- `Multiselectable(v)`、`ReadOnly(v)` 和 `Multiline(on)` 说明可以选择多个条目的列表，以及你自己的字段。
- `RowCount(n)`、`ColumnCount(n)`、`RowIndex(i)` 和 `ColumnIndex(i)` 给出只创建可见行和单元格的自定义表格或网格中，它们在全部行列中的位置，从 1 开始；数量为 -1 表示未知。
- `Error(msg)` 在 `msg` 不为空时把元素的值标记为无效，`msg` 在它的描述中最先读出，并在出现或变化时由屏幕阅读器读出。`Field` 的 `Error` 还会把它显示在控件下方。
- `Role(ui.RoleNone)` 把元素排除在树之外，而保留其内部的元素，例如只负责布局的盒子；接收焦点的元素读作一个组。

`Expanded`、`Busy`、`Value`、`Range`、`Multiselectable`、`ReadOnly` 和 `Error` 接受一个值，或者给出该值的信号、memo 或函数，并跟随它变化：

```go
ui.Button("Details").Expanded(open).OnClick(func() { open.Set(!open.Peek()) })
ui.Column().Busy(loading).Children(results)
ui.Box().Style(track).Draw(drawTrack).Focusable().
	Role(ui.RoleSlider).Label("Volume").Range(0, 100, volume).Step(5).
	Orientation(ui.Vertical)
ui.Text("Settings").Role(ui.RoleHeading).Level(2)
ui.Link("Docs", "/docs").Current(ui.CurrentPage)
ui.Button("Search").OnClick(openPalette).KeyShortcuts(ui.Cmd, ui.KeyK)
ui.TextInput(email).Label("Email").Error(func() string {
	if touched.Get() && !strings.Contains(email.Get(), "@") {
		return "Enter an email address"
	}
	return ""
})
```

## 播报

`Context.Announce` 请求屏幕阅读器在读完当前内容后，把一段文本朗读一次：用于焦点不会带来的消息，例如任务完成。Toast 就是这样播报它的标题和描述的。

具有实时区域角色的元素会在变化时被读出：`RoleLog` 新增的内容和 `RoleStatus` 的文本在屏幕阅读器读完当前内容后读出，`RoleAlert` 的文本则立即读出。`Tester.Alerts` 返回警告读出的内容。

```go
ui.Button("Export").OnClick(func() {
	app.export()
	c.Announce("Exported 12 photos")
})
```

## 自定义描述

自己管理文本的控件（例如代码编辑器或富文本编辑器）用 `Element.AccessText` 描述文本；绘制了没有自己元素的部分的控件（例如差异中的各行）用 `Element.AccessChildren` 添加它们。两者都只在辅助技术读取窗口时运行，所以大文档不会每帧都被展开成字符串。MyGo 自己的编辑器（`ui/editor`、`ui/richtext`）用的就是这两个钩子，MyGo 之外的包也能用它们做出同样的控件：

```go
field := ui.Box().Draw(ed.draw).Focusable().TextInputClient(ed).
	Role(ui.RoleTextField).Label("Notes").Multiline(true).Placeholder("Write something").
	AccessText(func(t *ui.AccessText) {
		t.Value = ed.String()
		t.SelStart, t.SelEnd = ed.Selection() // 以 Value 的 rune 计
		t.Runs = append(t.Runs, ui.AccessTextRun{Start: 6, End: 10, Weight: style.Bold})
		t.Lines = ed.lineBoxes(t.Lines) // 相对于元素的盒子
	}).
	AccessChildren(func(add func(ui.AccessChild)) {
		for _, l := range ed.changedLinesInView() {
			add(ui.AccessChild{Key: uint64(l.Number), Role: ui.RoleInsertion,
				Label: l.Text, Bounds: l.Box})
		}
	})
```

`ui.AccessText` 包含：

- `Value`（文本）和 `SelStart`/`SelEnd`（选区，以 `Value` 的 rune 计，相等时是光标）。`fn` 拿到的 `t` 已经填好 `Value` 和 `Placeholder` 方法给出的内容；超出文本的位置会被截到文本之内。
- `Start`，`Value` 只是客户端文本的一部分时，它从客户端文本的哪里开始，以 UTF-16 码元计，与客户端的范围一致。辅助技术在 `Value` 里选中或替换的内容，就会在那里选中或替换，周围的文本不变。
- `Placeholder`，字段为空时读出。
- `Runs`，屏幕阅读器播报的格式（`ui.AccessTextRun`：字体族、字号、`Weight`、斜体、下划线、删除线、`style.Color` 类型的 `Color` 和 `Background`、`Link`、`Heading` 级别）。零值字段表示沿用字段本身的格式。
- `Lines`，`Value` 每一行显示的位置（`ui.AccessTextLine`：`Line`、折叠行的 `Count`、相对于元素的 `Bounds`），辅助技术据此找到一段文本在哪里。

带 `TextInputClient` 的元素会自己报告客户端的文本和选区（从 UTF-16 换算成 rune）以及是否只读；`AccessText` 会取代文本和选区，`ui/editor` 就这样对非常大的文件只报告可见位置起的行，并给出它们的 `Start`。

`ui.AccessChild` 由 `Key`（帧与帧之间不变、在该元素的子节点中唯一）、`Role`、`Label`、`Value`、`Description` 以及相对于元素盒子的 `Bounds` 组成。子节点在元素自己的子元素之后读出。任一钩子描述的内容变化时，用 `el.Repaint()` 标记元素；每个钩子以最后一次调用为准。

## 测试

`ui.Tester` 读取辅助技术读取的内容。`Tester.AccessByRole(role, name)` 按角色和无障碍名称找到第一个元素，与 Testing Library 的 `getByRole` 相同，名称为 "" 时匹配任意名称；`Tester.AccessNamed(name)` 找到第一个具有该名称的元素，不论其角色；`Tester.AccessAll()` 按屏幕阅读器读取的顺序返回所有元素。每一项都是一个 `ui.AccessInfo`：它的角色、名称、值、描述、边界、状态（`Checked`、`Expanded`、`Selected`、`Busy`、`Disabled`、`Invalid`、`Focused` 等）和属性（`Level`、`Current`、`HasPopup`、`KeyShortcuts`、`Min`、`Max`、`Now`，以及它的 `Controls`、`DescribedBy` 和 `ErrorMessage` 所指元素的名称）：

```go
tt := ui.NewTester(view, 400, 300)
if a, ok := tt.AccessByRole(ui.RoleSwitch, "Wi-Fi"); !ok || !a.Checked {
	t.Errorf("Wi-Fi: %+v", a)
}
for _, a := range tt.AccessAll() {
	if a.Role == ui.RoleButton && a.Name == "" {
		t.Errorf("a button at %v has no name", a.Bounds)
	}
}
```

文本字段的 `AccessInfo` 还有它的 `SelStart`、`SelEnd`、`TextRuns` 和 `Lines`（边界在窗口坐标中）。读取其中任何一个都不会运行帧。

`Tester.Find`、`Click`、`Focus` 和 `Checked` 也按文本或 `Label` 匹配元素。`Tester.UseScreenReader` 让窗口像被屏幕阅读器读取一样运行，之后 `Tester.Announcements` 返回视图播报的内容。
