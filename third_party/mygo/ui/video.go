package ui

import (
	"errors"
	"image"
	"image/draw"
	"io"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
)

// A VideoDecoder decodes a video's frames one after another, for a
// VideoPlayer to show. NewGIFDecoder and NewAPNGDecoder return one for
// animated GIFs and PNGs; implement one for another format. A player calls
// it from one goroutine at a time. A decoder that also has a method
// Duration() time.Duration reports the video's length through the
// player's Duration.
type VideoDecoder interface {
	// Next decodes the next frame, with io.EOF after the last.
	Next() (VideoFrame, error)
	// Rewind goes back to before the first frame, for the video to play
	// again.
	Rewind() error
}

// A VideoSeeker is a VideoDecoder that goes to any time of its video at
// once, rather than decoding every frame before it: a player seeking
// takes it, where it would decode the frames from the start.
type VideoSeeker interface {
	VideoDecoder
	// Seek goes to the frame showing at d from the start, or the last
	// one when d is past the end, which Next decodes next, and returns
	// when that frame starts.
	Seek(d time.Duration) (time.Duration, error)
}

// A VideoFrame is a picture of a video and how long it shows.
type VideoFrame struct {
	// Image is the picture, of any image type: the player converts it as
	// Bitmap.Update does, and copies it, so the decoder may draw the next
	// frame into it.
	Image image.Image
	// Duration is how long the frame shows; a frame of none shows for
	// 100 ms, as browsers show GIFs'.
	Duration time.Duration
}

// videoAhead is the frames a player keeps ready, ahead of its playhead.
const videoAhead = 2

// videoStalled is how late past the frame a player asked for the window
// may move it on, as one waiting for the display, before the player takes
// the window for stopped meanwhile (App Nap, the machine asleep) and
// counts the time only up to that frame.
const videoStalled = 100 * time.Millisecond

// A VideoPlayer plays a video, for Video to show. NewVideoPlayer makes one
// of a VideoDecoder's frames, which MyGo decodes in Go; package ui/video
// opens files and streams with the system's own media framework, which
// decodes them on the GPU and plays their sound.
//
// Each frame of the video that comes due paints the elements showing it
// again, and nothing else of the window: no binding runs and nothing lays
// out. A decoder's frames decode on a goroutine of their own a few ahead
// (a composition's with no window, as in a Tester, one at a time as each
// comes due, as its frames use the signals' graph);
// a system's stay where its decoder left them, on the GPU, and the
// window's renderer draws them from there.
//
// A new player plays as soon as a Video shows it, and holds still while
// none does. What it reports (Playing, Ready, Position…) are signals,
// which bindings follow. Call its methods on the main thread.
type VideoPlayer struct {
	bmp *Bitmap
	// e is the window that moves the video on, one of in, the windows of
	// the elements showing it, once for each.
	e     *engine
	in    []*engine
	timer func()
	// status is what the player reports, and pos where it is, in quarter
	// seconds, for bindings to follow.
	status *Signal[videoStatus]
	pos    *Signal[time.Duration]
	rate   float64
	volume float64
	muted  bool
	closed bool
	paused bool
	ended  bool
	err    error

	// eng, unless nil, plays the video with the system's framework; the
	// fields after it are a decoder's.
	eng        VideoEngine
	engCleanup runtime.Cleanup
	wakeMu     sync.Mutex
	wake       func()
	loop       bool
	held       bool
	// seen says a Video showed it, which lets it play.
	seen  bool
	ready bool
	state VideoState
	// seekUntil is till when a seek's picture may come, which a paused
	// engine may give with no wake: the player looks for it each frame
	// till then, as seeks back to back give more than one, and on till
	// seekLast while none came since the seek (sought), where decoding is
	// slow (Media Foundation on Windows on Arm steps and seeks again for
	// it).
	seekUntil, seekLast time.Time
	sought              bool

	dec *videoDecode
	// first is the first frame, kept for less motion and for playing
	// again; firstDur how long it shows. cur is the frame the playhead,
	// head, is in, which ends at end, curAt the time of the video it
	// starts at and curDur how long it shows; shows is the one the bitmap
	// shows. at is when the playhead last moved, due when the frame after
	// it was asked for, if it was.
	first    *image.RGBA
	firstDur time.Duration
	cur      *image.RGBA
	shows    *image.RGBA
	curAt    time.Duration
	curDur   time.Duration
	head     time.Duration
	end      time.Duration
	at       time.Time
	due      time.Time
	moving   bool
	frames   chan videoFrame
	done     chan struct{}
	stop     chan struct{}
	// ask, unless nil, has the goroutine decode its next frame: one at a
	// time, while the player waits for it, for a decoder using the
	// signals' graph where nothing else runs it to hand that work to
	// (graphAlone).
	ask    chan struct{}
	resume videoResume

	pip *videoPiP
	// views are the elements showing it.
	views []Element
}

