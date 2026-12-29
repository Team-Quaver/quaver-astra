# 差异查看器

<!-- preview diff-viewer 340 -->

`editor.DiffView` 以分栏或合并视图显示两段文本之间的更改，带有行内的单词差异、折叠的未更改行，还可以选择实时编辑新文本一侧。每一侧都是一个带语法高亮、选区和命令的[代码编辑器](code-editor.md)，只排版和绘制视图中的行。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

lang := editor.LanguageFor("main.go")
before, after := editor.NewBuffer(original), editor.NewBuffer(edited)
before.SetLanguage(lang)
after.SetLanguage(lang)
diff := &editor.DiffState{Old: before, New: after, Editable: true}

// In the view:
editor.DiffView(diff).Style(s.Grow(1), s.Width(s.Fill))
```

`DiffState` 保存两个缓冲区、选项、已展开的范围和滚动位置。选项字段为零值时使用默认值。`DiffView` 挂载之后修改 `DiffState` 的字段，要调用 `diff.Refresh()`（在 `DiffSplit` 和 `DiffUnified` 之间切换 `Layout` 需要重新挂载 `DiffView`，例如放在 `ui.Dynamic` 中）。

查看器会自动跟随任一缓冲区中的编辑。读取 `diff.Hunks()`、`diff.Stats()` 或 `diff.Comparing()` 的绑定会以响应式的方式跟随变化。

总计超过 10,000 行或 1 MB 的文本在主线程之外比较差异，因此打开大文件也不会让界面卡住：差异完成之前，`Comparing()` 报告 true，同时对 `New` 的编辑照常进行。

不可编辑的空的一侧不显示任何行（与 `git diff` 的计数方式一致）。比较行时连同末尾的换行符一起比较，缺少末尾换行符时标记 `"No newline at end of file"`。`Editable` 的差异会保留末尾换行符之后的空行，以便通过键入追加行。

## 空白比较

设置 `IgnoreWhitespace: true` 后，行匹配会忽略行内的 ASCII 空白。重新缩进的代码块中，仅涉及空白的编辑在视图、`Hunks()` 和 `Stats()` 中按未更改处理。展开这些行时，两侧仍显示各自的原始文本。更改行内的高亮也不包含更改词前后的空白。新增或删除的行，以及只读视图中的文件末尾换行差异，仍会参与比较。

在缩进影响语法的语言中，或在字符串内部，空白变化可能改变程序行为。应用可以让审查者在默认的精确比较与此模式之间切换。视图挂载后修改 `diff.IgnoreWhitespace` 并调用 `diff.Refresh()` 即可。Revert 和 Keep 会复制当前差异块的原始行，包括其中的空白。`SetPatch` 加载的局部补丁遵循补丁给出的更改。用 `SetPatchFiles` 加载完整文件时，切换模式会重新比较缓冲区。

## 布局

- `Layout`：`editor.DiffSplit`（旧文本在左，新文本在右，一起滚动）或 `editor.DiffUnified`（删除的行在其更改上方行内显示）。
- `SplitPercent`：分栏布局中旧文本一侧所占宽度的百分比（为 0 时为 50%）。用户可以拖动分隔条，或在它具有焦点时用方向键移动它；保存 `diff.SplitPercent` 以记住用户的偏好。
- `Connectors`：在分栏布局中，把两侧之间的细线加宽成一列，用色带把旧文本一侧的每处更改连到新文本一侧对应的位置，效果和 IDE 的 diff 相同。两侧各按自己的行高排列，不再为对方新增的行留空白填充，并按相同的距离一起滚动；缺少某处更改的那一侧，会在这些行本应所在的位置画一条线，通向色带。色带的颜色取自两端的行，`DiffBars` 的更改色条会让位给色带。两侧各有自己的分隔条，新文本一侧的只显示横条：`RenderSeparator` 收到的这些分隔条设置了 `Blank`。在统一布局中不起作用，默认关闭。
- `SideMin`：分栏布局中每侧的最小宽度（DIP），用于应用需要比行号栏加 12 列文本更宽的情况，例如在某一侧的行旁显示卡片。分隔条会停在这里，辅助技术读到的范围也到此为止。
- `Inline`：`editor.DiffInlineWordAlt`（默认值，合并相隔 1 个字符的单词）、`DiffInlineWord`、`DiffInlineWordLine`、`DiffInlineChar` 或 `DiffInlineNone`。
- `Indicators`：`editor.DiffBars`（默认值）、`DiffClassic`（`+` / `-`）或 `DiffNoIndicators`。`NoBackground` 隐藏更改行的底色；`NoLineNumbers` 隐藏行号。
- `ContextLines`：更改周围保留的未更改行数（为 0 时为 3；负数表示不保留）。折叠的连续行显示分隔条，每次单击展开 `ExpansionLines` 行（为 0 时为 100），按住 Shift 则全部展开。`ExpandUnchanged`、`ExpandAll()` 和 `CollapseAll()` 控制折叠。
- `Wrap` 让长行换行，同时保持配对的行对齐；`FitContent` 让查看器的尺寸容纳所有行，以便嵌入滚动视图中。
- `ScrollPastEnd`、`KeepScrollbars`、`NoScrollbars`、`Font`、`LineHeight`、`TabSize`、`Theme`、`Bindings` 和 `MultiCursorModifier` 与[代码编辑器](code-editor.md#选项)中的相同。
- 垂直滚动条使用主题的 `Added`、`Deleted` 和 `Modified` 颜色标记两侧的更改；单击或拖动轨道即可跳转。用 `ScrollMarks` 可以在任一侧添加审查评论等应用标记（更新后调用 `diff.Refresh()`）。每个 `editor.DiffScrollMark` 为零基、左闭右开的范围 `[Start, End)` 着色，并跟随折叠的上下文、自动换行和合并视图中的删除行。行号使用该侧当前缓冲区中的索引（`SetPatch` 下为补丁中的行），编辑移动对应行后需更新范围：

  ```go
  diff.ScrollMarks = []editor.DiffScrollMark{
  	{Side: editor.DiffOld, Start: 12, End: 13, Color: commentColor},
  }
  diff.Refresh()
  ```

  启用 `FitContent` 时由外层容器负责滚动，差异查看器本身没有垂直轨道可绘制标记。

## 编辑与审查

设置 `Editable: true` 后，新文本一侧可以像代码编辑器一样编辑，每次按键都会更新差异。`EditableOriginal: true` 让分栏视图的旧文本一侧也可以编辑，适合比较两段用户都会输入的文本的工具；统一视图中的旧行仍然只读。Cmd+F8 / Shift+Cmd+F8（macOS 以外为 Alt+F5 / Shift+Alt+F5）在更改之间跳转，`GoToHunk` 也一样。

- `HunkActions: true` 在悬停或活动的差异块上显示 Revert 和 Keep 按钮（`Revert(i)` 在 `New` 中恢复旧的行；`Accept(i)` 把新的行复制到 `Old` 中）。按钮位于差异块第一行的末尾；如果那一行太长，则移到最近的、文字不会伸到按钮下面的一行。
- `LineSelection: true` 允许通过单击、Shift 单击或拖动行号选择一个 `DiffLineRange`，由 `OnLineSelection` 报告，并可通过 `SelectedLines`、`SetSelectedLines` 和 `DraggingLines` 读取和设置。手指同样可以拖动行号，在其他位置则滚动差异。单击唯一选中的行号会清除选择，`OnLineSelection` 以零值 `DiffLineRange` 报告（此时 `SelectedLines` 返回 false）；`SetSelectedLines` 不报告。
- `SetExtraSelectedLines` 会把另外几段行范围也画成选中状态，与 `SetSelectedLines` 保存的那一段并存。它们只改变行的外观：点击和按键仍然只会扩展那一段选区，需要同时保留多个独立选区的应用，可以把那一段当作最近一次的选择。传入 nil 即可清除。
- `LineActions` 会把 `RenderLineActions` 构建的内容放在某一侧某一行的右边缘，类似合并工具放在冲突标记上的按钮（`DiffLineAction` 包含 `Side`、`Line` 和用来区分各项的 `Key`）。它们不占用额外空间，会随着滚动、编辑和重新换行跟着该行移动；折叠区域里的行没有这些按钮。统一视图也会在旧文本的行上显示它们。
- `editor.DiffView(diff).ContextMenu(build)` 替换两侧编辑器的上下文菜单。
- `OnGutterButton` 在悬停行的行号栏上显示一个 `+` 按钮，并以该行的 `DiffLineRange` 调用回调。
- `Annotations` 和 `RenderAnnotation` 在行下方预留空间，用于审查评论或行内控件：

```go
diff.HunkActions = true
diff.OnGutterButton = func(r editor.DiffLineRange) {
	comments = append(comments, comment{side: r.Side, line: r.End})
	diff.Annotations = append(diff.Annotations, editor.DiffAnnotation{
		Side: r.Side, Line: r.End, Height: 72, Key: len(comments) - 1,
	})
	diff.Refresh()
}
diff.RenderAnnotation = func(a editor.DiffAnnotation) {
	commentView(comments[a.Key.(int)])
}
```

非 nil 的 `Key` 是批注挂载期间的身份。只改变 `Line` 时，查看器移动现有元素，因此其中的输入框会保留焦点和光标。`RenderAnnotation` 每次挂载只调用一次；它收到的 `a` 是该次挂载时的批注。需要跟随批注当前数据时，请用 `Key` 读取应用中的数据，并把变化放在信号中。`Key == nil` 时仍按行确定身份，`Line` 改变会重建元素。

要替换两段文本而不替换 `DiffState` 或已挂载的批注元素，请重置现有缓冲区并刷新查看器：

```go
diff.Old.Reset(newOld)
diff.New.Reset(newNew)
diff.Refresh()
```

分栏视图只有一个查找：查找栏在新文本一侧，旧文本一侧跟随它的查询词和选项。两侧的匹配项都会高亮，并合并计数（`FindBar.Matches`）、一起逐个跳转，先走旧文本一侧的。键盘在旧文本一侧时按 Ctrl/Cmd+F，会打开新文本一侧的查找栏，在那里查找下一个和上一个会从它的光标处逐个跳转同一个搜索；关闭查找栏会同时结束两侧的搜索。替换只改新文本一侧的匹配项，旧文本一侧是只读的。

`ActiveSide`、`Cursor`、`CursorPos`、`CurrentHunk`、`Run`、`Find`、`FindQuery`、`SetFindQuery` 和 `Focus` 让工具栏或菜单控制活动的一侧：

```go
ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
	ui.Button("Find").OnClick(func() { diff.Run(editor.Find) })
	ui.Text(func() string {
		n := len(diff.Hunks())
		i, _ := diff.CurrentHunk()
		if i < 0 {
			return fmt.Sprintf("%d changes", n)
		}
		return fmt.Sprintf("%d of %d", i+1, n)
	})
	ui.Button("Next change").OnClick(func() {
		i, _ := diff.CurrentHunk()
		diff.GoToHunk(i + 1)
		diff.Focus()
	})
	ui.Button("Revert change").OnClick(func() {
		if i, inside := diff.CurrentHunk(); inside {
			diff.Revert(i)
		}
	})
})
```

### 用 `OnView` 实现缩略图

`ScrollX(side)` 和 `MaxScrollX(side)` 报告某一侧的行横向滚动了多少、最多能滚多少，供查看器外层的 `OnScroll` 判断一次横向滑动是否该交给查看器。`ScrollY`、`SetScrollY`、`ViewportHeight` 和 `LineTop(side, line)` 报告和控制滚动的几何信息；差异视图滚动、改变尺寸或改变高度时，`OnView` 都会运行，这样自定义的缩略图只在需要时重绘：

```go
var scale float64
var mini ui.Element

