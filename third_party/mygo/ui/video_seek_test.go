package ui

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/videobridge"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

// TestVideoRate checks that a video plays as fast as its rate says,
// asking for frames as soon.
func TestVideoRate(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue).SetRate(2)
	tt, _, shows := videoTester(p, NewSignal(true))
	if d, ok := tt.NextTimer(); !ok || d != 50*time.Millisecond {
		t.Fatalf("the next frame due in %v, want 50ms", d)
	}
	decodedAhead(t, p, 2)
	tt.Advance(50*time.Millisecond - 16*time.Millisecond)
	if got, pos := shows(), p.Position(); got != videoGreen || pos != 100*time.Millisecond {
		t.Fatalf("at double speed after 50ms: %v at %v", got, pos)
	}
}

// apngFrameSpec is a frame of a test APNG: a solid w×h rectangle at x, y.
type apngFrameSpec struct {
	c                color.NRGBA
	x, y, w, h       int
	dispose, blend   byte
	delayNum, delDen uint16
}

// testAPNG builds an animated PNG of w×h of the frames given, the first
// the default image unless hidden, which adds a default image that is no
// frame.
func testAPNG(t *testing.T, w, h int, hidden bool, frames ...apngFrameSpec) []byte {
	t.Helper()
	encode := func(c color.NRGBA, fw, fh int) (ihdr, idat []byte) {
		img := image.NewNRGBA(image.Rect(0, 0, fw, fh))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		var b bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&b, translucent{img}); err != nil {
			t.Fatal(err)
		}
		data := b.Bytes()[8:]
		for len(data) >= 12 {
			n := binary.BigEndian.Uint32(data)
			kind, chunk := string(data[4:8]), data[8:8+n]
			switch kind {
			case "IHDR":
				ihdr = chunk
			case "IDAT":
				idat = append(idat, chunk...)
			}
			data = data[12+n:]
		}
		return ihdr, idat
	}
	var b bytes.Buffer
	b.Write(pngSignature)
	ihdr, _ := encode(color.NRGBA{}, w, h)
	ihdr = append([]byte(nil), ihdr...)
	writeChunk(&b, "IHDR", ihdr)
	actl := make([]byte, 8)
	binary.BigEndian.PutUint32(actl, uint32(len(frames)))
	writeChunk(&b, "acTL", actl)
	seq := uint32(0)
	if hidden {
		_, idat := encode(color.NRGBA{255, 255, 255, 255}, w, h)
		writeChunk(&b, "IDAT", idat)
	}
	for i, f := range frames {
		fc := make([]byte, 26)
		binary.BigEndian.PutUint32(fc, seq)
		seq++
		binary.BigEndian.PutUint32(fc[4:], uint32(f.w))
		binary.BigEndian.PutUint32(fc[8:], uint32(f.h))
		binary.BigEndian.PutUint32(fc[12:], uint32(f.x))
		binary.BigEndian.PutUint32(fc[16:], uint32(f.y))
		binary.BigEndian.PutUint16(fc[20:], f.delayNum)
		binary.BigEndian.PutUint16(fc[22:], f.delDen)
		fc[24], fc[25] = f.dispose, f.blend
		writeChunk(&b, "fcTL", fc)
		_, idat := encode(f.c, f.w, f.h)
		if i == 0 && !hidden {
			writeChunk(&b, "IDAT", idat)
			continue
		}
		fd := make([]byte, 4, 4+len(idat))
		binary.BigEndian.PutUint32(fd, seq)
		seq++
		writeChunk(&b, "fdAT", append(fd, idat...))
	}
	writeChunk(&b, "IEND", nil)
	return b.Bytes()
}

// translucent has the PNG encoder keep alpha, as every frame of an APNG
// is of the same color type.
type translucent struct{ *image.NRGBA }

func (translucent) Opaque() bool { return false }

