//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"slices"
	"strconv"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// Assistive technology, such as Orca, reads GTK 4 applications through
// GtkAccessible, which GTK bridges to AT-SPI itself. The content's
// elements are objects of a GObject type registered here (MyGoAccessible,
// with MyGoAccessibleText implementing GtkAccessibleText, GTK 4.14, and
// MyGoAccessibleRange implementing GtkAccessibleRange), each with a
// GtkATContext of its own, below the surface's widget: MyGoWidget's
// get_first_accessible_child is the content's first element. Their
// GtkAccessible functions (GTK 4.10) answer from the last tree; roles,
// states, properties and relations go to GTK through the _value variants
// of gtk_accessible_update_state and the like, as only what changed
// between trees, and GTK tells assistive technology what changed. What
// assistive technology does that GTK passes on (a range's value set, a
// caret or a selection moved, GTK 4.22) comes back as AccessAction events.
//
// GTK 4.24 logs two criticals of gtk_widget_get_parent as it realizes a
// tab list's element, taking any tab list for a GtkNotebook's
// (IS_NOTEBOOK_TAB_LIST in gtkatspiselection.c): they are harmless.
//
// GTK's bridge gives objects that are not widgets no AT-SPI Action,
// EditableText nor Selection, and no Component's GrabFocus nor ScrollTo
// (widgets have none of these two either): assistive technology presses,
// focuses and types through the keyboard, which the surface has. GTK
// passes on only the object attributes it knows (placeholder-text, level,
// posinset, setsize, keyshortcuts, valuetext).
//
// Elements are linked with gtk_accessible_set_accessible_parent, which
// realizes their contexts, so that GTK can tell of an element added or
// removed: GTK emits children-changed on the parent as an element's
// hidden state changes, which an element added turns off and one going
// turns on. An element whose parent changes is made anew. The page of a
// web view is inside the element standing for it: its WebKitWebView is
// the element's child, and the GtkFixed holding the web views is hidden
// from assistive technology.
//
// The functions are written into the interfaces' structures at offsets
// of GTK's headers, only those the running GTK's version has.

var (
	accessOnce  sync.Once
	accessReady bool

	gTypeAddInterfaceStatic   func(t, iface ptr, info *gInterfaceInfo)
	gtkAccessibleGetType      func() ptr
	gtkAccessibleTextGetType  func() ptr
	gtkAccessibleRangeGetType func() ptr
	gtkATContextCreate        func(role int32, accessible, display ptr) ptr
	gtkAccessibleSetParent    func(self, parent, next ptr)
	gtkAccessibleUpdateStates func(self ptr, n int32, which *int32, values *gValue)
	gtkAccessibleUpdateProps  func(self ptr, n int32, which *int32, values *gValue)
	gtkAccessibleUpdateRels   func(self ptr, n int32, which *int32, values *gValue)
	gtkAccessibleResetState   func(self ptr, which int32)
	gtkAccessibleResetProp    func(self ptr, which int32)
	gtkAccessibleResetRel     func(self ptr, which int32)
	gtkAccessibleAnnounce     func(self ptr, message *byte, priority int32)
	gtkAccessibleTextCaret    func(self ptr)
	gtkAccessibleTextBound    func(self ptr)
	gtkAccessibleTextContents func(self ptr, change int32, start, end uint32)
	gObjectRunDispose         func(obj ptr)
	gListAppend               func(list, data ptr) ptr
	gStrdup                   func(s *byte) ptr
	gMalloc0                  func(n uintptr) ptr
	gObjectGetType            func() ptr
	gObjectClassOverrideProp  func(class ptr, id uint32, name *byte)
	gValueSetEnum             func(v ptr, e int32)
	// gtkAccessibleUpdatePlatformState came in GTK 4.18: before, the focus
	// moving between elements raises no event.
	gtkAccessibleUpdatePlatformState func(self ptr, state int32)

	// The element types, by the interfaces they implement.
	accessNodeType, accessTextType, accessRangeType ptr
	// cbAccessClassInit makes MyGoAccessible's accessible-role, the
	// property of GtkAccessible, the role of its element.
	cbAccessClassInit ptr

	// surfaceFirstChild is GtkWidget's get_first_accessible_child, which
	// MyGoWidget calls for the clips of web views.
	surfaceFirstChild                        ptr
	surfaceAccessInfo, nodeInfo, textInfo    gInterfaceInfo
	rangeInfo                                gInterfaceInfo
	cbSurfaceAccessInit, cbSurfaceFirstChild ptr

	// accessObjects finds elements by their object.
	accessObjects = map[ptr]*accessNode{}
)

// gInterfaceInfo is GInterfaceInfo.
type gInterfaceInfo struct{ init, finalize, data ptr }

// gValue is GValue: its type and its data.
type gValue struct {
	typ  uintptr
	data [2]uint64
}

// GValue types.
const (
	gTypeBoolean = 5 << 2
	gTypeInt     = 6 << 2
	gTypeDouble  = 15 << 2
	gTypeString  = 16 << 2
	gTypePointer = 17 << 2
	gTypeObject  = 20 << 2
)

// Offsets of the functions of GtkAccessibleInterface (GTK 4.10), after
// its GTypeInterface.
const (
	accGetATContext     = 16
	accGetPlatformState = 24
	accGetParent        = 32
	accGetFirstChild    = 40
	accGetNextSibling   = 48
	accGetBounds        = 56
)

// Offsets of the functions of GtkAccessibleTextInterface: GTK 4.14 has
// those up to get_default_attributes, 4.16 get_extents and get_offset,
// 4.22 set_caret_position and set_selection.
const (
	textGetContents          = 16
	textGetContentsAt        = 24
	textGetCaretPosition     = 32
	textGetSelection         = 40
	textGetAttributes        = 48
	textGetDefaultAttributes = 56
	textGetExtents           = 64
	textSetCaretPosition     = 80
	textSetSelection         = 88
)

// rangeSetCurrentValue is the offset of GtkAccessibleRangeInterface's
// set_current_value (GTK 4.10).
const rangeSetCurrentValue = 16

// GtkAccessibleRole's values.
const (
	gtkRoleAlert         = 0
	gtkRoleAlertDialog   = 1
	gtkRoleBanner        = 2
	gtkRoleButton        = 3
	gtkRoleCell          = 5
	gtkRoleCheckbox      = 6
	gtkRoleColumnHeader  = 7
	gtkRoleComboBox      = 8
	gtkRoleDialog        = 11
	gtkRoleForm          = 14
	gtkRoleGeneric       = 15
	gtkRoleGrid          = 16
	gtkRoleGroup         = 18
	gtkRoleHeading       = 19
	gtkRoleImg           = 20
	gtkRoleLabel         = 22
	gtkRoleLink          = 25
	gtkRoleList          = 26
	gtkRoleListBox       = 27
	gtkRoleListItem      = 28
	gtkRoleLog           = 29
	gtkRoleMain          = 30
	gtkRoleMeter         = 33
	gtkRoleMenu          = 34
	gtkRoleMenuBar       = 35
	gtkRoleMenuItem      = 36
	gtkRoleMenuItemCheck = 37
	gtkRoleMenuItemRadio = 38
	gtkRoleNavigation    = 39
	gtkRoleProgressBar   = 44
	gtkRoleRadio         = 45
	gtkRoleRadioGroup    = 46
	gtkRoleRegion        = 48
	gtkRoleRow           = 49
	gtkRoleRowHeader     = 51
	gtkRoleSearch        = 53
	gtkRoleSearchBox     = 54
	gtkRoleSeparator     = 58
	gtkRoleSlider        = 59
	gtkRoleSpinButton    = 60
	gtkRoleStatus        = 61
	gtkRoleSwitch        = 63
	gtkRoleTab           = 64
	gtkRoleTable         = 65
	gtkRoleTabList       = 66
	gtkRoleTabPanel      = 67
	gtkRoleTextBox       = 68
	gtkRoleTimer         = 70
	gtkRoleToolbar       = 71
	gtkRoleTooltip       = 72
	gtkRoleTree          = 73
	gtkRoleTreeGrid      = 74
	gtkRoleTreeItem      = 75
	gtkRoleToggleButton  = 78 // GTK 4.10
	gtkRoleArticle       = 82 // GTK 4.14
)

