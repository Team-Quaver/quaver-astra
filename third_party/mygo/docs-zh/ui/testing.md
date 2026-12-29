# 测试

`ui.NewTester` 在没有窗口的情况下运行视图，和单元测试一样快：它挂载一次视图，在内存中布局和绘制帧，按文本或 `Label` 查找元素，并执行单击、键入、滚动和按键。

```go
func TestCounter(t *testing.T) {
	count := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Textf("%d", count)
			ui.Button("Increment").OnClick(func() {
				count.Update(func(n int) int { return n + 1 })
			})
		})
	}, 320, 240)
	if err := tt.Click("Increment"); err != nil {
		t.Fatal(err)
	}
	if count.Peek() != 1 || !tt.HasText("1") {
		t.Errorf("count %d, texts %q", count.Peek(), tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
```

元素按 `Label` 查找，文本元素则按其文本查找：`tt.Click("Close")`、`tt.Find("Volume")`、`tt.Focused("Name")`。查找先搜索上层（对话框、浮层、菜单、toast），再搜索主视图，并跳过隐藏和正在离场的元素。`Find(s)` 返回元素**显示**所在的框，与 `Element.Bounds` 相同：经过它和祖先的姿态、`Draggable` 的偏移，以及正在进行的 `Enter` 或过渡的移动、缩放和旋转。因此测试被拖动或摆放了姿态的元素时，不需要 `Ref` 就能找到它；要得到布局放置它的位置，先让动效停下（`tt.Advance(time.Second)`）。

`Click`、`Hover`、`Focus` 和 `RightClick` 作用于这个框的中心，找不到匹配的元素时返回错误。有多个元素显示 `s` 时，`Click` 点击用户想点的那个：按 `Find` 的顺序，第一个接收点击（按钮、带 `OnClick` 的行、文本框，或位于其中的内容，如按钮的文本）且点击其中心能到达、没有被遮住的元素；否则是第一个不接收点击、也没有被接收点击的元素遮住的元素。因此点击的是标签为“Save”的按钮，而不是视图上方显示“Save”的 toast。所有匹配都被遮住时（被对话框的背景遮罩、弹出框遮住），`Click` 返回错误，不发送任何输入；`ClickAt`、`RightClickAt`、`MoveTo`、`Press` 和 `Release` 在明确的 `ui.Point` 坐标上发送输入，不管那里是什么。

## 测试器能做什么

