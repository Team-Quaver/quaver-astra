//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// A page's file chooser: WebKitWebView::run-file-chooser hands over a
// WebKitFileChooserRequest when an <input type="file"> opens. Returning
// false lets WebKitGTK show the native GTK file chooser; returning true
// handles the request by calling select_files or cancel.

var (
	webkitFileChooserRequestGetSelectMultiple func(req ptr) bool
	webkitFileChooserRequestSelectFiles       func(req ptr, files **byte)
	webkitFileChooserRequestCancel            func(req ptr)

	cbFileChooser ptr

	bindFileChoosersOnce sync.Once
	fileChoosersBound    bool

	// handleFileChooser is (*window).fileChooser once LinkFileChoosers linked it.
	handleFileChooser func(w *window, req ptr) bool
)

// initFileChooserCallbacks creates the single purego callback for the
// run-file-chooser signal; every web view connects it, and it calls into
// handleFileChooser only after LinkFileChoosers links it.
func initFileChooserCallbacks() {
	cbFileChooser = purego.NewCallback(func(web, req, data ptr) bool {
		w := theBackend.window(data)
		if w == nil || !w.h.HandlesFileChooser() || handleFileChooser == nil {
			return false
		}
		return handleFileChooser(w, req)
	})
}

// LinkFileChoosers links the code of pages' file choosers, when the app
// first listens to them (Page.OnFileChooser).
func LinkFileChoosers() {
	if !webViewBuilt {
		return
	}
	handleFileChooser = (*window).fileChooser
}

func bindFileChoosers() bool {
	bindFileChoosersOnce.Do(func() {
		w := libWebKit
		fileChoosersBound = bind(w, &webkitFileChooserRequestGetSelectMultiple, "webkit_file_chooser_request_get_select_multiple") &&
			bind(w, &webkitFileChooserRequestSelectFiles, "webkit_file_chooser_request_select_files") &&
			bind(w, &webkitFileChooserRequestCancel, "webkit_file_chooser_request_cancel")
	})
	return fileChoosersBound
}

func (w *window) fileChooser(req ptr) bool {
	if !bindFileChoosers() {
		return false
	}
	resp := w.h.FileChooser(platform.FileChooserRequest{
		Multiple: webkitFileChooserRequestGetSelectMultiple(req),
	})
	switch resp.Decision {
	case platform.FileChooserFiles:
		strs := make([]*byte, len(resp.Paths)+1) // NULL-terminated
		for i, p := range resp.Paths {
			strs[i] = cs(p)
		}
		webkitFileChooserRequestSelectFiles(req, &strs[0])
		runtime.KeepAlive(strs)
		return true
	case platform.FileChooserCancel:
		webkitFileChooserRequestCancel(req)
		return true
	default:
		return false
	}
}
