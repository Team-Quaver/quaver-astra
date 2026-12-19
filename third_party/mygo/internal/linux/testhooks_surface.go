//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"slices"
	"strconv"
	"sync"
	"unsafe"

	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// Hooks for tests of native UI with input methods, file drops and
// assistive technology.

var (
	gSignalEmitString             func(obj ptr, signal *byte, s *byte)
	gtkIMMulticontextGetContextID func(im ptr) ptr
	gtkIMMulticontextSetContextID func(im ptr, id *byte)
)

func surfaceByHandle(handle uintptr) *surface {
	if w := windowByHandle(handle); w != nil {
		return w.surface
	}
	return nil
}

// TestSurrounding returns the text around the caret that input methods get
// from a window showing native UI, and the caret's offset in runes. GTK's
// own input method reads it back: others, as fcitx5's, keep it to
// themselves, so the window's input switches to GTK's.
func TestSurrounding(handle uintptr) (text string, caret int, ok bool) {
	s := surfaceByHandle(handle)
	if s == nil {
		return "", 0, false
	}
	if gtkIMMulticontextSetContextID == nil {
		mustBind(libGTK, &gtkIMMulticontextGetContextID, "gtk_im_multicontext_get_context_id")
		mustBind(libGTK, &gtkIMMulticontextSetContextID, "gtk_im_multicontext_set_context_id")
	}
	const simple = "gtk-im-context-simple"
	if goStr(gtkIMMulticontextGetContextID(s.im)) != simple {
		gtkIMMulticontextSetContextID(s.im, cs(simple))
	}
	var p ptr
	var cursor int32
	if !gtkIMContextGetSurrounding(s.im, &p, &cursor) {
		return "", 0, true
	}
	text = takeStr(p)
	return text, utf8.RuneCountInString(text[:max(0, min(int(cursor), len(text)))]), true
}

// TestComposeOver does what an input method that edits typed text does:
// it deletes length runes from offset from of the text around the caret
// unless from is -1, then composes text with the caret at caret, or
// commits it.
func TestComposeOver(handle uintptr, text string, caret int, commit bool, from, length int) bool {
	s := surfaceByHandle(handle)
	if s == nil {
		return false
	}
	if from >= 0 {
		_, cursor, _ := TestSurrounding(handle)
		gtkIMContextDeleteSurrounding(s.im, int32(from-cursor), int32(length))
	}
	if commit {
		if gSignalEmitString == nil {
			mustBind(libGObject, &gSignalEmitString, "g_signal_emit_by_name")
		}
		gSignalEmitString(s.im, cs("commit"), cs(text))
	} else {
		// Input methods compose in contexts out of the test's reach: send
		// what the preedit-changed signal would.
		s.send(platform.SurfaceEvent{Kind: platform.TextComposition, Text: text, Caret: caret})
	}
	return true
}

// TestDropFiles drags files to (x, y) of a window showing native UI and
// drops them there, as GTK tells it, and reports whether the content took
// them over there and when dropped.
func TestDropFiles(handle uintptr, x, y float64, paths []string) (over, dropped bool) {
	s := surfaceByHandle(handle)
	if s == nil {
		return false, false
	}
	over = s.fileDragOver(x, y)
	s.send(platform.SurfaceEvent{Kind: platform.FileDragLeave})
	return over, s.dropFiles(x, y, paths)
}

// TestMoveSurfacePointer sends real XTEST motion to the surface, including
// during GTK's native drag tracker. It is unavailable outside X11.
func TestMoveSurfacePointer(handle uintptr, x, y float64) bool {
	s := surfaceByHandle(handle)
	if s == nil {
		return false
	}
	sx, sy, ok := onScreen(s.w, s.w.contentWidget(), x, y)
	return ok && TestMovePointer(sx, sy)
}

func TestDataDragReady(handle uintptr) bool {
	s := surfaceByHandle(handle)
	return s != nil && s.lastPointer != 0
}

