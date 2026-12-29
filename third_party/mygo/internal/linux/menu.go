//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/accelerator"
	"github.com/egoist/mygo/internal/platform"
)

// Menus are GMenu models GTK 4 shows: a window's menu bar as a
// GtkPopoverMenuBar, a context menu as a GtkPopoverMenu. Each owner of
// items (a menu bar, a popup) has a GSimpleActionGroup of its own, one
// action for each item, which the model's items name: "m<owner>.i<n>",
// the group inserted into the window or the popover. An item is enabled
// as its action is, shows its check as its action's state, and hides
// with it (hidden-when action-missing); separators start sections.
//
// A window's accelerators are GtkShortcuts of a GtkShortcutController,
// whose callback activates the item as a click does. The shortcuts of
// items with a role (Edit › Copy's Ctrl+C) are the content's keys first
// in a window of native UI, as in a terminal: their controller is in the
// bubble phase, which the keys the content leaves reach, while the app's
// own items' take keys in the capture phase, before the content, as on
// macOS.

// nativeItem is an item of a menu GTK shows: its action, and where its
// GMenuItem is in its section.
type nativeItem struct {
	owner    int
	id       int
	windowID int // menu bar or popup's window; 0 for none
	action   ptr // GSimpleAction (owned, till dropOwner), 0 for a separator or a submenu
	group    ptr // the owner's GSimpleActionGroup
	name     string
	section  ptr // the GMenu holding the item
	pos      int
	sub      ptr // the item's submenu, a GMenu (owned, till dropOwner)
	check    bool
	radio    bool
	visible  bool
	// disabled keeps the app's choice when enableEditItems changes the
	// action's state.
	disabled bool
	icon     *platform.MenuIcon
	bar      bool // an item of a menu bar, which shows no icon
	accel    string
	// label is what the item shows; parent the item whose submenu holds
	// it; sep a separator, which only ownerItems lists.
	label  string
	parent *nativeItem
	sep    bool
	key    ptr // the menuActions key of its action
}

// menuAction is what an action's activation needs: the item's ID and its
// window.
type menuAction struct{ id, windowID, owner int }

var (
	menuOnce   sync.Once
	menuOwners int
	itemsByID  = map[int][]*nativeItem{}
	itemRoles  = map[int]string{}
	// menuActions are the actions' items, by the key their signal has.
	menuActions = map[ptr]menuAction{}
	nextAction  ptr
	// ownerGroups are the owners' action groups.
	ownerGroups = map[int]ptr{}
	// ownerItems are the owners' items in the order they show, with
	// their separators, for the tests that walk menus as they show.
	ownerItems = map[int][]*nativeItem{}

	gMenuNew                     func() ptr
	gMenuAppendItem              func(m, item ptr)
	gMenuAppendSection           func(m ptr, label *byte, section ptr)
	gMenuInsertItem              func(m ptr, pos int32, item ptr)
	gMenuRemove                  func(m ptr, pos int32)
	gMenuItemNew                 func(label, action *byte) ptr
	gMenuItemSetSubmenu          func(item, sub ptr)
	gMenuItemSetAttributeValue   func(item ptr, attr *byte, v ptr)
	gMenuItemSetActionAndTarget  func(item ptr, action *byte, target ptr)
	gMenuItemSetIcon             func(item, icon ptr)
	gSimpleActionGroupNew        func() ptr
	gActionMapAddAction          func(m, action ptr)
	gActionMapRemoveAction       func(m ptr, name *byte)
	gSimpleActionNew             func(name *byte, paramType ptr) ptr
	gSimpleActionNewStateful     func(name *byte, paramType, state ptr) ptr
	gSimpleActionSetEnabled      func(a ptr, v bool)
	gSimpleActionSetState        func(a, state ptr)
	gtkPopoverMenuBarNewFromMdl  func(model ptr) ptr
	gtkPopoverMenuNewFromMdlFull func(model ptr, flags int32) ptr
	gtkShortcutControllerNew     func() ptr
	gtkShortcutControllerSetScp  func(c ptr, scope int32)
	gtkShortcutControllerAdd     func(c, shortcut ptr)
	gtkShortcutNew               func(trigger, action ptr) ptr
	gtkKeyvalTriggerNew          func(keyval, mods uint32) ptr
	gtkCallbackActionNew         func(cb, data, destroy ptr) ptr
	gtkAcceleratorName           func(keyval, mods uint32) ptr
	gActionGetEnabled            func(a ptr) bool
	gActionGetState              func(a ptr) ptr

	cbMenuActivate, cbShortcut, cbMenuKey, cbMenuBarIdle ptr

	gtkWidgetActivate func(w ptr) bool
	gtkPopoverGetType func() uintptr
)

