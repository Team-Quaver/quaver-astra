// Package netimage shows pictures from the network, in any window of native UI:
//
//	netimage.Image("https://example.com/cat.jpg").Style(s.Width(80), s.Height(80), s.Radius(8))
//
// It is what a feed, a chat or a shop needs of every picture: while it comes a
// placeholder holds its place; once it came it fades in. Pictures stay in memory
// as long as there is room, and on disk across runs, as their servers' caching
// headers say, so a list scrolled back shows them at once and a phone offline
// shows what it had. What's on screen downloads before what a fling left behind,
// which doesn't download at all if it's gone by its turn.
package netimage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // pictures
	_ "image/jpeg" // pictures
	_ "image/png"  // pictures
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Options say how a picture shows.
type Options struct {
	// Placeholder fills its place until it shows; by default the theme's
	// Border color.
	Placeholder style.Color
	// Fit says how it fills its element; Cover by default.
	Fit ui.Fit
	// MaxSide bounds the longest side of the bitmap kept, in pixels; by
	// default 2048. Give about what it shows at, on a screen of 3 pixels per
	// DIP: a list of 80 DIP thumbnails holds 240, not a phone's 4000 pixel
	// photos.
	MaxSide int
	// NoFade shows it at once.
	NoFade bool
}

// Image returns an element showing the picture at url: a placeholder, then
// the picture, fading in. Give it a size with Style; the picture fills it
// as Options.Fit says.
//
//	netimage.Image("https://example.com/cat.jpg").Style(s.Width(80), s.Height(80), s.Radius(8))
func Image(url string, o ...Options) ui.Element {
	c := ui.Current()
	var opt Options
	if len(o) > 0 {
		opt = o[0]
	}
	fit := opt.Fit
	if fit == 0 {
		fit = ui.Cover
	}
	fill := opt.Placeholder
	if !fill.IsSet() {
		fill = style.Palette.Border
	}
	src := Load(url, opt)
	// came is when the picture came, for its fade; opacity how far in it
	// is.
	var came time.Time
	opacity := ui.NewSignal(float32(1)).OwnedWrite() // written as the image shows
	root := ui.Box().BaseStyle(style.Overflow(style.Clip)).Role(ui.RoleImage)
	// stop cancels the fade's next step, as the image goes.
	stop := func() {}
	var fade func()
	fade = func() {
		k := float32(c.Now().Sub(came)) / float32(fadeTime)
		if k >= 1 {
			opacity.Set(1)
			return
		}
		// In sixteenths, which keep a few styles.
		opacity.Set(float32(int(k*16)) / 16)
		stop = c.After(16*time.Millisecond, fade)
	}
	ui.OnCleanup(func() { stop() })
	root.Children(func() {
		ui.Show(func() bool { return src.Get() == nil }, func() {
			ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(fill))
		}, func() {
			s := ui.Untrack(src.Get)
			if age := shared.age(url, side(opt.MaxSide)); !opt.NoFade && age >= 0 && age < fadeTime {
				came = c.Now().Add(-age)
				opacity.Set(0)
				stop = c.After(16*time.Millisecond, fade)
			}
			ui.Image(func() ui.ImageSource { return s }).Fit(fit).Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Opacity(opacity.Get()))
			}))
		})
	})
	return root
}