// TestStartSerializedDrag simulates another application: the source uses
// GTK's production providers with no token in MyGo's local registry.
func TestStartSerializedDrag(handle uintptr, d transfer.Data, ops transfer.Operation, done func(transfer.Result)) bool {
	s := surfaceByHandle(handle)
	if s == nil || s.lastPointer == 0 {
		return false
	}
	s.StartDataDrag(platform.DragRequest{Data: d.Snapshot(), Operations: ops, X: 30, Y: 30, Done: done})
	return true
}
func TestCancelDataDrag(handle uintptr) {
	if s := surfaceByHandle(handle); s != nil {
		s.CancelDataDrag()
	}
}

func TestDataDragResources() int { return len(dragSources) }

// TestAccessNode is an element of native UI as assistive technology, such
// as Orca, reads it over AT-SPI: the name of its role (libatspi's), its
// name, its value (a range's number, an element's text, a check box's
// state as 0, 1 or 2), its description, its states, its object
// attributes, its relations by the names of their targets, and its
// interfaces.
type TestAccessNode struct {
	Role, Label, Value, Description string
	States                          []string
	Attributes                      map[string]string
	Relations                       map[string][]string
	Interfaces                      []string
}

// Is reports whether the element has the state named state.
func (n TestAccessNode) Is(state string) bool { return slices.Contains(n.States, state) }

// TestAccessibility reads the elements of a window showing native UI, in
// the order of the tree, as assistive technology does: over AT-SPI, from
// a connection of its own to the accessibility bus. It must not run on
// the main thread, which answers; onMain runs a function there and waits.
func TestAccessibility(handle uintptr, onMain func(func())) ([]TestAccessNode, bool) {
	c, root, ok := atspiSurface(handle, onMain)
	if !ok {
		return nil, false
	}
	var list []atspiObject
	var walk func(o atspiObject, depth int)
	walk = func(o atspiObject, depth int) {
		for _, child := range c.children(o) {
			list = append(list, child)
			if depth < 64 {
				walk(child, depth+1)
			}
		}
	}
	walk(root, 0)
	names := map[atspiObject]string{}
	nodes := make([]TestAccessNode, len(list))
	for i, o := range list {
		nodes[i] = c.read(o)
		names[o] = nodes[i].Label
	}
	for i, o := range list {
		nodes[i].Relations = c.relations(o, names)
	}
	return nodes, true
}

// TestAccessibilityPerform does to the element labeled label what
// assistive technology can through GTK: it sets a range's value a step
// up ("increment") or down ("decrement"). GTK gives elements that are not
// widgets no AT-SPI Action nor EditableText, so that pressing, focusing
// and typing are the keyboard's, and report false.
func TestAccessibilityPerform(handle uintptr, onMain func(func()), label, action, value string) bool {
	if action != "increment" && action != "decrement" {
		return false
	}
	c, root, ok := atspiSurface(handle, onMain)
	if !ok {
		return false
	}
	var found *atspiObject
	var walk func(o atspiObject)
	walk = func(o atspiObject) {
		for _, child := range c.children(o) {
			if found != nil {
				return
			}
			if p, _ := c.property(child, atspiAccessible, "Name").(string); p == label &&
				slices.Contains(c.strings(child, atspiAccessible, "GetInterfaces"), atspiValue) {
				found = &child
				return
			}
			walk(child)
		}
	}
	walk(root)
	if found == nil {
		return false
	}
	now, ok := c.property(*found, atspiValue, "CurrentValue").(float64)
	if !ok {
		return false
	}
	step := 1.0
	if action == "decrement" {
		step = -1
	}
	_, ok = c.call(found.bus, found.path, "org.freedesktop.DBus.Properties", "Set",
		atspiArgs(gVariantNewString(cs(atspiValue)), gVariantNewString(cs("CurrentValue")),
			gVariantNewVariant(gVariantNewDouble(now+step))))
	return ok
}

// The interfaces of AT-SPI the hooks read.
const (
	atspiAccessible = "org.a11y.atspi.Accessible"
	atspiText       = "org.a11y.atspi.Text"
	atspiValue      = "org.a11y.atspi.Value"
	atspiRootPath   = "/org/a11y/atspi/accessible/root"
)

