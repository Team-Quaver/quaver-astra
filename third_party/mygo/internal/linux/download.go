//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/platform"
)

// Downloads: the web context reports them, WebKit asks each where to save
// the file, and reports how it ended ("failed" comes before "finished").
// Progress of a watched download comes from the estimated-progress
// property's notifications, read as bytes received of the response's
// content length. WebKitGTK cannot pause a download, only cancel it.

type download struct {
	w         *window
	url, path string
	err       error
}

var (
	downloads       = map[ptr]*download{}
	downloadsHooked bool

	cbDownloadStarted, cbDownloadDestination, cbDownloadProgress, cbDownloadFinished, cbDownloadFailed ptr

	// Bound on the first watch of a download's progress.
	webkitDownloadGetResponse           func(d ptr) ptr
	webkitDownloadGetReceivedDataLength func(d ptr) uint64
	webkitURIResponseGetContentLength   func(r ptr) uint64
)

func initDownloadCallbacks() {
	cbDownloadStarted = purego.NewCallback(func(session, d, data ptr) {
		w := theBackend.byWebView[webkitDownloadGetWebView(d)]
		if w == nil {
			return
		}
		uri := goStr(webkitURIRequestGetURI(webkitDownloadGetRequest(d)))
		if w.servesURL(uri) { // a link with the download attribute
			webkitDownloadCancel(d)
			w.h.SchemeDownload(uri)
			return
		}
		downloads[d] = &download{w: w, url: uri}
		connect(d, "decide-destination", cbDownloadDestination, 0)
		connect(d, "finished", cbDownloadFinished, 0)
		connect(d, "failed", cbDownloadFailed, 0)
	})
	cbDownloadDestination = purego.NewCallback(func(d, suggested, data ptr) bool {
		dl := downloads[d]
		if dl == nil {
			return false
		}
		dl.path = dl.w.h.DownloadStarted(dl.url, goStr(suggested))
		if dl.path == "" {
			delete(downloads, d)
			webkitDownloadCancel(d)
			return true
		}
		webkitDownloadSetAllowOverwrite(d, true)
		webkitDownloadSetDestination(d, cs(dl.path)) // a path in WebKitGTK 6.0, a URI before
		return true
	})
	cbDownloadFailed = purego.NewCallback(func(d, gerr, data ptr) {
		if dl := downloads[d]; dl != nil {
			// GError: domain, code, then the message.
			dl.err = fmt.Errorf("mygo: download failed: %s", goStr(*(*ptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&gerr)), 8))))
		}
	})
	cbDownloadFinished = purego.NewCallback(func(d, data ptr) {
		if dl := downloads[d]; dl != nil {
			delete(downloads, d)
			dl.w.h.DownloadFinished(dl.url, dl.path, dl.err)
		}
	})
}

// hookDownloads listens to the downloads of the default network session
// once.
func hookDownloads() {
	if !downloadsHooked {
		downloadsHooked = true
		connect(webkitNetworkSessionGetDefault(), "download-started", cbDownloadStarted, 0)
	}
}

// downloadFor returns w's WebKitDownload of url saved at path, or 0
// when none is running.
func downloadFor(w *window, url, path string) ptr {
	for d, dl := range downloads {
		if dl.w == w && dl.url == url && dl.path == path {
			return d
		}
	}
	return 0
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
	return func(p platform.Page, url, path string, action platform.DownloadAction) error {
		w, ok := p.(*window)
		if !ok {
			return platform.ErrUnsupported
		}
		return controlDownload(w, url, path, action)
	}
}

// controlDownload cancels or watches a download; WebKitGTK cannot pause
// one.
func controlDownload(w *window, url, path string, action platform.DownloadAction) error {
	if action == platform.DownloadPause || action == platform.DownloadResume {
		return platform.ErrUnsupported
	}
	d := downloadFor(w, url, path)
	if d == 0 {
		return platform.ErrNoDownload
	}
	if action == platform.DownloadCancel {
		webkitDownloadCancel(d)
		return nil
	}
	if cbDownloadProgress == 0 { // the first watch: made once, as callbacks are
		bind(libWebKit, &webkitDownloadGetResponse, "webkit_download_get_response")
		bind(libWebKit, &webkitDownloadGetReceivedDataLength, "webkit_download_get_received_data_length")
		bind(libWebKit, &webkitURIResponseGetContentLength, "webkit_uri_response_get_content_length")
		cbDownloadProgress = purego.NewCallback(func(d, pspec, data ptr) {
			if dl := downloads[d]; dl != nil && dl.path != "" {
				var total uint64
				if resp := webkitDownloadGetResponse(d); resp != 0 {
					total = webkitURIResponseGetContentLength(resp)
				}
				downloadProgress(dl.w.h, dl.url, dl.path, int64(webkitDownloadGetReceivedDataLength(d)), int64(total))
			}
		})
	}
	connect(d, "notify::estimated-progress", cbDownloadProgress, 0)
	return nil
}
