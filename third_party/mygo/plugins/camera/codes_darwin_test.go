//go:build darwin && !ios

package camera

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/wait"
)

// The images in testdata: one.png a code 4 pixels a module, two.png two
// codes side by side, tilted.jpg a code turned 20°, dark 70 on light 190,
// with noise, at JPEG quality 70 (drawn with gozxing's encoder, UTF-8 with
// ECI 26); latin1.png, utf8.png, latin1caps.png and latin1nontext.png codes
// of bytes that name no character set (byte mode, no ECI): ISO-8859-1's
// "naïve é ¿", UTF-8's "naïve ✓", ISO-8859-1's "CAFÉ ÀÉÈ", which reads as
// Shift_JIS, and ISO-8859-1's "GRÜßE", which reads as none; and none.png a
// gradient without a code.

var fixtures = []struct {
	file string
	want []string
}{
	{"one.png", []string{"https://example.com/pair?code=42"}},
	{"two.png", []string{"first code", "second code"}},
	{"tilted.jpg", []string{"tilted: héllo wörld ✓"}},
	{"latin1.png", []string{"naïve é ¿"}},
	{"utf8.png", []string{"naïve ✓"}},
	{"latin1caps.png", []string{"CAFﾉ ﾀﾉﾈ"}},
	{"latin1nontext.png", nil},
	{"none.png", nil},
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func sorted(codes []Code) []string {
	var texts []string
	for _, c := range codes {
		texts = append(texts, c.Text)
	}
	slices.Sort(texts)
	return texts
}

func TestReadCodesVision(t *testing.T) {
	for _, tc := range fixtures {
		codes, err := ReadCodes(context.Background(), readFile(t, tc.file))
		if err != nil {
			t.Fatalf("ReadCodes(%s): %v", tc.file, err)
		}
		if got := sorted(codes); !slices.Equal(got, tc.want) {
			t.Errorf("%s: codes %q, want %q", tc.file, got, tc.want)
		}
	}
}

func TestReadCodesVisionNotAnImage(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("not an image"), {0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}} {
		if codes, err := ReadCodes(context.Background(), data); !errors.Is(err, ErrBadImage) || codes != nil {
			t.Errorf("ReadCodes(%q) = %v, %v; want %v", data, codes, err, ErrBadImage)
		}
	}
}

// Calls from several goroutines at once each get their codes, read in turn.
func TestReadCodesVisionConcurrent(t *testing.T) {
	data := readFile(t, "two.png")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if codes, err := ReadCodes(context.Background(), data); err != nil || len(codes) != 2 {
				t.Errorf("ReadCodes = %v, %v; want two codes", codes, err)
			}
		})
	}
	wg.Wait()
}

type readResult struct {
	codes []Code
	err   error
}

func readAsync(ctx context.Context, data []byte) <-chan readResult {
	done := make(chan readResult, 1)
	go func() {
		codes, err := ReadCodes(ctx, data)
		done <- readResult{codes, err}
	}()
	return done
}

// holdReads makes each image wait, holding its turn, until release is
// closed; entered counts the images that began.
func holdReads(t *testing.T) (entered *atomic.Int32, began chan struct{}, release chan struct{}) {
	entered, began, release = new(atomic.Int32), make(chan struct{}, 8), make(chan struct{})
	testHook = func() {
		entered.Add(1)
		began <- struct{}{}
		<-release
	}
	t.Cleanup(func() { testHook = nil })
	return entered, began, release
}

// A context done while Vision reads ends the wait at once: the reading goes
// on in the background, as Vision's request can't be stopped.
func TestReadCodesVisionCancel(t *testing.T) {
	_, began, release := holdReads(t)
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	done := readAsync(ctx, readFile(t, "one.png"))
	wait.For(t, "the reading to begin", began)
	cancel()
	r := wait.For(t, "ReadCodes to return while the reading waits", done)
	if !errors.Is(r.err, context.Canceled) || r.codes != nil {
		t.Fatalf("ReadCodes cancelled while reading = %v, %v; want %v", r.codes, r.err, context.Canceled)
	}
}

