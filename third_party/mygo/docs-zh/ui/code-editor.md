# 代码编辑器

<!-- preview code-editor 320 -->

`ui/editor` 包为原生 UI 提供代码编辑器和[差异查看器](diff-viewer.md)，参照 Zed 设计：语法高亮、多个光标和选区、软换行、折叠、查找和替换、来自应用或语言服务器的补全、悬停提示、诊断和内嵌提示，把区段显示为其他内容，行与行之间的块，以及代码编辑器的命令和按键。它只布局和绘制视口中的行，因此一个一百万行的文件，滚动和编辑起来与十行的文件一样。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Kept by the app.
buf := editor.NewBuffer(source)
buf.SetLanguage(editor.LanguageFor("main.go"))
st := &editor.State{Buffer: buf, WrapGuides: []int{100}}

// In the view:
editor.View(st).Style(s.Grow(1), s.Width(s.Fill)).Focus()
```

`State` 保存编辑器的缓冲区、选项和状态（选区、折叠、滚动位置）。选项字段的零值就是默认值，即 Zed 的默认值。`View(st)` 创建一个保留式的编辑器元素：用 `Style` 设置它的样式，调用 `Focus()` 即可立刻在其中键入。

由于 `View` 是保留式的，挂载之后修改 `st` 上的选项字段，要在调用 `st.Refresh()` 时才会生效（`State` 上会改变它的方法会自动刷新，只读取的方法不会）。读取 `st.Version()`、`st.Selections()`、`st.Selection()`、`st.Cursor()`、`st.CursorPos()` 或 `st.SelectedText()` 的绑定会自动跟随编辑和光标移动，例如状态栏：

```go
ui.Text(func() string {
	pos := st.CursorPos()
	return fmt.Sprintf("Ln %d, Col %d · %d lines", pos.Line+1, pos.Col+1, st.Buffer.LineCount())
}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
```

[代码编辑器示例](../../examples/code-editor)可以编辑多种语言的文件，带有补全、代码片段、悬停提示、TODO 诊断、行号栏中的更改标记、Markdown 实时预览和差异视图。

## 缓冲区

`Buffer` 保存文本、它的撤销历史和它的语言。多个编辑器以及差异的两侧可以共享一个缓冲区：在一个编辑器中的编辑会显示在其他编辑器中，它们的光标随周围的文本移动；撤销会撤回缓冲区的最后一次编辑，无论它是哪个编辑器做的。

```go
buf.Edit(editor.Edit{Start: 0, End: 0, Text: "// Generated.\n"})
buf.Transact(func() { // one step of undo
	buf.Edit(editor.Edit{Start: a, End: b, Text: name})
	buf.Edit(editor.Edit{Start: c, End: d, Text: name})
})
if buf.Modified() {
	if _, err := buf.WriteTo(file); err == nil {
		buf.MarkSaved()
	}
}
```

偏移量以 UTF-8 字节计，`Pos` 是从 0 开始的行号和字节列号：`Pos` 和 `Offset` 在两者之间转换，`Line`、`Slice` 和 `String` 读取文本。`Set` 以可撤销的编辑替换文本，`Reset` 替换文本而不留历史。

连续输入算作一步撤销，直到插入符移动或停顿 300 毫秒；应用自己结束一段输入时（例如保存时），用 `EndGroup` 结束这一步。`EditJoined` 把编辑并入上一次编辑所在的那一步，撤销时随它一起撤回，例如在开始标签中输入时同步重命名结束标签；若撤销、重做、`EndGroup`、`Reset` 或用户移动插入符已结束那一步，这些编辑自成一步。保存一个 `Snapshot` 时若输入仍在继续，保存完成后把它传给 `MarkSavedAt`，此后输入的文本会让缓冲区保持已修改：

```go
s := buf.Snapshot()
go func() {
	if err := save(s); err == nil {
		win.Update(func() { buf.MarkSavedAt(s) })
	}
}()
```

`OnEdit` 按顺序把文本的每个版本告诉一个函数，正如与语言服务器保持同步所需：编辑前后的文本，以及被替换的范围，无论编辑来自何处（编辑器、撤销、`Reset` 或 `EditRemote`）。函数在编辑之后得到通知，每次只有一个调用：由做出编辑的 goroutine 在编辑方法返回前通知，编辑器的编辑则在做出它的命令或输入完成后通知。若另一个 goroutine 已在通知缓冲区的函数，则由那个 goroutine 在编辑做出后立即通知：可能在编辑方法返回之前或之后，也可能在编辑器同一命令的两次编辑之间。函数可以编辑缓冲区，并在返回后得知自己的编辑：

```go
off := buf.OnEdit(func(old, new editor.Snapshot, changes []editor.Change) {
	server.DidChange(new.Version(), changes, new)
})
defer off()
```

每个撤销步骤都有一个名称，供“编辑”菜单显示“撤销键入”，如同 NSUndoManager 的操作名称：`UndoName` 和 `RedoName` 返回它，没有名称的步骤返回 ""。编辑器用窗口的语言为它自己做出的步骤命名（键入、粘贴、剪切、移动行、缩进、替换、补全……）。应用用 `NameStep` 为自己的步骤命名，在 `Transact` 中或在 `Edit` 之后调用：

```go
buf.Transact(func() {
	buf.NameStep("Rename Symbol")
	buf.Edit(edits...)
})
undo.SetLabel("Undo " + buf.UndoName())
```

`EditRemote` 在撤销历史之外应用在别处做出的编辑（例如来自另一台设备或一次合并）。撤销和重做继续作用于缓冲区自己在这些编辑之上的步骤：

```go
buf.Edit(editor.Edit{Start: 0, End: 0, Text: "// Mine.\n"})
buf.EditRemote(editor.Edit{Start: end, End: end, Text: "// Theirs.\n"})
buf.Undo() // takes back "// Mine.", and "// Theirs." stays
```

与远程编辑重叠的步骤会离开历史，文本则保持原样；请传入最小的差异区段，而不是替换整个文本。光标、选区、折叠、诊断和内嵌提示随远程编辑移动，与随其他编辑一样，`Modified` 仍与最后一次 `MarkSaved` 比较。

在内部，行以 `\n` 结尾；`\r\n` 和 `\r` 结尾会逐行记住，并由 `WriteTo` 写回。`LineEnding` 返回占多数的行尾，`MixedLineEndings` 报告是否混用了行尾，`SetLineEnding` 转换每一行：

```go
ending := map[string]string{"\n": "LF", "\r\n": "CRLF", "\r": "CR"}[buf.LineEnding()]
if buf.MixedLineEndings() {
	ending = "Mixed"
}
```

应用可以用 `Snapshot.LineEndingAt(i)` 读取每行原始的行尾。没有行尾时返回空字符串。`EditWithLineEndings` 保存替换文本 `Text` 中提供的行尾，字节偏移仍与 `Edit` 一样按统一成 LF 的文本计算。下面用两个替换交换带行尾的前两行，遇到空行时也能保持两个换行独立。

```go
s := buf.Snapshot()
if s.LineEndingAt(1) != "" {
	buf.EditWithLineEndings(
		editor.Edit{Start: 0, End: s.LineStart(1), Text: s.Line(1) + s.LineEndingAt(1)},
		editor.Edit{Start: s.LineStart(1), End: s.LineStart(2), Text: s.Line(0) + s.LineEndingAt(0)},
	)
}
```

显式提供的行尾会随文件保存，也可以撤销。即使只改了行尾，这条规则仍适用。`Edit` 和 `Set` 则和粘贴一样，按顺序沿用被替换的行尾，之后沿用编辑位置的行尾。

缓冲区使用由文本块组成的持久化 rope；`Snapshot` 是一个不可变的版本，可以在任何 goroutine 中无锁读取。从另一个 goroutine 编辑时，调用 `c.Post`（或 `Window.Update`）。

## 编辑

编辑器遵循 Zed 的按键绑定（在 Linux 和 Windows 上，用 Control 代替 Command）：

- **多个光标。** Cmd+D 选中选区或单词的下一处出现；Cmd+Shift+L 选中所有出现；Cmd+Alt+Up 和 Down 在上方或下方添加光标；Alt+单击添加光标，Alt+Shift+拖动选择一列。Escape 收回到一个光标；Cmd+U 撤销一次选区变化。
- **按结构选择。** Ctrl+Shift+Right 把选区从单词向外扩展到字符串或括号；Ctrl+Shift+Left 把它缩回。
- **行。** Alt+Up 和 Down 移动行，Alt+Shift+Up 和 Down 复制行，Cmd+Shift+K 删除行，Ctrl+J 合并行，Cmd+/ 切换注释，Cmd+] 和 Cmd+[ 增加和减少缩进，Cmd+Enter 在下方新开一行。
- **键入。** 括号和引号自动闭合，并包裹选区；Enter 保留并调整缩进，并延续行注释；键入右括号或 `end` 等关键字时会减少缩进。
- **折叠。** 行号栏中的标记折叠缩进的块或连续的导入；Cmd+Alt+[ 和 ] 折叠和展开，Cmd+K Cmd+0 折叠全部，Cmd+K Cmd+J 展开全部，Cmd+K Cmd+1 到 9 按层级折叠。
- **查找。** Cmd+F 打开查找栏（区分大小写、全字匹配、正则表达式、在选区中）；Cmd+Alt+F 打开替换；Cmd+G 跳到下一个匹配项；Ctrl+G 打开“转到行”。在较窄的编辑器中，查找栏会去掉匹配计数和次要控件以适应宽度。
- **指针。** 双击选中单词，三击选中一行，拖动时按单位扩展选区并在靠近边缘时滚动，Cmd+单击转到定义。

`Run` 执行一个命令，`Bindings` 添加或覆盖按键绑定（包括通过 `ThenMods` 和 `ThenKey` 定义的组合键序列）。把某个键绑定到 `editor.NoCommand`，就把它让给应用自己的快捷键。`CommandNamed` 按名称（例如 `"selectNext"`）查找命令：

```go
st.Bindings = []editor.Binding{
	{Mods: ui.Cmd, Key: ui.KeyP, Command: editor.NoCommand}, // the app's
	{Mods: ui.Cmd | ui.Shift, Key: ui.KeyD, Command: editor.DuplicateSelection},
}

ui.Button("Sort lines").OnClick(func() {
	st.Run(editor.SortLines)
})
```

`State` 上的编程控制：

- `Selections`、`Selection`、`SetSelections`、`Select`、`Cursor`、`CursorPos`、`SelectedText`、`Insert`、`GoTo` 和 `ScrollTo`；
- `Find`、`FindMatches`、`FindQuery` 和 `SetFindQuery`；
- `Fold`、`Unfold`、`Folded` 和 `FoldImports`；
- `Focused`、`VisibleLines`、`ScrollY`、`SetScrollY`、`ScrollX`、`MaxScrollX`、`SetScrollX`、`ViewportHeight` 和 `LineTop`（`LineTop(buf.LineCount())` 是内容的总高度）。

`OnInput` 在编辑器处理之前截获 `editor.InputEvent` 值（按键、`editor.InputText`、`editor.InputCommand`、指针、滚动）；返回 true 表示消费了该事件。`NoInputMethod` 在获得焦点期间禁用系统输入法，让按键以 `editor.InputText` 的形式直接到达 `OnInput`（适用于模式编辑，例如 Vim 的普通模式；浏览器无法禁用输入法）：

```go
st.CursorShape = editor.CursorBlock // normal mode
st.NoInputMethod = true
st.OnInput = func(ev editor.InputEvent) bool {
	if ev.Kind == editor.InputText {
		return vim.normalKeys(ev.Text)
	}
	return false
}
```

## 选项

- `SoftWrap` 在编辑器的宽度或 `WrapColumn` 处换行；CJK 换行遵守开标点和闭标点的规则。`WrapIndent` 决定一行折出的后续各行从哪里开始：与该行同样缩进（`WrapIndentSame`，默认）、顶格（`WrapIndentNone`）或再缩进一级（`WrapIndentDeeper`）。
- `LineNumbers`（`LineNumbersOn`、`LineNumbersRelative`、`LineNumbersOff`）、`GutterDigits`（为零时取 3）、`GutterPadding`（行号栏与文本之间的间距：为零时有行号栏取 4 DIP、没有时取 8 DIP，为负时没有间距）、`GutterMarks` 和 `OnGutterClick`。`GutterMark` 是一个 `Color` 颜色的圆点；`Icon` 设为 `GutterError`、`GutterWarning`、`GutterInfo` 或 `GutterBookmark` 时画成对应的图标，行号栏会为图标加宽（与其他图标同在一行的书签画成小圆点）；指针停在标记上时，它的 `Tooltip` 像元素的提示一样显示。`GutterMarkColumn` 从一开始就留出图标列，设置第一个图标时文本不会移动；`GutterMarkHint` 在指针所在、还没有标记的行上淡淡地显示一个标记，并带上它的 `Tooltip`；`OnGutterMarkClick` 接收图标列中的点击，这些点击不再传给 `OnGutterClick`。
- 在 `View` 中，`Theme.ActiveLineGutter` 为光标所在行及其折行的行号栏填充背景。即使启用 `DiffState.Editable`，`DiffView` 也使用差异视图的行号栏样式。`Theme.GutterBorder` 沿行号栏右边缘的内侧绘制分隔线，取代最外层缩进引导线。两种颜色默认透明。
- `Theme.Transparent` 让 `View` 和 `DiffView` 不绘制 `Theme.Background`，应用在其后方绘制的内容会透出来。`Background` 仍应设为后方预期的颜色：变更行的底色按它计算，固定的作用域标题也仍用它填充。
- `LineBackgrounds` 和 `TextBackgrounds` 在文本和选区下方填充整行或字节区段；`st.Version()` 变化时重新计算它们。
- `TabSize` 和 `Indent`（`IndentAuto`、`IndentSpaces`、`IndentTabs`、`IndentDetect`，以及独立的 `DetectIndent`）。
- `Whitespace`（`WhitespaceSelection`、`WhitespaceNone`、`WhitespaceAll`、`WhitespaceTrailing`、`WhitespaceBoundary`）。
- 不可见字符显示为主题 `Warning` 颜色的方框中的空格，与 VS Code 的 `editor.unicodeHighlight.invisibleCharacters` 相同：除制表符外的控制字符、零宽空格和双向文本控制符等格式字符、行和段落分隔符，以及 VS Code 列出的空白字符。这样从右到左覆盖符不会重排任何内容，代码按编译器读取的顺序显示，Trojan Source（CVE-2021-42574）正是借此向审阅者隐藏代码。U+0020 以外的空格（不换行空格、U+2000 到 U+200A、U+202F、U+205F）会在原位置画出轮廓；表意空格 U+3000 不会。参与字形塑造的字符照常显示：印度系文字连写和连接文字中的连接符与不连接符（RFC 5892 的 CONTEXTJ）、emoji ZWJ 序列、所修饰字符之后的变体选择符、旗帜的标签，以及文本开头的字节顺序标记。差异视图在两侧都画出方框，统一视图的删除行中也是如此。`NoInvisibleCharacters`（`State` 和 `DiffState` 的字段）把它们都交给字体显示。
- `WrapGuides`（例如 `[]int{80, 100}`）和 `NoIndentGuides`。
- `ReadOnly`、`Placeholder`、`Label`、`NoAutoClose`、`NoFolding`、`NoActiveLine`、`NoScrollPastEnd`、`ScrollMargin`（为零时取 3；负数表示去掉边距）。
- `NoExtendCommentsAtEnd`：在行注释末尾按 Enter 会离开注释，新行保留缩进，不带注释符；在注释其余文字之前按 Enter，其余文字仍保留注释。
- `FitContent` 让编辑器的高度等于其各行的高度，以便嵌入滚动视图中；查找栏和“转到行”栏会贴在可见区域的顶部。
- `KeepScrollbars`、`NoScrollbars` 和 `Scrollbar`（`editor.ScrollbarStyle`）：

  ```go
  st.Scrollbar = editor.ScrollbarStyle{
  	TrackWidth: 14, ThumbWidth: 14, Square: true, Flush: true, MinLength: 20,
  	Thumb:  s.RGBA(121, 121, 121, 0.4),
  	Hover:  s.RGBA(100, 100, 100, 0.7),
  	Active: s.RGBA(191, 191, 191, 0.4),
  }
  ```

- `ScrollMarks` 在垂直滚动条上添加书签等应用标记。每个 `editor.ScrollMark` 为零基、左闭右开的行范围 `[Start, End)` 着色（最多绘制前 2,000 个标记）。编辑移动对应行后更新范围并调用 `st.Refresh()`。标记与诊断共用一条轨道，诊断画在标记上方：

  ```go
  st.ScrollMarks = []editor.ScrollMark{
  	{Start: 24, End: 25, Color: bookmarkColor},
  }
  st.Refresh()
  ```

- `NoScrollbarCarets` 隐藏垂直滚动条上的光标位置标记，保留滚动条滑块及更改、搜索和诊断标记。
- `Font`（`editor.Font`）和 `LineHeight`（默认是 13 DIP 的等宽字体，1.5 倍行高）。
- `CursorShape`（`CursorBar`、`CursorBlock`、`CursorUnderline`、`CursorNone`）。
- `SmoothCaret` 让获得焦点的光标在按键移动到附近位置时平滑过渡。编辑、拖动选区、滚动跳转或系统开启减少动态效果时，光标立即定位。
- `DiffBase`（`*editor.Buffer`）在行号栏中显示新增、修改和删除的标记（Cmd+F8 跳到下一处更改，Cmd+Alt+Z 还原更改）。
- `ChangeColumn` 在 `DiffBase` 尚未设置时也保留标记所在的那一列，这样文件打开后才读到基准时，文字不会移动。
- `ContextMenu func(m *ui.Menu)` 向上下文菜单追加自定义项。

## 语言与高亮

`LanguageFor`、`LanguageForText`（检查 shebang）、`LanguageNamed` 和 `Languages` 来自 `ui/syntax` 包（由 `ui/editor` 重新导出）。内置了 35 种以上的语言，包括 Go、JavaScript、TypeScript、JSON、Python、Rust、C、C++、Java、Kotlin、Scala、Swift、Dart、C#、shell、YAML、TOML、SQL、R、Ruby、Lua、PHP、CSS、HTML、ERB、Svelte、XML、Markdown、diff、Dockerfile、Makefile、Protobuf、GraphQL、Zig、Nix、Jinja 和 HCL。

### 自定义语言

用注释、字符串、单词和运算符描述你自己的语言，`editor.NewLexer` 就会生成它的分词器，大多数内置语言用的也是这个分词器：

```go
tokenizer, err := editor.NewLexer(editor.LexerRules{
	LineComments:  []string{"--"},
	BlockComments: [][2]string{{"--[[", "]]"}},
	Strings: []editor.StringRule{
		{Open: "[[", Close: "]]", Multiline: true},
		{Open: `"`, Close: `"`, Escape: '\\'},
		{Open: "'", Close: "'", Escape: '\\'},
	},
	Words: map[string]editor.TokenKind{
		"function": editor.TokenKeyword,
		"local":    editor.TokenKeyword,
		"end":      editor.TokenKeyword,
		"nil":      editor.TokenConstant,
	},
	Calls:     true, // name( is a function
	Operators: "+-*/%^#=<>~:",
})
if err != nil {
	return err
}
lang := &editor.Language{
	Name:           "Lua",
	Extensions:     []string{".lua"},
	LineComment:    "--",
	Brackets:       []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "{", Close: "}"}},
	IncreaseIndent: regexp.MustCompile(`\b(then|do|else|function\b.*\))\s*$`),
	DecreaseIndent: regexp.MustCompile(`^\s*(end|else|elseif|until)\b`),
	Tokenizer:      tokenizer,
}
st.Buffer.SetLanguage(lang)
```

`LexerRules` 还支持插值、字符串前缀、嵌套注释、注解和不区分大小写的关键字。这些规则是普通数据，因此应用可以用自己的格式从用户添加的文件中读取它们：遇到无法遵循的规则，`NewLexer` 会返回错误。`LanguageFor` 和 `Languages` 只认识内置语言，所以请先用你自己的语言匹配文件。只有当应用查找内置语言，或显示补丁或 Markdown 时，内置语言才会链接进应用。

对于规则无法描述的语言，用 `editor.TokenizerFunc` 编写分词器：

```go
lang := &editor.Language{
	Name:        "Notes",
	Extensions:  []string{".notes"},
	LineComment: "#",
	Tokenizer: editor.TokenizerFunc(func(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
		kind := editor.TokenText
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			kind = editor.TokenComment
		}
		return append(tokens, editor.Token{End: len(line), Kind: kind}), 0
	}),
}
```

### 高亮器

要用 tree-sitter 这样的增量解析器而不是逐行的分词器来高亮，把一个 `editor.HighlighterFunc` 设为 `Language.Tokenizer`：

```go
lang := &editor.Language{
	Name:      "Go",
	Tokenizer: editor.HighlighterFunc(func(snap editor.Snapshot, invalidate func()) editor.Highlighter {
		return newTreeSitterHighlighter(snap, invalidate)
	}),
}
```

`Highlighter` 实现 `Edit(old, new Snapshot, changes []Change)`、`Highlight(last int, budget time.Duration) bool` 和 `Tokens(i int, text string, dst []Token) ([]Token, bool)`。解析器可以在后台基于不可变的快照工作，准备好后调用 `invalidate()`。高亮器还可以实现 `SyntaxSelector`、`Folder`、`BracketMatcher` 和 `Indenter`。

## 补全、悬停与诊断

立即响应编辑器的请求，或者通过 `c.Post` 异步响应：

```go
c := ui.Current()
st.OnCompletion = func(r editor.CompletionRequest) {
	go func() {
		items := lsp.Complete(r.Offset)
		c.Post(func() { st.ShowCompletions(r.Offset-len(r.Prefix), items) })
	}()
}
st.OnHover = func(r editor.HoverRequest) {
	if doc, start, end, ok := lsp.Hover(r.Offset); ok {
		st.ShowHover(start, end, doc, nil)
	}
}
st.SetDiagnostics(buf.Version(), lsp.Diagnostics())
```

- `OnCompletion` / `ShowCompletions`：随着继续键入筛选补全并排序；Enter 或 Tab 插入选中的项。
- `OnHover` / `ShowHover(start, end, text, build)`：在 `HoverDelay`（默认 600 ms）之后或按 Cmd+K Cmd+I 时触发（`NoPointerHover` 禁用指针悬停）。
- `SetDiagnostics(version, ds)`：绘制波浪下划线，把消息加入悬停提示，并在垂直滚动条上做标记；诊断会跟踪自 `version` 以来的编辑。
- `SetInlays` 显示内嵌提示；`SetSuggestion` 显示可按 Tab 接受的幽灵文本。
- `OnDefinition` 在 Cmd+单击（`MultiCursorModifier` 为 `ui.Cmd` 时是 Alt+单击）和 F12 时运行；`NoDefinitionClick` 和 `NoDefinitionLink` 用于自定义链接行为。
- `ShowPopup(offset, func(panel ui.Element))` 在 `offset` 下方打开一个可获得焦点的面板（在 `panel.OnKey` 上处理按键）；Escape、在外部按下、一次编辑或 `ClosePopup` 会关闭它，并把焦点还给编辑器。
- `Rect(offset)`、`TextX()` 和 `OffsetAt(p)` 在字节偏移量与编辑器内容盒中的坐标之间转换。
- 绘制覆盖层时，以编辑器内容盒的左边缘为 x 坐标原点，单位为 DIP。内容盒位于边框和内边距的内侧。`GutterWidth()` 给出行号栏的右边缘，横向滚动时保持固定。`ColumnX(col)` 给出从 0 开始的引导列在横向滚动后、像素取整前的 x 坐标。

## 替换区段

`SetReplacements` 把字节区段显示为自定义文本、自定义元素（`Content func(e ui.Element, r editor.Replacement)`），或者什么都不显示，同时底层的缓冲区保持不变。在追踪 `st.Version()` 和 `st.Selections()` 的 `ui.Effect` 中重新应用替换（例如 Markdown 实时预览）：

```go
ui.Effect(func() {
	st.Version()
	st.Selections()
	ui.Untrack(func() struct{} {
		var rs []editor.Replacement
		for _, m := range marks(buf) {
			if !onCaretLine(m) {
				rs = append(rs, editor.Replacement{Start: m.Start, End: m.End})
			}
		}
		rs = append(rs, editor.Replacement{
			Start: box.Start, End: box.End, Label: "Not done", Interactive: true,
			Content: func(e ui.Element, r editor.Replacement) {
				e.Children(func() {
					ui.Box().Role(ui.RoleCheckBox).Label("Not done").
						Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
						OnClick(func() {
							buf.Edit(editor.Edit{Start: r.End - 2, End: r.End - 1, Text: "x"})
						}).Children(func() { ui.Text("☐") })
				})
			},
		})
		st.SetReplacements(rs)
		return struct{}{}
	})
})
```

光标把可见的替换当作单个字符跨过，并跳过隐藏的区段；`Width` 设置元素的宽度（为 0 时是一个行高大小的正方形），`Interactive` 让单击到达元素而不是文本。

## 行间块

`SetBlocks` 在行的上方或下方插入元素（例如图像或渲染出的表格），而不改动缓冲区：

```go
blocks := []editor.Block{{
	Line: img.Line, Height: 200, Label: img.Alt,
	Content: func(e ui.Element, b editor.Block) {
		e.Children(func() {
			ui.Image(img.Source).Style(s.Width(320))
		})
	},
}}
st.SetBlocks(blocks)
```

只有视口中的块才会构建；在测量之前，`Height` 估计视口外块的高度。把一个 `Block` 与一个跨越整行的空 `Replacement` 配对，就会用块替代这些行显示（如 [`examples/code-editor/preview.go`](../../examples/code-editor/preview.go) 中那样）。

## 行样式

`SetLineStyles` 用其他字体或行高绘制个别的行（例如 Markdown 标题）：

```go
var styles []editor.LineStyle
for _, h := range headings(buf) {
	styles = append(styles, editor.LineStyle{
		Line: h.Line,
		Font: editor.Font{Size: 28 - 3*float32(h.Level), Weight: 700},
	})
}
st.SetLineStyles(styles)
```

`Font` 和 `LineHeight` 的零值字段继承编辑器的设置。

## 代码片段

补全的 `Insert` 始终是纯文本。对于带 Tab 停靠点的模板，用 `editor.ParseSnippet` 解析一次，再传给 `Completion.Snippet` 或 `st.InsertSnippet`：

```go
snippet, err := editor.ParseSnippet("for ${1:index}, ${2:value} := range ${3:items} {\n\t$0\n}")
if err != nil {
	return err
}
st.ShowCompletions(start, []editor.Completion{{
	Label: "forrange", Kind: editor.CompletionSnippet, Snippet: snippet,
}})
// Or insert directly at the current selections:
st.InsertSnippet(snippet)
```

支持 `$1`、`${1}`、`${1:default}`、镜像停靠点、转义的 `$`、`{`、`}`、`\`，以及最终停靠点 `$0`。Tab 按数字顺序访问各停靠点（`0` 最后），Shift+Tab 返回上一个，Escape 退出代码片段模式。

## 样式

### 主题

`State.Theme` 在 `editor.DefaultTheme(c.Theme())` 之上覆盖颜色，后者跟随窗口的浅色或深色主题：

```go
th := editor.DefaultTheme(ui.Current().Theme())
th.Tokens[editor.TokenKeyword] = editor.TokenStyle{Color: s.RGB(0xc6, 0x78, 0xdd), Bold: true}
st.Theme = th
```

除 `Color`、`Bold`、`Italic` 外，`TokenStyle` 还能给标记加 `Underline`（下划线）或 `Strikethrough`（删除线），换用另一个 `Font` 字体族（如正文里的行内代码），按 `SizeScale` 缩放行的字号，并用 `BaselineShift` 抬高或降低（上标、下标）：

```go
th.Tokens[editor.TokenCode].Font = "monospace"
th.Tokens[editor.TokenDeleted].Strikethrough = true
```

装饰线画在排好的文字之上，只改它们（或 `Color`）不会重新排版。行高保持不变：要放大整行（如标题），用 `SetLineStyles`。

### 栏与浮层

`RenderFindBar`、`RenderGoToLine`、`RenderCompletions` 和 `RenderHover` 自定义编辑器的内置部件，替代 `editor.DefaultFindBar`、`editor.DefaultGoToLine`、`editor.DefaultCompletions` 和 `editor.DefaultHover`：

```go
st.RenderFindBar = func(bar ui.Element, f *editor.FindBar) {
	bar.Style(
		s.Direction(s.Horizontal), s.Gap(8), s.Padding(6),
		s.Background(s.Palette.Surface), s.Radius(12),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: s.RGBA(0, 0, 0, 0.2)}),
	).Children(func() {
		f.QueryInput(ui.TextInput(f.Query()).Placeholder("Search")).Style(s.Width(180))
		ui.Button(".*").Checked(f.Regexp()).OnClick(func() {
			f.Regexp().Set(!f.Regexp().Peek())
		})
		ui.Text(f.Status()).Style(s.TextColor(s.Palette.TextMuted))
		ui.Button("Next").OnClick(f.Next)
	})
}