func loadMenus() {
	menuOnce.Do(func() {
		g, t := libGIO, libGTK
		mustBind(g, &gMenuNew, "g_menu_new")
		mustBind(g, &gMenuAppendItem, "g_menu_append_item")
		mustBind(g, &gMenuAppendSection, "g_menu_append_section")
		mustBind(g, &gMenuInsertItem, "g_menu_insert_item")
		mustBind(g, &gMenuRemove, "g_menu_remove")
		mustBind(g, &gMenuItemNew, "g_menu_item_new")
		mustBind(g, &gMenuItemSetSubmenu, "g_menu_item_set_submenu")
		mustBind(g, &gMenuItemSetAttributeValue, "g_menu_item_set_attribute_value")
		mustBind(g, &gMenuItemSetActionAndTarget, "g_menu_item_set_action_and_target_value")
		mustBind(g, &gMenuItemSetIcon, "g_menu_item_set_icon")
		mustBind(g, &gSimpleActionGroupNew, "g_simple_action_group_new")
		mustBind(g, &gActionMapAddAction, "g_action_map_add_action")
		mustBind(g, &gActionMapRemoveAction, "g_action_map_remove_action")
		mustBind(g, &gSimpleActionNew, "g_simple_action_new")
		mustBind(g, &gSimpleActionNewStateful, "g_simple_action_new_stateful")
		mustBind(g, &gSimpleActionSetEnabled, "g_simple_action_set_enabled")
		mustBind(g, &gSimpleActionSetState, "g_simple_action_set_state")
		mustBind(t, &gtkPopoverMenuBarNewFromMdl, "gtk_popover_menu_bar_new_from_model")
		mustBind(t, &gtkPopoverMenuNewFromMdlFull, "gtk_popover_menu_new_from_model_full")
		mustBind(t, &gtkShortcutControllerNew, "gtk_shortcut_controller_new")
		mustBind(t, &gtkShortcutControllerSetScp, "gtk_shortcut_controller_set_scope")
		mustBind(t, &gtkShortcutControllerAdd, "gtk_shortcut_controller_add_shortcut")
		mustBind(t, &gtkShortcutNew, "gtk_shortcut_new")
		mustBind(t, &gtkKeyvalTriggerNew, "gtk_keyval_trigger_new")
		mustBind(t, &gtkCallbackActionNew, "gtk_callback_action_new")
		mustBind(t, &gtkAcceleratorName, "gtk_accelerator_name")
		mustBind(g, &gActionGetEnabled, "g_action_get_enabled")
		mustBind(g, &gActionGetState, "g_action_get_state")
		mustBind(t, &gtkWidgetActivate, "gtk_widget_activate")
		mustBind(t, &gtkPopoverGetType, "gtk_popover_get_type")
	})
}

// modifierMask holds the GDK modifiers that make a key a shortcut: Shift,
// Control, Alt, Super, Hyper and Meta.
const modifierMask = 1<<0 | 1<<2 | 1<<3 | 1<<26 | 1<<27 | 1<<28

// editCommands are handled by the focused webview itself.
var editCommands = map[string]string{
	"undo": "Undo", "redo": "Redo", "cut": "Cut", "copy": "Copy", "paste": "Paste",
	"pasteAndMatchStyle": "PasteAsPlainText", "delete": "Delete", "selectAll": "SelectAll",
	// The Format menu's.
	"bold": "Bold", "italic": "Italic", "underline": "Underline", "strikethrough": "Strikethrough",
	"alignLeft": "JustifyLeft", "alignCenter": "JustifyCenter", "alignRight": "JustifyRight",
}

func initMenuCallbacks() {
	cbMenuActivate = purego.NewCallback(func(action, param, data ptr) {
		if a, ok := menuActions[data]; ok {
			for _, n := range itemsByID[a.id] {
				if n.owner == a.owner && n.action == action {
					n.toggle()
				}
			}
			activateItem(a.id, a.windowID)
		}
	})
	cbShortcut = purego.NewCallback(func(widget, args, data ptr) bool { return shortcutActivated(data) })
	// Alt pressed and released alone, or F10, show a menu bar that hides:
	// GTK's own F10 opens only a bar that shows. data is the window's ID,
	// shifted, with 1 for a release.
	cbMenuKey = purego.NewCallback(func(controller ptr, keyval, keycode, state uint32, data ptr) bool {
		w := theBackend.window(data >> 1)
		if w == nil {
			return false
		}
		return w.menuKey(data&1 == 0, keyval, state)
	})
	cbMenuBarIdle = purego.NewCallback(func(data ptr) bool {
		if w := theBackend.window(data); w != nil {
			w.menuBarClosed()
		}
		return false
	})
}

