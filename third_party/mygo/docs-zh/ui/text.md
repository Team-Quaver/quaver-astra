# 文本

`ui.Text` 显示文本，在得到的宽度处换行。它接受一个字符串，或信号、memo 或 `func() string`，并跟随它们变化。`ui.Textf` 用 `fmt.Sprintf` 格式化参数，并自动跟随作为参数的信号或 memo：

```go
ui.Text("Settings").Style(s.FontSize(20), s.FontWeight(s.Bold))
ui.Textf("%d files, %s", count, size).Style(s.TextColor(s.Palette.TextMuted))
```

要格式化由信号计算出的值，而不直接传入信号，可以给 `ui.Text` 传入一个函数：

```go
ui.Text(func() string {
	return fmt.Sprintf("%d unread", count.Get())
})
```

## 样式

文本属性是样式属性，元素内的每段文本都会继承它们（`MaxLines` 和 `SingleLine` 除外，它们只作用于文本元素本身）；最近一个设置了它的元素给出它的值，`false` 和 `0` 也一样：

- `s.Font`：字体族名称，或以逗号分隔的回退列表（如 `"monospace"`、`"Inter, Noto Sans JP"`）。为空时继承，最终回退到主题的 `Font`，再回退到系统界面字体。
- `s.FontSize`：以 DIP 为单位的字号。
- `s.FontWeight`：`s.Thin`（100）、`s.Light`（300）、`s.Regular`（400）、`s.Medium`（500）、`s.Semibold`（600）、`s.Bold`（700）、`s.Black`（900）。
- `s.Italic`：斜体。
- `s.TextColor`：一个 `style.Color`（`s.Palette.Text`、`s.Palette.TextMuted`、`s.LightDark`、`s.Hex` 等）。
- `s.LineHeight`：行高，为 `FontSize` 的倍数（为 0 时使用字体的默认值）。
- `s.LetterSpacing`：字符之间额外的间距，以 DIP 为单位。
- `s.TextAlign`：`s.Start`、`s.Center` 或 `s.End`。
- `s.Underline` 和 `s.Strikethrough`：文本装饰，也可以用在状态中，如 `s.Hover(s.Underline(true))`。
- `s.MaxLines`：把换行限制在指定行数内，超出部分以 `…` 截断。行的宽度容不下它时，它不会窄于自己最宽的一个词。
- `s.SingleLine`：让文本保持在一行，以 `…` 截断，并且行可以把它缩到没有：给旁边内容让位的标签。
- `s.NoWrap`：让每个段落保持在一行，只在换行符处断行。
- `s.FixedLineHeight`：以 DIP 为单位的行高，与字号无关，优先于 `LineHeight`：让多行文本对齐到网格，或让大标题排得紧凑。如同以 px 为单位的 CSS `line-height`，即使比字体的上伸部和下伸部之和更矮，一行也保持这个高度，字体的框居中于这一行；回退到更高字体的文字（如拉丁字体旁的乌尔都语波斯体）也不会让它变高：它们的笔画会超出这一行。行内元素仍会为自己留出空间。
- `s.WavyUnderline` 和 `s.DottedUnderline`：波浪形的下划线（如拼写检查标记单词）或点状的下划线。`s.DecorationColor`、`s.DecorationThickness` 和 `s.UnderlineOffset` 设置下划线和删除线的颜色、粗细以及在基线下方的位置，如同 CSS 的 `text-decoration-color`、`text-decoration-thickness` 和 `text-underline-offset`。
- `s.TextBackground`：在文本后面填充它的各行，作为高亮。
- `ui.TextStroke(width, color)`在字形下方描出其轮廓，形成光晕，让标签在图表或照片上仍然易读；`ui.TextShadow(x, y, blur, color)`为字形投下阴影。不创建它们的应用不会链接它们的绘制代码。
- `s.FontFeatures`：按标签开启 OpenType 特性，或以 `tag=value` 设置，用逗号分隔：`"tnum"` 让变化的数字等宽，`"liga=0"` 关闭连字。
- `s.TabSize`：从每行开头起，每隔这么多个字体空格设一个制表位，如同 CSS 的 `tab-size`。不设置时，制表位由系统的文本引擎决定，各系统不同。
- `s.Balance` 让各行长度大致相同，如同 CSS 的 `text-wrap: balance`，两行的标题在接近中间处断开；`s.Pretty` 避免每个段落的最后一行只有一个单词，如同 `text-wrap: pretty`；`s.Ellipsis` 代替 `…` 作为 `MaxLines` 或 `SingleLine` 截断文本的结尾。与 `MaxLines` 和 `SingleLine` 一样，它们只作用于元素自身的文本。
- `s.BreakAll` 在任意两个字素之间断行，单词内部也可以，如同 CSS 的 `word-break: break-all` 和系统的按字符换行：日志行、路径或 JSON 填满每一行，而不是把长单词移到下一行。字母及其附加符号、emoji 保持完整，行尾的空格悬挂，选择或复制得到的仍是原文。`NoWrap` 优先于它。元素内部的文本都会继承它，比如日志视图只需在列表上设置一次。
- `s.TextBoxTrim` 把文本首行的顶部、末行的底部或两者（`s.TrimStart`、`s.TrimEnd`、`s.TrimBoth`）裁到 `s.TextBoxEdge` 给出的字体边缘，如同 CSS 的 `text-box-trim` 和 `text-box-edge`，让元素的内边距就是字形周围的空白，无论系统给文本的是哪种字体：`s.TextBoxEdge(s.EdgeCap, s.EdgeAlphabetic)` 从大写字母顶端到基线，让徽章里的标签按大写字母居中；`s.EdgeIdeographic` 是汉字、假名和谚文所在的表意字框，取自它们回退到的字体，如拉丁界面字体中的中文；`s.EdgeText`（默认）是字体的上伸部和下伸部；`s.EdgeEx` 是 x 的顶端。各行保持原有高度，随首行一起上移，元素按裁掉的量变矮；笔画可能超出元素。`s.TextBoxTrim` 只作用于元素自身的文本，文本输入框不裁切；`s.TextBoxEdge` 会被继承。不使用裁切的应用不会链接相关代码。
- `s.SelectionColor`：选中文本的高亮颜色，代替主题的 `Selection`，例如彩色气泡上的文本需要在气泡上看得见的高亮；`s.CaretColor`：文本输入框插入符的颜色。