- **指针。** `tt.Click`、`tt.ClickAt(p)`、`tt.ClickCount(p, clicks)`（2 为双击，3 为三击）、`tt.RightClick`、`tt.RightClickAt(p)`、`tt.Hover`、`tt.MoveTo(p)`、`tt.Press(p, mods)` 和 `tt.Release(p)`、`tt.PressButton(p, button, clicks)` 和 `tt.ReleaseButton(p, button)`（按钮 0 为主键，1 为辅键）、用于在指针事件期间按住修饰键的 `tt.HoldModifiers(mods)`、用于指定按下来自哪种设备的 `tt.UsePointer(pointer, pressure)`（例如某个压力下的笔，用于 `PointerEvent.Pointer` 和 `Pressure`）、`tt.Drag(from, to)`、`tt.Scroll(p, dx, dy)`（触控板的精确滚动）、`tt.Wheel(p, dx, dy, precise, mods)`（精确的 DIP，或每行 40 DIP 的鼠标滚轮行），以及 `tt.Pinch(p, scale)`。
- **触摸。** `tt.FingerDown(p)`、`tt.FingerMove(p)`、`tt.FingerUp(p)`、`tt.FingerCancel()`（平移、甩动和越界滚动，与手机上相同）、`tt.FingersMoving()`（甩动或回弹是否仍在进行）、`tt.EditMenu()` 和 `tt.Magnifier()`（手指编辑文本时其上方系统的编辑菜单，以及手指拖动手柄时的放大镜），以及用于多点触摸 `OnTouch` 处理器的 `tt.Touch(id, phase, p)`。
- **拖放。** `tt.DragFiles(p)`、`tt.DragFilesOut()`、`tt.DropFiles(p, paths...)`、`tt.DragData(p, data, ops)`、`tt.DragDataOut()`、`tt.DropData(p, data, ops)`、`tt.DataDrag()` 和 `tt.FinishDataDrag(result)`。
- **键盘和文本。** `tt.Key(mods, key)`、`tt.KeyUp(mods, key)`、`tt.KeyPress(mods, key)` 和 `tt.KeyRelease(mods, key)`（设置 `KeyEvent.Physical`）、`tt.KeyRepeat(mods, key)`（按住按键时的自动重复，用于 `KeyEvent.Repeat` 和 `c.ShortcutRepeated()`）、`tt.Type(s)`（把文本提交到获得焦点的元素）、`tt.Compose(s, caret)`（输入法预编辑组合）、`tt.Command(name)`（“编辑”和“格式”菜单命令，如 `"copy"` 或 `"bold"`）、`tt.Focus(s)`、`tt.Focused(s)`、`tt.TextInputActive()`（获得焦点的元素是否接收文本，以及它是否关闭了输入法）、`tt.TextCaret()`（输入法组合的位置）、`tt.TextInputState()`、`tt.Clipboard()`、`tt.SetClipboard(s)`、`tt.ClipboardData()`、`tt.SetClipboardData(d)`，以及让剪贴板写入和打开 URL 以 `err` 失败的 `tt.FailClipboard(err)` 和 `tt.FailOpenURL(err)`（用于 `WriteClipboardThen` 和 `OpenURLThen`）。
- **菜单。** `tt.RightClick` 打开上下文菜单；`tt.Menu()` 列出正在显示的系统菜单的标签（分隔线为 `"-"`），`tt.SystemMenu()` 返回该菜单，`tt.ChooseMenuItem("Move to", "Archive")` 激活一个菜单项，`tt.CloseMenu()` 关闭菜单。`tt.SetSystemMenus(false)` 切换为在窗口中绘制的菜单，与浏览器中相同。
- **窗口。** `tt.Resize(w, h)`、`tt.SetScale(s)`、`tt.SetDark(dark)`、`tt.SetPreferences(pr)`、`tt.SetReduceMotion(on)`、`tt.SetLocale(tag)`、`tt.SetFocused(on)`（窗口获得或失去键盘焦点）、`tt.SetTitleBar(bar)`、`tt.SetVibrancy(on)`、`tt.SetNativeGlass(on)`、`tt.SetInsets(top, right, bottom, left)`、`tt.WindowDrags()`、`tt.TitleBarDoubleClicks()`、`tt.MaximizeButton()` 和 `tt.DragRegionAt(p)`。
- **显示的内容。** `tt.Texts()`（显示的文本和元素的标签，以及文本输入和文本区域中的内容，无论是键入的还是设置的，密码则显示为圆点，但不含占位文字）、`tt.HasText(s)`（某个文本或标签包含 `s`：“Deleted 3 items” 里的 “3 items”）、`tt.HasExactText(s)`（某个文本或标签整体就是 `s`，测试 “page /a” 已经离开而 “page /a/b” 还在时需要它）、`tt.Find(s)`、`tt.Checked(s)`、`tt.Cursor()`、`tt.OpenedURLs()`、`tt.WebViewAt(p)`（在 `p` 处接收指针的 [Web 视图](web-view.md)，没有则为 nil）、`tt.AccessAll()`（辅助技术读取的内容）、`tt.Image()`（在 CPU 上把最后一帧渲染为 `*image.RGBA`），以及 `ui.Render(view, w, h, scale)`（不保留测试器，只渲染一帧）。
- **帧和时间。** `tt.Frame()` 处理已投递的回调（`c.Post`），把时钟推进 16 ms，运行到期的定时器（`c.After`），并布局和绘制一帧。测试器有一个虚拟时钟，它从一个固定时刻 `time.Unix(1_000_000, 0)` 开始，而不是当前时间（因此哪天运行结果都一样；`TesterOptions.Now` 可以让它从别的时刻开始；`tt.Now()` 读取它），并且保持不动，直到某一步推进它：测试中永远不要 sleep，而是推进时钟。`tt.Advance(d)` 把它推进 `d`，并像窗口那样在途中按时运行到期的帧：有东西在动或请求帧时（动画、滑动、帧循环）每 16 ms 一帧，定时器到期时一帧；之后再运行一帧，所以共推进 `d` + 16 ms；**每个发送输入或改变窗口的步骤（`Click`、`MoveTo`、`Press`、`Release`、`Key`、`Type`、`Resize`……）都以一帧结束，把时钟推进 16 ms**：五次移动的拖动耗时 80 ms，由它测出的速度（抛掷、甩动）也会反映这一点。`tt.Animating()` 报告过渡是否仍在进行，`tt.FrameRequested()` 报告上一帧是否请求了下一帧（或有回调被投递）：

  ```go
  tt := ui.NewTester(panelView, 320, 240)
  tt.Click("More")
  tt.Advance(100 * time.Millisecond) // mid-transition
  tt.Advance(time.Second)            // settled
  if tt.Animating() || tt.FrameRequested() {
  	t.Error("the panel keeps asking for frames")
  }
  ```

