//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestFileDialogParent(t *testing.T) {
	toplevel := &window{win: 10, opts: &platform.WindowOptions{}}
	closedToplevel := &window{win: 11, closed: true, opts: &platform.WindowOptions{}}
	x11Panel := &window{win: 12, opts: &platform.WindowOptions{Panel: true}}
	layerPanel := &window{win: 20, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerOverlay := &window{win: 21, layer: true, overlay: true, opts: &platform.WindowOptions{AlwaysOnTop: true, SkipTaskbar: true, Frameless: true}}
	layerWithParent := &window{win: 22, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	layerWithClosedParent := &window{win: 23, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: closedToplevel}}
	closedLayerWithParent := &window{win: 24, layer: true, closed: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	popoverOfToplevel := &window{win: 30, popover: true, opts: &platform.WindowOptions{Parent: toplevel}}
	popoverOfLayer := &window{win: 31, popover: true, opts: &platform.WindowOptions{Parent: layerPanel}}
	popoverOfLayerWithParent := &window{win: 32, popover: true, opts: &platform.WindowOptions{Parent: layerWithParent}}

	cycleA := &window{win: 40, layer: true, opts: &platform.WindowOptions{}}
	cycleB := &window{win: 41, layer: true, opts: &platform.WindowOptions{Parent: cycleA}}
	cycleA.opts.Parent = cycleB

	cases := []struct {
		name     string
		parent   platform.Window
		wantFile ptr
		wantMsg  ptr
	}{
		{"nil", nil, 0, 0},
		{"ordinary toplevel", toplevel, 10, 10},
		{"closed toplevel", closedToplevel, 0, 0},
		{"non-layer panel", x11Panel, 12, 12},
		{"standalone layer panel", layerPanel, 0, 20},
		{"layer overlay", layerOverlay, 0, 21},
		{"layer panel with ordinary parent", layerWithParent, 10, 22},
		{"layer panel with closed parent", layerWithClosedParent, 0, 23},
		{"closed layer panel with parent", closedLayerWithParent, 0, 0},
		{"popover of ordinary toplevel", popoverOfToplevel, 10, 0},
		{"popover of standalone layer panel", popoverOfLayer, 0, 0},
		{"popover of layer panel with ordinary parent", popoverOfLayerWithParent, 10, 0},
		{"parent cycle", cycleA, 0, 40},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileDialogParent(tc.parent); got != tc.wantFile {
				t.Errorf("fileDialogParent = %d, want %d", got, tc.wantFile)
			}
			if got := parentWindow(tc.parent); got != tc.wantMsg {
				t.Errorf("parentWindow = %d, want %d", got, tc.wantMsg)
			}
		})
	}
}

