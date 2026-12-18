//go:build darwin && !ios

package darwin

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// macOS WebKit (before WebKit commit 325795@main, bug 329642) sends each
// mouse event on a WKWebView with an active NSTextInputContext to
// -[NSTextInputContext handleEvent:completionHandler:] and dispatches the
// event to the page directly inside each completion handler. With an
// asynchronous CJK input method (e.g. Pinyin), a fast trackpad tap's
// mouseUp completion can run before its mouseDown completion, so the page
// sees mouseup before mousedown and drops the click (issue #3951).
//
// While MyGoWebView is inside a mouse event method, its inputContext
// override returns a lightweight proxy (MyGoMouseInputContext) that
// forwards handleEvent:completionHandler: to the real NSTextInputContext
// and invokes WebKit's completion handlers strictly in FIFO order, the
// same ordering queue WebKit itself adopted upstream:
//   - when the view has no input context and no earlier mouse events are
//     pending, inputContext returns nil so WebKit dispatches synchronously;
//   - when the input context disappears while earlier mouse events are
//     still pending, the new event queues behind them as unhandled;
//   - when the view leaves its window (viewWillMoveToWindow:), pending
//     events flush in order as unhandled;
//   - when the web process terminates or the web view closes, pending
//     events are dropped and their copied blocks released.

type mouseOrderState uint8

const (
	mousePending mouseOrderState = iota
	mouseHandled
	mouseUnhandled
)

type pendingMouse struct {
	id      uint64
	state   mouseOrderState
	handler uintptr // copied Objective-C block: void (^)(BOOL handled)
}

// mouseOrder keeps the per-web-view FIFO queue of mouse events awaiting
// NSTextInputContext completion handlers. Main thread only.
type mouseOrder struct {
	inEvent  int
	realCtx  id
	proxy    id
	nextID   uint64
	pending  []pendingMouse
	draining bool

	// testInputContext, when non-nil in tests, replaces super.inputContext
	// during mouse event dispatch so tests can complete handlers out of order.
	testInputContext func() id
}

var (
	mouseProxyOnce sync.Once
	mouseProxies   = map[id]*window{}
)

func ensureMouseProxyClass() {
	mouseProxyOnce.Do(func() {
		classDef("MyGoMouseInputContext", "NSObject", nil, []objc.MethodDef{
			method("handleEvent:completionHandler:", func(self id, _ objc.SEL, ev id, handler uintptr) {
				w := mouseProxies[self]
				if w == nil || w.closed {
					callBlock(handler, 0)
					return
				}
				w.mouseOrder.handle(w, ev, handler)
			}),
			method("forwardingTargetForSelector:", func(self id, _ objc.SEL, _ objc.SEL) id {
				w := mouseProxies[self]
				if w == nil || w.closed {
					return 0
				}
				if w.mouseOrder.realCtx != 0 {
					return w.mouseOrder.realCtx
				}
				if w.mouseOrder.inEvent == 0 && w.web != 0 {
					return sendSuper(w.web, "MyGoWebView", sel("inputContext"))
				}
				return 0
			}),
		})
	})
}

// inputContextForMouse returns the object MyGoWebView's inputContext should
// hand WebKit during a mouse event, given real from super.inputContext.
func (o *mouseOrder) inputContextForMouse(w *window, real id) id {
	if real == 0 && len(o.pending) == 0 {
		return 0
	}
	o.realCtx = real
	if o.proxy == 0 {
		ensureMouseProxyClass()
		o.proxy = alloc("MyGoMouseInputContext")
		mouseProxies[o.proxy] = w
	}
	return o.proxy
}

// handle queues handler behind any earlier mouse events and forwards ev to
// realCtx (if any), releasing the copied block once dispatched or dropped.
func (o *mouseOrder) handle(w *window, ev id, handler uintptr) {
	real := o.realCtx
	o.realCtx = 0
	o.nextID++
	entryID := o.nextID
	o.pending = append(o.pending, pendingMouse{
		id:      entryID,
		state:   mousePending,
		handler: blockCopy(handler),
	})
	if real == 0 {
		o.resolve(entryID, false)
		return
	}
	// Restore normal inputContext while the real NSTextInputContext handles
	// the event, in case AppKit or the input method queries the view's
	// inputContext re-entrantly.
	saved := o.inEvent
	o.inEvent = 0
	blk := newBlock(func(_ objc.Block, handled bool) {
		if !w.closed {
			o.resolve(entryID, handled)
		}
	})
	send(real, "handleEvent:completionHandler:", uintptr(ev), uintptr(blk))
	blk.Release()
	o.inEvent = saved
}

