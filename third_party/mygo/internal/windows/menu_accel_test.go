//go:build windows && (amd64 || arm64)

package windows

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
)

type menuClickRecorder struct {
	platform.WindowHandler
	clicked []int
}

func (r *menuClickRecorder) MenuItemClicked(id int) {
	r.clicked = append(r.clicked, id)
}

func testMenuWindow(t *testing.T, m *platform.Menu) (*Backend, *window, *menuClickRecorder) {
	t.Helper()
	rec := &menuClickRecorder{}
	b := &Backend{
		menus:   newMenuTable(),
		windows: map[uintptr]*window{},
		appMenu: m,
	}
	w := &window{
		b:      b,
		h:      rec,
		menu:   m,
		owner:  b.menus.newOwner(),
		accels: map[accelKey]uint16{},
	}
	w.hmenu = b.buildMenu(m, true, w.owner, w.accels, 96)
	b.windows[1] = w
	t.Cleanup(func() {
		b.menus.drop(w.owner)
		if w.hmenu != 0 {
			procDestroyMenu.Call(w.hmenu)
			w.hmenu = 0
		}
	})
	return b, w, rec
}

func TestPageAcceleratorIgnoresDisabledMenuItems(t *testing.T) {
	t.Run("initially disabled item is ignored by pageAccelerator and menuCommand", func(t *testing.T) {
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "File", Visible: true, Enabled: true,
					Submenu: &platform.Menu{
						Items: []*platform.MenuItem{
							{ID: 10, Label: "Delete", Accelerator: "CmdOrCtrl+D", Visible: true, Enabled: false},
							{ID: 11, Label: "New", Accelerator: "CmdOrCtrl+N", Visible: true, Enabled: true},
						},
					},
				},
			},
		}
		b, w, rec := testMenuWindow(t, m)

		keyD := accelKey{vk: 'D', mods: accelerator.Ctrl}
		if cmd, ok := w.pageAccelerator(keyD); ok {
			t.Fatalf("pageAccelerator(Ctrl+D) handled disabled item (cmd=%d), want false", cmd)
		}
		if cmd, ok := w.accels[keyD]; ok {
			b.menuCommand(cmd, w)
			if len(rec.clicked) != 0 {
				t.Fatalf("menuCommand ran disabled item: clicked=%v", rec.clicked)
			}
		}

		// Enabled item still activates normally.
		keyN := accelKey{vk: 'N', mods: accelerator.Ctrl}
		cmdN, ok := w.pageAccelerator(keyN)
		if !ok {
			t.Fatal("pageAccelerator(Ctrl+N) did not match enabled item")
		}
		b.menuCommand(cmdN, w)
		if !slices.Equal(rec.clicked, []int{11}) {
			t.Fatalf("clicked = %v, want [11]", rec.clicked)
		}
	})

	t.Run("SetEnabled false then true via UpdateMenuItem toggles pageAccelerator", func(t *testing.T) {
		save := &platform.MenuItem{ID: 20, Label: "Save", Role: "save", Accelerator: "CmdOrCtrl+S", Visible: true, Enabled: true}
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "File", Visible: true, Enabled: true,
					Submenu: &platform.Menu{Items: []*platform.MenuItem{save}},
				},
			},
		}
		b, w, rec := testMenuWindow(t, m)
		keyS := accelKey{vk: 'S', mods: accelerator.Ctrl}

		if _, ok := w.pageAccelerator(keyS); !ok {
			t.Fatal("setup: expected Ctrl+S to be active while enabled")
		}

		// Disable Save (e.g., switching to a non-document window).
		disabled := *save
		disabled.Enabled = false
		b.UpdateMenuItem(&disabled)

		if cmd, ok := w.pageAccelerator(keyS); ok {
			t.Fatalf("pageAccelerator(Ctrl+S) still matched after UpdateMenuItem(Enabled=false) (cmd=%d)", cmd)
		}
		if cmd, ok := w.accels[keyS]; ok {
			b.menuCommand(cmd, w)
			if len(rec.clicked) != 0 {
				t.Fatalf("menuCommand ran item disabled via UpdateMenuItem: clicked=%v", rec.clicked)
			}
		}

		// Re-enable Save: shortcut works again.
		reenabled := *save
		reenabled.Enabled = true
		b.UpdateMenuItem(&reenabled)

		cmd, ok := w.pageAccelerator(keyS)
		if !ok {
			t.Fatal("pageAccelerator(Ctrl+S) did not re-enable after UpdateMenuItem(Enabled=true)")
		}
		b.menuCommand(cmd, w)
		if !slices.Equal(rec.clicked, []int{20}) {
			t.Fatalf("clicked after re-enable = %v, want [20]", rec.clicked)
		}
	})

	t.Run("item inside a disabled submenu does not register an active accelerator", func(t *testing.T) {
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "Tools", Visible: true, Enabled: false,
					Submenu: &platform.Menu{
						Items: []*platform.MenuItem{
							{ID: 30, Label: "Inspect", Accelerator: "CmdOrCtrl+Shift+I", Visible: true, Enabled: true},
						},
					},
				},
			},
		}
		_, w, _ := testMenuWindow(t, m)
		keyI := accelKey{vk: 'I', mods: accelerator.Ctrl | accelerator.Shift}
		if cmd, ok := w.pageAccelerator(keyI); ok {
			t.Fatalf("pageAccelerator matched item inside disabled submenu (cmd=%d)", cmd)
		}
	})

	t.Run("enabled standard edit keys still pass through to WebView2 page", func(t *testing.T) {
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "Edit", Visible: true, Enabled: true,
					Submenu: &platform.Menu{
						Items: []*platform.MenuItem{
							{ID: 40, Label: "Copy", Role: "copy", Accelerator: "CmdOrCtrl+C", Visible: true, Enabled: true},
							{ID: 41, Label: "Copy Alternate", Role: "copy", Accelerator: "CmdOrCtrl+Shift+C", Visible: true, Enabled: false},
						},
					},
				},
			},
		}
		_, w, _ := testMenuWindow(t, m)

		if _, ok := w.pageAccelerator(accelKey{vk: 'C', mods: accelerator.Ctrl}); ok {
			t.Fatal("standard Ctrl+C edit role should pass through to WebView2 page")
		}
		if _, ok := w.pageAccelerator(accelKey{vk: 'C', mods: accelerator.Ctrl | accelerator.Shift}); ok {
			t.Fatal("disabled non-pageEditKey edit role should not activate")
		}
	})
}