// videoStatus is what a player reports.
type videoStatus struct {
	playing, ready, buffering, ended bool
	err                              error
	w, h                             int
	dur                              time.Duration
}

// videoResume is where a player's next run of decoding goes on.
type videoResume struct {
	// rewind goes on from the start: after the first frame, which the
	// player keeps, or from it too (first).
	rewind, first bool
	base          time.Duration
}

// videoDecode is what a player shares with the goroutine decoding ahead
// of it, which must not keep the player alive: a player dropped stops it.
type videoDecode struct {
	d VideoDecoder
	// graph tells that d's frames use the signals' graph, as a
	// composition's Recorder does.
	graph bool
	loop  atomic.Bool
	// free are frames shown or passed over, for the goroutine to decode
	// into again.
	free chan *image.RGBA
	// waiting tells that the playhead reached a frame not decoded yet:
	// sending it calls wake.
	waiting atomic.Bool
	mu      sync.Mutex
	wake    func()
	quit    chan struct{}
	halted  sync.Once
}

// videoFrame is a frame decoded ahead, starting at the time at of the
// video, or with no image the end of the video, with what ended it.
type videoFrame struct {
	img *image.RGBA
	at  time.Duration
	dur time.Duration
	err error
}

func newVideoPlayer(bmp *Bitmap) *VideoPlayer {
	return &VideoPlayer{
		bmp: bmp, rate: 1, volume: 1,
		status: reactive.NewSignalFunc(videoStatus{}, func(a, b videoStatus) bool { return a == b }).OwnedWrite(),
		pos:    reactive.NewSignal(time.Duration(0)).OwnedWrite(),
	}
}

// NewVideoPlayer returns a player of d's frames, playing. It decodes the
// first frame at once, which Video shows from its first frame, and which
// reports a video that does not decode. Closing the player closes d if d
// is an io.Closer.
func NewVideoPlayer(d VideoDecoder) (*VideoPlayer, error) {
	calls := graphCalls.Load()
	f, err := d.Next()
	graph := graphCalls.Load() != calls
	if err == io.EOF {
		err = errors.New("ui: a video of no frames")
	}
	if err != nil {
		return nil, err
	}
	first := videoRGBA(nil, f.Image)
	dec := &videoDecode{d: d, graph: graph, free: make(chan *image.RGBA, videoAhead+2), quit: make(chan struct{})}
	p := newVideoPlayer(NewBitmap(first))
	p.dec, p.first, p.firstDur = dec, first, videoDuration(f.Duration)
	p.cur, p.shows, p.end, p.curDur = first, first, p.firstDur, p.firstDur
	p.resume.base = p.firstDur
	p.ready = true
	runtime.AddCleanup(p, func(dec *videoDecode) { dec.halt() }, dec)
	p.publish()
	return p, nil
}

// NewEngineVideoPlayer returns a player of a video that e plays: package
// ui/video's Open makes the system's engines, and a plugin's own player
// of a format MyGo does not ship implements VideoEngine. The player holds
// the engine paused until a Video shows it, then plays it, unless paused,
// and pauses it again while it is out of sight or less motion holds it
// still.
func NewEngineVideoPlayer(e VideoEngine) *VideoPlayer {
	p := newVideoPlayer(&Bitmap{img: scene.NewImageRGBA(0, 0, nil)})
	p.eng, p.held = e, true
	w := weak.Make(p)
	e.SetWake(func() {
		if p := w.Value(); p != nil {
			p.wakeEngine()
		}
	})
	p.engCleanup = runtime.AddCleanup(p, func(e VideoEngine) { go e.Close() }, e)
	p.publish()
	return p
}

// wakeEngine has the window showing the video move it on: the engine
// calls it, from any goroutine, as a picture or a state comes.
func (p *VideoPlayer) wakeEngine() {
	if p.dec != nil {
		return
	}
	p.wakeFn()
}

// wakeFn calls the wake of the window showing the video, if one does.
func (p *VideoPlayer) wakeFn() {
	var wake func()
	if p.dec != nil {
		p.dec.mu.Lock()
		wake = p.dec.wake
		p.dec.mu.Unlock()
	} else {
		p.wakeMu.Lock()
		wake = p.wake
		p.wakeMu.Unlock()
	}
	if wake != nil {
		wake()
	}
}

// setWake sets what wakes the window showing the video, nil for none.
func (p *VideoPlayer) setWake(fn func()) {
	if p.dec != nil {
		p.dec.mu.Lock()
		p.dec.wake = fn
		p.dec.mu.Unlock()
		return
	}
	p.wakeMu.Lock()
	p.wake = fn
	p.wakeMu.Unlock()
}

