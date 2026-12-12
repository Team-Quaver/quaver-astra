package mygo

import "github.com/egoist/mygo/internal/platform"

// windowMenus gives a shortcut recorder of a window's content the
// window's menus (surface.MenuShortcuts), whose items' shortcuts it
// refuses. Only the recorder calls its method.
type windowMenus struct{ w *Window }

// Menus returns the window's menu bar and the app's menu.
func (m windowMenus) Menus() (window, app *platform.Menu) {
	return m.w.menu.snapshot(), App.Menu().snapshot()
}
