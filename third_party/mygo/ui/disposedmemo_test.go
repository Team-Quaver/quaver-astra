//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// sharedView is an object that outlives the views that show it, holding
// a memo the first view to mount made: the mistake.
type sharedView struct {
	rows  *Signal[int]
	items *Memo[int]
}

func TestDisposedMemoWindowClose(t *testing.T) {
	var memo *Memo[int]
	tt := NewTester(func() {
		memo = NewMemo(func() int { return 1 })
		Text("content")
	}, 100, 100)
	defer tt.Close()
	tt.e.handle(func() {
		Current().pushLayer(&layer{flags: layerFill}, func(Element) {
			Text(func() string { return fmt.Sprint(memo.Get()) })
		})
	})
	tt.Frame()
	if !tt.HasText("1") || len(tt.DisposedMemos()) != 0 {
		t.Fatalf("layer did not mount cleanly: %q, %q", tt.Texts(), tt.DisposedMemos())
	}
	tt.Close()
	if got := tt.DisposedMemos(); len(got) != 0 {
		t.Fatalf("closing the window and its layer reports %q", got)
	}
}

func TestDisposedMemoExitAndRevival(t *testing.T) {
	var memo *Memo[int]
	on, tick := NewSignal(true), NewSignal(0)
	items := NewSignalFunc([]int{1}, nil)
	staleReads := 0
	tt := NewTester(func() {
		Show(on, func() {
			memo = NewMemo(func() int { return 7 })
		})
		For(items, func(i int) int { return i }, func(int) {
			Box().Style(style.Height(20), Animate(linear), style.Exit(style.Opacity(0))).Children(func() {
				Text(func() string {
					if tick.Get() > 0 && !on.Peek() {
						staleReads++
					}
					return fmt.Sprint(memo.Get())
				})
			})
		})
	}, 100, 100)
	defer tt.Close()
	reactive.Batch(func() {
		on.Set(false)
		items.Set(nil)
	})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("row is not exiting")
	}
	tick.Set(1)
	if staleReads != 1 || len(tt.DisposedMemos()) != 0 {
		t.Fatalf("exit: %d stale reads, reports %q", staleReads, tt.DisposedMemos())
	}
	items.Set([]int{1})
	if staleReads != 1 || len(disposedOf(tt, "is still depended on")) != 1 {
		t.Fatalf("revival: %d stale reads, reports %q", staleReads, tt.DisposedMemos())
	}
	tick.Set(2)
	if staleReads != 2 || len(disposedOf(tt, "Get at")) != 1 {
		t.Fatalf("revived row: %d stale reads, reports %q", staleReads, tt.DisposedMemos())
	}
}

// mountShared shows sh in a view made anew each time focus flips, the
// new view made before the old goes, as a pane remade as its focus
// changes. The first view makes sh's memo; extra, if set, is read too.
func mountShared(sh *sharedView, focus *Signal[bool], extra *Signal[int]) *Tester {
	return NewTester(func() {
		DynamicOn(focus.Get, func(bool) {
			if sh.items == nil {
				sh.items = NewMemo(func() int { return sh.rows.Get() * 10 })
			}
			Text(func() string {
				if extra != nil {
					extra.Get()
				}
				return fmt.Sprint("items ", sh.items.Get())
			})
		})
	}, 300, 100)
}

// disposedOf returns the reports of tt that contain all of parts.
func disposedOf(tt *Tester, parts ...string) []string {
	var out []string
	for _, s := range tt.DisposedMemos() {
		all := true
		for _, p := range parts {
			all = all && strings.Contains(s, p)
		}
		if all {
			out = append(out, s)
		}
	}
	return out
}

