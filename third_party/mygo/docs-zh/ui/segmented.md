# 分段控件

<!-- preview segmented 200 -->

`ui.Segmented` 创建显示文字标签的分段控件，绑定到保存选中分段索引的 `*ui.Signal[int]`，可用于在视图之间切换。单击选择分段；分段获得键盘焦点时，方向键、Home 和 End 也可选择，到头会绕回，并跳过禁用的分段。

```go
view := ui.NewSignal(0)
ui.Segmented(view, "List", "Grid").Label("View")
ui.TabPanels(view, listView, gridView)
```

## 全宽

默认情况下，每个分段都和它的标签一样宽。`FillEqually` 让控件与父元素一样宽（`s.Width(s.Fill)`），并在分段之间平分宽度，放不下的标签以省略号截断：

```go
appearance := ui.NewSignal(0)
ui.Segmented(appearance, "Light", "Dark", "System").FillEqually().Label("Appearance")
```

在 `FillEqually` 之后用 `Style` 设置 `s.Width`，如 `Style(s.Width(320))`，会设置整个控件的宽度，各分段仍平分该宽度。

## 单个分段

`Segmented` 返回 `*ui.ChoiceElement`。`Choice(i)` 返回分段 `i` 的元素，用来禁用它或设置它的样式：

```go
seg := ui.Segmented(mode, "Local", "Cloud", "Offline").Label("Mode")
seg.Choice(2).Disabled(func() bool { return !offlineReady.Get() })
```

要使用带图标或自定义外观的分段，`ui.SegmentedBase(selected)` 提供一个 `Group` 行，其中的 `Segment()` 创建无外观的分段，具有 `Segmented` 的按键和角色；选中的那个为 `Checked`：见[自定义控件](custom-widgets.md#无外观的基础)。

## 辅助功能

辅助技术看到一个由 `Label` 命名的单选按钮组，其中的单选按钮由各自的标签命名，选中的分段处于选中状态。
