# 富文本编辑器

<!-- preview rich-text-editor 300 -->

`ui/richtext` 包编辑带属性的文本，如同 macOS 上的 NSTextView，以及绑定到 `AttributedString` 的 SwiftUI `TextEditor`。它支持：

- **格式：** 粗体、斜体、下划线、删除线、行内代码、字体、字号和颜色。
- **链接：** 单击打开，可由应用设置，或用 ⌘K 设置。
- **段落：** 标题、项目符号列表、编号列表和任务列表、嵌套引用、代码块、表格和对齐。
- **附件：** 行内的图像和自定义绘制，以及作为独立块的应用元素。
- **编辑：** 文字处理器的快捷键、Markdown 快捷方式、“格式”菜单，以及连同文本一起恢复格式的撤销。
- **交换：** 富文本复制粘贴（JSON、HTML、RTF、Markdown、纯文本），以及按当前输入属性组合文本的输入法。

编辑器以段落组成的虚拟 [`ui.List`](list.md) 为基础，因此只布局和绘制视口中的段落：在 100,000 个段落的文稿中键入，只会更新被编辑的段落。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

doc := richtext.NewDocument(richtext.NewText("Hello"))

richtext.Editor(doc, richtext.EditorOptions{
	Label:    "Note",
	OnChange: func() { save(doc.Text()) },
}).Style(s.Grow(1), s.Width(s.Fill))
```

[notes 示例](../../examples/notes)是一个笔记应用，带有格式工具栏、链接浮层、“格式”菜单和 JSON 持久化。

## 文本

`richtext.Text` 是一个不可变的值，由段落（`ParagraphStyle`）组成，段落又由带样式的文本段（`Attributes`）组成。方法返回一个共享未变化结构的新 `Text`，因此为撤销、保存或从其他 goroutine 读取而保留版本，开销很小且没有数据竞争。

```go
note := richtext.TextOf(
	richtext.Paragraph{Style: richtext.ParagraphStyle{Heading: 1}, Runs: []richtext.Run{{Text: "Groceries"}}},
	richtext.Paragraph{Style: richtext.ParagraphStyle{List: richtext.Tasks}, Runs: []richtext.Run{
		{Text: "Milk, "},
		{Text: "oat", Attributes: richtext.Attributes{Weight: 700}},
	}},
)
note = note.Format(0, 9, func(a *richtext.Attributes) { a.Color = s.RGB(37, 99, 235) })
note = note.ReplaceString(note.Len(), note.Len(), "\nBread", richtext.Attributes{})
```

偏移量以 rune 计数，包括换行符。

- **读取：** `String`、`PlainText`、`Paragraphs`、`Runs`、`AttributesAt`、`ParagraphStyleAt`。
- **变换：** `Replace`、`ReplaceString`、`Format`、`FormatParagraphs`。
- **编解码：** `MarshalJSON`、`UnmarshalJSON`、`Markdown`、`HTML`、`ParseMarkdown`、`ParseHTML`、`ParseRTF`。

零值的 `Attributes` 继承编辑器的字体、字号和颜色。在 `Code`、`Link` 和 `Tag` 的边缘键入时，它们不会延伸。`ParagraphStyle.QuoteDepth` 记录嵌套引用的层级，与列表的 `Indent` 互相独立（`Quote: true` 且层级为 `0` 时表示层级 `1`）。`ParagraphStyle.Align` 使用 `richtext.Alignment`（`AlignStart`、`AlignCenter`、`AlignEnd`）。

列表和表格以扁平方式存储：列表项的 `Indent` 是它的嵌套层级；表格的行是段落，其 `Row` 为 `HeaderRow` 或 `BodyRow`，单元格以制表符分隔，`Columns` 是对齐字符串（`l`、`c`、`r` 或 `-`）。

`ParagraphStyle.ID` 让你为段落附加稳定的应用 ID，它们会跟随编辑，在撤销/重做后保留，并序列化到 JSON。用 `doc.IdentifyParagraphs(newID)` 自动为新段落分配 ID：

```go
doc := richtext.NewDocument(chapter)
doc.IdentifyParagraphs(func() string { return rand.Text() })
```

## 文稿

`richtext.Document` 保存当前的 `Text`、选择、输入属性和撤销历史。在主线程上使用它（从其他 goroutine 用 `c.Post` 投递更新）。

读取方法（`Text`、`Version`、`Selection`、`TypingAttributes`、`Formatting`、`CanUndo`、`CanRedo`）是响应式的：调用它们的绑定、memo 和 effect 会自动跟随文稿的变化，因此格式工具栏会与选择保持同步：

```go
f := ui.NewMemoFunc(doc.Formatting, func(a, b richtext.Formatting) bool { return a == b })
tool := s.Padding(4, 9)
toolOn := s.Of(tool, s.Background(s.Palette.Accent.Alpha(0.18)))

