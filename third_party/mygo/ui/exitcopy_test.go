package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An element that goes with an Exit as another is made in its place
// leaves as it showed, with the elements inside it, and the element in its
// place shows its own (#1974, #2691); once it went, its nodes are free
// again and the tree holds the element in its place alone.
func TestExitCopyKeepsWhatTheElementShowed(t *testing.T) {
	for _, nested := range []bool{false, true} {
		first := NewSignal(true)
		leaving := style.Of(Animate(linear), style.Exit(style.Opacity(0)))
		tt := NewTester(func() {
			Column().Children(func() {
				Show(first, func() {
					if nested {
						Row().Label("before").Style(leaving).Children(func() { Text("before") })
					} else {
						Text("before").Style(leaving)
					}
				}, func() {
					if nested {
						Row().Label("after").Children(func() { Text("after") })
					} else {
						Text("after")
					}
				})
			})
		}, 200, 100)
		free := len(tt.e.free)
		used := len(tt.e.nodes) - free
		first.Set(false)
		tt.Frame()
		if !tt.Animating() {
			t.Fatalf("nested %v: the element went at once", nested)
		}
		shown := paintedTexts(tt)
		if len(shown) != 2 || !contains(shown, "before") || !contains(shown, "after") {
			t.Fatalf("nested %v: painted %q while the element leaves, want before and after", nested, shown)
		}
		for range 20 {
			tt.Frame()
		}
		if tt.Animating() {
			t.Fatalf("nested %v: still leaving", nested)
		}
		if got := paintedTexts(tt); len(got) != 1 || got[0] != "after" {
			t.Fatalf("nested %v: painted %q once the element went", nested, got)
		}
		if now := len(tt.e.nodes) - len(tt.e.free); now != used {
			t.Fatalf("nested %v: %d nodes in use once the element went, %d before", nested, now, used)
		}
	}
}

// paintedTexts returns the texts in the tree, those leaving too.
func paintedTexts(tt *Tester) []string {
	var out []string
	e := tt.e
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.kind == kindText {
			out = append(out, e.texts[id])
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(e.root)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
