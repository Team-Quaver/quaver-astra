# 输入

元素通过在创建时附加的事件回调处理用户输入：`OnClick`、`OnHover`、`OnPointer`、`OnPointerMove`、`OnKey`、`OnKeyUp`、`OnScroll`、`OnFocus`、`OnTouch`、`OnPinch`、`OnLongPress` 和 `ui.Shortcut`。

处理器在帧与帧之间于主线程上运行，批量执行且不被跟踪：一个处理器中的多次信号写入会在下一帧之前一起生效；在处理器中用 `Get` 或 `Peek` 读取信号不会产生订阅。

`ui.Element` 的存续时间与元素留在窗口中的时间相同。把它保存在变量中，或用 `Ref` 保存，以便在处理器中访问它（`Focus`、`Bounds`、`Focused`、`FocusWithin`、`Valid`）；元素被移除后，它的方法不再起作用。

```go
var cardStyle = s.Of(
	s.Padding(12),
	s.Radius(8),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
)

ui.Column().Style(cardStyle).Focusable().OnPointer(func(ev ui.PointerEvent) {
	if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
		open(item)
	}
})
```

## 指针

- **`OnClick(func())`** 在元素内松开主按钮时运行，在元素具有焦点时按 Enter 或 Space 时运行（非文本元素），或在被辅助技术激活时运行。
- **`OnHover(func(in bool))`** 在指针进入元素时以 `true` 运行，离开时以 `false` 运行。如果只是悬停时的外观变化，最好在样式中使用 `s.Hover(…)`，它不需要处理器或绑定。指针按住一个元素时，按下时它所在的那些元素（例如按钮外围的行）只在指针位于其上时保持悬停，与 CSS 一致，其他元素都不会悬停：拖过其他元素不会点亮它们。
- **`OnPointer(func(ui.PointerEvent))`** 在按下、移动和松开时运行（`PointerPress`、`PointerMove`、`PointerRelease`、`PointerCancel`）。按下元素会捕获指针，直到松开或取消。`PointerEvent` 带有元素盒子中的 `X` 和 `Y`、`Window`（`ui.Point`）、`Button`（0 为主按钮，1 为辅助按钮，2 为中键；按下后的移动带有按下的那个按钮）、`Clicks`（1 为单击，2 为双击，……）和 `Mods`。被取消的按下（`PointerCancel`，例如系统或菜单抢走了指针）不会触发 `OnClick`。`Pointer` 说明是哪种设备（`ui.PointerMouse`、`ui.PointerPen`、`ui.PointerTouch`），`Pressure` 说明按得多重，从 0 到 1：笔自己的压力，无法感知压力的设备为 0.5，松开后为 0，与 Web 的 `PointerEvent.pressure` 相同。传给自己处理指针的控件（滑块、`Draggable`、基础控件）时，它在控件自己的处理器之前运行，控件自己的处理器仍然运行，如同 Base UI 把应用的处理器与组件自己的处理器合并：带有 `OnPointer` 的滑块仍然可以拖动。同一元素上有两个 `OnPointer` 时，后给的先运行。在触摸屏上，手指沿元素未认领的轴（见[触摸屏](#触摸屏)）继续滑动时，滚动它周围可以滚动的内容，与元素的宽高无关；周围没有可滚动的内容时，拖动仍归元素，与鼠标一样。
- **`OnPointerMove(func(x, y float32))`** 在未按下的指针移过元素或其子元素时运行（指针静止时修饰键变化也会再次运行），`(x, y)` 位于元素的盒子中。
- **`c.Modifiers()`** 返回截至上一个输入事件时按住的修饰键（`ui.Shift`、`ui.Ctrl`、`ui.Alt`、`ui.Super`、`ui.Cmd`）。
- **`OnPressOutside(func())`** 在指针于元素、其子元素以及附着在它们上的浮层之外按下时运行（对于浮层中的元素，浮层所附着的元素也不算外部）；这次按下会继续交给指针下的东西。**`OnPressInside(func())`** 在内部按下时运行，但不会从被按下的东西那里拿走这次按下。
- **`ObserveInput(func(ui.InputEvent))`** 在按键、文本、编辑命令和按下到达元素或其内部元素之前看到它们，但不拿走它们，就像在捕获阶段监听的祖先：一个在其中第一次按键就停止的演示，一个在某个字段被输入后就隐藏提示的面板。

元素把指针事件交给指针下最内层的目标：可单击的行中的按钮接收它自己的单击。辅助单击（或 macOS 上按住 Control 单击）打开最内层的 `ContextMenu` 或 `PopoverMenu`。

`PassThrough(true)` 让指针穿过元素到达它下面的东西，而它的子元素照常接收指针，就像画布上方浮动的一层控件；`IgnoreInput(true)` 则让指针也穿过子元素。两者也接受函数、signal 或 memo 并跟随它，例如关闭期间让指针穿过的一层：`PassThrough(func() bool { return !open.Get() })`。`HitTest(func(x, y float32, r ui.Rect) bool)` 让元素只在 `fn` 认可的地方接收指针，与 SVG 的 `pointer-events: visiblePainted` 相同，这样圆环、饼图的扇区或地图的区域只在它绘制的地方接收按下、悬停和光标：

```go
ring := func(r ui.Rect) *ui.Path {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	return new(ui.Path).Circle(cx, cy, r.W/2).Circle(cx, cy, r.W/2-12).FillRule(ui.EvenOdd)
}
ui.Box().Style(s.Width(120), s.Height(120)).
	Draw(func(p *ui.Painter, r ui.Rect) { p.FillPath(ring(r), accent) }).
	HitTest(func(x, y float32, r ui.Rect) bool { return ring(r).Contains(x, y) }).
	OnClick(choose)
```

`s.HitSlop(v)` 则相反：元素在自己的盒子之外也接收指针，范围由 `v` 指定，单位为 DIP，这样密集工具栏中的图标等小控件很容易点中，而布局和绘制仍是它原来的大小。它与 `s.Padding` 一样接受一到四个值，`s.HitSlopX`、`s.HitSlopTop`、`s.HitSlopStart` 等设置各个边：

```go
ui.ButtonBase().Label("Close").Style(s.Size(18), s.HitSlop(6)).OnClick(dismiss).
	Children(func() { ui.Icon(xmark) })
```

悬停、光标、按下、触发单击的松开以及长按都按这个更大的盒子计算。相邻元素在自己的盒子内仍由它自己接收指针，两个扩展范围重叠时由较近的元素接收；在元素所在的可单击的行上，扩展范围属于该元素。会裁剪的祖先（`s.Overflow`）会截断它；与 `HitTest` 一起使用时，扩展范围内同样由 `fn` 决定。

```go
var last ui.Point
panning := false
ui.Box().Style(s.Grow(1)).OnPointer(func(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button == 2 {
			panning, last = true, ui.Point{X: ev.X, Y: ev.Y}
		}
	case ui.PointerMove:
		if panning {
			pan.Update(func(p ui.Point) ui.Point {
				return ui.Point{X: p.X + ev.X - last.X, Y: p.Y + ev.Y - last.Y}
			})
			last = ui.Point{X: ev.X, Y: ev.Y}
		}
	case ui.PointerRelease, ui.PointerCancel:
		panning = false
	}
})
```

## 键盘焦点

`Focusable()` 让元素在单击时获得焦点，并把它放进 Tab / Shift+Tab 的顺序中。用键盘移动焦点时会绘制焦点环，并让外围的滚动容器滚动到刚好显示该元素。

- `el.Focus()` 把键盘焦点移到 `el`。
- `el.Focused()` 报告 `el` 当前是否具有焦点；`el.FocusWithin()` 报告 `el` 或其后代是否具有焦点，`el.FocusVisible()` 报告 `el` 的焦点是否来自键盘。在绑定、memo 或 effect 中读取时，它们会跟踪焦点：焦点到来或离开时它会重新运行。只为焦点设置样式时，使用属性 `s.Focused` 和 `s.FocusVisible`。
- `el.OnFocus(func(in bool))` 在 `el` 获得或失去焦点时运行。
- `el.Disabled(v)` 在 `v` 为 true 时让元素不再接收焦点和输入。
- 没有任何东西处理的 Escape（没有浮层关闭，也没有快捷键或 `OnKey` 接收它）会让焦点留在原处，与浏览器相同，下一次 Tab 从那里继续。要在按 Escape 时移走焦点（例如空的搜索框），在它的 `OnKey` 中接收 Escape，并把它的 `FocusBind` 信号设为零值。
- `el.Focus(ui.FocusOptions{PreventScroll: true})` 移动焦点但不滚动，与 Web 的 `focus({preventScroll: true})` 相同。`ui.FocusOptions{FocusVisible: true}` 即使在点击之后也显示焦点环；`ui.FocusOptions{NoRing: true}` 即使上一次输入是按键也不显示焦点环和提示，与 `focus({focusVisible: false})` 相同，用于指针只选择键盘从哪里继续的情形，下一次 Tab 会再次显示焦点环。
- `el.AutoFocus()` 在元素显示时把焦点交给它，与 HTML 的 `autofocus` 相同：表单的第一个字段、对话框的按钮。
- `el.TabStop(false)` 让元素可以通过单击或 `Focus` 获得焦点，而 Tab 会跳过它，与 HTML 的 `tabindex="-1"` 相同。
- `el.OnFocusLeave(func())` 在焦点离开元素及其内部（包括附着在它们上的浮层），或窗口失去键盘时运行：组合框关闭它的列表，行内编辑器提交。
- 手指轻点时会在抬起后（touchend 之后、click 之前）把焦点移出文本输入框，而不是在按下时移走，与手机浏览器一致：软键盘在手指抬起时收起，绝不会在手指按住时把按钮顶跑；输入框失焦时的处理（例如提交输入法正在组合的词）仍在点击回调之前运行，与鼠标点击一致。手指拖动滚动或被系统接管时，焦点会留在输入框中。若希望点按按钮（例如聊天发送键）时保持软键盘不收起，给按钮加上 `KeepFocus`。
- `c.Blur()` 清除键盘焦点并收起软键盘。
- `c.FocusTakesText()` 报告具有焦点的元素是否接收输入的文本（文本字段、非只读的编辑器）。快捷键已经会把输入文字的键让给它；它用来保护接收字母的 `OnKey`，例如包含筛选字段的列表的按字母跳转。
- `c.FocusInOverlay()` 报告焦点是否在打开的浮层（菜单、弹出框或对话框）中，`c.FocusSelectsText()` 报告焦点是否在用户可以选择但不能编辑的文本上（可选择的文本、只读的字段或编辑器）。在单击之后移动焦点（例如移到离它最近的控件）的应用，在两者之一为 true 时让焦点留在原处。

```go
var search ui.Element
ui.TextInput(query).Ref(&search).Placeholder("Search")
ui.Shortcut(ui.Cmd, ui.KeyK, func() { search.Focus() })
```

`FocusGroup(o)` 把元素内可获得焦点的元素变成 Tab 的一站，就像工具栏、单选组或标签列表那样：Tab 进入最后获得焦点的那个，否则进入选中的单选按钮或标签（从不进入已打开的复选框或开关），否则进入第一个；在单选组或标签列表中先进入选中的那个，在工具栏中从不进入选中的那个。`o` 指定的方向键（`ui.Horizontal`、`ui.Vertical` 或两者）在它们之间移动，Home 和 End 移到两端。自己处理方向键的元素，如文本输入框或滑块，保留这些键：

```go
ui.Row().Role(ui.RoleToolbar).Label("Format").FocusGroup(ui.Horizontal).Children(func() {
	ui.Button("Bold").OnClick(bold)
	ui.Button("Italic").OnClick(italic)
})
```

`FocusBind(sig, value)` 把焦点和一个信号绑在一起，与 SwiftUI 的 `@FocusState` 相同：把信号设为某个元素的值会让它获得焦点（在它显示后），零值会移走焦点，而信号也跟随用户的焦点，焦点不在任何一个上时为零值：

```go
type field int
const (
	none field = iota
	name
	email
)
focus := ui.NewSignal(name)
ui.TextInput(nameText).Label("Name").FocusBind(focus, name)
ui.TextInput(emailText).OnSubmit(func() { focus.Set(none) }).Label("Email").FocusBind(focus, email)
```

## 快捷键

`ui.Shortcut(mods, key, fn)` 绑定一个整个窗口范围内的快捷键，只要调用它的组件、`Show` 分支、`For` 行或浮层仍然挂载，它就一直有效：

```go
ui.Shortcut(ui.Cmd, ui.KeyS, save)
```

- `ui.Cmd` 在 macOS 和 iOS 上是 Command，在其他平台上是 Control。
- `ui.KeyBack` 和 `ui.KeyForward` 匹配鼠标的后退/前进键和浏览器键（[`ui.Router`](navigation.md) 会自动处理）。
- 焦点优先：如果具有焦点的元素或其祖先在 `OnKey` 中处理了该键，快捷键不会运行。
- 接收文本的字段会接收输入文字的键：字段具有焦点时，`ui.Shortcut(0, ui.KeyJ, …)` 和 `ui.Shortcut(ui.Shift, ui.KeyJ, …)` 会让出该键，其祖先的 `Element.OnShortcut` 也一样，所以 J 会输入到字段中。带 Cmd 或 Ctrl 的快捷键照常运行；带 Alt 的也照常运行，但在 macOS 和 Mac 上的浏览器中除外，那里 Option 会输入文字。
- 模态浮层（`ui.Dialog`、`ui.AlertDialog`）打开期间，会暂停在它们外部注册的快捷键。
- 当元素既忽略输入（`IgnoreInput`）又对屏幕阅读器隐藏（`AccessHidden`）时，其内部注册的快捷键会暂停，例如正在淡出的浮层。单独设置其中一项时快捷键仍然有效。
- `ui.ShortcutText(mods, key)` 按平台菜单的方式格式化快捷键（macOS 上为 `⌘K`、`⇧⌘Z`；其他平台为 `Ctrl+K`、`Ctrl+Shift+Z`）。
- 在快捷键的处理器中，`c.ShortcutRepeated()` 报告该键是否被按住并在重复，用于不该重复的快捷键。

## 元素上的按键

`Element.OnKey(func(ui.KeyEvent) bool)` 在元素或其后代具有焦点时接收按键，从具有焦点的元素向上冒泡到其祖先。返回 `true` 消耗该键，返回 `false` 则让它继续冒泡到父元素、快捷键和 Tab 导航。传给自己处理按键的控件（如滑块）时，它先运行，它返回 `false` 的按键继续交给控件自己的处理器：返回 `true` 可以让控件收不到这个键。

`Element.OnKeyUp(func(ui.KeyEvent) bool)` 以同样方式接收按键松开（例如游戏跟踪按住的键）。

`c.KeyDown(key)` 报告某个键是否被按住，`c.KeysDown()` 按按下的顺序返回按住的键，与焦点在哪里无关；两者都是响应式的，读取它们的绑定会跟随按键变化。窗口从第一次调用起才知道按下的键，并在失去键盘时把它们全部松开。

`ui.KeyEvent` 带有：

- `Key`（`ui.Key`）：按当前键盘布局得到的逻辑键（`ui.KeyA`、`ui.KeyEnter`、`ui.KeyLeft`……）。
- `Physical`（`ui.Key`）：按美式布局上的物理位置得到的键（例如不论布局如何都是 WASD），不可用时为 `ui.KeyUnknown`。
- `Code`（`ui.KeyCode`）：USB HID 物理键码，可区分左右修饰键（`ui.CodeShiftLeft`、`ui.CodeSuperRight`、`ui.CodeNumpad5`……）。
- `Mods`（`ui.Modifiers`）和 `Repeat`（`bool`）。

```go
ui.Box().Style(s.Grow(1)).Focusable().
	OnKey(func(ev ui.KeyEvent) bool {
		if ev.Physical == ui.KeyW && !ev.Repeat {
			moveForward(true)
			return true
		}
		return false
	}).
	OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Physical == ui.KeyW {
			moveForward(false)
			return true
		}
		return false
	})
```

## 滚动和捏合

滚动容器（`ScrollView`、`List`、`Table`、`Tree`、`GridView`）自动处理滚轮和触控板滚动；按住 Shift 时，滚动容器会把垂直的滚轮滚动转为横向。

对于自定义的可滚动或可缩放视图（例如图表或终端）：

- `Element.OnScroll(func(ui.ScrollEvent) bool)` 在外围滚动容器之前运行。`ScrollEvent` 有 `X`、`Y`、`DX`、`DY`、`Precise`（触控板和手指为 true，鼠标滚轮的刻度为 false）、`Momentum`、`Mods`，以及 `Distance() (dx, dy float32)`（把非精确的刻度按 40 DIP 换算）。返回 `false` 让外围滚动容器滚动。
- `Element.OnPinch(func(ui.Pinch))` 在触控板或触摸屏上双指捏合时运行（`X`、`Y`、`Scale`、`Rotation`）。

```go
ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
	OnPinch(func(pn ui.Pinch) { zoomAt(pn.X, pn.Y, pn.Scale) }).
	OnScroll(func(ev ui.ScrollEvent) bool {
		dx, dy := ev.Distance()
		panBy(dx, dy)
		return true
	})
```

## 触摸屏

在触摸屏上（Windows、Linux、浏览器、iOS 和 Android）：

- `Element.OnTouch(func(ui.Touch))` 接收落在元素或其子元素上的每根手指，带有 `ID`、`X`、`Y`、`StartX`、`StartY`、`Phase`（`TouchBegan`、`TouchMoved`、`TouchEnded`、`TouchCanceled`）、`Pressure` 以及接触面的 `Width`/`Height`（如有报告）。
- `Element.OnLongPress(func())` 在手指静止按住元素时运行。
- `Element.DragAxis(axes...)` 让带 `OnPointer` 的元素沿 `s.Horizontal`、`s.Vertical` 或两个轴认领触摸拖动（不传参数或同时传入两轴即认领两轴，如 XY 面板或专用调节条）。未调用 `DragAxis`（或 `DragWhere`）的 `OnPointer` 元素会把两个轴都交给周围可滚动的内容，与元素的宽高无关；从控件外部开始的拖动仍会滚动它。鼠标从其内部可点击的元素上也能拖动它，该元素随后不会收到点击。
- `Element.DragWhere(func(x, y float32) bool)` 说明手指在带 `OnPointer` 的元素的哪些位置拖动它：手指落在元素框内函数返回 `true` 的点上时（坐标与 `PointerEvent` 的 `X` 和 `Y` 相同），元素立即接管手指，无论它往哪个方向移动。在其他位置，手指滚动那里的内容，即带 `OnScroll` 的元素本身或它外围的内容，`DragAxis` 认领的轴除外。这样，自己绘制全部内容的控件可以让手指滚动内容，同时仍能拖动滚动条的滑块。鼠标可以拖动整个元素。
- `Element.PullToRefresh(refreshing, fn)` 为滚动容器添加下拉刷新，拉过阈值时调用 `fn`，由 `refreshing`（`*ui.Signal[bool]`）跟踪完成。
- `Element.KeyboardDismiss()` 在手指于元素内开始拖动时清除焦点并收起软键盘。

## 拖入的文件

`Element.OnFileDrop(func(files []string))` 接受从 Finder、资源管理器或文件管理器拖来的文件，`Element.OnFileDragOver(func(over
bool))` 在文件悬停于目标上方时通知：

```go
over := ui.NewSignal(false)
ui.Column().
	Style(s.Dynamic(func() s.Attr {
		if over.Get() {
			return s.Of(dropStyle, s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		return dropStyle
	})).
	OnFileDragOver(over.Set).
	OnFileDrop(func(files []string) { loadFiles(files) })
```

`Element.OnFileDragHover(func(over bool))` 被动观察声明包含文件的原生拖动，
不会接受文件、协商复制或移动，也不会读取文件数据。拖动位置命中的最上层元素及其
祖先会在悬停时收到 `true`，在拖动离开、元素被禁用或遮挡，或文件交付后收到
`false`；即使指针停在原地，状态也会随布局、裁剪、禁用状态和内容缩放变化而更新。
是否接受文件、协商操作以及读取文件，仍由 `OnFileDrop` 或 `OnDataDrop` 负责。

侧栏可以用同一个容器观察折叠时的边缘和展开后的抽屉；悬停状态会保持到文件交付
完成，让展开后的接收区域先收到文件再收起抽屉：

```go
open := ui.NewSignal(false)
ui.Column().
	Style(s.Height(160), s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.Width(260)
		}
		return s.Width(12)
	})).
	OnFileDragHover(open.Set).
	Children(func() {
		ui.Show(open, func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
				OnFileDrop(func(files []string) { loadFiles(files) })
		})
	})
```

在窗口内或在窗口和应用之间拖动 Go 值或带类型的 `transfer.Data`，见[拖放](drag-and-drop.md)。

## 输入法、剪贴板和 URL

`TextInput` 和 `TextArea` 自动连接系统的输入法（IME）。自定义编辑器用 `Element.TextClient` 或 `Element.TextInputClient` 连接（见[自定义控件](custom-widgets.md#自定义文本编辑器)）。

通过 `c := ui.Current()`：

- `c.WriteClipboard(text)` 把文本写入剪贴板。
- `c.Clipboard()` 返回一个 `ui.Clipboard`，带有 `Text()`、`SetText(s)`、`Formats()`、`Data(formats...)` 和 `SetData(data)`，用于多格式传输。
- `c.OpenURL(url)` 在系统浏览器中打开 URL。
- `c.OpenURLThen(url, func(err error))` 和 `c.WriteClipboardThen(text, func(err error))` 做同样的事，并在主线程上告诉结果：没有应用打开 URL，或文本没有写入剪贴板（例如浏览器拒绝不是由用户操作引起的写入）时为错误。

```go
ui.Button("Copy").OnClick(func() {
	ui.Current().WriteClipboardThen(link, func(err error) { copied.Set(err == nil) })
})
```
