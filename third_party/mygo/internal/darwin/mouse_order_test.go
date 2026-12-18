//go:build darwin && !ios

package darwin

import (
	"slices"
	"sync"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// deferredInputContext mimics an asynchronous NSTextInputContext (such as a
// CJK input method) whose handleEvent:completionHandler: can answer out of
// order, synchronously, or never.
type deferredInputContext struct {
	obj       id
	sync      bool
	syncValue bool
	onHandle  func(ev id)
	handlers  []uintptr
}

var (
	deferredCtxOnce sync.Once
	deferredCtxs    = map[id]*deferredInputContext{}
)

func newDeferredInputContext() *deferredInputContext {
	load()
	deferredCtxOnce.Do(func() {
		classDef("MyGoTestDeferredInputContext", "NSObject", nil, []objc.MethodDef{
			method("handleEvent:completionHandler:", func(self id, _ objc.SEL, ev id, handler uintptr) {
				d := deferredCtxs[self]
				if d == nil {
					callBlock(handler, 0)
					return
				}
				if d.onHandle != nil {
					d.onHandle(ev)
				}
				if d.sync {
					callBlock(handler, boolArg(d.syncValue))
					return
				}
				d.handlers = append(d.handlers, blockCopy(handler))
			}),
			method("testPing", func(self id, _ objc.SEL) int {
				return 42
			}),
		})
	})
	d := &deferredInputContext{obj: alloc("MyGoTestDeferredInputContext")}
	deferredCtxs[d.obj] = d
	return d
}

func (d *deferredInputContext) complete(index int, handled bool) {
	h := d.handlers[index]
	callBlock(h, boolArg(handled))
}

func (d *deferredInputContext) close() {
	for _, h := range d.handlers {
		blockRelease(h)
	}
	d.handlers = nil
	delete(deferredCtxs, d.obj)
	release(d.obj)
	d.obj = 0
}

type mouseResult struct {
	name    string
	handled bool
}

func sendMouseToProxy(w *window, real id, name string, got *[]mouseResult) {
	ctx := w.mouseOrder.inputContextForMouse(w, real)
	if ctx == 0 {
		*got = append(*got, mouseResult{name: name, handled: false})
		return
	}
	blk := newBlock(func(_ objc.Block, handled bool) {
		*got = append(*got, mouseResult{name: name, handled: handled})
	})
	send(ctx, "handleEvent:completionHandler:", 0, uintptr(blk))
	blk.Release()
}

// TestMouseOrderOutOfOrderCompletions verifies that when an async input method
// completes mouseUp before mouseDown (as happens on a fast macOS trackpad tap,
// issue #3951), WebKit's completion handlers still run in FIFO order.
func TestMouseOrderOutOfOrderCompletions(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}
		defer w.mouseOrder.close()

		var got []mouseResult
		w.mouseOrder.inEvent = 1
		sendMouseToProxy(w, real.obj, "down", &got)
		sendMouseToProxy(w, real.obj, "up", &got)
		w.mouseOrder.inEvent = 0

		if len(real.handlers) != 2 {
			t.Fatalf("real inputContext received %d events, want 2", len(real.handlers))
		}
		if len(got) != 0 {
			t.Fatalf("dispatched %v before inputContext answered", got)
		}

		// mouseUp completes first: must wait for mouseDown.
		real.complete(1, false)
		if len(got) != 0 {
			t.Fatalf("mouseUp dispatched before mouseDown completed: %v", got)
		}

		// mouseDown completes second: both dispatch in order.
		real.complete(0, false)
		want := []mouseResult{{name: "down", handled: false}, {name: "up", handled: false}}
		if !slices.Equal(got, want) {
			t.Fatalf("dispatched = %v, want %v", got, want)
		}
		if len(w.mouseOrder.pending) != 0 {
			t.Fatalf("pending = %d, want 0", len(w.mouseOrder.pending))
		}
	})
}

// TestMouseOrderPreservesHandledFlag verifies that an event handled by the
// input method passes handled=true to WebKit without blocking later events.
func TestMouseOrderPreservesHandledFlag(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}
		defer w.mouseOrder.close()

		var got []mouseResult
		sendMouseToProxy(w, real.obj, "down", &got)
		sendMouseToProxy(w, real.obj, "up", &got)

		real.complete(1, false)
		real.complete(0, true)

		want := []mouseResult{{name: "down", handled: true}, {name: "up", handled: false}}
		if !slices.Equal(got, want) {
			t.Fatalf("dispatched = %v, want %v", got, want)
		}
	})
}

// TestMouseOrderNilInputContextWaitsBehindPending verifies that if the web
// view's inputContext becomes nil while an earlier mouse event is still
// awaiting the input method, the new mouse event still waits behind it.
func TestMouseOrderNilInputContextWaitsBehindPending(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}
		defer w.mouseOrder.close()

		var got []mouseResult
		sendMouseToProxy(w, real.obj, "down", &got)
		// Input context disappears before mouseUp arrives.
		sendMouseToProxy(w, 0, "up", &got)

		if len(real.handlers) != 1 {
			t.Fatalf("real inputContext received %d events, want 1", len(real.handlers))
		}
		if len(got) != 0 {
			t.Fatalf("mouseUp without inputContext overtook pending mouseDown: %v", got)
		}

		real.complete(0, false)
		want := []mouseResult{{name: "down", handled: false}, {name: "up", handled: false}}
		if !slices.Equal(got, want) {
			t.Fatalf("dispatched = %v, want %v", got, want)
		}
	})
}

