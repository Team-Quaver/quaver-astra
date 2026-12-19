# 视频

<!-- preview video 240 -->

`ui.Video` 显示一段播放中的视频：带声音和控件的预告片、在内容后面循环播放的片段（如启动器的资料库或音乐播放器的主视觉中那样），或网格中的预览。它接受一个 `*ui.VideoPlayer`，返回一个 `*ui.ImageElement`，其布局、适配和圆角与[图像](image.md)相同。

播放器有两种来源：

- [`ui/video`](#系统视频) 用系统自己的媒体框架打开视频文件和流（所有平台都支持 H.264 和 AAC 的 MP4 和 MOV，系统有相应编解码器时支持更多格式，macOS、Windows 和浏览器还支持 HLS 流），由系统框架进行硬件解码并播放声音。画面留在解码器放置它们的 GPU 上，直接交给窗口的渲染器。
- Go 编写的解码器：`ui.NewGIFDecoder` 和 `ui.NewAPNGDecoder` 在所有系统上播放动画 GIF 和 PNG，不带声音，适合作为永远不应依赖系统的背景；你自己的 `ui.VideoDecoder` 可以播放其他格式。

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

//go:embed trailer.mp4
var trailerMP4 []byte

trailer, err := video.OpenData(trailerMP4) // or video.Open(path), video.OpenURL(url)
if err != nil {
	log.Fatal(err)
}

// In the view:
ui.Video(trailer).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
```

```go
//go:embed waves.gif
var wavesGIF []byte

d, err := ui.NewGIFDecoder(wavesGIF)
if err != nil {
	log.Fatal(err)
}
waves, err := ui.NewVideoPlayer(d)
if err != nil {
	log.Fatal(err)
}
waves.SetLoop(true).SetMuted(true)

// In the view:
ui.Video(waves).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
```

[video 示例](../../examples/video)在窗口内容后面播放一个 GIF，并在其上播放一个带控件的预告片。

## 播放器

像位图一样，在视图之外只创建一次播放器。新播放器在某个 `ui.Video` 显示它时立即开始播放，没有 `ui.Video` 显示它时保持不动。在主线程上调用播放器的方法。

没有显示视频的窗口可见时（`Context.WindowHidden`：最小化、在另一个桌面上、被遮住），视频也保持不动，有窗口再次显示它时从停下的地方继续；带声音的系统视频在看不见时继续播放，和浏览器中一样，而静音的、只有画面的视频则保持不动。桌面要求减少动效时（`ReduceMotion`），解码器的视频显示第一帧，系统的静音视频保持不动；不再要求时，它们重新播放。一个播放器可以显示在多个窗口中：可见的那个窗口推动它前进，那个窗口关闭或变得不可见时，由另一个窗口接管。

播放器报告的状态由信号支撑，因此绑定和 effect 会自动跟随变化，无需轮询：

- `IsPlaying() bool`：供绑定使用的响应式读取方法（在处理器中用 `Playing()` 读取而不追踪）。
- `Ended() bool`：视频是否已播放到结尾（显示最后一帧；`Play` 从头重新开始）。
- `Ready() bool` 和 `Size() (w, h int)`：第一幅画面到达后为 `true`（`NewVideoPlayer` 立即解码第一帧；系统视频在后台加载）。
- `Buffering() bool`：流在等待数据时为 true。
- `Err() error`：在结尾之前使播放停止的原因。
- `Duration() time.Duration`：视频时长（直播流或没有 `Duration()` 方法的解码器为 0）。
- `Position() time.Duration`：当前播放位置，每四分之一秒更新一次绑定。

用 `Play()`、`Pause()`、`Seek(d)`、`SetLoop(bool)` / `Loop()`、`SetRate(r)` / `Rate()`、`SetVolume(v)` / `Volume()`、`SetMuted(bool)` / `Muted()` 和 `Close()`（停止播放和声音）控制播放：

```go
seek := ui.NewSignal(0.0)

ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
	ui.Button(func() string {
		if p.IsPlaying() {
			return "Pause"
		}
		return "Play"
	}).OnClick(func() {
		if p.Playing() {
			p.Pause()
		} else {
			p.Play()
		}
	})

	// Keep the slider synced with playback and seek when dragged.
	ui.Effect(func() { seek.Set(p.Position().Seconds()) })
	ui.Effect(func() {
		if v := seek.Get(); ui.Untrack(func() bool { return math.Abs(v-p.Position().Seconds()) > 0.3 }) {
			p.Seek(time.Duration(v * float64(time.Second)))
		}
	})
	ui.Dynamic(func() {
		ui.Slider(seek, 0, max(p.Duration().Seconds(), 0.001)).
			Label("Position").
			Style(s.Grow(1))
	})
})
```

## 播放

每一帧到期时，只重绘显示该视频的元素：不运行绑定，也不重新布局。

解码器播放器在自己的 goroutine 中提前解码几帧，复用 RGBA 缓冲区，并在每帧到期时通过 `Bitmap.Update` 发布它。解码跟不上时，它跳到最新到期的帧，以跟上时钟。`Preferences.ReduceMotion` 生效时，解码器的视频停在第一帧。

系统视频按其声音播放的时钟运行，把每幅到期的画面直接交给渲染器，因此在 120 Hz 显示器上，24 fps 的片段每秒只绘制 24 帧。

## 解码器

`ui.NewGIFDecoder` 用 Go 解码动画 GIF，显示效果与浏览器相同（遵循处置方法，并把 10 ms 及以下的帧延迟调整为 100 ms），按 `SetLoop` 循环。

`ui.NewAPNGDecoder` 以同样的方式解码动画 PNG，帧在播放之前保持压缩状态。非动画的 PNG 作为单帧视频播放。

要支持其他格式，实现 `ui.VideoDecoder`：`Next` 返回下一个 `ui.VideoFrame`（最后一帧之后返回 `io.EOF`），`Rewind` 重置到第一帧之前。播放器会复制每个 `Image`，因此解码器可以复用同一个缓冲区；播放器每次只从一个 goroutine 调用解码器：

```go
type frames struct {
	pics []*image.RGBA
	next int
}