// Images are read one at a time: a call whose context is done while an
// abandoned reading holds the turn returns without reading, and the next
// call reads once the turn is free.
func TestReadCodesOneAtATime(t *testing.T) {
	entered, began, release := holdReads(t)
	data := readFile(t, "one.png")
	ctx, cancel := context.WithCancel(context.Background())
	first := readAsync(ctx, data)
	wait.For(t, "the first reading to begin", began)
	cancel()
	wait.For(t, "the first call to return", first)

	if cap(reading) != 1 {
		t.Fatalf("%d images may be read at once, want 1", cap(reading))
	}
	waiting := make(chan struct{}, 1)
	testWaiting = func() { waiting <- struct{}{} }
	t.Cleanup(func() { testWaiting = nil })
	ctx2, cancel2 := context.WithCancel(context.Background())
	second := readAsync(ctx2, data)
	wait.For(t, "the second call to wait for its turn", waiting)
	cancel2()
	if r := wait.For(t, "the second call to return", second); !errors.Is(r.err, context.Canceled) {
		t.Fatalf("a call waiting for its turn, cancelled = %v; want %v", r.err, context.Canceled)
	}
	testWaiting = nil
	close(release)
	third := readAsync(context.Background(), data)
	wait.For(t, "the third reading to begin", began)
	if r := wait.For(t, "the third call to return", third); r.err != nil || len(r.codes) != 1 {
		t.Fatalf("ReadCodes once the turn is free = %v, %v; want the code", r.codes, r.err)
	}
	if n := entered.Load(); n != 2 {
		t.Fatalf("%d readings began, want 2: the cancelled waiter's never", n)
	}
}

// choose takes the CPU's way only where it reads the probe and the default
// way doesn't.
func TestChooseWay(t *testing.T) {
	code, fails := []string{"code"}, errors.New("camera: Could not create inference context")
	type way struct {
		texts []string
		err   error
	}
	for _, tc := range []struct {
		name          string
		dflt, cpu     way
		want, cpuRead bool
	}{
		{"the default reads it", way{code, nil}, way{code, nil}, false, false},
		{"the default fails, the CPU reads it", way{nil, fails}, way{code, nil}, true, true},
		{"the default finds nothing, the CPU reads it", way{nil, nil}, way{code, nil}, true, true},
		{"both fail", way{nil, fails}, way{nil, fails}, false, true},
		{"the default fails, the CPU finds nothing", way{nil, fails}, way{nil, nil}, false, true},
		{"the default finds nothing, the CPU fails", way{nil, nil}, way{nil, fails}, false, true},
	} {
		cpuRead := false
		got := choose(func(onCPU bool) ([]string, error) {
			if onCPU {
				cpuRead = true
				return tc.cpu.texts, tc.cpu.err
			}
			return tc.dflt.texts, tc.dflt.err
		})
		if got != tc.want || cpuRead != tc.cpuRead {
			t.Errorf("%s: on the CPU %v (the CPU tried: %v), want %v (%v)", tc.name, got, cpuRead, tc.want, tc.cpuRead)
		}
	}
}

// readEach reads each fixture one way, in a pool, once the way is chosen.
func readEach(t *testing.T, onCPU bool) {
	for _, tc := range fixtures {
		data := readFile(t, tc.file)
		var texts []string
		var err error
		inPool(func() {
			chooseWay()
			d := vision.cf.dataCreate(0, unsafe.Pointer(&data[0]), len(data))
			defer vision.cf.release(d)
			texts, err = readImage(d, onCPU)
		})
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		slices.Sort(texts)
		if !slices.Equal(texts, tc.want) {
			t.Errorf("%s: codes %q, want %q", tc.file, texts, tc.want)
		}
	}
}

// The default way, the latest revision wherever Vision puts it, reads each
// fixture, where Vision can run it.
func TestReadCodesVisionDefault(t *testing.T) {
	if err := loadVision(); err != nil {
		t.Fatal(err)
	}
	inPool(chooseWay)
	if vision.onCPU {
		t.Skip("Vision reads no code the default way here: the CPU's way was chosen")
	}
	readEach(t, false)
}

