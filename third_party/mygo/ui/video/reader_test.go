package video

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The readers' samples, embedded: on phones' simulators the test runs
// without the package's directory.
var (
	//go:embed testdata/frames.mp4
	framesMP4 []byte
	//go:embed testdata/frames-rotated.mov
	framesRotatedMOV []byte
	//go:embed testdata/longer-sound.mp4
	longerSoundMP4 []byte
)

// luma is the mean luma of a picture's middle row.
func luma(img *ui.YUVImage) int {
	row := img.Planes[0][img.Height/2*img.Strides[0]:]
	sum := 0
	for x := range img.Width {
		sum += int(row[x])
	}
	return sum / img.Width
}

func openReader(t *testing.T, name string, data []byte, o ReaderOptions) *Reader {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := NewReader(path, o)
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

// frames.mp4 is 2 s at 30 fps, 64×48, each frame of luma 4 times its
// number (geq lum N*4, which x264 keeps within a step), with B-frames and
// a keyframe every 15 frames.
func frameOf(img *ui.YUVImage) int {
	return (luma(img) + 2) / 4
}

func TestReaderFrames(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{})
	if w, h := r.Size(); w != 64 || h != 48 {
		t.Fatalf("size %d×%d, want 64×48", w, h)
	}
	if d := r.Duration(); d < 1990*time.Millisecond || d > 2010*time.Millisecond {
		t.Errorf("duration %v, want 2s", d)
	}
	if fps := r.FrameRate(); fps < 29.9 || fps > 30.1 {
		t.Errorf("frame rate %v, want 30", fps)
	}
	at := func(n int) time.Duration { return time.Duration(n) * time.Second / 30 }
	// In order, as an export reads, then back, and far ahead.
	for _, n := range []int{0, 1, 2, 3, 10, 14, 15, 16, 29, 5, 45, 59, 20} {
		img, start, err := r.Frame(at(n) + time.Millisecond)
		if err != nil {
			t.Fatalf("frame %d: %v", n, err)
		}
		if got := frameOf(img); got != n {
			t.Errorf("at frame %d's time: got frame %d (luma %d)", n, got, luma(img))
		}
		if d := start - at(n); d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("frame %d starts at %v, want %v", n, start, at(n))
		}
	}
	// Past the end: the last frame.
	img, _, err := r.Frame(5 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got := frameOf(img); got != 59 {
		t.Errorf("past the end: frame %d, want 59", got)
	}
	// The same picture again.
	again, _, err := r.Frame(5*time.Second + time.Millisecond)
	if err != nil || again != img {
		t.Errorf("asked again: %p, %v; want the same picture %p", again, err, img)
	}
}

// Keyframes gives the keyframes' pictures, in order, scaled as Frame's
// are: frames.mp4's 0, 15, 30 and 45 where the system decodes keyframes
// alone, else Frame's every KeyframeSpacing. It stops as fn says, and
// Frame goes on after it.
func TestReaderKeyframes(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{MaxWidth: 32})
	var frames []int
	var times []time.Duration
	err := r.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
		if img.Width != 32 || img.Height != 24 {
			t.Errorf("a keyframe of %d×%d, want 32×24", img.Width, img.Height)
		}
		frames = append(frames, frameOf(img))
		times = append(times, at)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []int{0}
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		want = []int{0, 15, 30, 45}
	}
	if !slices.Equal(frames, want) {
		t.Errorf("keyframes %v, want %v", frames, want)
	}
	for i, at := range times {
		if d := at - time.Duration(frames[i])*time.Second/30; d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("frame %d at %v", frames[i], at)
		}
	}
	n := 0
	r.Keyframes(func(*ui.YUVImage, time.Duration) bool { n++; return false })
	if n != 1 {
		t.Errorf("fn said stop, and was called %d times", n)
	}
	if img, _, err := r.Frame(time.Second + time.Millisecond); err != nil || frameOf(img) != 30 {
		t.Errorf("Frame after Keyframes: %v", err)
	}
}

func TestReaderKeyframesRotated(t *testing.T) {
	r := openReader(t, "frames-rotated.mov", framesRotatedMOV, ReaderOptions{MaxWidth: 12})
	var times []time.Duration
	err := r.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
		if img.Width != 12 || img.Height != 16 {
			t.Errorf("a rotated keyframe of %d×%d, want 12×16", img.Width, img.Height)
		}
		times = append(times, at)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCount := 1
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		wantCount = 5
	}
	if len(times) != wantCount {
		t.Errorf("got %d rotated keyframes (%v), want %d", len(times), times, wantCount)
	}
}

func TestReaderKeyframesFragmented(t *testing.T) {
	path := filepath.Join("testdata", "matrix", "fmp4_h264_aac.mp4")
	if _, err := os.Stat(path); err != nil {
		t.Skip("fragmented fixture not available:", err)
	}
	r, err := NewReader(path, ReaderOptions{MaxHeight: 48})
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	n := 0
	if err := r.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
		if img == nil || img.Width <= 0 || img.Height <= 0 {
			t.Errorf("bad keyframe picture at %v", at)
		}
		n++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Error("got 0 keyframes from fragmented MP4")
	}
}