// Video returns an element showing a player's video, as Image shows a
// bitmap, fitted as Fit says; size it with its Style:
//
//	ui.Video(app.trailer).Fit(ui.Contain).Style(s.Width(456), s.Height(256))
//
// The video plays while an element shows it, and holds still once none
// does, or while no window showing it is in sight (Context.WindowHidden),
// going on from where it stood; a system's video with sound, once shown,
// plays on unseen in either case, as a browser's does. While the desktop asks for less motion, a
// decoder's video, and a system's muted one, shows its first frame and
// does not play. Any window showing it moves it on: one in sight before
// one out of it, and another as one closes.
func Video(p *VideoPlayer) *ImageElement {
	c := cur()
	if p == nil {
		return Image((*Bitmap)(nil))
	}
	img := Image(p.bmp)
	if p.bmp.w == 0 {
		// Not loaded: its style sizes it.
		img.baseStyle()
	}
	e := c.e
	p.attach(e)
	p.views = append(p.views, img.Element)
	reactive.OnCleanup(func() {
		p.detach(e)
		if i := slices.Index(p.views, img.Element); i >= 0 {
			p.views = slices.Delete(p.views, i, i+1)
		}
	})
	hidden := c.WindowHidden()
	first := true
	Effect(func() {
		hidden.Get()
		if !first {
			// The window went out of sight or came back.
			p.drive(true)
		}
		first = false
	})
	return img
}

// attach has the window of an element showing the video move it on.
func (p *VideoPlayer) attach(e *engine) {
	p.in = append(p.in, e)
	vs := videosOf(e)
	if !slices.Contains(*vs, p) {
		*vs = append(*vs, p)
	}
	if e.reduceChanged == nil {
		e.reduceChanged = func() {
			for _, v := range *vs {
				if v.e == e {
					v.drive(true)
				}
			}
		}
	}
	p.drive(false)
}

// detach lets go of an element showing the video: once none does, it
// holds still.
func (p *VideoPlayer) detach(e *engine) {
	if i := slices.Index(p.in, e); i >= 0 {
		p.in = slices.Delete(p.in, i, i+1)
	}
	if !slices.Contains(p.in, e) {
		vs := videosOf(e)
		if i := slices.Index(*vs, p); i >= 0 {
			*vs = slices.Delete(*vs, i, i+1)
		}
	}
	p.drive(false)
}

// videosOf returns the players the elements of e's window show.
func videosOf(e *engine) *[]*VideoPlayer {
	vs, _ := e.videos.(*[]*VideoPlayer)
	if vs == nil {
		vs = new([]*VideoPlayer)
		e.videos = vs
		e.afterFrame(func() {
			for _, v := range *vs {
				v.placePiP(e)
			}
		})
	}
	return vs
}

// out reports whether nothing of the window e shows, as WindowHidden
// says once a video made it: as the events that change it told. The
// surface may report a window out of sight until it is on screen, with
// no event as it comes into sight, which would have the video wait.
func (e *engine) out() bool {
	if s, ok := e.hiddenSig.(*reactive.Signal[bool]); ok {
		return s.Peek()
	}
	h, ok := e.host.(windowStateHost)
	return ok && h.occluded()
}

// drive has a window showing the video move it on, one in sight before
// one out of it, the one that did while it still may; with none, it
// holds still. It moves the video on to now, or soon, as an element shows
// it, as the view is built.
func (p *VideoPlayer) drive(now bool) {
	var to *engine
	for _, e := range p.in {
		if e.closed {
			continue
		}
		if to == nil || to.out() && !e.out() || e == p.e && to.out() == e.out() {
			to = e
		}
	}
	if to != p.e {
		if p.e != nil && !p.e.closed {
			// Moved on to now by the window that moved it.
			p.tick()
		}
		p.cancelTick()
		p.e = to
		if to == nil {
			p.setWake(nil)
			p.moving = false
		} else {
			p.at = to.clock()
			p.setWake(func() { to.host.post(p.tick) })
			p.syncPiP()
		}
	}
	if p.eng != nil {
		p.holdEngine()
	}
	switch {
	case p.e == nil:
	case now:
		p.tick()
	default:
		p.schedule(0)
	}
}

// holdEngine pauses the system's engine until a Video first shows it, and
// a muted one, a picture only, while no window shows it, or its window is
// out of sight or the desktop asks for less motion; or lets it play
// again. One with sound that went out of the view plays on, unseen, as
// it does out of sight.
func (p *VideoPlayer) holdEngine() {
	if p.e != nil {
		p.seen = true
	}
	p.hold(!p.seen || p.muted && !p.pipActive() && (p.e == nil || p.e.reduceMotion || p.e.out()))
}