ui.Button("B").OnClick(doc.ToggleBold).Style(s.Dynamic(func() s.Attr {
	if f.Get().Bold == richtext.FormatOn {
		return toolOn
	}
	return tool
}))
```

`Formatting` 以 `FormatOff`、`FormatOn` 或 `FormatMixed` 报告每种字符格式，同时报告 `Link`、`Paragraph` 和 `ParagraphsMixed`。

| 方法 | 作用 |
|---|---|
| `ToggleBold`、`ToggleItalic`、`ToggleUnderline`、`ToggleStrikethrough`、`ToggleCode` | 在选择或输入属性上切换一种格式 |
| `Format(fn)` | 更改任意文本段属性 |
| `SetLink(url)` | 设置或移除（`""`）链接 |
| `SetHeading(level)`、`ToggleList(kind)`、`ToggleQuote`、`ToggleCodeBlock`、`Indent(levels)`、`SetAlign(a)` | 设置选中段落的格式 |
| `FormatParagraphs(fn)` | 更改任意 `ParagraphStyle` 字段 |
| `ToggleChecked(i)` | 切换 rune `i` 处的任务复选框 |
| `InsertText`、`Insert`、`InsertAttachment` | 替换选择 |
| `Edit(fn)` | 把多个操作作为一个撤销步骤执行 |
| `Undo`、`Redo`、`BreakUndoCoalescing` | 在撤销历史中移动 |
| `UndoName`、`RedoName` | 撤销或重做将要处理的那一步做了什么，例如“键入”或“格式”，供“编辑”菜单显示“撤销键入”；`Edit.Name` 为应用自己的步骤命名 |
| `SetText` | 替换文稿并清除历史 |
| `IdentifyParagraphs(newID)` | 为没有 ID 的段落分配 ID |

```go
doc.Edit(func(e *richtext.Edit) {
	e.ReplaceString(0, 0, "Dear Ann,\n", richtext.Attributes{})
	e.Format(0, 8, func(a *richtext.Attributes) { a.Italic = true })
})
```

## 编辑器

`richtext.Editor(doc, opts...)` 绘制一个具有文本区域外观（背景、边框、圆角、聚焦时的边框、内边距）的编辑器；`richtext.EditorBase` 省去这些，供自定义外框使用。

`EditorOptions` 配置：

- `Label`（默认 `"Rich text"`，随窗口语言翻译）和 `Placeholder`；
- `Font`（字体族）、`FontSize`（DIP）和 `LineHeight`（em）；
- `ReadOnly`（可选择、可复制、链接可单击）和 `NoMarkdown`（禁用 Markdown 输入快捷方式）；
- `OnChange func()`：用户在编辑器中每次编辑后运行；
- `OnLink func(url string)`：处理链接单击，而不是在系统浏览器中打开 `http`、`https` 和 `mailto` URL；
- `OnLinkCommand func()`：处理 ⌘K / Ctrl+K（如打开链接浮层）；
- `TagStyle func(tag string) s.Attr`：为带 `Tag` 的文本段设置样式；
- `Theme *richtext.Theme`：自定义颜色、标题、列表、代码、表格和间距；
- `Menu func(m *ui.Menu)`：替换默认的上下文菜单。在选区之外右击会先把光标放到点击处，编辑器获得焦点，于是菜单的命令作用在那里；
- `OnCommand func(name string) bool`：拦截“编辑”和“格式”菜单命令（如 `"paste"`、`"copy"`、`"bold"`）；返回 true 表示接管该命令；
- `OnKey func(key ui.Key, mods ui.Modifiers) bool`：在编辑器处理按键之前拦截它们（如补全弹出框的方向键、Enter 和 Escape）；
- `HideMarker func(style richtext.ParagraphStyle) bool`：不绘制列表标记，但保留其空间和单击目标；
- `Spans func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span`：以另一种方式绘制段落 `p`：它得到段落绘制所用的文本段，返回拆分、着色或调整字距后的文本段，文本保持不变（如按语言高亮代码块，或标出拼写检查发现的单词）。段落布局时会询问它，段落变化时再次询问；`SpansVersion func() int`（例如信号的 `Get`）的值变化时，所有段落重新布局；
- `Space func(p int) float32`：在段落 `p` 上方留出更多空间，为负数时减少空间（最少为零），例如列表在拖动项将要放下的位置打开一个空隙。在代码块上方，更多的空间是其背景之外的外边距。编辑器会跟随它读取的信号；
- `NoScrollbar`：不绘制编辑器自己的滚动条，用于在可滚动页面中与文本等高的编辑器；在滚动条所在位置按下会作用于文本。

```go
spell := ui.NewSignal(0) // bumped as the spell checker finds more
richtext.Editor(doc, richtext.EditorOptions{
	SpansVersion: spell.Get,
	Spans: func(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
		if st.CodeBlock {
			return highlight(spans) // split by token, each colored
		}
		return markMisspelled(p, spans)
	},
	Space: func(p int) float32 {
		if p == dropAt.Get() {
			return 32 // room where a dragged item would go
		}
		return 0
	},
})
```

光标按窗口的时钟闪烁：两次闪烁之间编辑器不请求帧，窗口处于后台时也不请求。拖动选择越过编辑器的顶部或底部时，文本会滚动，指针离得越远滚得越快，到文本末尾时停止。

超过几千个 rune 的段落（例如整段粘贴的日志）分块布局，每块从一行的开头开始，因此其换行与整体布局相同：在其中输入时只重新布局正在编辑的块，而不是整个段落。

### 快捷键

| 操作 | macOS | Windows 和 Linux |
|---|---|---|
| 粗体、斜体、下划线 | ⌘B、⌘I、⌘U | Ctrl+B、Ctrl+I、Ctrl+U |
| 删除线 | ⇧⌘X | Ctrl+Shift+X |
| 代码 | ⌘E | Ctrl+Shift+E |
| 链接 | ⌘K | Ctrl+K |
| 编号列表、项目符号列表、任务列表 | ⇧⌘7、⇧⌘8、⇧⌘L | Ctrl+Shift+7、8、L |
| 增加缩进、减少缩进 | ⌘]、⌘[（列表中为 Tab / ⇧Tab） | Ctrl+]、Ctrl+[ |
| 起始对齐、居中、末尾对齐 | ⌘{、⌘\|、⌘} | Ctrl+L、Ctrl+E、Ctrl+R |
| 标题 1–6、正文 | ⌥⌘1–⌥⌘6、⌥⌘0 | Ctrl+Alt+1–6、Ctrl+Alt+0 |
| 上一个、下一个段落 | ⌥↑、⌥↓ | Ctrl+↑、Ctrl+↓ |
| 文稿开头、结尾 | ⌘↑、⌘↓ | Ctrl+Home、Ctrl+End |

除非设置了 `NoMarkdown`，Markdown 快捷方式会在键入时设置格式：`# ` 到 `###### `、`- `、`* `、`+ `、`1. `、`[ ] `、`[x] `、`> `、```` ``` ````+Enter，以及行内的 `**bold**`、`*italic*`、`_italic_`、`` `code` `` 和 `~~strikethrough~~`。

