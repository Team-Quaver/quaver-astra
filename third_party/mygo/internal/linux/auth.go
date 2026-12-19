//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"net/url"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// HTTP authentication and server certificates of pages: the web view's
// authenticate and load-failed-with-tls-errors signals.

var (
	webkitAuthenticationRequestGetHost      func(req ptr) ptr
	webkitAuthenticationRequestGetPort      func(req ptr) uint32
	webkitAuthenticationRequestGetRealm     func(req ptr) ptr
	webkitAuthenticationRequestGetScheme    func(req ptr) int32
	webkitAuthenticationRequestIsRetry      func(req ptr) bool
	webkitAuthenticationRequestIsForProxy   func(req ptr) bool
	webkitAuthenticationRequestAuthenticate func(req, credential ptr)
	webkitAuthenticationRequestCancel       func(req ptr)
	webkitCredentialNew                     func(user, password *byte, persistence int32) ptr
	webkitCredentialFree                    func(credential ptr)
	webkitWebViewGetNetworkSession          func(wv ptr) ptr
	gByteArrayUnref                         func(a ptr)

	cbAuthenticate, cbTLSErrors, cbTLSRetry ptr
)

func bindAuth() {
	w := libWebKit
	mustBind(w, &webkitAuthenticationRequestGetHost, "webkit_authentication_request_get_host")
	mustBind(w, &webkitAuthenticationRequestGetPort, "webkit_authentication_request_get_port")
	mustBind(w, &webkitAuthenticationRequestGetRealm, "webkit_authentication_request_get_realm")
	mustBind(w, &webkitAuthenticationRequestGetScheme, "webkit_authentication_request_get_scheme")
	mustBind(w, &webkitAuthenticationRequestIsRetry, "webkit_authentication_request_is_retry")
	mustBind(w, &webkitAuthenticationRequestIsForProxy, "webkit_authentication_request_is_for_proxy")
	mustBind(w, &webkitAuthenticationRequestAuthenticate, "webkit_authentication_request_authenticate")
	mustBind(w, &webkitAuthenticationRequestCancel, "webkit_authentication_request_cancel")
	mustBind(w, &webkitCredentialNew, "webkit_credential_new")
	mustBind(w, &webkitCredentialFree, "webkit_credential_free")
	mustBind(w, &webkitWebViewGetNetworkSession, "webkit_web_view_get_network_session")
	mustBind(libGLib, &gByteArrayUnref, "g_byte_array_unref")
}

// authScheme names WebKitAuthenticationScheme's HTTP schemes, "" the
// others, which get WebKit's default handling. Client certificates are
// asked about apart, in clientCertificate.
func authScheme(scheme int32) string {
	switch scheme {
	case 1, 2: // DEFAULT, HTTP_BASIC
		return "basic"
	case 3:
		return "digest"
	case 5:
		return "ntlm"
	case 6:
		return "negotiate"
	}
	return ""
}

// tlsErrors words the GTlsCertificateFlags a certificate failed with.
var tlsErrors = []string{
	"the certificate's issuer is not known",
	"the certificate does not match the host",
	"the certificate is not valid yet",
	"the certificate expired",
	"the certificate was revoked",
	"the certificate's algorithm is insecure",
	"the certificate is invalid",
}

