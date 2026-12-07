//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

// Sessions (mygo.Session): a store is a WebKitNetworkSession of its own,
// whose data and caches are in the store's directories, or kept in memory
// for an ephemeral one, with a WebKitWebContext of its own for the custom
// schemes registered for its pages. Its web views are made with both;
// the languages and downloads are set up on them as on the default ones.

var (
	sessionsOnce         sync.Once
	webkitWebContextNew  func() ptr
	webkitWebViewGetType func() uintptr
	gObjectNewWebView    func(t uintptr, k1 *byte, v1 ptr, k2 *byte, v2 ptr, k3 *byte, v3 ptr, end ptr) ptr
)

func bindSessions() {
	mustBind(libWebKit, &webkitWebContextNew, "webkit_web_context_new")
	mustBind(libWebKit, &webkitWebViewGetType, "webkit_web_view_get_type")
	mustBind(libGObject, &gObjectNewWebView, "g_object_new")
}

// dataStore is a store of the pages of a session: a network session, a
// web context, and the custom schemes registered on it.
type dataStore struct {
	b       *Backend
	session ptr
	ctx     ptr
	schemes map[string]bool
	closed  bool
}

// NewDataStore makes a network session and a web context of its own.
func (a appController) NewDataStore(opts platform.DataStoreOptions) (platform.DataStore, error) {
	if err := webKit(); err != nil {
		return nil, err
	}
	sessionsOnce.Do(bindSessions)
	var session ptr
	if opts.Ephemeral {
		session = webkitNetworkSessionNewEphemeral()
	} else {
		if opts.DataDir == "" || opts.CacheDir == "" {
			return nil, fmt.Errorf("no directory for the session's data")
		}
		if err := os.MkdirAll(opts.DataDir, 0o700); err != nil {
			return nil, err
		}
		session = webkitNetworkSessionNew(cs(opts.DataDir), cs(opts.CacheDir))
	}
	if session == 0 {
		return nil, fmt.Errorf("WebKitGTK made no network session")
	}
	s := &dataStore{b: a.b, session: session, ctx: webkitWebContextNew(), schemes: map[string]bool{}}
	a.b.stores = append(a.b.stores, s)
	a.b.applyWebLanguages()
	connect(session, "download-started", cbDownloadStarted, 0)
	if !opts.Ephemeral && cookieSetPersistentStorage != nil {
		// As the default session's (persistCookies): WebKitGTK keeps
		// cookies in memory unless told where to store them.
		const sqlite = 1 // WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE
		cookieSetPersistentStorage(webkitNetworkSessionGetCookieManager(session), cs(filepath.Join(opts.DataDir, "cookies.sqlite")), sqlite)
	}
	return s, nil
}

// Close drops the backend's references to the session and the context,
// which its web views keep while they live: an ephemeral one's data goes
// with the last.
func (s *dataStore) Close() {
	if s.closed {
		return
	}
	s.closed = true
	s.b.stores = slices.DeleteFunc(s.b.stores, func(x *dataStore) bool { return x == s })
	gObjectUnref(s.session)
	gObjectUnref(s.ctx)
}

// webContext returns the web context of store, the default one for nil.
func webContext(store platform.DataStore) ptr {
	if s, ok := store.(*dataStore); ok {
		return s.ctx
	}
	return webkitWebContextGetDefault()
}

// networkSession returns the network session of store, the default one
// for nil.
func networkSession(store platform.DataStore) ptr {
	if s, ok := store.(*dataStore); ok {
		return s.session
	}
	return webkitNetworkSessionGetDefault()
}

// newWebView makes the web view of w, with the network session and the
// web context of its store.
func (w *window) newWebView() ptr {
	sessionsOnce.Do(bindSessions)
	ctx, schemes := webkitWebContextGetDefault(), w.b.schemes
	if s, ok := w.opts.DataStore.(*dataStore); ok {
		ctx, schemes = s.ctx, s.schemes
	}
	for _, scheme := range w.opts.Schemes {
		w.b.registerScheme(ctx, schemes, scheme)
	}
	return gObjectNewWebView(webkitWebViewGetType(), cs("web-context"), ctx, cs("network-session"), networkSession(w.opts.DataStore), cs("user-content-manager"), w.ucm, 0)
}

// websiteDataTypes returns the WebKitWebsiteDataTypes of types.
func websiteDataTypes(types platform.SiteData) uint32 {
	// WebKitWebsiteDataTypes of WebKitGTK 6.0, which has no WebSQL.
	if types.All() {
		return 1<<12 - 1 // WEBKIT_WEBSITE_DATA_ALL
	}
	var out uint32
	if types&platform.SiteDataCookies != 0 {
		out |= 1 << 6 // COOKIES
	}
	if types&platform.SiteDataLocalStorage != 0 {
		out |= 1<<3 | 1<<4 // SESSION_STORAGE, LOCAL_STORAGE
	}
	if types&platform.SiteDataIndexedDB != 0 {
		out |= 1 << 5 // INDEXEDDB_DATABASES
	}
	if types&platform.SiteDataCaches != 0 {
		out |= 1<<0 | 1<<1 | 1<<2 | 1<<11 // MEMORY_CACHE, DISK_CACHE, OFFLINE_APPLICATION_CACHE, DOM_CACHE
	}
	if types&platform.SiteDataServiceWorkers != 0 {
		out |= 1 << 10 // SERVICE_WORKER_REGISTRATIONS
	}
	return out
}