// schedule moves the video on in d.
func (p *VideoPlayer) schedule(d time.Duration) {
	p.cancelTick()
	if p.e == nil || p.e.closed || p.closed {
		return
	}
	p.timer = p.e.schedule(max(d, 0), p.tick)
}

func (p *VideoPlayer) cancelTick() {
	if p.timer != nil {
		p.timer()
		p.timer = nil
	}
}

// tick moves the video on to now: the picture due shows, which paints the
// elements showing it, and the next is asked for.
func (p *VideoPlayer) tick() {
	p.timer = nil
	if p.e == nil || p.e.closed || p.closed {
		return
	}
	if p.eng != nil {
		p.tickEngine()
	} else {
		p.tickDecoder(p.e.clock())
	}
	p.publish()
}

// tickEngine shows the picture the system's engine has due.
func (p *VideoPlayer) tickEngine() {
	v := p.eng
	if f, ok := v.(videoFollower); ok {
		// The system played or paused it.
		if playing, changed := f.Followed(); changed {
			p.paused = !playing
		}
	}
	state, err := v.State()
	if state == VideoEnded && p.loop {
		state = VideoReady
	}
	p.state, p.err = state, err
	if pic, changed, ok := v.Frame(time.Now()); ok {
		p.ready = true
		if changed {
			p.bmp.showPicture(pic)
			p.sought = true
		}
		if p.state == VideoLoading {
			// The first picture makes the engine ready: it plays on from
			// here, with no wake to come for it.
			if p.state, p.err = v.State(); p.state == VideoEnded && p.loop {
				p.state = VideoReady
			}
		}
	}
	// Its interval only once loaded: an engine may learn the video's rate
	// as it loads.
	now := time.Now()
	seeking := now.Before(p.seekUntil) || !p.sought && p.err == nil && now.Before(p.seekLast)
	switch {
	case p.Playing() && !p.held && p.state != VideoLoading:
		if d := v.Interval(); d > 0 {
			p.schedule(time.Duration(float64(d) / p.rate))
		} else if seeking {
			p.schedule(16 * time.Millisecond)
		}
	case seeking:
		p.schedule(16 * time.Millisecond)
	}
}

// tickDecoder moves the playhead on by the time since it last moved, and
// shows the frame due: the last of those that came due, the others passed
// over, so that a video decoded late catches up rather than lags.
//
// Time past the frame it asked for does not count when the window moved
// it on only well after (videoStalled): the window showed all along, but
// the process stopped (App Nap, the machine asleep). The frame that came
// due then shows, and the video goes on at its pace from there; a window
// slower than that still moves it a frame each time.
func (p *VideoPlayer) tickDecoder(now time.Time) {
	if p.moving {
		to := now
		if !p.due.IsZero() {
			limit := p.due
			if p.at.After(limit) {
				limit = p.at
			}
			if now.Sub(limit) > videoStalled {
				to = limit
			}
		}
		p.head += time.Duration(float64(max(to.Sub(p.at), 0)) * p.rate)
	}
	p.at, p.due = now, time.Time{}
	if p.e.reduceMotion {
		p.moving = false
		p.show(p.first)
		return
	}
	// Out of sight, it goes on from here as the window shows again.
	p.moving = !p.paused && !p.ended && !p.e.out()
	if !p.moving {
		p.show(p.cur)
		return
	}
	if p.frames == nil {
		p.start()
	}
	for p.head >= p.end {
		f, ok := p.receive()
		if !ok {
			break // not decoded yet: sending it wakes the window
		}
		if f.img == nil {
			p.ended, p.moving, p.err = true, false, f.err
			p.frames = nil
			p.resume = videoResume{rewind: true}
			break
		}
		p.release(p.cur)
		p.cur, p.curAt, p.curDur = f.img, f.at, f.dur
		p.end += f.dur
	}
	p.show(p.cur)
	if p.moving && p.head < p.end {
		p.due = now.Add(p.untilNext())
		p.schedule(p.untilNext())
	}
}

// untilNext is the time of the window until the next frame is due.
func (p *VideoPlayer) untilNext() time.Duration {
	return time.Duration(float64(max(p.end-p.head, 0)) / p.rate)
}

// publish tells bindings what changed of the player.
func (p *VideoPlayer) publish() {
	w, h := p.bmp.Size()
	s := videoStatus{playing: p.Playing(), ready: p.ready, ended: p.ended, err: p.err, w: w, h: h, dur: p.duration()}
	if p.eng != nil {
		s.ended = !p.closed && p.state == VideoEnded
		s.buffering = p.state == VideoBuffering
	}
	p.status.Set(s)
	p.pos.Set(p.position().Truncate(250 * time.Millisecond))
}