[“格式”菜单的角色](../menus.md#角色)（`RoleFormatMenu`、`RoleBold`……）会自动路由到获得焦点的富文本编辑器。

## 主题

`EditorOptions.Theme` 用非零字段覆盖 `richtext.DefaultTheme()`，后者的颜色使用 `s.Palette` 令牌，自动跟随浅色和深色外观：

```go
violet := s.Hex("#7c3aed")
richtext.Editor(doc, richtext.EditorOptions{
	FontSize:   15,
	LineHeight: 22.0 / 15,
	Theme: &richtext.Theme{
		Link:             violet,
		Checkbox:         violet,
		ParagraphSpacing: 0.6,
		Headings: [6]richtext.HeadingStyle{
			{Size: 24.0 / 15, Weight: 800, LineHeight: 30.0 / 24},
		},
	},
})
```

长度以相对于 `FontSize` 的 em 为单位，`Padding` 和 `QuoteBarWidth`（DIP）除外。`FirstLineIndent` 缩进正文段落的首行，`ParagraphSpacing` 在正文段落之间增加间距。

## 几何信息和滚动

- `doc.VisibleParagraphs()` 返回 `[]richtext.ParagraphBox`（`Index`、`Start`、`Top`、`Height`，以 DIP 为单位，相对于编辑器顶部），用于在编辑器旁对齐页边或装订线。
- `doc.CaretRect()` 返回 `(ui.Rect, bool)`，即光标相对于编辑器的方框，可用于锚定补全弹出框（`/` 或 `@`）。
- 编辑器拥有键盘焦点时，光标所在的行在其上方段落改变高度（块变高、`Space` 留出空间、应用插入段落）时保持不动：移动的是它上方的文本，就像浏览器让获得焦点的元素保持原位一样。滚动到顶部时，或没有键盘焦点时，视口顶部保持不动。
- `doc.ScrollToParagraph(i, align)` 把段落 `i` 滚动到 `s.Start`、`s.Center`、`s.End` 或 `0`（最近）的位置，不移动光标。
- `doc.ScrollBy(dy)` 把编辑器滚动 `dy` 个 DIP，最远到文本的尽头，并报告是否移动了：应用在文本上拖动自己的东西时，在靠近边缘处滚动它。
- `doc.ContentHeight()` 返回 `(float32, bool)`，即文本连同其周围空间的高度，用于让编辑器与文本等高：

```go
// Size the editor to its text, in a page that scrolls.
h := ui.NewSignal[float32](0)
richtext.EditorBase(doc, richtext.EditorOptions{
	NoScrollbar: true,
	OnChange: func() {
		if ch, ok := doc.ContentHeight(); ok {
			h.Set(ch)
		}
	},
}).Style(s.Dynamic(func() s.Attr { return s.Height(h.Get()) }))
```

## 表格

表格把单元格并排布局，列宽根据最多前 100 行计算。Tab / Shift+Tab 在单元格之间移动（在末尾时添加一行），Enter 添加一行（在空的最后一行上则退出表格），Backspace/Delete 从不合并单元格，离开单元格的行时 Up/Down 在行之间移动。复制表格会同时写入 `richtext.Format` 和以制表符分隔的纯文本。

## 附件和块

附件是一个 `richtext.ObjectReplacement`（U+FFFC）rune，它的 `Attributes.Attachment` 持有一个 `*richtext.Attachment`：

```go
photo, _ := ui.DecodeBitmap(data)
doc.InsertAttachment(&richtext.Attachment{Image: photo, Name: "Beach", Width: 240})
```

设置 `Draw func(p *ui.Painter, r ui.Rect)` 可绘制自定义的行内标签（如 [`examples/notes`](../../examples/notes) 所做的那样）。

设置 `Element func(width float32) ui.Element` 可把单独占据一个段落的附件渲染为可交互的块元素（如卡片或图表）。元素在其段落位于视口中时创建，传入文本的宽度，第一次布局时也是如此；Enter 或 Tab 把焦点移入其中，Escape 把焦点交还给文本：

```go
card := &richtext.Attachment{
	Name:   "Poll",
	Height: 44,
	Element: func(width float32) ui.Element {
		return ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("Vote").OnClick(vote)
		})
	},
}
doc.InsertAttachment(card)
```

`KeepBuilt` 让元素无论其段落是否在视口中都会创建并保留：正在播放的视频或填了一半的表单在文本滚走时保留其状态，元素在视口外改变高度时，周围的文本保持原位：

```go
video := &richtext.Attachment{
	Name:      "Demo",
	Height:    180,
	KeepBuilt: true,
	Element:   func(width float32) ui.Element { return player(width) },
}
```

## 输入法

编辑器像 NSTextView 一样，是系统输入法在其整段文本上的客户端：输入法可以读取其中任意范围，在跨越多个段落的选区处组合输入，在任意位置标记和替换范围（如重新转换和手机的自动更正），并按所查询范围的方框放置候选窗口。组合中的文本以当前输入属性显示在光标处并带下划线，提交之前不在文本中；被它替换的选区和提交是同一步撤销。屏幕键盘可以移动选区，就像按住 iOS 空格键时那样。焦点离开时，组合中的文本按原样提交。

## 复制、粘贴和 Markdown

复制会写入 `richtext.Format`（JSON）、HTML 和纯文本。粘贴读取可用的最丰富格式：依次为 `richtext.Format`、HTML、RTF、Markdown（`transfer.Markdown`），然后是纯文本。“粘贴并匹配样式”（⇧⌥⌘V）以当前输入属性粘贴纯文本。

`Text.Markdown()` 导出带 GitHub 表格、任务列表、删除线和行内格式的 CommonMark；`richtext.ParseMarkdown` 用 `ui/markdown/parser` 把它读回来。用户没有设置格式的文本会按原样写回：代码围栏的信息字符串（`ParagraphStyle.CodeInfo`，如 `go`）、段落内的换行（读作 U+2028 行分隔符，编辑器显示为换行），以及编辑器不显示的行内 HTML（作为文本保留）。`Markdown()` 只在字符否则会被读作 Markdown 时才加反斜杠，因此编辑器可以代替纯文本输入框，发送的 Markdown 就是输入的内容。

## 辅助功能

辅助技术看到一个以 `Label` 命名的多行文本字段，带有它的文本和选区，以及各文本段的格式：字体、字重、斜体、下划线、颜色、链接和标题，屏幕阅读器在文本中移动时会读出它们。块的元素位于其中。
