//go:build !js

package mygo

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
)

// CallInfo describes a call to a bound method, for Middleware.
type CallInfo struct {
	// Method is the call's "Service.Method" name; a plugin's is
	// "plugin:<name>.<Method>".
	Method string
	// Args are the call's decoded arguments, without the leading
	// context.Context a method may take: the values the method receives,
	// to read, not to modify. A channel (*Channel[T]) or source
	// (*Source[T]) parameter appears as itself: receiving from a source
	// here takes its values from the method.
	Args []any
}

// Middleware wraps calls to bound methods, as net/http's middleware wraps
// requests and gRPC's interceptors wrap RPCs: authentication, logging,
// rate limiting, metrics. It runs on the call's own goroutine, after the
// page passed the trust checks and the arguments decoded, and before the
// method runs.
//
// ctx is the call's context, which CallerWindow resolves to the calling
// window. next runs the method, or the rest of the chain, with the context
// it is given, so a middleware may derive one with a deadline or a value;
// a nil context runs it with the call's own. A step's next runs at most
// once: a second call returns an error and runs no method again. Returning
// without calling next short-circuits the call: the method never runs, and
// the error rejects the page's promise. A middleware may wrap or replace
// the result, which must still encode as the method's result type. A panic
// in a middleware becomes the call's error, as one in the method does.
//
// Middleware wraps plugins' calls too, and MyGo's own calls of a page to
// its window ("mygo:window.<Method>": the controls of a title bar the page
// draws, and those of BindWindowControls); filter on CallInfo.Method to
// leave them alone.
type Middleware func(ctx context.Context, call CallInfo, next func(context.Context) (any, error)) (any, error)

var middlewares struct {
	sync.RWMutex
	chain []Middleware
}

// chainRunner runs a call's middleware chain around the method. Apps that
// never call Intercept link none of it: method.call reaches it through
// runners, which only Intercept sets.
type chainRunner struct {
	run func(ctx context.Context, m *method, in []reflect.Value) (any, error)
}

var runners atomic.Pointer[chainRunner]

// Intercept registers middleware around every call to a bound method,
// outermost first: Intercept(a, b) runs a around b around the method.
// Later calls append to the chain. It is safe from any goroutine;
// register before App.Run to wrap every call. In browsers it does
// nothing, as Bind does.
func Intercept(ms ...Middleware) {
	middlewares.Lock()
	middlewares.chain = append(slices.Clone(middlewares.chain), ms...)
	middlewares.Unlock()
	if runners.Load() == nil {
		runners.CompareAndSwap(nil, &chainRunner{run: runMiddleware})
	}
}

// runMiddleware runs the chain around the method, whose arguments
// method.call decoded into in (led by the call's context when the method
// takes one). Each step's next runs the rest of the chain at most once,
// and a nil context stands for the call's own.
func runMiddleware(ctx context.Context, m *method, in []reflect.Value) (any, error) {
	middlewares.RLock()
	chain := middlewares.chain
	middlewares.RUnlock()
	if len(chain) == 0 {
		return m.invoke(in)
	}
	off := 0
	if m.ctx {
		off = 1
	}
	call := CallInfo{Method: m.service + "." + m.name, Args: make([]any, len(in)-off)}
	for i, v := range in[off:] {
		call.Args[i] = v.Interface()
	}
	run := func(ctx context.Context) (any, error) {
		if m.ctx {
			in[0] = reflect.ValueOf(ctx)
		}
		return m.invoke(in)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		mw, next := chain[i], run
		run = func(ctx context.Context) (any, error) {
			var called atomic.Bool
			return mw(ctx, call, func(nextCtx context.Context) (any, error) {
				if !called.CompareAndSwap(false, true) {
					return nil, errors.New("mygo: a middleware called next twice")
				}
				if nextCtx == nil {
					nextCtx = ctx
				}
				return next(nextCtx)
			})
		}
	}
	return run(ctx)
}