// GtkAccessibleState's, GtkAccessibleProperty's and
// GtkAccessibleRelation's values.
const (
	stateBusy     = 0
	stateChecked  = 1
	stateDisabled = 2
	stateExpanded = 3
	stateHidden   = 4
	stateInvalid  = 5
	statePressed  = 6
	stateSelected = 7

	propAutocomplete    = 0
	propDescription     = 1
	propHasPopup        = 2
	propKeyShortcuts    = 3
	propLabel           = 4
	propLevel           = 5
	propMultiLine       = 7
	propMultiSelectable = 8
	propOrientation     = 9
	propPlaceholder     = 10
	propReadOnly        = 11
	propRoleDescription = 13
	propSort            = 14
	propValueMax        = 15
	propValueMin        = 16
	propValueNow        = 17
	propValueText       = 18

	relColCount     = 1
	relColIndex     = 2
	relColSpan      = 4
	relControls     = 5
	relErrorMessage = 8
	relPosInSet     = 12
	relRowCount     = 13
	relRowIndex     = 14
	relRowSpan      = 16
	relSetSize      = 17
)

// GtkAccessiblePlatformState's values, and the other enumerations.
const (
	platformFocusable = 0
	platformFocused   = 1
	platformActive    = 2

	tristateMixed = 2

	announceMedium = 1
	announceHigh   = 2

	textInsert = 0
	textRemove = 1
)

// accessKind is the GObject type of an element: plain, with text, or with
// a value in a range.
type accessKind uint8

const (
	kindPlain accessKind = iota
	kindText
	kindRange
)

func (k accessKind) gtype() ptr {
	switch k {
	case kindText:
		return accessTextType
	case kindRange:
		return accessRangeType
	}
	return accessNodeType
}

// kindOf returns the type of a node's element: a text field's, a combo
// box's and a text's have text, a range's its value.
func kindOf(n *platform.AccessNode) accessKind {
	switch {
	case n.Role.Ranged():
		return kindRange
	case n.Role == platform.RoleTextField || n.Role == platform.RoleComboBox || labelText(n.Role):
		return kindText
	}
	return kindPlain
}

// labelText reports whether the text of nodes of a role is their label:
// texts', and those of content removed and added.
func labelText(r platform.AccessRole) bool {
	return r == platform.RoleText || r == platform.RoleDeletion || r == platform.RoleInsertion
}

// gtkRoles are the GtkAccessibleRoles of the roles, but for those that
// depend on the node (gtkRole).
var gtkRoles = [...]int32{
	platform.RoleGroup: gtkRoleGeneric, platform.RoleText: gtkRoleLabel, platform.RoleButton: gtkRoleButton,
	platform.RoleLink: gtkRoleLink, platform.RoleCheckBox: gtkRoleCheckbox, platform.RoleRadio: gtkRoleRadio,
	platform.RoleSwitch: gtkRoleSwitch, platform.RoleSlider: gtkRoleSlider, platform.RoleProgress: gtkRoleProgressBar,
	platform.RoleTextField: gtkRoleTextBox, platform.RoleImage: gtkRoleImg, platform.RoleList: gtkRoleList,
	platform.RoleScroll: gtkRoleGeneric, platform.RoleDialog: gtkRoleDialog, platform.RolePopup: gtkRoleDialog,
	platform.RoleTooltip: gtkRoleTooltip, platform.RolePopUpButton: gtkRoleComboBox, platform.RoleTabList: gtkRoleTabList,
	platform.RoleTab: gtkRoleTab, platform.RoleSplitter: gtkRoleSeparator, platform.RoleStatus: gtkRoleStatus,
	platform.RoleTable: gtkRoleTable, platform.RoleRow: gtkRoleRow, platform.RoleCell: gtkRoleCell,
	platform.RoleColumnHeader: gtkRoleColumnHeader, platform.RoleTree: gtkRoleTree, platform.RoleTreeItem: gtkRoleTreeItem,
	platform.RoleListItem: gtkRoleListItem, platform.RoleMenuButton: gtkRoleButton, platform.RoleToolbar: gtkRoleToolbar,
	platform.RoleRadioGroup: gtkRoleRadioGroup, platform.RoleToggleButton: gtkRoleToggleButton,
	platform.RoleComboBox: gtkRoleComboBox, platform.RoleDisclosure: gtkRoleButton, platform.RoleMeter: gtkRoleMeter,
	platform.RoleStepper: gtkRoleSpinButton, platform.RoleColorWell: gtkRoleButton, platform.RoleAlertDialog: gtkRoleAlertDialog,
	platform.RoleMenu: gtkRoleMenu, platform.RoleMenuBar: gtkRoleMenuBar, platform.RoleMenuItem: gtkRoleMenuItem,
	platform.RoleMenuItemCheckBox: gtkRoleMenuItemCheck, platform.RoleMenuItemRadio: gtkRoleMenuItemRadio,
	platform.RoleHeading: gtkRoleHeading, platform.RoleRegion: gtkRoleRegion, platform.RoleLog: gtkRoleLog,
	platform.RoleTimer: gtkRoleTimer, platform.RoleAlert: gtkRoleAlert, platform.RoleSeparator: gtkRoleSeparator,
	platform.RoleRowHeader: gtkRoleRowHeader, platform.RoleSearch: gtkRoleSearch, platform.RoleArticle: gtkRoleArticle,
	platform.RoleNavigation: gtkRoleNavigation, platform.RoleGrid: gtkRoleGrid, platform.RoleTreeGrid: gtkRoleTreeGrid,
	// GTK has no roles of content removed and added, which read as their
	// text, nor of these landmarks, groups.
	platform.RoleDeletion: gtkRoleLabel, platform.RoleInsertion: gtkRoleLabel, platform.RoleTabPanel: gtkRoleTabPanel,
	platform.RoleMain: gtkRoleMain, platform.RoleBanner: gtkRoleBanner, platform.RoleContentInfo: gtkRoleGroup,
	platform.RoleComplementary: gtkRoleGroup, platform.RoleForm: gtkRoleForm,
}

