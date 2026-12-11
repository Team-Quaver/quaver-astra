//go:build darwin && !ios

package darwin

import (
	"strings"
	"sync"

	"github.com/ebitengine/purego/objc"
)

// webKitOnce opens WebKit, the first time a web view or a session's data
// is wanted: an app whose windows all show native UI (WindowOptions.Content)
// never loads it (#3050).
var webKitOnce sync.Once

// webViewClass is registerWebViewClass, set by init: package variables
// that look classes up (class) cannot refer to it.
var webViewClass func()

func init() { webViewClass = registerWebViewClass }

// webKitClass reports whether the class name is WebKit's, or ours made
// from one of WebKit's.
func webKitClass(name string) bool {
	return strings.HasPrefix(name, "WK") || name == "MyGoWebView"
}

// openWebKit loads WebKit, registers the web view's class and gives the
// classes that serve web views WebKit's protocols, which did not exist
// when they were registered. class and hasClass call it for WebKit's
// classes, so each path to a web view or a website data store opens it.
// Built with the tag mygo_nowebview, it panics: those paths fail first.
func openWebKit() {
	if !webViewBuilt {
		panic(errBuiltWithoutWebView)
	}
	webKitOnce.Do(func() {
		load()
		libWebKit = mustDlopen("/System/Library/Frameworks/WebKit.framework/WebKit")
		webViewClass()
		for cls, protocols := range map[string][]string{
			"MyGoWindowDelegate": {"WKNavigationDelegate", "WKUIDelegate", "WKScriptMessageHandler", "WKDownloadDelegate"},
			"MyGoSchemeHandler":  {"WKURLSchemeHandler"},
		} {
			c := objc.GetClass(cls)
			if c == 0 {
				continue // registered later, with WebKit's protocols
			}
			for _, name := range protocols {
				if p := objc.GetProtocol(name); p != nil {
					c.AddProtocol(p)
				}
			}
		}
	})
}
