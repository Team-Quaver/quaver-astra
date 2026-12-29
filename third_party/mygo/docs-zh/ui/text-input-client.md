# 文本输入原语

<!-- preview text-input-client 200 -->

对于拥有自己的缓冲区、选择模型、渲染或编辑策略的控件，如代码编辑器、富文本编辑器或终端，可以给元素附加一个 `ui.TextInputClient`（或更轻量的 `ui.TextClient`）：

```go
ui.Box().Style(boxStyle).
	Label("Document").
	Role(ui.RoleTextField).
	TextInputClient(app.input).
	OnKey(app.input.key).
	OnPointer(app.input.pointer).
	Draw(app.input.draw)
```

`Element.TextInputClient` 让元素可以获得焦点，并把你的状态连接到平台的输入法和文本查询。存储（字符串、rope、间隙缓冲区或段落存储）、选择、标记文本和撤销历史都由你的客户端拥有；MyGo 不会在每次编辑时把文稿展平，也不强加格式策略。修改状态后，调用 `el.Repaint()`（或更新其他元素绑定的信号）。

[text-input 示例](../../examples/text-input)展示了一个由应用管理的小型文本框，包含组合输入、指针选择、“编辑”菜单命令和自定义绘制。对于带索引的大型文稿，`ui/editor` 在 rope 缓冲区上实现了 `TextInputClient`，只排版可见的行，见 [text-buffer 示例](../../examples/text-buffer)。

## `TextInputClient` 约定

传入一个在元素生命周期内一直保留的客户端指针。它的方法在主线程上同步运行，和事件处理器一样批量执行且不被追踪：

| 方法 | 用途 |
| --- | --- |
| `TextForRange(ui.TextInputRange) (string, ui.TextInputRange)` | 返回请求的文本，以及经过截取或调整后的实际范围。 |
| `Selection() ui.TextInputSelection` | 报告主原生选择（`Range` 和 `Reversed`）。额外的光标保留在应用状态中。 |
| `MarkedRange() (ui.TextInputRange, bool)` | 报告文稿中预编辑文本的范围，不存在时返回 false。 |
| `ReplaceText(*ui.TextInputRange, string)` | 在明确的范围内提交文本；范围为 nil 时，有标记范围就用标记范围，否则用选择。 |
| `SetMarkedText(*ui.TextInputRange, string, ui.TextInputRange)` | 替换预编辑文本，并保留其标记范围；第三个参数是相对于新标记文本的选择。 |
| `UnmarkText()` | 清除标记状态，但保留文本。失去焦点时也会调用。 |
| `BoundsForRange(ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool)` | 返回相对于元素的光标或文本几何信息及其实际范围；在屏幕外或不可用时返回 false。元素获得焦点时，会把其光标边界滚动到可见。 |
| `IndexForPoint(ui.Point) (int, bool)` | 对相对于元素的点做命中测试，返回文稿中的偏移量，或返回 false。 |

范围以 **UTF-16 码元**计数，与原生文本服务一致（macOS 上的 `NSTextInputClient`，Linux 上 GTK 的 surrounding text，Windows 上的 IMM32）。`ui.UTF16Len(s)` 和 `ui.UTF16ByteOffset(s, index)` 在 UTF-16 码元和 UTF-8 字节偏移之间转换，不会拆开代理对。

`TextInputClient` 还可以实现引擎能识别的可选接口和方法：

- `ui.TextInputSelectionSetter`（`SetTextSelection(ui.TextInputRange)`）：让屏幕键盘移动选择。
- `ui.TextInputOptions`（`NoInputMethod() bool`、`ReadOnly() bool`）：禁用输入法组合输入（如模式编辑器的普通模式中），或把字段标记为只读。
- `PointerCursor(x, y float32) s.Cursor`：根据指针相对于元素的位置返回光标形状（`0` 回退到元素的 `s.Cursor`）。
- `Command(name string, run bool) bool`：获得焦点时处理“编辑”和“格式”菜单命令（`"copy"`、`"cut"`、`"paste"`、`"selectAll"`、`"delete"` 等）；返回命令是否可用，`run` 为 true 时执行它。

键盘导航、指针选择、剪贴板策略和渲染由元素的 `OnKey`、`OnPointer`、`OnScroll` 和 `Draw` 处理器负责。要把文本和选择暴露给辅助技术，附加 `Element.Access`（逐行节点再加上 `Element.AccessChildren`）。

## `TextClient`

只需要简单的段落级输入法组合输入和光标矩形的控件，如终端，可以改为附加更简单的 `Element.TextClient(tc ui.TextClient)`：

```go
type TextClient interface {
	InsertText(s string, replace bool, from, to int)
	Compose(s string, caret int, replace bool, from, to int)
	EndComposition()
	TextInputState() ui.TextInputState
}
```

