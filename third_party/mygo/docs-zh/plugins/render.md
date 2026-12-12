# Render

render 插件把原生 UI 做成视频：合成（composition）是 `ui` 包的一个视图，它的绑定跟随视频的帧号，就像窗口的绑定跟随其信号；插件像绘制窗口的帧一样在 GPU 上绘制这些帧，没有 GPU 时在 CPU 上绘制，再用系统的编码器编码，有硬件编码器时用硬件。发布视频、更新日志短片、让数据动起来的图表、录屏的字幕：Remotion 用 Chrome 把网页做成的东西，这里用应用已有的视图来做。不运行任何浏览器：一帧的开销就是窗口一帧的开销，一两毫秒的 CPU 时间，由 GPU 绘制。全部用 Go 实现：没有 JavaScript 包，不需要调用 `mygo.Use`，也不需要窗口或 `mygo.App`。

[examples/render](../../examples/render) 制作一段带声音的六秒宣传视频。

```go
import (
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

comp := render.Composition{
	Width: 1920, Height: 1080, FPS: 30, Frames: 90, Scale: 2,
	View: func(f render.Frame) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text("Hello").Style(s.FontSize(64), s.Opacity(func() float32 {
				return float32(f.Interpolate([]float64{0, 20}, []float64{0, 1}))
			}))
		})
	},
}
err := render.Video(ctx, comp, "hello.mp4", render.Options{})
```

## 合成

`Composition` 就是视频：`Width` 和 `Height` 以像素为单位，`FPS`（默认 30；29.97 对编码器而言是 30000/1001），以 `Frames` 计的长度，以及渲染它的 `View`。`View` 在每个工作者上运行一次，就像窗口的视图只运行一次，它的绑定把 `f` 当作信号读取，因此每一帧只更新变化的部分。`Scale` 是一个 DIP 对应多少像素，就像窗口的缩放比例：缩放比例为 2 的 1920×1080 视频，其视图按 960×540 DIP 布局，如同 Retina 显示屏上的窗口，文字和控件都是平常的大小。`Dark`、`Preferences` 和 `Locale` 让视图按桌面的外观、设置和语言构建。

`Background` 填充视图后面的帧，默认是主题的背景。`Transparent` 的合成则让视图没有绘制的部分保持透明，用于保留 alpha 的 ProRes 4444 和 VP9，以及 PNG；其他编解码器显示为黑色。

## 帧与时间

视图会拿到一个 `Frame`，它的 `Count` 和 `FPS` 固定不变，表示位置的方法则是被追踪的读取：从 0 开始的 `f.Index()`、`f.Exact()`、`f.Time()`、`f.Seconds()` 和 `f.Progress()`（第一帧为 0，最后一帧为 1）。在绑定（例如 `s.Opacity(func() float32 { … })` 或 `ui.Effect`）中读取它们，元素就会随每一帧变化：

- `f.Interpolate(in, out)` 把 `f.Exact()` 从 `in` 中的帧映射到 `out` 中的值，沿着 `Interpolation` 的 `Easing`（`ui` 的缓动之一，默认线性），超出范围时取端点值，除非 `Left` 或 `Right` 指定 `Extend` 或 `Identity`。`render.Interpolate` 映射任意数，`render.InterpolateColor` 映射到颜色。
- `f.Spring(ui.Bouncy.Spring)` 是一个从 0 到 1 的弹簧在这一帧所处的位置，过冲时超过 1：`ui` 的弹簧（`ui.Smooth`、`ui.Snappy`、`ui.Bouncy`，或任意 `ui.SpringOptions`，感知参数或物理参数皆可），轨迹与 `ui` 的动画相同。`f.SpringIn(o, 30)` 把它拉伸为在 30 帧内静止。
- `f.Sequence(from, count, view)` 在从 `from` 开始的 `count` 帧内显示 `view`（使用 `ui.Show`），放在一个铺满合成的图层里，叠在之前的图层之上，就像视频编辑器叠放片段；它的帧从 `from` 处的 0 开始计数。`f.Shift(from, count)` 给出同样的帧而不加图层（`g.Shows()` 报告它是否处于活动状态），`f.Loop(n)` 给出每 `n` 帧循环一次的帧，`render.FrameAt(index, count, fps)` 为测试创建一个静态的帧，`render.Layer()` 创建一个单独的全尺寸图层。

```go
View: func(f render.Frame) {
	f.Sequence(0, 60, func(f render.Frame) { title(f) })
	f.Sequence(45, 0, func(f render.Frame) { // to the end
		card().Style(s.Y(func() float32 {
			in := f.Spring(ui.Snappy.Spring)
			return float32(80 * (1 - in))
		}))
	})
},
```

每一帧都把视图的时钟拨到它自己的时间，所以 `ui` 自己的动画也随视频移动：`ui.Transition`、开关的打开、`Context.After`，以及跟随 `Painter.Now` 的绘制。无论一帧需要多长时间制作，它们都处在屏幕上那一时刻应在的位置。由于它们从之前的帧显示的状态继续移动，只渲染部分帧（`Options.From`）时，会先逐帧走过之前的帧，但不绘制。