// atspiObject is an object on the accessibility bus.
type atspiObject struct{ bus, path string }

// atspiClient is the hooks' connection to the accessibility bus.
type atspiClient struct {
	conn ptr
	self string // its unique name
}

var (
	atspiOnce   sync.Once
	atspiConn   *atspiClient
	atspiGetI32 func(v ptr) int32
	atspiGetI64 func(v ptr) int64
	atspiAddr   func(busType int32, cancellable ptr, err *ptr) ptr
	atspiNewFor func(address *byte, flags int32, observer, cancellable ptr, err *ptr) ptr

	gtkAccessibleGetParent     func(self ptr) ptr
	gtkAccessibleGetFirstChild func(self ptr) ptr
	gtkAccessibleGetNext       func(self ptr) ptr
	gtkAccessibleGetRole       func(self ptr) int32
)

// atspiConnect connects to the accessibility bus, whose address is
// AT_SPI_BUS_ADDRESS's or the one org.a11y.Bus on the session bus gives.
func atspiConnect() *atspiClient {
	atspiOnce.Do(func() {
		mustBind(libGLib, &atspiGetI32, "g_variant_get_int32")
		mustBind(libGLib, &atspiGetI64, "g_variant_get_int64")
		mustBind(libGIO, &atspiAddr, "g_dbus_address_get_for_bus_sync")
		mustBind(libGIO, &atspiNewFor, "g_dbus_connection_new_for_address_sync")
		mustBind(libGTK, &gtkAccessibleGetParent, "gtk_accessible_get_accessible_parent")
		mustBind(libGTK, &gtkAccessibleGetFirstChild, "gtk_accessible_get_first_accessible_child")
		mustBind(libGTK, &gtkAccessibleGetNext, "gtk_accessible_get_next_accessible_sibling")
		mustBind(libGTK, &gtkAccessibleGetRole, "gtk_accessible_get_accessible_role")
		addr := os.Getenv("AT_SPI_BUS_ADDRESS")
		if addr == "" {
			var gerr ptr
			session := gBusGetSync(2, 0, &gerr) // G_BUS_TYPE_SESSION
			if session == 0 {
				gErrorFree(gerr)
				return
			}
			c := &atspiClient{conn: session}
			v, ok := c.call("org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress", 0)
			if !ok {
				return
			}
			addr, _ = v[0].(string)
		}
		var gerr ptr
		const flags = 1 | 8 // G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_CLIENT | MESSAGE_BUS_CONNECTION
		conn := atspiNewFor(cs(addr), flags, 0, 0, &gerr)
		if conn == 0 {
			gErrorFree(gerr)
			return
		}
		atspiConn = &atspiClient{conn: conn, self: goStr(gDBusConnectionGetUniqueName(conn))}
	})
	return atspiConn
}

// atspiSurface returns the object standing for the surface of a window
// showing native UI. GTK names objects at random, so that the hooks find
// the window's frame among the application's by its title, then the
// surface by the places of the widgets on the way, which they reckon as
// GTK does in the main thread.
func atspiSurface(handle uintptr, onMain func(func())) (*atspiClient, atspiObject, bool) {
	c := atspiConnect()
	if c == nil {
		return nil, atspiObject{}, false
	}
	var title string
	var places []int
	onMain(func() {
		w := windowByHandle(handle)
		if w == nil || w.surface == nil || w.popover || w.closed {
			return
		}
		title = goStr(gtkWindowGetTitle(w.win))
		places = accessPlaces(w.win, w.surface.area)
	})
	if places == nil {
		return nil, atspiObject{}, false
	}
	app, ok := c.application()
	if !ok {
		return nil, atspiObject{}, false
	}
	o := atspiObject{}
	for _, frame := range c.children(app) {
		if name, _ := c.property(frame, atspiAccessible, "Name").(string); name == title {
			o = frame
			break
		}
	}
	if o.path == "" {
		return nil, atspiObject{}, false
	}
	for _, i := range places {
		children := c.children(o)
		if i >= len(children) {
			return nil, atspiObject{}, false
		}
		o = children[i]
	}
	return c, o, true
}

