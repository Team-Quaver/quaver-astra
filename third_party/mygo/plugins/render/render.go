// Package render makes videos of native UI: a composition is a view of
// package ui that draws each frame of a video from the frame's number,
// and Video draws its frames on the GPU, or on the CPU where there is
// none, and encodes them with the system's own encoders, in hardware
// where it has them, into an MP4 or a QuickTime movie, with sound:
//
//	comp := render.Composition{
//		Width: 1920, Height: 1080, FPS: 30, Frames: 90,
//		View: func(f render.Frame) {
//			ui.Text("Hello").Style(s.Dynamic(func() s.Attr {
//				return s.Of(s.FontSize(96), s.Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1}))))
//			}))
//		},
//	}
//	err := render.Video(ctx, comp, "hello.mp4", render.Options{})
//
// The view runs once, as a window's does, and follows the frame as it
// follows signals; each frame lays out and paints what changed, as a
// window's frames do, then is drawn by its renderers: Metal on macOS, Direct3D 11 on
// Windows, Vulkan on Linux (without a window), or the CPU
// renderer, which draws the same pixels, where the GPU's cannot run. No
// browser is involved: a frame costs what a frame of a window costs.
//
// Images writes the frames as PNG or JPEG files, Still one frame, and
// Frames hands each to a function. Nothing opens a window, and none of it
// needs mygo.App.
package render

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// defaultFPS is the frames a second of a Composition that gives none.
const defaultFPS = 30

// A Composition is a video: its size, its frames, and the view that
// builds each of them.
type Composition struct {
	// Width and Height are the size of the video in pixels, even for
	// H.264, HEVC and VP9, whose chroma has half the size.
	Width, Height int
	// FPS is how many frames a second the video shows, 30 when zero.
	// Rates of NTSC, as 29.97, are 30000/1001 to encoders.
	FPS float64
	// Frames is the length of the video in frames.
	Frames int
	// Scale is how many pixels a DIP is, 1 when zero: the view lays out
	// in Width/Scale × Height/Scale DIPs, as a window at that scale, so
	// that a 1920×1080 video at scale 2 is laid out as a 960×540 window
	// of a Retina display.
	Scale float32
	// View makes the composition's elements, which show the frame f: it
	// runs once for each worker (Options.Workers), each making every
	// frame, and its bindings read the frame (Frame.Index, Interpolate…),
	// running again as it changes. It must show the same frame the same
	// way each time, and read what it shares, never change it.
	View func(f Frame)

	// Background fills the frames behind the view; zero is the theme's
	// background. Transparent leaves what the view does not paint
	// transparent instead, for the codecs with alpha (ProRes4444) and
	// PNGs; other codecs show it black.
	Background  style.Color
	Transparent bool
	// Dark builds the view in the dark appearance, Preferences with the
	// desktop's settings that controls follow, and Locale in a language
	// (Context.Locale), "" for the system's default.
	Dark        bool
	Preferences ui.Preferences
	Locale      string

	// MotionBlur blurs what moves, as a camera's shutter does, when its
	// Samples are more than 1.
	MotionBlur MotionBlur
}

// MotionBlur is a camera's motion blur, as Remotion's CameraMotionBlur
// makes it: each frame is the mean of Samples frames built at times
// spread over the time the shutter is open before it, which Shutter
// gives in degrees of the frame's time, 180 (half of it) when zero, up to
// 360. Each sample is built and drawn, so a frame costs Samples times
// as much; 5 to 10 samples blur smoothly.
//
// The samples' times are fractions of a frame before it: what moves with
// time blurs, the view's Interpolate, Spring, Exact and Seconds, and ui's
// own animations, which follow the clock; what moves with the whole
// Frame.Index does not.
type MotionBlur struct {
	Samples int
	Shutter float64
}

