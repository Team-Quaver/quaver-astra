//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
)

func testMenuStrings(h uintptr) []string {
	n, _, _ := procGetMenuItemCount.Call(h)
	count := int(int32(n))
	out := make([]string, 0, max(count, 0))
	for i := range count {
		buf := make([]uint16, 256)
		procGetMenuStringW.Call(h, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), mfByPosition)
		out = append(out, string(utf16Decode(buf)))
	}
	return out
}

func newUpdateMenuTestWindow(t *testing.T, m *platform.Menu) (*Backend, *window) {
	t.Helper()
	b := &Backend{
		menus:   newMenuTable(),
		windows: map[uintptr]*window{},
		appMenu: m,
	}
	w := &window{
		b:      b,
		opts:   &platform.WindowOptions{},
		accels: map[accelKey]uint16{},
	}
	w.installMenu(m)
	b.windows[1] = w
	t.Cleanup(func() {
		b.menus.drop(w.owner)
		if w.hmenu != 0 {
			procDestroyMenu.Call(w.hmenu)
			w.hmenu = 0
		}
	})
	return b, w
}

func TestUpdateMenuItemOpenWindow(t *testing.T) {
	t.Run("SetVisible hides visible item and shows initially hidden item", func(t *testing.T) {
		run := &platform.MenuItem{ID: 10, Label: "Run", Accelerator: "CmdOrCtrl+R", Visible: true, Enabled: true}
		dbg := &platform.MenuItem{ID: 11, Label: "Debug", Accelerator: "CmdOrCtrl+Shift+D", Visible: false, Enabled: true}
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "Build", Visible: true, Enabled: true,
					Submenu: &platform.Menu{Items: []*platform.MenuItem{run, dbg}},
				},
			},
		}
		b, w := newUpdateMenuTestWindow(t, m)

		keyR := accelKey{vk: 'R', mods: accelerator.Ctrl}
		keyD := accelKey{vk: 'D', mods: accelerator.Ctrl | accelerator.Shift}
		if _, ok := w.accels[keyR]; !ok {
			t.Fatal("setup: Ctrl+R not registered")
		}
		if _, ok := w.accels[keyD]; ok {
			t.Fatal("setup: hidden Ctrl+Shift+D should not be registered")
		}

		// Hide Run.
		hideRun := *run
		hideRun.Visible = false
		b.UpdateMenuItem(&hideRun)

		sub, _, _ := procGetSubMenu.Call(w.hmenu, 0)
		if got := testMenuStrings(sub); len(got) != 0 {
			t.Fatalf("after hiding Run: submenu items = %q, want empty", got)
		}
		if _, ok := w.accels[keyR]; ok {
			t.Fatal("after hiding Run: Ctrl+R is still bound in w.accels")
		}

		// Show initially hidden Debug.
		showDbg := *dbg
		showDbg.Visible = true
		b.UpdateMenuItem(&showDbg)

		sub, _, _ = procGetSubMenu.Call(w.hmenu, 0)
		if got := testMenuStrings(sub); len(got) != 1 || got[0] != "Debug\tCtrl+Shift+D" {
			t.Fatalf("after showing Debug: submenu items = %q, want [Debug\\tCtrl+Shift+D]", got)
		}
		cmdD, ok := w.accels[keyD]
		if !ok || b.menus.entries[cmdD] == nil || b.menus.entries[cmdD].uid != 11 {
			t.Fatalf("after showing Debug: Ctrl+Shift+D not bound to uid 11 (ok=%v cmd=%d)", ok, cmdD)
		}
	})

	t.Run("SetAccelerator updates HMENU text, owner-drawn look, and w.accels", func(t *testing.T) {
		run := &platform.MenuItem{ID: 20, Label: "Run", Accelerator: "CmdOrCtrl+R", Visible: true, Enabled: true}
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "Build", Visible: true, Enabled: true,
					Submenu: &platform.Menu{Items: []*platform.MenuItem{run}},
				},
			},
		}
		b, w := newUpdateMenuTestWindow(t, m)

		keyR := accelKey{vk: 'R', mods: accelerator.Ctrl}
		keyK := accelKey{vk: 'K', mods: accelerator.Ctrl}

		// Change Ctrl+R -> Ctrl+K.
		rebound := *run
		rebound.Accelerator = "CmdOrCtrl+K"
		b.UpdateMenuItem(&rebound)

		if _, ok := w.accels[keyR]; ok {
			t.Fatal("old accelerator Ctrl+R remained in w.accels after SetAccelerator")
		}
		cmdK, ok := w.accels[keyK]
		if !ok {
			t.Fatal("new accelerator Ctrl+K not added to w.accels after SetAccelerator")
		}
		e := b.menus.entries[cmdK]
		if e == nil || e.uid != 20 || e.accel != "Ctrl+K" {
			t.Fatalf("entry after SetAccelerator = %+v, want uid=20 accel=Ctrl+K", e)
		}
		if e.look != nil && e.look.accel != "Ctrl+K" {
			t.Fatalf("owner-drawn look.accel = %q, want Ctrl+K", e.look.accel)
		}
		sub, _, _ := procGetSubMenu.Call(w.hmenu, 0)
		if got := testMenuStrings(sub); len(got) != 1 || got[0] != "Run\tCtrl+K" {
			t.Fatalf("submenu items after SetAccelerator = %q, want [Run\\tCtrl+K]", got)
		}

		// Clear accelerator -> "".
		cleared := *run
		cleared.Accelerator = ""
		b.UpdateMenuItem(&cleared)

		if _, ok := w.accels[keyK]; ok {
			t.Fatal("Ctrl+K remained in w.accels after clearing accelerator")
		}
		sub, _, _ = procGetSubMenu.Call(w.hmenu, 0)
		if got := testMenuStrings(sub); len(got) != 1 || got[0] != "Run" {
			t.Fatalf("submenu items after clearing accelerator = %q, want [Run]", got)
		}
		for _, entry := range b.menus.entries {
			if entry.uid == 20 {
				if entry.accel != "" {
					t.Fatalf("entry.accel after clear = %q, want empty", entry.accel)
				}
				if entry.look != nil && entry.look.accel != "" {
					t.Fatalf("entry.look.accel after clear = %q, want empty", entry.look.accel)
				}
			}
		}
	})

	t.Run("submenu SetLabel, SetEnabled, and SetVisible update open window menu", func(t *testing.T) {
		child := &platform.MenuItem{ID: 31, Label: "Lint", Accelerator: "CmdOrCtrl+L", Visible: true, Enabled: true}
		tools := &platform.MenuItem{
			ID: 30, Label: "Tools", Visible: true, Enabled: true,
			Submenu: &platform.Menu{Items: []*platform.MenuItem{child}},
		}
		m := &platform.Menu{Items: []*platform.MenuItem{tools}}
		b, w := newUpdateMenuTestWindow(t, m)

		// Rename and disable submenu.
		renamed := *tools
		renamed.Label = "Dev Tools"
		renamed.Enabled = false
		b.UpdateMenuItem(&renamed)

		if got := testMenuStrings(w.hmenu); len(got) != 1 || got[0] != "Dev Tools" {
			t.Fatalf("top-level menu strings = %q, want [Dev Tools]", got)
		}
		if st, _, _ := procGetMenuState.Call(w.hmenu, 0, mfByPosition); st&mfGrayed == 0 {
			t.Fatalf("disabled submenu state = %#x, want mfGrayed set", st)
		}

		// Hide submenu -> removed from bar and child shortcut dropped.
		hidden := renamed
		hidden.Visible = false
		b.UpdateMenuItem(&hidden)

		if got := testMenuStrings(w.hmenu); len(got) != 0 {
			t.Fatalf("top-level menu strings after hiding submenu = %q, want empty", got)
		}
		keyL := accelKey{vk: 'L', mods: accelerator.Ctrl}
		if _, ok := w.accels[keyL]; ok {
			t.Fatal("child accelerator Ctrl+L remained after hiding parent submenu")
		}

		// Show and re-enable submenu -> restored with child shortcut.
		shown := hidden
		shown.Visible = true
		shown.Enabled = true
		b.UpdateMenuItem(&shown)

		if got := testMenuStrings(w.hmenu); len(got) != 1 || got[0] != "Dev Tools" {
			t.Fatalf("top-level menu strings after re-showing submenu = %q, want [Dev Tools]", got)
		}
		if st, _, _ := procGetMenuState.Call(w.hmenu, 0, mfByPosition); st&mfGrayed != 0 {
			t.Fatalf("re-enabled submenu state = %#x, want mfGrayed clear", st)
		}
		if _, ok := w.accels[keyL]; !ok {
			t.Fatal("child accelerator Ctrl+L not restored after re-showing submenu")
		}
	})

	t.Run("leaf label and enabled updates stay in-place without rebuilding HMENU", func(t *testing.T) {
		item := &platform.MenuItem{ID: 40, Label: "Save", Accelerator: "CmdOrCtrl+S", Visible: true, Enabled: true}
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "File", Visible: true, Enabled: true,
					Submenu: &platform.Menu{Items: []*platform.MenuItem{item}},
				},
			},
		}
		b, w := newUpdateMenuTestWindow(t, m)
		origHMenu := w.hmenu

		updated := *item
		updated.Label = "Save All"
		updated.Enabled = false
		b.UpdateMenuItem(&updated)

		if w.hmenu != origHMenu {
			t.Fatalf("in-place label/enabled update needlessly rebuilt HMENU (%#x -> %#x)", origHMenu, w.hmenu)
		}
		sub, _, _ := procGetSubMenu.Call(w.hmenu, 0)
		if got := testMenuStrings(sub); len(got) != 1 || got[0] != "Save All\tCtrl+S" {
			t.Fatalf("in-place updated label = %q, want [Save All\\tCtrl+S]", got)
		}
	})

	t.Run("rebuild is deferred while window is in a menu loop and applied on exit", func(t *testing.T) {
		item := &platform.MenuItem{ID: 50, Label: "Run", Accelerator: "CmdOrCtrl+R", Visible: true, Enabled: true}
		m := &platform.Menu{
			Items: []*platform.MenuItem{
				{
					ID: 1, Label: "Build", Visible: true, Enabled: true,
					Submenu: &platform.Menu{Items: []*platform.MenuItem{item}},
				},
			},
		}
		b, w := newUpdateMenuTestWindow(t, m)
		origHMenu := w.hmenu
		w.inMenu = true

		rebound := *item
		rebound.Accelerator = "CmdOrCtrl+K"
		b.UpdateMenuItem(&rebound)

		if w.hmenu != origHMenu {
			t.Fatal("UpdateMenuItem destroyed HMENU while window was inside menu loop")
		}

		// Exiting the menu loop flushes the pending rebuild.
		w.message(wmExitMenuLoop, 0, 0)
		keyK := accelKey{vk: 'K', mods: accelerator.Ctrl}
		keyR := accelKey{vk: 'R', mods: accelerator.Ctrl}
		if _, ok := w.accels[keyR]; ok {
			t.Fatal("old Ctrl+R stayed bound after menu loop exit rebuild")
		}
		if _, ok := w.accels[keyK]; !ok {
			t.Fatal("new Ctrl+K not bound after menu loop exit rebuild")
		}
	})
}
