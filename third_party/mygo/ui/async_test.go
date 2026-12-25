package ui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

// fetchCall is a fetch an Async started, which the test answers.
type fetchCall struct {
	key   string
	ctx   context.Context
	reply chan fetchReply
}

type fetchReply struct {
	v     string
	err   error
	panic any
}

// fetcher hands the test each fetch, which waits for the test's answer.
// With deaf, a fetch answers even after its context was canceled, as a
// fetch ignoring it would.
type fetcher struct {
	calls chan *fetchCall
	deaf  bool
}

func newFetcher() *fetcher { return &fetcher{calls: make(chan *fetchCall, 16)} }

func (f *fetcher) fetch(ctx context.Context, key string) (string, error) {
	c := &fetchCall{key: key, ctx: ctx, reply: make(chan fetchReply, 1)}
	f.calls <- c
	var r fetchReply
	if f.deaf {
		r = <-c.reply
	} else {
		select {
		case r = <-c.reply:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if r.panic != nil {
		panic(r.panic)
	}
	return r.v, r.err
}

// next returns the next fetch started.
func (f *fetcher) next(t *testing.T) *fetchCall {
	t.Helper()
	return wait.For(t, "a fetch", f.calls)
}

// none checks that no fetch started.
func (f *fetcher) none(t *testing.T) {
	t.Helper()
	select {
	case c := <-f.calls:
		t.Fatalf("a fetch of %q started", c.key)
	default:
	}
}

// land answers c with v, and runs the frame its result is posted for.
func land(t *testing.T, tt *Tester, c *fetchCall, r fetchReply) {
	t.Helper()
	c.reply <- r
	wait.Until(t, "the result posted", tt.h.pending)
	tt.Frame()
}

func TestAsyncSourceCacheHit(t *testing.T) {
	tt := NewTester(func() {
		name, source := NewAsyncSource[string]()
		source.Resolve("Ada")
		Loading(func() { t.Error("a cache hit made the loading fallback") }, func() { Text(name) })
	}, 200, 200)
	defer tt.Close()
	wantTexts(t, tt, "Ada")
	if len(tt.OwnedWrites()) != 0 || len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 || tt.Timers() != 0 {
		t.Errorf("owned writes %v, untracked reads %v, static effects %v, timers %d", tt.OwnedWrites(), tt.Untracked(), tt.StaticEffects(), tt.Timers())
	}
}

func TestAsyncSourcePending(t *testing.T) {
	var name *Async[string]
	var source *AsyncSource[string]
	tt := NewTester(func() {
		name, source = NewAsyncSource[string]()
		Loading(func() { Text("loading") }, func() {
			Text(name)
			Text("updating").Hidden(func() bool { return !IsPending(func() { name.Get() }) })
		})
	}, 200, 200)
	defer tt.Close()
	wantTexts(t, tt, "loading")
	source.Resolve("Ada")
	tt.Frame()
	wantTexts(t, tt, "Ada")
	source.SetPending()
	tt.Frame()
	wantTexts(t, tt, "Ada", "updating")
	source.Resolve("Grace")
	tt.Frame()
	wantTexts(t, tt, "Grace")
}

func TestAsyncSourceRetry(t *testing.T) {
	var name *Async[string]
	var source *AsyncSource[string]
	var reset func()
	tries := 0
	tt := NewTester(func() {
		name, source = NewAsyncSource[string]()
		source.OnRetry(func() { tries++ })
		Errored(func(err error, r func()) { Text(err.Error()); reset = r }, func() {
			Loading(func() { Text("loading") }, func() {
				Text(name)
				Text(NewMemo(func() string { return strings.ToUpper(name.Get()) }))
			})
		})
	}, 200, 200)
	defer tt.Close()
	source.Reject(errors.New("offline"))
	tt.Frame()
	wantTexts(t, tt, "offline")
	reset()
	tt.Frame()
	wantTexts(t, tt, "loading")
	if tries != 1 {
		t.Fatalf("reset asked %d times, want once", tries)
	}
	source.Resolve("Ada")
	Refresh(name)
	tt.Frame()
	wantTexts(t, tt, "Ada", "ADA")
	if tries != 2 || IsPending(func() { name.Get() }) {
		t.Error("Refresh should ask again quietly")
	}
	RefreshCoalesced(name)
	if tries != 3 {
		t.Errorf("RefreshCoalesced asked %d times in all, want 3: it is Refresh for a source", tries)
	}
}

func TestAsyncSourceRetryFlush(t *testing.T) {
	var reset func()
	var seen []string
	tt := NewTester(func() {
		name, source := NewAsyncSource[string]()
		source.Reject(errors.New("offline"))
		source.OnRetry(func() {
			source.Resolve("Ada")
			Flush()
		})
		Errored(func(_ error, r func()) { reset = r }, func() {
			Effect(func() { seen = append(seen, name.Get()) })
		})
	}, 200, 200)
	defer tt.Close()
	reset()
	if !slices.Equal(seen, []string{"Ada"}) {
		t.Fatalf("effect saw %q, want Ada once", seen)
	}
}

func TestAsyncSourceDisposed(t *testing.T) {
	on := NewSignal(true)
	var name *Async[string]
	var source *AsyncSource[string]
	tt := NewTester(func() {
		Show(on, func() {
			name, source = NewAsyncSource[string]()
			source.Resolve("Ada")
			source.OnRetry(func() { t.Error("retried after disposal") })
			OnCleanup(func() { Refresh(name) })
		})
	}, 200, 200)
	defer tt.Close()
	on.Set(false)
	tt.Frame()
	Refresh(name)
	source.Reject(errors.New("late"))
	source.Resolve("late")
	source.SetPending()
	if name.Peek() != "Ada" || IsPending(func() { name.Get() }) {
		t.Error("a late update changed a disposed Async")
	}
}

// errBanner shows a's error, read with Err, which never fails it.
func errBanner[T any](a *Async[T]) {
	Text(func() string {
		if err := a.Err(); err != nil {
			return "error " + err.Error()
		}
		return "no error"
	})
}

// Stale reports a failure beside the value: what reads the value keeps
// it, no Errored shows, nothing is pending, and Err reports the failure
// until a value lands. Before a first value there is nothing to keep,
// and Stale is Reject.
func TestAsyncSourceStale(t *testing.T) {
	var source *AsyncSource[string]
	view := func() {
		var name *Async[string]
		name, source = NewAsyncSource[string]()
		errBanner(name)
		Errored(func(err error, _ func()) { Text("failed " + err.Error()) }, func() {
			Loading(func() { Text("loading") }, func() {
				Text(name)
				Text("updating").Hidden(func() bool { return !IsPending(func() { name.Get() }) })
			})
		})
	}
	tt := NewTester(view, 200, 200)
	defer tt.Close()
	source.Resolve("Ada")
	source.SetPending()
	tt.Frame()
	wantTexts(t, tt, "no error", "Ada", "updating")
	source.Stale(errors.New("offline"))
	tt.Frame()
	wantTexts(t, tt, "error offline", "Ada")
	source.Resolve("Grace")
	tt.Frame()
	wantTexts(t, tt, "no error", "Grace")

	first := NewTester(view, 200, 200)
	defer first.Close()
	source.Stale(errors.New("offline"))
	first.Frame()
	wantTexts(t, first, "error offline", "failed offline")
}

// Err reads a failed fetch's error without failing what reads it, and
// is nil again once a value lands.
func TestAsyncErr(t *testing.T) {
	f := newFetcher()
	key := NewSignal("a")
	tt := NewTester(func() {
		a := NewAsync(key.Get, f.fetch)
		errBanner(a)
		Errored(func(err error, _ func()) { Text("failed " + err.Error()) }, func() { Text(a) })
	}, 200, 200)
	defer tt.Close()
	land(t, tt, f.next(t), fetchReply{err: errors.New("boom")})
	wantTexts(t, tt, "error boom", "failed boom")
	key.Set("b")
	tt.Frame()
	land(t, tt, f.next(t), fetchReply{v: "b"})
	wantTexts(t, tt, "no error", "b")
	if err := (*Async[string])(nil).Err(); err != nil {
		t.Error(err)
	}
}

// The first load shows Loading's fallback, with the content made behind
// it; a fetch for a new key keeps the value shown, which IsPending tells,
// and never shows the fallback again.
func TestAsyncLoadingAndPending(t *testing.T) {
	f := newFetcher()
	id := NewSignal("a")
	made := 0
	tt := NewTester(func() {
		Loading(func() { Text("loading") }, func() {
			user := NewAsync(id.Get, f.fetch)
			made++
			Text(func() string { return "user " + user.Get() })
			Text(func() string {
				if IsPending(func() { user.Get() }) {
					return "updating"
				}
				return "idle"
			})
		})
	}, 200, 200)
	if want := []string{"loading"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q before the first value, want %q", tt.Texts(), want)
	}
	c := f.next(t)
	if c.key != "a" {
		t.Fatalf("fetched %q, want a", c.key)
	}
	land(t, tt, c, fetchReply{v: "A"})
	if want := []string{"user A", "idle"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q once it landed, want %q", tt.Texts(), want)
	}
	id.Set("b")
	tt.Frame()
	c = f.next(t)
	if want := []string{"user A", "updating"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q while b is fetched, want %q (no fallback)", tt.Texts(), want)
	}
	land(t, tt, c, fetchReply{v: "B"})
	if want := []string{"user B", "idle"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q once b landed, want %q", tt.Texts(), want)
	}
	if made != 1 {
		t.Errorf("the content was made %d times, want once", made)
	}
}

// A memo reading an Async not ready is not ready either: what reads it
// holds, showing nothing of it, with no Loading around, and shows it once
// it lands.
func TestAsyncHoldsThroughMemos(t *testing.T) {
	f := newFetcher()
	runs := 0
	tt := NewTester(func() {
		name := NewAsync(nil, f.fetch)
		n := NewMemo(func() int { return len(name.Get()) })
		Text("before")
		Text(func() string { runs++; return "length " + strconv.Itoa(n.Get()) })
		Show(func() bool { return n.Get() > 3 }, func() { Text("long") })
	}, 200, 200)
	if tt.HasText("length 0") || tt.HasText("long") || !tt.HasText("before") {
		t.Fatalf("texts %q before the value, want only before", tt.Texts())
	}
	land(t, tt, f.next(t), fetchReply{v: "Ada Lovelace"})
	if !tt.HasText("length 12") || !tt.HasText("long") {
		t.Fatalf("texts %q once it landed", tt.Texts())
	}
	if runs != 2 {
		t.Errorf("the binding ran %d times, want 2 (held, then landed)", runs)
	}
}

// Refresh asks again for the same key, quietly: the value stays and
// IsPending stays false.
func TestAsyncRefreshQuiet(t *testing.T) {
	f := newFetcher()
	var a *Async[string]
	tt := NewTester(func() {
		a = NewAsync(func() string { return "k" }, f.fetch)
		Text(func() string { return "v " + a.Get() })
		Text(func() string { return "pending " + strconv.FormatBool(IsPending(func() { a.Get() })) })
		Button("reload").OnClick(func() { Refresh(a) })
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{v: "1"})
	tt.Click("reload")
	tt.Frame()
	c := f.next(t)
	if c.key != "k" {
		t.Fatalf("refetched %q, want k", c.key)
	}
	if !tt.HasText("v 1") || !tt.HasText("pending false") {
		t.Fatalf("texts %q while refreshing, want the value and not pending", tt.Texts())
	}
	land(t, tt, c, fetchReply{v: "2"})
	if !tt.HasText("v 2") {
		t.Fatalf("texts %q after the refresh", tt.Texts())
	}
	if len(tt.OwnedWrites()) != 0 {
		t.Errorf("Refresh in a handler reported: %q", tt.OwnedWrites())
	}
}

// RefreshCoalesced fetches at once with no fetch in flight; with one, it
// lets it land, however many requests come meanwhile, and then fetches
// once more, where Refresh would cancel it on each request and no value
// would land while they keep coming.
func TestAsyncRefreshCoalesced(t *testing.T) {
	f := newFetcher()
	f.deaf = true
	var a *Async[string]
	tt := NewTester(func() {
		a = NewAsync(func() string { return "k" }, f.fetch)
		Text(func() string { return "v " + a.Get() })
		Button("reload").OnClick(func() { RefreshCoalesced(a) })
	}, 200, 200)
	defer tt.Close()
	land(t, tt, f.next(t), fetchReply{v: "1"})
	tt.Click("reload")
	tt.Frame()
	slow := f.next(t)
	for range 3 {
		tt.Click("reload")
		tt.Frame()
	}
	f.none(t)
	land(t, tt, slow, fetchReply{v: "2"})
	if !tt.HasText("v 2") {
		t.Fatalf("texts %q, want the fetch in flight landed", tt.Texts())
	}
	again := f.next(t)
	land(t, tt, again, fetchReply{v: "3"})
	if !tt.HasText("v 3") {
		t.Fatalf("texts %q, want the fetch after it landed", tt.Texts())
	}
	f.none(t)
	if len(tt.OwnedWrites()) != 0 {
		t.Errorf("RefreshCoalesced in a handler reported: %q", tt.OwnedWrites())
	}
}

// A new key cancels the fetch in flight, and so does the component going;
// a result a newer fetch superseded is dropped.
func TestAsyncCancelAndStale(t *testing.T) {
	f := newFetcher()
	f.deaf = true
	key, on := NewSignal("a"), NewSignal(true)
	tt := NewTester(func() {
		Show(on, func() {
			a := NewAsync(key.Get, f.fetch)
			Text(func() string { return "v " + a.Get() })
		})
	}, 200, 200)
	first := f.next(t)
	key.Set("b")
	tt.Frame()
	second := f.next(t)
	wait.For(t, "the first fetch canceled", first.ctx.Done())
	// The first answers late, ignoring its context: dropped.
	land(t, tt, first, fetchReply{v: "A"})
	if tt.HasText("v A") {
		t.Fatal("a superseded result showed")
	}
	land(t, tt, second, fetchReply{v: "B"})
	if !tt.HasText("v B") {
		t.Fatalf("texts %q, want v B", tt.Texts())
	}
	key.Set("c")
	tt.Frame()
	third := f.next(t)
	on.Set(false)
	tt.Frame()
	wait.For(t, "the fetch canceled as its component went", third.ctx.Done())
	third.reply <- fetchReply{v: "C"}
	wait.Until(t, "the result posted", tt.h.pending)
	tt.Frame() // dropped: nothing reads it
}

// A failed fetch fails what reads it, which the nearest Errored shows; a
// new key whose fetch succeeds heals it, and reset fetches again.
func TestAsyncErrored(t *testing.T) {
	f := newFetcher()
	key := NewSignal("a")
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) {
			reset = r
			Text("failed: " + err.Error())
		}, func() {
			a := NewAsync(key.Get, f.fetch)
			n := NewMemo(func() string { return strings.ToUpper(a.Get()) })
			Text(func() string { return "v " + n.Get() })
		})
	}, 200, 200)
	boom := errors.New("boom")
	land(t, tt, f.next(t), fetchReply{err: boom})
	if want := []string{"failed: boom"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	key.Set("b")
	tt.Frame()
	land(t, tt, f.next(t), fetchReply{v: "b"})
	if want := []string{"v B"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q after a new key, want %q", tt.Texts(), want)
	}
	key.Set("c")
	tt.Frame()
	land(t, tt, f.next(t), fetchReply{err: boom})
	if want := []string{"failed: boom"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	reset()
	tt.Frame()
	c := f.next(t)
	if c.key != "c" {
		t.Fatalf("reset fetched %q, want c", c.key)
	}
	land(t, tt, c, fetchReply{v: "c"})
	if want := []string{"v C"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q after reset, want %q", tt.Texts(), want)
	}
}

// A fetch that panics fails with a *PanicError holding its stack.
func TestAsyncFetchPanics(t *testing.T) {
	f := newFetcher()
	var got error
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { got = err; Text("failed") }, func() {
			a := NewAsync(nil, f.fetch)
			Text(a.Get)
		})
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{panic: "kaput"})
	var pe *PanicError
	if !errors.As(got, &pe) || pe.Value != "kaput" || !strings.Contains(string(pe.Stack), "async_test.go") {
		t.Fatalf("fallback got %#v, want a *PanicError of kaput with the fetch's stack", got)
	}
}

