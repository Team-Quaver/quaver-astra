package ui

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A Recorder makes the frames of a view without a window, one after
// another at the times its caller gives, as the frames of a video are
// made (plugins/render). The view runs once, as a window's does; each
// frame then lays out and paints at its own time, which the view's clock
// reads: what moves with time (a Transition, After, a drawing following
// Painter.Now) is where it would be on screen at that time, however long
// a frame takes to make, and the same frames come every time. What the
// view shows of the frame's time, as a video's frame number, it reads
// from signals its caller sets before Frame.
//
// Recorders share the signals' graph with the windows of the process,
// which is used on one goroutine at a time: a Recorder's frames are made
// under a lock that all Recorders take, so that Recorders on several
// goroutines take turns making them, while their scenes are drawn at
// once. Signals a view reads are set under it too (Recorder.Do). Once
// the process shows a window of package ui, whose views use the graph on
// the main thread, Recorders make their frames there, waiting for it, as
// mygo.RunOnMain does: a frame of a window and one of a Recorder take
// turns, and the scenes are still drawn on the Recorder's goroutine. Do
// not wait on the main thread for what a Recorder makes, which waits for
// the main thread, and do not make frames in a handler, whose writes the
// frame would not see yet.
type Recorder struct {
	e *engine
	h *recordHost
	// start is the time of the first frame, and now the time of the
	// frame being made.
	start, now time.Time
	closed     bool
}

// RecorderOptions describe the window a Recorder's view is made in.
type RecorderOptions struct {
	// Width and Height are the size of the frames, in device pixels.
	Width, Height int
	// Scale is how many device pixels a DIP is, 1 when zero: the view
	// lays out in Width/Scale × Height/Scale DIPs.
	Scale float32
	// Dark makes the view in the dark theme, and Preferences with the
	// desktop's settings that controls follow.
	Dark        bool
	Preferences Preferences
	// Locale is the language the view shows (Context.Locale), "" for the
	// system's default, and Direction lays the view out right to left
	// when it is RightToLeft.
	Locale    string
	Direction Direction
	// FrameRate is how many frames a second the Recorder is asked for,
	// which the view reads as the display's refresh rate
	// (Painter.AnimationFrameRate): 60 when zero.
	FrameRate float64
}

// recording is the lock Recorders make their frames under: the signals'
// graph is used on one goroutine at a time.
var recording sync.Mutex

// recordingHeld counts the functions of onGraph running, under recording,
// and graphCalls the calls of onGraph ever made: a VideoDecoder that made
// one decoding its first frame uses the graph (a composition's).
var recordingHeld, graphCalls atomic.Int32

// graphAlone reports whether the caller runs the signals' graph with
// nothing to hand work on it to: no window's main thread, and no frame
// of a Recorder under way, as a Tester's test or a program without
// windows does. A goroutine (a composition's player decoding ahead) may
// then use the graph only while the caller waits for it.
func graphAlone() bool {
	return windowsMain.Load() == nil && recordingHeld.Load() == 0
}

// graphHost is the main thread, where windows of package ui use the
// signals' graph: post runs a function there soon, false once the app
// quit, and isMain tells whether the caller runs there.
type graphHost struct {
	post   func(func()) bool
	isMain func() bool
}

// windowsMain is the main thread, set as the first window of package ui
// shows (surface.Conn.PostMain), nil before.
var windowsMain atomic.Pointer[graphHost]

// useMain has Recorders make their frames on the main thread from now on,
// once the frame a Recorder may be making elsewhere is done. On the main
// thread.
func useMain(h *graphHost) {
	windowsMain.Store(h)
	recording.Lock()
	recording.Unlock()
}

// graphJob is work on the signals' graph a goroutine has the main thread
// do, and waits for.
type graphJob struct {
	fn   func()
	once sync.Once
	done chan struct{}
}

func (j *graphJob) run() {
	j.once.Do(func() {
		defer close(j.done)
		j.fn()
	})
}

