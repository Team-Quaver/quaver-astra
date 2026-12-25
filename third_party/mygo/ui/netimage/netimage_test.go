package netimage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func picture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{200, 100, 50, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// testCache is a cache of its own, on a clock of the test's.
func testCache(t *testing.T) (*cache, *time.Time) {
	t.Helper()
	m := newCache()
	m.dir = t.TempDir()
	m.once.Do(func() {}) // no app to hear from
	clock := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return clock }
	t.Cleanup(func() { idle(t, m) }) // before its directory goes
	return m, &clock
}

// get waits for the picture.
func get(t *testing.T, m *cache, url string, side int) ui.ImageSource {
	t.Helper()
	var src ui.ImageSource
	wait.Until(t, "the picture to come", func() bool {
		s, _, err := m.request(url, side, nil)
		if err != nil {
			t.Fatal(err)
		}
		src = s
		return s != nil
	})
	return src
}

// A picture downloads once: to memory, then to disk for the next run.
func TestDownloadsOnce(t *testing.T) {
	data := picture(t, 8, 8)
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(data)
	}))
	defer s.Close()
	m, _ := testCache(t)
	get(t, m, s.URL, 100)
	get(t, m, s.URL, 100)
	if hits.Load() != 1 {
		t.Errorf("downloaded %d times", hits.Load())
	}
	// The next run: memory is gone, the disk stays.
	next, clock := testCache(t)
	next.dir = m.dir
	*clock = m.now()
	get(t, next, s.URL, 100)
	if hits.Load() != 1 {
		t.Errorf("after a restart, downloaded %d times", hits.Load())
	}
}

// Past its freshness it asks, and the server may say it stays the same.
func TestRevalidates(t *testing.T) {
	data := picture(t, 8, 8)
	var hits, same atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			same.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Write(data)
	}))
	defer s.Close()
	m, clock := testCache(t)
	get(t, m, s.URL, 100)
	// Memory goes, an hour later: it asks.
	next, c2 := testCache(t)
	next.dir = m.dir
	*c2 = clock.Add(time.Hour)
	get(t, next, s.URL, 100)
	if hits.Load() != 2 || same.Load() != 1 {
		t.Errorf("%d requests, %d answered the same", hits.Load(), same.Load())
	}
	// It said fresh again: the one after doesn't ask.
	third, c3 := testCache(t)
	third.dir = m.dir
	*c3 = c2.Add(time.Second)
	get(t, third, s.URL, 100)
	if hits.Load() != 2 {
		t.Errorf("fresh again, it asked: %d requests", hits.Load())
	}
}

// What the server says of caching holds on any of its Cache-Control lines,
// and an Expires that is no date is past.
func TestCacheHeaders(t *testing.T) {
	data := picture(t, 8, 8)
	for _, c := range []struct {
		name   string
		header http.Header
		hits   int32 // after a restart an hour later
		stored bool
	}{
		{"no-store second", http.Header{"Cache-Control": {"private", "no-store"}}, 2, false},
		{"no-store substring ignored", http.Header{"Cache-Control": {"x-no-store", "max-age=86400"}}, 1, true},
		{"max-age second", http.Header{"Cache-Control": {"public", "max-age=60"}}, 2, true},
		{"max-age overflow clamps fresh", http.Header{"Cache-Control": {"max-age=31536000000"}, "Expires": {"0"}}, 1, true},
		{"max-age uint64 overflow clamps fresh", http.Header{"Cache-Control": {"max-age=99999999999999999999999"}, "Expires": {"0"}}, 1, true},
		{"no-cache second", http.Header{"Cache-Control": {"max-age=86400", "no-cache"}}, 2, true},
		{"max-age over Expires", http.Header{"Cache-Control": {"max-age=86400"}, "Expires": {"0"}}, 1, true},
		{"Expires 0", http.Header{"Expires": {"0"}}, 2, true},
		{"nothing", http.Header{}, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var hits atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				maps.Copy(w.Header(), c.header)
				w.Write(data)
			}))
			defer s.Close()
			m, clock := testCache(t)
			get(t, m, s.URL, 100)
			idle(t, m)
			body, _ := m.paths(s.URL)
			if _, err := os.Stat(body); (err == nil) != c.stored {
				t.Errorf("stored: %v, want %v", err == nil, c.stored)
			}
			next, c2 := testCache(t)
			next.dir = m.dir
			*c2 = clock.Add(time.Hour)
			get(t, next, s.URL, 100)
			if hits.Load() != c.hits {
				t.Errorf("%d requests, want %d", hits.Load(), c.hits)
			}
		})
	}
}