// hold pauses the system's engine for the player, or lets it play again.
func (p *VideoPlayer) hold(on bool) {
	if p.closed || p.held == on {
		return
	}
	p.held = on
	switch {
	case on && !p.paused:
		p.eng.Pause()
	case !on && p.Playing():
		p.eng.Play()
	}
}

// SetLoop plays the video again from its start each time it ends,
// without a gap. It returns the player.
func (p *VideoPlayer) SetLoop(loop bool) *VideoPlayer {
	p.loop = loop
	if p.eng != nil {
		p.eng.SetLoop(loop)
	} else {
		p.dec.loop.Store(loop)
	}
	return p
}

// Loop reports whether the video plays again as it ends.
func (p *VideoPlayer) Loop() bool { return p.loop }

// Play goes on from where the video was paused, or plays it again from
// its start once it ended.
func (p *VideoPlayer) Play() {
	if p.closed {
		return
	}
	p.paused = false
	if p.eng != nil {
		if p.state == VideoEnded {
			p.seekEngine(0)
		}
		if !p.held {
			p.eng.Play()
		}
	} else if p.ended {
		p.ended, p.err = false, nil
		p.release(p.cur)
		p.cur, p.head, p.end, p.curAt, p.curDur = p.first, 0, p.firstDur, 0, p.firstDur
		p.resume = videoResume{rewind: true}
	}
	p.changed()
}

// changed moves the video on at once, after a change the app made.
func (p *VideoPlayer) changed() {
	p.publish()
	if p.e != nil {
		p.schedule(0)
	}
}

// Pause holds the video at the frame it shows.
func (p *VideoPlayer) Pause() {
	if p.closed {
		return
	}
	if p.eng == nil && p.e != nil && p.moving {
		// The time it played up to the pause counts.
		p.tickDecoder(p.e.clock())
	}
	p.paused = true
	p.moving = false
	if p.eng != nil {
		p.eng.Pause()
	}
	p.changed()
}

// Playing reports whether the video plays: neither paused nor ended.
func (p *VideoPlayer) Playing() bool {
	if p.closed || p.paused {
		return false
	}
	if p.eng != nil {
		return p.state != VideoEnded && p.state != VideoFailed
	}
	return !p.ended
}

// IsPlaying reports whether the video plays, following it in a binding.
func (p *VideoPlayer) IsPlaying() bool { return p.status.Get().playing }

// Ended reports whether the video played to its end, and stands at its
// last frame; Play plays it again. It follows it in a binding.
func (p *VideoPlayer) Ended() bool {
	s := p.status.Get()
	return s.ended && s.err == nil
}

// Ready reports whether the video has a picture to show: always for a
// decoder's, and for one the system opens once it loaded its first.
func (p *VideoPlayer) Ready() bool { return p.status.Get().ready }

// Buffering reports whether a stream waits for data it downloads, as a
// player shows a spinner for.
func (p *VideoPlayer) Buffering() bool { return p.status.Get().buffering }

// Size returns the size of the video's frames in pixels: 0×0 until the
// video is Ready.
func (p *VideoPlayer) Size() (w, h int) {
	s := p.status.Get()
	return s.w, s.h
}

// Err returns what stopped the video before its end, as a frame that did
// not decode or a stream that broke off: the video shows the frame before
// it.
func (p *VideoPlayer) Err() error { return p.status.Get().err }

// Duration returns the length of the video: 0 while unknown, as for a
// live stream, or a decoder that does not report it.
func (p *VideoPlayer) Duration() time.Duration { return p.status.Get().dur }

func (p *VideoPlayer) duration() time.Duration {
	if p.eng != nil {
		if p.closed {
			return 0
		}
		return p.eng.Duration()
	}
	if d, ok := p.dec.d.(interface{ Duration() time.Duration }); ok {
		return d.Duration()
	}
	return 0
}

// Position returns the time of the video the player shows. In a binding
// it follows it by quarter seconds, as a clock of the video does.
func (p *VideoPlayer) Position() time.Duration {
	p.pos.Get()
	return p.position()
}

// NativePlayer returns the object of the system's media framework that
// plays the video, for what MyGo does not wrap, as AVKit's AirPlay picker
// (AVRoutePickerView), which routes an AVPlayer:
//
//   - macOS and iOS: the AVPlayer
//   - Windows: the IMFMediaEngine
//   - Linux: GStreamer's playbin, a GstElement
//
// It returns 0 in browsers, for a decoder's video, and once the player is
// closed. The object is borrowed: Close releases it, so retain it (AddRef,
// gst_object_ref) to keep it longer. Route and observe the video with it,
// but play, pause and seek with the VideoPlayer, which keeps its own state.
// Call it on the main thread.
func (p *VideoPlayer) NativePlayer() uintptr {
	if np, ok := p.eng.(videoNativePlayer); ok && !p.closed {
		return np.NativePlayer()
	}
	return 0
}

