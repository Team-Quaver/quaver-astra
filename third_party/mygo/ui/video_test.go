package ui

import (
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"io"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/videobridge"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

var (
	videoRed   = color.RGBA{255, 0, 0, 255}
	videoGreen = color.RGBA{0, 255, 0, 255}
	videoBlue  = color.RGBA{0, 0, 255, 255}
	videoWhite = color.RGBA{255, 255, 255, 255}
)

// solidGIF returns a GIF of 4×4 frames of solid colors, each showing for
// delay hundredths of a second.
func solidGIF(t *testing.T, delay int, colors ...color.RGBA) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{Width: 4, Height: 4}}
	for _, c := range colors {
		f := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{c})
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, delay)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// newVideo returns a player of a GIF of solid colors, a tenth of a second
// each, closed as the test ends.
func newVideo(t *testing.T, colors ...color.RGBA) *VideoPlayer {
	t.Helper()
	d, err := NewGIFDecoder(solidGIF(t, 10, colors...))
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// videoTester shows p, 4×4 pixels, as 16×16 DIPs, while visible: shows
// returns the color at its middle.
func videoTester(p *VideoPlayer, visible *Signal[bool]) (tt *Tester, el *Element, shows func() color.RGBA) {
	el = new(Element)
	tt = NewTester(func() {
		Show(visible, func() {
			Video(p).Fit(FillBox).Style(style.Width(16), style.Height(16)).Ref(el)
		})
	}, 40, 40)
	return tt, el, func() color.RGBA { return tt.Image().RGBAAt(8, 8) }
}

// decodedAhead waits for the goroutine decoding p to have n frames ready.
func decodedAhead(t *testing.T, p *VideoPlayer, n int) {
	t.Helper()
	wait.Until(t, "the frames decoded ahead", func() bool { return p.frames != nil && len(p.frames) >= n })
}

// TestGIFDecoderFrames checks that a GIF's frames draw over what the ones
// before left as their disposal says, with their transparent pixels
// showing what is under them, for as long as their delays say, and that
// the decoder starts over after Rewind.
func TestGIFDecoderFrames(t *testing.T) {
	transparent := color.RGBA{}
	full := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{videoRed})
	// Green over the top left, but for a transparent pixel at 1,1.
	corner := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{videoGreen, transparent})
	corner.SetColorIndex(1, 1, 1)
	low := image.NewPaletted(image.Rect(2, 2, 4, 4), color.Palette{videoBlue})
	dot := image.NewPaletted(image.Rect(3, 0, 4, 1), color.Palette{videoWhite})
	g := &gif.GIF{
		Config:   image.Config{Width: 4, Height: 4},
		Image:    []*image.Paletted{full, corner, low, dot},
		Delay:    []int{0, 5, 20, 1},
		Disposal: []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	d, err := NewGIFDecoder(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	type px struct {
		x, y int
		c    color.RGBA
	}
	frames := []struct {
		d    time.Duration
		want []px
	}{
		{100 * time.Millisecond, []px{{0, 0, videoRed}, {3, 3, videoRed}}},
		{50 * time.Millisecond, []px{{0, 0, videoGreen}, {1, 1, videoRed}, {3, 3, videoRed}}},
		// The green corner went, leaving nothing; blue covers the bottom
		// right.
		{200 * time.Millisecond, []px{{0, 0, transparent}, {1, 1, transparent}, {3, 3, videoBlue}, {3, 0, videoRed}}},
		// The blue went back to what was under it.
		{100 * time.Millisecond, []px{{3, 0, videoWhite}, {3, 3, videoRed}, {0, 0, transparent}}},
	}
	check := func(round int) {
		for i, want := range frames {
			f, err := d.Next()
			if err != nil {
				t.Fatalf("round %d, frame %d: %v", round, i, err)
			}
			if f.Duration != want.d {
				t.Errorf("round %d, frame %d shows for %v, want %v", round, i, f.Duration, want.d)
			}
			img := f.Image.(*image.RGBA)
			for _, p := range want.want {
				if got := img.RGBAAt(p.x, p.y); got != p.c {
					t.Errorf("round %d, frame %d at %d,%d: %v, want %v", round, i, p.x, p.y, got, p.c)
				}
			}
		}
		if _, err := d.Next(); err != io.EOF {
			t.Errorf("round %d: after the last frame, %v", round, err)
		}
	}
	check(1)
	if err := d.Rewind(); err != nil {
		t.Fatal(err)
	}
	check(2)

	if _, err := NewGIFDecoder([]byte("GIF89a, not quite")); err == nil {
		t.Error("data that is no GIF decoded")
	}
}

// A logical screen claiming a huge picture holds no canvas: the
// decoder retains an RGBA of the logical size, so the claim itself
// is capped before it is allocated.
func TestGIFHugeScreenRefused(t *testing.T) {
	data := solidGIF(t, 10, videoRed)
	binary.LittleEndian.PutUint16(data[6:], 16384)
	binary.LittleEndian.PutUint16(data[8:], 16384)
	if _, err := NewGIFDecoder(data); err == nil {
		t.Fatal("a GIF claiming a 16384x16384 screen decoded")
	}
}

// TestGIFDecoderEndsEarly checks that a GIF that ends early, with no
// trailer or cut off in a frame, plays the frames it has whole, as
// browsers do, and that one with no whole frame is an error.
func TestGIFDecoderEndsEarly(t *testing.T) {
	data := solidGIF(t, 10, videoRed, videoGreen, videoBlue)
	for _, tc := range []struct {
		name string
		data []byte
		want []color.RGBA
	}{
		{"no trailer", data[:len(data)-1], []color.RGBA{videoRed, videoGreen, videoBlue}},
		// Without the last frame's block terminator and a byte of its
		// pixels.
		{"cut off in the last frame", data[:len(data)-3], []color.RGBA{videoRed, videoGreen}},
	} {
		d, err := NewGIFDecoder(tc.data)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		for i, want := range tc.want {
			f, err := d.Next()
			if err != nil {
				t.Fatalf("%s, frame %d: %v", tc.name, i, err)
			}
			if got := f.Image.(*image.RGBA).RGBAAt(1, 1); got != want {
				t.Errorf("%s, frame %d: %v, want %v", tc.name, i, got, want)
			}
		}
		if _, err := d.Next(); err != io.EOF {
			t.Errorf("%s: after %d frames, %v", tc.name, len(tc.want), err)
		}
	}
	if _, err := NewGIFDecoder(data[:40]); err == nil {
		t.Error("a GIF cut off in its first frame decoded")
	}
}

// TestGIFDecoderPixelsPastColors checks that a GIF whose pixels point past
// its color table plays, those pixels black, as Chrome draws them, where
// image/gif decodes none of it.
func TestGIFDecoderPixelsPastColors(t *testing.T) {
	// A 2×2 frame of pixels 0 to 3, its color table red and green.
	var px bytes.Buffer
	w := lzw.NewWriter(&px, lzw.LSB, 2)
	w.Write([]byte{0, 1, 2, 3})
	w.Close()
	frame := func(table []byte) []byte {
		b := []byte{0x2c, 0, 0, 0, 0, 2, 0, 2, 0, 0}
		if table != nil {
			b[9] = 0x80
			b = append(b, table...)
		}
		b = append(b, 2, byte(px.Len()))
		b = append(b, px.Bytes()...)
		return append(b, 0)
	}
	colors := []byte{255, 0, 0, 0, 255, 0}
	screen := []byte("GIF89a\x02\x00\x02\x00\x00\x00\x00")
	global := append(append([]byte{}, screen...), colors...)
	global[10] = 0x80
	black := color.RGBA{0, 0, 0, 255}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"global color table", append(append(global, frame(nil)...), 0x3b)},
		{"local color table", append(append(append([]byte{}, screen...), frame(colors)...), 0x3b)},
	} {
		d, err := NewGIFDecoder(tc.data)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		f, err := d.Next()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		pic := f.Image.(*image.RGBA)
		for i, want := range []color.RGBA{videoRed, videoGreen, black, black} {
			if got := pic.RGBAAt(i%2, i/2); got != want {
				t.Errorf("%s: pixel %d is %v, want %v", tc.name, i, got, want)
			}
		}
	}
}