// shutter returns the samples and the fraction of a frame they spread
// over, 1 sample for none.
func (m MotionBlur) shutter() (int, float64) {
	if m.Samples <= 1 {
		return 1, 0
	}
	angle := m.Shutter
	if angle == 0 {
		angle = 180
	}
	return m.Samples, angle / 360
}

// rate returns the frames a second as a fraction num/den.
func (c *Composition) rate() (num, den int64) {
	fps := c.FPS
	if fps <= 0 {
		fps = defaultFPS
	}
	if fps == math.Trunc(fps) {
		return int64(fps), 1
	}
	if n := math.Round(fps * 1001); math.Abs(n/1001-fps) < 1e-3 && math.Mod(n, 1000) == 0 {
		return int64(n), 1001
	}
	return int64(math.Round(fps * 1000)), 1000
}

func (c *Composition) validate() error {
	switch {
	case c.Width <= 0 || c.Height <= 0:
		return errors.New("render: a composition needs a Width and a Height")
	case c.Width > 16384 || c.Height > 16384:
		return errors.New("render: a composition is at most 16384 pixels wide and high")
	case c.Frames <= 0:
		return errors.New("render: a composition needs Frames")
	case c.FPS != 0 && !(c.FPS >= 0.01 && c.FPS <= 1000):
		return errors.New("render: FPS must be between 0.01 and 1000")
	case c.Scale < 0:
		return errors.New("render: Scale must not be negative")
	case c.View == nil:
		return errors.New("render: a composition needs a View")
	case c.MotionBlur.Samples < 0 || c.MotionBlur.Samples > 64:
		return errors.New("render: MotionBlur takes 0 to 64 Samples")
	case c.MotionBlur.Shutter < 0 || c.MotionBlur.Shutter > 360 || math.IsNaN(c.MotionBlur.Shutter):
		return errors.New("render: MotionBlur's Shutter is 0 to 360 degrees")
	}
	return nil
}

// Renderer chooses what draws the frames.
type Renderer uint8

const (
	// Auto draws on the GPU, or on the CPU where no GPU renderer starts,
	// as on a server without one.
	Auto Renderer = iota
	// GPU draws on the GPU, and fails where none starts.
	GPU
	// CPU draws on the CPU, with the renderer windows fall back to.
	CPU
)

// Options are how Video, Images, Frames and Still make a composition's
// frames.
type Options struct {
	// From and To are the frames rendered: those from From to before To,
	// all when To is zero. The frames before From are built, not drawn,
	// so that what ui animates from frame to frame is where it would be.
	From, To int
	// Renderer chooses what draws the frames.
	Renderer Renderer
	// Workers is how many frames are drawn at once, each by a worker of
	// its own on a thread of its own: 1 draws them one after another, and
	// zero chooses: one for a video without motion blur, which goes as
	// fast as its encoder takes frames, else half the cores, up to 4. See
	// Composition.View for what a view does with more than one.
	Workers int
	// Progress is called after each frame written, on the goroutine
	// rendering.
	Progress func(Progress)

	// Codec encodes the video, by default H264, or VP9 into WebM.
	// Bitrate is its bits a second, chosen for the size and rate when
	// zero; AudioBitrate the sound's, 192 kb/s when zero. ProRes takes
	// neither.
	Codec        Codec
	Bitrate      int
	AudioBitrate int
	// Encoder is what encodes Video's frames: the system's media
	// framework, or ffmpeg (FFmpeg), for formats the system has no
	// encoder of.
	Encoder Encoder
	// FFmpeg is the path of ffmpeg for the FFmpeg Encoder, "ffmpeg" from
	// PATH when empty.
	FFmpeg string
	// Quality is that of the JPEGs of Images, from 1 to 100, 90 when
	// zero.
	Quality int
	// ConstantFrameRate has Video encode every frame. Otherwise a frame
	// that shows what the frame before showed is neither drawn nor
	// encoded: the one before lasts longer, as one sample of the video, so
	// a video that holds still is made and played at little cost. Some
	// video editors take constant frame rates alone.
	ConstantFrameRate bool
}

