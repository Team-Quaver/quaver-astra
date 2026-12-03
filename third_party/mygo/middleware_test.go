//go:build !js

package mygo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

type mwService struct {
	mu    sync.Mutex
	calls []string
}

func (s *mwService) record(what string) {
	s.mu.Lock()
	s.calls = append(s.calls, what)
	s.mu.Unlock()
}

func (s *mwService) Echo(ctx context.Context, msg string, n int) (string, error) {
	s.record("method")
	return fmt.Sprintf("%s:%d", msg, n), nil
}

func (s *mwService) ContextValue(ctx context.Context) (string, error) {
	s.record("method")
	v, _ := ctx.Value(mwKey{}).(string)
	return v, nil
}

func (s *mwService) Fail() error {
	s.record("method")
	return errors.New("method failed")
}

type mwKey struct{}

// resetMiddleware clears the chain after a test, which shares the process
// with the other tests' calls.
func resetMiddleware(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		middlewares.Lock()
		middlewares.chain = nil
		middlewares.Unlock()
	})
}

// bindMiddlewareService returns the one service bound under name, binding
// it the first time: go test -count=2 runs a test again in the same process,
// where a second BindAs of the same name panics. Each call clears the calls
// the last run recorded.
var (
	mwServicesMu sync.Mutex
	mwServices   = map[string]*mwService{}
)

func bindMiddlewareService(name string) *mwService {
	mwServicesMu.Lock()
	defer mwServicesMu.Unlock()
	svc, ok := mwServices[name]
	if !ok {
		svc = &mwService{}
		BindAs(name, svc)
		mwServices[name] = svc
	}
	svc.mu.Lock()
	svc.calls = nil
	svc.mu.Unlock()
	return svc
}

// holdOutbox keeps the window's outbox from flushing, as sourceWindowSetup
// does: enqueue posts a flush to the main loop, which TestMain keeps
// running, and the flush would empty the outbox before the test reads it.
func holdOutbox(w *Window) {
	w.outMu.Lock()
	w.flushing = true
	w.outMu.Unlock()
}

// mwReply runs a call and decodes the reply it queued.
func mwReply(t *testing.T, w *Window, method, args string) map[string]any {
	t.Helper()
	holdOutbox(w)
	raw := fmt.Sprintf(`{"id":1,"k":"tok","m":%q,"a":%s}`, method, args)
	handleCall(w, context.Background(), raw, true)
	w.outMu.Lock()
	defer w.outMu.Unlock()
	var b []byte
	for _, m := range w.outbox {
		b = m.appendTo(b)
	}
	var reply map[string]any
	if err := json.Unmarshal(b, &reply); err != nil {
		t.Fatalf("cannot decode reply %q: %v", b, err)
	}
	return reply
}

func TestMiddlewareOrderAndArgs(t *testing.T) {
	resetMiddleware(t)
	svc := bindMiddlewareService("mwOrder")
	var order []string
	var gotCall CallInfo
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		order = append(order, "a-before")
		gotCall = call
		v, err := next(ctx)
		order = append(order, "a-after")
		return v, err
	}, func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		order = append(order, "b-before")
		v, err := next(ctx)
		order = append(order, "b-after")
		return v, err
	})
	w := &Window{}
	reply := mwReply(t, w, "mwOrder.Echo", `["hi",3]`)
	if reply["ok"] != true || reply["v"] != "hi:3" {
		t.Errorf("reply = %v, want ok with hi:3", reply)
	}
	want := []string{"a-before", "b-before", "b-after", "a-after"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", order, want)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if strings.Join(svc.calls, ",") != "method" {
		t.Errorf("the method ran %v, want once", svc.calls)
	}
	if gotCall.Method != "mwOrder.Echo" || len(gotCall.Args) != 2 || gotCall.Args[0] != "hi" || gotCall.Args[1] != 3 {
		t.Errorf("CallInfo = %+v, want mwOrder.Echo with [hi 3]", gotCall)
	}
}

func TestMiddlewareShortCircuit(t *testing.T) {
	resetMiddleware(t)
	svc := bindMiddlewareService("mwShort")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		return nil, errors.New("denied")
	})
	w := &Window{}
	reply := mwReply(t, w, "mwShort.Echo", `["hi",3]`)
	if reply["ok"] != false || reply["e"] != "denied" {
		t.Errorf("reply = %v, want denied", reply)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.calls) != 0 {
		t.Errorf("the method ran despite the short circuit: %v", svc.calls)
	}
}