st.RenderHover = func(panel ui.Element, h *editor.HoverCard) {
	editor.DefaultHover(panel, h)
	panel.Style(s.Background(hoverColor))
}
```

- `FindBar`：`Query()`、`Replacement()`、`CaseSensitive()`、`WholeWord()`、`Regexp()`、`InSelection()`、`Replacing()`、`Status()`、`Invalid()` 和 `Size()` 是 `*ui.Signal`；`QueryInput` 和 `ReplacementInput` 把查找栏的按键接到 `*ui.TextInputElement` 上；`Matches`、`Next`、`Previous`、`SelectAll`、`Replace`、`ReplaceAll` 和 `Close` 作用于匹配项。
- `GoToLineBar`：`Text()`、`Status()` 和 `Range()` 是 `*ui.Signal[string]`；`Input` 连接输入框；还有 `Cursor`、`LineCount`、`Target`、`Go` 和 `Close`。
- `CompletionMenu`：`Items()`、`Selected()`（`*ui.Signal[int]`）、`Prefix()`、`Item(i)`（返回一个可单击的行元素）、`Choose(i)`、`Close()`、`Font()`、`LineHeight()`、`Theme()`。
- `HoverCard`：`Diagnostics()`、`Text()`、`Content()`、`Range()`、`Font()`、`Theme()`。

主题改变时，补全列表和悬停卡片会重新构建，因此从 `Theme()` 读取的颜色始终与编辑器一致。

## 辅助功能

辅助技术将其识别为一个以 `Label` 命名的多行文本框（`RoleTextField`），带有缓冲区的文本、选区和行边界；替换以各自的 `Label` 命名，补全识别为 `RoleList`，查找栏识别为标签为“查找”的组。输入法在光标处内联组合文本。
