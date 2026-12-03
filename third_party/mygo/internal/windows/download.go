//go:build windows && (amd64 || arm64)

package windows

import (
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// keptDownload is a download in progress of a window: its URL and the
// path it is saved to, as the core knows them, and its
// ICoreWebView2DownloadOperation, a reference kept until the download
// ends.
type keptDownload struct {
	w         *window
	url, path string
	op        uintptr
}

// keptDownloads keeps the operations of downloads from when the app first
// controls one (LinkDownloadControls): before, a download's operation is
// released once it started, so that apps that never control one keep
// none. Main thread.
var keptDownloads struct {
	keep   func(w *window, url, path string, op uintptr)
	forget func(w *window, op uintptr)
	clear  func(w *window)
	list   []keptDownload
}

// downloadOperation returns the ICoreWebView2DownloadOperation of w's
// download of url saved at path, or 0 when none is running.
func downloadOperation(w *window, url, path string) uintptr {
	for _, d := range keptDownloads.list {
		if d.w == w && d.url == url && d.path == path {
			return d.op
		}
	}
	return 0
}

func keepDownload(w *window, url, path string, op uintptr) {
	keptDownloads.list = append(keptDownloads.list, keptDownload{w, url, path, op})
}

// forgetDownload forgets w's download of op, which ended, and releases
// its operation.
func forgetDownload(w *window, op uintptr) {
	list := keptDownloads.list
	for i, d := range list {
		if d.w == w && d.op == op {
			last := len(list) - 1
			list[i] = list[last]
			list[last] = keptDownload{}
			keptDownloads.list = list[:last]
			release(op)
			return
		}
	}
}

// clearDownloads releases the operations of w, going away.
func clearDownloads(w *window) {
	list := keptDownloads.list[:0]
	for _, d := range keptDownloads.list {
		if d.w == w {
			release(d.op)
		} else {
			list = append(list, d)
		}
	}
	clear(keptDownloads.list[len(list):])
	keptDownloads.list = list
}

// downloadProgress reports the progress of watched downloads, which
// LinkDownloadControls is given.
var downloadProgress platform.DownloadProgress

// LinkDownloadControls returns the download controls of a window's or a
// web view's page (platform.DownloadAction), when the app first controls
// a download: no method of the backend reaches them, so that apps that
// never do link none of them.
func LinkDownloadControls(progress platform.DownloadProgress) func(p platform.Page, url, path string, action platform.DownloadAction) error {
	downloadProgress = progress
	keptDownloads.keep, keptDownloads.forget, keptDownloads.clear = keepDownload, forgetDownload, clearDownloads
	return func(p platform.Page, url, path string, action platform.DownloadAction) error {
		w, ok := p.(*window)
		if !ok {
			return platform.ErrUnsupported
		}
		return controlDownload(w, url, path, action)
	}
}

// controlDownload pauses, resumes, cancels or watches a download. A
// paused one is interrupted with the user-paused reason, which Resume
// continues.
func controlDownload(w *window, url, path string, action platform.DownloadAction) error {
	op := downloadOperation(w, url, path)
	if op == 0 {
		return platform.ErrNoDownload
	}
	if action == platform.DownloadWatch {
		var tok int64
		withHandler(func(sender, _ uintptr) {
			var received, total int64
			comCall(sender, dlOpGetBytesReceived, uintptr(unsafe.Pointer(&received)))
			comCall(sender, dlOpGetTotalBytesToReceive, uintptr(unsafe.Pointer(&total)))
			downloadProgress(w.h, url, path, received, total)
		}, func(h uintptr) uintptr {
			return comCall(op, dlOpAddBytesReceivedChanged, h, uintptr(unsafe.Pointer(&tok)))
		})
		return nil
	}
	method := [...]int{dlOpPause, dlOpResume, dlOpCancel}[action]
	if r := comCall(op, method); failed(r) {
		return hresultError("ICoreWebView2DownloadOperation."+[...]string{"Pause", "Resume", "Cancel"}[action], r)
	}
	return nil
}