// TestAPNGDecoderFrames checks that an animated PNG's frames draw over
// what the ones before left as their disposal and blending say, for as
// long as their delays say, that a default image before the first frame
// control is not a frame, and that a PNG not animated is a frame.
func TestAPNGDecoderFrames(t *testing.T) {
	red, green := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}
	half := color.NRGBA{0, 0, 255, 128}
	data := testAPNG(t, 4, 4, false,
		apngFrameSpec{c: red, w: 4, h: 4, delayNum: 1, delDen: 5},
		// Over the red, then cleared.
		apngFrameSpec{c: green, x: 1, y: 1, w: 2, h: 2, delayNum: 30, dispose: apngDisposeBackground},
		// Blended over what the clearing left.
		apngFrameSpec{c: half, x: 0, y: 0, w: 2, h: 2, blend: apngBlendOver, dispose: apngDisposePrevious},
		// Over what the frame before had under it, replacing it.
		apngFrameSpec{c: half, x: 3, y: 3, w: 1, h: 1, delayNum: 0},
	)
	d, err := NewAPNGDecoder(data)
	if err != nil {
		t.Fatal(err)
	}
	at := func(f VideoFrame, x, y int) color.RGBA { return f.Image.(*image.RGBA).RGBAAt(x, y) }
	type check struct {
		x, y int
		want color.RGBA
	}
	blue := color.RGBA{0, 0, 128, 128}
	steps := []struct {
		delay  time.Duration
		checks []check
	}{
		{200 * time.Millisecond, []check{{0, 0, videoRed}, {3, 3, videoRed}}},
		{300 * time.Millisecond, []check{{1, 1, videoGreen}, {0, 0, videoRed}}},
		{100 * time.Millisecond, []check{{0, 0, blend(videoRed, blue)}, {1, 1, blue}, {2, 2, videoRed}}},
		{100 * time.Millisecond, []check{{0, 0, videoRed}, {1, 1, color.RGBA{}}, {3, 3, blue}}},
	}
	for range 2 {
		for i, s := range steps {
			f, err := d.Next()
			if err != nil {
				t.Fatalf("frame %d: %v", i, err)
			}
			if f.Duration != s.delay {
				t.Errorf("frame %d shows for %v, want %v", i, f.Duration, s.delay)
			}
			for _, c := range s.checks {
				if got := at(f, c.x, c.y); !nearRGBA(got, c.want) {
					t.Errorf("frame %d at %d,%d: %v, want %v", i, c.x, c.y, got, c.want)
				}
			}
		}
		if _, err := d.Next(); err == nil {
			t.Fatal("a frame after the last")
		}
		if err := d.Rewind(); err != nil {
			t.Fatal(err)
		}
	}
	if got := d.(interface{ Duration() time.Duration }).Duration(); got != 700*time.Millisecond {
		t.Errorf("duration %v, want 700ms", got)
	}

	// A default image before the first frame control is no frame.
	d, err = NewAPNGDecoder(testAPNG(t, 2, 2, true, apngFrameSpec{c: green, w: 2, h: 2}))
	if err != nil {
		t.Fatal(err)
	}
	if f, err := d.Next(); err != nil || at(f, 0, 0) != videoGreen {
		t.Fatalf("first frame after a default image: %v", err)
	}
	if _, err := d.Next(); err == nil {
		t.Fatal("the default image was a frame")
	}

	// A PNG not animated.
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 2)))
	d, err = NewAPNGDecoder(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if f, err := d.Next(); err != nil || f.Image.Bounds().Dx() != 3 {
		t.Fatalf("a PNG not animated: %v", err)
	}
	if _, err := NewAPNGDecoder([]byte("GIF89a")); err == nil {
		t.Error("a GIF decoded as a PNG")
	}
}

