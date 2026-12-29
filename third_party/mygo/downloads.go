package mygo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/internal/platform"
)

// ErrDownloadCanceled is what a download the app canceled ends with: the
// errors Page.OnDownloadDone reports wrap it, whatever the engine's own
// cause.
var ErrDownloadCanceled error = platform.DownloadError("mygo: download canceled")

// DownloadEvent is passed to Page.OnWillDownload listeners. Setting Path
// chooses where the file goes; preventing the event cancels the download.
// ControlDownload follows and controls the download it announces.
type DownloadEvent struct {
	Preventable
	// URL of the download.
	URL string
	// SuggestedName is the file name the page or the server suggests, with
	// underscores on Windows for what no file name there can have.
	SuggestedName string
	// Path is where the file is saved: by default SuggestedName in the
	// Downloads directory, numbered when a file, or a download that still
	// runs, has that name. A file already at a Path listeners set is
	// replaced.
	Path string
}

// Download is a finished download, passed to Page.OnDownloadDone.
type Download struct {
	URL  string
	Path string
	// Err is why the download failed, or nil. It wraps ErrDownloadCanceled
	// when the app canceled it (DownloadControl.Cancel).
	Err error
}

// OnWillDownload is called when a page starts a download: a link with the
// download attribute, or a response the page cannot show, such as a file
// sent as an attachment. Without listeners, downloads are saved to the
// Downloads directory, and those of an untrusted page
// (PageOptions.Untrusted) are canceled.
func (p *Page) OnWillDownload(fn func(e *DownloadEvent)) (off func()) {
	return p.w.onWillDownload.add(fn, false)
}

// OnDownloadDone is called when a download ended.
func (p *Page) OnDownloadDone(fn func(d *Download)) (off func()) {
	return p.w.onDownloadDone.add(fn, false)
}

