# Markdown

<!-- preview markdown 440 -->

`ui/markdown` 包在原生 UI 中显示 Markdown：CommonMark，以及 GitHub 的表格、任务列表、删除线、自动链接、提示块、脚注和数学公式。它专为逐个 token 流式传入的语言模型回复而设计：每个块以它在源文本中的起始位置为键，因此追加文本只更新最后一个块，写到一半的语法显示为它将要变成的样子，新文本平滑地淡入显示。

```go
import "github.com/egoist/mygo/ui/markdown"

// Kept in the app's state, shared by views of a kind.
var opts markdown.Options

// In the view:
markdown.View(readme, &opts)
```

`View` 显示已完成的文稿。`src` 是一个 `string`，或返回字符串的信号、记忆值或函数，视图跟随它，只解析和更新变化了的块。`opts` 可以为 `nil`。

## 流式回复

`Stream` 显示仍在写入的 Markdown，直到 `done` 变为 true。`src` 和 `done` 都可以是值、信号、记忆值或函数：

```go
type Message struct {
	ID   int
	Text *ui.Signal[string]
	Done *ui.Signal[bool]
}

markdown.Stream(msg.Text, msg.Done, &opts)
```

追加文本时，只解析它之前仍未闭合的最外层块；没有未闭合的块时，只解析新的行：在长回复末尾追加一个 token 的开销与在开头时相同，之前的块既不会重新创建，也不会重新塑形或绘制。

`done` 为 false 时，回复的末尾会显示写到一半的语法最可能变成的样子，而不改变文本：`**bol` 显示为粗体，未闭合的代码片段显示为代码，`$$x_i`（以及启用 `parser.ExtDollarMath` 时的 `$x_i`）显示为数学公式，其中的 `_` 和 `*` 保持为 TeX 而不是强调，`[the docs](https://ex` 是待定的链接（尚不可单击），未闭合的代码围栏显示为代码。仍可能变成别的东西的行（例如段落下方的 `-` 或 `==`，或分隔行之前的表头）会等待后续内容。`done` 为 true 后，视图显示的文稿与 `View` 完全相同，同时让仍在显现的文本显示完。

### 节奏和淡入

token 是一阵一阵到达的。`Stream` 则以均匀的节奏显现文本，一次一个单词，在 250 ms 内追上进度，每个单位在 300 ms 内淡入。`Options.Reveal` 配置这些：

```go
opts.Reveal = &markdown.Reveal{
	Unit:    markdown.ByLine,         // a line at a time, once complete
	CatchUp: 400 * time.Millisecond,  // text waits at most this long
	Fade:    500 * time.Millisecond,  // and fades in over this
}
```

`ByWord`（默认值）、`ByCharacter`、`BySentence`、`ByLine` 和 `ByParagraph` 一次显示一个单位，后三种要等单位完整后才显示：句子结束于后跟空格或换行的 `.`、`!`、`?` 或 `…`，或表意文字的句末标点（`。`、`！`、`？`），或行尾。`AtOnce` 不控制节奏，立即显示文本。`Fade` 为负数时关闭淡入，桌面的“减少动效”也会关闭它。

### 回复显示完毕后

回复的最后几个字节会在最后几个词显现和淡入完毕之前到达。`ViewElement.Revealed()` 返回一个 `ui.Reader[bool]`，在收到的所有文本都已显示且淡入完毕时为 true，这样聊天可以在淡入结束后显示回复的时间戳或操作：

```go
md := markdown.Stream(msg.Text, msg.Done, &opts)
ui.Show(func() bool { return msg.Done.Get() && md.Revealed().Get() }, func() {
	ui.Text(msg.Time).Style(s.TextColor(s.Palette.TextMuted))
})
```

立即显示的文本（`AtOnce`、`View` 或一次编辑）会立即算作已显现；没有淡入时，在最后一个单位显示时算作已显现。有更多文本时，它又变为 false。对于 `Stream`，还要检查 `msg.Done.Get()`，让操作等到流结束。

## 聊天

把每条消息显示为[列表](list.md)的一行，用户已经位于底部时，随 token 到达滚动到末尾。完整的流式聊天示例见 [`examples/markdown-chat`](../../examples/markdown-chat)。