// The CPU's way, the second revision on CoreML's CPU device, reads each
// fixture too: it is what a Mac without a Neural Engine reads with.
func TestReadCodesVisionCPU(t *testing.T) {
	if err := loadVision(); err != nil {
		t.Fatal(err)
	}
	inPool(chooseWay)
	if vision.cpu == 0 {
		t.Skip("no CoreML CPU device before macOS 14")
	}
	readEach(t, true)
}

// hugePNG is a white PNG side pixels square with one.png's code scaled up to
// fill it, written a row at a time: a small file of huge dimensions.
func hugePNG(t *testing.T, side int) []byte {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(readFile(t, "one.png")))
	if err != nil {
		t.Fatal(err)
	}
	g := src.(*image.Gray)
	n := g.Rect.Dx()
	var idat bytes.Buffer
	z, _ := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	row := make([]byte, 1+side)
	for y := range side {
		if y == 0 || y*n/side != (y-1)*n/side {
			for x := range side {
				row[1+x] = g.Pix[(y*n/side)*g.Stride+x*n/side]
			}
		}
		z.Write(row)
	}
	z.Close()
	return pngOf(side, 0, idat.Bytes())
}

// decodedSide decodes data as ReadCodes does, and says its size.
func decodedSide(t *testing.T, data []byte) (w, h int, err error) {
	t.Helper()
	if err := loadVision(); err != nil {
		t.Fatal(err)
	}
	inPool(func() {
		d := vision.cf.dataCreate(0, unsafe.Pointer(&data[0]), len(data))
		defer vision.cf.release(d)
		var img uintptr
		if img, err = decoded(d); err == nil {
			w, h = int(vision.cf.imageWidth(img)), int(vision.cf.imageHeight(img))
			vision.cf.release(img)
		}
	})
	return w, h, err
}

// bigGIF is a white GIF w × h pixels with one.png's code scaled up scale
// times at its top left.
func bigGIF(t *testing.T, scale, w, h int) []byte {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(readFile(t, "one.png")))
	if err != nil {
		t.Fatal(err)
	}
	g := src.(*image.Gray)
	n := g.Rect.Dx()
	frame := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Black, color.White})
	for y := range h {
		for x := range w {
			if x >= n*scale || y >= n*scale || g.Pix[(y/scale)*g.Stride+x/scale] > 127 {
				frame.Pix[y*frame.Stride+x] = 1
			}
		}
	}
	var out bytes.Buffer
	if err := gif.Encode(&out, frame, nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// interlacedPNG is a white interlaced (Adam7) PNG side pixels square, which
// ImageIO decodes only whole.
func interlacedPNG(side int) []byte {
	var idat bytes.Buffer
	z, _ := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	for _, p := range [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
		w, h := (side-p[0]+p[2]-1)/p[2], (side-p[1]+p[3]-1)/p[3]
		row := bytes.Repeat([]byte{0xff}, 1+w)
		row[0] = 0
		for range h {
			z.Write(row)
		}
	}
	z.Close()
	return pngOf(side, 1, idat.Bytes())
}

// pngOf is a PNG of 8-bit gray, side pixels square, of the zlib stream idat.
func pngOf(side int, interlace byte, idat []byte) []byte {
	return rectOf(side, side, interlace, idat)
}

// rectOf is a PNG of 8-bit gray, w × h pixels, of the zlib stream idat.
func rectOf(w, h int, interlace byte, idat []byte) []byte {
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		binary.Write(&out, binary.BigEndian, uint32(len(data)))
		c := crc32.NewIEEE()
		c.Write([]byte(kind))
		c.Write(data)
		out.WriteString(kind)
		out.Write(data)
		binary.Write(&out, binary.BigEndian, c.Sum32())
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8] = 8 // 8 bits of gray a pixel
	ihdr[12] = interlace
	chunk("IHDR", ihdr)
	chunk("IDAT", idat)
	chunk("IEND", nil)
	return out.Bytes()
}

