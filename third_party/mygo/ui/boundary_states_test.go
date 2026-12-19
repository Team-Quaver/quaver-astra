package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// A row of a For that panics as it is made, inside an Errored, goes with
// what it made: nothing of it stays, its cleanups run, and the rows show
// once the items change.
func TestForRowPanicGoes(t *testing.T) {
	items := NewSignalFunc([]string{"a", "bad", "c"}, slices.Equal)
	cleanups := 0
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("failed: " + err.Error()) }, func() {
			For(items, func(s string) string { return s }, func(s string) {
				OnCleanup(func() { cleanups++ })
				Text(s)
				if s == "bad" {
					panic("bad row")
				}
			})
		})
	}, 200, 200)
	if want := []string{"failed: bad row"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	if cleanups != 1 {
		t.Errorf("%d cleanups ran as the row that panicked went, want 1", cleanups)
	}
	items.Set([]string{"a", "c"})
	tt.Frame()
	if want := []string{"a", "c"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q once the bad row went, want %q", tt.Texts(), want)
	}
}

// A Show's branch that panics as it is made, retried by reset, makes its
// elements once: what the failed run made goes.
func TestShowBranchPanicReset(t *testing.T) {
	bad := true
	on := NewSignal(true)
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) { reset = r; Text("failed") }, func() {
			Show(on, func() {
				Text("half")
				if bad {
					panic("boom")
				}
				Text("whole")
			})
		})
	}, 200, 200)
	if want := []string{"failed"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	bad = false
	reset()
	tt.Frame()
	if want := []string{"half", "whole"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after reset, want %q", tt.Texts(), want)
	}
}

// A Show whose condition failed, and then gives the value it had, keeps
// the branch it made, with its state.
func TestShowKeptOnRecovery(t *testing.T) {
	f := newFetcher()
	key := NewSignal("a")
	made := 0
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("failed") }, func() {
			a := NewAsync(key.Get, f.fetch)
			Show(func() bool { return a.Get() != "" }, func() {
				made++
				Text("shown")
			})
		})
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{v: "x"})
	key.Set("b")
	tt.Frame()
	land(t, tt, f.next(t), fetchReply{err: errors.New("boom")})
	if want := []string{"failed"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	key.Set("c")
	tt.Frame()
	land(t, tt, f.next(t), fetchReply{v: "y"})
	if want := []string{"shown"}; !slices.Equal(tt.Texts(), want) || made != 1 {
		t.Errorf("texts %q, made %d times; want %q, once", tt.Texts(), made, want)
	}
}

// NewAsync in an event handler, where nothing would ever cancel it,
// panics saying where to make it.
func TestAsyncInHandlerPanics(t *testing.T) {
	f := newFetcher()
	var got string
	tt := NewTester(func() {
		Button("load").OnClick(func() { got = panicText(func() { NewAsync(nil, f.fetch) }) })
	}, 200, 200)
	tt.Click("load")
	if !strings.Contains(got, "outside a component") {
		t.Errorf("panic %q, want it to say outside a component", got)
	}
	f.none(t)
}

// A Loading inside an Errored whose first fetch failed has not shown its
// content: reset shows its fallback again, until the value lands.
func TestLoadingInsideErroredRetries(t *testing.T) {
	f := newFetcher()
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) { reset = r; Text("failed: " + err.Error()) }, func() {
			Loading(func() { Text("loading") }, func() {
				a := NewAsync(nil, f.fetch)
				Text(a.Get)
			})
		})
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{err: errors.New("boom")})
	if want := []string{"failed: boom"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	reset()
	tt.Frame()
	c := f.next(t)
	if want := []string{"loading"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q while retrying, want %q", tt.Texts(), want)
	}
	land(t, tt, c, fetchReply{v: "ok"})
	if want := []string{"ok"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q once it landed, want %q", tt.Texts(), want)
	}
}

// reset asks a source that several failed readers share once, and they
// wait for its answer rather than failing again.
func TestErroredResetAsksOnce(t *testing.T) {
	f := newFetcher()
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) { reset = r; Text("failed") }, func() {
			a := NewAsync(nil, f.fetch)
			m := NewMemo(func() string { return strings.ToUpper(a.Get()) })
			Text(m.Get)
			Text(func() string { return a.Get() + "!" })
		})
	}, 200, 200)
	land(t, tt, f.next(t), fetchReply{err: errors.New("boom")})
	reset()
	tt.Frame()
	c := f.next(t)
	f.none(t)
	land(t, tt, c, fetchReply{v: "x"})
	if want := []string{"X", "x!"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q, want %q", tt.Texts(), want)
	}
}

// A dialog opened from an Errored's content hides with it behind the
// fallback, whose button then takes the click, and shows again as it
// heals.
func TestDialogHiddenWithContent(t *testing.T) {
	n := NewSignal(1)
	open := NewSignal(true)
	clicked := 0
	tt := NewTester(func() {
		Errored(func(err error, _ func()) {
			Button("retry").OnClick(func() { clicked++ })
		}, func() {
			Text(func() string {
				if n.Get() < 0 {
					panic("negative")
				}
				return "content"
			})
			Dialog(open, func(panel Element) { Text("dialog") })
		})
	}, 300, 300)
	if !tt.HasText("dialog") {
		t.Fatalf("texts %q, want the dialog", tt.Texts())
	}
	n.Set(-1)
	tt.Frame()
	if tt.HasText("dialog") {
		t.Errorf("texts %q: the dialog shows over the fallback", tt.Texts())
	}
	if err := tt.Click("retry"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Error("the fallback's button did not take the click")
	}
	if !open.Peek() {
		t.Error("the click dismissed the hidden dialog")
	}
	n.Set(2)
	tt.Frame()
	if want := []string{"content", "dialog"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q once healed, want %q", tt.Texts(), want)
	}
}

