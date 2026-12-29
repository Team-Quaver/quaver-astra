package editor

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A context menu given to a diff viewer replaces its sides' own, as one
// given to an editor does; without one, theirs opens.
func TestDiffViewContextMenu(t *testing.T) {
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		for _, own := range []bool{true, false} {
			d := &DiffState{Layout: layout, Old: NewBuffer("a b\n"), New: NewBuffer("a c\n")}
			tt := newTester(func() {
				v := DiffView(d).Style(fillStyle)
				if own {
					v.ContextMenu(func(m *ui.Menu) { m.Item("Mine") })
				}
			}, 390, 600)
			tt.Frame()
			check := func(how string) {
				t.Helper()
				menu := tt.Menu()
				if own && !slices.Equal(menu, []string{"Mine"}) || !own && !slices.Contains(menu, "Select All") {
					t.Errorf("layout %v, %s, with the app's menu %v: %q", layout, how, own, menu)
				}
				tt.CloseMenu()
			}
			for _, x := range []float32{150, 350} {
				tt.RightClickAt(ui.Point{X: x, Y: 10})
				check("a right click")
				tt.ClickAt(x, 10)
				tt.Key(ui.Shift, ui.KeyF10)
				check("the menu key")
			}
		}
	}
}
