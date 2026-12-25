# 自定义控件

在 MyGo 中，自定义控件就是一个普通的 Go 函数：它创建保留的元素，用信号保存自己的状态，用 `style` 包（导入为 `s`）的属性设置样式，并通过回调处理输入。它在挂载时运行一次，因此不需要 `Local` 存储，也不用费心安排元素的键。

```go
var spoilerBase = s.Of(
	s.Padding(2, 6),
	s.Radius(4),
	s.Cursor(s.CursorPointer),
)

// Spoiler hides text until clicked, or pressed with Enter or Space.
func Spoiler(text string) ui.Element {
	shown := ui.NewSignal(false)
	return ui.Box().
		BaseStyle(spoilerBase).
		Style(s.Dynamic(func() s.Attr {
			if shown.Get() {
				return s.Background(s.Palette.Surface)
			}
			return s.Background(s.Palette.Text)
		})).
		Focusable().
		Role(ui.RoleButton).
		Label("Reveal spoiler").
		OnClick(func() { shown.Set(!shown.Peek()) }).
		Children(func() {
			ui.Text(text)
		})
}
```

如果调用者应当能用 `.Style(...)` 覆盖控件默认外观中的属性，用 `Element.BaseStyle` 设置默认外观。`BaseStyle` 位于 `Style` 之下，与内置控件的样式一样；在 `Style` 之前调用它。

## 副作用和清理

控件启动后台工作（goroutine、定时器、网络流或订阅）时，在启动 goroutine 之前获取 `c := ui.Current()`，用 `c.Post` 在主线程上发布更新，并用 `ui.OnCleanup` 注册清理：

```go
// Feed shows lines read from url while it is mounted.
func Feed(url string) ui.Element {
	c := ui.Current()
	lines := ui.NewSignalFunc([]string(nil), nil)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go readLines(ctx, url, func(line string) {
		c.Post(func() {
			lines.Update(func(ls []string) []string { return append(ls, line) })
		})
	})
	return ui.Column().Children(func() {
		ui.For(lines, func(line string) string { return line }, func(line string) {
			ui.Text(line)
		})
	})
}
```

- 挂载控件的所有者被销毁时，`ui.OnCleanup` 在主线程上运行：`Show` 分支隐藏、`For` 的行离开、`Dynamic` 重建、浮层关闭、路由器丢弃旧页面，或窗口关闭。
- 在 `ui.Effect` 内注册的清理，也会在该副作用再次运行之前运行。
- 取消后台工作并尽快返回，不要阻塞主线程等待 goroutine 退出。
- 虚拟集合（`List`、`Table`、`Tree`、`GridView`）只挂载视图中的行，行滚出时销毁，回来时重新挂载。比行存活更久的状态要保存在应用的模型中。

## 自定义绘制

用 `Element.Draw(func(p *ui.Painter,
r ui.Rect))` 直接在元素的盒子中绘制。`Draw` 在绘制阶段运行，而不是在响应式跟踪的作用域中运行，因此它不会订阅信号：在 `Draw` 中用 `Peek` 读取信号，并在绘制内容变化时从 `ui.Effect` 或处理器中调用 `el.Repaint()`：

```go
func ProgressRing(progress *ui.Signal[float64]) ui.Element {
	el := ui.Box().BaseStyle(s.Width(32), s.Height(32)).Role(ui.RoleProgress)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		var ring ui.Path
		ring.Circle(r.X+r.W/2, r.Y+r.H/2, min(r.W, r.H)/2-2)
		p.StrokePath(&ring, 3, s.Palette.Border)
		p.StrokePath(ring.Trim(0, float32(progress.Peek())), 3, s.Palette.Accent)
	})
	ui.Effect(func() {
		progress.Get()
		el.Repaint()
	})
	return el
}
```

路径、渐变、文本塑形、图像和变换见[绘制](drawing.md)。

## 自定义尺寸和虚拟布局

对于自行计算固有尺寸的叶子控件（例如富文本编辑器中的段落行或图表的绘图区），用 `Element.Measure`：

```go
el := ui.Box().Measure(func(maxW, maxH float32) (w, h float32) {
	return measureContent(maxW, maxH)
})
```

`Measure` 返回 `maxW` × `maxH` 范围内的内容尺寸（内边距和边框加在它的外围）。影响其尺寸的数据变化时，调用 `el.Relayout()`。

