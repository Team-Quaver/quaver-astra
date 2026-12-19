package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// TestAccessPaced: in a window on screen, what changes while the user
// does nothing, as a number counting every frame, is told assistive
// technology at most every accessPace, the last change once the time
// comes even with no frame after it; what the user does is told at once.
func TestAccessPaced(t *testing.T) {
	n := NewSignal(0)
	tt := NewTester(func() {
		Column().Children(func() {
			Textf("count %d", n)
			Button("Reset").OnClick(func() { n.Set(-1) })
		})
	}, 400, 300)
	tt.e.accessPace = accessPace
	tt.e.accessLater = func(d time.Duration, fn func()) { tt.e.schedule(d, fn) }
	tt.UseScreenReader()
	tt.Frame()
	told := func(want string) bool {
		return slices.ContainsFunc(tt.h.access.Nodes, func(node platform.AccessNode) bool { return node.Label == want })
	}
	if !told("count 0") {
		t.Fatal("the first tree is not told at once")
	}

	// Frames within accessPace of the tree told tell none.
	for i := 1; i <= 3; i++ {
		n.Set(i)
		tt.Frame()
	}
	if !told("count 0") || told("count 3") {
		t.Fatal("a change the user did not make was told within accessPace of the last")
	}
	// The last is told once the time comes, with no frame of the view's.
	tt.Advance(accessPace)
	if !told("count 3") {
		t.Fatal("the last change was never told")
	}

	// What the user does is told at once.
	if err := tt.Click("Reset"); err != nil {
		t.Fatal(err)
	}
	if !told("count -1") {
		t.Fatal("a click's change waited")
	}

	// A Tester's window tells each frame's tree.
	tt.e.accessPace = 0
	n.Set(7)
	tt.Frame()
	if !told("count 7") {
		t.Fatal("a window that tells each frame waited")
	}
}
