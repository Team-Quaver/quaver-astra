package ui

import "testing"

// Handle widens the band the divider is dragged by: a press 8 DIPs from
// it drags it with a handle of 20, and not with the default 6, and
// assistive technology reads the divider where its handle is. The panes
// keep their room, side by side and one above the other.
func TestSplitHandle(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		mk := Split
		if vertical {
			mk = SplitVertical
		}
		drag := func(handle float32) (moved bool, bounds Rect, first Rect) {
			size := NewSignal[float32](100)
			tt := splitLimitsTester(300, 300, mk, size, func(sp *SplitElement) {
				if handle > 0 {
					sp.Handle(handle)
				}
			})
			first, _ = panes(tt)
			from, to := Point{X: 108, Y: 150}, Point{X: 158, Y: 150}
			if vertical {
				from, to = Point{X: 150, Y: 108}, Point{X: 150, Y: 158}
			}
			tt.Drag(from, to)
			tt.Frame()
			h, _ := tt.AccessByRole(RoleSplitter, "Divider")
			return size.Peek() != 100, h.Bounds, first
		}
		if moved, _, _ := drag(0); moved {
			t.Errorf("vertical %v: a press 8 DIPs off moved the divider with the default handle", vertical)
		}
		moved, b, first := drag(20)
		_, _, plain := drag(0)
		if !moved {
			t.Errorf("vertical %v: a press 8 DIPs off didn't move the divider with a handle of 20", vertical)
		}
		if first != plain {
			t.Errorf("vertical %v: the first pane is %v with the handle, %v without", vertical, first, plain)
		}
		if thick := b.W; vertical && b.H != 20 || !vertical && thick != 20 {
			t.Errorf("vertical %v: assistive technology reads the divider at %v, want 20 thick", vertical, b)
		}
	}
}
