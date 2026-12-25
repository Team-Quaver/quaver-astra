# 文本输入

<!-- preview text-input 250 -->

`ui.TextInput` 创建一个编辑 `*ui.Signal[string]` 的单行文本框，`ui.TextArea` 创建多行的。键入的内容写入信号；在绑定、memo 或 `ui.Effect` 中读取它，以响应编辑。

```go
name := ui.NewSignal("")
notes := ui.NewSignal("")

ui.TextInput(name).
	Placeholder("Name").
	OnSubmit(func() { greet(name.Peek()) }).
	Label("Name").
	Style(s.Width(320))

ui.TextArea(notes).
	Placeholder("Notes, on as many lines as you like").
	Label("Notes").
	Style(s.Width(320), s.MinHeight(80), s.MaxHeight(160))
```

## 选项

`*ui.TextInputElement` 和 `*ui.TextAreaElement` 都内嵌 `ui.Element`，并接受：

- `Lines(min, max)` 用于 `TextArea`，让它随文本增高，从 `min` 行到 `max` 行，超过后滚动，如消息框随输入增高：`ui.TextArea(draft).Lines(1, 8)`。它的 `MinHeight`（主题默认 80 DIP）仍然生效：`s.MinHeight(0)` 让它可以只有一行高。
- `Placeholder(s)` 在文本框为空时显示淡色文字；没有设置 `Label` 时，它也为辅助技术命名文本框。
- `OnSubmit(fn)` 在 `TextInput` 中按 Enter 时运行 `fn`，在 `TextArea` 中则是按 Cmd+Enter（Windows 和 Linux 上为 Ctrl+Enter）时。
- `ReadOnly(v)` 为 true 时禁止编辑文本，隐藏光标，但仍允许聚焦、选择、滚动和复制。它接受 `bool`，或给出它的信号、memo 或函数。
- `InputMethod(v)` 设置系统输入法是否在字段中组字，默认开启。关闭后，按键输入键盘布局的字符，不进行组字，适合在开着拼音时由安全密钥输入一次性密码的字段；组字时关闭会丢弃正在组的字。它接受 `bool`，或给出它的信号、memo 或函数。浏览器无法关闭输入法，iOS 和 Android 会忽略它。
- `Disabled(v)` 让文本框变灰，并阻止单击和聚焦。
- `Style` 覆盖文本框的外观（内边距、宽度、高度、边框、聚焦时的边框颜色、字体）。

要在处理器中让文本框获得焦点，用 `Ref` 保留引用并调用 `Focus`：

```go
var search ui.Element
ui.TextInput(query).Placeholder("Search").Ref(&search)
ui.Shortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
```

## 尺寸和滚动

`TextInput` 保持在一行内，并横向滚动以让光标可见。

`TextArea` 在自身宽度处换行，文本的每个段落占一行高，至少三行，且不低于它的 `MinHeight`（默认 80 DIP）：折行超出这个高度的文本会带滚动条纵向滚动，并让光标保持可见；超出 `s.Height` 或 `s.MaxHeight` 的文本也一样。每次按键只重新塑形它改动的段落；设置了高度的文本区域只排版视口中的段落和光标所在的段落，其他段落的高度在显示之前都是估算的，因此包含成千上万个段落的文本，打开、滚动和响应按键都和短文本一样快。

## 带样式的片段

`TextRanges(v)` 给文本框中文本的片段加样式，比如消息框把输入中的提及显示出来：每个 `ui.TextRange` 给从 `Start` 到 `End`（不含）的 rune 一个 `Color`、一个 `Weight`，以及一个框：带 `Radius` 的 `Background`、边框（`BorderWidth`、`BorderColor`）和 `PaddingX`，即第一个 rune 之前和最后一个 rune 之后的留白，光标、选区和点击都按它计算。它接收一个列表，或者给出列表的函数、信号或 memo，并随文本变化而跟随：

```go
draft := ui.NewSignal("")
ui.TextInput(draft).TextRanges(func() []ui.TextRange {
	var out []ui.TextRange
	for _, m := range mentions(draft.Get()) {
		out = append(out, ui.TextRange{Start: m.Start, End: m.End,
			Color: s.Palette.Accent, Background: s.Palette.Selection, Radius: 4, PaddingX: 2})
	}
	return out
})
```

片段以 rune 计，可以重叠和嵌套，就像带属性字符串的属性一样：`Color` 和 `Weight` 各取最后一个设置它的片段的值，框取最后一个有填充、边框或留白的片段。一个片段把它的框画成一个整体，不论其他片段给其中的 rune 什么颜色；在行折断处，或在 `TextArea` 中换行结束段落处，框被断开，只在两端留白和圆角，如同 CSS 的 `box-decoration-break: slice`。多次调用会叠加，每次的片段排在之前调用的片段之后。密码框不显示它们；输入法的组合文本在光标处不带样式显示，或显示在包着它的片段的框内。