// menuKey reveals a menu bar that hides at Alt alone or F10, and reports
// whether it took the key.
func (w *window) menuKey(press bool, keyval, state uint32) bool {
	if w.capturing() || !w.menuHides() || w.menubar == 0 || gtkWidgetGetVisible(w.menubar) {
		w.altAlone = false
		return false
	}
	alt := keyval == 0xffe9 || keyval == 0xffea // Alt_L, Alt_R
	switch {
	case press && keyval == 0xffc7 && state&modifierMask == 0: // F10
		w.revealMenu()
		return true
	case press:
		w.altAlone = alt && state&modifierMask == 0
	case alt && w.altAlone:
		w.altAlone = false
		w.revealMenu()
	default:
		w.altAlone = false
	}
	return false
}

// revealMenu shows a menu bar that hides and opens its first menu, as F10
// does to one that shows. The bar hides again once its menus closed.
func (w *window) revealMenu() {
	item := gtkWidgetGetFirstChild(w.menubar) // a GtkPopoverMenuBarItem
	if item == 0 {
		return
	}
	gtkWidgetSetVisible(w.menubar, true)
	for i := item; i != 0; i = gtkWidgetGetNextSibling(i) {
		if p := menuBarPopover(i); p != 0 && !w.revealed[p] {
			if w.revealed == nil {
				w.revealed = map[ptr]bool{}
			}
			w.revealed[p] = true
			connectFunc(p, "closed", func(ptr) { gIdleAddFull(0, cbMenuBarIdle, ptr(w.id), 0) })
		}
	}
	gtkWidgetActivate(item) // opens its menu, as a click does
}

// menuBarPopover returns the popover of an item of a menu bar, or 0.
func menuBarPopover(item ptr) ptr {
	for c := gtkWidgetGetFirstChild(item); c != 0; c = gtkWidgetGetNextSibling(c) {
		if gTypeCheckInstanceIsA(c, gtkPopoverGetType()) {
			return c
		}
	}
	return 0
}

// menuBarOpen reports whether a menu of a menu bar shows.
func menuBarOpen(bar ptr) bool {
	for i := gtkWidgetGetFirstChild(bar); i != 0; i = gtkWidgetGetNextSibling(i) {
		if p := menuBarPopover(i); p != 0 && gtkWidgetGetVisible(p) {
			return true
		}
	}
	return false
}

// menuBarClosed hides a revealed menu bar once no menu of it shows: going
// from one menu to the next closes the first before it opens the next.
func (w *window) menuBarClosed() {
	if w.menubar != 0 && w.menuHides() && !menuBarOpen(w.menubar) {
		gtkWidgetSetVisible(w.menubar, false)
	}
}

// shortcutActivated runs the item whose shortcut was pressed, of the
// menuActions key, unless it is disabled or hidden, and reports whether
// it ran.
func shortcutActivated(key ptr) bool {
	a, ok := menuActions[key]
	if !ok {
		return false
	}
	if w := theBackend.window(ptr(a.windowID)); w != nil {
		if w.capturing() {
			// The content records the keys pressed: the key goes on to it.
			return false
		}
		// GTK runs the shortcut of an item enabled as the content is now.
		w.enableEditItems()
	}
	for _, n := range itemsByID[a.id] {
		if n.owner == a.owner && (!n.visible || n.action != 0 && !gActionGetEnabled(n.action)) {
			return false
		}
	}
	activateItem(a.id, a.windowID)
	return true
}

// capturing reports whether the window's content takes every key first
// (surface.CaptureKeys).
func (w *window) capturing() bool { return w.surface != nil && w.surface.capture }

// toggle changes the check of a check or radio item the user chose, as
// GTK 3's check items did: the app sets it as it likes after.
func (n *nativeItem) toggle() {
	switch {
	case n.radio:
		gSimpleActionSetState(n.action, gVariantNewString(cs("on")))
	case n.check:
		state := gActionGetState(n.action)
		on := gVariantGetBoolean(state)
		gVariantUnref(state)
		gSimpleActionSetState(n.action, gVariantNewBoolean(!on))
	}
}

