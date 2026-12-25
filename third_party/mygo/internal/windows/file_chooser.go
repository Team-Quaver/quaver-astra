//go:build windows && (amd64 || arm64)

package windows

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// A page's file chooser on Windows: WebView2 exposes no native file chooser
// delegate, so when a page has Page.OnFileChooser listeners we enable CDP's
// Page.setInterceptFileChooserDialog on the main session (main document and
// same-process iframes) and subscribe to Page.fileChooserOpened.
//
// Toggles are serialized so at most one CDP command is in flight at a time,
// and callers registering a listener on a ready web view wait until WebView2
// acknowledges interception so subsequent clicks cannot race ahead of it.
//
// Answering with files calls DOM.setFileInputFiles, which binds the paths
// directly on disk without reading bytes into Go or JS memory. Answering
// with Default opens MyGo's own ShowOpenDialog off WebView2's COM callback
// stack and writes the chosen paths back through DOM.setFileInputFiles,
// guarding against navigation or window close while the dialog is open.
// Answering with Cancel leaves the input unchanged without calling
// DOM.setFileInputFiles (so any prior selection is kept, though Chromium
// does not fire a DOM cancel event).

// setFileChooserInterceptHook is (*window).setFileChooserIntercept once
// LinkFileChoosers linked it.
var setFileChooserInterceptHook func(*window, bool, func())

// LinkFileChoosers links the code of pages' file choosers, when the app
// first listens to them (Page.OnFileChooser).
func LinkFileChoosers() {
	if !webViewBuilt {
		return
	}
	setFileChooserInterceptHook = (*window).setFileChooserIntercept
}

// SetFileChooserIntercept toggles CDP file chooser interception for w's
// page (platform.FileChooserPage).
func (w *window) SetFileChooserIntercept(enabled bool, done func()) {
	if setFileChooserInterceptHook != nil {
		setFileChooserInterceptHook(w, enabled, done)
		return
	}
	if done != nil {
		done()
	}
}

func (w *window) setFileChooserIntercept(enabled bool, done func()) {
	w.fileChooserIntercept = enabled
	if w.closed || !w.ready || w.webview == 0 {
		if !w.closed && !w.ready && w.surface == nil && w.webViewErr == nil {
			w.withWebView(w.syncFileChooserIntercept)
		}
		if done != nil {
			done()
		}
		return
	}
	if done != nil {
		w.fileChooserWaiters = append(w.fileChooserWaiters, done)
	}
	w.syncFileChooserIntercept()
}

func (w *window) syncFileChooserIntercept() {
	if w.closed || w.webview == 0 {
		w.flushFileChooserWaiters()
		return
	}
	if w.fileChooserInFlight {
		return
	}
	if w.fileChooserIntercept == w.fileChooserActive {
		w.flushFileChooserWaiters()
		return
	}
	want := w.fileChooserIntercept
	w.fileChooserInFlight = true
	finish := func(_ string, err error) {
		w.fileChooserInFlight = false
		if err != nil {
			if !w.closed && w.webview != 0 {
				log.Printf("mygo: file chooser: %v", err)
			}
			w.flushFileChooserWaiters()
			return
		}
		w.fileChooserActive = want
		if w.closed || w.webview == 0 || w.fileChooserIntercept == w.fileChooserActive {
			w.flushFileChooserWaiters()
			return
		}
		w.syncFileChooserIntercept()
	}
	if want {
		if !w.fileChooserSubscribed {
			var receiver uintptr
			if hr := comCall(w.webview, wvGetDevToolsProtocolEventReceiver, uintptr(unsafe.Pointer(u16("Page.fileChooserOpened"))), uintptr(unsafe.Pointer(&receiver))); failed(hr) || receiver == 0 {
				w.fileChooserInFlight = false
				log.Print(hresultError("subscribing to Page.fileChooserOpened", hr))
				w.flushFileChooserWaiters()
				return
			}
			var tok int64
			withHandler(w.fileChooserOpened, func(h uintptr) uintptr {
				return comCall(receiver, cdpReceiverAddEventReceived, h, uintptr(unsafe.Pointer(&tok)))
			})
			release(receiver)
			w.fileChooserSubscribed = true
			// Enable Page domain once, then enable file chooser interception.
			w.devtools("Page.enable", "{}", func(_ string, err error) {
				if err != nil {
					finish("", err)
					return
				}
				if w.closed || w.webview == 0 {
					finish("", errDestroyed)
					return
				}
				if !w.fileChooserIntercept {
					w.fileChooserInFlight = false
					w.flushFileChooserWaiters()
					return
				}
				w.devtools("Page.setInterceptFileChooserDialog", `{"enabled":true}`, finish)
			})
			return
		}
		w.devtools("Page.setInterceptFileChooserDialog", `{"enabled":true}`, finish)
		return
	}
	// Never call Page.disable: webview_keys.go also relies on Page.enable.
	w.devtools("Page.setInterceptFileChooserDialog", `{"enabled":false}`, finish)
}