// TestVideoPlays checks that a video shows each frame as it comes due,
// waking the window with After rather than asking for every frame of the
// display, and that it ends at its last frame, or plays again when it
// loops.
// A video plays at the pace of its frames, the Tester's clock moving it,
// and loops; each frame that comes due paints the video's element alone:
// no binding runs and nothing lays out.
func TestVideoPlays(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	p.SetLoop(true)
	visible := NewSignal(true)
	tt, _, shows := videoTester(p, visible)
	if got := shows(); got != videoRed {
		t.Fatalf("first: %v", got)
	}
	decodedAhead(t, p, 1)
	before := tt.Stats()
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Fatalf("after 100 ms: %v", got)
	}
	s := tt.Stats()
	if d := s.Bindings - before.Bindings; d != 0 {
		t.Errorf("a frame of the video ran %d bindings", d)
	}
	if d := s.Measured - before.Measured + s.Arranged - before.Arranged; d != 0 {
		t.Errorf("a frame of the video laid out %d nodes", d)
	}
	// The video, and its ancestors, which copy what else they hold: the
	// root and the Show's place.
	if d := s.Painted - before.Painted; d > 3 {
		t.Errorf("a frame of the video painted %d nodes, want the video and its ancestors", d)
	}
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoBlue {
		t.Fatalf("after 200 ms: %v", got)
	}
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoRed || !p.Playing() {
		t.Fatalf("looped: %v, playing %v", got, p.Playing())
	}
}