对于在用户滚动时自行创建、定位和移除子元素的容器，例如管理大文件可见行的 `ui/editor`，实现 `ui.Placer`（`ContentSize() (w, h float32)` 和 `Place(w, h float32)`），并用 `Element.Placer(p)` 附加它：

- 在 `Place` 中，用 `child.MeasureWithin(maxW, maxH)` 确定子元素的尺寸，用 `child.Place(x, y, w, h)` 放置它们，并用 `child.Remove()` 丢弃离开视口的子元素。
- `Place` 写入的信号在同一帧内布局读取它的元素：它在元素之外改变的，在 `Place` 返回后布局；在元素之内改变的（`Place` 已经放置过），让元素在同一帧内再放置一次子元素。把空间的尺寸写进子元素样式读取的信号是可以的，不过用 `child.Place` 把尺寸交给子元素更省：它不需要第二轮。
- 放置器放置的内容或它的 `ContentSize` 变化时，调用 `el.Relayout()`：它重新放置子元素，不重新布局祖先；如果元素按内容确定尺寸，而 `ContentSize` 返回了另一个尺寸，它还会在同一帧内重新测量元素，并布局元素周围的内容。为此不需要再次设置 `Placer`。
- 如果元素在外层滚动容器中按内容确定尺寸，在 `Place` 中调用 `el.Shown()`；可见部分变化时，引擎会再次调用 `Place`。`el.Reveal(rect)` 滚动外围的滚动容器，使某个子矩形进入视图。

`Place` 放置元素的子元素，或它放置的普通方框里的元素，就像 `ui/editor` 把各行放在覆盖整个编辑器的方框里。它从不在滚动容器之外放置滚动容器的子元素：滚动视图靠自己布局所容纳的内容得知能滚动多远，不会滚过在它之外放置的内容。容纳滚动视图的 Placer 放置滚动视图；滚动视图的子元素如果要放置所容纳的内容，就有自己的 `Placer`，与所容纳的内容一样大（`ContentSize`）。带检查器的构建会记录这样的 `Place`，代码中的每一处只记录一次。

## 自定义文本编辑器

对于自己管理缓冲区、光标、选区和输入法（IME）的自定义文本控件：

- `Element.TextClient(tc)` 连接一个较简单的段落级 `ui.TextClient`（`InsertText`、`Compose`、`EndComposition`、`TextInputState`）。可选方法 `PointerCursor(x, y float32) s.Cursor`、`Command(name string,
  run bool) bool`（用于“编辑”和“格式”菜单的命令）以及 `KeyReleased(ui.KeyEvent) bool` 会被自动检测。
- `Element.TextInputClient(client)` 连接一个完整的、基于 UTF-16 范围的 `ui.TextInputClient`（`TextForRange`、`Selection`、`MarkedRange`、`ReplaceText`、`SetMarkedText`、`UnmarkText`、`BoundsForRange`、`IndexForPoint`），可选 `ui.TextInputSelectionSetter`、`ui.TextInputOptions`、`PointerCursor` 和 `Command`。与 `OnKey`、`OnPointer` 和 `Draw` 配合使用。

## 辅助功能和输入

