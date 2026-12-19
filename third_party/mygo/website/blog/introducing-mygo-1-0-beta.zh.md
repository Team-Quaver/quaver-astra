---
title: MyGo 1.0 beta 发布
description: MyGo 1.0 现已进入 beta 阶段：原生 UI 基于只运行一次的视图与信号重写，单帧速度较 0.11 最高提升数百倍，Linux 后端迁移至 GTK 4 与 Vulkan。
date: 2026-12-04
category: Releases
cover: "1.0"
author:
  name: EGOIST
  github: egoist
---

今天我们发布 MyGo 1.0 的首个 beta 版本。MyGo 是一个用 Go 构建桌面应用的框架：在 macOS、Windows 和 Linux 上都只需一个小巧的二进制文件，窗口既可以在系统自带的 webview 中显示网页，也可以仅用 Go 编写原生 UI，由 MyGo 在 GPU 上自行绘制。

原生 UI 工具包 `ui` 换上了新引擎：视图只运行一次，状态保存在信号（signal）中，状态变化时只更新读取了它的属性。窗口的几乎所有操作都因此变快，很多场景提升数倍甚至更多。与此同时，Linux 后端迁移到了 GTK 4 与 Vulkan 渲染器，而你已在使用的一切——从类型安全的 IPC 到安装程序与签名自动更新——都完整保留。

本次发布改动颇多，下文先介绍核心变化，其余细节请查阅对应文档。

## 为什么重写引擎

在 1.0 之前，MyGo 中的视图是一个每帧都会运行的函数。这种立即模式（immediate mode）很容易上手：写的就是普通 Go 代码，`if` 就是 `if`，窗口永远如实呈现代码所写的内容。

但它的开销会随着应用规模一起增长。哪怕只改了一个数字，每一帧仍要重建整棵树。跨帧保存状态离不开键和句柄，任何需要活过单帧的东西——从文本框的选区到正在播放的动画——每一帧都得重新查找。我们沿着这条路优化了很远，天花板却始终在那里。

于是我们决定重写。在 1.0 中，视图在窗口打开时**只运行一次**，创建出伴随显示周期存在的元素。会变化的部分绑定到信号上；信号变化时，只有读取了它的属性会重新求值，也只有它们改动到的区域会重新布局和绘制。窗口空闲时完全不做任何工作。

<!-- viz engine-comparison -->

## 只运行一次的视图

这是 1.0 中的计数器示例：

