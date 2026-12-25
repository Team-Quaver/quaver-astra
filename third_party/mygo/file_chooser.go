package mygo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

var (
	errFileChooserHandled = errors.New("mygo: file chooser already handled")
	errFileChooserNoFiles = errors.New("mygo: file chooser requires at least one file path")
	errFileChooserSingle  = errors.New("mygo: file chooser does not allow multiple files")
)

// FileChooser is passed to Page.OnFileChooser listeners when a page's
// <input type="file"> element asks to choose files.
//
// A listener answers synchronously on the main thread by calling SetFiles
// to supply local file paths, Cancel to dismiss the chooser without
// showing a dialog, or Default to show the system file picker. Leaving it
// unanswered lets subsequent listeners run; if none answers, the system
// dialog is shown. Once answered, or once all listeners have returned, the
// FileChooser expires and further calls to SetFiles fail (and Cancel and
// Default do nothing).
//
// SetFiles validates the paths on disk without reading file contents; the
// web view streams the chosen files directly from disk.
type FileChooser struct {
	page        *Page
	multiple    bool
	directories bool

	mu       sync.Mutex
	settled  bool
	decision platform.FileChooserDecision
	paths    []string
}

// Page returns the page whose <input type="file"> opened the chooser.
func (fc *FileChooser) Page() *Page {
	if fc == nil {
		return nil
	}
	return fc.page
}

// IsMultiple reports whether the file input accepts multiple files
// (<input type="file" multiple>).
func (fc *FileChooser) IsMultiple() bool {
	if fc == nil {
		return false
	}
	return fc.multiple
}

// AllowsDirectories reports whether the file input accepts directories
// (such as <input type="file" webkitdirectory>). macOS and Windows report
// it; Linux WebKitGTK exposes no API for it and always reports false.
func (fc *FileChooser) AllowsDirectories() bool {
	if fc == nil {
		return false
	}
	return fc.directories
}

// SetFiles answers the file chooser with local absolute file paths.
// The files are validated with os.Stat without reading their contents, and
// handed to the web view so the page can stream them directly from disk.
//
// SetFiles fails if the chooser has already been answered or expired, if
// paths is empty, if more than one path is given when IsMultiple is false,
// if any path is not absolute or does not exist, or if any path is a
// directory when AllowsDirectories is false. A failed validation leaves
// the chooser open so the listener can recover by calling SetFiles again,
// Cancel, or Default.
func (fc *FileChooser) SetFiles(paths ...string) error {
	if fc == nil {
		return errFileChooserHandled
	}
	fc.mu.Lock()
	if fc.settled {
		fc.mu.Unlock()
		return errFileChooserHandled
	}
	fc.mu.Unlock()

	cleaned, err := validateFileChooserPaths(paths, fc.multiple, fc.directories)
	if err != nil {
		return err
	}

	fc.mu.Lock()
	defer fc.mu.Unlock()
	if fc.settled {
		return errFileChooserHandled
	}
	fc.settled = true
	fc.decision = platform.FileChooserFiles
	fc.paths = cleaned
	return nil
}

// Cancel dismisses the file chooser without showing the system dialog.
// It does nothing if the chooser has already been answered or expired.
func (fc *FileChooser) Cancel() {
	if fc == nil {
		return
	}
	fc.mu.Lock()
	if !fc.settled {
		fc.settled = true
		fc.decision = platform.FileChooserCancel
		fc.paths = nil
	}
	fc.mu.Unlock()
}

// Default lets the system file chooser dialog open for this request and
// stops calling further listeners. It does nothing if the chooser has
// already been answered or expired.
func (fc *FileChooser) Default() {
	if fc == nil {
		return
	}
	fc.mu.Lock()
	if !fc.settled {
		fc.settled = true
		fc.decision = platform.FileChooserDefault
		fc.paths = nil
	}
	fc.mu.Unlock()
}

func (fc *FileChooser) isSettled() bool {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.settled
}

func validateFileChooserPaths(paths []string, multiple, directories bool) ([]string, error) {
	if len(paths) == 0 {
		return nil, errFileChooserNoFiles
	}
	if !multiple && len(paths) > 1 {
		return nil, errFileChooserSingle
	}
	cleaned := make([]string, len(paths))
	for i, p := range paths {
		if p == "" || strings.ContainsRune(p, 0) {
			return nil, fmt.Errorf("mygo: file chooser: invalid file path %q", p)
		}
		if !filepath.IsAbs(p) {
			return nil, fmt.Errorf("mygo: file chooser: path %q must be absolute", p)
		}
		clean := filepath.Clean(p)
		info, err := os.Stat(clean)
		if err != nil {
			return nil, fmt.Errorf("mygo: file chooser: %w", err)
		}
		if info.IsDir() && !directories {
			return nil, fmt.Errorf("mygo: file chooser: %q is a directory", clean)
		}
		cleaned[i] = clean
	}
	return cleaned, nil
}