// Load returns a signal of the picture at url, nil until it comes, to draw
// it in some other way, as a ui.Avatar. A picture that fails to come is
// asked for again a while after, as long as the view lasts.
func Load(url string, o ...Options) ui.Reader[ui.ImageSource] {
	c := ui.Current()
	maxSide := 0
	if len(o) > 0 {
		maxSide = o[0].MaxSide
	}
	k := side(maxSide)
	var out *ui.Signal[ui.ImageSource]
	w := &waiter{}
	alive := true
	retry := func() {} // cancels the next ask
	// failed asks again once it may be asked again.
	var ask func()
	failed := func(err error) {
		if err != nil {
			retry()
			retry = c.After(retryAfter, ask)
		}
	}
	// ask runs as a handler does, after the view is made: it writes.
	ask = func() {
		if !alive {
			return
		}
		src, _, err := shared.request(url, k, w)
		if src == nil && err == nil {
			return // coming: w hears of it
		}
		// One retry at a time: told of a failure while one waits, as
		// another view asked again, the new one replaces it.
		retry()
		retry = func() {}
		if src != nil {
			out.Set(src)
		} else {
			failed(err)
		}
	}
	w.fn = func() { c.Post(ask) }
	// The first ask, as the view is made, gives the signal its value: a
	// picture in the cache shows at once.
	src, _, err := shared.request(url, k, w)
	out = ui.NewSignal(src)
	if src == nil {
		failed(err)
	}
	ui.OnCleanup(func() {
		alive = false
		retry()
		shared.leave(url, k, w)
	})
	return out
}

// side returns the longest side of bitmaps of MaxSide.
func side(maxSide int) int {
	if maxSide <= 0 {
		return defaultSide
	}
	return maxSide
}

// waiter is a view waiting for a picture, which fn tells it came, from any
// goroutine.
type waiter struct{ fn func() }

// Preload downloads pictures to disk before they show, as the next page of a
// list that's about to come.
func Preload(urls ...string) {
	for _, u := range urls {
		shared.preload(u)
	}
}

// Forget takes a picture out of memory and off the disk: its next showing
// downloads it again.
func Forget(url string) {
	shared.forget(url)
}

// Clear empties the memory and the disk of pictures.
func Clear() {
	shared.clear()
}

// SetClient sets what downloads pictures, as one that signs requests in.
func SetClient(c *http.Client) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.client = c
}

const (
	fadeTime    = 180 * time.Millisecond
	defaultSide = 2048
	// memoryLimit bounds the pixels held, in bytes.
	memoryLimit = 128 << 20
	// diskLimit bounds the pictures on disk, in bytes.
	diskLimit = 256 << 20
	// workers download at a time.
	workers = 6
	// abandoned is how long after its last showing a picture still waiting
	// is given up: a fling went past it.
	abandoned = 2 * time.Second
	// onScreen is how long after its last showing a picture may still show.
	onScreen = 2 * time.Second
	// maxBytes and maxPixels bound what one picture may ask of the phone.
	maxBytes  = 64 << 20
	maxPixels = 64 << 20
	// tooManyEntries sweeps what failed and what's no longer asked for.
	tooManyEntries = 2048
	// retryAfter waits before asking again for what failed.
	retryAfter = 10 * time.Second
	// defaultFresh is how long a picture is trusted whose server says nothing.
	defaultFresh = 7 * 24 * time.Hour
)

// key names a picture at a size, in memory.
type key struct {
	url  string
	side int
}

type entry struct {
	key  key
	src  ui.ImageSource
	size int64
	err  error
	// used is its last showing, came when it came to memory, failed when it
	// last failed.
	used, came, failed time.Time
	// loading says a worker has it or it waits for one.
	loading bool
	// fresh says the disk's copy showed at once, not after a wait: no fade.
	fresh bool
	// preload goes to disk alone, and isn't given up; forgotten was let go of as
	// it downloads, and keeps nothing.
	preload, forgotten bool
	// waiters are the views waiting for it.
	waiters []*waiter
}

type cache struct {
	mu        sync.Mutex
	entries   map[key]*entry
	queue     []*entry
	running   int
	held      int64
	client    *http.Client
	dir       string
	pruned    bool
	tmpSeq    uint64
	activeTmp map[string]struct{}
	once      sync.Once
	now       func() time.Time
	// disk is held while files are put where they're read, and while what's
	// forgotten is removed: before mu, and not by what the views wait for.
	disk sync.Mutex
	// limit is memoryLimit, smaller in tests.
	limit int64
}

var shared = newCache()

func newCache() *cache {
	return &cache{entries: map[key]*entry{}, now: time.Now, limit: memoryLimit}
}