**被测代码只读一个时钟：测试器的时钟。** 视图、它的处理器以及 `c.After` 运行的代码中，`c.Now()` 给出测试器的时钟，即 `tt.Now()` 返回的时间，而不是 `time.Now()`。测试自己调用应用的逻辑时，也要把 `tt.Now()` 交给它。混用两个时钟是任何测试器都发现不了的错误，因为 `time.Now()` 是系统的时钟；但默认的起点（1970 年 1 月）让这种错误十分显眼：一个时钟的时刻与另一个时钟的时刻之间相差约 56 年，或负 56 年，绝不会是几毫秒而不被察觉。在调用之间保存时间的代码（比如 toast 的时钟，测量它显示了多久）在测试中变成负数或超前几十年，说明它同时拿到了两个时钟：

```go
// Wrong: the view's Watch ticks at c.Now(), the test at time.Now().
a.tick(time.Now())
// Right: one clock.
a.tick(tt.Now())
tt.Advance(time.Second)
a.tick(tt.Now())
```

必须在视图之外读取时间、手头没有 `ui.Context` 的代码，接收一个时钟（一个 `func() time.Time` 字段，默认为 `time.Now`），测试把它设为 `tt.Now`。

每个工具回答各自的问题：

| 问题 | 工具 |
|---|---|
| 有东西在动吗？ | `tt.Animating()`：过渡、帧循环（`OnFrame`）、动画值、时间线 |
| 窗口现在会自己再画一帧吗？ | `tt.FrameRequested()`：上一帧请求了下一帧，或有回调被投递。等待中的定时器（`c.After`、工具提示的延迟、toast 的显示时间）在到期之前不请求帧，所以只在等定时器的窗口是静止的，这时它为 false |
| 有安排在之后的事吗？ | `tt.Timers()` 统计已设置的定时器，`tt.NextTimer()` 给出离第一个到期还有多久：也就是要 `Advance` 多少 |
| 有多少帧做了工作？ | 比较前后的 `tt.Stats().Frames`：它统计布局或绘制了东西的帧，而不是测试器运行的帧（无事可做的 `tt.Frame()` 不计数）。帧预算这样统计，帧中的工作量看 `Stats` 的其他计数 |

## 工作预算和未追踪的读取

由于 1.0 的视图是保留式的，并由信号驱动，测试可以用计数而不是挂钟时间来断言正确性和帧开销。

`tt.Stats()` 返回一个 `ui.Stats`，其中是测试器的累计计数：`Frames`、`Made`（创建的节点）、`Measured`、`Arranged`、`Shaped`（塑形的文本）、`Painted`、`Reused`（从上一帧复制的子树）、`Moved`（平移后复制的子树）和 `Bindings`（运行的绑定和 effect）。在操作前后各取一次 `tt.Stats()` 快照，检查变化只触及了应触及的部分：

```go
before := tt.Stats()
count.Set(2)
tt.Frame()
after := tt.Stats()
if after.Made != before.Made {
	t.Errorf("updating text made %d nodes", after.Made-before.Made)
}
```