// gtkRole returns the GtkAccessibleRole of a node: a list choosing its
// items is a list box, a search field a search box, and a group named a
// group, as GTK names no generic element (ARIA prohibits it).
func gtkRole(n *platform.AccessNode) int32 {
	switch {
	case n.Role == platform.RoleGroup && n.Label != "":
		return gtkRoleGroup
	case n.Role == platform.RoleList && n.States&platform.AccessSelectable != 0:
		return gtkRoleListBox
	case n.Role == platform.RoleTextField && n.States&platform.AccessSearch != 0:
		return gtkRoleSearchBox
	case int(n.Role) < len(gtkRoles):
		return gtkRoles[n.Role]
	}
	return gtkRoleGeneric
}

// The kinds of attributes: GtkAccessibleState, GtkAccessibleProperty and
// GtkAccessibleRelation.
const (
	attrState = iota
	attrProp
	attrRel
)

// accessAttr is a state, a property or a relation of an element as GTK
// takes it: kind<<8 | its value in its enumeration.
type accessAttr struct {
	key uint16
	v   accessValue
}

// accessValue is the value of an attribute: an integer (booleans,
// tristates and tokens included), a number, a string, or elements.
type accessValue struct {
	i    int
	f    float64
	s    string
	refs []uint64
}

func (a accessValue) equal(b accessValue) bool {
	return a.i == b.i && (a.f == b.f || math.IsNaN(a.f) && math.IsNaN(b.f)) && a.s == b.s && slices.Equal(a.refs, b.refs)
}

func attrKey(kind, which int) uint16 { return uint16(kind<<8 | which) }

// gvalueType returns the GValue type GTK reads an attribute's value as.
func gvalueType(key uint16) uintptr {
	kind, which := key>>8, key&0xff
	switch kind {
	case attrState:
		switch which {
		case stateBusy, stateDisabled, stateHidden:
			return gTypeBoolean
		}
		return gTypeInt // tristates, tokens, and booleans that may be undefined
	case attrProp:
		switch which {
		case propDescription, propKeyShortcuts, propLabel, propPlaceholder, propRoleDescription, propValueText:
			return gTypeString
		case propValueMax, propValueMin, propValueNow:
			return gTypeDouble
		case propLevel, propAutocomplete, propOrientation, propSort:
			return gTypeInt
		}
		return gTypeBoolean
	}
	switch which {
	case relControls, relErrorMessage:
		return gTypePointer
	}
	return gTypeInt
}

// accessAttrs returns the states, properties and relations of a node, in
// the order of their keys; parent is its parent's node, nil at the top.
func accessAttrs(n, parent *platform.AccessNode) []accessAttr {
	var list []accessAttr
	add := func(kind, which int, v accessValue) {
		list = append(list, accessAttr{attrKey(kind, which), v})
	}
	flag := func(s platform.AccessStates) int {
		if n.States&s != 0 {
			return 1
		}
		return 0
	}
	str := func(which int, s string) {
		if s != "" {
			add(attrProp, which, accessValue{s: s})
		}
	}
	num := func(which, v int) {
		if v > 0 {
			add(attrRel, which, accessValue{i: v})
		}
	}
	refs := func(which int, ids []uint64) {
		if len(ids) > 0 {
			add(attrRel, which, accessValue{refs: ids})
		}
	}

	// States.
	if n.States&platform.AccessBusy != 0 {
		add(attrState, stateBusy, accessValue{i: 1})
	}
	tristate := flag(platform.AccessChecked)
	if n.States&platform.AccessMixed != 0 {
		tristate = tristateMixed
	}
	switch n.Role {
	case platform.RoleCheckBox, platform.RoleRadio, platform.RoleSwitch, platform.RoleMenuItemCheckBox, platform.RoleMenuItemRadio:
		add(attrState, stateChecked, accessValue{i: tristate})
	}
	if n.States&platform.AccessDisabled != 0 {
		add(attrState, stateDisabled, accessValue{i: 1})
	}
	switch {
	case n.States&(platform.AccessExpandable|platform.AccessExpanded) != 0,
		n.Role == platform.RoleDisclosure, n.Role == platform.RoleComboBox, n.Role == platform.RolePopUpButton:
		add(attrState, stateExpanded, accessValue{i: flag(platform.AccessExpanded)})
	}
	if n.States&platform.AccessInvalid != 0 {
		add(attrState, stateInvalid, accessValue{i: 1})
	}
	if n.Role == platform.RoleToggleButton {
		add(attrState, statePressed, accessValue{i: tristate})
	}
	// The choice among a tab list's tabs, a tree's items, and the rows and
	// cells a list or a table chooses.
	switch n.Role {
	case platform.RoleTab, platform.RoleTreeItem:
		add(attrState, stateSelected, accessValue{i: flag(platform.AccessChecked)})
	case platform.RoleRow, platform.RoleListItem, platform.RoleCell, platform.RoleColumnHeader, platform.RoleRowHeader:
		if n.States&platform.AccessSelectable != 0 {
			add(attrState, stateSelected, accessValue{i: flag(platform.AccessChecked)})
		}
	}

	// Properties.
	if a := n.AutoComplete; a != platform.AutoCompleteNone {
		add(attrProp, propAutocomplete, accessValue{i: int(a)}) // as GtkAccessibleAutocomplete
	}
	str(propDescription, n.Description)
	if n.HasPopup != platform.PopupNone || n.Role == platform.RoleMenuButton {
		add(attrProp, propHasPopup, accessValue{i: 1})
	}
	str(propKeyShortcuts, n.KeyShortcuts)
	str(propLabel, n.Label)
	if n.Level > 0 {
		add(attrProp, propLevel, accessValue{i: n.Level})
	}
	textual := n.Role == platform.RoleTextField || n.Role == platform.RoleComboBox
	if textual && n.States&platform.AccessMultiline != 0 {
		add(attrProp, propMultiLine, accessValue{i: 1})
	}
	if n.States&platform.AccessMultiselectable != 0 {
		add(attrProp, propMultiSelectable, accessValue{i: 1})
	}
	// Which way it runs, as aria-orientation: a slider or a separator
	// across unless told, as GtkScale and GtkSeparator.
	switch {
	case n.States&platform.AccessVertical != 0:
		add(attrProp, propOrientation, accessValue{i: 1})
	case n.States&platform.AccessHorizontal != 0, n.Role == platform.RoleSlider, n.Role == platform.RoleSeparator,
		n.Role == platform.RoleSplitter:
		add(attrProp, propOrientation, accessValue{i: 0})
	}
	str(propPlaceholder, n.Placeholder)
	if n.States&platform.AccessReadOnly != 0 {
		add(attrProp, propReadOnly, accessValue{i: 1})
	}
	str(propRoleDescription, n.RoleDescription)
	switch {
	case n.States&platform.AccessSortAscending != 0:
		add(attrProp, propSort, accessValue{i: 1})
	case n.States&platform.AccessSortDescending != 0:
		add(attrProp, propSort, accessValue{i: 2})
	case n.States&platform.AccessSortOther != 0:
		add(attrProp, propSort, accessValue{i: 3})
	}
	if n.Role.Ranged() {
		add(attrProp, propValueMax, accessValue{f: n.Max})
		add(attrProp, propValueMin, accessValue{f: n.Min})
		if n.Now >= n.Min { // a progress of unknown length has none
			add(attrProp, propValueNow, accessValue{f: n.Now})
		}
		str(propValueText, n.Value) // aria-valuetext
	}

	// Relations: the size of a table and the place of its rows and cells,
	// a cell's row index its row's unless it has its own.
	switch {
	case n.Role.Tabular():
		num(relColCount, n.ColCount)
	case cellRole(n.Role):
		num(relColIndex, n.ColIndex)
		num(relColSpan, n.ColSpan)
	}
	refs(relControls, n.Controls)
	// Not DescribedBy: GTK would describe the element with the
	// descriptions of the elements describing it, not their text, in
	// place of the description, which has their text.
	if n.States&platform.AccessInvalid != 0 {
		refs(relErrorMessage, n.ErrorMessage)
	}
	num(relPosInSet, n.PosInSet)
	switch {
	case n.Role.Tabular():
		num(relRowCount, n.RowCount)
	case n.Role == platform.RoleRow:
		num(relRowIndex, n.RowIndex)
	case cellRole(n.Role):
		row := n.RowIndex
		if row == 0 && parent != nil && parent.Role == platform.RoleRow {
			row = parent.RowIndex
		}
		num(relRowIndex, row)
		num(relRowSpan, n.RowSpan)
	}
	num(relSetSize, n.SetSize)
	return list
}