// activateItem runs what an item of id does, in the window of windowID.
func activateItem(id, windowID int) {
	b := theBackend
	w := b.window(ptr(windowID))
	if cmd, ok := editCommands[itemRoles[id]]; ok {
		if w == nil {
			for _, x := range b.windows {
				if !x.closed && !x.popover && gtkWindowIsActive(x.win) {
					w = x
					break
				}
			}
		}
		var v *window
		if w != nil {
			v = w.focusedWebView()
		}
		switch {
		case v != nil:
			// The page of a web view in the content has the keyboard.
			webkitWebViewExecuteEditingCommand(v.web, cs(cmd))
		case w != nil && w.surface != nil:
			w.h.SurfaceEvent(platform.SurfaceEvent{Kind: platform.SurfaceCommand, Text: itemRoles[id]})
		case w != nil:
			webkitWebViewExecuteEditingCommand(w.web, cs(cmd))
		}
		return
	}
	if w != nil {
		w.h.MenuItemClicked(id)
	} else {
		b.h.MenuItemClicked(id)
	}
}

// radioParam is the parameter type of radio items' actions, made once.
var radioParam ptr

func newOwner() int {
	menuOwners++
	return menuOwners
}

// ownerGroup returns the action group of an owner.
func ownerGroup(owner int) ptr {
	g := ownerGroups[owner]
	if g == 0 {
		g = gSimpleActionGroupNew()
		ownerGroups[owner] = g
	}
	return g
}

func dropOwner(owner int) {
	if owner == 0 {
		return
	}
	for id, list := range itemsByID {
		kept := list[:0]
		for _, n := range list {
			if n.owner != owner {
				kept = append(kept, n)
			}
		}
		if len(kept) == 0 {
			delete(itemsByID, id)
			// No menu shows the item any more: an app that builds a
			// context menu of new items each time it shows one would
			// otherwise leave a role here for each, for good, which
			// enableEditItems walks.
			delete(itemRoles, id)
		} else {
			itemsByID[id] = kept
		}
	}
	for k, a := range menuActions {
		if a.owner == owner {
			delete(menuActions, k)
		}
	}
	// The items' actions and submenus are theirs until now, to show and
	// hide them: the group and the models hold references of their own
	// while GTK shows them.
	for _, n := range ownerItems[owner] {
		if n.action != 0 {
			gObjectUnref(n.action)
			n.action = 0
		}
		if n.sub != 0 {
			gObjectUnref(n.sub)
			n.sub = 0
		}
	}
	delete(ownerItems, owner)
	if g := ownerGroups[owner]; g != 0 {
		delete(ownerGroups, owner)
		gObjectUnref(g)
	}
}

// menuBuild builds the menus of an owner.
type menuBuild struct {
	owner, windowID int
	bar             bool // building a menu bar's own items
	parent          *nativeItem
	next            int
	// shortcuts are the items' accelerators, for a window's controller.
	shortcuts []shortcut
}

type shortcut struct {
	key, mods uint32
	action    ptr // the menuActions key
	role      bool
}

// buildMenu returns the GMenu of m's items, in sections between its
// separators.
func (mb *menuBuild) buildMenu(m *platform.Menu) ptr {
	loadMenus()
	menu := gMenuNew()
	section := gMenuNew()
	n := 0
	for _, it := range m.Items {
		if it.Type == platform.MenuItemSeparator {
			ownerItems[mb.owner] = append(ownerItems[mb.owner], &nativeItem{owner: mb.owner, id: it.ID, sep: true, parent: mb.parent, visible: it.Visible})
			if n > 0 {
				gMenuAppendSection(menu, nil, section)
				gObjectUnref(section)
				section, n = gMenuNew(), 0
			}
			continue
		}
		if !it.Visible && it.Submenu != nil {
			continue
		}
		item := mb.buildItem(it, section, n)
		gMenuAppendItem(section, item)
		gObjectUnref(item)
		n++
	}
	gMenuAppendSection(menu, nil, section)
	gObjectUnref(section)
	return menu
}