// handOff takes a goroutine's graphJob to the main thread waiting for
// that goroutine (waitGraph), which would otherwise wait for it in turn.
var handOff = make(chan *graphJob)

// onGraph runs fn where the signals' graph is used, under the lock
// Recorders make their frames under: on the main thread once windows of
// package ui show, waiting for it from another goroutine.
func onGraph(fn func()) {
	graphCalls.Add(1)
	locked := func() {
		recording.Lock()
		defer recording.Unlock()
		recordingHeld.Add(1)
		defer recordingHeld.Add(-1)
		fn()
	}
	h := windowsMain.Load()
	if h == nil || h.isMain() {
		locked()
		return
	}
	j := &graphJob{fn: locked, done: make(chan struct{})}
	if !h.post(j.run) {
		// The app quit: no window uses the graph any longer.
		j.run()
		return
	}
	for {
		select {
		case <-j.done:
			return
		case handOff <- j:
		}
	}
}

// waitGraph waits for done, closed by a goroutine whose work on the
// graph (a Recorder's frame, as a composition's player decodes ahead) may
// wait for the main thread, which does it meanwhile.
func waitGraph(done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case j := <-handOff:
			j.run()
		}
	}
}

// recordHost is the window of a Recorder: its frames are kept for the
// caller to draw.
type recordHost struct {
	last   *scene.Scene
	clock  time.Time
	asked  bool
	lang   string
	hz     float32
	mu     sync.Mutex
	posted []func()
	clip   testClipboard
}

func (h *recordHost) requestFrame()                            { h.asked = true }
func (h *recordHost) present(s *scene.Scene)                   { h.last = s }
func (h *recordHost) setCursor(style.CursorShape)              {}
func (h *recordHost) setTextInput(platform.TextInputState)     {}
func (h *recordHost) updateAccessibility(*platform.AccessTree) {}
func (h *recordHost) clipboard() clipboard                     { return &h.clip }
func (h *recordHost) now() time.Time                           { return h.clock }
func (h *recordHost) wakeAt(time.Time) func()                  { return nil }
func (h *recordHost) locale() string                           { return h.lang }
func (h *recordHost) refreshRate() float32                     { return h.hz }
func (h *recordHost) setFrameRate(float32)                     {}
func (h *recordHost) popupMenu(*platform.Menu, float32, float32, func(int)) bool {
	return false
}
func (h *recordHost) post(fn func()) {
	h.mu.Lock()
	h.posted = append(h.posted, fn)
	h.mu.Unlock()
}

func (h *recordHost) takePosted() []func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.posted
	h.posted = nil
	return p
}

// pending reports whether functions were posted for the next frame.
func (h *recordHost) pending() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.posted) > 0
}

// recordEpoch is the time of a Recorder's first frame: the same for every
// recording, for the same frames.
var recordEpoch = time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)

// NewRecorder returns a Recorder of view, in frames of the size o gives.
// The view runs now, once.
func NewRecorder(view func(), o RecorderOptions) *Recorder {
	if o.Width <= 0 || o.Height <= 0 {
		panic("ui: a Recorder's frames must have a size")
	}
	scale := o.Scale
	if scale == 0 {
		scale = 1
	}
	if !(scale > 0) || math.IsInf(float64(scale), 0) {
		panic("ui: a Recorder's Scale must be positive")
	}
	hz := float32(o.FrameRate)
	if !(hz > 0) {
		hz = 60
	}
	h := &recordHost{clock: recordEpoch, lang: o.Locale, hz: hz}
	e := newEngine(h)
	// A text system of its own: Recorders draw at once, each with its
	// glyph atlases.
	e.text = text.New()
	if o.Locale != "" {
		e.text.SetLanguage(o.Locale)
	}
	e.scale = scale
	e.width, e.height = dipsFor(o.Width, scale), dipsFor(o.Height, scale)
	e.setPreferences(o.Preferences)
	if o.Dark {
		e.setTheme(DarkTheme())
	}
	// The view is made in its direction, before anything reads it.
	e.rtl = o.Direction == RightToLeft
	r := &Recorder{e: e, h: h, start: recordEpoch, now: recordEpoch}
	onGraph(func() { reactive.Batch(func() { e.mount(view) }) })
	return r
}

