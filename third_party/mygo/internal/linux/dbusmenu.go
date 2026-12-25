//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/image/draw"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
)

// A tray's menu is com.canonical.dbusmenu, which the panel reads and
// draws: a tree of items, each a number and its properties, which the
// panel asks for (GetLayout) as it opens the menu and again when told of
// a new layout (LayoutUpdated, after SetMenu) or of items' new properties
// (ItemsPropertiesUpdated, after UpdateMenuItem). A click comes back as
// the item's "clicked" Event. An item keeps its number while the app's
// item is in the menu, across new layouts, so that a panel showing the
// menu keeps its place.

// dbusMenu is a tray's menu, as the panel reads it.
type dbusMenu struct {
	spec     *platform.Menu
	revision uint32
	nodes    map[int32]*menuNode // by number; 0 is the root
	// ids are the numbers of the app's items, by their IDs, keys those of
	// the items with a MenuItem.ID, by it, and next the last number given.
	ids  map[int]int32
	keys map[string]int32
	next int32
	// icons are the PNGs the items' icons are given as, by icon.
	icons map[*platform.MenuIcon][]byte
}

// menuNode is an item of the menu: the app's item (nil for the root), its
// properties as the panel reads them, and its items.
type menuNode struct {
	id       int32
	item     *platform.MenuItem
	props    map[string]any // string, bool, int32, []byte or [][]string
	children []int32
}

// set builds the menu's items of m, nil for none.
func (m *dbusMenu) set(spec *platform.Menu) {
	m.spec = spec
	m.revision++
	old, oldKeys, oldIcons := m.ids, m.keys, m.icons
	m.nodes = map[int32]*menuNode{}
	m.ids = map[int]int32{}
	m.keys = map[string]int32{}
	m.icons = map[*platform.MenuIcon][]byte{}
	root := &menuNode{props: map[string]any{"children-display": "submenu"}}
	m.nodes[0] = root
	var build func(parent *menuNode, items *platform.Menu)
	build = func(parent *menuNode, items *platform.Menu) {
		if items == nil {
			return
		}
		for _, it := range items.Items {
			id, ok := old[it.ID]
			if !ok && it.Key != "" {
				// A menu made again, as Tray.OnMenuWillOpen does, has new
				// items: those with the IDs of the last keep their numbers.
				id, ok = oldKeys[it.Key]
			}
			if _, used := m.nodes[id]; !ok || used {
				m.next++
				id = m.next
			}
			if _, kept := m.ids[it.ID]; !kept {
				m.ids[it.ID] = id
			}
			if _, kept := m.keys[it.Key]; it.Key != "" && !kept {
				m.keys[it.Key] = id
			}
			n := &menuNode{id: id, item: it}
			if ic := it.Icon; ic != nil && m.icons[ic] == nil {
				if png, ok := oldIcons[ic]; ok {
					m.icons[ic] = png
				}
			}
			n.props = m.itemProps(it)
			m.nodes[id] = n
			parent.children = append(parent.children, id)
			if it.Submenu != nil && it.Type != platform.MenuItemSeparator {
				build(n, it.Submenu)
			}
		}
	}
	build(root, spec)
}

// itemProps returns the properties of an item. Those at their defaults
// are left out, as libdbusmenu leaves them.
func (m *dbusMenu) itemProps(it *platform.MenuItem) map[string]any {
	p := map[string]any{}
	if !it.Enabled {
		p["enabled"] = false
	}
	if !it.Visible {
		p["visible"] = false
	}
	if it.Type == platform.MenuItemSeparator {
		p["type"] = "separator"
		return p
	}
	// The label's underscores mark mnemonics: the app's are plain text.
	p["label"] = strings.ReplaceAll(it.LabelWithSubtitleAndBadge(), "_", "__")
	switch it.Type {
	case platform.MenuItemCheckbox, platform.MenuItemRadio:
		p["toggle-type"] = "checkmark"
		if it.Type == platform.MenuItemRadio {
			p["toggle-type"] = "radio"
		}
		p["toggle-state"] = int32(0)
		if it.Checked {
			p["toggle-state"] = int32(1)
		}
	}
	if it.Icon != nil {
		if png := m.iconPNG(it.Icon); len(png) > 0 {
			p["icon-data"] = png
		}
	}
	if s := menuShortcut(it.Accelerator); s != nil {
		p["shortcut"] = s
	}
	if it.Submenu != nil {
		p["children-display"] = "submenu"
	}
	return p
}

