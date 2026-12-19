//go:build darwin && !ios && mygo_nowebview

package darwin

import "errors"

// The tag mygo_nowebview builds the backend without web views, for apps
// whose windows all show native UI (WindowOptions.Content): WebKit is never
// opened, and a window or web view that shows a page, and a session's
// data, fail with errBuiltWithoutWebView (NewWindow panics with it).
const webViewBuilt = false

var errBuiltWithoutWebView = errors.New("mygo: built with the tag mygo_nowebview, the app shows native UI only (WindowOptions.Content), not web pages")