## 在各行旁边绘制

`TrackLines()` 返回一个 `ui.Reader[ui.TextLines]`，告诉 `TextArea` 在窗口上一帧把各行排在哪里、滚动了多远，用来在文本旁边画行号或标记。这些行是文本的行，以换行符分隔：`Count()`；`Top(i)` 从第一行顶部算起（`Top(Count())` 是文本的高度）；`At(y)` 是某个高度处的行；`Rows(i)` 是文本框折行时这一行各视觉行开始的位置，以 rune 计。`Origin` 是第一行在文本框内开始的位置，`ScrollY` 是滚动了多远：第 `i` 行显示在 `Origin.Y + Top(i) - ScrollY`。在移动了各行的一帧之后它会变化，比如编辑、新的宽度或滚动：

```go
area := ui.TextArea(code)
lines := area.TrackLines()
gutter := ui.Box().Style(s.Width(36), s.Overflow(s.Clip))
gutter.Draw(func(p *ui.Painter, r ui.Rect) {
	l := lines.Get()
	for i := l.At(l.ScrollY); i < l.Count(); i++ {
		y := r.Y + l.Origin.Y + l.Top(i) - l.ScrollY
		if y > r.Y+r.H {
			break
		}
		p.Text(p.ShapeText(strconv.Itoa(i+1), s.FontSize(11), 0), r.X+4, y, s.Palette.TextMuted)
	}
})
ui.Effect(func() { lines.Get(); gutter.Repaint() })
```

文本框只排视野中的行及其附近的行；其余行的高度在显示前是估计的，滚动条的也一样。

## 滚动文本

`area.ScrollTo(x, y)` 把文本滚动到距开头 `y` DIP 处，单位与 `TrackLines().Get().ScrollY` 相同，可用来恢复阅读位置，或让源文窗格跟随旁边的预览。给定动画时，如 `area.ScrollTo(0, y, ui.Smooth)`，平滑滚动过去。下一次绘制把偏移量限制在文本的范围内，只排进入视野的行。光标、选区和输入法组合文本都留在原处；之后键入文字或移动光标时，照常滚动到光标所在处。`NoWrap` 的文本框还会横向滚动到 `x`。两个窗格折行不同时，用 `TextLines.Top` 把源文行号换算成偏移量：

```go
lines := area.TrackLines()
area.ScrollTo(0, lines.Get().Top(line))
```

## 长文本：TextBuffer

`*ui.TextBuffer` 把文本保存在一棵持久化的分块树中：编辑只复制它触及的块，而不是整个文本；`Snapshot` 不花任何代价就能保留文本的一个版本，可从任何 goroutine 读取。`ui.TextAreaBuffer(buf)` 和 `ui.TextInputBuffer(buf)` 像 `TextArea` 和 `TextInput` 编辑信号那样编辑它，且从不整体复制：

```go
doc := ui.NewTextBuffer(contents)

ui.TextAreaBuffer(doc).Style(s.Width(style.Fill), s.Height(style.Fill))

// Saving in the background, from the version as it is now.
snap := doc.Snapshot()
go func() { f, _ := os.Create(path); snap.WriteTo(f); f.Close() }()
```

偏移量以 rune 计数：`Len`、`Slice`、`Replace`、`LineCount`，以及快照的 `Line`、`LineRange` 和 `LineAt`。`UTF16Offset`、`RuneOffset`、`TextForRange` 和 `ReplaceUTF16` 转换系统文本服务使用的 UTF-16 偏移量。`Set` 和 `Restore` 替换文本，视图把这当作来自应用的替换（它们的撤销历史会清空）；视图要跟随的编辑须在主线程上进行，即在处理器和 effect 中，或用 `Context.Post` 投递到主线程。`Version` 计数编辑次数，`Edits` 同样返回它，并在绑定中跟随它，例如显示文本长度的状态行。

## 编辑

文本输入遵循平台的编辑惯例：