func TestMiddlewareWrapsResultAndError(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwWrap")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		v, err := next(ctx)
		if err != nil {
			return nil, fmt.Errorf("wrapped: %w", err)
		}
		return strings.ToUpper(v.(string)), nil
	})
	w := &Window{}
	reply := mwReply(t, w, "mwWrap.Echo", `["hi",3]`)
	if reply["ok"] != true || reply["v"] != "HI:3" {
		t.Errorf("reply = %v, want HI:3", reply)
	}
	w2 := &Window{}
	reply = mwReply(t, w2, "mwWrap.Fail", `[]`)
	if reply["ok"] != false || reply["e"] != "wrapped: method failed" {
		t.Errorf("reply = %v, want the wrapped error", reply)
	}
}

func TestMiddlewareDerivesContext(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwCtx")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		return next(context.WithValue(ctx, mwKey{}, "from middleware"))
	})
	w := &Window{}
	reply := mwReply(t, w, "mwCtx.ContextValue", `[]`)
	if reply["ok"] != true || reply["v"] != "from middleware" {
		t.Errorf("reply = %v, want the middleware's context value", reply)
	}
}

func TestMiddlewareNextTwice(t *testing.T) {
	resetMiddleware(t)
	svc := bindMiddlewareService("mwTwice")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		v, err := next(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := next(ctx); err == nil {
			return nil, errors.New("the second next ran")
		}
		return v, nil
	})
	w := &Window{}
	reply := mwReply(t, w, "mwTwice.Echo", `["hi",3]`)
	if reply["ok"] != true || reply["v"] != "hi:3" {
		t.Errorf("reply = %v, want ok with hi:3", reply)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.calls) != 1 {
		t.Errorf("the method ran %d times, want once", len(svc.calls))
	}
}

func TestMiddlewareNextNilContext(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwNilCtx")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		return next(nil) // runs with the call's own context
	})
	w := &Window{}
	reply := mwReply(t, w, "mwNilCtx.ContextValue", `[]`)
	if reply["ok"] != true || reply["v"] != "" {
		t.Errorf("reply = %v, want ok with an empty value", reply)
	}
}

func TestMiddlewarePanicBecomesError(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwPanic")
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		panic("middleware exploded")
	})
	w := &Window{}
	reply := mwReply(t, w, "mwPanic.Echo", `["hi",3]`)
	if reply["ok"] != false || !strings.Contains(reply["e"].(string), "middleware exploded") {
		t.Errorf("reply = %v, want the panic as the error", reply)
	}
}

func TestMiddlewareSkipsUntrustedCalls(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwUntrusted")
	ran := false
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		ran = true
		return next(ctx)
	})
	w := &Window{}
	holdOutbox(w)
	raw := `{"id":1,"k":"tok","m":"mwUntrusted.Echo","a":["hi",3]}`
	handleCall(w, context.Background(), raw, false)
	if ran {
		t.Error("middleware ran for an untrusted call")
	}
	w.outMu.Lock()
	defer w.outMu.Unlock()
	var b []byte
	for _, m := range w.outbox {
		b = m.appendTo(b)
	}
	if !strings.Contains(string(b), "not allowed to call Go methods") {
		t.Errorf("reply = %q, want the trust rejection", b)
	}
}

func TestMiddlewareCallerWindow(t *testing.T) {
	resetMiddleware(t)
	bindMiddlewareService("mwWindow")
	var seen *Window
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		seen = CallerWindow(ctx)
		return next(ctx)
	})
	w := &Window{}
	ctx := context.WithValue(context.Background(), callerKey{}, w)
	handleCall(w, ctx, `{"id":1,"k":"tok","m":"mwWindow.Echo","a":["hi",3]}`, true)
	if seen != w {
		t.Errorf("CallerWindow in middleware = %v, want the calling window %v", seen, w)
	}
}

func TestInterceptConcurrentWithCalls(t *testing.T) {
	resetMiddleware(t)
	svc := bindMiddlewareService("mwConcurrent")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				w := &Window{}
				handleCall(w, context.Background(), `{"id":1,"k":"tok","m":"mwConcurrent.Echo","a":["hi",3]}`, true)
			}
		}()
	}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
					return next(ctx)
				})
			}
		}()
	}
	wg.Wait()
	svc.mu.Lock()
	defer svc.mu.Unlock()
	if len(svc.calls) != 160 {
		t.Errorf("the method ran %d times, want 160", len(svc.calls))
	}
}

type mwPoint struct{ X, Y int }

type mwKinds struct{}

// All takes a parameter of each kind method.call decodes: the context, a
// value, a struct, a pointer, a channel, a source and a variadic tail.
func (mwKinds) All(ctx context.Context, n int, p mwPoint, ptr *string, ch *Channel[string], src *Source[string], rest ...string) (string, error) {
	if err := ch.Send("streamed"); err != nil {
		return "", err
	}
	var got []string
	for v, err := range src.Values() {
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		got = append(got, v)
	}
	v, _ := ctx.Value(mwKey{}).(string)
	return fmt.Sprintf("%d %d,%d %s %v %v %s", n, p.X, p.Y, *ptr, got, rest, v), nil
}