// NewAsyncFunc fetches again only when equal says the key changed.
func TestAsyncFuncEqual(t *testing.T) {
	f := newFetcher()
	ids := NewSignalFunc([]string{"a"}, nil)
	tt := NewTester(func() {
		a := NewAsyncFunc(func() []string { return ids.Get() }, func(ctx context.Context, k []string) (string, error) {
			return f.fetch(ctx, strings.Join(k, ","))
		}, slices.Equal)
		Text(a.Get)
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{v: "A"})
	ids.Set([]string{"a"})
	tt.Frame()
	f.none(t)
	ids.Set([]string{"a", "b"})
	tt.Frame()
	if c := f.next(t); c.key != "a,b" {
		t.Fatalf("fetched %q, want a,b", c.key)
	}
}

// An Async made outside a window panics, saying where to make it.
func TestAsyncOutsideWindow(t *testing.T) {
	got := panicText(func() { NewAsync(nil, newFetcher().fetch) })
	if !strings.Contains(got, "outside a window") {
		t.Errorf("panic %q, want it to say outside a window", got)
	}
}

// Read outside any binding, as in a handler, Get gives what stands.
func TestAsyncGetInHandler(t *testing.T) {
	f := newFetcher()
	var seen []string
	tt := NewTester(func() {
		a := NewAsync(nil, f.fetch)
		Button("read").OnClick(func() { seen = append(seen, a.Get()) })
	}, 200, 200)
	tt.Click("read")
	land(t, tt, f.next(t), fetchReply{v: "x"})
	tt.Click("read")
	if want := []string{"", "x"}; !slices.Equal(seen, want) {
		t.Errorf("read %q, want %q", seen, want)
	}
}

// A write under a component's body or an effect is reported, but in a
// Watch's apply, a handler, or to a signal opted in (OwnedWrite).
func TestOwnedWrites(t *testing.T) {
	a, b, c := NewSignal(0), NewSignal(0), NewSignal(0).OwnedWrite()
	src := NewSignal(1)
	tt := NewTester(func() {
		a.Set(1) // in the body
		Effect(func() {
			src.Get()
			Untrack(func() struct{} { b.Set(src.Peek()); return struct{}{} })
		})
		Effect(func() { c.Set(src.Get()) })
		Watch(src.Get, func(v, _ int) { a.Set(v) })
		Button("go").OnClick(func() { a.Set(5); b.Set(5) })
	}, 200, 200)
	got := tt.OwnedWrites()
	if len(got) != 2 {
		t.Fatalf("reported %d writes, want 2 (the body's and the effect's under Untrack): %q", len(got), got)
	}
	for _, w := range got {
		if !strings.Contains(w, "async_test.go") {
			t.Errorf("report %q does not say where", w)
		}
	}
	tt.Click("go")
	src.Set(2)
	if n := len(tt.OwnedWrites()); n != 3 {
		t.Errorf("reported %d writes after a handler and a change, want 3 (the effect's again)", n)
	}
}

// The methods of MyGo's elements that keep what they are given in a signal
// of their own report no write in the view calling them.
func TestElementSettersReportNoWrites(t *testing.T) {
	tags := NewSignalFunc([]string(nil), slices.Equal)
	tt := NewTester(func() {
		RangeCalendar(NewSignal(DateRange{})).Months(2)
		ShortcutRecorder(NewSignal(KeyShortcut{})).Placeholder("None")
		ShortcutRecorder(NewSignal(KeyShortcut{})).Element.Placeholder("None")
		MultiSelect(tags, []string{"a"}).Placeholder("Tags")
		TokenField(tags, []string{"a"}).Query(NewSignal(""))
		List([]int{1}, self, func(int, ListRow) { Text("row") }).KeepAccent()
	}, 800, 800)
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("reported writes: %q", w)
	}
	if !tt.HasText("None") {
		t.Errorf("the recorder does not show its placeholder: %q", tt.Texts())
	}
}

// Flush applies a handler's writes before it goes on.
func TestFlushInHandler(t *testing.T) {
	open := NewSignal(false)
	var before, after bool
	made := false
	tt := NewTester(func() {
		Show(open, func() { made = true })
		Button("open").OnClick(func() {
			open.Set(true)
			before = made
			Flush()
			after = made
		})
	}, 200, 200)
	tt.Click("open")
	if before || !after {
		t.Errorf("made before Flush %v, after %v; want false, true", before, after)
	}
}