// request returns the picture, and starts bringing it if it's not there: w,
// unless nil, is told when it comes or fails. age is how long ago it came, or
// -1 for long enough not to fade.
func (m *cache) request(url string, side int, w *waiter) (ui.ImageSource, time.Duration, error) {
	m.once.Do(func() {
		// Short of memory, the system would rather end the app.
		mygo.App.OnMemoryWarning(m.dropMemory)
	})
	k := key{url, side}
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[k]
	if e == nil {
		e = &entry{key: k}
		m.entries[k] = e
	}
	e.used = now
	if e.src != nil {
		age := now.Sub(e.came)
		if e.fresh {
			age = -1
		}
		return e.src, age, nil
	}
	if w != nil && !slices.Contains(e.waiters, w) {
		e.waiters = append(e.waiters, w)
	}
	if !e.loading && (e.err == nil || now.Sub(e.failed) >= retryAfter) {
		e.loading = true
		m.queue = append(m.queue, e)
		m.startLocked()
	}
	return nil, -1, e.err
}

// age returns how long ago the picture came, -1 for long enough not to
// fade or not there.
func (m *cache) age(url string, side int) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[key{url, side}]
	if e == nil || e.src == nil || e.fresh {
		return -1
	}
	return m.now().Sub(e.came)
}

// leave takes w off the views waiting for a picture, as its view goes: one
// no view waits for is given up, as a fling leaves it behind.
func (m *cache) leave(url string, side int, w *waiter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.entries[key{url, side}]; e != nil {
		if i := slices.Index(e.waiters, w); i >= 0 {
			e.waiters = slices.Delete(e.waiters, i, i+1)
		}
	}
}

// preload downloads a picture to disk, unless it's there or on its way.
func (m *cache) preload(url string) {
	k := key{url: url}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries[k] != nil {
		return
	}
	e := &entry{key: k, preload: true, loading: true, used: m.now()}
	m.entries[k] = e
	m.queue = append(m.queue, e)
	m.startLocked()
}

// startLocked gives workers what waits, the last asked for first: what's on
// screen now. What no view waits for any more, and wasn't asked for a while,
// is gone by its turn, and leaves.
func (m *cache) startLocked() {
	var told []*waiter
	for m.running < workers && len(m.queue) > 0 {
		e := m.queue[len(m.queue)-1]
		m.queue = m.queue[:len(m.queue)-1]
		if e.forgotten {
			told = append(told, e.waiters...)
			e.waiters = nil
			continue
		}
		if !e.preload && len(e.waiters) == 0 && m.now().Sub(e.used) > abandoned {
			e.loading = false
			told = append(told, e.waiters...)
			e.waiters = nil
			delete(m.entries, e.key)
			continue
		}
		m.running++
		go m.bring(e)
	}
	if len(m.entries) > tooManyEntries {
		now := m.now()
		for k, e := range m.entries {
			if e.src == nil && !e.loading && now.Sub(e.failed) >= retryAfter {
				told = append(told, e.waiters...)
				delete(m.entries, k)
			}
		}
	}
	if len(told) > 0 {
		go func() {
			for _, w := range told {
				w.fn()
			}
		}()
	}
}

func (m *cache) bring(e *entry) {
	r, err := m.fetch(e.key.url)
	var src ui.ImageSource
	size := int64(0)
	if err == nil && !e.preload {
		src, size, err = safeDecode(r.data, e.key.side)
		if err != nil && r.fallback != nil {
			// A 200 of what's no picture, as a captive portal's page: what it
			// had stands.
			src, size, err = safeDecode(r.fallback, e.key.side)
			r.store = nil
		} else if err != nil && r.fromDisk {
			// Spoiled: the next time asks the server.
			m.disk.Lock()
			if body, meta := m.paths(e.key.url); body != "" {
				os.Remove(body)
				os.Remove(meta)
			}
			m.disk.Unlock()
		}
	} else if err == nil && r.store != nil && !isPicture(r.data) {
		r.store = nil
	}
	m.mu.Lock()
	gone := e.forgotten
	m.mu.Unlock()
	if err == nil && r.store != nil && !gone {
		r.store(e)
	}
	m.mu.Lock()
	gone = e.forgotten // as it was written, too
	e.loading = false
	now := m.now()
	switch {
	case gone || e.preload:
		if m.entries[e.key] == e {
			delete(m.entries, e.key)
		}
	case err != nil:
		e.err, e.failed = err, now
	default:
		e.src, e.err, e.size = src, nil, size
		e.came, e.fresh = now, r.fromDisk && now.Sub(e.used) < 50*time.Millisecond
		m.held += size
		m.evictLocked(e)
	}
	waiters := e.waiters
	e.waiters = nil
	m.running--
	m.startLocked()
	m.mu.Unlock()
	for _, w := range waiters {
		w.fn()
	}
}