func (f *frames) Next() (ui.VideoFrame, error) {
	if f.next == len(f.pics) {
		return ui.VideoFrame{}, io.EOF
	}
	f.next++
	return ui.VideoFrame{Image: f.pics[f.next-1], Duration: time.Second / 30}, nil
}

func (f *frames) Rewind() error { f.next = 0; return nil }
```

同时实现了 `Duration() time.Duration` 的解码器，通过 `VideoPlayer.Duration` 报告时长。实现 `ui.VideoSeeker`（`Seek(d time.Duration) (time.Duration, error)`）可以让 `VideoPlayer.Seek` 直接跳转，而不必从头解码。

## 系统视频

`ui/video` 包使用系统的媒体框架播放。不导入它的应用不会链接其中任何代码。

| 系统   | 框架                                                     | 画面交给渲染器的形式                                                                                         |
| -------- | ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| macOS    | AVFoundation（`AVPlayer`），用 VideoToolbox 解码          | 由 IOSurface 支撑的 NV12 `CVPixelBuffer`，Metal 把它们包装为纹理：无复制                                  |
| Windows  | Media Foundation（`IMFMediaEngine`），用 DXVA 解码        | 引擎在自己的 Direct3D 设备上转换成的 BGRA 纹理，与窗口的设备共享：在 GPU 上复制一次   |
| Linux    | GStreamer 1.x（`playbin`），安装了 VA-API 时用它解码 | NV12 平面，每像素 1.5 字节，OpenGL 按原样上传，由着色器转换                               |
| 浏览器 | video 元素                                             | 元素本身，WebGL 从 GPU 到 GPU 上传                                                                            |

`video.Open` 打开文件，`video.OpenURL` 打开 `file:`、`http:` 或 `https:` URL 或 HLS 播放列表，`video.OpenData` 打开内存中的字节，无需写入临时文件。`video.ErrUnsupported` 表示系统没有视频框架（如 Linux 上没有 GStreamer 及其基础插件），让应用可以回退到 GIF。

能播放哪些格式取决于系统：MP4 中的 H.264 和 AAC 在所有平台上都能播放。Linux 需要 `gstreamer1.0-plugins-base`，H.264 还需要 `gstreamer1.0-libav`（或其他 H.264 解码器），MPEG-TS、MPEG-PS、HLS 和 AV1 需要 `gstreamer1.0-plugins-bad`；缺少解码器时通过 `Err()` 报告错误。在 Linux 上，非 HLS 的 HTTP 视频会在用户的缓存目录中缓冲最多 32 MB 以便跳转，关闭时清理。这个包在自己的 manifest 里声明它需要的 Linux 包，因此导入它的应用，其包依赖 base 和 good 插件，并推荐其余的。

| 容器：视频                    | macOS                    | iOS（模拟器） | Windows                                 | Linux                                      |
| ----------------------------------- | ------------------------ | --------------- | --------------------------------------- | ------------------------------------------ |
| MP4、M4V、3GP、MOV：H.264           | 可播放                    | 可播放           | 可播放                                   | 可播放                                      |
| 分片 MP4：H.264               | 可播放                    | 可播放           | 可播放                                   | 可播放                                      |
| MP4：HEVC                           | 可播放                    | 可播放           | 需要其扩展                      | 可播放                                      |
| MP4：VP9                            | 否                       | 否              | 需要其扩展；跳转不准          | 可播放                                      |
| 分片 MP4：AV1                 | Apple M3 及更新机型       | 否              | 需要其扩展                      | 可播放                                      |
| Matroska：H.264                     | 否                       | 否              | 可播放                                   | 可播放                                      |
| Matroska：HEVC                      | 否                       | 否              | 需要其扩展                      | 可播放                                      |
| WebM：VP9，带 Opus                | 否                       | 否              | 需要其扩展；VP9 跳转不准    | 可播放                                      |
| WebM：AV1，带 Opus                | 否                       | 否              | 需要其扩展                      | 可播放                                      |
| MPEG-TS、M2TS：H.264                | 可播放                    | 否              | 可播放；跳转不准                       | 可播放；跳转不准                          |
| MPEG-TS：HEVC                       | 否                       | 否              | 需要其扩展；跳转不准          | 可播放；跳转不准                          |
| MPEG-PS：MPEG-2                     | 可播放                    | 否              | Windows 11；跳转不准                  | 可播放；跳转不准                          |
| AVI：MJPEG                          | macOS 27                 | 可播放           | 可播放                                   | 可播放                                      |
| HLS：分片 MP4 或 MPEG-TS      | 可播放                    | 可播放           | 可播放                                   | 可播放                                      |

Windows on Arm 的 MPEG-4 读取器会忽略编辑列表，因此带 B 帧的 H.264 可能比音频落后几帧；需要精确同步时，编码时不使用 B 帧（`-x264-params bframes=0`）。在 macOS 上，带 `sdtp` box 的 AV1 MP4 文件在 `Seek` 之后可能一直空白到下一个关键帧；需要跳转时使用分片 MP4（`-movflags +frag_keyframe+empty_moov+default_base_moof`）。在浏览器中，带声音的视频在用户与页面交互之前可能以静音开始。

## 画中画

在 iOS 上，系统视频可以进入画中画，即 iOS 显示在其他应用之上的小窗口。

```go
p.SetPictureInPictureAutomatically(true). // 应用转到后台时
	OnPictureInPictureRestore(func() {
		app.showPlayer() // 视频回来之前，重新显示播放器
	})