### 换行

CommonMark 把段落中的单个换行读作空格，因此逐行写成短句的消息会连成一段。`Options.PreserveLineBreaks` 把它们显示为真正的换行，如聊天应用那样：段落的各行保留自己的行，文稿中的列表和引用也一样，复制的文本保留这些换行。复制的 Markdown 把它们保留为硬换行，因此粘贴到别处时也显示为换行。文稿的源文本不变。

## 选择和复制

视图中的文本是一个跨所有块的选区，如在浏览器中那样。复制会把选中的文本放到剪贴板，段落之间有空行，列表项各占一行，表格单元格以制表符分隔；它会以 HTML 格式复制，以便连同格式粘贴到[富文本编辑器](rich-text-editor.md)、邮件或文字处理软件中；也会以 Markdown 格式复制（`transfer.Markdown`）。上下文菜单中的 Copy as Markdown，以及 Shift+Cmd+C（Linux 和 Windows 上为 Shift+Ctrl+C），会复制选区的源文本，补全它截断的强调、代码和链接；没有选区时则复制整个文稿。回复流入时，文本会保持选区。

用 `Options.Menu` 在 Copy as Markdown 后追加操作。打开菜单时，回调会收到选区的 Markdown，没有选区时收到空字符串。例如，聊天应用可以在回复中引用选中的文字，同时保留剪贴板内容。启用 `ShareSelection` 时，菜单由外层容器提供，视图不会调用这个回调。

```go
opts.Menu = func(m *ui.Menu, selection string) {
	if selection != "" {
		m.Separator()
		m.Item("Quote").OnClick(func() { quote(selection) })
	}
}
```

`ShareSelection` 把选区交给视图周围的 `Selectable` 容器，例如跨越聊天各条消息的一个选区。在另一个视图中共享选区的视图（例如 `Code` 钩子由一段 Markdown 代码块生成的视图）共享那个视图的选区，那个视图的 Copy as Markdown 会把它的文本复制为它自己源文本的 Markdown。

### 在视图中查找

