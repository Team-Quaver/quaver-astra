package updater

import (
	"net/http"

	"github.com/egoist/mygo/internal/updatehttp"
)

// SetHTTPClient makes the updater (mygo.Updater, which the update window
// is built on) fetch the feed of mygo.config.ts and the files it names
// through client instead of its own, as for a corporate proxy, the app's
// own CA roots, or a RoundTripper of the app's policy; nil restores the
// default client. It may be called from any goroutine, and applies to the
// requests that start after it, including the download of an Update that
// Check already returned. It does not apply to a mygo.UpdateSource
// (mygo.Updater.SetSource), which makes its own requests.
//
// The updater keeps its rules over the client: it still requires HTTPS
// (but from the loopback interface) and refuses a redirect to anything
// else, before and after the client's own CheckRedirect, which it calls
// too. It keeps its own deadlines, for the headers of a response and for a
// body that stops arriving, and ignores Client.Timeout, which would end the
// download of a large archive. It takes a copy of client: changing client
// later changes nothing. The Transport and Jar must be safe for concurrent
// use.
//
// The default client goes through the system's proxy (package netproxy);
// a client of the app's replaces that, so a transport built from
// netproxy.Transport().Clone() keeps it. Requests carry the User-Agent
// mygo-updater: a transport that rewrites it with bytes outside ASCII gets
// 400 from GitHub's store of release assets.
//
// It is here rather than in package mygo, which links no net/http for apps
// that do not fetch over HTTP: an app without the update window can call
// it too, with mygo.Updater's Check and Install.
func SetHTTPClient(client *http.Client) { updatehttp.SetClient(client) }
