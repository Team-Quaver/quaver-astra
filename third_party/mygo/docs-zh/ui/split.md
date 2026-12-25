# 分栏视图

<!-- preview split 270 -->

`ui.Split` 把两个窗格并排放置，中间有一条分隔条，用户可以拖动它调整大小，或在它获得键盘焦点后用方向键移动它。它的 `*ui.Signal[float32]` 保存第一个窗格的宽度（单位为 DIP），分隔条与两侧边缘至少保持 40 DIP 的距离。容器缩小到不足时，第一个窗格先让出空间，让第二个窗格保留它的 40 DIP；空间重新足够时，第一个窗格恢复保存的宽度。

```go
sidebarWidth := ui.NewSignal[float32](220)

ui.Split(sidebarWidth, filesPane, editorPane).Style(s.Width(s.Fill), s.Height(s.Fill))
```

`ui.SplitVertical` 把第一个窗格放在第二个上方，信号保存第一个窗格的高度：

```go
editorHeight := ui.NewSignal[float32](300)

ui.SplitVertical(editorHeight, editorPane, consolePane).Style(s.Grow(1))
```

`ui.SplitPercent` 和 `ui.SplitVerticalPercent` 改为接受第一个窗格占用空间的百分比（0 到 100），因此两个窗格都随窗口按比例伸缩：

```go
editorPercent := ui.NewSignal[float32](70)

ui.SplitVerticalPercent(editorPercent, editorPane, resultsPane).Style(s.Grow(1))
```

## 选项

四个构造函数都返回 `*ui.SplitElement`（它内嵌 `ui.Element`，因此可以直接使用 `Style` 等元素方法），并提供配置窗格如何分配空间的方法：

- `Second()` 让信号度量第二个窗格而不是第一个，用于窗口末端保持尺寸、由第一个窗格占用其余空间的面板，如右侧的成员列表或编辑器下方的终端。对于百分比分栏，百分比属于第二个窗格，`Reset` 也重置第二个窗格。

  ```go
  ui.Split(membersWidth, chatPane, membersPane).Second().Style(s.Width(s.Fill), s.Height(s.Fill))
  ui.SplitVertical(terminalHeight, editorPane, terminalPane).Second().Style(s.Grow(1))
  ```

- `Reset(v)` 让双击分隔条时把被度量的窗格恢复为 `v`，单位与分栏本身相同（DIP，百分比分栏则为百分比）。没有 `Reset` 时，双击不改变尺寸。

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Reset(220).Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

- `Gap(v)` 让两个窗格相隔 `v` DIP，且不绘制静止时 1 DIP 的分隔线（居中的线只在悬停或拖动时显示）。`Gap(0)` 让两个窗格紧贴，没有分隔线。

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Gap(8).Style(s.Width(s.Fill), s.Height(s.Fill))
  ```

- `Handle(v)` 让拖动分隔条的区域厚 `v` DIP，以分隔条为中心（默认 6 DIP，间距更大时取间距），适合用户觉得细分隔条难以抓住的应用。窗格的空间不变。

  ```go
  ui.Split(sidebarWidth, filesPane, editorPane).Handle(12)
  ```

把尺寸信号放在应用的状态中，并保存下来，以便下次启动时恢复布局。指针在分隔条上显示为调整大小的光标；分隔条获得焦点时，Left/Right（或 Up/Down）每次将它移动 10 DIP。

## 限制

`Limits` 接受一个 `ui.SplitLimits`，为每个窗格指定以 DIP 为单位的最小和最大尺寸，适用于全部四种分栏。为零的字段表示不限制，低于内置 40 DIP 最小值的最小尺寸不起作用。即使使用了 `Second()`，限制也总是按位置指称窗格（`FirstMin`/`FirstMax`、`SecondMin`/`SecondMax`）。

```go
ui.Split(listWidth, listPane, func() {
	ui.Split(chatWidth, chatPane, panelPane).Limits(ui.SplitLimits{
		FirstMin: 360, SecondMin: 280, SecondMax: 480,
	}).Style(s.Width(s.Fill), s.Height(s.Fill))
}).Limits(ui.SplitLimits{SecondMin: 360 + 1 + 280}).Style(s.Width(s.Fill), s.Height(s.Fill))
```

外层分栏的第二个窗格容纳内层分栏，因此它的最小尺寸是内层各最小尺寸之和，再加上内层 1 DIP 的分隔条。限制互相冲突时，窗格的最小尺寸优先于最大尺寸；容器比两个最小尺寸之和还小时，给窗口设置一个能容纳它们的最小尺寸（`WindowOptions.MinWidth`）。

## 辅助功能

辅助技术把分隔条识别为名为 `"Divider"` 的分隔器（`RoleSplitter`），它可以获得焦点并用方向键移动。即使使用了 `Second()`，它的值也是从分栏起点算起的位置，因此增大它会把分隔条移向末端。