// TestAPNGDecoderDimensions checks that a PNG whose picture is empty or
// too large for its pixel buffer returns an error instead of panicking.
func TestAPNGDecoderDimensions(t *testing.T) {
	var plain bytes.Buffer
	if err := png.Encode(&plain, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, src := range []struct {
		name string
		data []byte
	}{
		{"plain", plain.Bytes()},
		{"animated", testAPNG(t, 1, 1, false, apngFrameSpec{w: 1, h: 1})},
	} {
		for _, size := range []struct {
			name string
			w, h uint32
		}{
			{"zero width", 0, 1},
			{"zero height", 1, 0},
			{"pixel buffer overflow", 0x7fffffff, 0x7fffffff},
			{"largest dimensions", 0xffffffff, 0xffffffff},
		} {
			t.Run(src.name+"/"+size.name, func(t *testing.T) {
				// Replace only IHDR, including its checksum; keep the frames.
				hdr := append([]byte(nil), src.data[16:29]...)
				binary.BigEndian.PutUint32(hdr, size.w)
				binary.BigEndian.PutUint32(hdr[4:], size.h)
				var b bytes.Buffer
				b.Write(pngSignature)
				writeChunk(&b, "IHDR", hdr)
				b.Write(src.data[33:])
				if _, err := NewAPNGDecoder(b.Bytes()); err == nil {
					t.Fatal("a PNG of an invalid size decoded")
				}
			})
		}
	}
}

// A second IHDR is not a PNG: it must not shrink the picture under
// frames already read, whose disposal would slice outside it.
func TestAPNGDuplicateIHDR(t *testing.T) {
	data := testAPNG(t, 4, 4, false,
		apngFrameSpec{w: 4, h: 4, dispose: apngDisposeBackground},
		apngFrameSpec{x: 0, y: 0, w: 1, h: 1},
	)
	var b bytes.Buffer
	b.Write(data[:8])
	small := append([]byte(nil), data[16:29]...)
	binary.BigEndian.PutUint32(small, 1)
	binary.BigEndian.PutUint32(small[4:], 1)
	rest, seen := data[8:], 0
	for len(rest) >= 12 {
		n := binary.BigEndian.Uint32(rest)
		if string(rest[4:8]) == "fcTL" {
			seen++
			if seen == 2 {
				writeChunk(&b, "IHDR", small)
			}
		}
		b.Write(rest[:12+n])
		rest = rest[12+n:]
	}
	if _, err := NewAPNGDecoder(b.Bytes()); err == nil {
		t.Fatal("a PNG of a second header decoded")
	}
}

// A header claiming a huge picture holds no canvas: the decoder
// retains an RGBA of the claimed size from construction, before any
// frame's pixel data is validated, so the claim itself is capped.
func TestAPNGHugeIHDRRefused(t *testing.T) {
	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	zw.Write([]byte{0, 0, 0, 0, 255})
	zw.Close()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, 16384)
	binary.BigEndian.PutUint32(ihdr[4:], 16384)
	ihdr[8], ihdr[9] = 8, 6
	var b bytes.Buffer
	b.Write(pngSignature)
	writeChunk(&b, "IHDR", ihdr)
	writeChunk(&b, "IDAT", idat.Bytes())
	writeChunk(&b, "IEND", nil)
	if _, err := NewAPNGDecoder(b.Bytes()); err == nil {
		t.Fatal("a PNG claiming 16384x16384 on 75 bytes decoded")
	}
}

// blend is src, premultiplied, over dst.
func blend(dst, src color.RGBA) color.RGBA {
	k := 255 - uint32(src.A)
	f := func(d, s uint8) uint8 { return uint8(uint32(s) + (uint32(d)*k+127)/255) }
	return color.RGBA{f(dst.R, src.R), f(dst.G, src.G), f(dst.B, src.B), f(dst.A, src.A)}
}