// A 304 that repeats no Cache-Control or Expires leaves those the picture came
// with; what it does say is taken.
func TestNotModifiedKeepsHeaders(t *testing.T) {
	data := picture(t, 8, 8)
	for _, c := range []struct {
		name        string
		header, not http.Header
		hits        int32 // after a restart an hour after the 304
	}{
		{"max-age", http.Header{"Cache-Control": {"max-age=60"}}, nil, 3},
		{"no-cache", http.Header{"Cache-Control": {"private", "no-cache"}}, nil, 3},
		{"Expires", http.Header{"Expires": {"Mon, 02 Nov 2026 12:30:00 GMT"}}, nil, 3},
		{"another max-age", http.Header{"Cache-Control": {"max-age=60"}}, http.Header{"Cache-Control": {"max-age=86400"}}, 2},
		{"another Expires", http.Header{"Expires": {"0"}}, http.Header{"Expires": {"Tue, 03 Nov 2026 12:00:00 GMT"}}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			var hits atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.Header().Set("ETag", `"v1"`)
				same := r.Header.Get("If-None-Match") == `"v1"`
				header := c.header
				if same {
					header = c.not
				}
				maps.Copy(w.Header(), header)
				if same {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				w.Write(data)
			}))
			defer s.Close()
			m, clock := testCache(t)
			get(t, m, s.URL, 100)
			idle(t, m)
			for i, want := range []int32{2, c.hits} {
				next, c2 := testCache(t)
				next.dir = m.dir
				*c2 = clock.Add(time.Duration(i+1) * time.Hour)
				get(t, next, s.URL, 100)
				idle(t, next)
				if hits.Load() != want {
					t.Fatalf("%d hours later, %d requests, want %d", i+1, hits.Load(), want)
				}
			}
		})
	}
}

// Offline, what it has shows, however old.
func TestOffline(t *testing.T) {
	data := picture(t, 8, 8)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=1")
		w.Write(data)
	}))
	m, clock := testCache(t)
	get(t, m, s.URL, 100)
	url := s.URL
	s.Close()
	next, c2 := testCache(t)
	next.dir = m.dir
	*c2 = clock.Add(24 * time.Hour)
	get(t, next, url, 100)
}

// What fails says so, and is asked for again only a while later.
func TestFailureWaits(t *testing.T) {
	var hits atomic.Int32
	data := picture(t, 8, 8)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer s.Close()
	m, clock := testCache(t)
	wait.Until(t, "the failure", func() bool {
		_, _, err := m.request(s.URL, 100, nil)
		return err != nil
	})
	if _, _, err := m.request(s.URL, 100, nil); err == nil {
		t.Error("the failure went")
	}
	if hits.Load() != 1 {
		t.Errorf("asked again at once: %d", hits.Load())
	}
	*clock = clock.Add(retryAfter + time.Second)
	wait.Until(t, "it to come", func() bool {
		src, _, _ := m.request(s.URL, 100, nil)
		return src != nil
	})
}

// A photo stays as big as what shows it.
func TestScales(t *testing.T) {
	data := picture(t, 400, 200)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, _ := testCache(t)
	b := get(t, m, s.URL, 100).(*ui.Bitmap)
	if w, h := b.Size(); w != 100 || h != 50 {
		t.Errorf("scaled to %d×%d", w, h)
	}
}

// A photo stored on its side, as cameras store them, shows upright, as its
// EXIF orientation says, and scaled.
func TestTurnsPhotosUpright(t *testing.T) {
	// 40×20 as stored, red on the left: turned 90° clockwise (6), 20×40
	// with red at the top.
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 20 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	// An APP1 segment of EXIF data saying 6, big-endian.
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	seg := append([]byte{0xff, 0xe1, byte((2 + len(app1)) >> 8), byte(2 + len(app1))}, app1...)
	data := append(append(append([]byte{}, buf.Bytes()[:2]...), seg...), buf.Bytes()[2:]...)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, _ := testCache(t)
	b := get(t, m, s.URL, 20).(*ui.Bitmap)
	if w, h := b.Size(); w != 10 || h != 20 {
		t.Fatalf("upright and scaled to %d×%d", w, h)
	}
	shot := ui.NewTester(func() { ui.Image(b) }, 10, 20).Image()
	if top, bottom := shot.RGBAAt(5, 2), shot.RGBAAt(5, 17); top.R < 200 || top.B > 60 || bottom.B < 200 || bottom.R > 60 {
		t.Errorf("top %v, bottom %v", top, bottom)
	}
}