// A video that does not loop ends at its last frame; Play plays it again.
func TestVideoEnds(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen)
	tt, _, shows := videoTester(p, NewSignal(true))
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	wait.Until(t, "the end decoded", func() bool { return len(p.frames) >= 1 })
	tt.Advance(100 * time.Millisecond)
	if !p.Ended() || p.Playing() || shows() != videoGreen {
		t.Fatalf("at the end: ended %v, playing %v, shows %v", p.Ended(), p.Playing(), shows())
	}
	ended := Untrack(func() bool { return p.Ended() })
	p.Play()
	tt.Frame()
	if !ended || p.Ended() || shows() != videoRed {
		t.Errorf("played again: ended %v, shows %v", p.Ended(), shows())
	}
}

// Paused, a video holds its frame, and its signals tell bindings.
func TestVideoPause(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	tt, _, shows := videoTester(p, NewSignal(true))
	var label string
	Effect(func() {
		label = "Pause"
		if !p.IsPlaying() {
			label = "Play"
		}
	})
	p.Pause()
	decodedAhead(t, p, 0)
	tt.Advance(time.Second)
	if shows() != videoRed || label != "Play" {
		t.Errorf("paused: shows %v, label %q", shows(), label)
	}
	p.Play()
	tt.Frame()
	if label != "Pause" {
		t.Errorf("playing: label %q", label)
	}
}

// A video no element shows holds still, and goes on from there as one
// shows it again.
func TestVideoStopsWhileHidden(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	visible := NewSignal(true)
	tt, _, shows := videoTester(p, visible)
	visible.Set(false)
	tt.Advance(time.Second)
	if pos := p.Position(); pos != 0 {
		t.Errorf("hidden, it moved to %v", pos)
	}
	visible.Set(true)
	tt.Frame()
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Errorf("shown again, after 100 ms: %v", got)
	}
}

// While the desktop asks for less motion, a decoder's video shows its
// first frame and does not play.
func TestVideoReduceMotion(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	tt, _, shows := videoTester(p, NewSignal(true))
	tt.SetReduceMotion(true)
	tt.Advance(500 * time.Millisecond)
	if got := shows(); got != videoRed {
		t.Errorf("for less motion: %v", got)
	}
}