func (p *VideoPlayer) position() time.Duration {
	if p.eng != nil {
		if p.closed {
			return 0
		}
		return p.eng.Position()
	}
	head := p.head
	if p.moving && p.e != nil && !p.e.closed {
		head += time.Duration(float64(max(p.e.clock().Sub(p.at), 0)) * p.rate)
	}
	return p.curAt + min(max(head-(p.end-p.curDur), 0), p.curDur)
}

// Seek shows the video at d, from its start, and goes on playing from
// there unless paused: the frame of a decoder's video showing at d, which
// it decodes from the start up to it.
func (p *VideoPlayer) Seek(d time.Duration) {
	if p.closed {
		return
	}
	if p.eng != nil {
		p.seekEngine(max(d, 0))
	} else {
		if p.e != nil {
			p.at = p.e.clock()
		}
		p.seekDecoder(max(d, 0))
	}
	p.changed()
}

// seekEngine seeks the system's engine to d, and looks for the picture
// there each frame for a while (seekUntil): a paused engine may give it
// with no wake, as when Play plays an ended video again from its start
// and the app pauses it at once.
func (p *VideoPlayer) seekEngine(d time.Duration) {
	p.eng.Seek(d)
	now := time.Now()
	p.seekUntil, p.seekLast, p.sought = now.Add(time.Second), now.Add(10*time.Second), false
	if p.state == VideoEnded {
		p.state = VideoReady
	}
}

// SetRate plays the video r times as fast, keeping the pitch of its
// sound: 0.5 at half speed, 2 at double. It returns the player.
func (p *VideoPlayer) SetRate(r float64) *VideoPlayer {
	if r <= 0 {
		r = 1
	}
	p.rate = r
	if p.eng != nil {
		p.eng.SetRate(r)
	}
	return p
}

// Rate returns how fast the video plays (SetRate).
func (p *VideoPlayer) Rate() float64 { return p.rate }

// SetVolume sets the volume of the video's sound, from 0 to 1. A
// decoder's video has no sound. It returns the player.
func (p *VideoPlayer) SetVolume(v float64) *VideoPlayer {
	p.volume = min(max(v, 0), 1)
	if p.eng != nil {
		p.eng.SetVolume(p.volume)
	}
	return p
}

// Volume returns the volume of the video's sound (SetVolume).
func (p *VideoPlayer) Volume() float64 { return p.volume }

// SetMuted silences the video's sound, or plays it again. A muted
// system's video is a picture only, as a background is: it holds still
// while its window is out of sight and while the desktop asks for less
// motion. It returns the player.
func (p *VideoPlayer) SetMuted(m bool) *VideoPlayer {
	p.muted = m
	if p.eng != nil {
		p.eng.SetMuted(m)
		p.holdEngine()
	}
	return p
}

// Muted reports whether the video's sound is silenced (SetMuted).
func (p *VideoPlayer) Muted() bool { return p.muted }

// Close stops decoding, and closes the decoder if it is an io.Closer, on
// a goroutine of its own once the frame it may be decoding is done (at
// once for a composition's decoder with no window, as in a Tester, which
// decodes only while the player waits for it); or stops the system's player, and its
// sound. The video shows the frame it was at.
func (p *VideoPlayer) Close() {
	if p.closed {
		return
	}
	p.cancelTick()
	p.setWake(nil)
	if p.eng != nil {
		p.engCleanup.Stop()
		p.releasePiP()
		p.eng.SetWake(nil)
		p.eng.Close()
		p.state = VideoEnded
	} else {
		p.dec.halt()
		done := p.done
		p.frames, p.done, p.stop, p.ask = nil, nil, nil, nil
		if c, ok := p.dec.d.(io.Closer); ok {
			if p.dec.graph && graphAlone() {
				// Nothing else runs the graph, which a composition's
				// decoder uses as it closes: close it here, the
				// goroutine done (it waits for its turn, halted).
				if done != nil {
					<-done
				}
				c.Close()
			} else {
				go func() {
					if done != nil {
						<-done
					}
					c.Close()
				}()
			}
		}
	}
	p.closed, p.ended, p.moving = true, true, false
	p.publish()
}

// start has a goroutine decode the frames ahead of the playhead, from
// where resume says.
func (p *VideoPlayer) start() {
	if p.done != nil {
		waitGraph(p.done)
	}
	frames, done, stop := make(chan videoFrame, videoAhead), make(chan struct{}), make(chan struct{})
	var ask chan struct{}
	if p.dec.graph && graphAlone() {
		ask = make(chan struct{})
	}
	p.frames, p.done, p.stop, p.ask = frames, done, stop, ask
	go p.dec.run(frames, done, stop, ask, p.resume)
}

