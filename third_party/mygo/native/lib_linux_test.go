//go:build linux && !android

package native

import (
	"testing"

	"github.com/egoist/mygo/internal/nativehost"
)

// Swift takes the thread that loads it for the main actor's on Linux: its
// modules load on the main thread there, once, and others where they are
// called.
func TestLoadSwiftOnMain(t *testing.T) {
	old := nativehost.OnUI
	defer func() { nativehost.OnUI = old }()
	for _, tt := range []struct {
		langs []string
		want  int
	}{
		{[]string{"swift"}, 1},
		{[]string{"swift", "kotlin"}, 1},
		{[]string{"swift", "rust"}, 0}, // Linux runs its Rust
		{[]string{"zig"}, 0},
	} {
		onMain := 0
		nativehost.OnUI = func(fn func()) { onMain++; fn() }
		m := &Module{Name: "Absent", Symbol: "absent", Langs: tt.langs}
		for range 2 {
			if _, err := m.load(); err == nil {
				t.Fatalf("%v: loaded a module that has no library", tt.langs)
			}
		}
		if onMain != tt.want {
			t.Errorf("%v: %d loads on the main thread, want %d", tt.langs, onMain, tt.want)
		}
	}
}

// The main thread loads a module that another goroutine is loading, which
// waits for the main thread to load one it uses.
func TestLoadSwiftDepOnMain(t *testing.T) {
	old := nativehost.OnUI
	defer func() { nativehost.OnUI = old }()
	Register(&Module{Name: "AbsentDep", Symbol: "absentdep", Langs: []string{"swift"}}, nil)
	m := &Module{Name: "Absent", Symbol: "absent", Langs: []string{"swift"}, Deps: []string{"AbsentDep"}}
	calls := 0
	nativehost.OnUI = func(fn func()) {
		calls++
		if calls != 2 {
			fn() // where it is, as before App.Run, and on the main thread
			return
		}
		main := make(chan struct{})
		go func() {
			defer close(main)
			m.load()
			fn()
		}()
		<-main
	}
	if _, err := m.load(); err == nil {
		t.Fatal("loaded a module that has no library")
	}
	if calls < 3 {
		t.Fatalf("%d calls on the main thread: it never loaded the module too", calls)
	}
}