为自定义控件设置 [`Role`](accessibility.md#角色)、`Label` 以及 `Checked`/`Disabled` 状态和[其他状态与范围](accessibility.md)；自己管理文本或绘制了没有元素的部分的控件，再用 `Element.AccessText` 和 `Element.AccessChildren`（[自定义描述](accessibility.md#自定义描述)）。用 `Focusable`、`OnClick`、`OnPointer`、`OnPointerMove`、`OnKey`、`OnKeyUp`、`OnScroll`、`OnHover` 和 `OnFocus` 处理输入（见[输入](input.md)）。

## 焦点环和禁用外观

可获得焦点的元素在焦点来自键盘时，围绕其方框绘制主题的焦点环。`FocusRing(false)` 关闭它，`FocusRingOffset(d)` 设置它在边缘之外多远，以 DIP 为单位（为负时画在内部），`FocusRingColor(c)` 用 `Theme.Focus` 以外的颜色绘制它。焦点环围绕自身一部分的控件关闭自己的焦点环，并在 `FocusVisible()` 报告焦点来自键盘时用 `p.FocusRing(r, radius)` 绘制一个：

```go
var pos float32 // 0 to 1
knob := ui.Box().Style(track).Focusable().FocusRing(false)
knob.Draw(func(p *ui.Painter, r ui.Rect) {
	thumb := ui.Rect{X: r.X + pos*(r.W-r.H), Y: r.Y, W: r.H, H: r.H}
	p.Fill(thumb, s.Palette.Accent, r.H/2)
	if knob.FocusVisible() {
		p.FocusRing(thumb, r.H/2)
	}
})
```

以自己的外观（如边框）代替焦点环来表示键盘焦点的控件，关闭焦点环，并在样式中给出 `FocusVisible` 样式：`.FocusRing(false).Style(s.FocusVisible(s.BorderColor(s.Palette.Focus)))`。

禁用的元素连同其内部的元素以一半的不透明度显示（或主题的 `DisabledOpacity` 给出的比例，例如设计系统的 0.64），除非它的 `Disabled` 样式自己设置了不透明度（主题的 `DisableAutoDimming` 对所有元素关闭这一点）；它内部的元素也被禁用，并应用它们的 `Disabled` 样式。`DimDisabled(false)` 让它保持不透明，供以自己的外观表示禁用的控件使用。

## 无外观的基础

内置控件是加上了主题外观的基础：基础具有控件的行为、按键和辅助技术读取的内容，但没有自己的外观，如同 Base UI 的组件，因此你自己设计的控件与内置控件的行为一致。`ui.Button` 就是带背景、边框和文本的 `ui.ButtonBase`：

```go
ui.ButtonBase().Label("Close").OnClick(close).
	Style(s.Padding(6), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).
	Children(func() { ui.Icon(xmark) })
```

由一个元素构成的基础返回该元素；由多个元素构成的基础返回它的各个部分（`…Parts`），由应用设置样式和填充：

| 基础 | 部分 |
|---|---|
| `ButtonBase()` | 按钮 |
| `CheckboxBase(checked)`、`CheckboxStateBase(state)`、`SwitchBase(on)` | 方框，打开时为 `Checked`；`CheckboxStateBase` 可以是混合状态（`CheckOff`、`CheckOn`、`CheckMixed`） |
| `SliderBase(value, lo, hi, options)` | 滑块，由指针和按键设置，横向或竖直向上（`SliderOptions{Orientation, Step, LargeStep}`）；根据 `value` 绘制它 |
| `TextInputBase(value)`、`TextAreaBase(value)` | 文本框，编辑方式与 `TextInput` 和 `TextArea` 相同 |
| `TabsBase(selected)` | `List`，以及每个标签页的 `Tab()`；`Reorder(move)` 和 `OnClose(close)` 让用户拖动和关闭标签页，每个标签页中可放一个 `CloseButton()` |
| `SegmentedBase(selected)` | `Group`，以及每个分段的 `Segment()` |
| `CollapsibleBase(open)` | `Trigger`，以及 `Panel(fn)` |
| `AccordionBase()` | `Root`，以及每个分区的 `Item(open)`，含其 `Trigger` 和 `Panel` |
| `TreeBase(roots, key, children, row)` | 树，其 `row` 构建整行 |
| `MenuBase(open)`、`ContextMenuBase(target, open)` | `Trigger`，以及带 `Item()`、`CheckItem(checked)`、`RadioItem(selected, value)`、`Separator()` 的 `Popup(fn)` |
| `SelectBase(selected)` | `Trigger`，以及带 `Item(value)` 的 `Popup(fn)` |
| `ComboboxBase(text)` | `Input`，以及带 `Item(value)` 和 `Empty(fn)` 的 `Popup(fn)` 或 `Inline(fn)`（见[组合框](combobox.md#无外观)） |
| `PopoverBase(anchor, open, fn)`、`DialogBase(open, fn)`、`TooltipBase(anchor, text, fn)`、`PreviewCardBase(trigger, fn)`、`ToastViewportBase(viewport, toast)` | 见[浮层](overlays.md#无外观的浮层) |

`Element.MenuBase(open)` 可以把应用构建的元素（如拆分按钮的箭头）变成菜单按钮，得到同样的组成部分，并保留它自己的外观。

状态通过样式显示：选中的标签页、勾选的方框或选中的选项为 `Checked`，菜单或选择器中高亮的项为 `Focused`，组合框中高亮的选项为 `Checked`（焦点留在其文本框中），无法使用的为 `Disabled`。

`ui.ToggleBase` 和 `ui.RadioBase` 是无外观的切换按钮和单选按钮（[切换按钮](toggle.md#无外观)、[单选按钮](radio.md#无外观)）。
