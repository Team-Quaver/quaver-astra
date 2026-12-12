package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Taking a subtree out runs the cleanups of what is in it, as a row
// leaving with its Exit; though one takes out an element around it,
// what comes after that element is still taken out.
func TestRetireAfterCleanupRemoves(t *testing.T) {
	items := NewSignalFunc([]int{1}, func(a, b []int) bool { return false })
	var p, a, b Element
	tt := NewTester(func() {
		p = Column().Children(func() {
			a = Box().Children(func() {
				For(items, self, func(int) {
					OnCleanup(func() { a.Remove() })
					Text("a").Style(Animate(&Transition{Animation: Animation{Duration: time.Hour}}), style.Exit(style.Opacity(0)))
				})
			})
			b = Box()
		})
	}, 200, 100)
	items.Set(nil)
	tt.Frame()
	if !a.Valid() {
		t.Fatal("the row left at once")
	}
	handle(func() { p.Remove() })
	tt.Frame()
	if b.Valid() {
		t.Errorf("the element after the one a cleanup removed was left in the window")
	}
}