// iconPNG returns the PNG an item's icon is given as: the image, at most
// twice the size the panel draws it at. nil for an image it cannot
// decode.
func (m *dbusMenu) iconPNG(ic *platform.MenuIcon) []byte {
	if b, ok := m.icons[ic]; ok {
		return b
	}
	out := ic.PNG
	if src, err := png.Decode(bytes.NewReader(ic.PNG)); err != nil {
		out = nil
	} else if r := src.Bounds(); max(r.Dx(), r.Dy()) > 2*platform.MenuIconSize {
		w, h := platform.FitIcon(r.Dx(), r.Dy(), 2*platform.MenuIconSize)
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, r, draw.Src, nil)
		var b bytes.Buffer
		if png.Encode(&b, dst) == nil {
			out = b.Bytes()
		}
	}
	m.icons[ic] = out
	return out
}

// menuShortcut returns the dbusmenu shortcut of an accelerator, the
// modifiers' names and the key's keysym, nil for none.
func menuShortcut(acc string) [][]string {
	if acc == "" {
		return nil
	}
	a, err := accelerator.Parse(acc, "linux")
	if err != nil {
		return nil
	}
	var keys []string
	for _, m := range []struct {
		mod  accelerator.Modifiers
		name string
	}{{accelerator.Ctrl, "Control"}, {accelerator.Alt, "Alt"}, {accelerator.Shift, "Shift"}, {accelerator.Super, "Super"}} {
		if a.Has(m.mod) {
			keys = append(keys, m.name)
		}
	}
	return [][]string{append(keys, a.Keysym())}
}

// update gives the menu an item's new state, and returns the numbers of
// the items whose properties changed with those they lost, or layout
// true when the item's kind changed, which takes a new layout.
func (m *dbusMenu) update(it *platform.MenuItem) (changed []int32, removed map[int32][]string, layout bool) {
	m.spec.Apply(it)
	for id, n := range m.nodes {
		if n.item == nil || n.item.ID != it.ID {
			continue
		}
		if n.item.Type != it.Type || (n.item.Submenu == nil) != (it.Submenu == nil) {
			m.set(m.spec)
			return nil, nil, true
		}
		c := *it
		c.Submenu = n.item.Submenu // the items shown are those of the layout
		n.item = &c
		props := m.itemProps(&c)
		if reflect.DeepEqual(props, n.props) {
			continue
		}
		var gone []string
		for k := range n.props {
			if _, ok := props[k]; !ok {
				gone = append(gone, k)
			}
		}
		n.props = props
		changed = append(changed, id)
		if len(gone) > 0 {
			if removed == nil {
				removed = map[int32][]string{}
			}
			slices.Sort(gone)
			removed[id] = gone
		}
	}
	slices.Sort(changed)
	return changed, removed, false
}

// trayMenuItemUpdated is the trays' part of UpdateMenuItem, which NewTray
// links.
var trayMenuItemUpdated func(it *platform.MenuItem)

// traysMenuItemUpdated gives the trays' menus an item's new state.
func traysMenuItemUpdated(it *platform.MenuItem) {
	for _, t := range trays.byID {
		t.menuItemUpdated(it)
	}
}

func (t *tray) menuItemUpdated(it *platform.MenuItem) {
	changed, removed, layout := t.menu.update(it)
	if layout {
		t.layoutUpdated()
		return
	}
	if len(changed) == 0 {
		return
	}
	t.emit(dbusMenuPath, dbusMenuInterface, "ItemsPropertiesUpdated", func() ptr {
		updated := make([]ptr, len(changed))
		for i, id := range changed {
			n := t.menu.nodes[id]
			updated[i] = tuple(gVariantNewInt32(id), propsVariant(n.props, nil))
		}
		var gone []ptr
		for _, id := range changed {
			if names := removed[id]; len(names) > 0 {
				gone = append(gone, tuple(gVariantNewInt32(id), stringsVariant(names)))
			}
		}
		return tuple(gVariantNewArray(0, unsafe.Pointer(&updated[0]), uintptr(len(updated))), arrayOf("(ias)", gone))
	})
}