视图每次显示同一帧时必须得到相同的结果：`Video` 在绘制之前会先把所有帧走一遍来混音，每个工作者在自己的 `ui.Recorder` 上运行一次 `View`。渲染之前先加载视图显示的内容，图片、字体、数据；从帧读取时间，而不是用 `time.Now`。

## 多核

渲染时同时绘制多帧，每帧在自己的工作者上绘制：共 `Options.Workers` 个，默认是核心数的一半，最多 4 个；没有运动模糊的视频例外，它一次只绘制一帧。*n* 个工作者中的第 *k* 个绘制第 *k*、*k*+*n*、*k*+2*n*……帧，这些帧按顺序交给编码器，写入同一个文件。每个工作者用自己的 `ui.Recorder` 构建最后一帧之前的每一帧，只绘制属于自己的那些，所以 `ui` 的动画处在单线程渲染时所在的位置，无论工作者有多少，帧都相同。构建一帧的开销只是绘制、读回和编码它的一小部分，而这些由工作者同时完成：在 Apple M5 上，带运动模糊或交给 `Frames` 时，每秒的帧数是原来的两倍。没有运动模糊的视频用一个工作者就能达到系统编码器接收帧的速度，内存只占四个工作者的四分之一，而且在 macOS 上 Metal 直接绘制进编码器的缓冲区。

这样视图会同时在多个 goroutine 上运行。它读取的内容，`Sound`、图片、渲染前加载的数据，都不能修改。如果视图在帧与帧之间保存自己的状态，比如计数器、缓存、第一次绘制时才加载的图片，请设置 `Workers: 1`，在一个线程上构建并绘制每一帧。要发现视图意外共享的状态，可以在测试中用多个工作者渲染合成（通过 `render.Frames` 或 `render.Still`），并用 `go test -race` 运行。工作者多于一个时，Metal 不再直接绘制进编码器的缓冲区：帧会被读回，就像 Direct3D 和 Vulkan 那样。

## 静止的帧

与前一帧显示相同内容的帧既不绘制也不编码：前一帧持续得更久，作为视频的一个样本，就像旁白讲解时停留的幻灯片、等待下一个场景的标题。每一帧仍会构建，以便 `ui` 的动画继续；它会与前一帧比较，就像渲染器比较帧以便只重绘变化的部分。一段幻灯片先动画进入、再停留几秒的视频，制作速度快六倍；始终有内容在动的视频，速度与以前相同。以静止结束的视频会再次以它的最后一帧结束，以便播放器得到它的长度；GStreamer 会编码结尾处静止的帧，这是它的封装器所需要的。

`Options{ConstantFrameRate: true}` 编码每一帧，用于只接受恒定帧率的视频编辑器。`Frames` 和 `Images` 无论如何都会交出每一帧，静止的帧不会再次绘制。

## 运动模糊

`MotionBlur` 像相机快门一样模糊运动的内容，和 Remotion 的 `CameraMotionBlur` 相同：每一帧是 `Samples` 个帧的平均，它们构建在该帧之前快门打开的时间内，快门时长为帧时长的 `Shutter` 度（默认 180，即一半）。

```go
comp.MotionBlur = render.MotionBlur{Samples: 6}
```

采样的时间落在帧与帧之间，`f.Exact()` 给出带小数的帧位置：随 `Interpolate`、`Spring`、`Seconds` 或 `Exact` 运动的内容会被模糊，跟随时钟的 `ui` 自带动画也会；随整数 `f.Index()` 运动的内容则不会。每个采样都要走一遍并绘制，所以一帧的开销是 `Samples` 倍；采样在内存中用所有核心求平均。

## 声音

`f.Audio(sound)` 从 `f`（合成，或播放它的序列）的第 0 帧开始播放一段声音，持续到调用它的视图或 `Sequence` 结束为止：在 `Sequence` 中播放的声音随序列进入而开始，随序列结束而停止。在视图或序列挂载时调用一次 `f.Audio`，就像创建元素一样：

```go
music, err := render.OpenSound("music.mp3") // with _ "github.com/egoist/mygo/audio/mp3"
...
f.Audio(music, render.AudioOptions{
	VolumeFunc: func() float64 { return f.Interpolate([]float64{0, 30}, []float64{0, 1}) },
})
```

`AudioOptions` 设置恒定的 `Volume`（为 0 时取 1）或逐帧的 `VolumeFunc`（在每一帧内平滑过渡，用于淡入淡出）、开始播放的位置 `Start`，以及 `Loop`。`OpenSound` 和 `DecodeSound` 把 `audio` 包注册的格式（WAV；导入相应的包后还有 MP3、Ogg Vorbis、FLAC 和 AAC）解码到内存；`SoundOf` 接受应用自己生成的采样；`NewSound` 解码一个 `audio.Decoder`。任意采样率的声音都会重采样为 48 kHz 立体声，混音后以 AAC 编码进视频，WebM 中则用 Opus。帧中没有播放声音的视频没有音轨。

## 渲染

