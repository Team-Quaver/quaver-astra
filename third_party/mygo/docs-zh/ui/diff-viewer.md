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

## 布局

- `Layout`：`editor.DiffSplit`（旧文本在左，新文本在右，一起滚动）或 `editor.DiffUnified`（删除的行在其更改上方行内显示）。
- `SplitPercent`：分栏布局中旧文本一侧所占宽度的百分比（为 0 时为 50%）。用户可以拖动分隔条，或在它具有焦点时用方向键移动它；保存 `diff.SplitPercent` 以记住用户的偏好。
- `Inline`：`editor.DiffInlineWordAlt`（默认值，合并相隔 1 个字符的单词）、`DiffInlineWord`、`DiffInlineWordLine`、`DiffInlineChar` 或 `DiffInlineNone`。
- `Indicators`：`editor.DiffBars`（默认值）、`DiffClassic`（`+` / `-`）或 `DiffNoIndicators`。`NoBackground` 隐藏更改行的底色；`NoLineNumbers` 隐藏行号。
- `ContextLines`：更改周围保留的未更改行数（为 0 时为 3；负数表示不保留）。折叠的连续行显示分隔条，每次单击展开 `ExpansionLines` 行（为 0 时为 100），按住 Shift 则全部展开。`ExpandUnchanged`、`ExpandAll()` 和 `CollapseAll()` 控制折叠。
- `Wrap` 让长行换行，同时保持配对的行对齐；`FitContent` 让查看器的尺寸容纳所有行，以便嵌入滚动视图中。
- `ScrollPastEnd`、`KeepScrollbars`、`NoScrollbars`、`Font`、`LineHeight`、`TabSize`、`Theme`、`Bindings` 和 `MultiCursorModifier` 与[代码编辑器](code-editor.md#选项)中的相同。

## 编辑与审查

设置 `Editable: true` 后，新文本一侧可以像代码编辑器一样编辑，每次按键都会更新差异。Cmd+F8 / Shift+Cmd+F8（macOS 以外为 Alt+F5 / Shift+Alt+F5）在更改之间跳转，`GoToHunk` 也一样。

- `HunkActions: true` 在悬停或活动的差异块上显示 Revert 和 Keep 按钮（`Revert(i)` 在 `New` 中恢复旧的行；`Accept(i)` 把新的行复制到 `Old` 中）。
- `LineSelection: true` 允许通过单击、Shift 单击或拖动行号选择一个 `DiffLineRange`，由 `OnLineSelection` 报告，并可通过 `SelectedLines`、`SetSelectedLines` 和 `DraggingLines` 读取和设置。单击唯一选中的行号会清除选择，`OnLineSelection` 以零值 `DiffLineRange` 报告（此时 `SelectedLines` 返回 false）；`SetSelectedLines` 不报告。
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

`ScrollY`、`SetScrollY`、`ViewportHeight` 和 `LineTop(side, line)` 报告和控制滚动的几何信息；差异视图滚动、改变尺寸或改变高度时，`OnView` 都会运行，这样自定义的缩略图只在需要时重绘：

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

`editor.ParsePatch` 解析统一格式的差异（`git diff`、`diff -u`），包括重命名、模式以及新建和删除的文件；`FilePatch.Apply` 把补丁应用到文件的文本上。`SetPatch` 只显示补丁的差异块，不需要完整文件；`SetPatchFiles(f, old, new)` 显示完整文件，并与补丁中确切的差异块对齐（文件是二进制或不匹配时返回错误）：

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

## 辅助功能

辅助技术把每一侧看作一个文本框（`"Old text"` 和 `"New text"`），把分栏的分隔条看作 `RoleSplitter`（`"Divider"`），并把每个可见的行看作一个独立的无障碍节点，以行号描述：新增的行为 `ui.RoleInsertion`，删除的行为 `ui.RoleDeletion`，未更改的行为 `ui.RoleText`。分隔条和差异块的操作按钮以窗口的语言命名：

```go
for _, a := range tt.Access().Nodes {
	if a.Role == ui.RoleInsertion {
		fmt.Println("added:", a.Description, a.Label)
	}
}
```
