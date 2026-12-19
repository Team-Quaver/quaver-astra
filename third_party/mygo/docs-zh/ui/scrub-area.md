# 拖动调值区

<!-- preview scrub-area 160 -->

`Scrub` 把一个元素变成拖动调值区：指针横向拖过它时改变一个 `*ui.Signal[float64]`，如同设计工具以及音视频编辑器中数字字段旁的标签。它接受与旁边的[数字输入](number-input.md)相同的值、界限和步长，数字输入在拖动过程中显示每个新值。

```go
width := ui.NewSignal(320.0)

ui.Row().Children(func() {
	ui.Text("W").Scrub(width, 0, 4000, 1)
	ui.NumberInput(width, 0, 4000, 1).Label("Width")
})
```

指针每移动 2 DIP，值就按步长改变一次，并像数字输入那样保持在界限之内、舍入到步长的小数位数。向右移动增大它，从右到左的布局中则是向左。越过界限后值保持不变，指针一往回移，值就立即往回变。按住 Shift 时，每次移动十个步长；按住 Alt（macOS 上为 Option）时慢十倍，每 20 DIP 一步，因为值保持步长的小数位数。

指针在元素上方和拖动时显示左右调整大小的光标；拖动越过窗口边缘时仍会继续，直到松开按键。改变了值的按下不会触发单击；没有改变值的按下照常单击该元素。被禁用的元素不能拖动。

`ui.ScrubOptions` 改变拖动方式：

```go
ui.Text("Gain").Scrub(gain, -24, 24, 0.5, ui.ScrubOptions{
	Axis:   s.Vertical, // up raises the value
	Pixels: 4,          // DIPs for each step, 2 by default
	OnScrubEnd: func(from, to float64) {
		history.Push(from, to) // one undo for the whole drag
	},
})
```

`Scrubbing` 跟随指针是否按住该元素，从按下到松开，例如在拖动期间把值显示得更大。拖动改变了值时，`OnScrubEnd` 在指针松开时运行一次，传入拖动前后的值，无论中间经过多少个值。被系统取消的按下会把值恢复原状，不结束任何拖动。

在触摸屏上，手指沿轴移动时拖动，横穿轴移动时滚动周围的内容，无论元素多窄。

光标随指针移动：拖动时它不会被隐藏或固定在原处，所以拖动到屏幕边缘就会停下。范围的步数多于屏幕宽度时，用 Shift 每次移动十步。

## 辅助功能

拖动调值区本身不是一个控件：元素保持原样，辅助技术把文本当作文本朗读，没有按下操作。旁边的[数字输入](number-input.md)才是控件，可以用按键步进，辅助技术也可以对它增减。
