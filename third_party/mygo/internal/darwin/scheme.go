//go:build darwin && !ios

package darwin

import (
	"context"
	"io"
	"net/textproto"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
)

var theSchemeHandler id

func schemeHandler() id {
	if theSchemeHandler == 0 {
		theSchemeHandler = alloc("MyGoSchemeHandler")
	}
	return theSchemeHandler
}

// schemeTask is the platform.SchemeResponder of a WKURLSchemeTask. All
// methods run on the main thread.
type schemeTask struct {
	task      id
	cancel    context.CancelFunc
	stopped   bool
	responded bool
	done      bool
}

// schemeTasks maps live WKURLSchemeTask objects to their state.
var schemeTasks = map[id]*schemeTask{}

func registerSchemeHandler() {
	classDef("MyGoSchemeHandler", "NSObject", []string{"WKURLSchemeHandler"}, []objc.MethodDef{
		method("webView:startURLSchemeTask:", func(self id, _ objc.SEL, web, task id) {
			w := theBackend.byWebView[web]
			ctx, cancel := context.WithCancel(context.Background())
			st := &schemeTask{task: retain(task), cancel: cancel}
			schemeTasks[task] = st
			if w == nil || w.closed {
				st.Respond(503, nil)
				st.Finish()
				return
			}
			req, status := readRequest(task)
			if status != 0 {
				req.BodyReservation.Release()
				req.RejectStatus = status
			}
			req.Context = ctx
			req.Responder = st
			w.h.SchemeRequest(req)
		}),
		method("webView:stopURLSchemeTask:", func(self id, _ objc.SEL, web, task id) {
			if st := schemeTasks[task]; st != nil {
				st.stopped = true
				st.cancel()
				st.release()
			}
		}),
	})
}

func readRequest(task id) (*platform.SchemeRequest, int) {
	var status int
	header := textproto.MIMEHeader{}
	req := &platform.SchemeRequest{Header: header}
	withPool(func() {
		r := send(task, "request")
		req.URL = goString(send(send(r, "URL"), "absoluteString"))
		req.Method = goString(send(r, "HTTPMethod"))
		if req.Method == "" {
			req.Method = "GET"
		}
		fields := send(r, "allHTTPHeaderFields")
		for _, k := range arrayItems(send(fields, "allKeys")) {
			header.Add(goString(k), goString(send(fields, "objectForKey:", uintptr(k))))
		}
		// The bridge's messages don't count (BridgeFetch): they are no
		// uploads, and a page never learns that one was refused. The
		// core counts what else is posted to their path.
		deferLimit := webKitConvertsWithJSC() && req.Method == "POST" && goString(send(send(r, "URL"), "path")) == bridge.IPCPath
		if data := send(r, "HTTPBody"); data != 0 {
			if deferLimit {
				req.BodyUncounted = true
			} else {
				status = req.BodyReservation.Reserve(int64(sendInt(data, "length")))
			}
			if status == 0 {
				req.Body = platform.BytesBody(goBytes(data))
			}
		} else if stream := send(r, "HTTPBodyStream"); stream != 0 {
			if deferLimit {
				req.BodyUncounted = true
				req.Body, status = readStream(stream, nil)
			} else {
				req.Body, status = readStream(stream, &req.BodyReservation)
			}
		}
	})
	return req, status
}

// readStream drains an NSInputStream.
func readStream(stream id, budget *platform.SchemeBodyReservation) (io.ReadCloser, int) {
	send(stream, "open")
	defer send(stream, "close")
	return budget.Read(func(buf []byte) (int, bool, error) {
		n := sendInt(stream, "read:maxLength:", uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		return n, n == 0, nil
	})
}

func (st *schemeTask) release() {
	if st.done {
		return
	}
	st.done = true
	delete(schemeTasks, st.task)
	release(st.task)
}

// schemeDownload downloads what request asks for when the app itself serves
// it, and reports whether it does: WebKit cannot download what a scheme
// handler serves, and says nothing, so the core serves it into the file.
func (w *window) schemeDownload(request id) bool {
	url := send(request, "URL")
	if send(send(w.web, "configuration"), "urlSchemeHandlerForURLScheme:", uintptr(send(url, "scheme"))) == 0 {
		return false
	}
	w.h.SchemeDownload(goString(send(url, "absoluteString")))
	return true
}

// schemeDispositions records the Content-Disposition of the latest custom
// scheme responses by URL, which the navigation policy needs to recognize
// attachments.
var schemeDispositions = map[string]string{}

func (st *schemeTask) Respond(status int, h map[string][]string) {
	header := textproto.MIMEHeader(h)
	if st.stopped || st.done || st.responded {
		return
	}
	st.responded = true
	withPool(func() {
		if len(schemeDispositions) > 64 {
			clear(schemeDispositions)
		}
		schemeDispositions[goString(send(send(send(st.task, "request"), "URL"), "absoluteString"))] = header.Get("Content-Disposition")
		fields := send(class("NSMutableDictionary"), "dictionary")
		for k, vs := range header {
			send(fields, "setObject:forKey:", uintptr(nsString(strings.Join(vs, ", "))), uintptr(nsString(k)))
		}
		url := send(send(st.task, "request"), "URL")
		resp := send(send(class("NSHTTPURLResponse"), "alloc"), "initWithURL:statusCode:HTTPVersion:headerFields:",
			uintptr(url), uintptr(status), uintptr(nsString("HTTP/1.1")), uintptr(fields))
		send(st.task, "didReceiveResponse:", uintptr(resp))
		release(resp)
	})
}

func (st *schemeTask) Write(p []byte) {
	if st.stopped || st.done || len(p) == 0 {
		return
	}
	if !st.responded {
		st.Respond(200, nil)
	}
	withPool(func() { send(st.task, "didReceiveData:", uintptr(nsData(p))) })
}

func (st *schemeTask) Finish() {
	if st.stopped || st.done {
		return
	}
	if !st.responded {
		st.Respond(200, nil)
	}
	send(st.task, "didFinish")
	st.release()
}

func (st *schemeTask) Fail(err error) {
	if st.stopped || st.done {
		return
	}
	withPool(func() {
		info := send(class("NSMutableDictionary"), "dictionary")
		send(info, "setObject:forKey:", uintptr(nsString(err.Error())), uintptr(nsString("NSLocalizedDescription")))
		nserr := send(class("NSError"), "errorWithDomain:code:userInfo:", uintptr(nsString("mygo")), ^uintptr(0), uintptr(info))
		send(st.task, "didFailWithError:", uintptr(nserr))
	})
	st.release()
}