// Refresh before the source gave a key fetches nothing: its first key
// does. Refresh of nil, or of an Async not made with NewAsync, does
// nothing.
func TestRefreshBeforeKey(t *testing.T) {
	f := newFetcher()
	keyF := newFetcher()
	var a *Async[string]
	tt := NewTester(func() {
		key := NewAsync(nil, keyF.fetch)
		a = NewAsync(key.Get, f.fetch)
		Button("reload").OnClick(func() { Refresh(a) })
		Button("nil").OnClick(func() { Refresh[string](nil); Refresh(&Async[string]{}) })
	}, 200, 200)
	tt.Click("reload")
	f.none(t)
	tt.Click("nil")
	land(t, tt, keyF.next(t), fetchReply{v: "k"})
	if c := f.next(t); c.key != "k" {
		t.Errorf("fetched %q, want k", c.key)
	}
	f.none(t)
}

// An Async is a value of every property and flow taking a function, a
// signal or a memo.
func TestAsyncValues(t *testing.T) {
	f := newFetcher()
	bf := newFetcher()
	tt := NewTester(func() {
		name := NewAsync(nil, f.fetch)
		on := NewAsync(nil, func(ctx context.Context, k struct{}) (bool, error) {
			s, err := bf.fetch(ctx, "")
			return s == "yes", err
		})
		list := NewAsync(nil, func(ctx context.Context, k struct{}) ([]string, error) {
			s, err := f.fetch(ctx, "list")
			return strings.Split(s, ","), err
		})
		Text(name)
		Show(on, func() { Text("on") })
		For(list, func(s string) string { return s }, func(s string) { Text("item " + s) })
	}, 200, 200)
	for range 2 {
		c := f.next(t)
		if c.key == "list" {
			land(t, tt, c, fetchReply{v: "a,b"})
		} else {
			land(t, tt, c, fetchReply{v: "ada"})
		}
	}
	land(t, tt, bf.next(t), fetchReply{v: "yes"})
	if want := []string{"ada", "on", "item a", "item b"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q, want %q", tt.Texts(), want)
	}
	// The others compile with one.
	_ = func(img *Async[ImageSource], icon *Async[*SVG], hidden *Async[bool], items *Async[[]string], th *Async[*Theme], w *Async[float64]) {
		Image(img)
		Icon(icon)
		Box().Hidden(hidden)
		List(items, func(s string) string { return s }, func(s string, _ ListRow) { Text(s) })
		Themed(th).Children(func() {})
		ProgressBar(w)
	}
}

// A reset kept past its Errored does nothing once the Errored went.
func TestErroredResetAfterUnmount(t *testing.T) {
	show := NewSignal(true)
	var reset func()
	made := 0
	tt := NewTester(func() {
		Show(show, func() {
			Errored(func(err error, r func()) { reset = r; Text("failed") }, func() {
				made++
				panic("boom")
			})
		})
	}, 200, 200)
	show.Set(false)
	tt.Frame()
	reset()
	tt.Frame()
	if made != 1 || len(tt.Texts()) != 0 {
		t.Errorf("made %d times, texts %q; want once and none", made, tt.Texts())
	}
}

// A Loading's fallback that panics, retried, is made once.
func TestLoadingFallbackPanicRetry(t *testing.T) {
	f := newFetcher()
	bad := true
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) { reset = r; Text("failed") }, func() {
			Loading(func() {
				Text("loading")
				if bad {
					panic("fallback")
				}
			}, func() {
				a := NewAsync(nil, f.fetch)
				Text(a.Get)
			})
		})
	}, 200, 200)
	if want := []string{"failed"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	bad = false
	reset()
	tt.Frame()
	if want := []string{"loading"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after reset, want %q", tt.Texts(), want)
	}
	f.next(t)
}

// A failed async value asked again, by a new key or Refresh, takes the
// Errored's fallback away and waits behind its Loading as for a first
// value; failing again brings the fallback back.
func TestErroredAskedAgainWaits(t *testing.T) {
	f := newFetcher()
	key := NewSignal("a")
	var a *Async[string]
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("failed: " + err.Error()) }, func() {
			Loading(func() { Text("loading") }, func() {
				a = NewAsync(key.Get, f.fetch)
				Text(a.Get)
			})
		})
	}, 200, 200)
	want := func(when string, texts ...string) {
		t.Helper()
		if !slices.Equal(tt.Texts(), texts) {
			t.Fatalf("texts %q %s, want %q", tt.Texts(), when, texts)
		}
	}
	land(t, tt, f.next(t), fetchReply{err: errors.New("boom")})
	want("once it failed", "failed: boom")
	key.Set("b")
	tt.Frame()
	c := f.next(t)
	want("while a new key fetches", "loading")
	land(t, tt, c, fetchReply{err: errors.New("again")})
	want("once the new key failed", "failed: again")
	Refresh(a)
	tt.Frame()
	c = f.next(t)
	if c.key != "b" {
		t.Fatalf("Refresh fetched %q, want b", c.key)
	}
	want("while Refresh fetches", "loading")
	land(t, tt, c, fetchReply{v: "ok"})
	want("once it landed", "ok")
}