// cellRole reports whether nodes of a role are cells of a table, headers
// included.
func cellRole(r platform.AccessRole) bool {
	return r == platform.RoleCell || r == platform.RoleColumnHeader || r == platform.RoleRowHeader
}

// diffAttrs returns the attributes of now that old has not, or with
// another value, and the keys of those of old that now has not. stale
// tells whether an element's object was made anew, whose references are
// sent again.
func diffAttrs(old, now []accessAttr, stale func(id uint64) bool) (set []accessAttr, reset []uint16) {
	i, j := 0, 0
	for i < len(old) || j < len(now) {
		switch {
		case j == len(now) || i < len(old) && old[i].key < now[j].key:
			reset = append(reset, old[i].key)
			i++
		case i == len(old) || now[j].key < old[i].key:
			set = append(set, now[j])
			j++
		default:
			if !old[i].v.equal(now[j].v) || slices.ContainsFunc(now[j].v.refs, stale) {
				set = append(set, now[j])
			}
			i++
			j++
		}
	}
	return set, reset
}

// textChange returns where two texts differ: the runes from start, del
// of old and ins of now, between the text both have at their ends.
func textChange(old, now []rune) (start, del, ins int) {
	for start < len(old) && start < len(now) && old[start] == now[start] {
		start++
	}
	end := 0
	for end < len(old)-start && end < len(now)-start && old[len(old)-1-end] == now[len(now)-1-end] {
		end++
	}
	return start, len(old) - start - end, len(now) - start - end
}

// accessTree is what assistive technology sees of a surface.
type accessTree struct {
	s     *surface
	nodes map[uint64]*accessNode
	top   []*accessNode
	focus uint64
	// focused is the element of focus, which an element made anew under
	// the same ID replaces.
	focused *accessNode
	// hidden tells that the GtkFixed holding the web views is hidden from
	// assistive technology, which finds the pages in the elements.
	hidden bool
}

// accessNode is an element of the tree, with its object and its context.
type accessNode struct {
	obj, ctx ptr // owned
	kind     accessKind
	role     int32
	tree     *accessTree
	parent   *accessNode
	children []*accessNode
	next     *accessNode // the sibling after it, nil for the last
	n        platform.AccessNode
	attrs    []accessAttr // as GTK last got them
	// text is the text GtkAccessibleText reads: the value of a text field,
	// the label of a text.
	text []rune
	// page is the WebKitWebView of the web view the element stands for,
	// its only child.
	page ptr
}

// implementSurfaceAccess makes MyGoWidget's first accessible child the
// first element of the surface's content: loadSurface calls it as it
// registers the type, before its class exists.
func implementSurfaceAccess(t ptr) {
	mustBind(libGObject, &gTypeAddInterfaceStatic, "g_type_add_interface_static")
	mustBind(libGTK, &gtkAccessibleGetType, "gtk_accessible_get_type")
	cbSurfaceAccessInit = purego.NewCallback(func(iface, data ptr) {
		surfaceFirstChild = *slot(iface, accGetFirstChild) // GtkWidget's, copied
		*slot(iface, accGetFirstChild) = cbSurfaceFirstChild
	})
	cbSurfaceFirstChild = purego.NewCallback(func(widget ptr) ptr {
		if s := surfaceAreas[widget]; s != nil && accessHooks.first != nil {
			return accessHooks.first(s)
		}
		r, _, _ := purego.SyscallN(surfaceFirstChild, widget)
		return r
	})
	surfaceAccessInfo = gInterfaceInfo{init: cbSurfaceAccessInit}
	gTypeAddInterfaceStatic(t, gtkAccessibleGetType(), &surfaceAccessInfo)
}

// accessHooks are the bridge, which the widget's interface and the
// surface reach only once package ui enabled it (EnableAccessibility):
// apps without native UI link none of it. They cannot be methods of
// surface: an app binding Go to its pages (mygo.Bind) reflects on
// methods, which makes the linker keep every exported method of the types
// stored in interfaces. first returns the content's first element,
// referenced, or 0.
var accessHooks struct {
	first   func(*surface) ptr
	update  func(*accessTree, *platform.AccessTree)
	destroy func(*surface)
}

// EnableAccessibility has assistive technology reach the elements of
// native UI. Package ui calls it, on Linux's desktops, as it attaches
// content to a window, so that apps with web pages alone link none of the
// bridge.
func EnableAccessibility() {
	accessHooks.first = func(s *surface) ptr {
		if an := s.accessFirst(); an != nil {
			return gObjectRef(an.obj)
		}
		return 0
	}
	accessHooks.update = (*accessTree).update
	accessHooks.destroy = (*surface).destroyAccess
}

// accessFirst returns the first element of the surface's content, asking
// the content to describe its frames the first time assistive technology
// asks.
func (s *surface) accessFirst() *accessNode {
	accessOnce.Do(loadAccess)
	if !accessReady || s.w.closed {
		return nil
	}
	t := s.access
	if t == nil {
		t = &accessTree{s: s, nodes: map[uint64]*accessNode{}}
		s.access = t
		s.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	}
	if len(t.top) == 0 {
		return nil
	}
	return t.top[0]
}

