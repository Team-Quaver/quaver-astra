package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// A slider that moves, as a song's seek bar does all the time it plays,
// says another value and lays nothing out anew: the host hears which, as
// VoiceOver starts over when told that the layout changed (#4577).
func TestAnElementsNewValueIsNoNewLayout(t *testing.T) {
	b, h := startBackend(t)
	w, _ := surfaceWindow(t, b, h)
	tree := func(change func(t *platform.AccessTree)) *platform.AccessTree {
		at := &platform.AccessTree{Nodes: []platform.AccessNode{
			{ID: 1, Parent: -1, Role: platform.RoleSlider, Label: "Position", Bounds: platform.RectF{W: 200, H: 20}, Max: 100},
			{ID: 2, Parent: -1, Role: platform.RoleButton, Label: "Play", Bounds: platform.RectF{Y: 40, W: 80, H: 30}},
		}}
		change(at)
		return at
	}
	onMain(b, func() {
		w.s.accessOn = true
		for _, change := range []func(t *platform.AccessTree){
			func(t *platform.AccessTree) {},                                                  // the first tree
			func(t *platform.AccessTree) { t.Nodes[0].Now = 50 },                             // a value
			func(t *platform.AccessTree) { t.Nodes[0].Now = 50 },                             // nothing
			func(t *platform.AccessTree) { t.Nodes[0].Now = 51; t.Nodes[1].Label = "Pause" }, // a value and a name
			func(t *platform.AccessTree) { t.Nodes[0].Now = 52; t.Nodes[1].Bounds.Y = 60 },   // an element moved
			func(t *platform.AccessTree) { t.Nodes[0].Now = 52; t.Nodes[1].Bounds.Y = 60; t.Focus = 2 },
			func(t *platform.AccessTree) { t.Nodes, t.Focus = t.Nodes[:1], 0 }, // one went
		} {
			w.s.UpdateAccessibility(tree(change))
		}
	})
	settle(h)
	h.mu.Lock()
	defer h.mu.Unlock()
	var got []bool
	for i, op := range h.calls {
		if op == wire.CallAccessibilityChanged {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			r.Int() // the window
			r.Int() // the focus
			got = append(got, r.Bool())
		}
	}
	if want := []bool{true, false, false, true, true, true}; !slices.Equal(got, want) {
		t.Errorf("the layout changed: %v, want %v", got, want)
	}
}