// Seek shows the frame at a time, and goes on from there.
func TestVideoSeek(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	tt, _, shows := videoTester(p, NewSignal(true))
	p.Seek(150 * time.Millisecond)
	tt.Frame()
	if got := shows(); got != videoGreen {
		t.Errorf("at 150 ms: %v", got)
	}
	if pos := p.Position(); pos < 150*time.Millisecond || pos > 200*time.Millisecond {
		t.Errorf("position %v", pos)
	}
}

// Bitmap.Update paints the Images showing the bitmap, and nothing else.
func TestBitmapUpdate(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	b := NewBitmap(img)
	tt := NewTester(func() {
		Column().Children(func() {
			Text("caption")
			Image(b).Fit(FillBox).Style(style.Width(16), style.Height(16))
		})
	}, 120, 80)
	before := tt.Stats()
	red := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(red.Pix); i += 4 {
		copy(red.Pix[i:], []byte{255, 0, 0, 255})
	}
	b.Update(red)
	tt.Frame()
	s := tt.Stats()
	// The image and its ancestors (the root, the column), which copy the
	// caption.
	if d := s.Painted - before.Painted; d != 3 || s.Reused == before.Reused {
		t.Errorf("an update painted %d nodes, reused %d", d, s.Reused-before.Reused)
	}
	if d := s.Bindings - before.Bindings + s.Measured - before.Measured; d != 0 {
		t.Errorf("an update ran %d bindings and measures", d)
	}
	// The middle of the image, under the caption as tall as the system's
	// text makes it.
	caption, _ := tt.Find("caption")
	if got := tt.Image().RGBAAt(8, int(caption.Y+caption.H)+8); got != videoRed {
		t.Errorf("shows %v", got)
	}
}

// NewVideoPlayer reports a decoder that fails at once.
func TestNewVideoPlayerErrors(t *testing.T) {
	if _, err := NewVideoPlayer(failingDecoder{io.ErrUnexpectedEOF}); err == nil {
		t.Error("no error")
	}
}

type failingDecoder struct{ err error }

func (d failingDecoder) Next() (VideoFrame, error) { return VideoFrame{}, d.err }
func (d failingDecoder) Rewind() error             { return nil }

// A video whose window is out of sight holds still, and goes on from
// there as it shows again; one the desktop asked for less motion for
// plays again as it no longer does.
func TestVideoHeldOutOfSight(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	tt, _, shows := videoTester(p, NewSignal(true))
	tt.SetWindowHidden(true)
	at := p.Position()
	tt.Advance(time.Second)
	if pos := p.Position(); pos != at {
		t.Errorf("out of sight, it moved from %v to %v", at, pos)
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Errorf("in sight again, after 100 ms: %v", got)
	}

	q := newVideo(t, videoRed, videoGreen, videoBlue)
	tt, _, shows = videoTester(q, NewSignal(true))
	tt.SetReduceMotion(true)
	tt.Advance(time.Second)
	tt.SetReduceMotion(false)
	tt.Frame()
	decodedAhead(t, q, 1)
	tt.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Errorf("with motion again, after 100 ms: %v", got)
	}
}

// A window's surface may report it out of sight until it is on screen,
// with no event as it comes into sight (macOS's occlusion state as a
// window first shows): a video goes by the events, and plays.
func TestVideoPlaysAsSurfaceReportsOutOfSightFirst(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	visible := NewSignal(false)
	var plat *testPlatform
	tt := newTesterWith(func(h *testHost) { plat = &h.plat }, func() {
		// In sight, as the window is before it shows.
		Current().WindowHidden()
		plat.hidden = true // the surface says out of sight, with no event
		Show(visible, func() {
			Video(p).Fit(FillBox).Style(style.Width(16), style.Height(16))
		})
	}, 40, 40)
	visible.Set(true)
	tt.Frame()
	decodedAhead(t, p, 1)
	tt.Advance(100 * time.Millisecond)
	if got := tt.Image().RGBAAt(8, 8); got != videoGreen {
		t.Errorf("after 100 ms: %v", got)
	}
}