// buildItem returns the GMenuItem of it, the n-th of section.
func (mb *menuBuild) buildItem(it *platform.MenuItem, section ptr, pos int) ptr {
	n := &nativeItem{owner: mb.owner, id: it.ID, windowID: mb.windowID, section: section, pos: pos,
		disabled: !it.Enabled, visible: it.Visible, bar: mb.bar, icon: it.Icon,
		check: it.Type == platform.MenuItemCheckbox, radio: it.Type == platform.MenuItemRadio,
		label: it.LabelWithSubtitleAndBadge(), parent: mb.parent}
	n.group = ownerGroup(mb.owner)
	ownerItems[mb.owner] = append(ownerItems[mb.owner], n)
	if it.Submenu != nil {
		// The submenu's items are not the bar's own: they show icons.
		bar, parent := mb.bar, mb.parent
		mb.bar, mb.parent = false, n
		n.sub = mb.buildMenu(it.Submenu)
		mb.bar, mb.parent = bar, parent
	} else {
		mb.next++
		n.name = "i" + itoa(mb.next)
		nextAction++
		key := nextAction
		n.key = key
		menuActions[key] = menuAction{id: it.ID, windowID: mb.windowID, owner: mb.owner}
		switch {
		case n.radio:
			state := "off"
			if it.Checked {
				state = "on"
			}
			// Its parameter is the item's target, "on": GTK hides an item
			// whose target its action takes no parameter for.
			if radioParam == 0 {
				radioParam = gVariantTypeNew(cs("s"))
			}
			n.action = gSimpleActionNewStateful(cs(n.name), radioParam, gVariantNewString(cs(state)))
		case n.check:
			n.action = gSimpleActionNewStateful(cs(n.name), 0, gVariantNewBoolean(it.Checked))
		default:
			n.action = gSimpleActionNew(cs(n.name), 0)
		}
		connect(n.action, "activate", cbMenuActivate, key)
		gSimpleActionSetEnabled(n.action, it.Enabled)
		if it.Visible {
			gActionMapAddAction(n.group, n.action)
		}
		itemRoles[it.ID] = it.Role
		if it.Accelerator != "" {
			if k, mods, ok := gtkAccelerator(it.Accelerator); ok {
				n.accel = takeStr(gtkAcceleratorName(k, mods))
				mb.shortcuts = append(mb.shortcuts, shortcut{key: k, mods: mods, action: key, role: it.Role != ""})
			}
		}
	}
	itemsByID[it.ID] = append(itemsByID[it.ID], n)
	return n.menuItem(it)
}

// menuItem returns a GMenuItem showing it as n.
func (n *nativeItem) menuItem(it *platform.MenuItem) ptr {
	label := strings.ReplaceAll(it.LabelWithSubtitleAndBadge(), "_", "__")
	item := gMenuItemNew(textCS(label), nil)
	if n.sub != 0 {
		gMenuItemSetSubmenu(item, n.sub)
	} else {
		var target ptr
		if n.radio {
			target = gVariantNewString(cs("on"))
		}
		gMenuItemSetActionAndTarget(item, cs("m"+itoa(n.owner)+"."+n.name), target)
		gMenuItemSetAttributeValue(item, cs("hidden-when"), gVariantNewString(cs("action-missing")))
		if n.accel != "" {
			gMenuItemSetAttributeValue(item, cs("accel"), gVariantNewString(cs(n.accel)))
		}
	}
	if it.Icon != nil && !n.bar && setMenuItemIcon != nil {
		setMenuItemIcon(item, it.Icon)
	}
	return item
}

// itoa is strconv.Itoa for small numbers.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	n := len(b)
	for ; i > 0; i /= 10 {
		n--
		b[n] = byte('0' + i%10)
	}
	return string(b[n:])
}

// installShortcuts gives a window the shortcuts of its menu bar's items,
// replacing those it had.
func (w *window) installShortcuts(list []shortcut) {
	for _, c := range []*ptr{&w.shortcuts, &w.roleShortcuts} {
		if *c != 0 {
			gtkWidgetRemoveController(w.win, *c)
			*c = 0
		}
	}
	w.roleKeys = map[[2]uint32]ptr{}
	w.rolePlaces = map[rolePlace]ptr{}
	if len(list) == 0 {
		return
	}
	controller := func(phase int32) ptr {
		c := gtkShortcutControllerNew()
		gtkShortcutControllerSetScp(c, 1) // GTK_SHORTCUT_SCOPE_MANAGED: the window's
		gtkEventControllerSetPropagationPhase(c, phase)
		gtkWidgetAddController(w.win, c)
		return c
	}
	for _, s := range list {
		c := &w.shortcuts
		phase := int32(1) // GTK_PHASE_CAPTURE
		if s.role && w.surface != nil {
			c, phase = &w.roleShortcuts, 2 // GTK_PHASE_BUBBLE
			w.roleKeys[[2]uint32{gdkKeyvalToLower(s.key), s.mods}] = s.action
			if k := keyvalKey(s.key); k != platform.KeyUnknown {
				w.rolePlaces[rolePlace{k, s.mods}] = s.action
			}
		}
		if *c == 0 {
			*c = controller(phase)
		}
		gtkShortcutControllerAdd(*c, gtkShortcutNew(gtkKeyvalTriggerNew(s.key, s.mods), gtkCallbackActionNew(cbShortcut, s.action, 0)))
	}
}

// rolePlace is a shortcut by the place of its key on a US keyboard.
type rolePlace struct {
	key  platform.Key
	mods uint32
}