// accessPlaces returns the places among the accessible children GTK
// presents of the accessibles from below top down to widget.
func accessPlaces(top, widget ptr) []int {
	var places []int
	for a := widget; a != top; {
		parent := gtkAccessibleGetParent(a)
		if parent == 0 {
			return nil
		}
		i := 0
		for c := gtkAccessibleGetFirstChild(parent); c != 0; {
			if c == a {
				gObjectUnref(c)
				break
			}
			if presented(c) {
				i++
			}
			next := gtkAccessibleGetNext(c)
			gObjectUnref(c)
			c = next
		}
		places = append([]int{i}, places...)
		gObjectUnref(parent)
		a = parent
	}
	return places
}

// presented reports whether GTK presents an accessible to assistive
// technology (gtk_accessible_should_present, which GTK keeps to itself):
// a widget shown, of a role, and not hidden, as the GtkFixed of web views
// is once the surface has elements.
func presented(a ptr) bool {
	if gTypeCheckInstanceIsA(a, gtkWidgetGetType()) && !gtkWidgetGetVisible(a) {
		return false
	}
	if role := gtkAccessibleGetRole(a); role == 40 || role == 43 { // NONE, PRESENTATION
		return false
	}
	for _, s := range surfaceAreas {
		if s.web == a && s.access != nil && s.access.hidden {
			return false
		}
	}
	return true
}

// application returns the root of this process's application on the bus:
// among the registry's, the one of a connection of this process but the
// hooks'.
func (c *atspiClient) application() (atspiObject, bool) {
	for _, app := range c.children(atspiObject{"org.a11y.atspi.Registry", atspiRootPath}) {
		if app.bus == c.self {
			continue
		}
		v, ok := c.call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "GetConnectionUnixProcessID",
			atspiArgs(gVariantNewString(cs(app.bus))))
		if ok && v[0] == uint32(os.Getpid()) {
			return atspiObject{app.bus, atspiRootPath}, true
		}
	}
	return atspiObject{}, false
}

// read returns what assistive technology reads of an object.
func (c *atspiClient) read(o atspiObject) TestAccessNode {
	var n TestAccessNode
	if v, ok := c.call(o.bus, o.path, atspiAccessible, "GetRole", 0); ok {
		if r, _ := v[0].(uint32); int(r) < len(atspiRoles) {
			n.Role = atspiRoles[r]
		}
	}
	n.Label, _ = c.property(o, atspiAccessible, "Name").(string)
	n.Description, _ = c.property(o, atspiAccessible, "Description").(string)
	if v, ok := c.call(o.bus, o.path, atspiAccessible, "GetState", 0); ok {
		bits, _ := v[0].([]any)
		for word, b := range bits {
			b, _ := b.(uint32)
			for i := range 32 {
				if s := word*32 + i; b&(1<<i) != 0 && s < len(atspiStates) {
					n.States = append(n.States, atspiStates[s])
				}
			}
		}
	}
	n.Attributes = map[string]string{}
	if v, ok := c.call(o.bus, o.path, atspiAccessible, "GetAttributes", 0); ok {
		entries, _ := v[0].([]any)
		for _, e := range entries {
			kv, _ := e.([]any)
			if len(kv) == 2 {
				k, _ := kv[0].(string)
				v, _ := kv[1].(string)
				n.Attributes[k] = v
			}
		}
	}
	n.Interfaces = c.strings(o, atspiAccessible, "GetInterfaces")
	switch {
	case slices.Contains(n.Interfaces, atspiValue):
		if v, ok := c.property(o, atspiValue, "CurrentValue").(float64); ok {
			n.Value = strconv.FormatFloat(v, 'g', -1, 64)
		}
	case slices.Contains(n.Interfaces, atspiText):
		if v, ok := c.call(o.bus, o.path, atspiText, "GetText", atspiArgs(gVariantNewInt32(0), gVariantNewInt32(-1))); ok {
			n.Value, _ = v[0].(string)
		}
	case n.Is("checkable"):
		n.Value = "0"
		switch {
		case n.Is("checked"):
			n.Value = "1"
		case n.Is("indeterminate"):
			n.Value = "2"
		}
	}
	return n
}

