//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestMenuHides checks that a window with a hidden title bar keeps its menu
// bar out of sight, so that the window buttons stay at the top of the
// window, in the page's title bar (#730).
func TestMenuHides(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts platform.WindowOptions
		full bool
		want bool
	}{
		{"default", platform.WindowOptions{}, false, false},
		{"frameless", platform.WindowOptions{Frameless: true}, false, false},
		{"auto hide", platform.WindowOptions{AutoHideMenu: true}, false, true},
		{"full screen", platform.WindowOptions{}, true, true},
		{"hidden title bar", platform.WindowOptions{TitleBarStyle: "hidden"}, false, true},
		{"hidden inset title bar", platform.WindowOptions{TitleBarStyle: "hiddenInset"}, false, true},
	} {
		o := tc.opts
		w := &window{opts: &o, autoHideMenu: o.AutoHideMenu}
		if tc.full {
			w.state |= stateFullscreen
		}
		if got := w.menuHides(); got != tc.want {
			t.Errorf("%s: menuHides() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestDropOwnerForgetsRoles checks that a menu that is gone leaves nothing
// of its items behind: an app that builds a context menu of new items each
// time it shows one would grow itemRoles for good, which enableEditItems
// walks. An item another menu still shows keeps its role.
func TestDropOwnerForgetsRoles(t *testing.T) {
	popup, bar := newOwner(), newOwner()
	const once, shared = -1, -2 // no item of an app has such an ID
	itemsByID[once] = []*nativeItem{{owner: popup}}
	itemsByID[shared] = []*nativeItem{{owner: popup}, {owner: bar}}
	itemRoles[once], itemRoles[shared] = "copy", "paste"
	t.Cleanup(func() {
		for _, id := range []int{once, shared} {
			delete(itemsByID, id)
			delete(itemRoles, id)
		}
	})
	dropOwner(popup)
	if _, ok := itemRoles[once]; ok || itemsByID[once] != nil {
		t.Errorf("an item of the menu dropped alone: role kept %v, %d native items", ok, len(itemsByID[once]))
	}
	if itemRoles[shared] != "paste" || len(itemsByID[shared]) != 1 {
		t.Errorf("an item another menu shows: role %q, %d native items", itemRoles[shared], len(itemsByID[shared]))
	}
	dropOwner(bar)
	if _, ok := itemRoles[shared]; ok {
		t.Error("its role stayed after the last menu showing it went")
	}
}