func nearRGBA(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return x-y <= 1 || y-x <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

// pictureEngine is a system engine playing frames of solid colors, a
// tenth of a second each, as clock says: it starts on Play.
type pictureEngine struct {
	mu      sync.Mutex
	clock   func() time.Time
	colors  []color.RGBA
	playing bool
	started time.Time
	base    time.Duration
	shown   int
	state   VideoState
	err     error
	loop    bool
	muted   bool
	closed  bool
	wake    func()
	plays   int
	seeks   []time.Duration
	// intervals counts the calls of Interval.
	intervals int
	// readyOnFrame makes the engine ready by its first picture, in
	// Frame, without a wake, as AVFoundation's does.
	readyOnFrame bool
}

func (e *pictureEngine) SetWake(w func()) { e.mu.Lock(); e.wake = w; e.mu.Unlock() }

func (e *pictureEngine) pos(t time.Time) time.Duration {
	p := e.base
	if e.playing && !e.started.IsZero() {
		p += t.Sub(e.started)
	}
	return p
}

func (e *pictureEngine) Frame(time.Time) (VideoPicture, bool, bool) {
	t := e.clock()
	if e.state == VideoLoading {
		if !e.readyOnFrame {
			return VideoPicture{}, false, false
		}
		e.state = VideoReady
	}
	if e.playing && e.started.IsZero() {
		e.started = t
	}
	i := int(e.pos(t) / (100 * time.Millisecond))
	if i >= len(e.colors) {
		i = len(e.colors) - 1
		e.state = VideoEnded
	}
	changed := i != e.shown || e.shown < 0
	e.shown = i
	c := e.colors[i]
	s := &scene.Surface{Format: scene.SurfaceBGRA, Planes: [2]scene.Plane{{Pix: bytes.Repeat([]byte{c.B, c.G, c.R, c.A}, 16), Stride: 16}}}
	return VideoPicture{&videobridge.Picture{Surface: s, W: 4, H: 4, RGBA: func(dst []byte) []byte { return s.RGBA(dst, 4, 4) }}}, changed, true
}

func (e *pictureEngine) Interval() time.Duration    { e.intervals++; return 100 * time.Millisecond }
func (e *pictureEngine) State() (VideoState, error) { return e.state, e.err }
func (e *pictureEngine) Size() (int, int)           { return 4, 4 }
func (e *pictureEngine) Duration() time.Duration {
	return time.Duration(len(e.colors)) * 100 * time.Millisecond
}
func (e *pictureEngine) Position() time.Duration { return e.base }
func (e *pictureEngine) Play() {
	if !e.playing {
		e.started = time.Time{}
	}
	e.playing = true
	e.plays++
}
func (e *pictureEngine) Pause() {
	if e.playing && !e.started.IsZero() {
		e.base = e.pos(e.clock())
	}
	e.playing = false
	e.started = time.Time{}
}
func (e *pictureEngine) Seek(d time.Duration) {
	e.seeks = append(e.seeks, d)
	e.base = d
	e.started = time.Time{}
	e.state = VideoReady
}
func (e *pictureEngine) SetLoop(l bool)        { e.loop = l }
func (e *pictureEngine) SetRate(float64)       {}
func (e *pictureEngine) SetVolume(float64)     {}
func (e *pictureEngine) SetMuted(m bool)       { e.muted = m }
func (e *pictureEngine) Close() error          { e.closed = true; return nil }
func (e *pictureEngine) wakeNow()              { e.mu.Lock(); w := e.wake; e.mu.Unlock(); w() }
func (e *pictureEngine) setState(s VideoState) { e.state = s }

// fail makes the engine fail with err.
func (e *pictureEngine) fail(err error) { e.state, e.err = VideoFailed, err }

// engineTester shows a player of e, which follows the Tester's clock.
func engineTester(e *pictureEngine, muted bool, visible *Signal[bool]) (*VideoPlayer, *Tester, func() color.RGBA) {
	p := NewEngineVideoPlayer(e).SetMuted(muted)
	tt := newTesterWith(func(h *testHost) {
		e.clock = func() time.Time { return h.clock }
	}, func() {
		Show(visible, func() {
			Video(p).Fit(FillBox).Style(style.Width(16), style.Height(16))
		})
	}, 40, 40)
	return p, tt, func() color.RGBA { return tt.Image().RGBAAt(8, 8) }
}

// TestEngineVideo checks that a player of a system's engine plays once a
// Video shows it, shows the engine's pictures as they come due, asking
// for frames at the video's rate, makes a frame when the engine wakes
// it, plays again from the start once ended, holds a muted video that
// goes out of the view and lets one with sound play on, and closes the
// engine.
func TestEngineVideo(t *testing.T) {
	e := &pictureEngine{colors: []color.RGBA{videoRed, videoGreen, videoBlue}, shown: -1, state: VideoLoading}
	if p := NewEngineVideoPlayer(e).SetMuted(true); e.plays != 0 || p.Ready() {
		t.Fatal("played or ready before a Video showed it")
	}
	e = &pictureEngine{colors: e.colors, shown: -1, state: VideoLoading}
	visible := NewSignal(true)
	p, tt, shows := engineTester(e, true, visible)
	if e.plays != 1 || p.Ready() {
		t.Fatalf("shown, loading: %d plays, ready %v", e.plays, p.Ready())
	}
	// AVFoundation would load the asset's tracks for it, on the main
	// thread (#1743).
	tt.Frame()
	if e.intervals != 0 {
		t.Fatalf("Interval asked %d times while loading", e.intervals)
	}
	e.setState(VideoReady)
	if tt.FrameRequested() {
		t.Fatal("loading: a frame asked for")
	}
	e.wakeNow()
	if !tt.FrameRequested() {
		t.Fatal("the engine's wake asked for no frame")
	}
	tt.Frame()
	if got := shows(); got != videoRed || !p.Ready() {
		t.Fatalf("loaded: %v, ready %v", got, p.Ready())
	}
	if w, h := p.Size(); w != 4 || h != 4 {
		t.Fatalf("size %d×%d", w, h)
	}
	// 100 ms after the wake, which ran as the frame began, 16 ms before it.
	if d, ok := tt.NextTimer(); !ok || d != 100*time.Millisecond-16*time.Millisecond {
		t.Fatalf("the next picture due in %v, want 100ms", d)
	}
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Fatalf("100ms on: %v", got)
	}

	// Muted, out of the view: held, then played again once shown.
	visible.Set(false)
	tt.Frame()
	if e.playing {
		t.Fatal("a muted video out of the view plays")
	}
	visible.Set(true)
	tt.Frame()
	if !e.playing || !p.Playing() {
		t.Fatal("a muted video back in the view does not play")
	}
	// With sound, it plays on, unseen.
	p.SetMuted(false)
	visible.Set(false)
	tt.Frame()
	if !e.playing {
		t.Fatal("a video with sound out of the view stopped")
	}
	visible.Set(true)
	tt.Frame()

	// Ended, played again from the start.
	tt.Advance(time.Second)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoBlue || !p.Ended() || p.Playing() {
		t.Fatalf("at the end: %v, ended %v, playing %v", got, p.Ended(), p.Playing())
	}
	p.Play()
	tt.Frame()
	if len(e.seeks) == 0 || e.seeks[len(e.seeks)-1] != 0 || !p.Playing() {
		t.Fatalf("played again: seeks %v, playing %v", e.seeks, p.Playing())
	}
	if got := shows(); got != videoRed {
		t.Fatalf("played again: %v", got)
	}

	p.Close()
	if !e.closed {
		t.Fatal("the engine did not close")
	}
	tt.Frame()
}

