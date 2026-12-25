//go:build darwin && !ios

package darwin

import "github.com/egoist/mygo/internal/platform"

// handleFileChooser is (*window).fileChooser once LinkFileChoosers linked it.
var handleFileChooser func(w *window, params id, handler uintptr)

// LinkFileChoosers links the code of pages' file choosers, when the app
// first listens to them (Page.OnFileChooser).
func LinkFileChoosers() {
	if !webViewBuilt {
		return
	}
	handleFileChooser = (*window).fileChooser
}

// fileChooser asks the core how to answer a WKWebView open panel request.
func (w *window) fileChooser(params id, handler uintptr) {
	req := platform.FileChooserRequest{
		Multiple: sendBool(params, "allowsMultipleSelection"),
	}
	if respondsTo(params, "allowsDirectories") {
		req.Directories = sendBool(params, "allowsDirectories")
	}
	resp := w.h.FileChooser(req)
	switch resp.Decision {
	case platform.FileChooserFiles:
		withPool(func() {
			urls := make([]id, len(resp.Paths))
			for i, p := range resp.Paths {
				urls[i] = fileURL(p)
			}
			callBlock(handler, uintptr(nsArray(urls...)))
		})
	case platform.FileChooserCancel:
		callBlock(handler, 0)
	default:
		jsFileInput(w, params, handler)
	}
}