```go
var heading = s.Of(
	s.FontSize(24),
	s.FontWeight(s.Bold),
	s.LineHeight(1.25),
	s.MaxLines(2),
)

ui.Text("Everything you need to ship a desktop app").Style(heading)
```

阿拉伯语、希伯来语等从右到左书写的文字按 Unicode 双向算法塑形和排序，方向取自每个段落的第一个强方向字符。

`Element.Truncated()` 返回一个读取器，表示在窗口的上一帧中，元素的文本是否因 `MaxLines` 或行宽不足而以省略号截断；对没有自身文本的元素（如按钮），表示其中的文本是否被截断。它在截断文本或让文本放得下的那一帧之后改变，例如工具提示只在名称被截断时才显示完整名称：

```go
name := ui.Text(file.Name).Style(s.MaxLines(1))
cut := name.Truncated()
```

## 选择

`Selectable` 让用户在 `ui.Text`、`ui.Textf` 或 `ui.RichText` 元素中选择文本：拖动、双击选择单词、三击选择段落，或用 Shift 加方向键；用 Cmd+C（Linux 和 Windows 上为 Ctrl+C）或“编辑”菜单的“拷贝”复制它；Cmd+A 全选。在所在滚动容器的边缘附近或越过边缘拖动会滚动容器，越近越快，选择跟随滚入的文本。它的上下文菜单有“拷贝”和“全选”：