// OnFileChooser is called on the main thread when a page's <input type="file">
// element opens a file chooser. Call fc.SetFiles to answer with local paths
// the user already chose in the app, fc.Cancel to dismiss without showing a
// dialog, or fc.Default (or return without answering) to show the system
// file picker.
//
//	var pending string
//	page.OnFileChooser(func(fc *mygo.FileChooser) {
//		if pending == "" {
//			return // show the system dialog
//		}
//		path := pending
//		pending = ""
//		if err := fc.SetFiles(path); err != nil {
//			fc.Cancel()
//		}
//	})
//
// Listeners run synchronously on the main thread in registration order and
// stop as soon as one answers. Calling the returned off function removes
// the listener; once no listeners remain, the backend restores its default
// native behavior.
//
// What each platform does:
//
//   - macOS: WKWebView's open panel delegate. SetFiles passes file URLs
//     directly to the completion handler; Cancel passes nil (which fires
//     the input's cancel event); Default shows the standard NSOpenPanel
//     sheet.
//   - Linux: WebKitGTK's run-file-chooser signal. SetFiles and Cancel call
//     the request directly; Default lets WebKitGTK show the GTK file
//     chooser. AllowsDirectories is always false.
//   - Windows: WebView2's DevTools protocol (Page.setInterceptFileChooserDialog)
//     for the main document and same-process iframes (out-of-process
//     cross-origin iframes are not intercepted). SetFiles writes paths
//     through DOM.setFileInputFiles; Default opens MyGo's native open
//     dialog and writes the user's choice back; Cancel leaves the input
//     unchanged without firing a DOM cancel event.
//   - Mobile and browsers: no-op; file inputs keep the platform's default
//     picker.
func (p *Page) OnFileChooser(fn func(fc *FileChooser)) (off func()) {
	if p == nil || p.w == nil || fn == nil {
		return func() {}
	}
	fileChoosersOnce.Do(func() {
		fileChoosers = handleFileChooser
		linkFileChoosers()
	})
	remove := p.w.onFileChooser.add(fn, false)
	syncFileChooserIntercept(p.w, true)
	return func() {
		remove()
		syncFileChooserIntercept(p.w, false)
	}
}

var (
	fileChoosersOnce sync.Once
	// fileChoosers is handleFileChooser once an app listens to file
	// choosers, which leaves its code, and the backends', out of apps that
	// don't. It is set before the first listener is added, which
	// windowHandler.FileChooser checks first.
	fileChoosers func(w *Window, req platform.FileChooserRequest) platform.FileChooserResponse
)

func (h *windowHandler) HandlesFileChooser() bool { return h.w.onFileChooser.len() > 0 }

func (h *windowHandler) FileChooser(req platform.FileChooserRequest) platform.FileChooserResponse {
	if h.w.onFileChooser.len() == 0 || fileChoosers == nil {
		return platform.FileChooserResponse{Decision: platform.FileChooserDefault}
	}
	return fileChoosers(h.w, req)
}

func handleFileChooser(w *Window, req platform.FileChooserRequest) platform.FileChooserResponse {
	fc := &FileChooser{
		page:        w.pg,
		multiple:    req.Multiple,
		directories: req.Directories,
	}
	prev := w.inFileChooser
	w.inFileChooser = true
	for _, fn := range w.onFileChooser.snapshot() {
		fn(fc)
		if fc.isSettled() {
			break
		}
	}
	w.inFileChooser = prev
	fc.mu.Lock()
	if !fc.settled {
		fc.settled = true
		fc.decision = platform.FileChooserDefault
	}
	resp := platform.FileChooserResponse{
		Decision: fc.decision,
		Paths:    fc.paths,
	}
	fc.paths = nil
	fc.mu.Unlock()
	return resp
}

func fileChooserPage(w *Window) platform.FileChooserPage {
	if w.native == nil {
		return nil
	}
	var pg platform.Page = w.native
	if v, ok := w.native.(*webViewNative); ok {
		pg = v.web
	}
	fc, _ := pg.(platform.FileChooserPage)
	return fc
}

func syncFileChooserIntercept(w *Window, wait bool) {
	if !wait {
		onMain(func() {
			if fc := fileChooserPage(w); fc != nil {
				fc.SetFileChooserIntercept(w.onFileChooser.len() > 0, nil)
			}
		})
		return
	}
	if isMainThread() {
		fc := fileChooserPage(w)
		if fc == nil {
			return
		}
		if w.inFileChooser {
			fc.SetFileChooserIntercept(w.onFileChooser.len() > 0, nil)
			return
		}
		ch := make(chan struct{}, 1)
		fc.SetFileChooserIntercept(w.onFileChooser.len() > 0, func() { deliver(ch, struct{}{}) })
		await(ch)
		return
	}
	ch := make(chan struct{}, 1)
	if !postMain(func() {
		fc := fileChooserPage(w)
		if fc == nil {
			deliver(ch, struct{}{})
			return
		}
		fc.SetFileChooserIntercept(w.onFileChooser.len() > 0, func() { deliver(ch, struct{}{}) })
	}) {
		return
	}
	<-ch
}