// loadAccess binds what the elements need and registers their types.
func loadAccess() {
	t, o, g := libGTK, libGObject, libGLib
	ok := true
	for _, b := range []struct {
		lib  ptr
		fn   any
		name string
	}{
		{t, &gtkAccessibleTextGetType, "gtk_accessible_text_get_type"},
		{t, &gtkAccessibleRangeGetType, "gtk_accessible_range_get_type"},
		{t, &gtkATContextCreate, "gtk_at_context_create"},
		{t, &gtkAccessibleSetParent, "gtk_accessible_set_accessible_parent"},
		{t, &gtkAccessibleUpdateStates, "gtk_accessible_update_state_value"},
		{t, &gtkAccessibleUpdateProps, "gtk_accessible_update_property_value"},
		{t, &gtkAccessibleUpdateRels, "gtk_accessible_update_relation_value"},
		{t, &gtkAccessibleResetState, "gtk_accessible_reset_state"},
		{t, &gtkAccessibleResetProp, "gtk_accessible_reset_property"},
		{t, &gtkAccessibleResetRel, "gtk_accessible_reset_relation"},
		{t, &gtkAccessibleAnnounce, "gtk_accessible_announce"},
		{t, &gtkAccessibleTextCaret, "gtk_accessible_text_update_caret_position"},
		{t, &gtkAccessibleTextBound, "gtk_accessible_text_update_selection_bound"},
		{t, &gtkAccessibleTextContents, "gtk_accessible_text_update_contents"},
		{o, &gObjectRunDispose, "g_object_run_dispose"},
		{g, &gListAppend, "g_list_append"},
		{g, &gStrdup, "g_strdup"},
		{g, &gMalloc0, "g_malloc0"},
		{o, &gObjectGetType, "g_object_get_type"},
		{o, &gObjectClassOverrideProp, "g_object_class_override_property"},
		{o, &gValueSetEnum, "g_value_set_enum"},
	} {
		ok = ok && bind(b.lib, b.fn, b.name)
	}
	if !ok {
		return
	}
	if !bind(t, &gtkAccessibleUpdatePlatformState, "gtk_accessible_update_platform_state") {
		gtkAccessibleUpdatePlatformState = nil
	}
	initAccessCallbacks()
	var q gTypeQueryInfo
	gTypeQuery(gObjectGetType(), &q)
	accessNodeType = gTypeRegisterStaticSimple(gObjectGetType(), cs("MyGoAccessible"), q.classSize, cbAccessClassInit, q.instSize, 0, 0)
	if accessNodeType == 0 {
		return
	}
	accessTextType = gTypeRegisterStaticSimple(accessNodeType, cs("MyGoAccessibleText"), q.classSize, 0, q.instSize, 0, 0)
	accessRangeType = gTypeRegisterStaticSimple(accessNodeType, cs("MyGoAccessibleRange"), q.classSize, 0, q.instSize, 0, 0)
	if accessTextType == 0 || accessRangeType == 0 {
		return
	}
	gTypeAddInterfaceStatic(accessNodeType, gtkAccessibleGetType(), &nodeInfo)
	gTypeAddInterfaceStatic(accessTextType, gtkAccessibleTextGetType(), &textInfo)
	gTypeAddInterfaceStatic(accessRangeType, gtkAccessibleRangeGetType(), &rangeInfo)
	accessReady = true
}

// UpdateAccessibility shows assistive technology the content's last
// frame, and tells it what changed.
func (s *surface) UpdateAccessibility(tree *platform.AccessTree) {
	if t := s.access; t != nil && tree != nil && !s.w.closed && accessHooks.update != nil {
		accessHooks.update(t, tree)
	}
}

// destroyAccess lets go of what assistive technology had of the surface.
func (s *surface) destroyAccess() {
	t := s.access
	if t == nil {
		return
	}
	s.access = nil
	t.graft(nil)
	for _, an := range t.nodes {
		an.release()
	}
	t.nodes, t.top = nil, nil
}

// newNode makes the element of a node into an, which has its parent.
func (t *accessTree) newNode(an *accessNode, n *platform.AccessNode) {
	an.tree, an.kind, an.role = t, kindOf(n), gtkRole(n)
	an.obj = gObjectNewWithProperties(an.kind.gtype(), 0, 0, 0)
	accessObjects[an.obj] = an
	an.ctx = gtkATContextCreate(an.role, an.obj, gtkWidgetGetDisplay(t.s.area))
}

// release lets go of an element that left the tree: its context goes
// first, which tells assistive technology it is gone.
func (an *accessNode) release() {
	delete(accessObjects, an.obj)
	if an.ctx != 0 {
		gObjectRunDispose(an.ctx)
		gObjectUnref(an.ctx)
		an.ctx = 0
	}
	gObjectUnref(an.obj)
}

// parentObj returns the object of the element's parent: the surface's
// widget at the top.
func (an *accessNode) parentObj() ptr {
	if an.parent != nil {
		return an.parent.obj
	}
	return an.tree.s.area
}

func (an *accessNode) nextObj() ptr {
	if an.next != nil {
		return an.next.obj
	}
	return 0
}

func (t *accessTree) update(tree *platform.AccessTree) {
	// Match the nodes with the elements of the last tree: one whose type,
	// role or parent changed is made anew.
	old := t.nodes
	list := make([]*accessNode, len(tree.Nodes))
	fresh := make([]bool, len(tree.Nodes))
	kept := make(map[*accessNode]bool, len(tree.Nodes))
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		an := old[n.ID]
		var parent *accessNode
		if n.Parent >= 0 {
			parent = list[n.Parent]
		}
		if an == nil || kept[an] || an.kind != kindOf(n) || an.role != gtkRole(n) || an.parent != parent ||
			parent != nil && fresh[n.Parent] {
			an, fresh[i] = nil, true
		} else {
			kept[an] = true
		}
		list[i] = an
		if an == nil {
			list[i] = &accessNode{parent: parent} // its element is made below
		}
	}
	// What leaves the tree: assistive technology hears of the elements at
	// the top of what goes, while the parents still list them.
	var gone []*accessNode
	for _, an := range old {
		if !kept[an] {
			gone = append(gone, an)
		}
	}
	for _, an := range gone {
		if an.parent == nil || kept[an.parent] {
			an.setHidden(true)
		}
	}

	// The new tree.
	t.nodes = make(map[uint64]*accessNode, len(tree.Nodes))
	t.top = t.top[:0]
	for _, an := range list {
		an.children = an.children[:0]
	}
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		an := list[i]
		if fresh[i] {
			t.newNode(an, n)
		}
		if an.parent != nil {
			an.parent.children = append(an.parent.children, an)
		} else {
			t.top = append(t.top, an)
		}
		t.nodes[n.ID] = an
	}
	freshIDs := map[uint64]bool{}
	for i, an := range list {
		if fresh[i] {
			freshIDs[tree.Nodes[i].ID] = true
		}
		an.next = nil
	}
	link := func(siblings []*accessNode) {
		for i, an := range siblings[:max(0, len(siblings)-1)] {
			an.next = siblings[i+1]
		}
	}
	link(t.top)
	for _, an := range list {
		link(an.children)
	}

	// Elements kept: what changed, and their next siblings. GTK tells
	// assistive technology of what changed in elements it has.
	for i, an := range list {
		n := &tree.Nodes[i]
		var parent *platform.AccessNode
		if n.Parent >= 0 {
			parent = &tree.Nodes[n.Parent]
		}
		attrs := accessAttrs(n, parent)
		set, reset := diffAttrs(an.attrs, attrs, func(id uint64) bool { return freshIDs[id] })
		an.send(set, reset)
		an.attrs = attrs
		prev := an.n
		an.n = *n
		if !fresh[i] {
			an.textChanged(prev)
			// Not gtk_accessible_update_next_accessible_sibling, which drops
			// a reference of the parent it does not hold (GTK 4.10 to 4.24).
			gtkAccessibleSetParent(an.obj, an.parentObj(), an.nextObj())
			if gtkAccessibleUpdatePlatformState != nil {
				if prev.States&platform.AccessFocusable != n.States&platform.AccessFocusable {
					gtkAccessibleUpdatePlatformState(an.obj, platformFocusable)
				}
				if (prev.Current != platform.CurrentNone) != (n.Current != platform.CurrentNone) {
					gtkAccessibleUpdatePlatformState(an.obj, platformActive)
				}
			}
		} else {
			an.text = an.textOf()
		}
	}
	// Elements made anew, linked parents first, which realizes their
	// contexts: those at the top of what comes are hidden while linked,
	// which tells assistive technology they came as they show.
	for i, an := range list {
		if !fresh[i] {
			continue
		}
		top := an.parent == nil || !fresh[tree.Nodes[i].Parent]
		if top {
			an.setHidden(true)
		}
		gtkAccessibleSetParent(an.obj, an.parentObj(), an.nextObj())
		if top {
			an.setHidden(false)
		}
	}
	t.graft(list)
	for _, an := range gone {
		an.release()
	}

	// The focus, as the elements' focused state: the element of focus
	// changes as it moves, and as the element is made anew, which gets the
	// state, and is read, as one the focus moved to.
	if an := t.nodes[tree.Focus]; tree.Focus != t.focus || an != t.focused {
		prev := t.focused
		t.focus, t.focused = tree.Focus, an
		if gtkAccessibleUpdatePlatformState != nil {
			// The element that had the focus, unless it is gone.
			if prev != nil && prev != an && t.nodes[prev.n.ID] == prev {
				gtkAccessibleUpdatePlatformState(prev.obj, platformFocused)
			}
			if an != nil {
				gtkAccessibleUpdatePlatformState(an.obj, platformFocused)
			}
		}
	}
	// Announcements are read after what is read; alerts interrupt it.
	for _, text := range tree.Announcements {
		gtkAccessibleAnnounce(t.s.area, cs(text), announceMedium)
	}
	for _, text := range tree.Alerts {
		gtkAccessibleAnnounce(t.s.area, cs(text), announceHigh)
	}
}

