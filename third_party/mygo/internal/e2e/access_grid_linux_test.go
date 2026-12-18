//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessGrid reads, as Orca does over AT-SPI, a spreadsheet of 10,000
// rows built only where it shows: a table choosing several rows
// (multiselectable), its rows table rows, the one chosen selected, and its
// cells table cells; a List shown as a grid, a table whose rows say which
// of all they are (posinset, setsize); and a tree grid, a tree table.
// GTK 4 gives elements that are not widgets no AT-SPI Table nor
// Selection, nor the attributes of their places and spans (rowindex,
// colspan and the like), and presents column headers as fillers.
func TestAccessGrid(t *testing.T) {
	var frames atomic.Int32
	files := make([]int, 500)
	for i := range files {
		files[i] = i
	}
	chosen := ui.NewSignal(-1)
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10)).Draw(countFrames(&frames)).Children(func() {
			spreadsheet()
			ui.List(files, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				gridCell(fmt.Sprintf("File %d", i), nil)
			}).Select(chosen).RowLabel(func(i int) string { return fmt.Sprintf("File %d", i) }).
				Role(ui.RoleGrid).Label("Files").Style(style.Height(100))
			ui.Column().Role(platform.RoleTreeGrid).Label("Outline").Children(func() {
				gridRow("src", func(n *platform.AccessNode) { n.Level = 1 }, func() { gridCell("src", nil) })
			})
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Grid", Width: 400, Height: 500, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	find := func(label string, role ...string) (linux.TestAccessNode, bool) { return accessFind(w, label, role...) }
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	eventually(t, "the grid", func() bool {
		n, ok := find("Sheet")
		return ok && n.Role == "table" && n.Is("multiselectable")
	})
	row, _ := find("A4121 C4121")
	if row.Role != "table row" || !row.Is("selectable") || !row.Is("selected") {
		t.Errorf("the row chosen: %+v", row)
	}
	if row, _ := find("A4120 C4120"); !row.Is("selectable") || row.Is("selected") {
		t.Errorf("the row not chosen: %+v", row)
	}
	if c, _ := find("C4121"); c.Role != "table cell" {
		t.Errorf("C4121: %+v", c)
	}
	if c, _ := find("Total"); c.Role != "table cell" {
		t.Errorf("a cell covering two columns: %+v", c)
	}
	if g, _ := find("Files"); g.Role != "table" || g.Is("multiselectable") {
		t.Errorf("the list shown as a grid: %+v", g)
	}
	if r, ok := find("File 1", "table row"); !ok || r.Attributes["posinset"] != "2" || r.Attributes["setsize"] != "500" {
		t.Errorf("a row of the list shown as a grid: %+v", r)
	}
	if g, _ := find("Outline"); g.Role != "tree table" {
		t.Errorf("the tree grid: %+v", g)
	}
}