// stopRun stops the goroutine decoding ahead, once the frame it may be
// decoding is done, and drops what it decoded.
func (p *VideoPlayer) stopRun() {
	if p.stop != nil {
		close(p.stop)
	}
	if p.done != nil {
		// A composition's frames, as plugins/render's player decodes
		// them, are made on the main thread (Recorder): it makes the one
		// being decoded meanwhile.
		waitGraph(p.done)
	}
	p.frames, p.done, p.stop, p.ask = nil, nil, nil, nil
	p.dec.waiting.Store(false)
}

// seekDecoder shows the frame of the video at d, decoding the frames from
// its start up to it, or its last frame, ended, for a d at or past its
// end, and has decoding go on after it.
func (p *VideoPlayer) seekDecoder(d time.Duration) {
	p.stopRun()
	fail := func(err error) {
		p.ended, p.err, p.moving = true, err, false
		p.resume = videoResume{rewind: true}
	}
	dec := p.dec.d
	var at, dur time.Duration
	seeker, seeks := dec.(VideoSeeker)
	if seeks {
		var err error
		if at, err = seeker.Seek(d); err != nil {
			fail(err)
			return
		}
	} else if err := dec.Rewind(); err != nil {
		fail(err)
		return
	}
	var buf *image.RGBA
	select {
	case buf = <-p.dec.free:
	default:
	}
	found, end := false, false
	for {
		f, err := dec.Next()
		if err == io.EOF {
			end = true
			break
		}
		if err != nil {
			fail(err)
			return
		}
		if found {
			at += dur
		}
		buf, dur, found = videoRGBA(buf, f.Image), videoDuration(f.Duration), true
		if seeks {
			end = d >= at+dur
			break
		}
		if at+dur > d {
			break
		}
	}
	if !found {
		fail(errors.New("ui: a video of no frames"))
		return
	}
	p.release(p.cur)
	p.cur, p.curAt, p.curDur = buf, at, dur
	into := min(d-at, dur)
	p.end = p.head + dur - into
	p.err = nil
	if end && !p.dec.loop.Load() {
		p.ended, p.moving = true, false
		p.resume = videoResume{rewind: true}
		p.show(p.cur)
		return
	}
	p.ended = false
	if end {
		p.resume = videoResume{rewind: true, first: true} // looping
	} else {
		p.resume = videoResume{base: at + dur}
	}
	p.show(p.cur)
}

// receive takes the next frame decoded, reporting false when there is
// none yet, which the goroutine is to wake the window for as it sends one.
func (p *VideoPlayer) receive() (videoFrame, bool) {
	select {
	case f := <-p.frames:
		return f, true
	default:
	}
	if p.ask != nil {
		// The goroutine decodes the frame now, while the graph is not
		// used here.
		select {
		case p.ask <- struct{}{}:
		case <-p.done:
		}
		select {
		case f := <-p.frames:
			return f, true
		case <-p.done:
			select {
			case f := <-p.frames:
				return f, true
			default:
				return videoFrame{}, false
			}
		}
	}
	p.dec.waiting.Store(true)
	select {
	case f := <-p.frames:
		p.dec.waiting.Store(false)
		return f, true
	default:
		return videoFrame{}, false
	}
}

// release gives a frame no longer shown back to the goroutine, to decode
// into again.
func (p *VideoPlayer) release(img *image.RGBA) {
	if img == nil || img == p.first || img == p.shows {
		return
	}
	select {
	case p.dec.free <- img:
	default:
	}
}

// show has the bitmap show img, which stays as it is until the next show.
func (p *VideoPlayer) show(img *image.RGBA) {
	if img == p.shows {
		return
	}
	old := p.shows
	p.shows = img
	p.bmp.Update(img)
	if old != p.cur {
		p.release(old)
	}
}