// setHidden sets the element's hidden state, as GTK tells its parent's
// children changing.
func (an *accessNode) setHidden(hidden bool) {
	v := 0
	if hidden {
		v = 1
	}
	an.send([]accessAttr{{attrKey(attrState, stateHidden), accessValue{i: v}}}, nil)
}

// send gives GTK the attributes of the element that changed: those set,
// of each kind in one call, then those gone.
func (an *accessNode) send(set []accessAttr, reset []uint16) {
	if len(set) > 0 {
		var strs, lists []ptr // what GTK copies, freed after
		var which [3][]int32
		var values [3][]gValue
		for _, a := range set {
			kind := int(a.key >> 8)
			v := gValue{typ: gvalueType(a.key)}
			switch v.typ {
			case gTypeBoolean, gTypeInt:
				v.data[0] = uint64(int64(a.v.i))
			case gTypeDouble:
				v.data[0] = math.Float64bits(a.v.f)
			case gTypeString:
				str := gStrdup(cs(a.v.s))
				strs = append(strs, str)
				v.data[0] = uint64(str)
			case gTypePointer:
				var objs []ptr
				for _, id := range a.v.refs {
					if target := an.tree.nodes[id]; target != nil {
						objs = append(objs, target.obj)
					}
				}
				if a.key&0xff == relErrorMessage && gtkMinor < 16 {
					// One element, not a list, before GTK 4.16.
					v.typ = gTypeObject
					if len(objs) > 0 {
						v.data[0] = uint64(objs[0])
					}
					break
				}
				// A GList: GTK copies it from 4.20, and takes it before,
				// freeing it with the relation. (GtkAccessibleList, which
				// GTK copies since 4.14, cannot be made of elements:
				// gtk_accessible_list_new_from_array refuses any.)
				var list ptr
				for _, obj := range objs {
					list = gListAppend(list, obj)
				}
				if gtkMinor >= 20 {
					lists = append(lists, list)
				}
				v.data[0] = uint64(list)
			}
			which[kind] = append(which[kind], int32(a.key&0xff))
			values[kind] = append(values[kind], v)
		}
		for kind, update := range []func(ptr, int32, *int32, *gValue){gtkAccessibleUpdateStates, gtkAccessibleUpdateProps, gtkAccessibleUpdateRels} {
			if len(which[kind]) > 0 {
				update(an.obj, int32(len(which[kind])), &which[kind][0], &values[kind][0])
			}
		}
		for _, l := range lists {
			if l != 0 {
				gListFree(l)
			}
		}
		for _, str := range strs {
			gFree(str)
		}
	}
	for _, key := range reset {
		switch which := int32(key & 0xff); key >> 8 {
		case attrState:
			gtkAccessibleResetState(an.obj, which)
		case attrProp:
			gtkAccessibleResetProp(an.obj, which)
		default:
			gtkAccessibleResetRel(an.obj, which)
		}
	}
}

// textOf returns the text of an element GtkAccessibleText reads.
func (an *accessNode) textOf() []rune {
	switch {
	case an.kind != kindText:
		return nil
	case labelText(an.n.Role):
		return []rune(an.n.Label)
	}
	return []rune(an.n.Value)
}

// textChanged tells GTK how an element's text, caret and selection
// changed: GTK reads the text removed before it goes.
func (an *accessNode) textChanged(prev platform.AccessNode) {
	if an.kind != kindText {
		return
	}
	now := an.textOf()
	if start, del, ins := textChange(an.text, now); del > 0 || ins > 0 {
		if del > 0 {
			gtkAccessibleTextContents(an.obj, textRemove, uint32(start), uint32(start+del))
		}
		an.text = now
		if ins > 0 {
			gtkAccessibleTextContents(an.obj, textInsert, uint32(start), uint32(start+ins))
		}
	}
	an.text = now
	if labelText(an.n.Role) {
		return
	}
	if prev.SelEnd != an.n.SelEnd {
		gtkAccessibleTextCaret(an.obj)
	}
	if prev.SelStart != an.n.SelStart && (prev.SelStart != prev.SelEnd || an.n.SelStart != an.n.SelEnd) {
		gtkAccessibleTextBound(an.obj)
	}
}

// graft puts the pages of the surface's web views in the elements of
// list standing for them, and takes those of the others out.
func (t *accessTree) graft(list []*accessNode) {
	if s := t.s; s.web != 0 && !t.hidden && list != nil {
		t.hidden = true
		v := gValue{typ: gTypeBoolean, data: [2]uint64{1}}
		which := int32(stateHidden)
		gtkAccessibleUpdateStates(s.web, 1, &which, &v)
	}
	grafted := map[*window]bool{}
	for _, an := range list {
		an.page = 0
		v, ok := an.n.WebView.(*window)
		if !ok || grafted[v] || v.closed || v.host == nil || v.host.surface != t.s || v.web == 0 {
			continue
		}
		grafted[v], an.page = true, v.web
		if v.accessParent != an.obj {
			v.accessParent = an.obj
			gtkAccessibleSetParent(v.web, an.obj, 0)
		}
	}
	for _, v := range t.s.w.webViews {
		if !grafted[v] && v.accessParent != 0 {
			v.accessParent = 0
			if !v.closed {
				gtkAccessibleSetParent(v.web, 0, 0)
			}
		}
	}
}

