# 命令面板

`ui/command` 包在窗口上方显示一个可搜索的应用命令列表。它使用原生 UI（在浏览器中也一样），不需要注册表、后台任务或额外的依赖。

```go
import "github.com/egoist/mygo/ui/command"

// Keep the state in the app, one per palette and window.
app.palette = command.State{Label: "Commands"}
app.commands = []command.Item{
    {ID: "open", Title: "Open File", Keywords: "read browse", Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
    {ID: "settings", Title: "Preferences", Detail: "Appearance and editor", Keywords: "settings"},
    {ID: "save", Title: "Save", Disabled: !app.modified},
}

// Build the palette every frame, including while closed.
if !c.FocusTakesText() && c.Shortcut(ui.Cmd, ui.KeyK) {
    app.palette.Open = true
}
if id, chosen := command.Palette(c, &app.palette, app.commands); chosen {
    switch id {
    case "open": app.openFile()
    case "settings": app.showSettings()
    case "save": app.save()
    }
}
```

`Palette` 只报告一次选择，并在返回所选 ID 之前关闭面板。动作和按键绑定由应用负责：`Shortcut` 只像菜单那样绘制按键，并告诉辅助技术。ID 必须非空且唯一，即使标题重复也是如此；命令集合变化时，无效的 ID 会导致 panic。

搜索按不区分大小写的子序列匹配标题和关键词；空格分隔多个词，每个词都必须匹配。完全匹配和前缀匹配排在松散匹配之前；连续的字母和单词开头（包括驼峰命名中的单词）排名更高。分数相同时保持输入顺序。Unicode 的大小写等价和中日韩文字无需音译或去除重音即可匹配。

上下方向键在可用的结果间移动，Page Up 和 Page Down 一次移动八项，Enter 选择。单击一行即选择它。禁用的命令仍然可见，但无法选择。Escape 和单击面板外部会关闭面板，对话框会把它拿走的焦点还回去。关闭会清空查询，因此应用可以在打开面板之前填入查询。面板打开时改变命令，键盘选择会按 ID 保持，除非该项消失或变为禁用；只有选择离开视图时才会滚动；改变查询会选择第一个可用的结果。

面板跟随窗口的主题、方向和语言。`Label`、`Placeholder` 和 `EmptyText` 覆盖它的无障碍名称、搜索提示和无结果文字；默认值是 MyGo 本地化的“搜索”和“无结果”。`Width`（默认 560 DIP）和结果列表的 `Height`（默认 320）受窗口大小限制。各行高度一致，并随主题的字号增大；只构建可见的行和少量相邻的行。查询或命令变化之前，搜索结果会被缓存。

辅助技术看到的是一个模态对话框、一个控制列表框的组合框，以及每个命令一个选项，带有它的选中状态、禁用状态和在全部结果中的位置。搜索框保持文本输入焦点，它的活动后代跟随键盘选择。无结果的消息是一个状态。

[gallery](../../examples/gallery) 在焦点不在文本框中时按 Cmd+K（其他平台为 Ctrl+K），或点击工具栏中的“Go to page…”，打开它的页面启动器。