// roleKey runs the item with a role whose shortcut a key is, which the
// content or a web view under it left unhandled, and reports whether
// there was one.
func (w *window) roleKey(keyval, keycode, state uint32) bool {
	key, ok := w.roleAction(keyval, keycode, state)
	if !ok {
		return false
	}
	return shortcutActivated(key)
}

// roleAction finds the action of the item with a role whose shortcut a
// key is: by what the key types, or by its place where the layout types
// no US key, as S on a Cyrillic layout, as the content's shortcuts take it
// (platform.KeyByPosition).
func (w *window) roleAction(keyval, keycode, state uint32) (ptr, bool) {
	if key, ok := w.roleKeys[[2]uint32{gdkKeyvalToLower(keyval), state & modifierMask}]; ok {
		return key, true
	}
	physical := physicalKey(keycode)
	if !platform.KeyByPosition(keyvalKey(keyval), physical, gdkMods(state)) {
		return 0, false
	}
	key, ok := w.rolePlaces[rolePlace{physical, state & modifierMask}]
	return key, ok
}

var gdkKeyNames = map[string]string{
	"Enter": "Return", "Tab": "Tab", "Space": "space", "Backspace": "BackSpace", "Delete": "Delete",
	"Insert": "Insert", "Escape": "Escape", "Up": "Up", "Down": "Down", "Left": "Left", "Right": "Right",
	"Home": "Home", "End": "End", "PageUp": "Page_Up", "PageDown": "Page_Down", "+": "plus",
	"VolumeUp": "XF86AudioRaiseVolume", "VolumeDown": "XF86AudioLowerVolume", "VolumeMute": "XF86AudioMute",
	"MediaNextTrack": "XF86AudioNext", "MediaPreviousTrack": "XF86AudioPrev", "MediaStop": "XF86AudioStop",
	"MediaPlayPause": "XF86AudioPlay", "PrintScreen": "Print", "NumDec": "KP_Decimal", "NumAdd": "KP_Add",
	"NumSub": "KP_Subtract", "NumMult": "KP_Multiply", "NumDiv": "KP_Divide", "CapsLock": "Caps_Lock",
	"NumLock": "Num_Lock", "ScrollLock": "Scroll_Lock",
}

// gtkAccelerator converts an accelerator to a GDK keyval and modifier mask.
func gtkAccelerator(acc string) (uint32, uint32, bool) {
	a, err := accelerator.Parse(acc, "linux")
	if err != nil {
		return 0, 0, false
	}
	var mods uint32
	if a.Has(accelerator.Shift) {
		mods |= 1 << 0
	}
	if a.Has(accelerator.Ctrl) {
		mods |= 1 << 2
	}
	if a.Has(accelerator.Alt) {
		mods |= 1 << 3
	}
	if a.Has(accelerator.Super) {
		mods |= 1 << 26
	}
	var key uint32
	switch {
	case gdkKeyNames[a.Key] != "":
		key = gdkKeyvalFromName(cs(gdkKeyNames[a.Key]))
	case strings.HasPrefix(a.Key, "F") && len(a.Key) > 1:
		key = gdkKeyvalFromName(cs(a.Key))
	case strings.HasPrefix(a.Key, "Num") && len(a.Key) == 4:
		key = gdkKeyvalFromName(cs("KP_" + a.Key[3:]))
	default:
		r, _ := utf8.DecodeRuneInString(a.Key)
		key = gdkUnicodeToKeyval(uint32(r))
		if mods&1 != 0 && !unicode.IsLetter(r) {
			key = shifted(key)
		}
	}
	return key, mods, key != 0
}

func (b *Backend) SetApplicationMenu(m *platform.Menu) {
	b.appMenu = m
	for _, w := range b.windows {
		if !w.ownMenu && w.hasAppMenu() {
			w.installMenu(m)
		}
	}
}

// hasAppMenu tells whether the window shows the application menu in its
// menu bar: flyouts and panels show none.
func (w *window) hasAppMenu() bool { return w.opts.Flyout == nil && !w.opts.Panel }

func (w *window) SetMenu(m *platform.Menu) {
	w.ownMenu = m != nil
	if m == nil && w.hasAppMenu() {
		m = w.b.appMenu
	}
	w.installMenu(m)
}