// TestMouseOrderFastPathNoInputContext verifies that when there is no input
// context and no pending mouse events, inputContextForMouse returns 0 without
// allocating a proxy.
func TestMouseOrderFastPathNoInputContext(t *testing.T) {
	load()
	w := &window{}
	defer w.mouseOrder.close()

	if got := w.mouseOrder.inputContextForMouse(w, 0); got != 0 {
		t.Fatalf("inputContextForMouse(0) = %v, want 0", got)
	}
	if w.mouseOrder.proxy != 0 {
		t.Fatal("proxy allocated when inputContext was nil and queue was empty")
	}
}

// TestMouseOrderSynchronousCompletion verifies the common non-CJK case where
// NSTextInputContext invokes its completion handler synchronously, and that
// inEvent is temporarily cleared so re-entrant inputContext queries see the
// real context.
func TestMouseOrderSynchronousCompletion(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		real.sync = true
		real.syncValue = false

		w := &window{}
		defer w.mouseOrder.close()

		var inEventInside int
		real.onHandle = func(id) {
			inEventInside = w.mouseOrder.inEvent
		}

		var got []mouseResult
		w.mouseOrder.inEvent = 1
		sendMouseToProxy(w, real.obj, "down", &got)
		inEventAfter := w.mouseOrder.inEvent
		w.mouseOrder.inEvent = 0

		if inEventInside != 0 {
			t.Fatalf("inEvent inside real handleEvent = %d, want 0", inEventInside)
		}
		if inEventAfter != 1 {
			t.Fatalf("inEvent after handleEvent = %d, want 1", inEventAfter)
		}
		want := []mouseResult{{name: "down", handled: false}}
		if !slices.Equal(got, want) {
			t.Fatalf("dispatched = %v, want %v", got, want)
		}
		if len(w.mouseOrder.pending) != 0 {
			t.Fatalf("pending = %d, want 0", len(w.mouseOrder.pending))
		}
	})
}

// TestMouseOrderFlushAndLateCompletion verifies that flushing (on
// viewWillMoveToWindow:) dispatches all pending events in order as unhandled
// and ignores late completions from the input method.
func TestMouseOrderFlushAndLateCompletion(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}
		defer w.mouseOrder.close()

		var got []mouseResult
		sendMouseToProxy(w, real.obj, "down", &got)
		sendMouseToProxy(w, real.obj, "up", &got)

		w.mouseOrder.flush()
		want := []mouseResult{{name: "down", handled: false}, {name: "up", handled: false}}
		if !slices.Equal(got, want) {
			t.Fatalf("after flush = %v, want %v", got, want)
		}

		// Late completions after flush must not double-invoke handlers.
		real.complete(1, true)
		real.complete(0, false)
		if !slices.Equal(got, want) {
			t.Fatalf("after late completion = %v, want %v", got, want)
		}
	})
}

// TestMouseOrderClearAndCloseDropPending verifies that clear (on web process
// termination) and close (on window close) drop pending handlers cleanly and
// ignore late completions.
func TestMouseOrderClearAndCloseDropPending(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}

		var got []mouseResult
		sendMouseToProxy(w, real.obj, "down", &got)
		w.mouseOrder.clear()
		real.complete(0, false)
		if len(got) != 0 {
			t.Fatalf("after clear, dispatched = %v, want empty", got)
		}

		sendMouseToProxy(w, real.obj, "up", &got)
		w.closed = true
		w.mouseOrder.close()
		real.complete(1, false)
		if len(got) != 0 {
			t.Fatalf("after close, dispatched = %v, want empty", got)
		}
		if w.mouseOrder.proxy != 0 {
			t.Fatal("proxy not cleared on close")
		}
	})
}

// TestMouseOrderForwardingTarget verifies that any unexpected selector sent to
// MyGoMouseInputContext forwards to the real input context.
func TestMouseOrderForwardingTarget(t *testing.T) {
	load()
	withPool(func() {
		real := newDeferredInputContext()
		defer real.close()
		w := &window{}
		defer w.mouseOrder.close()

		proxy := w.mouseOrder.inputContextForMouse(w, real.obj)
		if got := sendInt(proxy, "testPing"); got != 42 {
			t.Fatalf("forwarded testPing = %d, want 42", got)
		}
	})
}

// TestMouseOrderMethodsCoverage verifies that MyGoWebView overrides every
// mouse event method handled by WebViewImpl::nativeMouseEventHandler along
// with inputContext and viewWillMoveToWindow:.
func TestMouseOrderMethodsCoverage(t *testing.T) {
	load()
	have := map[objc.SEL]bool{}
	for _, m := range append(webViewMethods(), mouseOrderMethods()...) {
		have[m.Cmd] = true
	}
	for _, name := range []string{
		"mouseUp:", "mouseDragged:",
		"rightMouseDown:", "rightMouseUp:", "rightMouseDragged:",
		"otherMouseDown:", "otherMouseUp:", "otherMouseDragged:",
		"mouseMoved:", "mouseEntered:", "mouseExited:",
		"inputContext", "viewWillMoveToWindow:",
	} {
		if !have[sel(name)] {
			t.Errorf("MyGoWebView missing override for %s", name)
		}
	}
}