// dipsFor returns the DIPs that make px device pixels at scale, as the
// engine rounds them up: px/scale, or just below it where float32 would
// make one pixel more.
func dipsFor(px int, scale float32) float32 {
	d := float32(px) / scale
	for int(math.Ceil(float64(d*scale))) > px {
		d = math.Nextafter32(d, 0)
	}
	return d
}

// Do runs fn under the lock Recorders make their frames under, batched
// as a handler runs: setting the signals the view reads for the next
// frame.
func (r *Recorder) Do(fn func()) {
	onGraph(func() { reactive.Handle(fn) })
}

// Now returns the time of the frame being made, or of the last one: the
// view's clock.
func (r *Recorder) Now() time.Time { return r.now }

// Frame lays out and paints the frame at time at from the first frame's,
// after fn, unless nil, ran (as Do runs it), and returns the frame for a
// renderer to draw: it stays as it is until the call after the next.
// Times go forward from frame to frame, as a window's do; one earlier than
// the last frame's is taken as that time. A frame that changes nothing
// returns the scene of the frame before.
//
// What the view posts or asks for after the frame (Context.Post, After
// with no delay) runs at the same time, and the frame lays out again, a
// few times at most, so that each frame shows what it settles on.
func (r *Recorder) Frame(at time.Duration, fn func()) *scene.Scene {
	if r.closed {
		panic("ui: Recorder used after Close")
	}
	var out *scene.Scene
	onGraph(func() { out = r.frame(at, fn) })
	return out
}

// frame is Frame, where the signals' graph is used.
func (r *Recorder) frame(at time.Duration, fn func()) *scene.Scene {
	if t := r.start.Add(at); t.After(r.now) {
		r.now = t
	}
	h, e := r.h, r.e
	h.clock = r.now
	if fn != nil {
		reactive.Handle(fn)
	}
	const passes = 8
	for range passes {
		for p := h.takePosted(); len(p) > 0; p = h.takePosted() {
			for _, fn := range p {
				e.handle(fn)
			}
		}
		e.runTimers(r.now)
		h.asked = false
		e.frame(r.now)
		if e.settled() && !h.pending() && !e.timerDue(r.now) {
			break
		}
	}
	return h.last
}

// settled reports whether the last frame laid out and painted every
// change but what moves with time: no node has work a frame does
// (workBits), as a virtual container's rows to place again.
func (e *engine) settled() bool {
	if e.restack || e.n(e.root).dirty&workBits != 0 {
		return false
	}
	for _, l := range e.layers {
		if e.n(l.root).dirty&workBits != 0 {
			return false
		}
	}
	return true
}

// timerDue reports whether a timer of After is due at now.
func (e *engine) timerDue(now time.Time) bool {
	for _, t := range e.timers {
		if !t.at.After(now) {
			return true
		}
	}
	return false
}

// Size returns the size of the frames in device pixels.
func (r *Recorder) Size() (w, h int) {
	s := r.e.scale
	return int(math.Ceil(float64(r.e.width * s))), int(math.Ceil(float64(r.e.height * s)))
}

// Animating reports whether something the view shows moves, as a
// Transition or a frame loop (OnFrame, animated values, timelines):
// frames after the last differ though nothing the view reads changes.
func (r *Recorder) Animating() bool {
	return len(r.e.moving) > 0 || len(r.e.again) > 0 || r.e.loops != nil && r.e.loops.running()
}

// Stats returns the counts of the work the Recorder's frames did.
func (r *Recorder) Stats() Stats {
	s := r.e.stats
	s.Bindings = reactive.ReadStats().Effects
	return s
}

// Close disposes of the view's components and drops the last frame.
func (r *Recorder) Close() {
	if r.closed {
		return
	}
	r.closed = true
	onGraph(func() {
		r.e.close()
		r.h.last = nil
	})
}
