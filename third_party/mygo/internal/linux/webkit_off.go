//go:build linux && !android && (amd64 || arm64 || loong64) && mygo_nowebview

package linux

import "errors"

// The tag mygo_nowebview builds the backend without web views, for apps
// whose windows all show native UI (WindowOptions.Content): webKit fails
// with errBuiltWithoutWebView, so WebKitGTK is never loaded, a window or
// web view that shows a page fails (NewWindow panics with it), as do the
// cookie and browsing-data calls, and WebViewAvailable is false.
const webViewBuilt = false

var errBuiltWithoutWebView = errors.New("mygo: built with the tag mygo_nowebview, the app shows native UI only (WindowOptions.Content), not web pages")