```go
ui.Text(apiKey).Style(s.Font("monospace")).Selectable()
```

选择高亮使用主题的 `Selection` 颜色，另一个元素获得焦点时清除。

在容器上，`Selectable` 让其中的文本共用一个选择，按构建顺序从一段延续到下一段，如文稿的一页或聊天记录：拖动可跨越段落，Shift 加方向键会继续进入下一段文本（Up 和 Down 保持所在列；Home、End、Ctrl+Home 和 Ctrl+End，在 macOS 上为 Cmd+Up 和 Cmd+Down，跳到两端），“拷贝”用换行符连接选中的各部分：

```go
ui.Column().Selectable().Children(func() {
	ui.Text("First paragraph.")
	ui.RichText(func() {
		ui.Text("A ")
		ui.Text("styled").Style(s.FontWeight(s.Bold))
		ui.Text(" one.")
	})
	ui.Text("Posted 2 hours ago").Unselectable()
	ui.Button("Reply")
})
```

控件（按钮、文本输入、链接）中的文本保留控件自己的交互，`Unselectable` 把一段文本或一个容器排除在外，内部的 `Selectable` 容器有自己的选择。按下 `RichText` 中的链接会打开它；在链接旁边按下则开始选择。按下一段文本会把焦点交给这段文本，辅助技术会读出它；这段文本消失时，焦点回到容器。容器或其中的某段文本拥有焦点且窗口拥有键盘时，选择才会显示；其中的某段文本被移除、隐藏、禁用或更改时，选择会消失（在末尾添加文本，如正在撰写的回复，会保留选择）。

`CopyData` 替换“拷贝”放到剪贴板上的内容：它的函数得到各个部分，每部分是一个 `ui.SelectedText`（段落的 `Element`、它的 `Text`，以及选中的 `Start` 和 `End` rune），并返回 `transfer.Data`，如文稿复制段落时在段落之间加空行，同时也提供 HTML。`SelectedTexts` 返回各个部分，`Selecting` 返回指针是否仍在选择；两者在绑定或 effect 中都会跟踪选择，如应用在按键松开后于选择旁显示操作：

```go
var doc ui.Element
doc = ui.Column().Selectable().CopyData(copyParagraphs).Children(paragraphs)
ui.Show(func() bool { return len(doc.SelectedTexts()) > 0 && !doc.Selecting() }, func() {
	ui.Button("Quote").OnClick(quote)
})
```

一个部分的 `Element.ID()` 表明它在哪段文本中，可用作应用为其文本所记信息的键。在 `Selectable` 之前给容器的上下文菜单仍是它的菜单（`m.EditItems()` 往其中加入“拷贝”和“全选”），选择不处理的按键会交给之前 `OnKey` 给它的函数，如文稿的 Copy as Markdown：

```go
doc.OnKey(copyMarkdownKey).ContextMenu(func(m *ui.Menu) {
	m.EditItems()
	m.Item("Copy as Markdown").OnClick(copyMarkdown)
}).Selectable()
```

## 富文本

`ui.RichText` 用在它内部创建的元素组成一个段落，如同 HTML 的行内元素组成段落。它内部的 `ui.Text`、`ui.Textf` 或 `ui.Link` 是它文字中的一段（run）：其 `Style` 叠加在段落的样式之上，并且它像在别处一样自己跟随自己的信号。所有文本段的文字一起换行，组成一个段落，遇到换行符则组成多个段落：

```go
ui.RichText(func() {
	ui.Text("Read ")
	ui.Link("the guide", "https://example.com/guide")
	ui.Text(", then run ")
	ui.Text("go test").Style(s.Font("monospace"), s.Background(s.Palette.Surface))
	ui.Textf(". %d drafts left.", drafts).Style(s.FontWeight(s.Bold))
})
```

