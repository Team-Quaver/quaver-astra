package ui

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/internal/reactive"
)

// Async is a value fetched off the main thread (NewAsync) or supplied by
// an AsyncSource, read as a memo is: Get, tracked, and Peek.
//
// Before its first value lands it is not ready. A memo reading it then is
// not ready either, and an element's binding, a Watch, an Effect, or the
// condition of Show, For or Dynamic holds: it applies nothing and keeps
// what it showed, until the value lands and it runs again. The nearest
// Loading around the reader shows its fallback meanwhile. Once a value
// landed, a fetch for a new key keeps serving it until the next lands
// (IsPending tells), and Refresh asks again for the same key without
// that.
//
// When the fetch fails, reading it fails as a panic of the code reading it
// would: memos reading it fail too, and the nearest Errored shows its
// fallback with the error, until it fetches again (a new key, Refresh, or
// the Errored's reset): what reads it then waits for the answer, as for a
// first value. Err reads the error without failing.
//
// Read outside any binding, memo or effect, as in a handler, Get gives
// what Peek does: the value as it stands, the zero value before the
// first.
type Async[T any] struct {
	a     *reactive.Async[T]
	again func()
	// later asks again once the fetch in flight lands (RefreshCoalesced),
	// nil for an AsyncSource's.
	later func()
}

// AsyncSource supplies the values of an Async. Call its methods on the
// main thread, through Context.Post from another goroutine. Updates are
// ignored once the component that made it goes.
type AsyncSource[T any] struct{ value *Async[T] }

// NewAsyncSource returns an Async and the source that supplies it, for
// work a cache or subscription already manages. Make it in a component.
// It starts with no value. Resolve a cache hit before the first read to
// show it at once, without making Loading's fallback.
func NewAsyncSource[T any]() (*Async[T], *AsyncSource[T]) {
	if top == &outside || reactive.CurrentOwner() == nil {
		panic("ui.NewAsyncSource called outside a component: make it in a view, Show, For or Dynamic")
	}
	a := &Async[T]{a: reactive.NewAsync[T]()}
	s := &AsyncSource[T]{a}
	OnCleanup(func() { s.OnRetry(nil) })
	return a, s
}

// Resolve supplies a value, clearing any error and pending update.
func (s *AsyncSource[T]) Resolve(v T) { s.value.a.Resolve(v) }

// Reject gives readers err, which the nearest Errored shows. Peek keeps
// the last value. Reject panics if err is nil.
func (s *AsyncSource[T]) Reject(err error) {
	if err == nil {
		panic("ui.AsyncSource.Reject called with a nil error")
	}
	s.value.a.Reject(err)
}

// Stale gives Err err while readers keep the value they have, as a list
// that stays on screen while a refresh fails: IsPending no longer reports
// an update, no Errored shows, and Err reports err until a value lands.
// Before a first value, or after Reject, there is no value to keep, and
// Stale is Reject. Stale panics if err is nil.
func (s *AsyncSource[T]) Stale(err error) {
	if err == nil {
		panic("ui.AsyncSource.Stale called with a nil error")
	}
	s.value.a.Stale(err)
}

// SetPending says a newer value is on its way. A value already shown
// stays, and IsPending reports the update. After an error, readers wait
// as for a first value.
func (s *AsyncSource[T]) SetPending() { s.value.start(true) }

// OnRetry sets what Refresh and an Errored's reset call to ask again.
// Pass nil to stop taking requests.
func (s *AsyncSource[T]) OnRetry(fn func()) {
	a := s.value
	if fn != nil && !a.a.Disposed() {
		a.again = func() {
			if a.a.Disposed() {
				return
			}
			reactive.Batch(func() {
				a.a.Retrying()
				fn()
			})
		}
	} else {
		a.again = nil
	}
	a.a.OnRetry(a.again)
}

func (a *Async[T]) start(question bool) {
	if a.a.Err() != nil {
		a.a.Retrying()
	} else if question && a.a.Ready() {
		a.a.SetPending(true)
	}
}

