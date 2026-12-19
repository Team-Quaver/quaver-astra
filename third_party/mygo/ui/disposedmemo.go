package ui

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"github.com/egoist/mygo/internal/reactive"
)

// A memo belongs to the component that made it, and goes with it: kept
// past it, on a model or an object several views share, it keeps its last
// value and its readers never hear of a change again. The graph reports
// it (reactive.DisposedRead, reactive.DisposedDepended), which a Tester
// lists (DisposedMemos) and the inspector shows in its Issues.

// disposedReadText describes a read of a disposed memo at at, by Get or
// Peek.
func disposedReadText(memo reactive.Node, peek bool, at string) string {
	how := "Get"
	if peek {
		how = "Peek"
	}
	made, _ := funcSite(reactive.NodeFunc(memo))
	return fmt.Sprintf("%s at %s of a memo disposed with its owner, made at %s", how, at, made)
}

// disposedDependedText describes dep, a memo or effect, depending still
// on a memo disposed with its owner.
func disposedDependedText(memo, dep reactive.Node) string {
	by := "an effect or binding"
	if reactive.IsMemo(dep) {
		by = "a memo"
	}
	if at, app := funcSite(reactive.NodeFunc(dep)); app {
		by += " at " + at
	}
	made, _ := funcSite(reactive.NodeFunc(memo))
	return fmt.Sprintf("a memo made at %s, disposed with its owner, is still depended on by %s", made, by)
}

// funcSite returns where the function f is written, file:line, and
// whether it is the app's rather than one of package ui's, as a binding
// wrapping the app's function, which tells little.
func funcSite(f any) (at string, app bool) {
	v := reflect.ValueOf(f)
	if v.Kind() != reflect.Func || v.IsNil() {
		return "an unknown place", false
	}
	fn := runtime.FuncForPC(v.Pointer())
	if fn == nil {
		return "an unknown place", false
	}
	file, line := fn.FileLine(fn.Entry())
	return fmt.Sprintf("%s:%d", file, line), appFunc(fn.Name(), file)
}

// appFunc reports whether the function name, written in file, is the
// app's rather than internal/reactive's or package ui's (but in its
// tests), as untrackedAt tells.
func appFunc(name, file string) bool {
	return !strings.Contains(name, "internal/reactive.") && (!strings.Contains(name, "mygo/ui.") || strings.HasSuffix(file, "_test.go"))
}

// disposedMemos are the reports of disposed memos while Testers ran,
// each once since the last Tester was made (disposedSeen, by its index).
var (
	disposedMemos []string
	disposedSeen  map[string]int
	disposedFrom  int
)

// noteDisposed notes s for the Testers, once since the last was made.
func noteDisposed(s string) {
	if i, ok := disposedSeen[s]; ok && i >= disposedFrom {
		return
	}
	if disposedSeen == nil {
		disposedSeen = map[string]int{}
	}
	disposedSeen[s] = len(disposedMemos)
	disposedMemos = append(disposedMemos, s)
}

// reportDisposedRead notes a read of a disposed memo, where the app read
// it.
func reportDisposedRead(memo reactive.Node, peek bool) {
	if at := untrackedAt(); at != "" {
		noteDisposed(disposedReadText(memo, peek, at))
	}
}

// reportDisposedDepended notes a memo disposed with its owner that dep
// still depends on.
func reportDisposedDepended(memo, dep reactive.Node) {
	noteDisposed(disposedDependedText(memo, dep))
}

// DisposedMemos returns the memos used after the component that made
// them went, since the Tester was made: each read of one (by Get or
// Peek, with where it was read and where the memo was made), and each
// memo, effect or binding that still depends on one once the teardown
// that disposed it ended, each once. A disposed memo keeps its last value
// and its readers never hear of a change again: it was kept past its
// component, on a model or an object that several views share. Derive
// the value in each view that shows it, or keep it in signals of the
// model (see "Signals and memos" in the views guide). Builds with
// mygo_noinspector return nil.
func (t *Tester) DisposedMemos() []string {
	if !reactive.DisposedMemoDiagnostics {
		return nil
	}
	return disposedMemos[t.disposedFrom:]
}