// A view made before the one it replaces goes reads the old view's memo
// while it lives; the memo goes with the old view, and nothing reads it
// again, so no read is stale to report: the binding left depending on it
// is.
func TestDisposedMemoWithLiveDependent(t *testing.T) {
	sh := &sharedView{rows: NewSignal(1)}
	focus := NewSignal(false)
	tt := mountShared(sh, focus, nil)
	defer tt.Close()
	if got := tt.DisposedMemos(); len(got) != 0 {
		t.Fatalf("reports before the memo went: %q", got)
	}
	focus.Set(true)
	tt.Frame()
	sh.rows.Set(2)
	tt.Frame()
	if !tt.HasText("items 10") {
		t.Fatalf("the view shows %q: not the stale value this test is about", tt.Texts())
	}
	got := disposedOf(tt, "disposedmemo_test.go:", "is still depended on by an effect or binding")
	if len(got) != 1 {
		t.Fatalf("the live dependent is not reported once: %q", tt.DisposedMemos())
	}
	if !strings.Contains(got[0], "made at "+thisFile(t)) {
		t.Errorf("the report does not say where the memo was made: %q", got[0])
	}
	if reads := disposedOf(tt, "Get at"); len(reads) != 0 {
		t.Errorf("a read is reported where none happened: %q", reads)
	}
}

// thisFile returns the path of this test file.
func thisFile(t *testing.T) string {
	t.Helper()
	at, _ := funcSite(func() {})
	return at[:strings.LastIndex(at, ":")]
}

// A binding that runs again for another signal reads the disposed memo,
// tracked: a stale Get, with where it was read.
func TestDisposedMemoStaleGet(t *testing.T) {
	sh := &sharedView{rows: NewSignal(1)}
	focus, extra := NewSignal(false), NewSignal(0)
	tt := mountShared(sh, focus, extra)
	defer tt.Close()
	focus.Set(true)
	tt.Frame()
	extra.Set(1)
	tt.Frame()
	got := disposedOf(tt, "Get at "+thisFile(t))
	if len(got) != 1 || !strings.Contains(got[0], "made at "+thisFile(t)) {
		t.Fatalf("the stale Get is not reported once, with both places: %q", tt.DisposedMemos())
	}
	if peeks := disposedOf(tt, "Peek at"); len(peeks) != 0 {
		t.Errorf("a Get is reported as a Peek: %q", peeks)
	}
}

// Peek of the disposed memo, as a handler would, is a stale read too.
func TestDisposedMemoStalePeek(t *testing.T) {
	sh := &sharedView{rows: NewSignal(1)}
	focus := NewSignal(false)
	tt := mountShared(sh, focus, nil)
	defer tt.Close()
	focus.Set(true)
	tt.Frame()
	sh.rows.Set(2)
	if v := sh.items.Peek(); v != 10 {
		t.Fatalf("Peek gives %d: not the stale value this test is about", v)
	}
	got := disposedOf(tt, "Peek at "+thisFile(t))
	if len(got) != 1 || !strings.Contains(got[0], "made at "+thisFile(t)) {
		t.Fatalf("the stale Peek is not reported once, with both places: %q", tt.DisposedMemos())
	}
	if gets := disposedOf(tt, "Get at"); len(gets) != 0 {
		t.Errorf("a Peek is reported as a Get: %q", gets)
	}
}

// Each place is reported once, however often it is read, and so is each
// memo left with a dependent.
func TestDisposedMemoReportedOnce(t *testing.T) {
	sh := &sharedView{rows: NewSignal(1)}
	focus, extra := NewSignal(false), NewSignal(0)
	tt := mountShared(sh, focus, extra)
	defer tt.Close()
	focus.Set(true)
	tt.Frame()
	for i := range 5 {
		extra.Set(i + 1)
		tt.Frame()
		sh.items.Peek()
	}
	if n := len(disposedOf(tt, "Get at")); n != 1 {
		t.Errorf("the Get is reported %d times, want 1: %q", n, tt.DisposedMemos())
	}
	if n := len(disposedOf(tt, "Peek at")); n != 1 {
		t.Errorf("the Peek is reported %d times, want 1: %q", n, tt.DisposedMemos())
	}
	if n := len(disposedOf(tt, "is still depended on")); n != 1 {
		t.Errorf("the dependent is reported %d times, want 1: %q", n, tt.DisposedMemos())
	}
	if n := len(tt.DisposedMemos()); n != 3 {
		t.Errorf("%d reports, want 3: %q", n, tt.DisposedMemos())
	}
	// A new Tester hears of it again.
	tt2 := NewTester(func() { Text("x") }, 100, 100)
	defer tt2.Close()
	sh.items.Peek()
	if n := len(tt2.DisposedMemos()); n != 1 {
		t.Errorf("a new Tester has %d reports, want 1: %q", n, tt2.DisposedMemos())
	}
}

