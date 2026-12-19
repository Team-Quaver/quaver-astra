package ui

import (
	"errors"
	"slices"
	"testing"
)

// removedHost makes a view whose box holds what inner makes, removes the
// box while the view lives, and makes n texts next to it, which take the
// freed node ids: what inner made and runs again later must leave them
// alone (#3045).
func removedHost(t *testing.T, n int, inner func()) *Tester {
	t.Helper()
	var host, box Element
	tt := NewTester(func() {
		host = Column().Children(func() {
			box = Box().Children(inner)
		})
	}, 400, 300)
	tt.Frame()
	box.Remove()
	tt.Frame()
	for i := range n {
		host.Children(func() { Text(string(rune('A' + i))) })
	}
	tt.Frame()
	return tt
}

func wantTexts(t *testing.T, tt *Tester, want ...string) {
	t.Helper()
	if got := tt.Texts(); !slices.Equal(got, want) {
		t.Fatalf("texts %q, want %q", got, want)
	}
}

func TestShowOfRemovedElement(t *testing.T) {
	on := NewSignal(true)
	runs := 0
	tt := removedHost(t, 2, func() {
		Show(func() bool { runs++; return on.Get() }, func() { Text("then") }, func() { Text("else") })
	})
	on.Set(false)
	tt.Frame()
	wantTexts(t, tt, "A", "B")
	// It stopped: it does not run again.
	r := runs
	on.Set(true)
	tt.Frame()
	if runs != r {
		t.Errorf("the Show of a removed element ran %d more time(s)", runs-r)
	}
	wantTexts(t, tt, "A", "B")
}

func TestForOfRemovedElement(t *testing.T) {
	item := NewSignal("a")
	tt := removedHost(t, 3, func() {
		For(func() []string { return []string{item.Get()} }, func(s string) string { return s }, func(s string) { Text(s) })
	})
	item.Set("b")
	tt.Frame()
	wantTexts(t, tt, "A", "B", "C")
}

func TestForStoreOfRemovedElement(t *testing.T) {
	item := NewSignal("a")
	tt := removedHost(t, 3, func() {
		ForStore(func() []string { return []string{item.Get()} }, func(s string) string { return s }, func(s *Store[string]) { Text(s.Peek()) })
	})
	item.Set("b")
	tt.Frame()
	wantTexts(t, tt, "A", "B", "C")
}

func TestDynamicOfRemovedElement(t *testing.T) {
	n := NewSignal(0)
	runs := 0
	tt := removedHost(t, 1, func() {
		Dynamic(func() { runs++; Text(string(rune('0' + n.Get()))) })
	})
	n.Set(1)
	tt.Frame()
	wantTexts(t, tt, "A")
	r := runs
	n.Set(2)
	tt.Frame()
	if runs != r {
		t.Errorf("the Dynamic of a removed element ran %d more time(s)", runs-r)
	}
	wantTexts(t, tt, "A")
}

func TestDynamicOnOfRemovedElement(t *testing.T) {
	n := NewSignal(0)
	tt := removedHost(t, 1, func() {
		DynamicOn(n.Get, func(k int) { Text(string(rune('0' + k))) })
	})
	n.Set(1)
	tt.Frame()
	wantTexts(t, tt, "A")
}

func TestErroredOfRemovedElement(t *testing.T) {
	fail := NewSignal(false)
	var reset func()
	tt := removedHost(t, 4, func() {
		Errored(func(err error, r func()) {
			reset = r
			Text(err.Error())
		}, func() {
			Text(func() string {
				if fail.Get() {
					panic(errors.New("failed"))
				}
				return "ok"
			})
		})
	})
	fail.Set(true)
	tt.Frame()
	wantTexts(t, tt, "A", "B", "C", "D")
	if reset != nil {
		fail.Set(false)
		reset()
		tt.Frame()
		wantTexts(t, tt, "A", "B", "C", "D")
	}
}

func TestLoadingOfRemovedElement(t *testing.T) {
	f := newFetcher()
	tt := removedHost(t, 4, func() {
		Loading(func() { Text("wait") }, func() {
			u := NewAsync(func() string { return "a" }, f.fetch)
			Text(u.Get)
		})
	})
	land(t, tt, f.next(t), fetchReply{v: "done"})
	wantTexts(t, tt, "A", "B", "C", "D")
}

func TestListOfRemovedElement(t *testing.T) {
	items := NewSignalFunc([]string{"a"}, nil)
	runs := 0
	tt := removedHost(t, 6, func() {
		List(func() []string { runs++; return items.Get() }, func(s string) string { return s }, func(s string, _ ListRow) { Text(s) })
	})
	r := runs
	items.Set([]string{"b", "c"})
	tt.Frame()
	wantTexts(t, tt, "A", "B", "C", "D", "E", "F")
	// It stopped: setting its items again does not run it.
	items.Set([]string{"d"})
	tt.Frame()
	if runs > r+1 {
		t.Errorf("the items of a removed element's list were read %d more time(s)", runs-r)
	}
}