// A video two windows show moves on through the other as one closes, and
// through one in sight before one out of it.
func TestVideoAnyWindow(t *testing.T) {
	p := newVideo(t, videoRed, videoGreen, videoBlue)
	a, _, _ := videoTester(p, NewSignal(true))
	b, _, shows := videoTester(p, NewSignal(true))
	if p.e != a.e {
		t.Fatal("the first window does not move it on")
	}
	a.SetWindowHidden(true)
	if p.e != b.e {
		t.Fatal("the window out of sight moves it on, the other in sight")
	}
	a.SetWindowHidden(false)
	a.e.close()
	if p.e != b.e {
		t.Fatal("the window left does not move it on")
	}
	b.Frame()
	decodedAhead(t, p, 1)
	b.Advance(100 * time.Millisecond)
	if got := shows(); got != videoGreen {
		t.Errorf("after 100 ms in the window left: %v", got)
	}
	b.e.close()
	if p.e != nil || len(p.in) != 0 {
		t.Errorf("with no window, %v moves it on", p.e)
	}
}

// fakeEngine is a system's player that only counts.
type fakeEngine struct{ playing bool }

func (f *fakeEngine) SetWake(func()) {}
func (f *fakeEngine) Frame(time.Time) (VideoPicture, bool, bool) {
	return VideoPicture{}, false, false
}
func (f *fakeEngine) Interval() time.Duration    { return 0 }
func (f *fakeEngine) State() (VideoState, error) { return VideoReady, nil }
func (f *fakeEngine) Size() (int, int)           { return 0, 0 }
func (f *fakeEngine) Duration() time.Duration    { return 0 }
func (f *fakeEngine) Position() time.Duration    { return 0 }
func (f *fakeEngine) Play()                      { f.playing = true }
func (f *fakeEngine) Pause()                     { f.playing = false }
func (f *fakeEngine) Seek(time.Duration)         {}
func (f *fakeEngine) SetLoop(bool)               {}
func (f *fakeEngine) SetRate(float64)            {}
func (f *fakeEngine) SetVolume(float64)          {}
func (f *fakeEngine) SetMuted(bool)              {}
func (f *fakeEngine) Close() error               { return nil }

// A system's video with sound plays on while its window is out of sight;
// a muted one holds still then, and while the desktop asks for less
// motion.
func TestEngineVideoMutedHolds(t *testing.T) {
	f := &fakeEngine{}
	p := NewEngineVideoPlayer(f)
	t.Cleanup(p.Close)
	tt, _, _ := videoTester(p, NewSignal(true))
	if !f.playing {
		t.Fatal("shown, it does not play")
	}
	tt.SetWindowHidden(true)
	if !f.playing {
		t.Error("with sound, out of sight, it stopped")
	}
	p.SetMuted(true)
	if f.playing {
		t.Error("muted, out of sight, it plays")
	}
	tt.SetWindowHidden(false)
	if !f.playing {
		t.Error("muted, in sight, it does not play")
	}
	tt.SetReduceMotion(true)
	if f.playing {
		t.Error("muted, for less motion, it plays")
	}
	p.SetMuted(false)
	if !f.playing {
		t.Error("with sound, for less motion, it does not play")
	}
}

// endedEngine is a system's player at its end, whose picture after a seek
// comes only on the fifth look for it, with no wake, as Media
// Foundation's of a paused video may.
type endedEngine struct {
	fakeEngine
	state VideoState
	looks int
	gave  bool
}

func (e *endedEngine) State() (VideoState, error) { return e.state, nil }
func (e *endedEngine) Seek(time.Duration) {
	e.state, e.looks = VideoReady, 0
}
func (e *endedEngine) Frame(time.Time) (VideoPicture, bool, bool) {
	pic := VideoPicture{&videobridge.Picture{W: 4, H: 4}}
	if e.state == VideoEnded || e.gave {
		return pic, false, true
	}
	e.looks++
	e.gave = e.looks == 5
	return pic, e.gave, true
}