// Progress tells how a render goes.
type Progress struct {
	// Frame is the frame written last, Done how many were written, of
	// Frames.
	Frame, Done, Frames int
	// Elapsed is the time since the render started.
	Elapsed time.Duration
	// Renderer names what draws the frames, as "Metal (Apple M2)" or
	// "CPU".
	Renderer string
}

// Still draws frame of the composition, after building the frames before
// it, and returns its pixels.
func Still(comp Composition, frame int, o Options) (*image.RGBA, error) {
	var img *image.RGBA
	o.From, o.To = frame, frame+1
	err := Frames(context.Background(), comp, o, func(_ int, m *image.RGBA) error {
		img = m
		return nil
	})
	return img, err
}

// Frames draws the frames of the composition Options choose and calls fn
// with each, in order, on the goroutine rendering: its pixels, with
// premultiplied alpha, are fn's to keep. An error from fn stops the
// render, and Frames returns it.
func Frames(ctx context.Context, comp Composition, o Options, fn func(frame int, img *image.RGBA) error) error {
	return run(ctx, comp, o, func(*session, drawer) (sink, error) {
		return &funcSink{w: comp.Width, h: comp.Height, fn: fn}, nil
	})
}

// funcSink hands the frames to a function.
type funcSink struct {
	w, h int
	fn   func(int, *image.RGBA) error
}

func (f *funcSink) frame(i int, pix []byte) error {
	img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
	bgraToRGBA(img.Pix, pix)
	return f.fn(i, img)
}
func (f *funcSink) close() error { return nil }
func (f *funcSink) abort()       {}

// bgraToRGBA copies BGRA pixels into RGBA ones using 64-bit SWAR (2 pixels/iter).
func bgraToRGBA(dst, src []byte) {
	n := min(len(src), len(dst)) &^ 3
	i := 0
	for ; i+8 <= n; i += 8 {
		v := binary.LittleEndian.Uint64(src[i:])
		swapped := (v & 0xFF00FF00FF00FF00) |
			((v & 0x00FF000000FF0000) >> 16) |
			((v & 0x000000FF000000FF) << 16)
		binary.LittleEndian.PutUint64(dst[i:], swapped)
	}
	for ; i+4 <= n; i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
}

// A sink takes the frames drawn, in order.
type sink interface {
	// frame takes frame i's pixels: premultiplied BGRA rows from the top,
	// 4×Width bytes each, which change once it returns.
	frame(i int, pix []byte) error
	// close finishes what the sink writes, abort gives it up.
	close() error
	abort()
}

// A holder is a sink of a video, which shows a frame that shows what the
// frame before showed by showing that one longer, rather than encoding it
// again.
type holder interface {
	sink
	// hold takes frame i, which shows what frame i-1 showed.
	hold(i int) error
}

// holder returns out as a holder, unless it is none or o asks for every
// frame (ConstantFrameRate).
func (o Options) holder(out sink) holder {
	h, ok := out.(holder)
	if !ok || o.ConstantFrameRate {
		return nil
	}
	return h
}

// A sceneSink draws frames itself into the buffers its encoder takes, on
// the GPU of the drawer it was opened with: without copying them through
// memory. A sink is one only when it can.
type sceneSink interface {
	sink
	// scene draws frame i, and writes the frame before it, which the GPU
	// drew meanwhile.
	scene(i int, s *scene.Scene) error
	// flush writes the last frame.
	flush() error
}

// A drawer draws the frames on the GPU or the CPU.
type drawer interface {
	// submit starts drawing s; pixels waits for it and returns its
	// pixels: premultiplied BGRA rows from the top, valid until the next
	// submit.
	submit(s *scene.Scene) error
	pixels() ([]byte, error)
	// name names the renderer, as "Metal (Apple M2)".
	name() string
	release()
}