func (o *mouseOrder) resolve(entryID uint64, handled bool) {
	for i := range o.pending {
		if o.pending[i].id == entryID {
			if o.pending[i].state != mousePending {
				return
			}
			if handled {
				o.pending[i].state = mouseHandled
			} else {
				o.pending[i].state = mouseUnhandled
			}
			o.drain()
			return
		}
	}
}

func (o *mouseOrder) drain() {
	if o.draining {
		return
	}
	o.draining = true
	defer func() { o.draining = false }()
	for len(o.pending) > 0 && o.pending[0].state != mousePending {
		ev := o.pending[0]
		copy(o.pending, o.pending[1:])
		o.pending[len(o.pending)-1] = pendingMouse{}
		o.pending = o.pending[:len(o.pending)-1]
		callBlock(ev.handler, boolArg(ev.state == mouseHandled))
		blockRelease(ev.handler)
	}
}

// flush dispatches all waiting mouse events in order as unhandled, as
// WebKit does when a web view moves to another window.
func (o *mouseOrder) flush() {
	for i := range o.pending {
		if o.pending[i].state == mousePending {
			o.pending[i].state = mouseUnhandled
		}
	}
	o.drain()
}

// clear drops all waiting mouse events without dispatching them, as WebKit
// does when the web content process exits.
func (o *mouseOrder) clear() {
	for i := range o.pending {
		blockRelease(o.pending[i].handler)
		o.pending[i] = pendingMouse{}
	}
	o.pending = o.pending[:0]
}

// close drops pending mouse events and releases the view's proxy.
func (o *mouseOrder) close() {
	o.clear()
	o.realCtx = 0
	if o.proxy != 0 {
		delete(mouseProxies, o.proxy)
		release(o.proxy)
		o.proxy = 0
	}
}

// mouseEventSuper calls MyGoWebView's superclass implementation of a mouse
// event method while routing its inputContext lookup through w.mouseOrder.
func mouseEventSuper(self id, cmd objc.SEL, ev id) {
	var w *window
	if theBackend != nil {
		w = theBackend.byWebView[self]
	}
	if w == nil {
		sendSuper(self, "MyGoWebView", cmd, uintptr(ev))
		return
	}
	w.mouseOrder.inEvent++
	defer func() {
		w.mouseOrder.inEvent--
		if w.mouseOrder.inEvent == 0 {
			w.mouseOrder.realCtx = 0
		}
	}()
	sendSuper(self, "MyGoWebView", cmd, uintptr(ev))
}

// mouseOrderMethods are the MyGoWebView overrides that keep mouse event
// input-context completion handlers in order. Mouse methods already
// overridden in webViewMethods or registerWebViewClass call mouseEventSuper.
func mouseOrderMethods() []objc.MethodDef {
	forward := func(self id, cmd objc.SEL, ev id) {
		mouseEventSuper(self, cmd, ev)
	}
	return []objc.MethodDef{
		method("mouseUp:", forward),
		method("mouseDragged:", forward),
		method("rightMouseUp:", forward),
		method("rightMouseDragged:", forward),
		method("otherMouseUp:", forward),
		method("otherMouseDragged:", forward),
		method("inputContext", func(self id, cmd objc.SEL) id {
			var w *window
			if theBackend != nil {
				w = theBackend.byWebView[self]
			}
			if w == nil || w.mouseOrder.inEvent == 0 {
				return sendSuper(self, "MyGoWebView", cmd)
			}
			var real id
			if w.mouseOrder.testInputContext != nil {
				real = w.mouseOrder.testInputContext()
			} else {
				real = sendSuper(self, "MyGoWebView", cmd)
			}
			return w.mouseOrder.inputContextForMouse(w, real)
		}),
		method("viewWillMoveToWindow:", func(self id, cmd objc.SEL, newWin id) {
			if theBackend != nil {
				if w := theBackend.byWebView[self]; w != nil && newWin != send(self, "window") {
					w.mouseOrder.flush()
				}
			}
			sendSuper(self, "MyGoWebView", cmd, uintptr(newWin))
		}),
	}
}