`tt.Untracked()` 返回自测试器创建以来，在视图主体中、任何绑定或 effect 之外读取信号的文件和行号，这些读取只运行一次，永远不会更新。在测试末尾检查 `tt.Untracked()`，可以发现忘记写的闭包或缺少的 `Peek()` 调用。`tt.OwnedWrites()` 返回在主体、`Effect`、记忆值或绑定中写入信号的位置；`tt.StaticEffects()` 返回第一次运行没有读取任何信号、因而永远不会再运行的 `ui.Watch` 或 `ui.Effect` 的创建位置：也就是在读取任何信号之前，因一个普通 Go 值而返回的计算（[数据](data.md#副作用以及信号在哪里写入)）。`tt.StoreWrites()` 返回 store 的 `Update` 发现视图读取的某一部分在 `Update` 之外被改变的位置（[数据](data.md#出错的读取和写入)）。

## 辅助功能

`tt.AccessByRole(role, name)` 按角色和无障碍名称查找元素，与 Testing Library 的 `getByRole` 相同（名称为 "" 时匹配任意名称），`tt.AccessNamed(name)` 只按名称查找，`tt.AccessAll()` 按阅读顺序列出所有元素，每一项都是一个 `ui.AccessInfo`，包含角色、名称、值、状态（`Checked`、`Selected`、`Disabled`、`Expanded` 等）、属性，以及文本字段的选区、格式和行（[辅助功能](accessibility.md#测试)）。读取它们不会运行帧。

```go
if a, ok := tt.AccessByRole(ui.RoleButton, "More"); !ok || !a.Expanded {
	t.Errorf("More: %+v", a)
}
```

`tt.UseScreenReader()` 让窗口像被屏幕阅读器读取那样运行，之后 `tt.Announcements()` 返回自上次调用以来视图播报的文本，来自 `c.Announce`、toast 和实时区域（添加到 `RoleLog` 的内容和 `RoleStatus` 的新文本）；`tt.Alerts()` 返回 `RoleAlert` 立即读出的内容：

```go
tt.UseScreenReader()
tt.Click("Export")
if got := tt.Announcements(); !slices.Equal(got, []string{"Exported 12 photos"}) {
	t.Errorf("announced %q", got)
}
```

## 初始设置

`ui.NewTesterWith(view, w, h, opts)` 像 `NewTester` 一样创建测试器，并从第一帧起使用 `ui.TesterOptions` 的设置，视图的第一次运行就能看到它们：`Dark`、`ReduceMotion`、`Preferences`、`FontRendering`（在 Linux 上用于测试桌面的 Pango 字体渲染，例如启用 hint metrics 或次像素抗锯齿，而不是 GTK 4 的自动默认值），以及虚拟时钟开始的时间 `Now`，这样读取时间的绘制在每次运行中都画出相同的像素：

```go
tt := ui.NewTesterWith(view, 400, 300, ui.TesterOptions{
	Dark: true,
	Now:  time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC),
})
```

字体在进程第一次绘制文本时从环境读取。修改 `XDG_CONFIG_HOME`、
`FONTCONFIG_FILE` 或其他字体设置的测试，在修改之后、第一个测试器之前调用
`golden.ResetTextFonts`，这样它的图像就不依赖之前的测试；
`apptest.ResetTextFonts` 对应用的窗口做同样的事。

## 并行的测试

进程中的所有视图共享一张信号图，每次只在一个 goroutine 上运行，因此并行运行（`t.Parallel`）并使用测试器、`Recorder` 或信号的测试需要轮流执行：每个测试先调用 `ui.TakeTurn(t)`，之后独占信号图直到测试结束。

```go
func TestCounter(t *testing.T) {
	t.Parallel()
	ui.TakeTurn(t)
	tt := ui.NewTester(counter, 320, 240)
	// …
}
```

这样使用信号图的测试会依次运行，同时包里的其他并行测试可以与它们一起运行。子测试在其父测试持有轮次时获取轮次，并与其他子测试错开；子测试并行运行的测试本身不应获取轮次，否则子测试在它结束前无法启动。未调用 `t.Parallel` 的测试本来就依次运行，不需要获取轮次。两个测试同时绘制帧时会 panic 并提示轮流执行，而不会破坏它们共享的信号图。

## 窗口和系统

`tt.SetWindowActive(false)` 把窗口绘制为位于其他窗口后面的样子，`tt.SetWindowHidden(true)` 隐藏它，`tt.SetRegion(r)` 更改用户的区域格式，`tt.SetPreferences(p)` 更改桌面的设置，每一项都和系统所做的一样，作用于 `c.WindowActive()`、`c.WindowHidden()`、`c.Region()` 和 `c.Preferences()` 的信号。`tt.SetZoom(z)` 像 `c.SetZoom` 一样缩放内容；测试器的坐标仍是窗口的：`Find`、`ClickAt`、`MoveTo`、`Scroll`、`Access` 和 `TextInputState` 以窗口的 DIP 为单位，是视图的 `z` 倍。

`tt.SetScale(s)` 模拟显示器缩放比例变化，更新 `c.Scale()`，窗口以 DIP 计的尺寸保持不变。

## 测试应用的接线代码

测试器运行的是视图，而不是应用向周围桌面提出的请求：把应用接起来的代码所用到的对话框、通知、角标和窗口。`apptest` 包在应用自己的测试中、在一个假的桌面上运行这些代码，回答它的对话框并记录其余的一切（[桌面 API](../native.md#测试)）。

## 测试构建后的应用

测试器在 `go test` 中运行视图。要从另一个进程测试构建后的应用及其真实窗口，如端到端测试运行器或智能体所做的那样，在测试构建中导入[自动化插件](../plugins/automation.md)：它按标签或 `Element.Key` 读取每个窗口的元素，对它们执行操作，并通过其套接字驱动应用。