// pipelinedDrawer is an optional double-buffered drawer whose previous frame's
// pixels remain readable via pixelsPrev after submitting the next frame.
type pipelinedDrawer interface {
	pixelsPrev() ([]byte, error)
}

// newDrawer returns the drawer o asks for, of frames of w×h pixels.
func newDrawer(r Renderer, w, h int) (drawer, error) {
	if r != CPU {
		d, err := newGPUDrawer(w, h, r == GPU)
		if err == nil && d != nil {
			return d, nil
		}
		if r == GPU {
			if err == nil {
				err = errors.New("render: no GPU renderer on this system")
			}
			return nil, err
		}
	}
	return &cpuDrawer{}, nil
}

// session is a render: the composition's recorder, and what it heard.
type session struct {
	comp     Composition
	num, den int64 // frames a second, num/den
	rec      *ui.Recorder
	// pos is where the render is, which the view's Frame reads.
	pos *ui.Signal[position]
	// voices are the sounds the view plays (Frame.Audio), and plays what
	// they play in the frame made last.
	voices []*sounding
	plays  []play
	mix    *mixer
	// acc sums the samples of motion blur.
	acc accumulator

	// track has the session follow what changes from scene to scene
	// (follow), for the frames that show what the frame before showed
	// (held), and the scenes its drawer holds already (current).
	track bool
	diff  scene.Differ
	// cur is the frame built last; firstStill tells that its first scene
	// showed what the scene before it showed, and moved that a later one
	// (a sample of its motion blur) did not; wasMoved is moved of the
	// frame before.
	cur                         int
	firstStill, moved, wasMoved bool
	// current tells that the drawer holds the scene built last: it drew
	// it, or a scene showing the same.
	current bool
}

func newSession(comp Composition) *session {
	s := &session{comp: comp, cur: -1, pos: ui.NewSignal(position{})}
	s.diff.Wide = true
	s.num, s.den = comp.rate()
	s.mix = newMixer(s.num, s.den)
	view := comp.View
	bg, transparent := comp.Background, comp.Transparent
	frame := Frame{Count: comp.Frames, FPS: float64(s.num) / float64(s.den), s: s}
	s.rec = ui.NewRecorder(func() {
		c := ui.Current()
		if transparent || bg != (style.Color{}) {
			// The recorder's theme does not change while it renders: read
			// once, on purpose.
			t := *ui.Untrack(c.Theme)
			t.Background = bg
			if transparent {
				t.Background = style.Transparent
			}
			c.SetTheme(&t)
		}
		view(frame)
	}, ui.RecorderOptions{
		Width: comp.Width, Height: comp.Height, Scale: comp.Scale,
		Dark: comp.Dark, Preferences: comp.Preferences, Locale: comp.Locale,
		FrameRate: float64(s.num) / float64(s.den),
	})
	return s
}

// at returns the time of frame i.
func (s *session) at(i int) time.Duration {
	return time.Duration(math.Round(float64(i) * float64(s.den) * float64(time.Second) / float64(s.num)))
}

// build builds frame i and returns its scene.
func (s *session) build(i int) *scene.Scene { return s.buildAt(i, 0) }

// buildAt builds frame i at sub frames from its time, as a sample of
// motion blur does.
func (s *session) buildAt(i int, sub float64) *scene.Scene {
	at := s.at(i)
	if sub != 0 {
		at = time.Duration(math.Round((float64(i) + sub) * float64(s.den) * float64(time.Second) / float64(s.num)))
	}
	sc := s.rec.Frame(at, func() { s.pos.Set(position{i, sub}) })
	if len(s.voices) > 0 {
		s.rec.Do(s.heard)
	} else {
		s.plays = s.plays[:0]
	}
	if s.track {
		s.follow(i, sc)
	}
	return sc
}