// TestEngineVideoReadyByFrame checks that a video whose engine became
// ready by the picture the frame took, with no wake, asks for the next.
func TestEngineVideoReadyByFrame(t *testing.T) {
	e := &pictureEngine{colors: []color.RGBA{videoRed, videoGreen}, shown: -1, state: VideoLoading, readyOnFrame: true}
	p, tt, shows := engineTester(e, true, NewSignal(true))
	t.Cleanup(p.Close)
	tt.Frame()
	if got := shows(); got != videoRed || !p.Ready() {
		t.Fatalf("first picture: %v, ready %v", got, p.Ready())
	}
	d, ok := tt.NextTimer()
	if !ok || d > 100*time.Millisecond {
		t.Fatalf("the next picture due in %v, %v: want within 100ms", d, ok)
	}
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Fatalf("100ms on: %v", got)
	}
}

// TestEngineVideoBuiltOutOfSight checks that a frame made while none of
// the window shows, as keys typed into a window that another covers make
// one, leaves the video to go on once the window shows: muted or not, it
// goes on rather than stand still for good while its sound plays on.
func TestEngineVideoBuiltOutOfSight(t *testing.T) {
	for _, muted := range []bool{false, true} {
		e := &pictureEngine{colors: []color.RGBA{videoRed, videoGreen, videoBlue}, shown: -1, state: VideoLoading, readyOnFrame: true}
		p, tt, shows := engineTester(e, muted, NewSignal(true))
		tt.Frame()
		if got := shows(); got != videoRed || !p.Ready() {
			t.Fatalf("muted %v, first picture: %v, ready %v", muted, got, p.Ready())
		}
		tt.SetWindowHidden(true)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		tt.SetWindowHidden(false)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		if !e.playing || shows() == videoRed {
			t.Fatalf("muted %v, shown again: playing %v, showing %v", muted, e.playing, shows())
		}
		p.Close()
	}
}