// act performs an action of assistive technology on the element.
func (an *accessNode) act(action platform.AccessActionKind, from, to int) {
	an.tree.s.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: an.n.ID, Action: action, From: from, To: to})
}

// bounds returns the element's box relative to its parent's, rounded out
// to whole pixels as GTK rounds widgets'.
func (an *accessNode) bounds() (x, y, w, h int32) {
	b := an.n.Bounds
	if an.parent != nil {
		b.X, b.Y = b.X-an.parent.n.Bounds.X, b.Y-an.parent.n.Bounds.Y
	}
	x, y = int32(math.Floor(b.X)), int32(math.Floor(b.Y))
	return x, y, int32(math.Ceil(b.X+b.W)) - x, int32(math.Ceil(b.Y+b.H)) - y
}

// segment returns the range of the character, word, sentence, line or
// paragraph, for GtkAccessibleTextGranularity's values, at a rune offset:
// sentences are lines, and paragraphs lines too, as values break lines
// only between paragraphs.
func segment(r []rune, offset, granularity int) (int, int) {
	offset = max(0, min(offset, len(r)))
	space := func(c rune) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == 0xa0 || c == 0x3000 }
	switch granularity {
	case 0:
		return offset, min(offset+1, len(r))
	case 1:
		start := offset
		for start > 0 && space(r[start-1]) && (start == len(r) || space(r[start])) {
			start-- // between words: the one before
		}
		for start > 0 && !space(r[start-1]) {
			start--
		}
		end := start
		for end < len(r) && !space(r[end]) {
			end++
		}
		for end < len(r) && space(r[end]) {
			end++
		}
		return start, end
	}
	start, end := offset, offset
	for start > 0 && r[start-1] != '\n' {
		start--
	}
	for end < len(r) && r[end] != '\n' {
		end++
	}
	return start, min(end+1, len(r))
}

// span clamps a range of runes, whose end is G_MAXUINT for the end.
func span(start, end uint32, n int) (int, int) {
	a := int(min(start, uint32(n)))
	return a, max(a, int(min(end, uint32(n))))
}

// textRunAt returns the run of runs holding rune i of a text of n runes,
// and where it starts and ends: between runs, a run without formats
// over the runes between them.
func textRunAt(runs []platform.AccessTextRun, i, n int) (platform.AccessTextRun, int, int) {
	start := 0
	for _, r := range runs {
		switch {
		case i < r.Start:
			return platform.AccessTextRun{}, start, r.Start
		case i < r.End:
			return r, r.Start, r.End
		}
		start = r.End
	}
	return platform.AccessTextRun{}, min(start, n), n
}

// textAttributes returns the formats of a run by the names of GTK's text
// attributes, which AT-SPI's are: Orca reads them as bold, italic,
// underlined.
func textAttributes(r platform.AccessTextRun) (names, values []string) {
	add := func(name, value string) {
		names, values = append(names, name), append(values, value)
	}
	if r.Family != "" {
		add("family-name", r.Family)
	}
	if r.Size > 0 {
		add("size", strconv.FormatFloat(float64(r.Size)*0.75, 'g', -1, 64)) // points
	}
	weight := r.Weight
	if weight <= 0 {
		weight = 400
	}
	add("weight", itoa(weight))
	if r.Italic {
		add("style", "italic")
	} else {
		add("style", "normal")
	}
	if r.Underline {
		add("underline", "single")
	} else {
		add("underline", "none")
	}
	if r.Strikethrough {
		add("strikethrough", "true")
	} else {
		add("strikethrough", "false")
	}
	color := func(c [4]uint8) string {
		return itoa(int(c[0])*257) + "," + itoa(int(c[1])*257) + "," + itoa(int(c[2])*257)
	}
	if r.Color[3] > 0 {
		add("fg-color", color(r.Color))
	}
	if r.Background[3] > 0 {
		add("bg-color", color(r.Background))
	}
	return names, values
}

// strv returns a NULL-terminated array of strings that GLib frees
// (g_strfreev).
func strv(list []string) ptr {
	v := gMalloc0(uintptr(len(list)+1) * 8)
	for i, s := range list {
		*slot(v, uintptr(i)*8) = gStrdup(cs(s))
	}
	return v
}

// cBytes returns the runes as a GBytes of UTF-8 ending in a NUL, which
// GTK reads as a C string.
func cBytes(r []rune) ptr {
	b := append([]byte(string(r)), 0)
	return gBytesNew(unsafe.Pointer(&b[0]), uintptr(len(b)))
}

func setOut[T any](p ptr, v T) {
	if p != 0 {
		*(*T)(cptr(p)) = v
	}
}