// follow notes whether sc, built for frame i, shows what the scene built
// before it showed: the Differ that renderers redraw only what changed
// with finds no change within the frame.
func (s *session) follow(i int, sc *scene.Scene) {
	still := false
	if damage, known := s.diff.Diff(sc); known {
		still = true
		frame := image.Rect(0, 0, sc.Width, sc.Height)
		for _, r := range damage {
			if r.Overlaps(frame) {
				still = false
				break
			}
		}
	}
	s.diff.Remember(sc)
	if i != s.cur {
		s.cur, s.firstStill, s.wasMoved, s.moved = i, still, s.moved, false
	} else if !still {
		s.moved = true
	}
	s.current = s.current && still
}

// held reports whether frame i, built last, shows what frame i-1 showed:
// each of its scenes (its motion blur's samples) shows what the scene
// before showed, and frame i-1's did after its first.
func (s *session) held(i int) bool {
	return s.track && s.cur == i && s.firstStill && !s.moved && !s.wasMoved
}

// drawn has d draw sc, the scene built last, unless it holds a scene
// showing the same already.
func (s *session) drawn(d drawer, sc *scene.Scene) error {
	if s.current {
		return nil
	}
	if err := d.submit(sc); err != nil {
		return err
	}
	s.current = s.track
	return nil
}

// blurred draws frame i as the mean of its motion blur's samples, the
// earliest first, and returns its pixels, valid until the next call. A
// sample showing what the drawer holds already is not drawn again, and
// a frame held (held) is the pixels of its samples, which all show the
// same.
func (s *session) blurred(i int, d drawer) ([]byte, error) {
	n, shutter := s.comp.MotionBlur.shutter()
	var pix []byte
	for k := n - 1; k >= 0; k-- {
		if err := s.drawn(d, s.buildAt(i, -shutter*float64(k)/float64(n))); err != nil {
			return nil, err
		}
		var err error
		if pix, err = d.pixels(); err != nil {
			return nil, err
		}
		s.acc.add(pix, k == n-1)
	}
	if s.held(i) {
		return pix, nil
	}
	return s.acc.mean(n), nil
}

// kept is a drawer whose pixels are read once for each frame drawn: read
// again, as for a frame that shows what the one before showed, they are
// those read.
type kept struct {
	drawer
	pix  []byte
	read bool
}

func (k *kept) submit(s *scene.Scene) error {
	k.read = false
	return k.drawer.submit(s)
}

func (k *kept) pixels() ([]byte, error) {
	if k.read {
		return k.pix, nil
	}
	pix, err := k.drawer.pixels()
	if err == nil {
		k.pix, k.read = pix, true
	}
	return pix, err
}