```go
var page = s.Of(
	s.Width(s.Fill), s.Height(s.Fill),
	s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
)

var big = s.Of(s.FontSize(40), s.FontWeight(s.Bold))

func counter() {
	n := ui.NewSignal(0)
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big)
		ui.Button("Reset").
			Disabled(func() bool { return n.Get() == 0 }).
			OnClick(func() { n.Set(0) })
		ui.PrimaryButton("Increment").OnClick(func() {
			n.Update(func(v int) int { return v + 1 })
		})
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Content: ui.View(counter),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`counter` 只运行一次。`ui.Textf("%d", n)` 跟随信号 `n`，Reset 按钮的 `Disabled` 跟随其函数读取到的状态。点击 Increment 改变 `n` 时，只会更新这一个文本和这一个按钮，其余代码完全不会执行。

属性既可以直接传值，也可以传信号、memo 或返回值的函数，因此同一种调用既能表示常量，也能表示响应式绑定。会变化的结构本身也是元素：`ui.Show` 切换分支，`ui.For` 按键为每项保留对应的行，`ui.Dynamic` 则在其读取的状态变化时重新执行普通 Go 代码：

```go
ui.For(files, func(f File) string { return f.Path }, func(f File) {
	ui.Row().Style(fileRow).Children(func() {
		ui.Icon(f.Icon)
		ui.Text(f.Name)
	})
})
```

响应式核心借鉴了 SolidJS 2 的模型：细粒度信号与 memo、单个事件处理器中的多次变更合并提交，以及只在事件处理器和监听回调中写入信号，让 MyGo 清楚地知道每一次变化由何触发。更多内容请参阅[视图指南](../../docs/ui/views.md)。

## 样式即属性

旧版 `ui` 在每个元素上挂了数百个链式样式方法。在 1.0 中，外观由 `style` 包（通常别名为 `s`）的**样式属性**描述，`s.Of` 可以把它们打包成一个值，方便命名与复用：

```go
var pill = s.Of(
	s.Padding(6, 14),
	s.Radius(999),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Pressed(s.Background(s.Palette.SurfacePressed)),
	s.Disabled(s.Opacity(0.45)),
)
```

样式包就是普通数据：声明一次，即可在多个元素间共享，也可以合并进其他样式包，后出现的属性覆盖先出现的。常量属性零内存分配。交互状态同样是属性，无需手写事件处理器；状态之间的变化交给 `ui.Animate` 即可自然过渡。多次调用 `Style` 会按顺序合并，组件的默认样式与应用的覆盖样式组合起来清晰可控。更多内容请参阅[样式指南](../../docs/ui/styling.md)。

## 数据、加载与错误

会阻塞主线程的工作——例如网络请求、数据库查询或文件读取——都应放进异步值中。`ui.NewAsync` 在主线程读取输入，在 goroutine 中发起获取，输入变更或视图销毁时自动取消请求，并把结果像 memo 一样返回给视图读取。`ui.Loading` 和 `ui.Errored` 作为边界包裹读取它的那部分视图：

```go
ui.Errored(func(err error, reset func()) {
	ui.Text(err.Error())
	ui.Button("Retry").OnClick(reset)
}, func() {
	ui.Loading(func() {
		ui.Text("Loading…")
	}, func() {
		user := ui.NewAsync(userID.Get, fetchUser)
		ui.Text(func() string { return user.Get().Name })
	})
})
```

你不再需要到处写 `if loading`。视图直接当作值已经就绪来读取，数据尚未返回时由边界接管显示。键发生变化时，旧数据会留在屏幕上直到新数据到达，同时可以通过 `ui.IsPending` 得知新数据正在路上。更多内容请参阅[数据指南](../../docs/ui/data.md)。

<!-- viz data-demo -->

## 性能：0.11 与 1.0

只运行发生变化的部分，在窗口消耗时间的每一处都立竿见影。以下数据来自同一批场景，分别用两个版本的 API 编写，在 Apple M5 上无窗口完成构建、布局与绘制，每项均为 Go 基准测试 6 次运行的中位数。

<!-- viz perf-1-0 -->

<!-- repository-only:start -->
| 单帧场景 | 0.11 | 1.0 | |
|---|---:|---:|---:|
| 1,000 个标签，均未变化 | 239 µs | 2.0 µs | 快 117 倍 |
| 1,000 个标签，1 个变化 | 308 µs | 86 µs | 快 3.6 倍 |
| 50 KB Markdown 回复，空闲 | 1,080 µs | 2.1 µs | 快 514 倍 |
| 50 KB Markdown 回复，流式输入 | 626 µs | 195 µs | 快 3.2 倍 |
| 10 万行代码编辑器，滚动 | 511 µs | 44 µs | 快 12 倍 |
| 10 万行代码编辑器，输入 | 573 µs | 285 µs | 快 2.0 倍 |
| 差异视图，滚动 | 812 µs | 109 µs | 快 7.5 倍 |
| 富文本编辑器，输入 | 803 µs | 399 µs | 快 2.0 倍 |
| 富文本编辑器，滚动 | 465 µs | 428 µs | 快 1.1 倍 |
| 1,000 行列容器移动 | 703 µs | 21 µs | 快 33 倍 |
| 10 万行列表，滚动 | 146 µs | 16 µs | 快 9.3 倍 |
| 实时更新的仪表盘 | 161 µs | 35 µs | 快 4.6 倍 |
| 300 个标签，全部变化 | 298 µs | 189 µs | 快 1.6 倍 |
| 15,000 点图表，流式更新 | 2.00 ms | 1.33 ms | 快 1.5 倍 |
<!-- repository-only:end -->

打开窗口的开销同样大幅降低。包含 1,000 个标签的窗口，首帧时间从 1.43 ms 降至 0.66 ms，首帧内存分配从 5.5 MB 降至 0.96 MB，打开后常驻的 Go 堆内存更是从 **10.3 MB 降至 0.28 MB**。本文中的计数器在 macOS 上构建为发布版本后体积为 **9.4 MB**，低于 0.11 的 10.2 MB。仅使用网页窗口的应用不链接 `ui`，体积与之前保持一致。

<!-- viz footprint-1-0 -->

## 与 GPUI、nsh 和 zgui 对比

我们也在同一台 Apple M5 Mac 上运行了同一批 4 个小应用——空闲计数器、10 万行虚拟化列表、600 个单元格实时仪表盘，以及随宽度持续换行的 20,000 字符文稿——对比 MyGo 1.0、[GPUI](https://www.gpui.rs)、[nsh](https://github.com/longbridge/nsh)（纯 Rust 搭配 macOS 原生 AppKit/CoreText 后端）和 [zgui](https://github.com/zortax/zgui)，各框架轮流运行 5 轮、每轮 600 帧。

<!-- viz frameworks-1-0 -->

<!-- repository-only:start -->
| 场景 / 指标 | MyGo 1.0 | GPUI | nsh | zgui |
|---|---:|---:|---:|---:|
| 实时仪表盘（600 单元格）· 每帧 CPU | **3.67 ms** | 14.0 ms | 17.7 ms | 17.2 ms |
| 调整文档大小（2 万字符）· 每帧 CPU | **1.75 ms** | 2.54 ms | 5.92 ms | 2.97 ms |
| 10 万行列表 · 每帧 CPU | 1.42 ms | 2.18 ms | **1.01 ms** | 1.89 ms |
| 计数器 · 空闲内存 | 34.8 MB | 34.2 MB | **24.3 MB** | 42.0 MB |
| 计数器 · 空闲 CPU | 0.02% | 0.36% | 0.01% | **0.01%** |
| 计数器 · 启动至首帧 | 164 ms | **150 ms** | 182 ms | 171 ms |
| 发布版二进制体积 | 9.8 MB | **3.7 MB** | 10.2 MB | 18.2 MB |
<!-- repository-only:end -->

- **实时仪表盘与文稿重排。** 每帧更新全部 600 个单元格时，MyGo 仅消耗 **3.67 ms** CPU 时间，比 GPUI（14.0 ms）、zgui（17.2 ms）和 nsh（17.7 ms）低 **3.8 倍至 4.8 倍**；2 万字符文稿随宽度持续换行时也以每帧 **1.75 ms** 领先。
- **10 万行列表。** 滚动每帧耗时 **1.42 ms**，即便支持逐行测量可变行高，仍快于另外两个 GPU 框架（zgui 1.89 ms、GPUI 2.18 ms），仅次于基于原生 AppKit 的 nsh（1.01 ms）。
- **空闲占用与体积。** MyGo 空闲内存与 GPUI 相当（**34.8 MB** 对比 34.2 MB），CPU 占用仅 **0.02%**（对比 GPUI 的 0.36%）；GPUI 的二进制体积更小（3.7 MB 对比 9.8 MB），nsh 在原生 AppKit 上内存占用最低（24.3 MB）。
- **为什么峰值内存高于 nsh。** 在 60 fps 实时仪表盘场景下（MyGo 129 MB，nsh 61.7 MB，GPUI 107 MB，zgui 195 MB），约有 **78 MB** 来自 Metal 渲染栈——约 55 MB 为苹果驱动内存池，22 MB 为 3 块 Retina `CAMetalLayer` 缓冲区——使用 AppKit 的 nsh 不需要这部分开销。其余为约 18 MB Go 堆内存（活跃堆约 7 MB）和约 28 MB macOS 基础开销。停止动画 2 秒后，MyGo 会自动回收多余的 GPU 资源，内存回落至约 **54 MB**。

完整数据与测试方法请参阅[全部基准测试结果](/zh/benchmarks)和[测试应用说明](../../benchmarks/README.md)。

## Linux 迁移至 GTK 4 与 Vulkan

MyGo 1.0 将 Linux 后端从 GTK 3 和 WebKitGTK 4.1 升级至 GTK 4.14 与 WebKitGTK 6.0，并为 Linux 原生 UI 带来了专属的 Vulkan 渲染器，与 macOS 的 Metal 和 Windows 的 Direct3D 11 齐平。和 MyGo 的其余部分一样，这一切都不依赖 cgo：GTK、Vulkan 和内核接口均通过 purego 与系统调用访问，因此 Linux 构建依然可以在任意平台交叉编译。

- **Vulkan 渲染器。** 着色器预先编译为 SPIR-V 并打入二进制文件，每一帧只重绘窗口中发生变化的区域。通过 `ui/shader` 以 Go 语法编写的自定义着色器同样支持：内置的纯 Go 编译器会在运行时将其编译为 SPIR-V。
- **帧画面直达合成器。** 每一帧以 DMA-BUF 形式直接交给 GTK，不经过内存拷贝。在 Linux 6.0 及以上版本中，GPU 同步栅栏会随 sync file 一同传递，提交帧时 CPU 无需等待 GPU。在不支持 DMA-BUF 的系统上，则自动回退到原有的拷贝路径。
- **每个应用只加载一个 GPU 驱动。** MyGo 让 GTK 使用自带的 Vulkan 渲染器并关闭 GDK 的 OpenGL，应用因此只需加载 Vulkan 驱动。没有 GPU 时，GTK 自动回退到 Cairo 绘制。
- **不再依赖 AppIndicator 的托盘图标。** MyGo 自行通过 D-Bus 提供 StatusNotifierItem 及其菜单，彻底移除了对 AppIndicator 库的依赖。
- **辅助功能。** 原生 UI 通过 GTK 4 的无障碍接口对接 AT-SPI，Orca 屏幕阅读器可以像读取其他原生应用一样读取它。
- **同时兼顾 X11 与 Wayland。** 对于 GTK 4 在 X11 上移除的窗口能力（如窗口定位与置顶），MyGo 自行做了补全。

在 Radeon 780M、4K 60 Hz 环境下，与被替代的 GTK 3 后端相比：

<!-- viz linux-vulkan-1-0 -->

<!-- repository-only:start -->
| | GTK 3 | GTK 4 与 Vulkan |
|---|---:|---:|
| 原生 UI 计数器空闲内存 | 56.5 MB | 47.7 MB |
| 控件展廊空闲内存 | 95.9 MB | 60.9 MB |
| 网页内存（含 WebKit 进程） | 195.7 MB | 116.0 MB |
| 60 fps 动画时的 CPU 占用 | 11–17% | 约 7% |
| 打开原生 UI 窗口耗时 | 17.7 ms | 3.1 ms |
<!-- repository-only:end -->

现在运行应用需要 GTK 4.14 或更高版本；若使用网页窗口，则还需 WebKitGTK 6.0（在 Debian 和 Ubuntu 上可执行 `sudo apt install libwebkitgtk-6.0-4`）。纯原生 UI 应用只需要 GTK。`mygo build` 生成的 Debian、RPM 和 Arch 软件包已自动声明这些依赖。更多内容请参阅[快速开始](../../docs/getting-started.md)与[打包分发](../../docs/distribution.md)。

## Web 前端保持不变

如果你的窗口显示的是网页，升级到 1.0 无需任何改动。绑定一个 Go 值，页面即可通过自动生成的 TypeScript 客户端调用其方法，并保留结构体类型与方法注释：

```go
type Greeter struct{}

