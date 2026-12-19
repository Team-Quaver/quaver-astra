# 渲染

MyGo 在 GPU 上绘制：macOS 和 iOS 上用 Metal，Windows 上用 Direct3D 11（没有可用的 GPU 驱动时用 Windows 的软件渲染器 WARP），Linux 上用 Vulkan，Android 上用 OpenGL，[浏览器](browsers.md)中用 WebGL 2，使用与 Android 相同的着色器。圆角矩形、边框、渐变和阴影在着色器中根据到边缘的距离解析计算，因此在任何缩放下都保持清晰；文本从字形图集渲染，只上传新的字形。

## GPU 和 CPU 渲染器

只要可用，每个窗口都在 GPU 上绘制。在 Linux 上，第一个原生 UI 窗口会在另一个线程上加载 Vulkan 的驱动（Mesa 大约占用 50 MB 常驻内存），因此窗口无需等待即可显示；它把帧作为 DMA-BUF 交给 GTK，GTK 合成它们，或由合成器直接显示，无需复制。在 Vulkan 没有 GPU 设备的环境中，如没有 GPU 的虚拟机或 WSL，Linux 用 CPU 渲染器（`internal/raster`）绘制：它在多个核心上只重绘受损区域，并把这些脏矩形交给合成器；此时从不使用 Mesa 在 CPU 上运行 Vulkan 的 lavapipe，因为它比 CPU 渲染器慢。

环境变量：

- `MYGO_GPU=0` 在所有平台上强制使用 CPU 渲染器。
- `MYGO_GPU=1` 在 Linux 上即使是软件驱动（lavapipe）也使用 Vulkan。
- `MYGO_GPU_DEVICE` 在 Linux 上从多个 GPU 中选择一个，按它在 Vulkan 中的序号或名称的一部分；否则集成 GPU 优先于独立 GPU。

## 局部更新和空闲窗口

每一帧构建一个保留的 `scene.Scene`：干净的子树复制它之前的操作（`Reused`），按整设备像素移动的子树复制并平移它的操作（`Moved`），`scene.Differ` 计算受损矩形，让 GPU 和 CPU 渲染器都只重绘变化的部分。

只有某些事情把窗口标脏时，它才绘制一帧：用户输入、信号更新、`Context.Post`、`Context.After`、进行中的过渡或 `Painter.AnimationFrame`。空闲的窗口什么都不绘制。

在 macOS 上播放动画时，窗口保留三个 drawable，使 120 Hz 显示器不会因等待缓冲区而卡顿（动画期间每像素大约 4 字节，空闲时释放）。

要查看每帧的工作（绘制、复用、移动、塑形的节点数以及运行的绑定数），打开[检查器](inspector.md#性能与问题)的 **Performance** 标签页，或在测试中读取 `Tester.Stats()`。

设置 `MYGO_FRAME_STATS=1` 可记录每个耗时超过 8 ms 的帧，`MYGO_FRAME_STATS=4` 则以毫秒为单位设置另一个阈值（`all` 记录每一帧）。每一行说明该帧的动画（帧循环、过渡和重新绘制的绘图）、布局、绘制和呈现各花了多久，测量、布局、塑形、绘制、复用和移动了多少节点，是在 GPU 上绘制（附带 GPU 渲染器的批次）还是在 CPU 上绘制，自上一帧以来运行了多少绑定，进程在此期间分配了什么、排版了多少文本，以及垃圾回收器是否运行：

```
mygo: frame 412 took 17.3 ms: animation 0.2, layout 1.2 (3 measured, 2 arranged, 1 shaped), paint 0.8 (4 painted, 12 reused, 0 moved), present 14.4 (drawn on the GPU: …), other 0.7; 2 bindings ran since the frame before; meanwhile the process made 2312 allocations, 171.0 KB, 1 text layouts; GC: 1 cycles ended
```

分配和回收器统计的是整个进程，包括其他 goroutine。读取它们会让程序短暂地全部停下，只有在设置了该变量时测量的帧才会这样做；未设置时，帧不做任何测量。相继的帧会等待显示器的下一次刷新，呈现也可能等待它；要看帧最快能多快到来，同时设置 `MYGO_UNCAPPED=1`（[帧节奏](#帧节奏)）。

## 无窗口渲染和视频渲染

- `ui.Render(view, width, height, scale)` 挂载一个视图，在 CPU 上渲染一帧，并返回 `*image.RGBA`。
- `ui.NewRecorder(view, ui.RecorderOptions{...})` 在明确的时间戳上逐帧驱动保留式视图，用于在屏幕外以 GPU 或 CPU 编码视频（`plugins/render` 使用它）。Recorder 与窗口共享信号图：当 `ui` 包的窗口显示时，在其他 goroutine 上的 Recorder 会在主线程上构建它的帧，与窗口的帧轮流进行，再由调用者在自己所在的地方绘制。

## 帧节奏

连续的帧，如过渡或 `Painter.AnimationFrame`，按显示器的刷新率控制节奏（例如在 120 Hz 显示器上为 120 fps）。设置 `MYGO_UNCAPPED=1` 可在不等待显示同步的情况下呈现帧，用于测量帧的余量或尽量降低延迟。不限帧率时，只有在有内容播放动画或请求帧时才绘制；空闲窗口仍然什么都不绘制。同时设置 `MYGO_FRAME_STATS` 时，MyGo 会记录每秒到来多少帧，且记录的每一帧都注明 uncapped：

```
mygo: 2481 frames a second, uncapped: 0.40 ms a frame
```

| 平台 | 不限帧率（`MYGO_UNCAPPED=1`） |
|---|---|
| Windows | 在支持的情况下允许交换链撕裂（`DXGI_FEATURE_PRESENT_ALLOW_TEARING`），并以同步间隔 0 呈现（窗口调整大小期间回退到按节奏呈现，以免 DWM 卡住）。 |
| macOS | 关闭 `CAMetalLayer.displaySyncEnabled`，并在下一轮运行循环中安排下一帧；窗口服务器仍每次刷新合成一次，不会撕裂。 |
| Linux | 忽略：GTK 4 的帧时钟按合成器的节奏绘制帧。 |
| 浏览器 | 忽略：`requestAnimationFrame` 始终按显示器控制节奏。 |

在 [`plugins/game`](../plugins/game.md) 中，`game.View` 的固定模拟步长与显示器帧率或不限的帧率无关。