// installMenu replaces the menu bar at the top of the window, and the
// shortcuts of its items.
func (w *window) installMenu(m *platform.Menu) {
	if w.menubar != 0 {
		gtkBoxRemove(w.box, w.menubar)
		w.menubar = 0
		gtkWidgetInsertActionGroup(w.win, cs("m"+itoa(w.owner)), 0)
		dropOwner(w.owner)
		w.owner = 0
	}
	w.menuSpec = m
	defer w.insetsChanged()
	if m == nil || len(m.Items) == 0 || w.popover {
		w.installShortcuts(nil)
		return
	}
	w.owner = newOwner()
	mb := &menuBuild{owner: w.owner, windowID: w.id, bar: true}
	model := mb.buildMenu(m)
	gtkWidgetInsertActionGroup(w.win, cs("m"+itoa(w.owner)), ownerGroup(w.owner))
	w.menubar = gtkPopoverMenuBarNewFromMdl(model)
	gObjectUnref(model)
	gtkBoxPrepend(w.box, w.menubar)
	w.revealed = nil
	if w.menuKeys == 0 {
		w.menuKeys = gtkEventControllerKeyNew()
		gtkEventControllerSetPropagationPhase(w.menuKeys, 1) // GTK_PHASE_CAPTURE
		connect(w.menuKeys, "key-pressed", cbMenuKey, ptr(w.id)<<1)
		connect(w.menuKeys, "key-released", cbMenuKey, ptr(w.id)<<1|1)
		gtkWidgetAddController(w.win, w.menuKeys)
	}
	// The bar shows as menuHides says, whatever shows the window.
	gtkWidgetSetVisible(w.menubar, !w.menuHides())
	// The edit items are as the content can act on them as the bar opens.
	press := gtkGestureClickNew()
	gtkEventControllerSetPropagationPhase(press, 1) // GTK_PHASE_CAPTURE
	// pressed takes the number of presses and the point, in doubles.
	connectInt(press, "pressed", func(int32) { w.enableEditItems() })
	gtkWidgetAddController(w.menubar, press)
	w.installShortcuts(mb.shortcuts)
	if showMenuIcons != nil {
		showMenuIcons(w.menubar)
	}
}

func (w *window) SetAutoHideMenu(v bool) {
	w.autoHideMenu = v
	if w.menubar != 0 {
		gtkWidgetSetVisible(w.menubar, !w.menuHides())
		w.insetsChanged()
	}
}

// menuHides reports whether the menu bar shows only while its menus are
// open: one that hides, any in full screen, which leaves the page the
// whole screen, and any in a window with a hidden title bar, whose page
// draws the title bar at the top of the window, with the window buttons
// over it: a bar above would push both down, under the menus. Windows
// leaves such a window no menu bar either. GTK 4 shows such a bar, and
// opens its first menu, at F10 (gtk_window_set_handle_menubar_accel).
func (w *window) menuHides() bool {
	return w.autoHideMenu || w.state&stateFullscreen != 0 || w.hiddenTitleBar()
}

func (b *Backend) UpdateMenuItem(it *platform.MenuItem) {
	// New windows build the application menu as it is now.
	b.appMenu.Apply(it)
	var rebuild []*window
	for _, n := range itemsByID[it.ID] {
		if n.sub != 0 && n.visible != it.Visible {
			// A submenu shows or hides with its menu built again.
			if w := b.window(ptr(n.windowID)); w != nil && w.owner == n.owner {
				rebuild = append(rebuild, w)
			}
			continue
		}
		n.update(it)
	}
	for _, w := range rebuild {
		w.installMenu(w.menuSpec)
	}
	if trayMenuItemUpdated != nil {
		trayMenuItemUpdated(it)
	}
	if showMenuIcons != nil && it.Icon != nil {
		// The item's buttons are new.
		for _, w := range b.windows {
			if w.menubar != 0 {
				showMenuIcons(w.menubar)
			}
		}
		for _, p := range b.popups {
			showMenuIcons(p)
		}
	}
}

// update shows a native item as it is now.
func (n *nativeItem) update(it *platform.MenuItem) {
	n.disabled, n.icon, n.label = !it.Enabled, it.Icon, it.LabelWithSubtitleAndBadge()
	if n.action != 0 {
		gSimpleActionSetEnabled(n.action, it.Enabled)
		switch {
		case n.radio:
			state := "off"
			if it.Checked {
				state = "on"
			}
			gSimpleActionSetState(n.action, gVariantNewString(cs(state)))
		case n.check:
			gSimpleActionSetState(n.action, gVariantNewBoolean(it.Checked))
		}
		if it.Visible != n.visible {
			if it.Visible {
				gActionMapAddAction(n.group, n.action)
			} else {
				gActionMapRemoveAction(n.group, cs(n.name))
			}
		}
	}
	n.visible = it.Visible
	// The label, icon and accelerator are the GMenuItem's: a new one in
	// its place.
	item := n.menuItem(it)
	gMenuRemove(n.section, int32(n.pos))
	gMenuInsertItem(n.section, int32(n.pos), item)
	gObjectUnref(item)
}