// Memory holds what was shown last, up to its limit.
func TestEvicts(t *testing.T) {
	data := picture(t, 100, 100)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, clock := testCache(t)
	m.limit = 100 * 100 * 4 * 2 // two
	for i := range 4 {
		get(t, m, fmt.Sprintf("%s/%d", s.URL, i), 100)
		*clock = clock.Add(time.Second)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.held > m.limit {
		t.Errorf("holds %d of %d", m.held, m.limit)
	}
	if m.entries[key{s.URL + "/0", 100}] != nil {
		t.Error("the first kept")
	}
	if m.entries[key{s.URL + "/3", 100}] == nil {
		t.Error("the last gone")
	}
}

// The last asked for goes first, and what a fling left behind not at all.
func TestLastFirst(t *testing.T) {
	data := picture(t, 8, 8)
	turn := make(chan struct{}, workers+3)
	arrived := make(chan string, workers+3)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- r.URL.Path
		<-turn
		w.Write(data)
	}))
	defer s.Close()
	m, clock := testCache(t)
	for i := range workers {
		m.request(fmt.Sprintf("%s/b%d", s.URL, i), 100, nil)
	}
	for range workers {
		wait.For(t, "the workers to be busy", arrived)
	}
	m.request(s.URL+"/gone", 100, nil)
	*clock = clock.Add(abandoned + time.Second)
	m.request(s.URL+"/older", 100, nil)
	m.request(s.URL+"/newest", 100, nil)
	// One worker at a time frees up, each taking the next.
	for _, want := range []string{"/newest", "/older"} {
		turn <- struct{}{}
		if got := wait.For(t, "a download", arrived); got != want {
			t.Errorf("downloading %s, want %s", got, want)
		}
	}
	for range workers + 2 {
		turn <- struct{}{}
	}
	idle(t, m)
	if len(arrived) != 0 {
		t.Errorf("what a fling left downloaded: %s", <-arrived)
	}
}

// idle waits for the workers to finish.
func idle(t *testing.T, m *cache) {
	t.Helper()
	wait.Until(t, "the workers to finish", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.running == 0
	})
}

