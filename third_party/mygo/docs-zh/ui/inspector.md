# 检查器

检查器在内容旁的停靠面板中显示原生 UI 窗口的元素，类似 Chrome 开发者工具显示网页的元素：以标记形式呈现的元素树、用 Go 写出的所选元素的样式、在内容上的高亮、每帧所做的工作，以及问题。

开启了开发者工具的窗口可以通过“视图 → 切换开发者工具”、`F12`，或在 macOS 上用 `Alt+Cmd+I`、在其他平台上用 `Ctrl+Shift+I` 打开它；`Shift+Cmd+C`（`Ctrl+Shift+C`）会以挑选元素的方式打开它。开发构建中开发者工具是开启的，与网页检查器一样；`WindowOptions.Page.DevTools` 可为单个窗口开启或关闭它们：

```go
mygo.NewWindow(mygo.WindowOptions{
	Content: ui.View(app.view),
	Page:    mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
})
```

面板占据窗口右侧，视图及其浮层在它旁边布局。拖动面板的左边缘可以调整它的大小；在窄于 520 点的窗口中，它占一半宽度。在竖握的手机上，它改为停靠在底部，占满屏幕宽度，把上方 45% 留给视图。它跟随窗口的浅色或深色主题。

`mygo build` 的生产构建不包含检查器，因为它们的开发者工具是关闭的：构建标签 `mygo_noinspector` 会把它整个移除。`mygo build -debug` 会保留它，在生产构建中运行 `MYGO_INSPECTOR=1 mygo build` 也一样。用 `go build` 构建的应用保留它，除非 `-tags mygo_noinspector` 将其排除。

## 元素

元素树把每个元素显示为一个标签：它的角色所表示的控件，例如 `<Button>` 或 `<List>`，否则是 `<Row>`、`<Column>`、`<Scroll>`、`<Text>`，`Show`、`For` 或 `Dynamic` 的元素则是 `<Group>`；它的 `key` 和 `label` 显示为属性。只包含一段文本的元素会把文本显示在行内，例如 `<Button>Add</Button>`。靠近根部的元素会显示其内部的内容；元素的箭头打开和关闭它，按住 Alt 单击会打开或关闭其中的一切。视图之上的层（对话框、浮层、在窗口中绘制的菜单）以 `<Layer>` 的形式排在视图的根之后。

- 悬停在某行上会在内容上高亮它的元素，与 Chrome 一样：内容为蓝色，内边距为绿色，边框为黄色，并显示尺寸。
- 单击某行会选中它的元素；Up 和 Down 移动选择，Left 关闭所选元素或转到它外面的元素，Right 打开它或进入它。样式上方的面包屑可以选择通往它的路径上的元素。
- `Cmd+F`（`Ctrl+F`）按标签、文本、标签名称（label）或键查找元素，无论它们在树中是否已关闭：Enter 转到下一个匹配项，Shift+Enter 转到上一个，Escape 关闭查找栏。
- 用工具栏的挑选器，再单击内容，会选中指针下的元素：这次单击交给检查器，而不是元素。Escape 停止挑选。
- 工具栏的 **RTL** 按钮把窗口排成[从右到左](right-to-left.md)，再按一次则恢复；检查器本身保持从左到右。

## 复制

在元素树中按 `Cmd+C`（`Ctrl+C`）会以标记形式复制所选元素，其中的一切都展开、不做截断，便于贴到问题报告或聊天中：

```
<Column key="app">
  <Row key="toolbar">
    <Button>Add</Button>
  </Row>
  <Text>Inside</Text>
</Column>
```

行的上下文菜单可以复制它的元素，或者按 Styles 标签页显示的样子以 Go 复制它的样式，被关闭的字段写成注释。Performance 中的 **Copy** 把计数复制为一个文本表格，Issues 中的则复制问题，每行一个。

## 样式

所选元素显示它的样式：先是它设置的属性（设置的零也算），然后是它各种状态的样式（`Hover`、`Pressed`、`Focused`、`Disabled`、`Checked`、`Enter`、`Exit`），生效时会加以标记；接着是它继承的文本样式及其来源元素、它的盒子，以及辅助技术看到的它。

单击一个值可以键入另一个值，用 Go 写，就像传给该属性的属性函数那样：`120`、`s.Fill`、`s.Percent(50)`、`s.Pad(8, 16)`、`s.Hex("#fde68a")`、`s.Palette.Accent.Alpha(0.5)`、`s.Center`。包名可以写作 `s.`、`style.`、`ui.`，也可以省略（`Fill`、`Center`），还能识别几种简写：`50%`、内边距的 `8 16`、`#fde68a`。窗口随键入即时更新；Enter 或单击别处保留该值，Escape 恢复原值。`Up` 和 `Down` 把其中第一个数字加减 1，按住 `Shift` 时为 10，按住 `Alt` 时为 0.1。无法识别的值显示为删除线，此期间该字段使用视图的值。

