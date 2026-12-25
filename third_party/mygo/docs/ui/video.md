# Video

<!-- preview video 240 -->

`ui.Video` shows a video that plays: a trailer with sound and controls, a
clip looping behind the content, as a launcher's library or a music
player's hero shows one, or a preview in a grid. It takes a
`*ui.VideoPlayer` and returns an `*ui.ImageElement`, laid out, fitted and
rounded as an [Image](image.md) is.

A player comes from one of two places:

- [`ui/video`](#system-video) opens video files and streams (MP4 and MOV
  with H.264 and AAC everywhere, more where the system has the codecs, HLS
  streams on macOS, Windows and browsers) with the system's own media
  framework, which decodes them in hardware and plays their sound. Its
  pictures reach the window's renderer where the decoder left them, on the
  GPU.
- A decoder in Go: `ui.NewGIFDecoder` and `ui.NewAPNGDecoder` play animated
  GIFs and PNGs on every system, without sound, as backgrounds that should
  never depend on the system; a `ui.VideoDecoder` of your own plays another
  format.
- An engine of your own: `ui.NewEngineVideoPlayer` takes a
  `ui.VideoEngine`, a player that decodes, plays its sound and keeps its
  clock itself, as a plugin's libmpv or FFmpeg player does (see
  [Engines](#engines)).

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

The [video example](../../examples/video) plays a GIF behind a window's
content and a trailer with controls over it.

## Players

Make players once, outside the view, as bitmaps. A new player starts
playing as soon as a `ui.Video` shows it, and holds still while none
does; a system's video with sound plays on, unseen, once the view no
longer shows it, as its sound goes on, and a muted one holds still. Call a player's methods on the main thread.

A video also holds still while no window showing it is in sight
(`Context.WindowHidden`: minimized, on another desktop, covered), and goes
on from where it stood as one shows again; a system's video with sound
plays on unseen, as a browser's does, and a muted one, a picture only,
holds still. While the desktop asks for less motion (`ReduceMotion`), a
decoder's video shows its first frame and a system's muted one holds
still; they play again as it no longer asks. One player can show in
several windows: one in sight moves it on, and another takes over as
that one closes or goes out of sight.

What a player reports is backed by signals, so bindings and effects
follow changes automatically without polling:

- `IsPlaying() bool` — reactive reader for bindings (use `Playing()` in
  handlers to read without tracking).
- `Ended() bool` — whether the video reached its end (shows its last
  frame; `Play` restarts from the beginning).
- `Ready() bool` and `Size() (w, h int)` — `true` once the first picture
  arrives (`NewVideoPlayer` decodes the first frame immediately; system
  videos load in the background).
- `Buffering() bool` — true while a stream waits for data.
- `Err() error` — what stopped playback before the end.
- `Duration() time.Duration` — video length (0 for live streams or
  decoders without a `Duration()` method).
- `Position() time.Duration` — current playback position, updating
  bindings by quarter seconds.

Control playback with `Play()`, `Pause()`, `Seek(d)`, `SetLoop(bool)` /
`Loop()`, `SetRate(r)` / `Rate()`, `SetVolume(v)` / `Volume()`,
`SetMuted(bool)` / `Muted()`, and `Close()` (stops playback and sound):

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

## Playing

Each frame that comes due repaints only the elements showing the video:
no binding runs and nothing lays out.

A decoder player decodes a few frames ahead on a goroutine of its own,
reusing RGBA buffers, and publishes each frame as it comes due through
`Bitmap.Update`. If decoding falls behind, it skips to the latest due
frame to stay on clock. When `Preferences.ReduceMotion` is active, a
decoder's video stands still at its first frame.

A system video keeps the clock its sound plays by, handing each due
picture directly to the renderer so a 24 fps clip on a 120 Hz display
only draws 24 frames per second.

## Decoders

`ui.NewGIFDecoder` decodes animated GIFs in Go as browsers show them
(honoring disposal methods and clamping frame delays of 10 ms or less to
100 ms), looping according to `SetLoop`.

`ui.NewAPNGDecoder` decodes animated PNGs the same way, keeping frames
compressed until played. A non-animated PNG plays as a single-frame
video.

Implement `ui.VideoDecoder` for any other format: `Next` returns the next
`ui.VideoFrame` (or `io.EOF` after the last), and `Rewind` resets to
before the first frame. The player copies each `Image`, so a decoder may
reuse the same buffer, and calls the decoder from one goroutine at a
time:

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

A decoder that also implements `Duration() time.Duration` reports its
length through `VideoPlayer.Duration`. Implementing `ui.VideoSeeker`
(`Seek(d time.Duration) (time.Duration, error)`) lets `VideoPlayer.Seek`
jump directly instead of decoding from the start.

## System video

Package `ui/video` plays with the system's media framework. Apps that do
not import it link none of it.

| System   | Framework                                                     | Pictures reach the renderer as                                                                                         |
| -------- | ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| macOS    | AVFoundation (`AVPlayer`), decoding with VideoToolbox          | `CVPixelBuffer`s in NV12 backed by IOSurfaces, which Metal wraps as textures: no copy                                  |
| Windows  | Media Foundation (`IMFMediaEngine`), decoding with DXVA        | textures in BGRA the engine converts into on its own Direct3D device and shares with the window's: a copy on the GPU   |
| Linux    | GStreamer 1.x (`playbin`), decoding with VA-API where installed | DMA-BUFs in NV12 from a decoder on the GPU (GStreamer 1.24 and later), which Vulkan imports: no copy; otherwise NV12 planes, 1.5 bytes a pixel, which the renderer uploads as they are and the shader converts |
| Browsers | the video element                                             | the element, which WebGL uploads GPU to GPU                                                                            |

`video.Open` opens a file, `video.OpenURL` a `file:`, `http:` or `https:`
URL or an HLS playlist, and `video.OpenData` bytes in memory without
writing a temporary file. `video.ErrUnsupported` reports a system without
a video framework (such as Linux without GStreamer and its base plugins),
allowing an app to fall back to a GIF.

What formats play depends on the system: H.264 and AAC in MP4 play
everywhere. Linux requires `gstreamer1.0-plugins-base`, plus
`gstreamer1.0-libav` (or another H.264 decoder) for H.264, and
`gstreamer1.0-plugins-bad` for MPEG-TS, MPEG-PS, HLS and AV1; missing
decoders report an error through `Err()`. On Linux, non-HLS HTTP videos
buffer up to 32 MB in the user's cache directory for seeking, cleaned up
on close. The package names the Linux packages it needs in its manifest, so the
packages of an app that imports it depend on the base and good plugins and
recommend the rest.

| Container: video                    | macOS                    | iOS (simulator) | Windows                                 | Linux                                      |
| ----------------------------------- | ------------------------ | --------------- | --------------------------------------- | ------------------------------------------ |
| MP4, M4V, 3GP, MOV: H.264           | plays                    | plays           | plays                                   | plays                                      |
| Fragmented MP4: H.264               | plays                    | plays           | plays                                   | plays                                      |
| MP4: HEVC                           | plays                    | plays           | with its extension                      | plays                                      |
| MP4: VP9                            | no                       | no              | with its extension; seeks miss          | plays                                      |
| Fragmented MP4: AV1                 | Apple M3 and later       | no              | with its extension                      | plays                                      |
| Matroska: H.264                     | no                       | no              | plays                                   | plays                                      |
| Matroska: HEVC                      | no                       | no              | with its extension                      | plays                                      |
| WebM: VP9, with Opus                | no                       | no              | with its extension; VP9's seeks miss    | plays                                      |
| WebM: AV1, with Opus                | no                       | no              | with its extension                      | plays                                      |
| MPEG-TS, M2TS: H.264                | plays                    | no              | plays; seeks miss                       | plays; seeks miss                          |
| MPEG-TS: HEVC                       | no                       | no              | with its extension; seeks miss          | plays; seeks miss                          |
| MPEG-PS: MPEG-2                     | plays                    | no              | Windows 11; seeks miss                  | plays; seeks miss                          |
| AVI: MJPEG                          | macOS 27                 | plays           | plays                                   | plays                                      |
| HLS: fragmented MP4 or MPEG-TS      | plays                    | plays           | plays                                   | plays                                      |

Windows on Arm's MPEG-4 reader ignores edit lists, so H.264 with B-frames
can lag behind audio by a few frames; encode without B-frames
(`-x264-params bframes=0`) when exact sync matters. On macOS, AV1 MP4
files with an `sdtp` box can blank until the next keyframe after `Seek`;
use fragmented MP4 (`-movflags +frag_keyframe+empty_moov+default_base_moof`)
when seeking matters. In browsers, videos with sound may start muted
until the user interacts with the page.

## Picture in picture

On iOS, a system video can move into picture in picture, the small window
that iOS shows over other apps.

```go
p.SetPictureInPictureAutomatically(true). // as the app goes to the background
	OnPictureInPictureRestore(func() {
		app.showPlayer() // show the player again before the video comes back
	})

ui.Button("Picture in picture").OnClick(p.TogglePictureInPicture)
ui.Text(func() string {
	if p.IsPictureInPictureActive().Get() {
		return "Playing in picture in picture"
	}
	return ""
})
```

`TogglePictureInPicture` moves a video that a `Video` shows into picture
in picture, or back into the app. `SetPictureInPictureAutomatically` has
iOS start picture in picture when the app goes to the background while the
video plays. iOS picks that moment, and the app's own background handler
runs too late to start it. `IsPictureInPictureActive` reports the state in
a binding, whether the app, iOS or the user changed it.

When iOS plays or pauses the video itself, `Playing` and `IsPlaying`
follow it. That happens with the buttons of the picture in picture window,
a phone call, or headphones that disconnect. The system's play button
plays at the player's `Rate`. `OnPictureInPictureRestore` runs when the user taps
the button that returns the video to the app. iOS moves the video back
once the next frame shows it. A muted video keeps playing in picture in
picture while the app is in the background.

Picture in picture starts from where the `Video` shows the video, and
returns there.

The app needs the `audio` background mode, set with `ios.backgroundModes`
in `mygo.json`. MyGo sets the audio session category to `playback` when it
prepares picture in picture.

On other systems these methods do nothing. Pages have their own picture in
picture, `Page.TogglePictureInPicture`. Android puts a whole activity into
picture in picture, not a single player.

## The system's player

`NativePlayer` returns the object of the system's media framework that
plays the video, for what MyGo does not wrap. An app can give it to
AVKit's AirPlay picker (`AVRoutePickerView.player`), for example, to send
the video to a TV.

| System        | `NativePlayer` returns               | To keep it, call |
| ------------- | ------------------------------------ | ---------------- |
| macOS and iOS | the `AVPlayer`                       | `retain`         |
| Windows       | the `IMFMediaEngine`                 | `AddRef`         |
| Linux         | GStreamer's `playbin` (`GstElement`) | `gst_object_ref` |

It returns 0 in browsers, for a decoder's video, and once the player is
closed. The object is borrowed: `Close` releases it. Route and observe the
video with it, but play, pause and seek with the `VideoPlayer`, which
keeps its own state. Call it on the main thread.

## Engines

`ui.VideoPlayer` shows the pictures of a `ui.VideoEngine`: a player that
decodes, plays the sound and keeps the clock, and hands each picture where
its decoder left it, on the GPU or in planes. Package `ui/video` makes the
system's engines; a plugin's own player of a format MyGo does not ship
implements one, and then shows through `ui.Video` with all a system
video's behavior: it starts paused until a `Video` shows it, holds still
out of sight or while the desktop asks for less motion, wakes the window as
each picture comes due, and runs in a `Tester`.

Implement `ui.VideoEngine` for a player that keeps its own clock and sound
and hands pictures where its decoder left them. Implement `ui.VideoDecoder`
for frames of premultiplied RGBA on the CPU, timed by `ui`, as a GIF's or a
pure-Go decoder's: they have no sound of their own.

```go
type mpvPlayer struct {
	// The libmpv handle, its wake function, and the picture of the frame
	// it returns last.
}

var _ ui.VideoEngine = (*mpvPlayer)(nil)

// In the view:
ui.Video(ui.NewEngineVideoPlayer(&mpvPlayer{})).Fit(ui.Contain)
```

The methods run on the main thread, one at a time, except `Close`, which
may run from any goroutine once nothing else is:

- **Paused until shown.** An engine starts paused, and the player calls
  `Play` only once a `Video` shows it, unless the app paused it. It calls
  `Pause` again while a muted video is out of sight or less motion holds it
  still, and `Play` when that ends. An engine does not play by itself.
- **Wake.** `SetWake`'s function may be called from any goroutine when the
  window should build a frame: the first picture came, the state changed, a
  seek landed. The first picture needs its wake even where `Frame` is what
  takes it, since only a frame of the window calls `Frame` (#1830). A
  change `Frame` itself makes needs none: the player reads the state again
  after it. A nil function stops it.
- **Frame.** Its time is when the frame being built shows, on the monotonic
  clock. Return the picture due then, `changed` true only for another
  picture than last time (the renderers' partial redraws leave an unchanged
  one alone), and `ok` false until there is a first picture.
- **Interval.** How long a picture shows at the video's nominal rate at rate
  1, for the window to ask for the next one; 0 for an engine that wakes the
  window as each picture comes due.
- **State.** `ui.VideoLoading` until the first picture and the size are
  known, then `ui.VideoReady`; `ui.VideoBuffering` while a stream waits for
  data; `ui.VideoEnded` past the end unless looping. `ui.VideoFailed` stays
  failed, with its error, and `Play` and `SetRate` do not restart it.
- **Size and Duration.** The size is 0×0 until known. The duration is 0
  until known, and for a live stream.

### Pictures

Package `ui/video` makes the pictures an engine returns, and each comes
with the CPU path a `Bitmap` asks for: premultiplied RGBA for the CPU
renderer, a GPU renderer that lost its textures, the smaller levels of a
scaled-down bitmap, and captures.

| Constructor | Platform | |
| --- | --- | --- |
| `PictureNV12(y, uv []byte, yStride, uvStride, w, h int, m ui.YUVMatrix)` | any | planes in memory, as GStreamer and hardware decoders leave them |
| `PictureBGRA(pix []byte, stride, w, h int)` | any | BGRA in memory, as a decoder on the CPU gives them |
| `PicturePixelBuffer(buf uintptr)` | macOS, iOS | a `CVPixelBuffer` in NV12 or BGRA on an IOSurface, which Metal draws without a copy |
| `PictureD3D11(t *SharedTexture, w, h int, rgba func(dst []byte) []byte)` | Windows | a texture in BGRA that its producer shares with the window's Direct3D 11 renderer, by `ShareTexture(handle)` |

Who keeps each picture's memory alive:

- **Slices in memory** are borrowed. The engine keeps them alive and
  unchanged from the `Frame` call that returns the picture until `Frame`
  returns another, or the engine closes, as converting them to RGBA may run
  at any moment then, on the main thread: decode the next picture into
  other memory, as GStreamer's engine does with its ring.
- **A `CVPixelBuffer` is retained**, so the engine may release its own
  reference right away. The picture's is released once no renderer draws
  the surface any more.
- **A shared texture is borrowed for the engine's life.** `ShareTexture`
  gives it an id unique among all the textures the app's producers ever
  share, which renderers open it once by, since a handle's number may name
  another texture once closed. The texture and its handle stay valid until
  the engine closes. The engine holds the keyed mutex on key 0 only while it
  writes a picture, never across a decode: the renderer waits at most 100 ms
  for it and gives up on the picture for that frame.

`PicturePixelBuffer` binds CoreVideo alone, not AVFoundation, and
`PictureD3D11` reads the texture back through the function its caller
gives, since only the producer's device reads it: with nil the picture
shows on the GPU alone, and the CPU renderer, captures and smaller levels
get no pixels.

### Adding to it later

Once public, the 15 methods are fixed: a new one would break every engine a
plugin implements. New capabilities come as optional interfaces the player
type-asserts, such as tracks to choose from or a sound clock to report to.
Sound stays the engine's own business until then.

## Reading frames

`video.NewReader` decodes a file's pictures at the times asked for,
rather than playing them: an editor exporting an edit frame by frame, a
filmstrip of thumbnails, a still of one frame. It decodes with the
system's framework, in hardware where it can, and hands each picture over
in memory as a `ui.YUVImage`, upright as players show it, for
`Bitmap.UpdateYUV` to show or an encoder to take:

```go
r, err := video.NewReader("clip.mov", video.ReaderOptions{MaxWidth: 320}) // thumbnails
if err != nil {
	return err
}
defer r.Close()
for t := time.Duration(0); t < r.Duration(); t += time.Second {
	img, start, err := r.Frame(t) // the picture showing at t, and when it starts
	if err != nil {
		return err
	}
	thumbs = append(thumbs, img)
	_ = start
}
```

Frames asked for in order decode one after another; a time before the
last, or more than a second after it, decodes again from the keyframe
before it. `MaxWidth` and `MaxHeight` scale pictures down to fit,
keeping their aspect; `Size`, `Duration` and `FrameRate` describe what
the reader gives. Asking again for a time within the picture returned
last returns that picture; any other is new, its planes the caller's.
Use a reader from one goroutine at a time, off the main thread.

Pictures across a whole file, as a filmstrip wants, come many times
faster from `Keyframes`, which decodes the keyframes alone, in order,
rather than each picture from the keyframe before it:

```go
err := r.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
	thumbs = append(thumbs, img) // the keyframe showing from at
	return true                  // false stops
})
```

A 1080p AV1 video of 4½ minutes gives its 51 keyframes in about 0.3 s on
an M-series Mac, where `Frame` every 3 s takes 6 s. On macOS and iOS the
samples are read as stored and VideoToolbox decodes the keyframes; on
Windows and Linux, `Keyframes` gives `Frame`'s pictures every
`KeyframeSpacing` (2 s) instead.

`ReaderOptions{Software: true}` decodes on the CPU rather than the GPU,
for pictures that must come out right more than fast, such as thumbnails
kept for later, or to read a file again after hardware decoding failed:
some GPUs under heavy load give corrupt pictures without an error. It
takes effect on Windows (no Direct3D device, no hardware transforms) and
Linux (software decoders only, GStreamer 1.18 and later); AVFoundation
chooses its decoder itself, so on macOS and iOS it changes nothing.

On Windows each reader decodes in hardware on its own Direct3D 11 device.
If the GPU is reset or removed while a picture decodes (as Windows does
to a GPU that stops responding), `Frame` and `Keyframes` return an error
wrapping `ErrDeviceLost` rather than a picture that may be noise; the next
`Frame` decodes on a new device. Reading again with `Software` set avoids
the GPU altogether.

Readers decode with the system's framework, as players do, and read the
formats its players play: AVFoundation's `AVAssetReader` on macOS and
iOS, Media Foundation's Source Reader on Windows, and GStreamer on Linux
(`gstreamer1.0-plugins-base`, and a decoder such as
`gstreamer1.0-libav`'s for H.264). Elsewhere `NewReader` returns an error
wrapping `ErrUnsupported`.

## Accessibility

Videos are decorations ignored by assistive technology unless `Label`
names them, as images are.