// whitePNG is a white PNG w × h pixels.
func whitePNG(w, h int) []byte {
	var idat bytes.Buffer
	z, _ := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	row := bytes.Repeat([]byte{0xff}, 1+w)
	row[0] = 0
	for range h {
		z.Write(row)
	}
	z.Close()
	return rectOf(w, h, 0, idat.Bytes())
}

// A side up to 8 times codeSide is decoded 8 times smaller; past it, an image
// would be decoded whole, so it is refused.
func TestReadCodesWideImage(t *testing.T) {
	if w, h, err := decodedSide(t, whitePNG(sideMax, 1000)); err != nil || w != codeSide || h != 125 {
		t.Errorf("decoded %d × 1,000 as %d × %d, %v; want %d × 125", sideMax, w, h, err, codeSide)
	}
	for _, wh := range [][2]int{{sideMax + 1, 1000}, {sideMax + 1, 300}} {
		if _, _, err := decodedSide(t, whitePNG(wh[0], wh[1])); err != errTooLarge {
			t.Errorf("decoding %d × %d = %v, want %v", wh[0], wh[1], err, errTooLarge)
		}
	}
}

// A small file of huge dimensions is decoded at most codeSide a side, never
// whole (20,000 pixels square were 1.6 GB and a minute): its code is still
// read. An image smaller than codeSide keeps its size; one of a format
// ImageIO can't decode smaller is scaled down from whole up to wholeMax; past
// the bounds, an image is refused before it is decoded.
func TestReadCodesHugeImage(t *testing.T) {
	huge := hugePNG(t, 16000) // 256 million pixels: within pixelsMax
	if len(huge) > 4<<20 {
		t.Fatalf("the huge PNG is %d bytes, want a small file", len(huge))
	}
	if w, h, err := decodedSide(t, huge); err != nil || w > codeSide || h > codeSide || w != h {
		t.Errorf("decoded 16,000 square as %d × %d, %v; want at most %d square", w, h, err, codeSide)
	}
	if w, h, err := decodedSide(t, readFile(t, "one.png")); err != nil || w != 148 || h != 148 {
		t.Errorf("decoded one.png as %d × %d, %v; want 148 square", w, h, err)
	}
	gif := bigGIF(t, 20, 5000, 3000) // 15 megapixels: within wholeMax
	if w, h, err := decodedSide(t, gif); err != nil || w != codeSide || h < codeSide*3/5 || h > codeSide*3/5+1 {
		t.Errorf("decoded a GIF 5,000 × 3,000 as %d × %d, %v; want %d × %d", w, h, err, codeSide, codeSide*3/5)
	}
	for name, data := range map[string][]byte{
		"a PNG 20,000 square":             hugePNG(t, 20000),
		"a GIF 4,200 square":              bigGIF(t, 1, 4200, 4200),
		"an interlaced PNG 10,000 square": interlacedPNG(10000),
	} {
		if _, _, err := decodedSide(t, data); err != errTooLarge || !errors.Is(err, ErrBadImage) {
			t.Errorf("decoding %s = %v, want %v, which is %v", name, err, errTooLarge, ErrBadImage)
		}
	}
	for name, data := range map[string][]byte{"the PNG 16,000 square": huge, "the GIF 5,000 × 3,000": gif} {
		codes, err := ReadCodes(context.Background(), data)
		if err != nil || len(codes) != 1 || codes[0].Text != "https://example.com/pair?code=42" {
			t.Errorf("ReadCodes(%s) = %v, %v; want its code", name, codes, err)
		}
	}
}

// The image is copied when the reading is prepared, before ReadCodes can
// return: a reading that outlives its call reads its copy, never the
// caller's buffer.
func TestReadCodesCopiesTheImage(t *testing.T) {
	data := readFile(t, "one.png")
	j, err := prepare(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	texts, err := j.run()
	if err != nil || !slices.Equal(texts, []string{"https://example.com/pair?code=42"}) {
		t.Fatalf("reading after the buffer was cleared = %q, %v; want its code", texts, err)
	}
}