// DownloadStarted asks the listeners where to save a download, and
// returns where, "" to cancel it. A scheme download's writer calls it with
// servingScheme set, and takes its controls' write from schemeControl.
func (h *windowHandler) DownloadStarted(url, suggested string) string {
	// A listener that runs the event loop (a dialog) may start others.
	served := servingScheme
	servingScheme = false
	w := h.w
	if w.untrusted && w.onWillDownload.len() == 0 {
		return ""
	}
	name := filepath.Base(filepath.Clean("/" + strings.ReplaceAll(suggested, `\`, "/")))
	if runtime.GOOS == "windows" {
		name = windowsFileName(name)
	}
	if name == "/" || name == "." || name == "" {
		name = "download"
	}
	e := &DownloadEvent{URL: url, SuggestedName: name}
	if dir, err := App.Path(PathDownloads); err == nil && os.MkdirAll(dir, 0o755) == nil {
		e.Path = uniquePath(filepath.Join(dir, name))
	}
	first := e.Path
	downloadMoved(w, "", first) // others may start while a listener runs
	fire1(&w.onWillDownload, e)
	path := e.Path
	if e.prevented {
		path = ""
	}
	downloadMoved(w, first, path)
	if c := downloadControls.Load(); c != nil {
		c.started(w, e, path, served)
	}
	return path
}

// windowsFileName returns name with an underscore for each character that
// no file name has on Windows, as browsers save it, "" if nothing is left.
// Most of them fail to make a file, but a colon hides what is saved: it
// goes to a stream of the file named before the colon, which looks empty.
func windowsFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	// Windows drops dots and spaces at the end; "\" is Base's of no name.
	name = strings.TrimRight(name, `. \`)
	if name != "" && !filepath.IsLocal(name) {
		name = "_" + name // a device, such as NUL
	}
	return name
}

// servingScheme tells DownloadStarted that the core serves the download
// itself (downloadWriter), whose controls' write it leaves in
// schemeControl, nil unless the app controls it: a func, so that what
// every app runs names none of the controls' types. Main thread.
var (
	servingScheme bool
	schemeControl func(w *downloadWriter, n int) error
)

// runningDownloads are the pages of the downloads that run, by where each is
// saved, in lower case as many file systems ignore it. The file may not be
// there yet: the core makes that of a custom scheme's after it got the name.
// Main thread.
var runningDownloads = map[string]*Window{}

// downloadMoved replaces from, where a running download of w was to be
// saved, by to: "" for one that starts, or that ended.
func downloadMoved(w *Window, from, to string) {
	delete(runningDownloads, strings.ToLower(from))
	if to != "" {
		runningDownloads[strings.ToLower(to)] = w
	}
}

func (h *windowHandler) DownloadFinished(url, path string, err error) {
	downloadMoved(h.w, path, "")
	if c := downloadControls.Load(); c != nil {
		err = c.ended(h.w, url, path, err)
	}
	fire1(&h.w.onDownloadDone, &Download{URL: url, Path: path, Err: err})
}

// stopDownloads lets the writers of w's scheme downloads go, which a
// paused one holds: w is going away. A function rather than a method,
// which spares every app an entry of Window's method table.
func stopDownloads(w *Window) {
	if c := downloadControls.Load(); c != nil {
		c.closed(w)
	}
}

// uniquePath numbers path, like "name (2).ext", when a file or a running
// download has its name.
func uniquePath(path string) string {
	free := func(path string) bool {
		if w := runningDownloads[strings.ToLower(path)]; w != nil && !w.IsDestroyed() {
			return false // a closed window's page reports no end
		}
		_, err := os.Lstat(path)
		return err != nil
	}
	if free(path) {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		p := base + " (" + strconv.Itoa(i) + ")" + ext
		if free(p) {
			return p
		}
	}
}

// DownloadControl follows and controls a download: its progress, pausing,
// resuming and canceling. ControlDownload returns it.
type DownloadControl struct {
	// e is the event ControlDownload made it for, until the download
	// runs; w, url and path name the download once it runs, which state
	// tells (main thread, before state is stored).
	e         *DownloadEvent
	w         *Window
	url, path string
	// state is downloadRunning while the download runs, with
	// downloadServed when the core serves it itself (downloadWriter), a
	// custom scheme's download.
	state atomic.Uint32
	// onProgress's listeners read the progress from received and total
	// (main thread), which spares apps an instantiation of listeners.
	onProgress      listeners[func()]
	received, total int64
	// canceled records that the app canceled the download, so that how it
	// ended is reported as ErrDownloadCanceled whatever the engine names;
	// watch that it has progress listeners, watched that the engine was
	// asked to report its progress (DownloadWatch).
	canceled, watch, watched atomic.Bool
	// written is the bytes of a scheme download its writer wrote, reported
	// the bytes it reported last, length the Content-Length its handler
	// announced (its writer's goroutine, until the download ends).
	written, reported, length int64

	// mu guards a scheme download's state: paused holds its writer until
	// wake closes, which Resume and stop do; stopped ends it.
	mu      sync.Mutex
	paused  bool
	stopped bool
	wake    chan struct{}
}

// DownloadControl.state's bits.
const (
	downloadRunning = 1 << iota
	downloadServed
)

// ControlDownload returns the controls of the download e announces, as
// WebView2's DownloadStarting and Electron's will-download hand theirs
// out: they report its progress, and pause, resume or cancel it while it
// runs. Call it from the OnWillDownload listener, which may keep the
// controls for later (a button, say); it returns the same controls for
// the same event there, and controls that control nothing once the
// listeners returned. They act once the download runs: Pause, Resume and
// Cancel reach nothing in the listener (prevent the event to cancel the
// download there), nor after it ended. Page.OnDownloadDone still reports
// how it ended.
//
// The controls are a function rather than methods of DownloadEvent so
// that apps that never call it link none of them.
func ControlDownload(e *DownloadEvent) *DownloadControl {
	if downloadControls.Load() == nil {
		onMain(linkDownloadControlFuncs)
	}
	if !isMainThread() {
		return &DownloadControl{} // not in a listener: controls nothing
	}
	for _, c := range announcedDownloads {
		if c.e == e {
			return c
		}
	}
	c := &DownloadControl{e: e}
	announcedDownloads = append(announcedDownloads, c)
	return c
}

// downloadControls holds what a page's downloads run once the app
// controls one, which the first ControlDownload sets. All but write run
// on the main thread.
var downloadControls atomic.Pointer[downloadControlFuncs]

type downloadControlFuncs struct {
	// started registers the controls of e, a download that runs from now
	// on saved at path, "" when it was canceled, if the app made any; for
	// a download the core serves (servingScheme), it leaves their write
	// in schemeControl.
	started func(w *Window, e *DownloadEvent, path string, served bool)
	// ended returns how w's download of url saved at path ended,
	// wrapping ErrDownloadCanceled when the app canceled it.
	ended func(w *Window, url, path string, err error) error
	// closed lets the writers of w's scheme downloads go, paused or not,
	// as w goes away.
	closed func(w *Window)
}

// announcedDownloads are the controls ControlDownload made in the
// OnWillDownload listeners of the download being announced (main thread).
var announcedDownloads []*DownloadControl

// controlNativeDownload pauses, resumes, cancels or watches the engine's
// download of a page, which linkNativeDownloadControls returns: the
// backend's (linkDownloadControls), which no backend method reaches, so
// that apps that never control a download link none of it. Tests replace
// it with the fake backend's. Main thread.
var (
	controlNativeDownload      func(p platform.Page, url, path string, action platform.DownloadAction) error
	linkNativeDownloadControls = linkDownloadControls
)

// controlledDownloads are the running downloads the app controls (main
// thread).
var controlledDownloads []*DownloadControl

// findControlled returns the index in controlledDownloads of w's download
// of url saved at path, which numbered names keep apart, or -1.
func findControlled(w *Window, url, path string) int {
	for i, c := range controlledDownloads {
		if c.w == w && c.url == url && c.path == path {
			return i
		}
	}
	return -1
}

// linkDownloadControlFuncs links the controls' code, the backend's too
// (main thread).
func linkDownloadControlFuncs() {
	if downloadControls.Load() != nil {
		return
	}
	controlNativeDownload = linkNativeDownloadControls(downloadProgressed)
	c := &downloadControlFuncs{
		started: func(w *Window, e *DownloadEvent, path string, served bool) {
			var c *DownloadControl
			for i, a := range announcedDownloads {
				if a.e == e {
					c, a.e = a, nil
					last := len(announcedDownloads) - 1
					announcedDownloads[i] = announcedDownloads[last]
					announcedDownloads[last] = nil
					announcedDownloads = announcedDownloads[:last]
					break
				}
			}
			if c == nil || path == "" {
				return
			}
			c.w, c.url, c.path = w, e.URL, path
			state := uint32(downloadRunning)
			if served {
				state |= downloadServed
				schemeControl = c.write
			}
			c.state.Store(state)
			controlledDownloads = append(controlledDownloads, c)
			if c.watch.Load() {
				// The backend keeps the download once DownloadStarted
				// returned: watch it on the next turn.
				postMain(c.watchEngine)
			}
		},
		ended: func(w *Window, url, path string, err error) error {
			i := findControlled(w, url, path)
			if i < 0 {
				return err
			}
			c := controlledDownloads[i]
			last := len(controlledDownloads) - 1
			controlledDownloads[i] = controlledDownloads[last]
			controlledDownloads[last] = nil
			controlledDownloads = controlledDownloads[:last]
			state := c.state.Swap(0)
			if state&downloadServed != 0 && err == nil && c.written != c.reported {
				// The last bytes of a scheme download, short of 64 KiB.
				c.received, c.total = c.written, c.length
				fire(&c.onProgress)
			}
			if err != nil && c.canceled.Load() && !errors.Is(err, ErrDownloadCanceled) {
				err = fmt.Errorf("%w: %w", ErrDownloadCanceled, err)
			}
			return err
		},
		closed: func(w *Window) {
			for _, c := range controlledDownloads {
				if c.w == w {
					c.stop()
				}
			}
		},
	}
	downloadControls.Store(c)
}

// downloadProgressed tells the progress listeners of the download of url
// saved at path, which the page of h heard of (platform.DownloadProgress).
func downloadProgressed(h platform.WindowHandler, url, path string, received, total int64) {
	if wh, ok := h.(*windowHandler); ok {
		if i := findControlled(wh.w, url, path); i >= 0 {
			c := controlledDownloads[i]
			c.received, c.total = received, total
			fire(&c.onProgress)
		}
	}
}

// OnProgress registers fn to run as the download's bytes arrive, with the
// bytes received so far and the total the server announced, 0 when it is
// unknown. It runs on the main thread. The returned function removes the
// listener.
func (c *DownloadControl) OnProgress(fn func(received, total int64)) (off func()) {
	off = c.onProgress.add(func() { fn(c.received, c.total) }, false)
	c.watch.Store(true)
	c.watchEngine()
	return off
}

// watchEngine has the engine report the download's progress, once it
// runs, once. Scheme downloads report their own.
func (c *DownloadControl) watchEngine() {
	if c.state.Load() == downloadRunning && c.watched.CompareAndSwap(false, true) {
		c.engine(platform.DownloadWatch)
	}
}

// Pause pauses a running download, which Resume continues. It returns
// ErrUnsupported for the engine's downloads on macOS and Linux, whose
// WKWebView and WebKitGTK can only cancel them, and an error outside a
// running download. Downloads of the app's own schemes pause everywhere.
func (c *DownloadControl) Pause() error { return c.setPaused(true) }

// Resume continues a paused download, with the same limits as Pause.
func (c *DownloadControl) Resume() error { return c.setPaused(false) }

func (c *DownloadControl) setPaused(paused bool) error {
	switch state := c.state.Load(); {
	case state&downloadRunning == 0:
		return platform.ErrNoDownload
	case state&downloadServed != 0:
		c.mu.Lock()
		if !c.stopped && paused != c.paused {
			if c.paused = paused; paused {
				c.wake = make(chan struct{})
			} else {
				close(c.wake)
			}
		}
		c.mu.Unlock()
		return nil
	}
	action := platform.DownloadResume
	if paused {
		action = platform.DownloadPause
	}
	return c.engine(action)
}

// Cancel stops a running download, which ends with ErrDownloadCanceled.
func (c *DownloadControl) Cancel() {
	state := c.state.Load()
	if state&downloadRunning == 0 {
		return // nothing to cancel, and no error to relabel
	}
	c.canceled.Store(true)
	if state&downloadServed != 0 {
		c.stop()
	} else {
		c.engine(platform.DownloadCancel)
	}
}

// engine has the engine pause, resume, cancel or watch the download.
func (c *DownloadControl) engine(action platform.DownloadAction) (err error) {
	err = platform.ErrNoDownload // the window went away
	c.w.do(func(n platform.Window) {
		var p platform.Page = n
		if v, ok := n.(*webViewNative); ok {
			p = v.web // a web view's download is its own engine's
		}
		if err = platform.ErrUnsupported; controlNativeDownload != nil {
			err = controlNativeDownload(p, c.url, c.path, action)
		}
	})
	return err
}

// stop ends a scheme download's writer, paused or not.
func (c *DownloadControl) stop() {
	c.mu.Lock()
	if !c.stopped {
		c.stopped = true
		if c.paused {
			close(c.wake)
		}
	}
	c.mu.Unlock()
}