// Missing takes two values; the page passes only the first.
func (mwKinds) Missing(a, b int) int { return a*10 + b }

func TestMiddlewareAroundEachParameterKind(t *testing.T) {
	resetMiddleware(t)
	bindForTest(t, "MwKinds", mwKinds{})
	var calls []CallInfo
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		calls = append(calls, call)
		return next(context.WithValue(ctx, mwKey{}, "mw"))
	})
	_, fw := testWindow(t, WindowOptions{})

	page(fw, `{"t":"call","id":1,"k":"tok","m":"MwKinds.All","a":[7,{"X":1,"Y":2},"p",5,6,"a","b"]}`)
	page(fw, `{"t":"src-push","c":6,"k":"tok","p":"up1"}`)
	page(fw, `{"t":"src-push","c":6,"k":"tok","p":"up2"}`)
	page(fw, `{"t":"src-end","c":6,"k":"tok"}`)
	reply := received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(1) })
	if reply["ok"] != true || reply["v"] != "7 1,2 p [up1 up2] [a b] mw" {
		t.Errorf("reply = %v, want ok with 7 1,2 p [up1 up2] [a b] mw", reply)
	}
	var streamed, ended, srcClosed bool
	for _, m := range pageMessages(t, fw) {
		if m["t"] == "src-close" && m["c"] == float64(6) {
			srcClosed = true
		}
		if m["t"] == "chan" && m["c"] == float64(5) {
			if m["end"] == true {
				ended = true
			} else if m["p"] == "streamed" {
				streamed = true
			}
		}
	}
	if !streamed || !ended {
		t.Errorf("channel: streamed %v, closed %v; want both", streamed, ended)
	}
	if !srcClosed {
		t.Error("the source did not close when the method returned")
	}

	page(fw, `{"t":"call","id":2,"k":"tok","m":"MwKinds.Missing","a":[4]}`)
	reply = received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(2) })
	if reply["ok"] != true || reply["v"] != float64(40) {
		t.Errorf("reply = %v, want 40", reply)
	}

	if len(calls) != 2 {
		t.Fatalf("middleware saw %d calls, want 2", len(calls))
	}
	args := calls[0].Args
	if calls[0].Method != "MwKinds.All" || len(args) != 7 {
		t.Fatalf("CallInfo = %+v, want MwKinds.All with 7 arguments", calls[0])
	}
	if args[0] != 7 || args[1] != (mwPoint{1, 2}) || *args[2].(*string) != "p" || args[5] != "a" || args[6] != "b" {
		t.Errorf("Args = %v", args)
	}
	if _, ok := args[3].(*Channel[string]); !ok {
		t.Errorf("Args[3] = %T, want *Channel[string]", args[3])
	}
	if _, ok := args[4].(*Source[string]); !ok {
		t.Errorf("Args[4] = %T, want *Source[string]", args[4])
	}
	if a := calls[1].Args; len(a) != 2 || a[0] != 4 || a[1] != 0 {
		t.Errorf("Missing's Args = %v, want [4 0]", a)
	}
}

func TestMiddlewareDecodeErrorSkipsChain(t *testing.T) {
	resetMiddleware(t)
	bindForTest(t, "MwBadArgs", mwKinds{})
	ran := false
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		ran = true
		return next(ctx)
	})
	_, fw := testWindow(t, WindowOptions{})
	page(fw, `{"t":"call","id":1,"k":"tok","m":"MwBadArgs.Missing","a":["x"]}`)
	reply := received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(1) })
	if reply["ok"] != false || !strings.Contains(reply["e"].(string), "invalid argument 1") {
		t.Errorf("reply = %v, want an invalid argument", reply)
	}
	if ran {
		t.Error("middleware ran for arguments that did not decode")
	}
}

// MyGo's own calls of a page to its window (mygo:window.*) go through the
// chain too, as Middleware's doc says.
func TestMiddlewareWrapsWindowControls(t *testing.T) {
	resetMiddleware(t)
	bindTitleBarControls()
	var got string
	Intercept(func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error) {
		got = call.Method
		return nil, errors.New("refused")
	})
	reply := mwReply(t, &Window{}, "mygo:window.Minimize", `[]`)
	if reply["ok"] != false || got != "mygo:window.Minimize" {
		t.Errorf("reply = %v, middleware saw %q; want it to see and refuse mygo:window.Minimize", reply, got)
	}
}