`HighlightText` 在视图显示的内容中（而不是在其源码中）标记 [`ui.TextHighlight`](find-bar.md#在文本中查找) 找到的内容：段落、标题、列表、引用、表格和代码块都一样，标记绘制在字形之下，源码以及“拷贝”和“拷贝为 Markdown”拷贝的内容保持不变。它会跟随流式输入的回复。配合 `ui.FindBar`，就是文档中的查找：

```go
found := &ui.TextHighlight{
	Terms:   func() []string { return []string{query.Get()} },
	Current: func() int { return match.Get() },
}
ui.FindBar(finding, query, found.Count, match)
markdown.View(doc, nil).HighlightText(found)
```

## 链接、提及和图像

默认情况下，`#anchor` 链接在视图内滚动，`http`、`https` 和 `mailto` 地址在系统浏览器中打开。其他链接（包括相对路径和 `javascript:` URL）不会触发任何操作。在 `OnLink` 中返回 `true` 表示自行处理或忽略链接，返回 `false` 则保留默认行为。下面的处理器在应用内打开指定的指南，其他链接交给视图处理。

```go
opts.OnLink = func(url string) bool {
	if url != "guide.md" {
		return false
	}
	showGuide()
	return true
}
```

- `LinkColor` 按链接的目标（包括提及、引用和代码链接）为链接文本着色，返回 true 时代替 `Theme.Link`：

  ```go
  opts.LinkColor = func(dest string) (markdown.Color, bool) {
  	return s.Hex("#6b7280"), isCitation(dest)
  }
  ```

- `Resolve` 通过返回 `(dest, true)` 把提及（`@octocat`）和引用（`#123`）变成链接。
- `CodeLink` 通过返回 `(dest, true)` 把行内代码片段（例如 `` `src/app.go:12` ``）变成链接。
- `markdown.Slug(text)` 返回标题文本对应的 GitHub 标题锚点 slug。

指针停在链接上，或键盘焦点来到链接时，链接显示一个工具提示：它的标题，或者在链接文本不是地址本身时显示它的地址（自动链接不显示）。`Preview` 根据链接的目标，用应用自己的提示代替每个链接（包括提及和引用）的提示：返回一个填充提示的函数，与 `ui.TooltipBase` 的相同，或者返回 nil 使用普通提示。它在提示显示时运行，因此显示应用手头已有的内容，例如之前获取的页面标题，其余内容在后台获取。提示的文本也向辅助技术描述该链接。

`LinkMenu` 根据链接的目标为每个链接提供它自己的[上下文菜单](context-menu.md)，例如为聊天回复中链接的文件提供 Copy Path 和 Reveal in Finder。它代替视图外 `Selectable` 容器的菜单，`EditItems` 把文本的 Copy 和 Select All 放回菜单中。指向 `#某个标题` 的链接、脚注引用，以及目标仍在流式传入的链接，保留它们外围的菜单：

```go
opts.LinkMenu = func(m *ui.Menu, url string) {
	m.Item("Copy Path").OnClick(func() { copyPath(url) })
	m.Item("Reveal in Finder").OnClick(func() { reveal(url) })
	m.Separator()
	m.EditItems()
}
```

### 锚点

当 `OnLink` 为 nil 或返回 `false` 时，单击 `#a-heading` 链接只会滚动当前视图，即使多个视图共用同一个 `*markdown.Options`。脚注引用始终直接滚动到对应的脚注，不调用 `OnLink`，并将焦点交给脚注旁的返回链接；激活返回链接会滚动回刚才的引用并恢复其键盘焦点，同一脚注有多处引用时也是如此。`Anchor` 让文档打开在某个标题或 HTML 锚点处，就像文档阅读器打开 `guide.md#install`：它是一个函数（例如信号的 `Get`），返回带或不带 `#` 的 slug 或 `<a id="…">` / `<a name="…">` 锚点名。和 GitHub 一样，slug 与前面某个标题相同的标题依次加上 `-1`、`-2` 等：第二个 `## Install` 是 `#install-1`。当没有标题匹配该 slug 时，标题、段落、表格单元格或独立锚点行中的显式 HTML 锚点（`<a id="goals"></a>` 或 `<a name="goals"></a>`）也会被解析。文档首次显示时、另一个文档替换它时，以及 `Anchor` 变化时，视图把目标块滚动到外围滚动容器的顶部；仍在流式传入的目标会在出现时滚动到。`ViewElement.ScrollToAnchor` 随时滚动到某个锚点，并报告文档中是否有它：

```go
anchor := ui.NewSignal("#install")
opts.Anchor = anchor.Get

md := markdown.View(guide, &opts)
// Later, from a table of contents:
md.ScrollToAnchor("configuration")
```

`AnchorBlock` 为 `Anchor`、`ScrollToAnchor` 以及视图自己跟随的链接查找锚点所指的块。给定视图的文档（见[解析器](#解析器)）和去掉 `#` 的锚点，它返回块的索引，或返回 -1 表示查找该 slug 的标题。笔记应用可以像 Obsidian 的 `[[note#^block-id]]` 那样，跳到以 `^block-id` 结尾的段落：

```go
opts.AnchorBlock = func(d *parser.Document, name string) int {
	if !strings.HasPrefix(name, "^") {
		return -1 // a heading's slug
	}
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind == parser.Paragraph && strings.HasSuffix(strings.TrimSpace(d.Lines(i)), " "+name) {
			return i
		}
	}
	return -1
}
```

表格的行或单元格会把整个表格滚动到可见处。文档属于视图：只读取它，不要修改它。

### 目录

`md.Headings()` 按文档顺序返回当前展示的顶层 Markdown 标题，每项包含 `Text`、`Level` 和 `Anchor`。重名锚点沿用视图的内置编号规则，引用块或列表中的标题也会占用名称。侧栏可以把锚点交给 `md.ScrollToAnchor` 来跳转。

```go
ui.For(md.Headings, func(h markdown.Heading) string { return h.Anchor }, func(h markdown.Heading) {
	ui.Button(h.Text).Style(s.Margin(0, 0, 0, float32(h.Level-1)*12)).
		OnClick(func() { md.ScrollToAnchor(h.Anchor) })
})
```

目录会跟随源文档的编辑，以及流式视图逐步展示的标题。视图从已有的解析结果中读取标题，标题变化时才更新目录。

### 链接图标

`LinkIcon` 根据链接的目标和周围文本的字号，在链接文本开头放一个图标：一个 `InlineObject`，即宽 `Width`、基线以上高 `Height`、基线以下深 `Depth` 的盒子，由 `Draw` 绘制。单击图标等同于单击链接，图标与链接的第一个词保持在同一行，复制时不产生任何内容。它返回 false 时链接没有图标，仍在流式传入的链接暂时也没有：

```go
opts.LinkIcon = func(dest string, size float32) (markdown.InlineObject, bool) {
	if !strings.HasPrefix(dest, "http") {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{
		Width: size * 1.2, Height: size * 0.86, Depth: size * 0.14,
		Draw: func(p *ui.Painter, r ui.Rect) {
			p.Icon(globe, ui.Rect{X: r.X, Y: r.Y, W: size, H: size}, linkColor)
		},
	}, true
}
```

图像在 `LoadImage` 于后台 goroutine 上加载它之前显示它的描述；没有 `LoadImage` 时，视图不会从网络或磁盘加载任何东西。`markdown.FileImages(dir)` 加载相对于 `dir` 的 PNG、JPEG、GIF 和 SVG 文件。只包含图像的段落按图像的自然尺寸显示它们，最宽不超过视图的宽度，缩小时保持它们的形状：

```go
opts.LoadImage = markdown.FileImages(filepath.Dir(docPath))
```

应用自己获取并解码图像时（例如带自己的授权、大小限制或缓存），用 `SetImage` 提供它们。共享这些选项的视图会立即显示它，无论有没有 `LoadImage`；已经显示或正在等待该图像的视图会接着显示它，仍在进行的加载不会替换它。传入 nil 会忘掉该图像，之后创建的视图会再次加载它：

```go
opts.SetImage("https://example.com/chart.png", ui.NewBitmap(decoded))
```

## 任务列表

任务列表项（`- [ ]` 和 `- [x]`）显示复选框。没有 `OnTask` 时，它们只用于显示。设置了 `OnTask` 时，单击复选框（或在它具有焦点时按 Space 或 Enter）会以源文本中从 1 开始的行号和请求的状态调用 `OnTask(line, checked)`。复选框反映的是源文本，因此要在 `OnTask` 中更新 Markdown 的信号：

```go
opts.OnTask = func(line int, checked bool) {
	lines := strings.SplitAfter(note.Peek(), "\n")
	mark := "[ ]"
	if checked {
		mark = "[x]"
	}
	l := lines[line-1]
	i := strings.Index(l, "[")
	lines[line-1] = l[:i] + mark + l[i+3:]
	note.Set(strings.Join(lines, ""))
}
```

## 代码

围栏代码用 `ui/syntax` 包的分词器高亮，每次从上一行的状态出发处理一行，并以 32 行为一块排版，因此流式传入的代码只更新最后一块。每个代码块显示它的语言和一个 Copy 按钮（围栏仍未闭合时禁用），并可横向滚动，除非 `Options.WrapCode` 为 true。代码中的制表符每 4 列一停。

`CodeBlock` 为每个代码块替换 `markdown.DefaultCodeBlock`，`Code` 替换特定语言（例如 `"mermaid"`）的代码块。两者都在代码块出现时运行一次；在绑定或 `ui.Dynamic` 中读取 `b.Code()` 和 `b.Open()`，以跟随流式传入的代码块：

```go
opts.Code = map[string]func(*markdown.CodeBlockView){
	"mermaid": func(b *markdown.CodeBlockView) {
		ui.Dynamic(func() {
			if b.Open() {
				markdown.DefaultCodeBlock(b) // still streaming
				return
			}
			ui.Image(renderDiagram(b.Code()))
		})
	},
}
opts.CodeBlock = func(b *markdown.CodeBlockView) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(b.Language).Style(s.FontWeight(s.Bold))
		b.Body()       // highlighted, selectable code
		b.CopyButton() // copy button
	})
}
```

直接在钩子中或在 `ui.Show` 的分支中调用时，`b.Code()` 和 `b.Open()` 只读取一次，开发构建会[报告](views.md)这样的读取：在流式传入期间出现的代码块会一直停留在当时的样子。

代码以四列宽的制表符缩进，与编辑器一致；钩子可在生成代码块之前设置 `b.TabSize`，使用其他制表位，例如以两列缩进的语言：

```go
opts.CodeBlock = func(b *markdown.CodeBlockView) {
	if b.Language == "js" {
		b.TabSize = 2
	}
	markdown.DefaultCodeBlock(b)
}
```

`SourceLine` 是代码块在视图源文本中开始的行，从 1 开始：它的起始围栏，或缩进代码的第一行。围栏代码块中代码的第 k 行是源文本的第 `SourceLine()+k` 行，因此把代码块显示为其中 Markdown 的视图时，可以把那个视图的任务按它们在源文本中的行交给外层视图的 `OnTask`：

```go
opts.Code = map[string]func(*markdown.CodeBlockView){
	"tasks": func(b *markdown.CodeBlockView) {
		start := b.SourceLine()
		markdown.View(b.Code, &markdown.Options{OnTask: func(line int, checked bool) {
			opts.OnTask(start+line, checked)
		}})
	},
}
```

## 数学公式和 HTML

位于 `$$…$$`、`\[…\]` 或 `\(…\)` 之间的数学公式以代码字体显示其 TeX（启用 `parser.ExtDollarMath` 时 `$…$` 也是，货币除外）。`Options.Math` 改为渲染独立显示的数学公式块，TeX 变化时在 `ui.Dynamic` 中重新运行。

原始 HTML 块默认显示为文本，这样回复就无法隐藏内容；仅包含空 HTML 锚点（`<a id="…"></a>`、`<a name="…"/>`）的块除外，未设置 `Options.HTML` 时默认隐藏。`Options.HTML` 改为渲染 HTML 块（例如 `<details>` 或 `<think>`）。在行内文本中，格式标签（`<b>`、`<i>`、`<u>`、`<s>`、`<code>`、`<kbd>`、`<mark>`、`<sub>`、`<sup>` 和 `<br>`）会自动生效；HTML 锚点标签（不含 `href` 的 `<a id="…">`、`<a name="…">` 及其闭合 `</a>`）不显示内容，同时可作为锚点跳转目标。

`InlineMath` 根据 TeX 和周围文本的字号，把文本中的数学公式变成段落中的一个 `InlineObject`，随单词一起换行。以文本或 Markdown 复制时，它是自己的源文本，例如 `$x_i$`。它返回 false 时，公式显示为 TeX。每当所在段落变化时都会询问它，流式传入时每一帧都会，因此要保留它生成的结果：

```go
opts.InlineMath = func(tex string, size float32) (markdown.InlineObject, bool) {
	f, err := formula(tex, size) // laid out once, kept by TeX and size
	if err != nil {
		return markdown.InlineObject{}, false
	}
	return markdown.InlineObject{Width: f.W, Height: f.Ascent, Depth: f.Descent, Draw: f.Draw}, true
}
```

## 自定义块

视图对每个块先询问 `Block`，传入视图的文档和块的索引；它返回 true 时，由它生成的内容代替该块，它不处理的块照常显示。块变化时（例如流式传入时）会再次询问它，之前生成的内容随之移除：

```go
opts.Block = func(d *parser.Document, i int) bool {
	b := d.Block(i)
	if b.Kind != parser.Quote || !strings.HasPrefix(d.Lines(i), "Note:") {
		return false
	}
	callout(d.Lines(i))
	return true
}
```

## 前置元数据

文档开头的元数据（`---` 行之间的 YAML，或 `+++` 行之间的 TOML）由 `parser.ExtFrontmatter` 扩展读取，`Default` 不包含它：以分隔线开头的回复不是前置元数据。`EnableFrontmatter` 打开该扩展并保留其他扩展（没有设置任何扩展时使用 `Default`），并把元数据显示为一个可折叠的代码块，初始时折叠：

```go
opts.EnableFrontmatter()
```

只启用 `parser.ExtFrontmatter` 时，视图读取元数据并隐藏它，应用也不会链接可折叠块。`Block` 可以按应用的需要显示它，使用块的 `Info`（`yaml` 或 `toml`）和 `Lines`（围栏之间的元数据）。单独选中元数据时，它像代码一样按行复制。

## 样式

视图继承窗口的主题和外观（浅色和深色）。`Theme` 只把非零字段覆盖到 `markdown.DefaultTheme(c.Theme())` 之上：

```go
opts.Theme = &markdown.Theme{
	FontSize:     15,
	Link:         s.Hex("#7c3aed"),
	CodeFont:     "JetBrains Mono",
	BlockSpacing: 1,
	Headings: [6]markdown.HeadingStyle{
		{Size: 1.8, Weight: s.Bold, Rule: true},
		{Size: 1.4, Rule: true},
	},
}
```

`Theme` 配置字体和行高（`Font`、`FontSize`、`LineHeight`、`CodeFont`、`CodeLineHeight`）、颜色（`Text`、`Muted`、`Link`、`Strong`、`Code`、`CodeBackground`、`Rule`、`Mark`、`Checkbox`）、字重（`StrongWeight`、`LinkWeight`）、代码字号（`CodeSize`、`InlineCodeSize`）、间距（`BlockSpacing`、`ItemSpacing`、`ListIndent`）、标题（`Headings`）、块引用和 GitHub 提示块（`QuoteBar`、`QuoteText`、`QuoteBarWidth`、`Alerts`）、代码块（`CodeBlockBackground`、`CodeBlockBorder`、`CodeBlockRadius`、`CodeBlockPadding`、`CodeColors` / `markdown.DefaultCodeColors()`）以及表格（`TableBorder`、`TableHeader`、`TableStripe`、`TableCellPadding`、`TableMaxColumn`）。以 em 为单位的长度随 `FontSize` 缩放。

## 辅助功能

列表和列表项为 `RoleList` 和 `RoleListItem`，表格为 `RoleTable`、`RoleRow`、`RoleColumnHeader` 和 `RoleCell`，任务复选框为带勾选状态的 `RoleCheckBox`（设置了 `OnTask` 时可获得焦点并可交互），图像由其替代文本命名（`RoleImage`），代码块是以其语言命名、带一个复制代码按钮的组。前置元数据是名为 Front matter 的组，其标题是一个展开/折叠控件，打开时为展开状态。

## 解析器

解析器是一个独立的包 `ui/markdown/parser`，不依赖 `ui` 或第三方包。`Parse` 解析字符串，`Append` 追加文本，`Edit` 编辑一个范围，都只重新解析变化的部分：

```go
d := parser.Parse(src)
d.Append(token)
for i := range d.Children(0) { // top-level blocks
	b := d.Block(i)
	if b.Kind == parser.CodeBlock {
		fmt.Println(b.Language(), d.Lines(i))
	}
}
html := d.HTML()
```

块和行内元素是按文稿顺序排列的扁平切片，各自带有字节边界（`Start`、`End`）和 `Next`。`Inlines` 在首次读取时才惰性解析一个块的行内元素。`parser.New(ext)` 选择扩展（包括 `parser.ExtFrontmatter`、`parser.ExtDollarMath`，以及在 `HTML()` 中转义原始 `<script>`、`<style>`、`<iframe>` 等的 `parser.ExtTagFilter`），`SetStreaming` 启用流式补全。

它在线性时间内通过 CommonMark 0.31.2 规范和 GitHub 扩展的全部 652 个示例，并在中日韩字符和全角标点旁放宽 `*` 和 `~~` 的强调规则，因此 `**结论。**后文` 会渲染为粗体。

<!-- repository-only:start -->

## 运行基准测试和测试

```sh
CGO_ENABLED=0 GOMAXPROCS=1 go test ./ui/markdown/... -run '^$' -bench . -benchmem
go test ./ui/markdown/... -v
```

<!-- repository-only:end -->