func TestShowFileDialogsParent(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	loadDialogs()

	origNew := gtkFileDialogNew
	origTitle := gtkFileDialogSetTitle
	origOpen := gtkFileDialogOpen
	origOpenFin := gtkFileDialogOpenFinish
	origOpenMulti := gtkFileDialogOpenMultiple
	origOpenMultiFin := gtkFileDialogOpenMultipleFinish
	origFolder := gtkFileDialogSelectFolder
	origFolderFin := gtkFileDialogSelectFolderFinish
	origFolders := gtkFileDialogSelectFolders
	origFoldersFin := gtkFileDialogSelectFoldersFin
	origSave := gtkFileDialogSave
	origSaveFin := gtkFileDialogSaveFinish
	origCancelNew := gCancellableNew
	origUnref := gObjectUnref
	t.Cleanup(func() {
		gtkFileDialogNew = origNew
		gtkFileDialogSetTitle = origTitle
		gtkFileDialogOpen = origOpen
		gtkFileDialogOpenFinish = origOpenFin
		gtkFileDialogOpenMultiple = origOpenMulti
		gtkFileDialogOpenMultipleFinish = origOpenMultiFin
		gtkFileDialogSelectFolder = origFolder
		gtkFileDialogSelectFolderFinish = origFolderFin
		gtkFileDialogSelectFolders = origFolders
		gtkFileDialogSelectFoldersFin = origFoldersFin
		gtkFileDialogSave = origSave
		gtkFileDialogSaveFinish = origSaveFin
		gCancellableNew = origCancelNew
		gObjectUnref = origUnref
	})

	var gotParent ptr
	complete := func(d, parent, _, _, data ptr) {
		gotParent = parent
		pending.take(data)(d, 0)
	}
	gtkFileDialogNew = func() ptr { return 100 }
	gtkFileDialogSetTitle = func(ptr, *byte) {}
	gtkFileDialogOpen = complete
	gtkFileDialogOpenFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogOpenMultiple = complete
	gtkFileDialogOpenMultipleFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSelectFolder = complete
	gtkFileDialogSelectFolderFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSelectFolders = complete
	gtkFileDialogSelectFoldersFin = func(ptr, ptr, *ptr) ptr { return 0 }
	gtkFileDialogSave = complete
	gtkFileDialogSaveFinish = func(ptr, ptr, *ptr) ptr { return 0 }
	gCancellableNew = func() ptr { return 200 }
	gObjectUnref = func(ptr) {}

	d := dialogs{b: New()}
	toplevel := &window{win: 10, opts: &platform.WindowOptions{}}
	layerPanel := &window{win: 20, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerWithParent := &window{win: 22, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}

	parents := []struct {
		name   string
		parent platform.Window
		want   ptr
	}{
		{"layer panel", layerPanel, 0},
		{"layer panel with toplevel parent", layerWithParent, 10},
		{"ordinary toplevel", toplevel, 10},
		{"nil", nil, 0},
	}

	for _, tc := range parents {
		for _, openOpts := range []struct {
			name string
			opts platform.OpenDialogOptions
		}{
			{"open", platform.OpenDialogOptions{OpenFiles: true}},
			{"open multiple", platform.OpenDialogOptions{OpenFiles: true, Multiple: true}},
			{"select folder", platform.OpenDialogOptions{OpenDirectories: true}},
			{"select folders", platform.OpenDialogOptions{OpenDirectories: true, Multiple: true}},
		} {
			gotParent = 999
			called := false
			d.ShowOpenDialog(tc.parent, &openOpts.opts, func(paths []string, err error) {
				called = true
				if err != nil {
					t.Errorf("%s/%s: unexpected err %v", tc.name, openOpts.name, err)
				}
			})
			if !called {
				t.Fatalf("%s/%s: callback not invoked", tc.name, openOpts.name)
			}
			if gotParent != tc.want {
				t.Errorf("%s/%s: parent = %d, want %d", tc.name, openOpts.name, gotParent, tc.want)
			}
		}

		gotParent = 999
		called := false
		d.ShowSaveDialog(tc.parent, &platform.SaveDialogOptions{}, func(path string, err error) {
			called = true
			if err != nil {
				t.Errorf("%s/save: unexpected err %v", tc.name, err)
			}
		})
		if !called {
			t.Fatalf("%s/save: callback not invoked", tc.name)
		}
		if gotParent != tc.want {
			t.Errorf("%s/save: parent = %d, want %d", tc.name, gotParent, tc.want)
		}
	}
}

func TestPrintExportableParent(t *testing.T) {
	origNew := webkitPrintOperationNew
	origRun := webkitPrintOperationRunDialog
	origUnref := gObjectUnref
	t.Cleanup(func() {
		webkitPrintOperationNew = origNew
		webkitPrintOperationRunDialog = origRun
		gObjectUnref = origUnref
	})

	var gotParent ptr
	webkitPrintOperationNew = func(ptr) ptr { return 300 }
	webkitPrintOperationRunDialog = func(_, parent ptr) int32 {
		gotParent = parent
		return 0
	}
	gObjectUnref = func(ptr) {}

	toplevel := &window{win: 10, web: 1, opts: &platform.WindowOptions{}}
	layerPanel := &window{win: 20, web: 2, layer: true, opts: &platform.WindowOptions{Panel: true}}
	layerWithParent := &window{win: 22, web: 3, layer: true, opts: &platform.WindowOptions{Panel: true, Parent: toplevel}}
	popoverOfLayer := &window{win: 31, web: 4, popover: true, opts: &platform.WindowOptions{Parent: layerPanel}}

	for _, tc := range []struct {
		name string
		w    *window
		want ptr
	}{
		{"ordinary toplevel", toplevel, 10},
		{"standalone layer panel", layerPanel, 0},
		{"layer panel with ordinary parent", layerWithParent, 10},
		{"popover of standalone layer panel", popoverOfLayer, 0},
	} {
		gotParent = 999
		tc.w.Print()
		if gotParent != tc.want {
			t.Errorf("%s: Print parent = %d, want %d", tc.name, gotParent, tc.want)
		}
	}
}