diff.OnView = func() { mini.Repaint() }

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	editor.DiffView(diff).Style(s.Grow(1), s.Height(s.Fill))
	mini = ui.Box().Style(s.Width(18), s.Height(s.Fill)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			scale = float64(r.H) / max(diff.LineTop(editor.DiffNew, diff.New.LineCount()), 1)
			at := func(y float64) float32 { return r.Y + float32(y*scale) }
			for _, h := range diff.Hunks() {
				top := at(min(diff.LineTop(editor.DiffOld, h.OldStart), diff.LineTop(editor.DiffNew, h.NewStart)))
				bottom := at(max(diff.LineTop(editor.DiffOld, h.OldEnd), diff.LineTop(editor.DiffNew, h.NewEnd)))
				p.Fill(ui.Rect{X: r.X, Y: top, W: r.W, H: max(bottom-top, 2)}, changeColor, 0)
			}
			view := ui.Rect{X: r.X, Y: at(diff.ScrollY()), W: r.W, H: float32(diff.ViewportHeight() * scale)}
			p.Border(view, p.Theme().Border, 1, 0)
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove && ev.Button == 0 {
				diff.SetScrollY(float64(ev.Y)/max(scale, 1e-9) - diff.ViewportHeight()/2)
			}
		})
})
```

## 样式

`Theme` 为差异着色，方式与[代码编辑器](code-editor.md#主题)相同，更改行的底色取自 `Added`、`Deleted` 和 `Modified`。

`RenderSeparator`、`RenderHunkActions` 和 `RenderGutterButton` 替换 `editor.DefaultSeparator`、`editor.DefaultHunkActions` 和 `editor.DefaultGutterButton`（`RenderFindBar` / `RenderGoToLine` 自定义两侧的栏）：

```go
diff.RenderSeparator = func(sep ui.Element, info *editor.DiffSeparator) {
	sep.Style(s.Padding(4)).Children(func() {
		if info.Lines == 0 { // a patch hunk header
			ui.Text(info.Header).Style(s.Font("monospace"))
			return
		}
		ui.Button(fmt.Sprintf("Show %d hidden lines", info.Lines)).OnClick(info.ExpandAll)
	})
}