// run renders the frames o chooses of comp into the sink open returns.
func run(ctx context.Context, comp Composition, o Options, open func(*session, drawer) (sink, error)) (err error) {
	if err := comp.validate(); err != nil {
		return err
	}
	from, to, err := comp.span(o)
	if err != nil {
		return err
	}
	if n := o.workers(comp, to-from); n > 1 {
		return runWorkers(ctx, comp, o, from, to, n, open)
	}
	// One thread draws, as drawers may keep state of their thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	s := newSession(comp)
	s.track = true
	defer s.rec.Close()
	raw, err := newDrawer(o.Renderer, comp.Width, comp.Height)
	if err != nil {
		return err
	}
	defer raw.release()
	d := &kept{drawer: raw}
	s.mix.start = from
	out, err := open(s, raw)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			out.abort()
		}
	}()
	hold := o.holder(out)
	scenes, _ := out.(sceneSink)
	samples, _ := comp.MotionBlur.shutter()
	if samples > 1 {
		// The samples are averaged in memory.
		scenes = nil
	}
	start := time.Now()
	report := func(i int) {
		if o.Progress != nil {
			o.Progress(Progress{Frame: i, Done: i - from + 1, Frames: to - from, Elapsed: time.Since(start), Renderer: d.name()})
		}
	}
	// The frames before From, built for what ui animates.
	for i := range from {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.build(i)
	}
	// prev is the frame drawn last, whose pixels are not written yet, or
	// -1.
	prev := -1
	pipe, _ := raw.(pipelinedDrawer)
	for i := from; i < to; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if samples > 1 {
			pix, err := s.blurred(i, d)
			if err != nil {
				return err
			}
			if hold != nil && i > from && s.held(i) {
				err = hold.hold(i)
			} else {
				err = out.frame(i, pix)
			}
			if err != nil {
				return err
			}
			report(i)
			continue
		}
		sc := s.build(i)
		held := hold != nil && i > from && s.held(i)
		if scenes != nil {
			if held {
				if err := hold.hold(i); err != nil {
					return err
				}
				if prev >= 0 {
					report(prev)
					prev = -1
				}
				report(i)
				continue
			}
			if err := scenes.scene(i, sc); err != nil {
				return err
			}
			if prev >= 0 {
				report(prev)
			}
			prev = i
			continue
		}
		// Double-buffered drawers submit frame i before reading prev so the
		// GPU draws frame i while the CPU reads and encodes prev.
		submitted := false
		if pipe != nil && !held && !s.current {
			if err := s.drawn(d, sc); err != nil {
				return err
			}
			submitted = true
		}
		// The GPU draws the frame before while this one built: its pixels
		// first, then this one's drawing.
		if prev >= 0 {
			var pix []byte
			if submitted {
				pix, err = pipe.pixelsPrev()
			} else {
				pix, err = d.pixels()
			}
			if err != nil {
				return err
			}
			if err := out.frame(prev, pix); err != nil {
				return err
			}
			report(prev)
			prev = -1
		}
		if held {
			if err := hold.hold(i); err != nil {
				return err
			}
			report(i)
			continue
		}
		// A frame showing what the one before showed is not drawn again:
		// its pixels are those read.
		if !submitted {
			if err := s.drawn(d, sc); err != nil {
				return err
			}
		}
		prev = i
	}
	switch {
	case samples > 1:
		// Each frame was written as it was drawn.
		return out.close()
	case scenes != nil:
		err = scenes.flush()
	case prev >= 0:
		err = writePixels(d, out, prev)
	}
	if err != nil {
		return err
	}
	if prev >= 0 {
		report(prev)
	}
	return out.close()
}

// span returns the frames o renders, from to before to.
func (c *Composition) span(o Options) (from, to int, err error) {
	from, to = o.From, o.To
	if to == 0 {
		to = c.Frames
	}
	if from < 0 || to > c.Frames || from >= to {
		return 0, 0, fmt.Errorf("render: frames %d to %d are not in the composition's %d", from, to, c.Frames)
	}
	return from, to, nil
}

// soundtrack builds the frames before to and mixes the sound those from
// from play (Frame.Audio): interleaved stereo samples at 48 kHz, of the
// frames from from to before to, or nil when they play none. The system's
// writers take their tracks before the first frame, and interleave the
// sound with the video ahead of it: the sound is mixed before the frames
// are drawn, from frames built without drawing them, which costs a
// fraction of drawing them.
func soundtrack(ctx context.Context, comp Composition, from, to int) ([]int16, error) {
	s := newSession(comp)
	defer s.rec.Close()
	var track []int16
	heard := false
	for i := range to {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.build(i)
		if i < from {
			continue
		}
		if !heard {
			if len(s.plays) == 0 {
				continue
			}
			heard = true
			total := 2 * int(s.mix.sampleAt(to)-s.mix.sampleAt(from))
			lead := 2 * int(s.mix.sampleAt(i)-s.mix.sampleAt(from))
			track = make([]int16, lead, total)
		}
		for _, x := range s.mix.frame(i, s.plays) {
			track = append(track, int16(math.Round(float64(x)*32767)))
		}
	}
	if !heard {
		return nil, nil
	}
	return track, nil
}

func writePixels(d drawer, out sink, i int) error {
	pix, err := d.pixels()
	if err != nil {
		return err
	}
	return out.frame(i, pix)
}
