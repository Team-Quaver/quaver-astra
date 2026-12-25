//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

// WebKitGTK 2.54's network process drops a load from a web process for a
// page it has not been told the process hosts ("scheduleResourceLoad:
// dropping load from process … for pageID not in allow-list"), without an
// error: the page stays blank. When a web view's first load takes a web
// process WebKit already runs, from its cache of the processes of closed
// pages of the same site, the UI process tells the network process about
// the page without waiting for an answer, and has the web process load at
// once. The two messages travel on different connections, so the load can
// come first (about one new web view in a hundred, on a busy machine). The
// same goes for the process that replaces one that crashed.
//
// The web process asks for the navigation policy before it loads, so the
// window answers the first navigation only once the network process has
// answered a question asked after the page was registered, over the same
// connection: it has then registered the page. WebKit orders its own
// grants that way for the workers of a page (WebKit commit 32469e668f).

var webkitCookieManagerGetAcceptPolicy func(manager, cancellable, cb, data ptr)

// webKitAllowListsPages reports whether the WebKitGTK loaded drops the
// loads of pages its network process does not know of, which it does
// since 2.54.
func webKitAllowListsPages() bool {
	minor, ok := webKitMinorVersion()
	return !ok || minor >= 54
}

// useAfterGrant runs use, which takes a navigation of w, once WebKit's
// network process knows of w's page, if w's web process may be new to it,
// and reports whether it waits: then decision, which WebKit holds until
// it is taken, is held until use runs.
func (w *window) useAfterGrant(decision ptr, use func()) bool {
	if !w.grantPending {
		return false
	}
	gObjectRef(decision)
	id := w.id
	request := pending.add(func(source, res ptr) {
		defer gObjectUnref(decision)
		w := theBackend.window(ptr(id))
		if w == nil {
			webkitPolicyDecisionIgnore(decision)
			return
		}
		w.grantPending = false
		use()
	})
	manager := webkitNetworkSessionGetCookieManager(webkitWebViewGetNetworkSession(w.web))
	webkitCookieManagerGetAcceptPolicy(manager, 0, cbAsyncReady, request)
	return true
}