// A file whose sound lasts longer than its video gives the video's last
// picture for times past it, as for times past its end.
func TestReaderPastTheTrack(t *testing.T) {
	r := openReader(t, "longer-sound.mp4", longerSoundMP4, ReaderOptions{})
	for _, at := range []time.Duration{900 * time.Millisecond, 1200 * time.Millisecond, r.Duration() - time.Millisecond, 5 * time.Second} {
		img, start, err := r.Frame(at)
		if err != nil {
			t.Errorf("at %v: %v", at, err)
			continue
		}
		if img == nil || start > time.Second {
			t.Errorf("at %v: a picture starting at %v", at, start)
		}
	}
}

// Scaled down, the pictures are the same frames, as wide as asked.
func TestReaderScales(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{MaxWidth: 16})
	if w, h := r.Size(); w != 16 || h != 12 {
		t.Fatalf("size %d×%d, want 16×12", w, h)
	}
	img, _, err := r.Frame(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != 16 || img.Height != 12 {
		t.Fatalf("picture %d×%d, want 16×12", img.Width, img.Height)
	}
	if got := frameOf(img); got != 30 {
		t.Errorf("frame %d (luma %d), want 30", got, luma(img))
	}
}

// frames-rotated.mov is frames.mp4's frames with their left half at luma
// 40, stored 64×48 and shown a quarter turn counterclockwise, 48×64, as
// its display matrix says: upright, the right half, which counts the
// frames, is at the top.
func TestReaderScalesAndTurns(t *testing.T) {
	r := openReader(t, "frames-rotated.mov", framesRotatedMOV, ReaderOptions{MaxWidth: 12})
	if w, h := r.Size(); w != 12 || h != 16 {
		t.Fatalf("size %d×%d, want 12×16", w, h)
	}
	img, _, err := r.Frame(1500 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if img.Width != 12 || img.Height != 16 {
		t.Fatalf("picture %d×%d, want 12×16", img.Width, img.Height)
	}
	row := func(y int) int {
		sum := 0
		for x := range img.Width {
			sum += int(img.Planes[0][y*img.Strides[0]+x])
		}
		return sum / img.Width
	}
	// Frame 45: luma 180 at the top, 40 at the bottom (video range, as
	// x264 keeps it, within a few steps).
	if top, bottom := row(2), row(13); top < 160 || bottom > 60 {
		t.Errorf("top row luma %d, bottom %d: want the bright half on top", top, bottom)
	}
}

func TestReaderMissingFile(t *testing.T) {
	_, err := NewReader(filepath.Join(t.TempDir(), "none.mp4"), ReaderOptions{})
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v, want an error of os.ErrNotExist", err)
	}
}

func TestReaderClosed(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{})
	r.Close()
	if _, _, err := r.Frame(0); !errors.Is(err, ErrClosed) {
		t.Errorf("after Close: %v, want ErrClosed", err)
	}
}

func TestFitRotateScale(t *testing.T) {
	if w, h := fit(1920, 1080, 320, 0); w != 320 || h != 180 {
		t.Errorf("fit 1920×1080 in 320 wide: %d×%d", w, h)
	}
	if w, h := fit(100, 50, 0, 0); w != 100 || h != 50 {
		t.Errorf("fit unbounded: %d×%d", w, h)
	}
	src := newNV12(4, 2, ui.BT709, false)
	copy(src.Planes[0], []byte{1, 2, 3, 4, 5, 6, 7, 8})
	copy(src.Planes[1], []byte{10, 11, 20, 21})
	r := rotateNV12(src, 90)
	if r.Width != 2 || r.Height != 4 {
		t.Fatalf("turned %d×%d", r.Width, r.Height)
	}
	// 1 2 3 4      5 1
	// 5 6 7 8  →   6 2
	//              7 3
	//              8 4
	if got := r.Planes[0]; string(got) != string([]byte{5, 1, 6, 2, 7, 3, 8, 4}) {
		t.Errorf("luma turned: %v", got)
	}
	if got := r.Planes[1]; string(got) != string([]byte{10, 11, 20, 21}) {
		t.Errorf("chroma turned: %v", got)
	}
	s := scaleNV12(src, 2, 2)
	if got := s.Planes[0]; string(got) != string([]byte{2, 4, 6, 8}) {
		t.Errorf("luma scaled: %v", got) // means of 1,2 / 3,4 / 5,6 / 7,8, rounded half up
	}
}

// Software decodes the same pictures as the default decoding, on the CPU
// where the system lets the caller choose (Windows, Linux), and frames
// and keyframes alike.
func TestReaderSoftware(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{MaxWidth: 32, Software: true})
	if w, h := r.Size(); w != 32 || h != 24 {
		t.Fatalf("size %d×%d, want 32×24", w, h)
	}
	at := func(n int) time.Duration { return time.Duration(n) * time.Second / 30 }
	for _, n := range []int{0, 1, 16, 45, 3} {
		img, _, err := r.Frame(at(n) + time.Millisecond)
		if err != nil {
			t.Fatalf("frame %d: %v", n, err)
		}
		if got := frameOf(img); got != n {
			t.Errorf("at frame %d's time: got frame %d (luma %d)", n, got, luma(img))
		}
	}
	n := 0
	if err := r.Keyframes(func(img *ui.YUVImage, at time.Duration) bool {
		if img.Width != 32 || img.Height != 24 {
			t.Errorf("a keyframe of %d×%d, want 32×24", img.Width, img.Height)
		}
		n++
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Error("no keyframes")
	}
}