// isPicture reports whether data can be a picture, without decoding it all.
func isPicture(data []byte) bool {
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		return true
	}
	return bytes.Contains(data[:min(len(data), 4096)], []byte("<svg"))
}

// safeDecode decodes what came from anywhere, which a decoder may panic on, and
// which may say it's enormous: a small file can ask for gigabytes, which would
// end the app.
func safeDecode(data []byte, side int) (src ui.ImageSource, size int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("netimage: decoding: %v", r)
		}
	}()
	if c, _, cerr := image.DecodeConfig(bytes.NewReader(data)); cerr == nil && int64(c.Width)*int64(c.Height) > maxPixels {
		return nil, 0, fmt.Errorf("netimage: %d×%d pixels is too many", c.Width, c.Height)
	}
	return decode(data, side)
}

// decode makes the bitmap, no larger than side pixels a side and upright
// as a photo's EXIF orientation says (ui.DecodeBitmapScaled): on this
// goroutine, off the main thread.
func decode(data []byte, side int) (ui.ImageSource, int64, error) {
	b, err := ui.DecodeBitmapScaled(data, side)
	if err != nil {
		// An SVG, which has no pixels to scale.
		s, serr := ui.ParseSVG(data)
		if serr != nil {
			return nil, 0, err
		}
		return s, int64(len(data)), nil
	}
	w, h := b.Size()
	return b, int64(w) * int64(h) * 4, nil
}

// evictLocked lets go of the pictures shown longest ago, down to the limit, but
// keep, which just came, and what showed a moment ago: pictures on screen that
// don't fit the limit go over it, rather than each pushing out the next for good.
func (m *cache) evictLocked(keep *entry) {
	if m.held <= m.limit {
		return
	}
	now := m.now()
	for _, e := range m.heldOldestFirstLocked() {
		if m.held <= m.limit || now.Sub(e.used) < onScreen {
			return
		}
		if e != keep {
			m.held -= e.size
			delete(m.entries, e.key)
		}
	}
}

func (m *cache) heldOldestFirstLocked() []*entry {
	var held []*entry
	for _, e := range m.entries {
		if e.src != nil {
			held = append(held, e)
		}
	}
	slices.SortFunc(held, func(a, b *entry) int { return a.used.Compare(b.used) })
	return held
}

// dropMemory lets go of the oldest three quarters. What's on screen is the last
// to go: a window that hasn't built lately still shows it, and would flicker.
func (m *cache) dropMemory() {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := m.held / 4
	for _, e := range m.heldOldestFirstLocked() {
		if m.held <= target {
			return
		}
		m.held -= e.size
		delete(m.entries, e.key)
	}
}

func (m *cache) forget(url string) {
	m.dropLocked(func(k key) bool { return k.url == url })
	m.disk.Lock()
	defer m.disk.Unlock()
	if body, meta := m.paths(url); body != "" {
		os.Remove(body)
		os.Remove(meta)
	}
}

func (m *cache) clear() {
	m.dropLocked(func(key) bool { return true })
	m.disk.Lock()
	defer m.disk.Unlock()
	if dir := m.directory(); dir != "" {
		os.RemoveAll(dir)
	}
}