// layoutUpdated tells the panel of a new layout.
func (t *tray) layoutUpdated() {
	t.emit(dbusMenuPath, dbusMenuInterface, "LayoutUpdated", func() ptr {
		return tuple(gVariantNewUint32(t.menu.revision), gVariantNewInt32(0))
	})
}

func (m *dbusMenu) property(prop string) ptr {
	switch prop {
	case "Version":
		return gVariantNewUint32(3)
	case "TextDirection":
		if m.spec != nil && m.spec.RightToLeft {
			return gVariantNewString(cs("rtl"))
		}
		return gVariantNewString(cs("ltr"))
	case "Status":
		return gVariantNewString(cs("normal"))
	case "IconThemePath":
		return gVariantNewArray(gvType("s"), nil, 0)
	}
	return 0
}

// menuCall answers a method of com.canonical.dbusmenu.
func (t *tray) menuCall(method string, params, inv ptr) {
	m := &t.menu
	switch method {
	case "GetLayout":
		parent, depth, names := childInt32(params, 0), childInt32(params, 1), childStrings(params, 2)
		n := m.nodes[parent]
		if n == nil {
			invalidArgs(inv, "no such menu item")
			return
		}
		gDBusMethodInvocationReturnValue(inv, tuple(gVariantNewUint32(m.revision), m.layout(n, depth, names)))
	case "GetGroupProperties":
		ids, names := childInt32s(params, 0), childStrings(params, 1)
		if len(ids) == 0 {
			for id := range m.nodes {
				ids = append(ids, id)
			}
			slices.Sort(ids)
		}
		var items []ptr
		for _, id := range ids {
			if n := m.nodes[id]; n != nil {
				items = append(items, tuple(gVariantNewInt32(id), propsVariant(n.props, names)))
			}
		}
		gDBusMethodInvocationReturnValue(inv, tuple(arrayOf("(ia{sv})", items)))
	case "GetProperty":
		id, name := childInt32(params, 0), childString(params, 1)
		n := m.nodes[id]
		if n == nil {
			invalidArgs(inv, "no such menu item")
			return
		}
		v, ok := n.props[name]
		if !ok {
			invalidArgs(inv, "the menu item has no such property")
			return
		}
		gDBusMethodInvocationReturnValue(inv, tuple(gVariantNewVariant(propVariant(v))))
	case "Event":
		id, event := childInt32(params, 0), childString(params, 1)
		if m.nodes[id] == nil {
			invalidArgs(inv, "no such menu item")
			return
		}
		gDBusMethodInvocationReturnValue(inv, 0)
		t.menuEvent(id, event)
	case "EventGroup":
		events := gVariantGetChildValue(params, 0)
		type event struct {
			id   int32
			name string
		}
		var ok []event
		var errs []ptr
		for i := range gVariantNChildren(events) {
			e := gVariantGetChildValue(events, i)
			id, name := childInt32(e, 0), childString(e, 1)
			gVariantUnref(e)
			if m.nodes[id] == nil {
				errs = append(errs, gVariantNewInt32(id))
			} else {
				ok = append(ok, event{id, name})
			}
		}
		gVariantUnref(events)
		gDBusMethodInvocationReturnValue(inv, tuple(arrayOf("i", errs)))
		for _, e := range ok {
			t.menuEvent(e.id, e.name)
		}
	case "AboutToShow":
		// The menu opens (its root, item 0): the app may make it again
		// (Tray.OnMenuWillOpen), and the panel reads the layout again when
		// told it changed.
		rev := m.revision
		if childInt32(params, 0) == 0 {
			t.menuWillOpen()
		}
		gDBusMethodInvocationReturnValue(inv, tuple(gVariantNewBoolean(m.revision != rev)))
	case "AboutToShowGroup":
		rev := m.revision
		ids := childInt32s(params, 0)
		if slices.Contains(ids, 0) {
			t.menuWillOpen()
		}
		var updates, errs []ptr
		for _, id := range ids {
			if m.nodes[id] == nil {
				errs = append(errs, gVariantNewInt32(id))
			} else if m.revision != rev {
				updates = append(updates, gVariantNewInt32(id))
			}
		}
		gDBusMethodInvocationReturnValue(inv, tuple(arrayOf("i", updates), arrayOf("i", errs)))
	default:
		gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.UnknownMethod"), cs("no such method"))
	}
}