// Greet returns a greeting.
func (Greeter) Greet(name string) string { return "Hello, " + name }
```

```ts
import { Greeter } from "./mygo" // generated

document.body.textContent = await Greeter.greet("Ada")
```

通道可以流式推送数据供 `for await` 消费，类型化事件可以发给单个或全部窗口，同一个应用既可以混用两种窗口，也可以在原生 UI 中嵌入网页。更多内容请参阅[绑定指南](../../docs/bindings.md)。

## 从 0.x 迁移

`ui` 的大部分变更都会在编译阶段报错，编译器会直接指明位置。其余机械性的修改可以交给 CLI 自动完成：

```sh
mygo migrate-ui -write .
mygo vet
```

`mygo migrate-ui` 会移除 `*ui.Context` 参数、将样式方法转换为样式属性、替换重命名的符号，并把简单的 `if el.Clicked() { … }` 改写为 `.OnClick(func() { … })`。无法自动处理的地方会留下 `// TODO(mygo 1.0)` 注释。[迁移指南](../../docs/ui/migration.md)列出了所有变更，并首先说明编译器无法捕获的差异：名称未变但语义调整的符号，以及签名相同但行为有变的调用。

## beta 意味着什么

1.0 的 API 已基本定型，正是我们计划正式发布的形态。在正式版之前，我们会修复你反馈的问题、补齐剩余文档，只在实际使用证明设计有误时才会调整 API。如果你依赖的功能有所缺失，或与 0.11 行为不一致，请[提交 issue](https://github.com/egoist/mygo/issues)——现在是改动成本最低的时候。

## 开始体验

安装 [Go](https://go.dev/dl/) 1.27.3 或更高版本以及 [Bun](https://bun.sh) 后，即可用 beta 版 CLI 创建带 Web 前端的应用：

```sh
bunx mygo-cli@next init my-app
cd my-app
bun run dev
```

纯原生 UI 应用只需 Go：项目模块已将 CLI 固定为 tool 依赖，直接运行 `go tool mygo dev` 即可：

```sh
bunx mygo-cli@next init -template native my-app
cd my-app
go tool mygo dev
```

或者将现有应用升级到 beta 版本：

```sh
go get github.com/egoist/mygo@v1.0.0-beta.1
```

接下来可以阅读[文档](../../docs/README.md)、从[原生 UI](../../docs/ui/README.md) 入手，或运行控件展廊查看全部控件：

```sh
git clone https://github.com/egoist/mygo && cd mygo
go run ./examples/gallery
```

期待看到你用它构建的作品。