段落自己的 `Style` 就是文本的样式，它的文本段继承这一样式，与 `ui.Text` 相同。在它内部的 `ui.Show`、`ui.For` 和 `ui.Dynamic` 在各自的位置添加和移除文本段，`Hidden` 把一段从文字中移除。单独的 `Text` 内部没有元素：在它上面调用 `Children` 会 panic。

与任何文本一样，文本段的 `Style` 设置的属性优先于段落和祖先的，`false` 和 `0` 也是：`s.Italic(false)` 让斜体引文中的书名或术语保持正体，强调中的强调也是如此，如同 CSS 在 `em` 中的 `font-style: normal`；`s.Underline(false)` 去掉段落的下划线，`s.WavyUnderline(false)` 去掉它的波浪（画成直线），`s.LetterSpacing(0)` 去掉它的字间距。

```go
ui.RichText(func() {
	ui.Text("“We read ")
	ui.Text("Middlemarch").Style(s.Italic(false))
	ui.Text(" every winter.”")
}).Style(s.Italic(true))
```

带 `OnClick` 的文本段，如 `ui.Link` 或 `ui.Text(…).OnClick(fn)`，是一个链接。它默认使用 `s.Palette.Accent`，悬停时显示下划线，除非它的 `Style` 另有设置（包括 `s.Hover`）。Tab 和 Shift+Tab 依次停在每个链接上，焦点环围绕链接文字所占的每一行，Enter 或 Space 激活它；辅助技术把每个链接读作文本中的链接，`ui.Link` 的 URL 作为它的值，并可以聚焦或按下它。

文本段自己的 `Tooltip`、`ui.TooltipBase` 和 `ContextMenu` 在它的文字旁显示。菜单构建不出任何项的文本段，以及带菜单的文本段旁边的文字，保留文本外围的菜单，例如其 `Selectable` 容器的菜单：

```go
ui.RichText(func() {
	ui.Text("Saved to ")
	ui.Link(path, "").OnClick(func() { reveal(path) }).
		Tooltip("Reveal in Finder").
		ContextMenu(func(m *ui.Menu) {
			m.Item("Copy Path").OnClick(func() { ui.Current().WriteClipboard(path) })
		})
})
```

文本段的 `Style` 还接受只有一段文字才有的属性：