// TestEngineVideoPlayAgainPaused checks that Play, on a system's video
// at its end, then Pause at once, shows the picture at its start: the
// player looks for it as after a Seek, though no wake comes for it.
func TestEngineVideoPlayAgainPaused(t *testing.T) {
	e := &endedEngine{state: VideoEnded}
	p := NewEngineVideoPlayer(e)
	t.Cleanup(p.Close)
	tt, _, _ := videoTester(p, NewSignal(true))
	tt.Frame()
	if !p.Ended() {
		t.Fatal("the engine at its end, the video has not ended")
	}
	p.Play()
	p.Pause()
	for i := 0; i < 30 && !e.gave; i++ {
		tt.Frame()
	}
	if !e.gave {
		t.Fatalf("played again and paused, the player looked for the picture at the start %d times in 30 frames, and stopped", e.looks)
	}
}

// recorderDecoder decodes the frames of a view a Recorder makes, which
// uses the signals' graph as plugins/render's compositions do: a frame
// for each color, a tenth of a second each.
type recorderDecoder struct {
	colors []color.RGBA
	next   int
	r      *Recorder
	color  *Signal[color.RGBA]
}

func (d *recorderDecoder) Next() (VideoFrame, error) {
	if d.next == len(d.colors) {
		return VideoFrame{}, io.EOF
	}
	if d.r == nil {
		d.color = NewSignal(d.colors[0])
		d.r = NewRecorder(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(4), style.Height(4), style.Background(style.RGB(d.color.Get().R, d.color.Get().G, d.color.Get().B)))
			}))
		}, RecorderOptions{Width: 4, Height: 4})
	}
	c := d.colors[d.next]
	d.next++
	d.r.Frame(time.Duration(d.next)*100*time.Millisecond, func() { d.color.Set(c) })
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = []byte{c.R, c.G, c.B, c.A}[i%4]
	}
	return VideoFrame{Image: img, Duration: 100 * time.Millisecond}, nil
}

func (d *recorderDecoder) Rewind() error {
	d.next = 0
	return nil
}

func (d *recorderDecoder) Close() error {
	if d.r != nil {
		d.r.Close()
	}
	return nil
}

// TestVideoOfRecorderInTester plays a video whose frames a Recorder makes
// in a Tester, with no window's main thread to run the Recorder's work:
// the decoder decodes only while the player waits for it, and closes as
// the player does, never using the signals' graph while the test does
// (go test -race).
func TestVideoOfRecorderInTester(t *testing.T) {
	d := &recorderDecoder{colors: []color.RGBA{videoRed, videoGreen, videoBlue}}
	p, err := NewVideoPlayer(d)
	if err != nil {
		t.Fatal(err)
	}
	if !p.dec.graph {
		t.Fatal("the decoder's frames use the graph, unseen")
	}
	tt, _, shows := videoTester(p, NewSignal(true))
	for _, want := range []color.RGBA{videoGreen, videoBlue} {
		tt.Advance(100 * time.Millisecond)
		if got := shows(); got != want {
			t.Errorf("shows %v, want %v", got, want)
		}
	}
	p.Close()
	if d.r != nil && !d.r.closed {
		t.Error("the decoder is not closed as the player is")
	}
	tt.Frame()
}

type closeTrackEngine struct {
	endedEngine
	closed chan struct{}
	wake   func()
}

func (e *closeTrackEngine) SetWake(fn func()) { e.wake = fn }
func (e *closeTrackEngine) Close() error {
	select {
	case <-e.closed:
	default:
		close(e.closed)
	}
	return nil
}

// TestEngineVideoPlayerClosedOnGC checks that an unclosed system video player
// mounted in an unclosed Tester is collected once unreachable and closes its
// underlying VideoEngine.
func TestEngineVideoPlayerClosedOnGC(t *testing.T) {
	closed := make(chan struct{})
	wp := func() weak.Pointer[VideoPlayer] {
		e := &closeTrackEngine{state: VideoReady, closed: closed}
		p := NewEngineVideoPlayer(e)
		tt := NewTester(func() { Video(p) }, 160, 90)
		tt.Frame()
		return weak.Make(p)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		select {
		case <-closed:
			if wp.Value() != nil {
				runtime.GC()
			}
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("dropped VideoPlayer did not close its engine (player still live: %v)", wp.Value() != nil)
}