// The disk keeps what was written last, without what a run left half written.
func TestPrune(t *testing.T) {
	m, _ := testCache(t)
	old := filepath.Join(m.dir, "old")
	young := filepath.Join(m.dir, "young")
	tmp := filepath.Join(m.dir, "tmp-1")
	for _, f := range []string{old, young, tmp} {
		if err := os.WriteFile(f, make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	long := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, long, long); err != nil {
		t.Fatal(err)
	}
	m.prune(m.dir, 100)
	if fileThere(old) || !fileThere(young) || fileThere(tmp) {
		t.Errorf("after pruning: old %v, young %v, tmp %v", fileThere(old), fileThere(young), fileThere(tmp))
	}
}

// Active temporary files written by store must not be deleted by a concurrent
// prune run before rename completes.
func TestPruneKeepsActiveTempFiles(t *testing.T) {
	m, _ := testCache(t)
	stale := filepath.Join(m.dir, "tmp-stale")
	active := filepath.Join(m.dir, "tmp-42-live")
	for _, f := range []string{stale, active} {
		if err := os.WriteFile(f, []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m.mu.Lock()
	m.activeTmp = map[string]struct{}{"tmp-42-": {}}
	m.mu.Unlock()

	m.prune(m.dir, diskLimit)
	if fileThere(stale) {
		t.Error("prune left stale temp file")
	}
	if !fileThere(active) {
		t.Error("prune deleted active temp file")
	}
}

func fileThere(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// A view shows the placeholder, and the picture once it comes, on its own.
func TestImageInView(t *testing.T) {
	data := picture(t, 8, 8)
	// The picture is sent once the placeholder was seen: a server that
	// answered at once could make the picture come before the first look.
	seen := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-seen
		w.Write(data)
	}))
	defer s.Close()
	var once sync.Once
	release := func() { once.Do(func() { close(seen) }) }
	defer release() // before the server closes, which waits for the reply
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	t.Cleanup(func() { idle(t, shared) })
	var src ui.Reader[ui.ImageSource]
	tt := ui.NewTester(func() {
		Image(s.URL).Style(style.Width(40), style.Height(40))
		src = Load(s.URL)
	}, 100, 100)
	// The placeholder, the theme's border color, until the picture comes.
	if px := tt.Image().RGBAAt(20, 20); px.R != 0xd9 {
		t.Errorf("the placeholder shows %v", px)
	}
	release()
	wait.Until(t, "the picture to come", func() bool {
		tt.Frame()
		return src.Peek() != nil
	})
	// It fades in, then shows its color.
	tt.Advance(fadeTime + 50*time.Millisecond)
	if px := tt.Image().RGBAAt(20, 20); px.R != 200 || px.G != 100 {
		t.Errorf("the picture shows %v", px)
	}
	// From the cache, a view shows it as it is made: writing no signal
	// there, and reading none untracked.
	var again ui.Reader[ui.ImageSource]
	tt2 := ui.NewTester(func() {
		Image(s.URL).Style(style.Width(40), style.Height(40))
		again = Load(s.URL)
	}, 100, 100)
	if again.Peek() == nil {
		t.Error("a picture in the cache is not there as the view is made")
	}
	if w, r := tt2.OwnedWrites(), tt2.Untracked(); len(w) > 0 || len(r) > 0 {
		t.Errorf("a picture from the cache wrote %q and read %q untracked", w, r)
	}
}

// A view that goes before its picture came no longer waits for it.
func TestViewGoneLeaves(t *testing.T) {
	arrived, finish := make(chan struct{}, 1), make(chan struct{})
	data := picture(t, 8, 8)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-finish
		w.Write(data)
	}))
	defer s.Close()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { Image(s.URL+"/gone").Style(style.Width(40), style.Height(40)) })
	}, 100, 100)
	wait.For(t, "the download", arrived)
	waiters := func() int {
		shared.mu.Lock()
		defer shared.mu.Unlock()
		if e := shared.entries[key{s.URL + "/gone", defaultSide}]; e != nil {
			return len(e.waiters)
		}
		return 0
	}
	if n := waiters(); n != 1 {
		t.Errorf("%d views wait", n)
	}
	show.Set(false)
	tt.Frame()
	if n := waiters(); n != 0 {
		t.Errorf("%d views wait after the view went", n)
	}
	close(finish)
	idle(t, shared)
}

// A page that answers for the picture, as a captive portal's, leaves what the
// disk has.
func TestCaptivePortal(t *testing.T) {
	data := picture(t, 8, 8)
	var portal atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=1")
		if portal.Load() {
			w.Write([]byte("<html>Sign in to the Wi-Fi</html>"))
			return
		}
		w.Write(data)
	}))
	defer s.Close()
	m, clock := testCache(t)
	get(t, m, s.URL, 100)
	portal.Store(true)
	next, c2 := testCache(t)
	next.dir = m.dir
	*c2 = clock.Add(time.Hour)
	get(t, next, s.URL, 100)
	idle(t, next)
	// And it's still there for the run after, the portal gone or not.
	body, _ := m.paths(s.URL)
	kept, err := os.ReadFile(body)
	if err != nil || !bytes.Equal(kept, data) {
		t.Errorf("the disk holds %d bytes, %v", len(kept), err)
	}
}

// A small file that says it's enormous fails, rather than ending the app.
func TestEnormousPicture(t *testing.T) {
	// A PNG's header says its size; what follows doesn't matter to the check.
	data := picture(t, 8, 8)
	data[16], data[17], data[18], data[19] = 0, 0, 0x75, 0x30 // 30000
	data[20], data[21], data[22], data[23] = 0, 0, 0x75, 0x30
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, _ := testCache(t)
	wait.Until(t, "it to fail", func() bool {
		_, _, err := m.request(s.URL, 100, nil)
		return err != nil
	})
}

// Pictures on screen that don't fit the limit stay, rather than each pushing out
// the next for good.
func TestOnScreenStays(t *testing.T) {
	data := picture(t, 100, 100)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, _ := testCache(t)
	m.limit = 100 * 100 * 4 // one
	for i := range 3 {
		get(t, m, fmt.Sprintf("%s/%d", s.URL, i), 100)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) != 3 {
		t.Errorf("%d of 3 on screen stay", len(m.entries))
	}
}