- 字段前的方框可以关闭和打开它。
- 样式的 `+` 添加一个字段，键入形如 `Opacity: 0.5`。
- `Shadow`、`Pose` 和 `Transition` 按它们的 Go 字面量键入：`s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}`、`s.Transform{Y: -2,
  Scale: 1.05}`、`&ui.Transition{Animation: ui.Snappy, Pose: true}`；`Animation` 写作 `ui.Smooth`、`ui.Snappy`、`ui.Bouncy` 或 `ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}`。

这些更改应用在视图设置的内容之上，因此视图的绑定再次运行后它们仍然有效，并一直保持到点击 **Reset** 或检查器关闭。它们既不改变代码，也不改变视图的状态。**Copy as Go** 按元素把它们放到剪贴板上：要在元素自身属性之后给出的属性，以及要移除的属性：

```go
// Column key="box", in Root > Column
.Style(s.Width(180), s.Background(s.Palette.Accent), s.Opacity(0.5))
// Remove Radius (10)
```

## 元素在哪里创建

在状态下方，所选元素显示创建它的代码所在的文件和行，例如 `main.go:42`，完整路径显示在工具提示中：即元素创建时 `ui` 包之外最内层的调用。单击它会在你的编辑器中打开那一行：使用 `MYGO_EDITOR` 指定的命令，否则使用 `VISUAL` 或 `EDITOR` 的，并按各编辑器期望的方式传入行号（VS Code 及其分支、Cursor、Zed、Sublime Text、JetBrains IDE、TextMate、Vim 和 Emacs 的窗口版本、Notepad++）。对于不认识的编辑器，命令中用 `{file}` 和 `{line}` 指明它们的位置：`MYGO_EDITOR='kitty nvim +{line}
{file}'`。在终端中绘制的编辑器会被跳过，因为应用没有终端。没有编辑器时，文件用系统中对应的应用打开。出错的情况会列在 **Issues** 中。

开启了开发者工具的窗口会在创建每个元素时记下它在哪里创建，每个大约半微秒（栈上的调用只在元素被选中时才读取）；生产构建什么也不记。用 `-trimpath` 构建的应用，或脱离源代码运行的应用，会显示位置但不带链接。

## 强制状态

样式上方的标签按钮可以对所选元素强制设置状态，这样不必把指针停在那里就能设计悬停或按下的样式：`:hover`、`:active`、`:focus`、`:focus-visible`、`:disabled` 和 `:checked`。元素显示这些状态的样式，元素树在它旁边显示这些状态。真正的焦点和指针保持原位，检查器关闭时强制的状态随之取消。

## 显示布局

布局两个或更多子元素的容器在元素树中带有 `flex` 徽标（网格则是 `grid`），它们的样式中有一个 **Show layout** 按钮。两者都会把容器的布局叠加在内容上，直到再次单击或检查器关闭：容器的内边距、子元素的盒子，以及它们之间以斜线标出的空间，即间距和子元素留下的空间。网格则显示它的轨道，轨道线像 `ColumnStart` 和 `RowStart` 那样从 1 开始编号，并以斜线标出间距。

## 性能与问题

**Performance** 显示视图最近几帧所做的工作，按引擎的方式计数（`Tester.Stats`）：运行的绑定、创建、测量、排列的节点、塑形的文本、重新绘制的节点、从上一帧复用的子树，以及被移动的子树。一个变化的开销应当与它所改变的内容相当，而不是与窗口的大小相当：一个标签变化时，会运行它的绑定、塑形它的文本，并绘制它及其祖先。检查器自身的工作不计在内。

**Issues** 列出错误，工具栏会统计它们的数量：

- 在组件主体中、任何绑定之外读取的信号，只在组件创建时读取一次，此后不再读取：问题会指出位置。应在传给元素的函数中读取它，或有意用 `Peek` 或 `ui.Untrack` 读取。开启了开发者工具的窗口对每个位置只记录一次。
- 第一次运行没有读取任何信号的 `ui.Watch` 或 `ui.Effect` 什么也不依赖，之后再也不会运行：问题会指出它的创建位置。在读取信号之前因一个普通 Go 值而返回的 compute（`if !dragging { return }`）就会这样；应先读取信号，或把这个值放进信号。
- 同一父元素下的两个元素被赋予相同的 `Key`：自动化按它只能找到其中一个。