// cptr returns a C address as a pointer.
func cptr(p ptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// GObjectClass's set_property and get_property.
const (
	classSetProperty = 24
	classGetProperty = 32
)

func initAccessCallbacks() {
	// GObject: accessible-role, which GTK reads of an element whose context
	// is not realized yet.
	getProperty := purego.NewCallback(func(obj ptr, id uint32, value, pspec ptr) {
		if an := accessObjects[obj]; an != nil && id == 1 {
			gValueSetEnum(value, an.role)
		}
	})
	setProperty := purego.NewCallback(func(obj ptr, id uint32, value, pspec ptr) {})
	cbAccessClassInit = purego.NewCallback(func(class, data ptr) {
		*slot(class, classSetProperty) = setProperty
		*slot(class, classGetProperty) = getProperty
		gObjectClassOverrideProp(class, 1, cs("accessible-role"))
	})

	node := func(obj ptr) *accessNode { return accessObjects[obj] }
	ref := func(obj ptr) ptr {
		if obj == 0 {
			return 0
		}
		return gObjectRef(obj)
	}

	// GtkAccessible.
	context := purego.NewCallback(func(obj ptr) ptr {
		if an := node(obj); an != nil {
			return ref(an.ctx)
		}
		return 0
	})
	platformState := purego.NewCallback(func(obj ptr, state int32) bool {
		an := node(obj)
		if an == nil {
			return false
		}
		switch state {
		case platformFocusable:
			return an.n.States&platform.AccessFocusable != 0
		case platformFocused:
			return an.n.ID == an.tree.focus
		case platformActive:
			return an.n.Current != platform.CurrentNone // aria-current, as Chromium's
		}
		return false
	})
	parent := purego.NewCallback(func(obj ptr) ptr {
		if an := node(obj); an != nil {
			return ref(an.parentObj())
		}
		return 0
	})
	firstChild := purego.NewCallback(func(obj ptr) ptr {
		switch an := node(obj); {
		case an == nil:
		case an.page != 0:
			return ref(an.page)
		case len(an.children) > 0:
			return ref(an.children[0].obj)
		}
		return 0
	})
	nextSibling := purego.NewCallback(func(obj ptr) ptr {
		if an := node(obj); an != nil {
			return ref(an.nextObj())
		}
		return 0
	})
	bounds := purego.NewCallback(func(obj, px, py, pw, ph ptr) bool {
		an := node(obj)
		if an == nil {
			return false
		}
		x, y, w, h := an.bounds()
		setOut(px, x)
		setOut(py, y)
		setOut(pw, w)
		setOut(ph, h)
		return true
	})
	nodeInfo.init = purego.NewCallback(func(iface, data ptr) {
		*slot(iface, accGetATContext) = context
		*slot(iface, accGetPlatformState) = platformState
		*slot(iface, accGetParent) = parent
		*slot(iface, accGetFirstChild) = firstChild
		*slot(iface, accGetNextSibling) = nextSibling
		*slot(iface, accGetBounds) = bounds
	})

	// GtkAccessibleText: the text, by ranges and around an offset, the
	// caret and the selection of a text field, the formats of a rich
	// text's runs, and where ranges show (GTK 4.16).
	contents := purego.NewCallback(func(obj ptr, start, end uint32) ptr {
		an := node(obj)
		if an == nil {
			return cBytes(nil)
		}
		a, b := span(start, end, len(an.text))
		return cBytes(an.text[a:b])
	})
	contentsAt := purego.NewCallback(func(obj ptr, offset uint32, granularity int32, pstart, pend ptr) ptr {
		an := node(obj)
		if an == nil {
			return cBytes(nil)
		}
		a, b := segment(an.text, int(min(offset, uint32(len(an.text)))), int(granularity))
		setOut(pstart, uint32(a))
		setOut(pend, uint32(b))
		return cBytes(an.text[a:b])
	})
	caret := purego.NewCallback(func(obj ptr) uint32 {
		if an := node(obj); an != nil && !labelText(an.n.Role) {
			return uint32(max(0, min(an.n.SelEnd, len(an.text))))
		}
		return 0
	})
	selection := purego.NewCallback(func(obj, pn, pranges ptr) bool {
		an := node(obj)
		if an == nil || labelText(an.n.Role) || an.n.SelStart == an.n.SelEnd {
			setOut(pn, uintptr(0))
			setOut(pranges, ptr(0))
			return false
		}
		a, b := max(0, min(an.n.SelStart, an.n.SelEnd, len(an.text))), min(max(an.n.SelStart, an.n.SelEnd), len(an.text))
		setOut(pn, uintptr(1))
		if pranges != 0 {
			r := gMalloc0(16) // GtkAccessibleTextRange: start, length
			setOut(r, uintptr(a))
			setOut(r+8, uintptr(b-a))
			setOut(pranges, r)
		}
		return true
	})
	attributes := purego.NewCallback(func(obj ptr, offset uint32, pn, pranges, pnames, pvalues ptr) bool {
		an := node(obj)
		var names, values []string
		a, b := 0, 0
		if an != nil && len(an.n.TextRuns) > 0 {
			var run platform.AccessTextRun
			run, a, b = textRunAt(an.n.TextRuns, int(offset), len(an.text))
			names, values = textAttributes(run)
		}
		setOut(pn, uintptr(len(names)))
		setOut(pnames, strv(names))
		setOut(pvalues, strv(values))
		if len(names) == 0 {
			setOut(pranges, ptr(0))
			return false
		}
		if pranges != 0 {
			r := gMalloc0(uintptr(16 * len(names)))
			for i := range names {
				setOut(r+uintptr(16*i), uintptr(a))
				setOut(r+uintptr(16*i+8), uintptr(b-a))
			}
			setOut(pranges, r)
		}
		return true
	})
	defaultAttributes := purego.NewCallback(func(obj, pnames, pvalues ptr) {
		names, values := textAttributes(platform.AccessTextRun{})
		setOut(pnames, strv(names))
		setOut(pvalues, strv(values))
	})
	extents := purego.NewCallback(func(obj ptr, start, end uint32, rect ptr) bool {
		an := node(obj)
		if an == nil || rect == 0 {
			return false
		}
		a, b := span(start, end+1, len(an.text))
		u := utf16Len(an.text[:a])
		r := platform.RangeBounds(&an.n, u, utf16Len(an.text[a:b]))
		// Relative to the element, as GTK adds its place.
		setOut(rect, grapheneRect{float32(r.X - an.n.Bounds.X), float32(r.Y - an.n.Bounds.Y), float32(r.W), float32(r.H)})
		return true
	})
	editable := func(obj ptr) *accessNode {
		an := node(obj)
		if an == nil || labelText(an.n.Role) || an.n.States&platform.AccessDisabled != 0 {
			return nil
		}
		return an
	}
	setCaret := purego.NewCallback(func(obj ptr, offset uint32) bool {
		an := editable(obj)
		if an == nil {
			return false
		}
		at := int(min(offset, uint32(len(an.text))))
		an.act(platform.AccessSelectText, at, at)
		return true
	})
	setSelection := purego.NewCallback(func(obj ptr, i uintptr, r ptr) bool {
		an := editable(obj)
		if an == nil || i != 0 || r == 0 {
			return false
		}
		start, length := *(*uintptr)(cptr(r)), *(*uintptr)(cptr(r + 8))
		a, b := span(uint32(min(start, math.MaxUint32)), uint32(min(start+length, math.MaxUint32)), len(an.text))
		an.act(platform.AccessSelectText, a, b)
		return true
	})
	textInfo.init = purego.NewCallback(func(iface, data ptr) {
		*slot(iface, textGetContents) = contents
		*slot(iface, textGetContentsAt) = contentsAt
		*slot(iface, textGetCaretPosition) = caret
		*slot(iface, textGetSelection) = selection
		*slot(iface, textGetAttributes) = attributes
		*slot(iface, textGetDefaultAttributes) = defaultAttributes
		// GtkAccessibleTextInterface grew in GTK 4.16 and 4.22: interfaces
		// have no size GObject reports, but GTK's version tells it.
		if gtkMinor >= 16 {
			*slot(iface, textGetExtents) = extents
		}
		if gtkMinor >= 22 {
			*slot(iface, textSetCaretPosition) = setCaret
			*slot(iface, textSetSelection) = setSelection
		}
	})

	// GtkAccessibleRange: a value set moves it a step, as the arrow keys.
	setValue := purego.NewCallback(func(obj ptr, v float64) bool {
		an := node(obj)
		switch {
		case an == nil, v > an.n.Now && an.n.Actions&platform.ActionIncrement == 0,
			v < an.n.Now && an.n.Actions&platform.ActionDecrement == 0:
			return false
		case v > an.n.Now:
			an.act(platform.AccessIncrement, 0, 0)
		case v < an.n.Now:
			an.act(platform.AccessDecrement, 0, 0)
		}
		return true
	})
	rangeInfo.init = purego.NewCallback(func(iface, data ptr) {
		*slot(iface, rangeSetCurrentValue) = setValue
	})
}

// utf16Len returns how many UTF-16 units the runes take.
func utf16Len(r []rune) int {
	n := 0
	for _, c := range r {
		n++
		if c >= 0x10000 {
			n++
		}
	}
	return n
}

// slot returns the address of a function pointer in a C structure.
func slot(p ptr, offset uintptr) *ptr {
	return (*ptr)(unsafe.Add(cptr(p), offset))
}
