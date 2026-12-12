package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/reactive"
)

// A window mounted while a binding runs, as one whose first frame comes
// while a binding waits on the main thread (mygo's offMain runs the
// event loop), is not that binding's: the binding running again keeps
// the window's bindings (#3239).
func TestWindowMountedInBindingOwnsItself(t *testing.T) {
	again := reactive.NewSignal(0)
	label := reactive.NewSignal("first")
	var tt *Tester
	root := reactive.NewRoot()
	defer root.Dispose()
	root.Run(func() {
		reactive.NewEffect(func() {
			again.Get()
			if tt == nil {
				tt = NewTester(func() {
					Text(func() string { return label.Get() })
				}, 200, 100)
			}
		})
	})
	if tt == nil {
		t.Fatal("the window did not mount")
	}
	if _, ok := tt.Find("first"); !ok {
		t.Fatal("first label not shown")
	}
	again.Set(1)
	label.Set("second")
	tt.Frame()
	if _, ok := tt.Find("second"); !ok {
		t.Fatal("the window's binding went with the binding it mounted in")
	}
}