- `Video(ctx, comp, path, options)` 渲染为视频文件：MP4（`.mp4`、`.m4v`）、QuickTime 影片（`.mov`）或 WebM（`.webm`）。视频完整后文件才会出现；在此之前，帧写入旁边的一个文件，出错或 `ctx` 结束时会删除它。
- `Images(ctx, comp, "frames/%04d.png", options)` 把每一帧写成 PNG（透明合成会保留 alpha）或 JPEG（`.jpg`，质量为 `Options.Quality`），在后续帧绘制的同时用所有核心编码。
- `Still(comp, frame, options)` 以 `*image.RGBA` 返回一帧，`Frames(ctx, comp, options, fn)` 把每一帧交给 `fn`，用于自己的编码器。

`Options` 选择帧，从 `From` 到 `To` 之前；`Renderer`：`Auto`（GPU，没有 GPU 渲染器可用时用 CPU）、`GPU` 或 `CPU`；同时绘制帧的 `Workers` 数（见[多核](#多核)）；`Codec`、`Bitrate` 和 `AudioBitrate`；以及 `Progress`，每帧之后调用，告知渲染进度和绘制者，例如 `Metal (Apple M2)`。取消 `ctx` 会停止渲染。

## 编解码器与平台

帧在 macOS 上由 Metal 绘制，在 Windows 上由 Direct3D 11 绘制，在 Linux 上由 Vulkan 在没有窗口的情况下绘制。在 macOS 上，Metal 把每一帧直接画进编码器接收的像素缓冲区，也就是一个 IOSurface：没有任何帧经过内存复制。没有 GPU、只有软件光栅化器的系统（Linux 上的 lavapipe、Windows 上的 WARP），在 `Auto` 下用 MyGo 自己的 CPU 渲染器绘制，它只重绘帧与帧之间变化的部分，在这种情况下更快；`GPU` 则使用该光栅化器。

| 编解码器 | macOS（AVFoundation） | Windows（Media Foundation） | Linux（GStreamer） |
| --- | --- | --- | --- |
| `H264`，默认 | MP4、MOV | MP4 | MP4、MOV |
| `HEVC` | MP4、MOV | MP4，需要 HEVC 视频扩展 | MP4、MOV |
| `ProRes`、`ProRes4444` | MOV | – | – |
| `VP9` | – | – | WebM |

在 Linux 上，由该编解码器的编码器中第一个能编码测试帧的来编码视频：硬件的 VA-API 或 NVENC，否则是 x264、x265 或 OpenH264（`gstreamer1.0-plugins-ugly`），以及 `gstreamer1.0-plugins-bad` 的解析器和 `gstreamer1.0-libav` 的 AAC 编码器。这个插件在自己的 manifest 里声明这些包，因此导入它的应用，其包依赖 base 和 good 插件，并推荐其余的。系统无法编码的内容会返回一个包装了 `errors.ErrUnsupported` 的错误，其中写明需要安装什么。

`Options{Encoder: render.FFmpeg}` 改用 ffmpeg 编码（`Options.FFmpeg` 指定它，默认是 `PATH` 中的 `ffmpeg`）：任意编解码器写入任意容器。帧通过管道传给它；绘制仍由 MyGo 完成。H.264 在未设置 `Bitrate` 时使用 libx264 的 CRF 18。

## 预览

`render.NewPlayer(comp)` 返回合成的 `ui.VideoPlayer`，供 `ui.Video` 在制作视频的同时在窗口中显示：它的帧就是视频的帧，到期时在 CPU 上绘制；跳转时会构建目标帧之前的各帧，但不绘制它们。它不播放声音。合成的视图与窗口共享信号图，所以它的帧在主线程上构建，与窗口的帧轮流进行，并在播放器的 goroutine 上绘制。

```go
player, err := render.NewPlayer(comp)
if err != nil {
	log.Fatal(err)
}
ui.Video(player).Style(s.Width(s.Fill))
```

`go run ./examples/render -preview` 显示它，并带有暂停和跳转的控件。

## 速度

一个包含 24 张卡片、带阴影、渐变和文字的仪表盘，1920×1080、每秒 60 帧，在 Apple M5 上用 Metal 和硬件编码器以每秒 242 帧的速度渲染，每帧使用 1.7 毫秒 CPU 时间（包括构建）：0.4 个核心。CPU 渲染器用全部核心以每秒 167 帧制作同一个视频，每帧 34 毫秒 CPU 时间。

GPU 渲染器在 CPU 上计算的部分，视频的每一帧都要付出代价：带变换的裁剪和遮罩的覆盖率，渲染器会保留它们，直到裁剪或遮罩移动。3D 透视下的裁剪（例如倾斜进入的窗口）覆盖整个画面；在每帧都移动的元素上的遮罩（例如滚动的网格）每帧都要重新计算。对这种窗口，让其中的内容自己画圆角，而不是裁剪；把遮罩放在静止的父元素上，让运动的内容在它里面移动：一段 34 秒的宣传视频这样改了两处之后，CPU 时间从 106 秒降到 7 秒。