// enableEditItems makes the items of the edit roles in the window's menu
// bar and popups enabled as the native UI it shows can act on them.
// Those of a page keep the app's state: what a page would do is not known
// before.
func (w *window) enableEditItems() {
	native := w.surface != nil && w.focusedWebView() == nil
	for id, role := range itemRoles {
		if !platform.EditCommands[role] {
			continue
		}
		for _, n := range itemsByID[id] {
			if n.windowID != w.id || n.action == 0 {
				continue
			}
			on := !n.disabled
			if on && native {
				on = w.h.SurfaceEvent(platform.SurfaceEvent{Kind: platform.SurfaceCommandEnabled, Text: role})
			}
			gSimpleActionSetEnabled(n.action, on)
		}
	}
}

// PopupMenu shows a context menu and blocks until it is dismissed: a
// GtkPopoverMenu over the window's content, at pos or where the button
// was last pressed there, its submenus opening beside it.
func (b *Backend) PopupMenu(m *platform.Menu, pw platform.Window, pos *platform.Point) {
	// GTK positions menus relative to a window: the given one, else the
	// active one.
	w, _ := pw.(*window)
	if w == nil || w.closed {
		w = nil
		for _, x := range b.windows {
			if !x.closed && !x.popover && gtkWindowIsActive(x.win) {
				w = x
				break
			}
		}
	}
	if w == nil {
		return // nowhere to show it
	}
	w = w.top()
	owner := newOwner()
	defer dropOwner(owner)
	mb := &menuBuild{owner: owner, windowID: w.id}
	model := mb.buildMenu(m)
	defer gObjectUnref(model)
	const nested = 1 // GTK_POPOVER_MENU_NESTED
	popover := gtkPopoverMenuNewFromMdlFull(model, nested)
	gtkWidgetInsertActionGroup(popover, cs("m"+itoa(owner)), ownerGroup(owner))
	anchor := w.contentWidget()
	gtkWidgetSetParent(popover, anchor)
	defer gtkWidgetUnparent(popover)
	gtkPopoverSetHasArrow(popover, false)
	gtkPopoverSetPosition(popover, 3) // GTK_POS_BOTTOM
	gtkWidgetSetHalign(popover, 1)    // GTK_ALIGN_START
	if m.RightToLeft {
		gtkWidgetSetDirection(popover, 2) // GTK_TEXT_DIR_RTL
		gtkWidgetSetHalign(popover, 2)    // GTK_ALIGN_END
	}
	var x, y float64
	switch {
	case pos != nil:
		x, y = float64(pos.X), float64(pos.Y)
	case w.press.hasPressed:
		x, y = w.toWidget(anchor, w.press.x, w.press.y)
	default:
		x, y = float64(gtkWidgetGetWidth(anchor))/2, float64(gtkWidgetGetHeight(anchor))/2
	}
	gtkPopoverSetPointingTo(popover, &gdkRectangle{X: int32(x), Y: int32(y), Width: 1, Height: 1})
	w.enableEditItems()
	closed := false
	key := connectFunc(popover, "closed", func(ptr) { closed = true })
	defer handlers.drop(key)
	if showMenuIcons != nil {
		showMenuIcons(popover)
	}
	b.popups = append(b.popups, popover)
	b.popupOwners = append(b.popupOwners, owner)
	gtkPopoverPopup(popover)
	b.runModal(func() bool { return closed }, func() { gtkPopoverPopdown(popover) })
	b.popups = b.popups[:len(b.popups)-1]
	b.popupOwners = b.popupOwners[:len(b.popupOwners)-1]
}

// shifted returns the keyval that the key typing keyval types with Shift,
// in the keyboard's layout: plus for equal on a US keyboard. GTK matches a
// shortcut with Shift by what the key types, Shift consumed, so Alt+Shift+=
// is Alt+Shift+plus to it. It returns keyval when no key types it.
func shifted(keyval uint32) uint32 {
	display := gdkDisplayGetDefault()
	var keys ptr
	var n int32
	if display == 0 || !gdkDisplayMapKeyval(display, keyval, &keys, &n) || n == 0 {
		return keyval
	}
	defer gFree(keys)
	// GdkKeymapKey: keycode, group, level, each 4 bytes.
	for i := range uintptr(n) {
		code, group, level := field[uint32](keys, i*12), field[int32](keys, i*12+4), field[int32](keys, i*12+8)
		if level != 0 {
			continue
		}
		var sym, consumed uint32
		var effGroup, outLevel int32
		if gdkDisplayTranslateKey(display, code, 1, group, &sym, &effGroup, &outLevel, &consumed) && sym != 0 {
			return sym
		}
	}
	return keyval
}