func (w *window) flushFileChooserWaiters() {
	if len(w.fileChooserWaiters) == 0 {
		return
	}
	waiters := w.fileChooserWaiters
	w.fileChooserWaiters = nil
	for _, fn := range waiters {
		fn()
	}
}

func (w *window) fileChooserOpened(_, args uintptr) {
	var p uintptr
	if failed(comCall(args, cdpEventArgsGetParameterObjectAsJSON, uintptr(unsafe.Pointer(&p)))) {
		return
	}
	var ev struct {
		Mode          string `json:"mode"`
		BackendNodeID int    `json:"backendNodeId"`
	}
	if json.Unmarshal([]byte(takeWstr(p)), &ev) != nil || ev.BackendNodeID == 0 {
		return
	}
	multiple := ev.Mode == "selectMultiple"
	w.fileChooserGen++
	gen := w.fileChooserGen
	w.devtools("DOM.describeNode", fmt.Sprintf(`{"backendNodeId":%d}`, ev.BackendNodeID), func(res string, err error) {
		if w.closed || w.webview == 0 || w.fileChooserGen != gen {
			return
		}
		var dirs bool
		var accept string
		if err == nil {
			dirs, accept = parseFileInputNode(res)
		}
		w.dispatchFileChooser(ev.BackendNodeID, gen, multiple, dirs, accept)
	})
}

func (w *window) dispatchFileChooser(backendNodeID int, gen uint64, multiple, dirs bool, accept string) {
	resp := w.h.FileChooser(platform.FileChooserRequest{
		Multiple:    multiple,
		Directories: dirs,
	})
	if w.closed || w.webview == 0 || w.fileChooserGen != gen {
		return
	}
	switch resp.Decision {
	case platform.FileChooserFiles:
		w.setFileInputFiles(backendNodeID, resp.Paths)
	case platform.FileChooserCancel:
		// Do not call DOM.setFileInputFiles([]): clearing the input would
		// discard any prior selection and fire a change event.
	default:
		// Open the modal file dialog off WebView2's COM callback stack.
		w.b.post(func() {
			if w.closed || w.webview == 0 || w.fileChooserGen != gen {
				return
			}
			opts := &platform.OpenDialogOptions{
				OpenFiles:       !dirs,
				OpenDirectories: dirs,
				Multiple:        multiple,
			}
			if !dirs {
				opts.Filters = acceptFilters(accept)
			}
			w.b.Dialogs().ShowOpenDialog(w.top(), opts, func(paths []string, err error) {
				if err != nil || len(paths) == 0 || w.closed || w.webview == 0 || w.fileChooserGen != gen {
					return
				}
				w.setFileInputFiles(backendNodeID, paths)
			})
		})
	}
}

func (w *window) setFileInputFiles(backendNodeID int, paths []string) {
	payload, err := json.Marshal(struct {
		Files         []string `json:"files"`
		BackendNodeID int      `json:"backendNodeId"`
	}{
		Files:         paths,
		BackendNodeID: backendNodeID,
	})
	if err != nil {
		return
	}
	w.devtools("DOM.setFileInputFiles", string(payload), func(_ string, err error) {
		if err != nil {
			log.Printf("mygo: file chooser: %v", err)
		}
	})
}

func parseFileInputNode(res string) (directories bool, accept string) {
	var out struct {
		Node struct {
			Attributes []string `json:"attributes"`
		} `json:"node"`
	}
	if json.Unmarshal([]byte(res), &out) != nil {
		return false, ""
	}
	attrs := out.Node.Attributes
	for i := 0; i+1 < len(attrs); i += 2 {
		switch {
		case strings.EqualFold(attrs[i], "webkitdirectory"):
			directories = true
		case strings.EqualFold(attrs[i], "accept"):
			accept = attrs[i+1]
		}
	}
	return directories, accept
}

func acceptFilters(accept string) []platform.FileFilter {
	var exts, mimes []string
	for part := range strings.SplitSeq(accept, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
			continue
		case strings.HasPrefix(part, "."):
			if ext := strings.TrimPrefix(part, "."); ext != "" {
				exts = append(exts, ext)
			}
		case strings.Contains(part, "/"):
			mimes = append(mimes, part)
		}
	}
	if len(exts) == 0 && len(mimes) == 0 {
		return nil
	}
	return []platform.FileFilter{
		{Name: accept, Extensions: exts, MIMETypes: mimes},
		{Name: "*.*", Extensions: []string{"*"}},
	}
}