// seekingDecoder is a decoder of solid frames of 100 ms each that seeks
// to a frame at once, counting the frames it decodes after its last seek.
type seekingDecoder struct {
	colors []color.RGBA
	next   int
	mu     sync.Mutex
	// sought is the frames decoded since the last Seek. The goroutine
	// decoding ahead may be decoding a frame as the player seeks, which
	// the seek waits for: counting from Seek leaves it out.
	sought int
}

func (d *seekingDecoder) Next() (VideoFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.next >= len(d.colors) {
		return VideoFrame{}, io.EOF
	}
	d.sought++
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		c := d.colors[d.next]
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	d.next++
	return VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (d *seekingDecoder) Rewind() error { d.mu.Lock(); d.next = 0; d.mu.Unlock(); return nil }

func (d *seekingDecoder) Seek(at time.Duration) (time.Duration, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next = min(int(at/(100*time.Millisecond)), len(d.colors)-1)
	d.sought = 0
	return time.Duration(d.next) * 100 * time.Millisecond, nil
}

func (d *seekingDecoder) Duration() time.Duration {
	return time.Duration(len(d.colors)) * 100 * time.Millisecond
}

func (d *seekingDecoder) decodedSinceSeek() int { d.mu.Lock(); defer d.mu.Unlock(); return d.sought }

// TestVideoSeeker checks that a player seeks a VideoSeeker at once,
// decoding the frame it goes to alone, rather than every frame before it.
func TestVideoSeeker(t *testing.T) {
	colors := make([]color.RGBA, 50)
	for i := range colors {
		colors[i] = videoRed
	}
	colors[42], colors[49] = videoGreen, videoBlue
	d := &seekingDecoder{colors: colors}
	p, err := NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	tt, _, shows := videoTester(p, NewSignal(true))
	decodedAhead(t, p, 2)
	// Paused, the player decodes nothing ahead after the seek.
	p.Pause()
	p.Seek(4250 * time.Millisecond)
	tt.Frame()
	if got, pos := shows(), p.Position(); got != videoGreen || pos != 4250*time.Millisecond {
		t.Fatalf("sought to 4.25s: %v at %v", got, pos)
	}
	if n := d.decodedSinceSeek(); n > 1 {
		t.Errorf("seeking decoded %d frames", n)
	}
	p.Play()
	p.Seek(time.Hour)
	tt.Frame()
	if got, pos := shows(), p.Position(); got != videoBlue || pos != 5*time.Second || !p.Ended() {
		t.Fatalf("sought past the end: %v at %v, ended %v", got, pos, p.Ended())
	}
}

// slowDecoder decodes 1×1 frames of the colors given, each a tenth of a
// second, those after the first only as the test lets it.
type slowDecoder struct {
	colors []color.RGBA
	next   int
	gate   chan struct{}
	closed atomic.Bool
}

func (d *slowDecoder) Next() (VideoFrame, error) {
	if d.next >= len(d.colors) {
		return VideoFrame{}, io.EOF
	}
	if d.next > 0 {
		<-d.gate
	}
	c := d.colors[d.next]
	d.next++
	img := &image.RGBA{Pix: []uint8{c.R, c.G, c.B, c.A}, Stride: 4, Rect: image.Rect(0, 0, 1, 1)}
	return VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (d *slowDecoder) Rewind() error { d.next = 0; return nil }
func (d *slowDecoder) Close() error  { d.closed.Store(true); return nil }

// TestVideoDropsLateFrames checks that a decoder slower than the display
// delays no frame: the window waits for the frame due without asking for
// frames meanwhile, the decoder wakes it as it has one, and of the frames
// that came due meanwhile only the last shows, at the time the clock puts
// the video at, rather than each in turn behind it.
func TestVideoDropsLateFrames(t *testing.T) {
	gate := make(chan struct{}, 8)
	d := &slowDecoder{colors: []color.RGBA{videoRed, videoGreen, videoBlue, videoWhite}, gate: gate}
	p, err := NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	tt, _, shows := videoTester(p, NewSignal(true))
	// The second frame is due, but not decoded: the window waits for it.
	d0, _ := tt.NextTimer()
	start := tt.now.Add(d0 - 100*time.Millisecond) // when the first frame showed
	tt.Advance(d0 - 16*time.Millisecond)           // the frame asked for, on time
	tt.Advance(150*time.Millisecond - 16*time.Millisecond)
	if _, timer := tt.NextTimer(); shows() != videoRed || tt.FrameRequested() || timer {
		t.Fatalf("waiting for the decoder: %v, asked for a frame %v, a timer set %v", shows(), tt.FrameRequested(), timer)
	}
	gate <- struct{}{}
	gate <- struct{}{}
	wait.Until(t, "the decoder to wake the window", tt.h.pending)
	decodedAhead(t, p, 2)
	tt.Frame()
	// At 250 ms the third frame shows, the second passed over unshown, and
	// the fourth is due at 300 ms.
	if got := shows(); got != videoBlue {
		t.Fatalf("after the decoder caught up: %v", got)
	}
	if d, ok := tt.NextTimer(); !ok || tt.now.Add(d).Sub(start) != 300*time.Millisecond {
		t.Errorf("the next frame is due at %v", tt.now.Add(d).Sub(start))
	}
	// Closed while the decoder waits for the fourth frame, the player
	// closes the decoder once it decoded it.
	p.Close()
	close(gate)
	wait.Until(t, "the decoder to close", d.closed.Load)
}

// TestVideoDropsSuspendedTime checks that a video whose window made no
// frame for well past the one it asked for, as when the process stops
// with the window showing (App Nap, the machine asleep), shows the frame
// that came due and goes on from it at its own pace, rather than racing
// through frames to where the clock puts it; that a frame made a little
// late still counts its time; and that a window slower than the video
// still moves it on a frame each time it makes one.
func TestVideoDropsSuspendedTime(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue).SetLoop(true)
	tt, _, shows := videoTester(p, NewSignal(true))
	// at moves the Tester's clock to d after now and makes the frame
	// there, running what came due.
	at := func(d time.Duration) {
		tt.now = tt.now.Add(d - 16*time.Millisecond)
		tt.Frame()
	}
	start := tt.now
	decodedAhead(t, p, 2)
	at(150 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Fatalf("playing: %v", got)
	}
	// The frame due at 200 ms comes a minute late, with no SurfaceHidden
	// or SurfaceShown between.
	decodedAhead(t, p, 2)
	at(time.Minute + 50*time.Millisecond)
	resumed := tt.now
	if d, ok := tt.NextTimer(); shows() != videoBlue || p.Position() != 200*time.Millisecond || !ok || d != 100*time.Millisecond {
		t.Fatalf("after the suspension: %v at %v, the next frame due in %v: want blue at 200ms, 100ms", shows(), p.Position(), d)
	}
	decodedAhead(t, p, 2)
	at(99 * time.Millisecond)
	if got := shows(); got != videoBlue {
		t.Fatalf("after the suspension, before the next frame is due: %v", got)
	}
	at(time.Millisecond)
	if got := shows(); got != videoRed || tt.now.Sub(resumed) != 100*time.Millisecond {
		t.Fatalf("after the suspension, the next frame: %v", got)
	}

	// A frame 30 ms late, as one waiting for the display, counts the 30
	// ms: the next is due 70 ms after it.
	decodedAhead(t, p, 2)
	at(130 * time.Millisecond)
	if d, ok := tt.NextTimer(); shows() != videoGreen || !ok || d != 70*time.Millisecond {
		t.Fatalf("a frame 30ms late: %v, the next due in %v: want green, 70ms", shows(), d)
	}

	// Each frame 150 ms late, as a main thread busy that long: each shows
	// the next frame of the video.
	for i, want := range []color.RGBA{videoBlue, videoRed, videoGreen, videoBlue} {
		decodedAhead(t, p, 2)
		d, _ := tt.NextTimer()
		at(d + 150*time.Millisecond)
		if got := shows(); got != want {
			t.Fatalf("frame %d, 150ms late: %v, want %v", i, got, want)
		}
	}
	_ = start
}