// run decodes frames into frames until the video ends, or the player
// stops it (stop) or is gone (halt): from where r says. It sends what
// ended the video as a frame with no image, nil at its end.
//
// Given ask, it decodes only as the player asks for a frame, each time.
func (dec *videoDecode) run(frames chan<- videoFrame, done chan<- struct{}, stop <-chan struct{}, ask <-chan struct{}, r videoResume) {
	defer close(done)
	turn := func() bool {
		if ask == nil {
			return true
		}
		select {
		case <-ask:
			return true
		case <-dec.quit:
		case <-stop:
		}
		return false
	}
	if !turn() {
		return
	}
	send := func(f videoFrame) bool {
		select {
		case frames <- f:
		case <-dec.quit:
			return false
		case <-stop:
			return false
		}
		if dec.waiting.Swap(false) {
			dec.mu.Lock()
			wake := dec.wake
			dec.mu.Unlock()
			if wake != nil {
				wake()
			}
		}
		return true
	}
	at := r.base
	if r.rewind {
		at = 0
		err := dec.d.Rewind()
		if err == nil && !r.first {
			var f VideoFrame
			if f, err = dec.d.Next(); err == nil {
				at = videoDuration(f.Duration)
			}
		}
		if err != nil {
			send(videoFrame{err: err})
			return
		}
	}
	first := true
	for {
		select {
		case <-dec.quit:
			return
		case <-stop:
			return
		default:
		}
		if !first && !turn() {
			return
		}
		first = false
		f, err := dec.d.Next()
		if err == io.EOF && dec.loop.Load() {
			if err = dec.d.Rewind(); err == nil {
				f, err = dec.d.Next()
				at = 0
			}
		}
		if err != nil {
			if err == io.EOF {
				err = nil
			}
			send(videoFrame{err: err})
			return
		}
		var buf *image.RGBA
		select {
		case buf = <-dec.free:
		default:
		}
		dur := videoDuration(f.Duration)
		if !send(videoFrame{img: videoRGBA(buf, f.Image), at: at, dur: dur}) {
			return
		}
		at += dur
	}
}

// halt stops the goroutine decoding ahead.
func (dec *videoDecode) halt() { dec.halted.Do(func() { close(dec.quit) }) }

// videoRGBA copies img into dst, or into a new image when dst is nil or of
// another size.
func videoRGBA(dst *image.RGBA, img image.Image) *image.RGBA {
	b := img.Bounds()
	if dst == nil || dst.Rect.Dx() != b.Dx() || dst.Rect.Dy() != b.Dy() {
		dst = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	}
	draw.Draw(dst, dst.Rect, img, b.Min, draw.Src)
	return dst
}

// videoDuration is how long a frame shows: 100 ms for none.
func videoDuration(d time.Duration) time.Duration {
	if d <= 0 {
		return 100 * time.Millisecond
	}
	return d
}

// Update shows img in place of the bitmap's picture, in every Image
// showing it, which paint it again in the next frame: no binding runs and
// nothing lays out, unless its size changed, which the Images take but
// where their styles size them. An *image.RGBA of rows 4×width bytes long from the
// origin, as image.NewRGBA makes, is taken as it is, without a copy:
// don't change its pixels until the next Update. Call it on the main
// thread.
func (b *Bitmap) Update(img image.Image) {
	s := scene.NewImage(img)
	b.keepPixels() // its pixels are its own from now on
	if s.W == b.img.W && s.H == b.img.H && b.img.Surface == nil && b.img.Scene == nil {
		b.img.Pix = s.Pix
		b.img.Changed()
	} else {
		resized := b.w != s.W || b.h != s.H
		b.img = s
		b.w, b.h = s.W, s.H
		b.levels = nil
		if resized {
			b.resized()
		}
	}
	b.repaint()
}

// showPicture shows a frame of video where an engine left it, in place of
// the bitmap's picture: renderers sample its surface, and those that need
// pixels convert it (VideoPicture's RGBA), into a buffer the bitmap keeps
// for the next frame.
func (b *Bitmap) showPicture(pic VideoPicture) {
	p := pic.picture()
	if p == nil {
		return
	}
	b.keepPixels()
	before := b.displaySize()
	img := b.img
	if img.W != p.W || img.H != p.H || img.Surface == nil {
		img = scene.NewImageRGBA(p.W, p.H, nil)
		b.img, b.w, b.h, b.levels = img, p.W, p.H, nil
	}
	img.Surface = p.Surface
	if b.displaySize() != before {
		b.resized()
	}
	if img.Pix != nil {
		b.videoPix = img.Pix
	}
	img.Pix, img.Dropped = nil, nil
	convert := p.RGBA
	img.Restore = func() []byte {
		if convert == nil {
			return nil
		}
		b.videoPix = convert(b.videoPix)
		return b.videoPix
	}
	img.Changed()
	b.repaint()
}

// resized has the Images showing the bitmap take its new size, but where
// their styles size them.
func (b *Bitmap) resized() {
	for _, el := range b.views {
		if !el.Valid() {
			continue
		}
		if x := el.c.e.ext[el.id]; x != nil {
			if st, ok := x.widget.(*imageState); ok && st.sized && st.src == ImageSource(b) {
				st.resize(b)
			}
		}
	}
}

// repaint paints the Images showing the bitmap again. What they paint
// changed, not only their Draw: the layer of one with an effect, a Cache
// or a blur renders again (dirtyPaint), where a Repaint (dirtyRedraw)
// would paint the layer as it was, with the picture before.
func (b *Bitmap) repaint() {
	b.views = slices.DeleteFunc(b.views, func(el Element) bool { return !el.Valid() })
	for _, el := range b.views {
		if id := el.node(); id != 0 {
			el.c.e.mark(id, dirtyPaint)
		}
	}
}