// menuWillOpen tells the app that the menu opens, when the icon has one.
func (t *tray) menuWillOpen() {
	if t.h != nil && t.menu.spec != nil {
		t.h.MenuWillOpen()
	}
}

// menuEvent handles an event of an item: a click reaches the app, as the
// click of an item of a menu without a window.
func (t *tray) menuEvent(id int32, event string) {
	n := t.menu.nodes[id]
	if event != "clicked" || n == nil || n.item == nil {
		return
	}
	it := n.item
	if it.Type == platform.MenuItemSeparator || it.Submenu != nil || !it.Enabled {
		return
	}
	if t.b.h != nil {
		t.b.h.MenuItemClicked(it.ID)
	}
}

// layout builds the (ia{sv}av) of an item and its items, depth levels
// down (-1: all), with the properties of names (none: all).
func (m *dbusMenu) layout(n *menuNode, depth int32, names []string) ptr {
	var children []ptr
	if depth != 0 {
		for _, id := range n.children {
			children = append(children, gVariantNewVariant(m.layout(m.nodes[id], depth-1, names)))
		}
	}
	return tuple(gVariantNewInt32(n.id), propsVariant(n.props, names), arrayOf("v", children))
}

// propsVariant builds the a{sv} of properties, those of names alone when
// there are names, in a stable order.
func propsVariant(props map[string]any, names []string) ptr {
	keys := make([]string, 0, len(props))
	for k := range props {
		if len(names) == 0 || slices.Contains(names, k) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	entries := make([]ptr, len(keys))
	for i, k := range keys {
		entries[i] = vardictEntry(k, propVariant(props[k]))
	}
	return vardict(entries...)
}

func propVariant(v any) ptr {
	switch v := v.(type) {
	case string:
		return gVariantNewString(cs(v))
	case bool:
		return gVariantNewBoolean(v)
	case int32:
		return gVariantNewInt32(v)
	case []byte:
		return byteArray(v)
	case [][]string:
		items := make([]ptr, len(v))
		for i, s := range v {
			items[i] = stringsVariant(s)
		}
		return arrayOf("as", items)
	}
	panic("mygo: a menu property of no D-Bus type")
}

// stringsVariant builds an as.
func stringsVariant(s []string) ptr {
	items := make([]ptr, len(s))
	for i, x := range s {
		items[i] = gVariantNewString(cs(x))
	}
	return arrayOf("s", items)
}

// arrayOf builds an array of elements of type typ.
func arrayOf(typ string, items []ptr) ptr {
	if len(items) == 0 {
		return gVariantNewArray(gvType(typ), nil, 0)
	}
	return gVariantNewArray(0, unsafe.Pointer(&items[0]), uintptr(len(items)))
}

func invalidArgs(inv ptr, msg string) {
	gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.InvalidArgs"), cs(msg))
}

// childInt32 reads the int32 at i of a tuple.
func childInt32(v ptr, i uintptr) int32 {
	c := gVariantGetChildValue(v, i)
	defer gVariantUnref(c)
	return gVariantGetInt32(c)
}

// childString reads the string at i of a tuple.
func childString(v ptr, i uintptr) string {
	c := gVariantGetChildValue(v, i)
	defer gVariantUnref(c)
	return goStr(gVariantGetString(c, nil))
}

// childInt32s reads the ai at i of a tuple.
func childInt32s(v ptr, i uintptr) []int32 {
	c := gVariantGetChildValue(v, i)
	defer gVariantUnref(c)
	out := make([]int32, gVariantNChildren(c))
	for j := range out {
		out[j] = childInt32(c, uintptr(j))
	}
	return out
}

// childStrings reads the as at i of a tuple.
func childStrings(v ptr, i uintptr) []string {
	c := gVariantGetChildValue(v, i)
	defer gVariantUnref(c)
	out := make([]string, gVariantNChildren(c))
	for j := range out {
		out[j] = childString(c, uintptr(j))
	}
	return out
}