ui.Button("画中画").OnClick(p.TogglePictureInPicture)
ui.Text(func() string {
	if p.IsPictureInPictureActive().Get() {
		return "正在画中画中播放"
	}
	return ""
})
```

`TogglePictureInPicture` 把 `Video` 显示的视频放进画中画，或者放回应用。`SetPictureInPictureAutomatically` 让 iOS 在视频播放时、应用转到后台的那一刻启动画中画。这个时机由 iOS 决定，应用自己的后台处理函数运行得太晚，无法启动它。`IsPictureInPictureActive` 在绑定中报告这个状态，不论是应用、iOS 还是用户改变了它。

iOS 自己播放或暂停视频时，`Playing` 和 `IsPlaying` 会随之变化，比如按了画中画窗口上的按钮、来电，或者耳机断开。系统的播放按钮按播放器的 `Rate` 播放。用户点击把视频带回应用的按钮时，`OnPictureInPictureRestore` 运行，等下一帧显示出视频后，iOS 才把视频移回去。静音视频在画中画中会在应用转到后台后继续播放。

画中画从 `Video` 显示视频的位置开始，也回到那里。

应用需要 `audio` 后台模式，在 `mygo.json` 的 `ios.backgroundModes` 中设置。MyGo 准备画中画时把音频会话类别设为 `playback`。

在其他系统上，这些方法什么也不做。页面有自己的画中画，即 `Page.TogglePictureInPicture`。Android 把整个 activity 放进画中画，而不是单个播放器。

## 系统的播放器

`NativePlayer` 返回播放视频的系统媒体框架对象，用于 MyGo 没有封装的功能。例如，应用可以把它交给 AVKit 的 AirPlay 选择器（`AVRoutePickerView.player`），将视频发送到电视。

| 系统 | `NativePlayer` 返回 | 要保留它，调用 |
| --- | --- | --- |
| macOS 和 iOS | `AVPlayer` | `retain` |
| Windows | `IMFMediaEngine` | `AddRef` |
| Linux | GStreamer 的 `playbin`（`GstElement`） | `gst_object_ref` |

在浏览器中、对于解码器的视频，以及播放器关闭之后，它返回 0。该对象是借用的：`Close` 会释放它。可以用它切换输出和观察视频，但播放、暂停和跳转请使用 `VideoPlayer`，它保存着自己的状态。请在主线程上调用。

## 辅助功能

和图像一样，视频被当作装饰，辅助技术会忽略它们，除非用 `Label` 为它们命名。
