package ui

import (
	"time"

	"github.com/egoist/mygo/internal/videobridge"
)

// A VideoEngine plays one video for a VideoPlayer: package ui/video's
// Open is one, and a plugin's player of a format MyGo does not ship is
// another (libmpv, FFmpeg), which then shows through Video with all a
// system video's behavior: it starts paused until a Video shows it, holds
// still out of sight or under less motion, wakes the window as each
// picture comes due, and runs in a Tester.
//
// Its methods are called on the main thread, one at a time, except Close,
// which may be called from any goroutine once nothing else is. Once
// public, the 15 methods are fixed: new capabilities come as optional
// interfaces the player type-asserts, such as tracks to choose from or a
// sound clock to report to. Sound stays the engine's own business.
//
// Implement VideoEngine for a player that keeps its own clock and sound
// and hands each picture where its decoder left it, on the GPU or in
// planes; implement VideoDecoder for frames of premultiplied RGBA on the
// CPU, which ui times. docs/ui/video.md ("Engines") has the contract all
// of its methods follow.
type VideoEngine interface {
	// SetWake gives the function the engine calls, from any goroutine,
	// when the window showing the video should build a frame: the first
	// picture came, the state changed, a seek landed. The first picture
	// needs its wake even where Frame is what takes it, as Loading to
	// Ready: only a frame of the window calls Frame, and none may come
	// otherwise (#1830). A change Frame itself makes needs none: the
	// player reads the state again after it. It may be called before the
	// engine is ready and again later; a nil func stops it.
	SetWake(wake func())
	// Frame returns the picture due at t, a time of the monotonic clock
	// at which the frame being built shows, and whether it is another
	// picture than the last Frame returned; ok is false while there is
	// none yet. The picture stays valid until Frame returns another, or
	// the engine closes.
	Frame(t time.Time) (f VideoPicture, changed, ok bool)
	// Interval is how long a picture shows at the video's nominal rate at
	// rate 1, for the window to ask for its next frame as each comes due;
	// 0 for an engine that wakes the window as each picture comes due.
	Interval() time.Duration
	// State reports how loading and playing go, and the error that
	// stopped the video, if any.
	State() (VideoState, error)
	// Size is the size of the pictures in pixels, 0×0 until known.
	Size() (w, h int)
	Duration() time.Duration // 0 until known, or for a live stream
	Position() time.Duration
	Play()
	Pause()
	Seek(time.Duration)
	SetLoop(bool)
	SetRate(float64)
	SetVolume(float64)
	SetMuted(bool)
	Close() error
}

// A VideoState is how a video engine is loading and playing.
type VideoState uint8

const (
	// VideoLoading is before the video's first picture and size are
	// known.
	VideoLoading VideoState = iota
	// VideoReady is playing or paused with pictures to show.
	VideoReady
	// VideoBuffering waits for data that a stream is still downloading.
	VideoBuffering
	// VideoEnded is past the end of a video that does not loop.
	VideoEnded
	// VideoFailed is a video that stopped with an error.
	VideoFailed
)

// A VideoPicture is a frame of video where its engine left it, for a
// VideoPlayer to show: package ui/video makes them (PictureNV12,
// PictureBGRA, and the platform's PicturePixelBuffer and PictureD3D11),
// and a VideoEngine returns one from Frame. Its memory is the engine's,
// as VideoEngine's contract says.
type VideoPicture struct {
	p *videobridge.Picture
}

// init gives package ui/video the function that makes a VideoPicture of
// a frame it has decoded.
func init() {
	videobridge.Box = func(p *videobridge.Picture) any { return VideoPicture{p} }
}

// picture is the frame pic shows, nil for none.
func (pic VideoPicture) picture() *videobridge.Picture { return pic.p }

// videoNativePlayer is what a VideoEngine plays with an object of the
// system's media framework: the AVPlayer on Apple's systems, the
// IMFMediaEngine on Windows, the playbin on Linux. The engine owns it and
// releases it in Close.
type videoNativePlayer interface {
	NativePlayer() uintptr
}

// videoFollower is a VideoEngine whose player the system plays and pauses
// too: picture in picture's buttons, a call, headphones that disconnect.
type videoFollower interface {
	// Followed reports whether it plays, and whether the system played
	// or paused it since the last call.
	Followed() (playing, changed bool)
}
