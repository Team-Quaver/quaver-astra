package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestTableResizePressLocksWidthsTogether(t *testing.T) {
	for name, rtl := range map[string]bool{"Table": false, "OutlineRTL": true} {
		t.Run(name, func(t *testing.T) {
			cols := []TableColumn{
				{Title: "Name", MinWidth: 68},
				{Title: "Fixed", Width: 80, Fixed: true},
				{Title: "Kind", MaxWidth: 110},
				{Title: "Size", Width: 90},
				{Title: "Remaining"},
			}
			layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
			var core *tableCore
			tt := NewTester(func() {
				pane := Column().Style(style.Width(style.Fill), style.Height(style.Fill))
				if rtl {
					pane.Direction(RightToLeft)
				}
				pane.Children(func() {
					cell := func(int, int) { Text("Cell") }
					if rtl {
						o := OutlineTable([]int{1}, self, func(int) []int { return nil }, cols, cell)
						o.table.Columns(layout)
						core = o.table.t
					} else {
						core = Table([]int{1}, self, cols, cell).Columns(layout).t
					}
				})
			}, 500, 240)

			box := head(t, tt, "Size")
			p, dx := Point{box.X + box.W - 2, box.Center().Y}, float32(15)
			if rtl {
				p.X, dx = box.X+2, -dx
			}
			g := core.geom(core.head.rowW)
			widths := map[string]float32{
				"Name": clampWidth(&cols[0], g.w[core.pos[0]]),
				"Kind": clampWidth(&cols[2], g.w[core.pos[2]]),
			}
			locked := TableLayout{Widths: widths}
			press := func() {
				t.Helper()
				ver := core.ver
				tt.PressButton(p, 0, 1)
				if !core.resize.on || core.ver != ver+1 || !core.lay.Equal(locked) || !layout.Peek().Equal(TableLayout{}) {
					t.Fatalf("press: live=%+v, saved=%+v, resize=%v, layout updates=%d", core.lay, layout.Peek(), core.resize.on, core.ver-ver)
				}
			}
			restored := func() {
				t.Helper()
				if core.resize.on || !core.lay.Equal(TableLayout{}) || !layout.Peek().Equal(TableLayout{}) || head(t, tt, "Size") != box {
					t.Fatalf("gesture changed the original layout: live=%+v, saved=%+v", core.lay, layout.Peek())
				}
			}

			press()
			tt.ReleaseButton(p, 0)
			restored()
			press()
			tt.SetFocused(false) // PointerCancel, without moving.
			restored()
			tt.SetFocused(true)

			press()
			end := Point{p.X + dx, p.Y}
			tt.MoveTo(end)
			tt.ReleaseButton(end, 0)
			widths["Size"] = 105
			if !layout.Peek().Equal(TableLayout{Widths: widths}) || head(t, tt, "Size").W != 105 {
				t.Fatalf("drag saved %+v, want widths %v", layout.Peek(), widths)
			}
		})
	}
}
