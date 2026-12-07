# 命令面板

`ui/command` 包在窗口上方显示一个可搜索的应用命令列表。它使用原生 UI（在浏览器中也一样），不需要注册表、后台任务或额外的依赖。

```go
import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

pal := command.NewState()
pal.Label = "Commands"

commands := ui.NewMemoFunc(func() []command.Item {
	return []command.Item{
		{ID: "open", Title: "Open File", Keywords: "read browse", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		{ID: "settings", Title: "Preferences", Detail: "Appearance and editor", Keywords: "settings"},
		{ID: "save", Title: "Save", Disabled: !modified.Get()},
	}
}, nil)

ui.Shortcut(ui.Cmd, ui.KeyK, func() { pal.Open.Set(true) })
command.Palette(pal, commands, func(id string) {
	switch id {
	case "open":
		openFile()
	case "settings":
		showSettings()
	case "save":
		save()
	}
})
```

在视图中调用一次 `command.Palette`。它接收由 `command.NewState()` 创建的 `*command.State`、命令项（一个 `[]command.Item`，或给出它的函数、信号或记忆值），以及一个回调，面板关闭后用所选项的 ID 调用它。

动作和按键绑定由应用负责：`command.Shortcut` 只像菜单那样在命令项旁绘制快捷键。命令项的 ID 必须非空且唯一，即使标题重复也是如此；命令项变化时，空的或重复的 ID 会导致 panic。

## 搜索和键盘

搜索按不区分大小写的子序列匹配每项的 `Title` 和 `Keywords`；空格分隔多个词，每个词都必须匹配。完全匹配和前缀匹配排在松散匹配之前；连续的字母和单词开头（包括驼峰命名中的单词）排名更高。分数相同时保持输入顺序。Unicode 的大小写等价和中日韩文字无需音译或去除重音即可匹配。

Up 和 Down 在可用的结果间移动（到两端停止），Page Up 和 Page Down 一次移动八项，Enter 选择高亮的项。单击一行也会选择它。禁用的项仍然可见，但无法选择。Escape 或单击外部会关闭面板，对话框会把它拿走的焦点还回去。

关闭会清空 `pal.Query`，因此应用可以在调用 `pal.Open.Set(true)` 之前预先填入 `pal.Query`。面板打开时命令项变化，键盘选择会保持在同一个 ID 上，除非该项消失或变为禁用；改变 `pal.Query` 会选择第一个可用的结果。

## 选项

`State.Label`、`State.Placeholder` 和 `State.EmptyText` 覆盖无障碍名称、搜索提示和无结果文字；为空时使用 MyGo 本地化的“搜索”和“无结果”。`State.Width`（默认 560 DIP）和 `State.Height`（结果列表的高度，320 DIP）受窗口大小限制。各行高度一致，随主题的字号缩放，并在虚拟化的[列表](list.md)中渲染，因此只构建可见的行。

## 辅助功能

辅助技术看到一个模态对话框，其中有一个组合框输入框（保持文本焦点）、一个选项列表，以及没有命令匹配时的状态消息。

[gallery](../../examples/gallery) 按 Cmd+K（其他平台为 Ctrl+K），或点击工具栏中的“Go to page…”，打开它的页面启动器。