diff.RenderHunkActions = func(bar ui.Element, a *editor.DiffHunkActions) {
	bar.Style(s.Direction(s.Horizontal), s.Gap(4)).Children(func() {
		ui.Button("Reject").OnClick(a.Revert)
		ui.PrimaryButton("Accept").OnClick(a.Keep)
	})
}
```

- `DiffSeparator`：`Lines`、`Step`、`First`、`Last`、`Header`、`ExpandUp()`、`ExpandDown()`、`ExpandAll()`、`Font()`、`Theme()`。
- `DiffHunkActions`：`Index`、`Hunk`、`Revert()`、`Keep()`。

## 补丁

`editor.ParsePatch` 解析统一格式的差异（`git diff`、`diff -u`），包括复制、重命名、模式以及新建和删除的文件。`FilePatch.Apply` 把补丁应用到文件的文本上。`SetPatch` 只显示补丁的差异块，不需要完整文件；`SetPatchFiles(f, old, new)` 显示完整文件，并与补丁中确切的差异块对齐（文件是二进制或不匹配时返回错误）：

```go
files, err := editor.ParsePatch(output)
if err != nil {
	return err
}
for _, f := range files {
	d := &editor.DiffState{}
	if err := d.SetPatchFiles(f, oldText, newText); err != nil {
		d.SetPatch(f)
	}
	diffs = append(diffs, d)
}
```

`FilePatch.Format`、`editor.FormatPatch` 和 `editor.DiffPatch(oldName, newName, old, new)` 把统一格式的补丁写出来：

```go
p := editor.DiffPatch("notes.md", "notes.md", before, after)
if err := os.WriteFile("notes.patch", []byte(p.Format()), 0o644); err != nil {
	return err
}
```

当两个文件名都非空且不同时，`Format` 默认输出重命名操作。要保留源文件，可设置 `p.Copy = true`。`ParsePatch` 解析 Git 的复制操作时会自动设置这个标志。

## 辅助功能

辅助技术把每一侧看作一个文本框（`"Old text"` 和 `"New text"`），把分栏的分隔条看作 `RoleSplitter`（`"Divider"`），并把每个可见的行看作一个独立的无障碍节点，以行号描述：新增的行为 `ui.RoleInsertion`，删除的行为 `ui.RoleDeletion`，未更改的行为 `ui.RoleText`。分隔条和差异块的操作按钮以窗口的语言命名：

```go
for _, a := range tt.AccessAll() {
	if a.Role == ui.RoleInsertion {
		fmt.Println("added:", a.Description, a.Name)
	}
}
```