- `Padding` 为它的 `Background` 加内边距，背景随后紧贴字形，如键帽或提及标签：左右内边距占用行内空间，两者中较大的那个在文本段的开头；上下内边距只影响绘制，覆盖在周围的行上。`Radius` 为背景加圆角。
- `BaselineShift` 把它升到基线之上，为负时降到基线之下，配合较小的 `FontSize` 用于上标和下标。行会为它留出空间，它的下划线也随之移动。
- `WavyUnderline`、`DottedUnderline`、`DecorationColor`、`TextShadow`、`TextStroke` 以及[样式](#样式)中的其他文本属性，只作用于这一段。

```go
keyCap := s.Of(s.Background(s.Palette.Surface), s.Radius(4), s.Padding(2, 6))

ui.RichText(func() {
	ui.Text("recieve").Style(s.WavyUnderline(true), s.DecorationColor(s.Palette.Danger))
	ui.Text(" · press ")
	ui.Text("⌘S").Style(keyCap)
	ui.Text(" · E = mc")
	ui.Text("2").Style(s.FontSize(9), s.BaselineShift(6))
	ui.Text(" · ")
	ui.Text("Sale").Style(ui.TextShadow(0, 2, 3, s.Palette.Accent))
})
```

`ui.Spans` 以数据的形式给出文本段：`[]ui.Span`，或者它们的函数、信号、memo 或 `Async`，并跟随其变化，如语法高亮器的记号、标出匹配项的搜索结果文字。每个 `ui.Span` 有它的 `Text` 和自己的 `Style`。在 `RichText` 内部，这些文本段延续它的段落，每个 span 的 `Style` 叠加在 `Spans` 元素的样式之上；单独使用时，它们自成一个段落：

```go
ui.RichText(func() {
	ui.Text("Run ")
	ui.Spans(func() []ui.Span { return highlight(code.Get()) }).Style(s.Font("monospace"))
})

ui.Spans([]ui.Span{
	{Text: "3 matches in "},
	{Text: "main.go", Style: s.FontWeight(s.Bold)},
})
```

`ui.Span` 不能用 `==` 比较。

## 句中的元素

在 `RichText` 内部创建的其他任何元素，如按钮、徽标、头像或图片，作为一个方框立在文字之间，如同 CSS 的 `inline-block`，并随文字换行：

```go
badge := s.Of(s.Background(s.Palette.Surface), s.Padding(2, 6), s.Radius(8), s.FontSize(12))

ui.RichText(func() {
	ui.Text("Press ")
	ui.Button("Save").OnClick(save)
	ui.Text(" to save. Assigned to ")
	ui.Box().Style(badge).Children(func() { ui.Text(assignee.Name) })
	ui.Text(".")
})
```

每个元素的宽度是它在文本宽度内测得的宽度，并以自己的第一条基线（按钮或徽标的是其文字的基线）立在行的基线上，没有基线时以底边立在基线上；外边距围绕在它周围，它也像其他元素中的任何元素一样继承文本的文本属性。它的 `BaselineShift` 把它移离基线，如同 CSS 的 `vertical-align`：例如一个伸到基线以下 4 DIP 的公式，

```go
ui.Box().Style(s.Width(w), s.Height(h+4), s.BaselineShift(-4)).
	Draw(func(p *ui.Painter, r ui.Rect) { formula.Draw(p, r) })
```

这些元素和在别处一样接受点击、焦点、悬停和工具提示。被文本的行截掉的元素（如 `MaxLines` 截掉的）会隐藏，直到放得下为止，`Truncated` 会报告这一截断。辅助技术读文本时在每个元素的位置读出它的名称，并在文本的节点内找到其中的控件。选择并复制文本时，每个元素的位置复制的是它显示的文字。

要在链接内或以自己的样式换行的文字是文本段，而不是元素：包着 `Text` 的 `Box` 是一个不会断开的方框。

## 字体与塑形

文本由系统的文本引擎（macOS 上为 Core Text，Windows 上为 DirectWrite，Linux 上为 Pango）以系统界面字体排版和绘制，其他文字和 emoji 回退到系统字体。`s.Font("monospace")` 选择系统的等宽字体，`ui.RegisterFont` 注册嵌入的 TrueType 或 OpenType 字体：

```go
//go:embed Inter.ttf
var inter []byte

func init() {
	if err := ui.RegisterFont(inter, "Inter"); err != nil {
		log.Fatal(err)
	}
}
```

字体族传入 `""` 会保留字体自己的字体族名称；传入自定义名称则把特定字形归到 `s.Font("Inter")` 或 `Theme.Font` 之下。

`ui.FontFamilies()` 像字体设置那样列出文本可用的字体族：先是应用注册的，再是系统的，各自按不区分大小写的顺序排列，并说明是否 `Monospaced`、是否 `Registered`。第一次调用会询问系统，安装了很多字体时需要一些时间；之后的调用复用这个列表，直到 `RegisterFont`。在浏览器中，列表只包含注册的字体族。

在 `Element.Draw` 中自定义绘制时：

- `ui.ShapeText(text, style, width)`（或 `c.ShapeText` / `p.ShapeText`）为 `Painter.Text`、`Painter.TextColored` 和 `Painter.Decorate` 塑形一个自动换行的段落。
- `ui.Shape(text, ui.Font{...})` 把单行文本塑形为 `[]ui.Glyph`，供 `Painter.Glyphs` 使用（`ui.Font` 支持 `Family`、`Size`、`Weight`、`Italic`、用于 `"liga=0"` 等 OpenType 标签的 `Features`、`Lang`、`Thicken`、`Antialiased` 和 `Metrics()`）。