// What's let go of as it downloads, as on logging out, stays off the disk.
func TestForgetWhileDownloading(t *testing.T) {
	data := picture(t, 8, 8)
	arrived, finish := make(chan struct{}), make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		<-finish
		w.Write(data)
	}))
	defer s.Close()
	m, _ := testCache(t)
	m.request(s.URL, 100, nil)
	wait.For(t, "the download", arrived)
	m.clear()
	close(finish)
	idle(t, m)
	body, _ := m.paths(s.URL)
	if fileThere(body) {
		t.Error("it went to disk")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) != 0 || m.held != 0 {
		t.Errorf("%d entries, %d bytes", len(m.entries), m.held)
	}
}

// What's let go of as it's written to disk stays off it, and out of memory.
func TestForgetWhileWriting(t *testing.T) {
	data := picture(t, 8, 8)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer s.Close()
	m, _ := testCache(t)
	m.disk.Lock() // the file waits for its place
	m.request(s.URL, 100, nil)
	wait.Until(t, "the write", func() bool {
		tmp, _ := filepath.Glob(filepath.Join(m.dir, "tmp-*"))
		return len(tmp) > 0
	})
	// As forget, which had the disk first.
	m.dropLocked(func(key) bool { return true })
	m.disk.Unlock()
	idle(t, m)
	if files, _ := os.ReadDir(m.dir); len(files) != 0 {
		t.Errorf("%d files stay on disk", len(files))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) != 0 || m.held != 0 {
		t.Errorf("%d entries, %d bytes", len(m.entries), m.held)
	}
}

// A 304's answer isn't written for a picture let go of as the server was asked.
func TestForgetWhileRevalidating(t *testing.T) {
	data := picture(t, 8, 8)
	arrived, finish := make(chan struct{}), make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", `"1"`)
		if r.Header.Get("If-None-Match") == "" {
			w.Write(data)
			return
		}
		close(arrived)
		<-finish
		w.WriteHeader(http.StatusNotModified)
	}))
	defer s.Close()
	m, _ := testCache(t)
	m.preload(s.URL)
	idle(t, m)
	m.request(s.URL, 100, nil)
	wait.For(t, "the question", arrived)
	m.forget(s.URL)
	close(finish)
	idle(t, m)
	if files, _ := os.ReadDir(m.dir); len(files) != 0 {
		t.Errorf("%d files stay on disk", len(files))
	}
}

// Preloading fills the disk, not memory, and gives up on nothing however long it
// waits for a worker.
func TestPreload(t *testing.T) {
	data := picture(t, 8, 8)
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(data)
	}))
	defer s.Close()
	m, _ := testCache(t)
	m.preload(s.URL)
	idle(t, m)
	m.mu.Lock()
	held, n := m.held, len(m.entries)
	m.mu.Unlock()
	if held != 0 || n != 0 {
		t.Errorf("preloading holds %d bytes, %d entries", held, n)
	}
	get(t, m, s.URL, 100)
	if hits.Load() != 1 {
		t.Errorf("downloaded %d times", hits.Load())
	}
}

// An image leaves no timer set as it goes: neither its fade's next step
// nor the retry of a picture that failed.
func TestImageCancelsTimers(t *testing.T) {
	data := picture(t, 8, 8)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer s.Close()
	m, _ := testCache(t)
	was := shared
	shared = m
	defer func() { shared = was }()
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			Image(s.URL + "/bad")
			Image(s.URL + "/good")
		})
	}, 200, 200)
	// The failure sets a retry, the picture a fade, in a frame each.
	for tt.Timers() < 2 {
		wait.Until(t, "a picture or its failure", tt.FrameRequested)
		tt.Frame()
	}
	shown.Set(false)
	tt.Frame()
	if n := tt.Timers(); n != 0 {
		t.Errorf("the images left %d timers set", n)
	}
}

// A view told of another failure while its retry waits keeps one retry:
// the one set before is cancelled, not left to ask as well.
func TestRetryReplacesRetry(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	defer s.Close()
	m, clock := testCache(t)
	was := shared
	shared = m
	defer func() { shared = was }()
	tt := ui.NewTester(func() { Load(s.URL) }, 100, 100)
	for tt.Timers() < 1 {
		wait.Until(t, "the failure", tt.FrameRequested)
		tt.Frame()
	}
	// Another asks for it once it may be asked again, and fails: the
	// view waiting hears of it.
	*clock = clock.Add(retryAfter + time.Second)
	m.request(s.URL, defaultSide, nil)
	wait.Until(t, "the second failure told", func() bool { return hits.Load() == 2 && tt.FrameRequested() })
	tt.Frame()
	if n := tt.Timers(); n != 1 {
		t.Errorf("%d timers set, want the one retry", n)
	}
}