// relations returns the relations of an object, by the names of their
// targets: names has those of the tree's.
func (c *atspiClient) relations(o atspiObject, names map[atspiObject]string) map[string][]string {
	rel := map[string][]string{}
	v, ok := c.call(o.bus, o.path, atspiAccessible, "GetRelationSet", 0)
	if !ok {
		return rel
	}
	set, _ := v[0].([]any)
	for _, r := range set {
		r, _ := r.([]any)
		if len(r) != 2 {
			continue
		}
		kind, _ := r[0].(uint32)
		targets, _ := r[1].([]any)
		if int(kind) >= len(atspiRelations) {
			continue
		}
		for _, t := range targets {
			t, _ := t.([]any)
			if len(t) != 2 {
				continue
			}
			bus, _ := t[0].(string)
			path, _ := t[1].(string)
			target := atspiObject{bus, path}
			name, ok := names[target]
			if !ok {
				name, _ = c.property(target, atspiAccessible, "Name").(string)
			}
			rel[atspiRelations[kind]] = append(rel[atspiRelations[kind]], name)
		}
	}
	return rel
}

// children returns the children of an object.
func (c *atspiClient) children(o atspiObject) []atspiObject {
	v, ok := c.call(o.bus, o.path, atspiAccessible, "GetChildren", 0)
	if !ok {
		return nil
	}
	refs, _ := v[0].([]any)
	var list []atspiObject
	for _, r := range refs {
		r, _ := r.([]any)
		if len(r) == 2 {
			bus, _ := r[0].(string)
			path, _ := r[1].(string)
			list = append(list, atspiObject{bus, path})
		}
	}
	return list
}

// strings calls a method answering strings.
func (c *atspiClient) strings(o atspiObject, iface, method string) []string {
	v, ok := c.call(o.bus, o.path, iface, method, 0)
	if !ok {
		return nil
	}
	items, _ := v[0].([]any)
	var list []string
	for _, s := range items {
		if s, ok := s.(string); ok {
			list = append(list, s)
		}
	}
	return list
}

// property returns a property of an object, nil if it has none.
func (c *atspiClient) property(o atspiObject, iface, name string) any {
	v, ok := c.call(o.bus, o.path, "org.freedesktop.DBus.Properties", "Get",
		atspiArgs(gVariantNewString(cs(iface)), gVariantNewString(cs(name))))
	if !ok {
		return nil
	}
	return v[0]
}

// call calls a method, which may take params (a tuple GVariant, taken),
// and returns its reply's values.
func (c *atspiClient) call(bus, path, iface, method string, params ptr) ([]any, bool) {
	var gerr ptr
	r := gDBusConnectionCallSync(c.conn, cs(bus), cs(path), cs(iface), cs(method), params, 0, 0, 5000, 0, &gerr)
	if r == 0 {
		gErrorFree(gerr)
		return nil, false
	}
	defer gVariantUnref(r)
	v, _ := goVariant(r).([]any)
	return v, len(v) > 0 || method == "Set"
}

// atspiArgs returns a tuple of values, as a method's parameters.
func atspiArgs(values ...ptr) ptr {
	return gVariantNewTuple(unsafe.Pointer(&values[0]), uintptr(len(values)))
}

// goVariant returns a GVariant as Go values: containers as []any.
func goVariant(v ptr) any {
	switch t := goStr(gVariantGetTypeString(v)); t[0] {
	case 's', 'o', 'g':
		return goStr(gVariantGetString(v, nil))
	case 'u':
		return gVariantGetUint32(v)
	case 'i':
		return atspiGetI32(v)
	case 'x':
		return atspiGetI64(v)
	case 't':
		return gVariantGetUint64(v)
	case 'd':
		return gVariantGetDouble(v)
	case 'b':
		return gVariantGetBoolean(v)
	case 'v':
		inner := gVariantGetVariant(v)
		defer gVariantUnref(inner)
		return goVariant(inner)
	case 'a', '(', '{':
		n := gVariantNChildren(v)
		list := make([]any, n)
		for i := range n {
			child := gVariantGetChildValue(v, i)
			list[i] = goVariant(child)
			gVariantUnref(child)
		}
		return list
	}
	return nil
}