// NewAsync fetches a value off the main thread now, and again whenever
// source's value changes (==). source runs tracked on the main thread and
// reads what the fetch asks; fetch runs on a goroutine of its own, with a
// context canceled when source's value changes and when the component
// making the Async goes. A result that a newer fetch superseded is
// dropped; a fetch that panics fails with a *PanicError holding the
// stack. The result is posted to the window's main thread.
//
// A nil source fetches once, as the component is made, and on Refresh.
func NewAsync[K comparable, T any](source func() K, fetch func(ctx context.Context, key K) (T, error)) *Async[T] {
	return newAsync(source, fetch, func(a, b K) bool { return a == b })
}

// NewAsyncFunc is NewAsync for keys == does not compare: a new fetch
// starts when equal says the key changed, and with a nil equal whenever
// what source read changes.
func NewAsyncFunc[K, T any](source func() K, fetch func(ctx context.Context, key K) (T, error), equal func(a, b K) bool) *Async[T] {
	return newAsync(source, fetch, equal)
}

func newAsync[K, T any](source func() K, fetch func(ctx context.Context, key K) (T, error), equal func(a, b K) bool) *Async[T] {
	c := top
	if c == &outside {
		panic("ui.NewAsync called outside a window: make it in a view, Show, For or Dynamic")
	}
	if reactive.CurrentOwner() == nil {
		// As in a handler: nothing would ever cancel its fetches.
		panic("ui.NewAsync called outside a component, as in an event handler: make it in a view, Show, For or Dynamic, and change a signal its source reads")
	}
	a := &Async[T]{a: reactive.NewAsync[T]()}
	// What the main thread keeps of the fetch in flight: seq tells its
	// result from those of fetches it superseded. key is the key source
	// gave last, once it gave one (keyed).
	var (
		seq      uint64
		cancel   context.CancelFunc
		disposed bool
		keyed    bool
		key      K
		// queued is whether a RefreshCoalesced waits for the fetch in
		// flight to land: a fetch started after it answers it.
		queued bool
	)
	var start func(k K, question bool)
	start = func(k K, question bool) {
		if cancel != nil {
			cancel()
		}
		queued = false
		seq++
		mine := seq
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop
		a.start(question)
		go func() {
			v, err := fetchCaught(ctx, fetch, k)
			stop()
			c.Post(func() {
				if disposed || seq != mine {
					return
				}
				cancel = nil
				if err != nil {
					a.a.Reject(err)
				} else {
					a.a.Resolve(v)
				}
				if queued {
					start(key, false)
				}
			})
		}()
	}
	reactive.OnCleanup(func() {
		disposed = true
		seq++
		if cancel != nil {
			cancel()
			cancel = nil
		}
	})
	a.again = func() {
		// Before source gave a key, as while it reads an Async not
		// ready, there is nothing to ask again: its first key asks.
		if !disposed && keyed {
			start(key, false)
		}
	}
	a.a.OnRetry(a.again)
	a.later = func() {
		if !disposed && keyed {
			if cancel != nil {
				queued = true
			} else {
				start(key, false)
			}
		}
	}
	reactive.NewWatch(func() K {
		if source == nil {
			var zero K
			return zero
		}
		defer c.enter()()
		return source()
	}, func(k, _ K) {
		key, keyed = k, true
		start(k, true)
	}, equal)
	return a
}

// fetchCaught runs fetch, making a panic its error.
func fetchCaught[K, T any](ctx context.Context, fetch func(ctx context.Context, key K) (T, error), k K) (v T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = panicError(r)
		}
	}()
	return fetch(ctx, k)
}

// Get returns the value, and subscribes the binding, memo or effect
// running to it. Read there before the first value lands, or while the
// last fetch failed, it stops what reads it (see Async).
func (a *Async[T]) Get() T {
	if a == nil || a.a == nil {
		var zero T
		return zero
	}
	return a.a.Get()
}