// A teardown that takes the memo and every reader of it reports nothing,
// even when the memo goes first and its readers later in the same
// flush; one that leaves a reader does.
func TestDisposedMemoJointTeardown(t *testing.T) {
	for _, tc := range []struct {
		name string
		// apart has the reader's Show follow a signal of its own, which
		// does not change: the reader stays.
		apart bool
	}{{"together", false}, {"apart", true}} {
		t.Run(tc.name, func(t *testing.T) {
			on, other := NewSignal(true), NewSignal(true)
			var m *Memo[int]
			src := NewSignal(1)
			tt := NewTester(func() {
				Column().Children(func() {
					Show(on, func() {
						m = NewMemo(func() int { return src.Get() + 1 })
						Text(func() string { return fmt.Sprint("own ", m.Get()) })
					})
					readerOn := on
					if tc.apart {
						readerOn = other
					}
					Show(readerOn, func() {
						Text(func() string { return fmt.Sprint("other ", m.Get()) })
					})
				})
			}, 300, 100)
			defer tt.Close()
			on.Set(false)
			tt.Frame()
			got := tt.DisposedMemos()
			if tc.apart && len(disposedOf(tt, "is still depended on")) != 1 {
				t.Errorf("the reader left is not reported: %q", got)
			}
			if !tc.apart && len(got) != 0 {
				t.Errorf("a teardown of the memo and its readers is reported: %q", got)
			}
		})
	}
}

// A row of a list plays its Exit as its item goes, its bindings running
// while it leaves, and its cleanups read its memo, and one of the branch
// around the list, as they go: the branch's memo goes first, made after
// the list. Then the branch goes with its rows playing their Exit. None of
// it is reported; a read once all went is.
func TestDisposedMemoReadsDuringExit(t *testing.T) {
	items := NewSignalFunc([]int{1, 2}, nil)
	on, tick := NewSignal(true), NewSignal(0)
	var shared *Memo[int]
	runs, cleaned := 0, 0
	tt := NewTester(func() {
		Column().Children(func() {
			Show(on, func() {
				For(items, func(i int) int { return i }, func(i int) {
					own := NewMemo(func() int { return i * 10 })
					Box().Style(style.Height(20), Animate(linear), style.Exit(style.Opacity(0))).Children(func() {
						Text(func() string { runs++; return fmt.Sprint(i, " ", own.Get(), " ", tick.Get()) })
					})
					OnCleanup(func() {
						cleaned++
						own.Get()
						own.Peek()
						if shared != nil {
							shared.Get()
							shared.Peek()
						}
					})
				})
				shared = NewMemo(func() int { return 7 })
			})
		})
	}, 300, 200)
	defer tt.Close()
	items.Set([]int{1})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the row leaving does not play its Exit")
	}
	before := runs
	tick.Set(1)
	tt.Frame()
	if runs == before {
		t.Fatal("the bindings of the row leaving do not run: the case this test is about")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if cleaned != 1 {
		t.Fatalf("%d rows' cleanups ran once the row left, want 1", cleaned)
	}
	on.Set(false)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the branch's rows do not play their Exit")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if cleaned != 2 {
		t.Fatalf("%d rows' cleanups ran, want 2", cleaned)
	}
	if got := tt.DisposedMemos(); len(got) != 0 {
		t.Fatalf("reads during an Exit or a cleanup are reported: %q", got)
	}
	shared.Peek()
	if got := disposedOf(tt, "Peek at "+thisFile(t)); len(got) != 1 {
		t.Errorf("a read once all went is not reported: %q", tt.DisposedMemos())
	}
}