// libatspi's names of AT-SPI's roles, states and relations.
var (
	atspiRoles = [...]string{"invalid", "accelerator label", "alert", "animation", "arrow", "calendar", "canvas",
		"check box", "check menu item", "color chooser", "column header", "combo box", "date editor", "desktop icon",
		"desktop frame", "dial", "dialog", "directory pane", "drawing area", "file chooser", "filler",
		"focus traversable", "font chooser", "frame", "glass pane", "html container", "icon", "image",
		"internal frame", "label", "layered pane", "list", "list item", "menu", "menu bar", "menu item",
		"option pane", "page tab", "page tab list", "panel", "password text", "popup menu", "progress bar",
		"button", "radio button", "radio menu item", "root pane", "row header", "scroll bar", "scroll pane",
		"separator", "slider", "spin button", "split pane", "status bar", "table", "table cell",
		"table column header", "table row header", "tearoff menu item", "terminal", "text", "toggle button",
		"tool bar", "tool tip", "tree", "tree table", "unknown", "viewport", "window", "extended", "header",
		"footer", "paragraph", "ruler", "application", "autocomplete", "editbar", "embedded", "entry", "chart",
		"caption", "document frame", "heading", "page", "section", "redundant object", "form", "link",
		"input method window", "table row", "tree item", "document spreadsheet", "document presentation",
		"document text", "document web", "document email", "comment", "list box", "grouping", "image map",
		"notification", "info bar", "level bar", "title bar", "block quote", "audio", "video", "definition",
		"article", "landmark", "log", "marquee", "math", "rating", "timer", "static", "math fraction",
		"math root", "subscript", "superscript", "description list", "description term", "description value",
		"footnote", "content deletion", "content insertion", "mark", "suggestion", "push button menu", "switch"}
	atspiStates = [...]string{"invalid", "active", "armed", "busy", "checked", "collapsed", "defunct", "editable",
		"enabled", "expandable", "expanded", "focusable", "focused", "has-tooltip", "horizontal", "iconified",
		"modal", "multi-line", "multiselectable", "opaque", "pressed", "resizable", "selectable", "selected",
		"sensitive", "showing", "single-line", "stale", "transient", "vertical", "visible",
		"manages-descendants", "indeterminate", "required", "truncated", "animated", "invalid-entry",
		"supports-autocompletion", "selectable-text", "is-default", "visited", "checkable", "has-popup",
		"read-only"}
	atspiRelations = [...]string{"null", "label-for", "labelled-by", "controller-for", "controlled-by",
		"member-of", "tooltip-for", "node-child-of", "node-parent-of", "extended", "flows-to", "flows-from",
		"subwindow-of", "embeds", "embedded-by", "popup-for", "parent-window-of", "description-for",
		"described-by", "details", "details-for", "error-message", "error-for"}
)

// TestFocusStates has the hooks record the elements of native UI whose
// focused state GTK is told changed, which it tells assistive technology
// of, and returns a function that returns the labels of those focused
// among them since its last call, and one that stops recording. ok is
// false before GTK 4.18, which has no such state. All three run on the
// main thread.
func TestFocusStates() (focused func() []string, stop func(), ok bool) {
	update := gtkAccessibleUpdatePlatformState
	if update == nil {
		return nil, nil, false
	}
	var labels []string
	gtkAccessibleUpdatePlatformState = func(obj ptr, state int32) {
		if an := accessObjects[obj]; an != nil && state == platformFocused && an.n.ID == an.tree.focus {
			labels = append(labels, an.n.Label)
		}
		update(obj, state)
	}
	return func() []string {
			l := labels
			labels = nil
			return l
		}, func() {
			gtkAccessibleUpdatePlatformState = update
		}, true
}