// bindTo calls set with the value now and as it changes, when set is a
// func(T): an *Async as a property's value (asyncValue).
func (a *Async[T]) bindTo(set any) bool {
	f, ok := set.(func(T))
	if ok {
		reactive.NewWatch(a.Get, func(v, _ T) { f(v) }, nil)
	}
	return ok
}

// reader returns Get, as a list's or a condition's Async is read
// (asyncValue).
func (a *Async[T]) reader() any { return a.Get }

// Peek returns the value as it stands without subscribing anything: the
// zero value before the first lands, and the last one while a fetch
// failed.
func (a *Async[T]) Peek() T {
	if a == nil || a.a == nil {
		var zero T
		return zero
	}
	return a.a.Peek()
}

// Err returns the error the last fetch failed with, or that its source
// gave (AsyncSource.Reject or Stale), nil when none, and subscribes the
// binding, memo or effect running to it. Reading it never stops what
// reads it, as Get does after a failure: a banner bound to it shows the
// error beside, or outside, the Errored that shows the failure.
//
//	ui.Text(func() string {
//		if err := mail.Err(); err != nil {
//			return "Couldn't refresh: " + err.Error()
//		}
//		return ""
//	})
func (a *Async[T]) Err() error {
	if a == nil || a.a == nil {
		return nil
	}
	return a.a.Error()
}

// Any returns the value as an any, tracked as Get is.
func (a *Async[T]) Any() any { return a.Get() }

// Format formats the value, read as Get reads it.
func (a *Async[T]) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), a.Get())
}

// Refresh fetches a's value again with the key it has, canceling the
// fetch in flight: a quiet question asked again, which IsPending does not
// report; the value it had stays until the new one lands. It is for event
// handlers, as a "Reload" button: in a component's body, a memo or an
// effect it is reported as a write would be.
//
// Before the Async's source gave a key, as while it reads another Async
// not ready, Refresh does nothing: its first key fetches. For an Async
// made with NewAsyncSource, Refresh calls its OnRetry function, if set.
// RefreshCoalesced lets the fetch in flight land instead.
func Refresh[T any](a *Async[T]) {
	reactive.CheckWrite()
	if a != nil && a.again != nil {
		a.again()
	}
}

// RefreshCoalesced is Refresh for requests that come in bursts, as a
// file watcher's or a push notification's: while a fetch is in flight it
// lets it land, and then fetches once more, however many requests came
// meanwhile, where Refresh cancels it and starts over, so that requests
// coming faster than a slow fetch never let one land. With no fetch in
// flight it fetches at once. For an Async made with NewAsyncSource it is
// Refresh: the source decides how its work coalesces. Call it on the main
// thread, as Refresh: from a watcher's goroutine, through Context.Post.
func RefreshCoalesced[T any](a *Async[T]) {
	reactive.CheckWrite()
	switch {
	case a == nil:
	case a.later != nil:
		a.later()
	case a.again != nil:
		a.again()
	}
}

// IsPending runs fn, tracked as the code around it is, and reports
// whether an Async it reads, itself or through memos, is fetching a value
// for a new key or marked pending by AsyncSource.SetPending. It is the
// "updating…" of a view that keeps showing what it has, while a Loading
// shows the first load. A Refresh is not pending, and neither is a first
// load: a read of an Async not ready in fn holds the binding as any read
// does.
//
//	ui.Text("Updating…").Hidden(func() bool {
//		return !ui.IsPending(func() { user.Get() })
//	})
func IsPending(fn func()) bool { return reactive.IsPending(fn) }

// Flush applies now what the writes so far woke: the effects, watches
// and bindings an event handler's writes would otherwise run as it
// returns. A handler calls it when what follows in it needs them applied,
// as focusing an element that a write just had a Show make. In a
// component's body, a memo or an effect it does nothing.
func Flush() { reactive.Flush() }