`ui.TextInputState` 带有 `Caret`（窗口坐标）、`Text`（所在的段落）、`Start` 和 `End`（以 rune 计）以及 `Multiline`。`TextClient` 也可以实现 `PointerCursor(x, y float32) s.Cursor`、`Command(name string, run bool) bool` 和 `KeyReleased(ui.KeyEvent) bool`。

## 保留的文本排版

`ui.ShapeText(text, style, width)`（或 `c.ShapeText` / `p.ShapeText`）用 Core Text、DirectWrite 或 Pango 生成一个 `*text.Layout`。`width` 为正时自动换行；为 `0` 时只在换行符处断行。按段落或行缓存排版，只重新塑形编辑触及的部分：

```go
layout := ui.ShapeText(paragraph, s.FontSize(16), availableWidth)
x, y, h := layout.Caret(runeIndex)
idx := layout.IndexAt(pointerX, pointerY)
rects := layout.Selection(startRune, endRune)

// Inside Draw:
p.Text(layout, originX, originY, p.Theme().Text)
```

逐 rune 着色（如语法高亮）用 `p.TextColored(layout, x, y, fallback, colorAt)`，下划线和删除线用 `p.Decorate(layout, x, y, from, to, color, underline, strike)`。要逐个字形放置单行文本，见[文本](text.md#字体与塑形)中的 `ui.Shape` 和 `Painter.Glyphs`。

## 富文本排版

`ui.ShapeRichText(spans, style, width)`（或 `c.ShapeRichText`，或在 `Draw` 中用 `p.ShapeRichText`，`style` 未指定字体和字号时使用窗口主题的，并使用 painter 的文本系统）像 `ShapeText` 排版字符串那样排版 `[]ui.Span`：每个片段使用其 `Style` 在 `style` 之上给出的字体，并带有其内联对象（`ObjectWidth`、`ObjectHeight`、`ObjectDescent`，它们的方框是排版中标记为 `Object` 的字形）和 `BaselineShift`。用 `p.TextSpans(layout, spans, x, y, color)` 绘制它，带上片段的颜色、背景和线条；或用 `p.TextColored`，为每个 rune 给出你自己的颜色。`ui.ShapeRichTextWith(spans, style, ui.TextShape{...})`（或 `c.ShapeRichTextWith`，或在 `Draw` 中用 `p.ShapeRichTextWith`，同上）把它排成富文本编辑器或书籍的段落：

- `Align` 在 `Width` 内对齐各行：`s.Start`、`s.Center` 或 `s.End`；`RTL` 按从右到左布局的元素中那样排版。
- `Justify` 把 `Width` 换行出来的每一行拉伸到 `Width`（每个段落的最后一行除外），加宽单词之间的空格以及汉字和假名之后的间距。`Align` 放置最后的行，以及没有可加宽之处的行，例如跨行断开的长单词。行尾的空白悬挂在 `Width` 之外，排版会保留它。
- `Indent` 让文本的第一行从段落开始的一侧向内移动这么多 DIP，并让它换行时窄这么多，如同 CSS 的 `text-indent`；换行符之后的行不缩进。
- `NoBreakWords` 让比 `Width` 更宽的单词超出 `Width`，而不是断开；`Balance`、`Pretty` 和 `BreakAll` 的换行方式与 `s.Balance`、`s.Pretty` 和 `s.BreakAll` 相同。

```go
layout := ui.ShapeRichTextWith(spans, s.Of(s.FontSize(17), s.LineHeight(1.5)),
	ui.TextShape{Width: column, Justify: true, Indent: 17 * 1.2})
```

这些都由排版自己完成，基于系统引擎断出的行，因此段落在每个平台上的换行、拉伸和缩进都相同。它的 `Lines` 给出每一行的方框（`X` 包含对齐和缩进）、基线和 rune，例如阅读器分页时用它找出下一页从哪里开始。

## 混合方向文本中的光标

做视觉导航时，保留一个 `ui.TextCaretPosition`（`Index`，以 rune 计，以及 `Affinity`）。`ui.TextDownstream` 把光标显示在其后文本的边缘，`ui.TextUpstream` 显示在其前文本的边缘：在双向文本的边界或换行处两者不同。排版的 `CaretAt` 绘制该边缘，`PositionAt` 在命中测试时保留它，`MoveCaret(position, direction)` 按文本的显示向左（负数）或向右（正数）移动一个字素。`SelectionRanges(anchor, caret)` 把视觉上的选择映射为 `ui.RuneRange`，在混合方向文本中它们之间可能有空隙：

```go
caret = layout.MoveCaret(caret, 1)
for _, r := range layout.SelectionRanges(anchor, caret) {
	rects = append(rects, layout.Selection(r.Start, r.End)...)
}
// Use the same ranges for copy, deletion and replacement in your buffer.
```
