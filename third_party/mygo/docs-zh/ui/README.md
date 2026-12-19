# 原生 UI

窗口可以显示由 MyGo 自己绘制的用户界面，而不是网页。你用 Go 和 `ui` 包来写它：没有 HTML，没有 JavaScript，也没有前端构建，窗口不会启动 webview，因此能立刻打开，内存占用也很少。MyGo 用 GPU 绘制它：macOS 上用 Metal，Windows 上用 Direct3D 11，Linux 上用 OpenGL。

```go
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))
	big  = s.Of(s.FontSize(40), s.FontWeight(s.Bold))
)

// counter is the window's view. It runs once and makes the elements; the
// count's text is the only one that changes as n does.
func counter() {
	n := ui.NewSignal(0)
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big)
		ui.PrimaryButton("Increment").OnClick(func() {
			n.Update(func(v int) int { return v + 1 })
		})
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Width:   320,
			Height:  240,
			Content: ui.View(counter),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`mygo init -template native my-app` 会创建一个原生 UI 项目（见 [CLI](../cli.md#mygo-init)）。[counter 示例](../../examples/counter-native)包含一个视图测试，[gallery](../../examples/gallery) 展示各种控件和布局。

一个应用可以同时拥有这两类窗口。原生 UI 适合工具、设置、检查器和实用程序，以及必须瞬间启动的应用；网页则适合富文档、已有的 Web 代码，以及任何只有浏览器才能胜任的场景。屏幕阅读器和其他辅助技术会像读取其他应用一样读取原生 UI（见[辅助功能](accessibility.md)）。

## 模型

视图是一个普通函数，在窗口打开时**只运行一次**，负责创建元素：`ui.Column()`、`ui.Text(…)`、`ui.Button(…)`。元素与窗口同生共存，不会每一帧重新运行任何东西。

- **状态是信号。** `ui.NewSignal(0)` 保存一个值；`Get` 读取它，`Set` 和 `Update` 修改它。`ui.NewMemo` 从其他值派生出一个值，并保留它，直到那些值变化。
- **属性会绑定。** 属性接受一个值，或者一个信号、一个 memo、一个返回值的函数：`ui.Text("Hi")` 永远不变，`ui.Text(name)` 跟随信号 `name`，`Disabled(func() bool { return n.Get() == 0 })` 跟随 `n`。信号变化时，只有读取它的属性会重新运行，也只有它们改变的部分会重新布局和绘制。`ui.Textf("%d items", count)` 跟随其参数中的信号。
- **会变化的结构也是元素。** 视图中普通的 `if` 或 `for` 只运行一次。`ui.Show(cond, then, otherwise)` 随 `cond` 的变化显示一个分支或另一个分支，`ui.For(items, key, row)` 为每一项创建一行，并按键保留各行，`ui.Dynamic(fn)` 在它读取的内容变化时重新运行普通 Go 代码（只应由一个键决定时用 `ui.DynamicOn(key, fn)`）。
- **外观是样式属性**，来自 `style` 包，导入为 `s`：`.Style(s.Width(s.Fill), s.Padding(16), s.Background(s.Palette.Surface))`。`s.Of` 把它们组合成可在元素之间共享的值，后面的属性优先，每个属性设置的就是给它的值（`0` 和 `false` 也一样），状态（`s.Hover`、`s.Pressed`、`s.Focused`、`s.Disabled`、`s.Checked`）也是属性。
- **事件是处理器。** `OnClick`、`OnKey`、`OnSubmit` 和 `ui.Shortcut` 在帧与帧之间运行，并修改信号。编辑某个值的控件接受该值的信号：`ui.TextInput(draft)`、`ui.Checkbox(done, "Done")`。
- **窗口的服务**（主题、时钟、剪贴板、toast）是 `*ui.Context` 的方法；在创建视图期间和处理器运行期间，`ui.Current()` 返回这个 `*ui.Context`。
- **测试在没有窗口的情况下运行视图。** `ui.NewTester(view, w, h)` 可以点击、键入和读取文本，并统计每次变化所做的工作（`Stats`）；见[测试](testing.md)。

[视图](views.md)逐一解释了这些概念，[迁移](migration.md)介绍如何迁移为 1.0 之前的 `ui` 编写的代码，那时的视图每一帧都会运行。

## 指南

- [视图](views.md)：只运行一次的组件、信号、绑定、`Show`、`For` 和 `Dynamic`、处理器，以及从其他 goroutine 修改状态。
- [数据、副作用和错误](data.md)：在主线程之外获取的 `NewAsync`、包住读取者的 `Loading` 和 `Errored`、`IsPending` 和 `Refresh`、`Watch` 以及信号在哪里写入、`Flush`，以及可写的 memo。
- [布局](layout.md)：行与列、尺寸、间距、对齐和定位。
- [文本](text.md)：文本及其样式、富文本、句子内的链接和字体。
- [样式与主题](styling.md)：样式属性和 `style` 包、背景、边框、阴影、状态，以及跟随桌面的主题。
- [输入](input.md)：指针、键盘焦点、快捷键、按住的键、输入法、拖入的文件，以及需要接收所有按键的控件。
- [拖放](drag-and-drop.md)：在窗口内拖动的值，以及与其他应用之间拖入拖出的数据。
- [页面与导航](navigation.md)：带历史记录的页面路由器、布局，以及后退和前进。
- [浮层](overlays.md)：对话框、浮层和窗口上方的图层共用的行为：焦点、Escape，以及如何处理后方内容。
- [辅助功能](accessibility.md)：屏幕阅读器看到的内容、命名元素、角色、描述和播报。
- [从右到左](right-to-left.md)：面向阿拉伯语和希伯来语、从右侧开始布局的界面。
- [语言](../i18n.md#原生-ui)：窗口的语言和区域格式、用它们书写的数字和日期，以及控件自身的字符串。
- [绘制](drawing.md)：用路径、渐变、图像和文本在元素上绘制。
- [着色器](shaders.md)：用 Go 语法编写着色器，在 GPU 上计算像素，并从应用传入数值和图像。
- [过渡](transitions.md)：样式变化时平滑地移动、改变尺寸、改变颜色和淡入淡出的元素，以及元素的出现和消失。
- [动效](motion.md)：弹簧和曲线、只影响绘制的姿态、滚动切换和交叉淡化的内容，以及减少动效。
- [变换](transforms.md)：任何元素的视觉平移、缩放和旋转，指针会跟随它们。
- [自定义控件](custom-widgets.md)：你自己的控件，可以用元素、处理器、基础样式和绘制构建，也可以基于内置控件的无外观基础构建。
- [使用原生 UI 的窗口](windows.md)：窗口选项、由视图绘制的标题栏，以及材质。
- [测试](testing.md)：在没有窗口的情况下运行视图，和单元测试一样快，并为一次变化所做的工作设定预算。
- [检查器](inspector.md)：在内容旁查看窗口的元素、它们的样式，以及帧所做的工作。
- [渲染](rendering.md)：MyGo 如何在 GPU 或 CPU 上绘制。
- [浏览器中的原生 UI](browsers.md)：将同一个应用编译为 WebAssembly，在网页中用 WebGL 2 绘制。
- [迁移到 1.0 的 `ui`](migration.md)：从视图每一帧都运行的 1.0 之前的 `ui`，迁移到只运行一次的视图。
- [性能](performance.md)：一次变化的开销，以及如何让它保持很小。

## 动作

- [命令面板](command-palette.md)：可搜索的应用命令、键盘导航和虚拟化的结果列表（`ui/command`）。
- [按钮](button.md)：普通按钮，或使用强调色的按钮。
- [链接](link.md)：打开 URL 或路由器页面的文本。
- [菜单按钮](menu-button.md)：在下方打开菜单的按钮，菜单可以是系统的，也可以是 MyGo 按主题外观在窗口中绘制的。
- [拆分按钮](split-button.md)：连着一个箭头的按钮，箭头打开相关操作的菜单。
- [上下文菜单](context-menu.md)：右键单击任意元素时打开的系统菜单，或由 MyGo 按主题外观在窗口中绘制的菜单。
- [切换按钮](toggle.md)：一个保持按下的按钮，以及连成一组的切换按钮。
- [分段控件](segmented.md)：在几个视图中选择一个的分段。
- [工具栏](toolbar.md)：沿窗口排列的一行控件。

## 选择

- [复选框](checkbox.md)：打开和关闭某个选项的复选框。
- [开关](switch.md)：打开和关闭某项设置的开关。
- [单选按钮](radio.md)：在组中选择一个值的单选按钮，以及复选框组。
- [选择器](select.md)：从列表中选择一项或多项的下拉菜单。
- [滑块](slider.md)：在范围内设置值的滑块。
- [范围滑块](range-slider.md)：两个旋钮设置低值和高值。
- [步进器](stepper.md)：上下步进值的箭头。
- [评分](rating.md)：设置评分的星星。

## 文本输入

- [文本输入](text-input.md)：一行或多行的文本，带有选择、撤销、剪贴板和输入法。
- [文本输入原语](text-input-client.md)：由你自己的元素编辑的文本，支持系统的输入法和“编辑”菜单。
- [数字输入](number-input.md)：范围内的数字，键入或步进。
- [拖动调值区](scrub-area.md)：指针横向拖过的标签，用来改变数字，如设计工具中那样。
- [小数输入](decimal-input.md)：精确的小数，例如金额，键入或步进，从不舍入。
- [一次性验证码输入](one-time-code-input.md)：每个字符一个方框的验证码，例如登录时的验证码。
- [搜索框](search-field.md)：用于搜索的字段，Escape 会清除它。
- [组合框](combobox.md)：从列表中选择一项的字段，输入文本可筛选列表。
- [自动补全](autocomplete.md)：根据已输入的内容提供建议的文本输入。
- [标记字段](token-field.md)：以小标签呈现的字符串列表，如标签或收件人。
- [快捷键录制器](shortcut-recorder.md)：用户按下快捷键来设置它的字段。
- [可编辑文本](editable-text.md)：就地重命名的文本，如 Finder 中的文件名。
- [查找栏](find-bar.md)：用于查找文本的栏，显示匹配数量。
- [富文本编辑器](rich-text-editor.md)：带格式、链接、标题、列表、任务和图像的富文本，文字处理器的快捷键和“格式”菜单，富文本复制粘贴，以及 Markdown。

## 代码

- [代码编辑器](code-editor.md)：如 Zed 的代码编辑器，带有高亮、多个光标、折叠、补全和诊断，用于任意大小的文件。
- [差异查看器](diff-viewer.md)：以并排或合并视图显示两段文本之间的更改，新文本可编辑，更改可审阅。

## 文稿

- [Markdown](markdown.md)：CommonMark 和 GitHub 的 Markdown，可作为已完成的文稿，也可作为语言模型正在流式传入的回复。

## 日期与颜色

- [日历](calendar.md)：用于选择某一天的月份视图。
- [日期输入](date-input.md)：字段中的日期，在其下方的日历中选择。
- [日期范围](date-range.md)：从某一天到另一天的日期范围，在日历或字段中选择。
- [时间输入](time-input.md)：一天中的时间，小时和分钟可键入或步进。
- [颜色选择器](color-picker.md)：颜色井，以及它打开的颜色选择器。

## 集合

- [列表](list.md)：任意数量、任意高度的行，只在进入视口时创建。
- [表格](table.md)：按列排列的行，用户可以排序和调整列宽。
- [树](tree.md)：可展开和折叠的条目，只在进入视口时创建。
- [大纲](outline.md)：以列表或表格呈现任意规模的树。
- [网格视图](grid-view.md)：任意大小的网格中的条目，如图片库。

## 容器

- [滚动视图](scroll.md)：滚动其子元素的容器。
- [网格](grid.md)：按行和列排列的子元素，布局方式如 CSS grid。
- [分栏视图](split.md)：两个窗格，中间是用户可拖动的分隔条。
- [可折叠](collapsible.md)：由标签控制显示和隐藏的内容。
- [手风琴](accordion.md)：上下排列、可打开和关闭的分区。
- [表单](form.md)：带标签、描述和错误的控件。
- [Web 视图](web-view.md)：窗口中的网页，位于其后绘制的原生 UI 之下，如菜单和对话框。

## 导航

- [标签页](tabs.md)：选择页面的一行标签页。
- [侧边栏](sidebar.md)：分组显示条目的源列表，类似 Finder 的侧边栏。
- [面包屑导航](breadcrumbs.md)：一条路径，点击其中的条目即可返回。
- [后退和前进按钮](history-buttons.md)：在路由器历史中前进和后退的按钮。

## 对话框与消息

- [对话框](dialog.md)：显示在变暗的窗口之上的对话框，或为信号持有的每个值显示的对话框（`DialogFor`），例如正在编辑的条目。
- [警告对话框](alert-dialog.md)：关于重要事项的提问，带有按钮。
- [浮层](popover.md)：元素下方的面板。
- [预览卡片](preview-card.md)：链接或提及所指内容的预览，在指针停在它上面时显示。
- [工具提示](tooltip.md)：指针停在元素上，或键盘焦点移到元素上时显示的提示。
- [Toast](toast.md)：窗口底部附近的短消息，可带动作，也可不带。

## 状态

- [进度条](progress.md)：显示目前已完成的工作。
- [旋转指示器](spinner.md)：进行长度未知的工作时转动的辐条。
- [量度计](meter.md)：范围内的一个值，按它的高低着色。
- [徽标](badge.md)：以胶囊形背景显示计数等短文本。

## 图表

- [图表](chart.md)：无外观的比例尺、坐标轴和图形标记，用于柱状图、折线图、面积图、堆叠图和环形图，以及由指针和键盘移动的选择。

## 图像

- [图像](image.md)：以其自身颜色显示的位图和 SVG。
- [视频](video.md)：由系统的媒体引擎播放的视频文件和流，以及动画 GIF 和 PNG。
- [图标](icon.md)：以文本颜色显示的 SVG 图标。
- [头像](avatar.md)：一个人的照片，或其姓名首字母。