// dropLocked lets go of the entries match says: those downloading finish for
// nothing, keeping nothing, as after logging out.
func (m *cache) dropLocked(match func(key) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, e := range m.entries {
		if !match(k) {
			continue
		}
		e.forgotten = true
		m.held -= e.size
		e.size = 0
		delete(m.entries, k)
	}
}

func (m *cache) directory() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		m.dir = filepath.Join(cache, "mygo-netimage")
	}
	return m.dir
}

func (m *cache) paths(url string) (body, meta string) {
	dir := m.directory()
	if dir == "" {
		return "", ""
	}
	sum := sha256.Sum256([]byte(url))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(dir, name), filepath.Join(dir, name+".json")
}

// metadata is what a picture's response said of its caching.
type metadata struct {
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"lastModified,omitempty"`
	CacheControl string    `json:"cacheControl,omitempty"`
	Expires      string    `json:"expires,omitempty"`
	FreshUntil   time.Time `json:"freshUntil"`
}

// fetched is what fetch found.
type fetched struct {
	data []byte
	// fromDisk says it took no download; store writes it to disk, once it's
	// known to be a picture; fallback is the disk's copy, older, while data is
	// new.
	fromDisk bool
	store    func(*entry)
	fallback []byte
}

// fetch returns the picture's bytes, from disk while they're fresh, asking the
// server whether they changed once they aren't. A phone offline shows what it
// has, however old.
func (m *cache) fetch(url string) (fetched, error) {
	body, metaPath := m.paths(url)
	var meta metadata
	var cached []byte
	if body != "" {
		if d, err := os.ReadFile(body); err == nil {
			cached = d
			if raw, err := os.ReadFile(metaPath); err == nil {
				json.Unmarshal(raw, &meta)
			}
			if m.now().Before(meta.FreshUntil) {
				return fetched{data: cached, fromDisk: true}, nil
			}
		}
	}
	stale := fetched{data: cached, fromDisk: true}
	m.mu.Lock()
	client := m.client
	m.mu.Unlock()
	if client == nil {
		client = http.DefaultClient
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fetched{}, err
	}
	if cached != nil {
		if meta.ETag != "" {
			req.Header.Set("If-None-Match", meta.ETag)
		}
		if meta.LastModified != "" {
			req.Header.Set("If-Modified-Since", meta.LastModified)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		if cached != nil {
			return stale, nil
		}
		return fetched{}, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotModified && cached != nil:
		// What it doesn't say again stays as the picture came with it.
		h := http.Header{}
		h.Set("ETag", meta.ETag)
		h.Set("Last-Modified", meta.LastModified)
		h.Set("Cache-Control", meta.CacheControl)
		h.Set("Expires", meta.Expires)
		maps.Copy(h, res.Header)
		next := m.metadataOf(&http.Response{Header: h})
		stale.store = func(e *entry) {
			m.place(e, func() { m.writeMeta(metaPath, next) })
		}
		return stale, nil
	case res.StatusCode != http.StatusOK:
		if cached != nil && res.StatusCode >= 500 {
			return stale, nil
		}
		return fetched{}, fmt.Errorf("netimage: %s: %s", url, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err == nil && len(data) > maxBytes {
		err = fmt.Errorf("netimage: %s is larger than %d bytes", url, maxBytes)
	}
	if err != nil {
		if cached != nil {
			return stale, nil
		}
		return fetched{}, err
	}
	r := fetched{data: data, fallback: cached}
	if body != "" && !noStore(res) {
		meta := m.metadataOf(res)
		r.store = func(e *entry) { m.store(e, body, metaPath, data, meta) }
	}
	return r, nil
}

// cacheControl returns the directives of every Cache-Control line.
func cacheControl(res *http.Response) string {
	return strings.ToLower(strings.Join(res.Header.Values("Cache-Control"), ","))
}

func noStore(res *http.Response) bool {
	for part := range strings.SplitSeq(cacheControl(res), ",") {
		if strings.TrimSpace(part) == "no-store" {
			return true
		}
	}
	return false
}

// metadataOf reads Cache-Control's max-age and no-cache, then Expires, which
// is past when it's no date, as "0".
func (m *cache) metadataOf(res *http.Response) metadata {
	meta := metadata{
		ETag: res.Header.Get("ETag"), LastModified: res.Header.Get("Last-Modified"),
		CacheControl: cacheControl(res), Expires: res.Header.Get("Expires"),
	}
	now := m.now()
	fresh := defaultFresh
	found := false
	for part := range strings.SplitSeq(cacheControl(res), ",") {
		part = strings.TrimSpace(part)
		if part == "no-cache" {
			fresh, found = 0, true
			break
		}
		if v, ok := strings.CutPrefix(part, "max-age="); ok {
			const maxSeconds = uint64(math.MaxInt64 / time.Second)
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				if n > maxSeconds {
					fresh = time.Duration(math.MaxInt64)
				} else {
					fresh = time.Duration(n) * time.Second
				}
				found = true
			} else if errors.Is(err, strconv.ErrRange) {
				fresh, found = time.Duration(math.MaxInt64), true
			}
		}
	}
	if v := res.Header.Get("Expires"); !found && v != "" {
		fresh = 0
		if t, err := http.ParseTime(v); err == nil {
			fresh = t.Sub(now)
		}
	}
	meta.FreshUntil = now.Add(fresh)
	return meta
}

// place runs f, which puts e's files where they're read, unless e was forgotten.
// Forgetting removes them once f is done, if it didn't come first.
func (m *cache) place(e *entry, f func()) {
	m.disk.Lock()
	defer m.disk.Unlock()
	m.mu.Lock()
	gone := e.forgotten
	m.mu.Unlock()
	if !gone {
		f()
	}
}

// store writes the picture, whole or not at all, as other goroutines read it.
func (m *cache) store(e *entry, body, metaPath string, data []byte, meta metadata) {
	dir := filepath.Dir(body)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	m.mu.Lock()
	m.tmpSeq++
	prefix := fmt.Sprintf("tmp-%d-", m.tmpSeq)
	if m.activeTmp == nil {
		m.activeTmp = map[string]struct{}{}
	}
	m.activeTmp[prefix] = struct{}{}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.activeTmp, prefix)
		m.mu.Unlock()
	}()
	tmp, err := os.CreateTemp(dir, prefix)
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	placed := false
	if err == nil {
		m.place(e, func() {
			if os.Rename(tmp.Name(), body) == nil {
				placed = true
				m.writeMeta(metaPath, meta)
			}
		})
	}
	if !placed {
		os.Remove(tmp.Name())
		return
	}
	m.mu.Lock()
	first := !m.pruned
	m.pruned = true
	m.mu.Unlock()
	if first {
		go m.prune(dir, diskLimit)
	}
}

func (m *cache) writeMeta(path string, meta metadata) {
	if raw, err := json.Marshal(meta); err == nil {
		os.WriteFile(path, raw, 0o644)
	}
}

// prune removes what was written longest ago, once a run: a cache may not grow
// without end on a phone.
func (m *cache) prune(dir string, limit int64) {
	m.disk.Lock()
	defer m.disk.Unlock()
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	m.mu.Lock()
	active := make([]string, 0, len(m.activeTmp))
	for prefix := range m.activeTmp {
		active = append(active, prefix)
	}
	m.mu.Unlock()
	isActive := func(name string) bool {
		for _, prefix := range active {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
		return false
	}
	type file struct {
		path string
		size int64
		at   time.Time
	}
	var all []file
	var total int64
	for _, f := range files {
		info, err := f.Info()
		if err != nil || strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		if strings.HasPrefix(f.Name(), "tmp-") {
			if !isActive(f.Name()) {
				os.Remove(filepath.Join(dir, f.Name())) // of a run that ended early
			}
			continue
		}
		all = append(all, file{filepath.Join(dir, f.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	slices.SortFunc(all, func(a, b file) int { return a.at.Compare(b.at) })
	for _, f := range all {
		if total <= limit {
			return
		}
		os.Remove(f.path)
		os.Remove(f.path + ".json")
		total -= f.size
	}
}