- 指针选择：单击放置光标，拖动或 Shift+单击选择，双击选择单词，三击选择段落，之后拖动可按单词或段落扩展选择。
- 键盘导航：方向键按字素簇移动，macOS 上 Option+方向键（其他平台为 Ctrl+方向键）按单词移动，Home/End（macOS 上还有 Cmd+Left/Right）移到行的两端，Cmd+Up/Down（其他平台为 Ctrl+Home/End）移到文本的两端。加上 Shift 即可选择。在 `TextArea` 中，Up、Down、Page Up 和 Page Down 按换行后的行和页移动。在 macOS 上，Emacs 的 Control 键与系统文本框中一样可用：Control-A 和 -E 移到段落两端，-K 删除到段落末尾，-B、-F、-P、-N 移动，-H、-D 删除一个字符。
- 剪贴板和历史：Cmd+A、C、X、V、Z 和 Shift+Cmd+Z（Windows 和 Linux 上还有 Ctrl+Y）分别是全选、复制、剪切、粘贴、撤销和重做。在 Windows 和 Linux 上，Ctrl+Insert、Shift+Insert 和 Shift+Delete 也分别是复制、粘贴和剪切；没有选中内容时，Shift+Delete 与 Delete 一样删除。`TextInput` 会把粘贴文本中的换行替换为空格。
- 输入法（IME）：组合中的文本在光标处带下划线显示。和系统自己的文本框一样，系统的输入法能读取整个文本以及每一部分显示的位置：用于重新转换、把候选窗口放在单词下方，以及让屏幕键盘移动光标。一次组合输入是撤销历史中的一步。
- “编辑”菜单的“撤销”“重做”“剪切”“拷贝”“粘贴”“删除”和“全选”作用于拥有焦点的文本框，能执行时才启用。它的上下文菜单包含平台的编辑命令；`ContextMenu` 替换这个菜单，`Menu.EditItems` 把这些命令放进应用自己的菜单：

```go
ui.TextArea(notes).ContextMenu(func(m *ui.Menu) {
	m.Item("Insert Date").OnClick(insertDate)
	m.Separator()
	m.EditItems()
})
```

窗口拥有键盘时，光标按窗口的时钟闪烁；窗口失去键盘时，光标停止闪烁，不再请求帧。

编辑器自己保存光标、选择和撤销历史。应用设置信号时，会更新显示的文本，清除进行中的组合输入和重做历史，并把光标和选择限制在新的长度内。`TextSelection` 以 rune 为单位读取选择，`SetTextSelection` 设置它，如补全正在输入的单词的应用把光标放到单词之后。

## 在文本框处理之前拦截按键

`OnTextKey(fn)` 让 `fn` 在文本框处理之前看到不输入文本的按键（Enter、Tab、Escape、Backspace、Delete、方向键，以及带 Cmd 或 Ctrl 的按键）；它报告是否接管了该按键，接管后按键不再产生其他作用。`k.Text()` 读取按键到来时的文本，`k.SetText` 替换它。聊天的输入框用 Enter 发送，用 Shift+Enter 换行：

```go
ui.TextArea(draft).OnTextKey(func(k ui.TextKey) bool {
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	send(k.Text())
	k.SetText("")
	return true
})
```

输入法组合期间，按键归输入法处理。`Composing()` 报告输入法是否正在组合，读取它的绑定会跟随它，例如在用户挑选候选词时隐藏的提示。

## 屏幕键盘

`TextInput` 接受针对屏幕键盘的提示：

- `Keyboard(k)`：`ui.KeyboardDefault`、`ui.KeyboardEmail`、`ui.KeyboardNumber`、`ui.KeyboardDecimal`、`ui.KeyboardPhone`、`ui.KeyboardURL`、`ui.KeyboardSearch`、`ui.KeyboardASCII`。
- `ReturnKey(k)`：`ui.ReturnDefault`、`ui.ReturnDone`、`ui.ReturnGo`、`ui.ReturnNext`、`ui.ReturnSearch`、`ui.ReturnSend`。
- `Capitalize(k)`：`ui.CapitalizeDefault`、`ui.CapitalizeNone`、`ui.CapitalizeWords`、`ui.CapitalizeSentences`、`ui.CapitalizeCharacters`。
- `Autocorrect(on)` 打开或关闭自动更正。
- `Autofill(k)`：`ui.AutofillNone`、`ui.AutofillUsername`、`ui.AutofillPassword`、`ui.AutofillNewPassword`、`ui.AutofillOneTimeCode`、`ui.AutofillEmail`、`ui.AutofillName`、`ui.AutofillPhone`、`ui.AutofillAddress`、`ui.AutofillPostalCode`、`ui.AutofillCreditCard`。

在 macOS 和 Windows 上，`ui.KeyboardASCII`、`ui.KeyboardEmail`、`ui.KeyboardURL`、`ui.KeyboardNumber`、`ui.KeyboardDecimal` 和 `ui.KeyboardPhone` 会让输入框聚焦时从英文字母数字模式开始，输入法仍可用，失焦时恢复用户原来的输入模式。

`TextArea` 接受 `Capitalize` 和 `Autocorrect`。

```go
ui.TextInput(email).
	Placeholder("Email").
	Keyboard(ui.KeyboardEmail).
	ReturnKey(ui.ReturnNext).
	Capitalize(ui.CapitalizeNone).
	Autocorrect(false).
	Autofill(ui.AutofillEmail)
```

`ui.TextInputBase(value)` 和 `ui.TextAreaBase(value)` 像 `TextInput` 和 `TextArea` 那样编辑文本，但放在一个无外观的元素中，由你设置样式。

## 辅助功能

辅助技术看到一个由 `Label`（或 `Placeholder`）命名的文本框，带有当前值；除非是只读的，否则可以选择、插入或替换其中的文本。