func initAuthCallbacks() {
	b := func() *Backend { return theBackend }
	// Returning false leaves the request to WebKit: its sign-in dialog.
	cbAuthenticate = purego.NewCallback(func(web, req, data ptr) bool {
		w := b().window(data)
		if w == nil {
			return false
		}
		if webkitAuthenticationRequestGetScheme(req) == 7 { // CLIENT_CERTIFICATE_REQUESTED
			return w.clientCertificate(req)
		}
		scheme := authScheme(webkitAuthenticationRequestGetScheme(req))
		if scheme == "" {
			return false
		}
		request := platform.AuthRequest{
			Host:    goStr(webkitAuthenticationRequestGetHost(req)),
			Port:    int(webkitAuthenticationRequestGetPort(req)),
			Realm:   goStr(webkitAuthenticationRequestGetRealm(req)),
			Scheme:  scheme,
			IsProxy: webkitAuthenticationRequestIsForProxy(req),
		}
		var resp platform.AuthResponse
		proxyChallenge := false
		if s, ok := w.opts.DataStore.(*dataStore); ok && s.matchProxy != nil && request.Scheme == "basic" && s.matchProxy(s.proxy.HTTPProxy, request.Host, request.Port, request.IsProxy) {
			proxyChallenge = true
			if !webkitAuthenticationRequestIsRetry(req) {
				resp.Username = s.proxy.Username
				resp.Password = s.proxy.Password
			}
		} else {
			resp = w.h.AuthRequested(request)
		}
		switch {
		case resp.Default:
			return false
		case resp.Username == "" && resp.Password == "":
			if proxyChallenge {
				webkitAuthenticationRequestCancel(req)
			} else {
				// Without credentials: the server's refusal.
				webkitAuthenticationRequestAuthenticate(req, 0)
			}
		default:
			const forSession = 1 // WEBKIT_CREDENTIAL_PERSISTENCE_FOR_SESSION
			c := webkitCredentialNew(cs(resp.Username), cs(resp.Password), forSession)
			webkitAuthenticationRequestAuthenticate(req, c)
			webkitCredentialFree(c)
		}
		return true
	})
	// Returning false fails the load (load-failed), as without a handler.
	cbTLSErrors = purego.NewCallback(func(web, uri, cert ptr, flags uint32, data ptr) bool {
		w := b().window(data)
		if w == nil || cert == 0 || !w.h.HandlesCertificateErrors() {
			return false
		}
		failing := goStr(uri)
		u, err := url.Parse(failing)
		if err != nil || u.Hostname() == "" {
			return false
		}
		e := platform.CertificateError{URL: failing, Host: u.Hostname(), Error: "the certificate does not verify"}
		for i, text := range tlsErrors {
			if flags&(1<<i) != 0 {
				e.Error = text
				break
			}
		}
		// GTlsCertificate's certificate property, a GByteArray: guint8
		// *data, guint len.
		var der ptr
		gObjectGetPtr(cert, cs("certificate"), unsafe.Pointer(&der), 0)
		if der != 0 {
			p := field[unsafe.Pointer](der, 0)
			e.Certificate = append([]byte(nil), unsafe.Slice((*byte)(p), field[uint32](der, 8))...)
			gByteArrayUnref(der)
		}
		if !w.h.CertificateError(e) {
			return false
		}
		webkitNetworkSessionAllowTLSCertificateForHost(webkitWebViewGetNetworkSession(web), cert, cs(e.Host))
		w.loadAgain(failing)
		return true
	})
	cbTLSRetry = purego.NewCallback(func(data ptr) int32 {
		if w := b().window(data); w != nil && w.tlsRetry != "" {
			uri := w.tlsRetry
			w.tlsRetry = ""
			w.LoadURL(uri)
		}
		return 0 // G_SOURCE_REMOVE
	})
}

// loadAgain loads a page whose load failed again, once WebKit has finished
// that load, which it does after the signal of its failure.
func (w *window) loadAgain(uri string) {
	w.tlsRetry = uri
	gIdleAddFull(0, cbTLSRetry, ptr(w.id), 0)
}

// maxCanceledLoads bounds how often a load canceled with the connection
// made ahead of it is tried again. About one in seven is canceled, and so
// is one in seven of those tried again.
const maxCanceledLoads = 10

// canceledWithPreconnect reports whether a load failed with the
// cancellation of another, and is to be tried again. WebKit connects to a
// page's server ahead of the page's request, which it holds until then.
// When that connection refuses the server's certificate it cancels itself
// and lets the request go, which libsoup may still give the connection: the
// load then ends canceled (G_IO_ERROR_CANCELLED) instead of with the
// certificate's error, which load-failed-with-tls-errors tells. Loads
// stopped by the app or the page end with an error of WebKit's own.
func (w *window) canceledWithPreconnect(uri string, domain uint32, code int32) bool {
	const ioErrorCancelled = 19
	if code != ioErrorCancelled || !strings.HasPrefix(uri, "https:") || domain != gQuarkFromString(cs("g-io-error-quark")) {
		return false
	}
	w.canceledLoads++
	return w.canceledLoads <= maxCanceledLoads
}

// clientCertificate asks the app about a server that asks for a client
// certificate. WebKitGTK lists none to offer, so an answer can only
// refuse; leaving the challenge alone (a nil handler, resp.Default) is
// WebKit's own certificate chooser. Refusing is
// webkit_authentication_request_cancel: the load ends as a
// cancellation, which OnDidFailLoad does not report, as a stop does not.
// Answering with a certificate of one's own takes
// webkit_credential_new_for_certificate, which nothing offers it.
func (w *window) clientCertificate(req ptr) bool {
	resp := w.h.ClientCertificateRequested(platform.ClientCertificateRequest{
		Host:    goStr(webkitAuthenticationRequestGetHost(req)),
		Port:    int(webkitAuthenticationRequestGetPort(req)),
		IsProxy: webkitAuthenticationRequestIsForProxy(req),
	})
	if resp.Default {
		return false
	}
	webkitAuthenticationRequestCancel(req)
	return true
}

// connectAuth connects the signals of the web view's authentication.
func (w *window) connectAuth(data ptr) {
	connect(w.web, "authenticate", cbAuthenticate, data)
	connect(w.web, "load-failed-with-tls-errors", cbTLSErrors, data)
}
