//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestGTKAccessibleEnums checks the values of GTK's enumerations the
// elements give GTK against the GTK that runs, by their nicks.
func TestGTKAccessibleEnums(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	var classRef func(t ptr) ptr
	var enumValue func(class ptr, v int32) *struct {
		value      int32
		name, nick ptr
	}
	mustBind(libGObject, &classRef, "g_type_class_ref")
	mustBind(libGObject, &enumValue, "g_enum_get_value")
	check := func(typeFunc string, want map[int32]string) {
		var get func() ptr
		mustBind(libGTK, &get, typeFunc)
		class := classRef(get())
		for v, nick := range want {
			e := enumValue(class, v)
			if e == nil || goStr(e.nick) != nick {
				got := "none"
				if e != nil {
					got = goStr(e.nick)
				}
				t.Errorf("%s: %d is %s, want %s", typeFunc, v, got, nick)
			}
		}
	}
	check("gtk_accessible_role_get_type", map[int32]string{
		gtkRoleAlert: "alert", gtkRoleAlertDialog: "alert-dialog", gtkRoleBanner: "banner", gtkRoleButton: "button",
		gtkRoleCell: "cell", gtkRoleCheckbox: "checkbox", gtkRoleColumnHeader: "column-header",
		gtkRoleComboBox: "combo-box", gtkRoleDialog: "dialog", gtkRoleForm: "form", gtkRoleGeneric: "generic",
		gtkRoleGrid: "grid", gtkRoleGroup: "group", gtkRoleHeading: "heading", gtkRoleImg: "img",
		gtkRoleLabel: "label", gtkRoleLink: "link", gtkRoleList: "list", gtkRoleListBox: "list-box",
		gtkRoleListItem: "list-item", gtkRoleLog: "log", gtkRoleMain: "main", gtkRoleMeter: "meter",
		gtkRoleMenu: "menu", gtkRoleMenuBar: "menu-bar", gtkRoleMenuItem: "menu-item",
		gtkRoleMenuItemCheck: "menu-item-checkbox", gtkRoleMenuItemRadio: "menu-item-radio",
		gtkRoleNavigation: "navigation", gtkRoleProgressBar: "progress-bar", gtkRoleRadio: "radio",
		gtkRoleRadioGroup: "radio-group", gtkRoleRegion: "region", gtkRoleRow: "row", gtkRoleRowHeader: "row-header",
		gtkRoleSearch: "search", gtkRoleSearchBox: "search-box", gtkRoleSeparator: "separator",
		gtkRoleSlider: "slider", gtkRoleSpinButton: "spin-button", gtkRoleStatus: "status", gtkRoleSwitch: "switch",
		gtkRoleTab: "tab", gtkRoleTable: "table", gtkRoleTabList: "tab-list", gtkRoleTabPanel: "tab-panel",
		gtkRoleTextBox: "text-box", gtkRoleTimer: "timer", gtkRoleToolbar: "toolbar", gtkRoleTooltip: "tooltip",
		gtkRoleTree: "tree", gtkRoleTreeGrid: "tree-grid", gtkRoleTreeItem: "tree-item",
		gtkRoleToggleButton: "toggle-button", gtkRoleArticle: "article",
	})
	check("gtk_accessible_state_get_type", map[int32]string{
		stateBusy: "busy", stateChecked: "checked", stateDisabled: "disabled", stateExpanded: "expanded",
		stateHidden: "hidden", stateInvalid: "invalid", statePressed: "pressed", stateSelected: "selected",
	})
	check("gtk_accessible_property_get_type", map[int32]string{
		propAutocomplete: "autocomplete", propDescription: "description", propHasPopup: "has-popup",
		propKeyShortcuts: "key-shortcuts", propLabel: "label", propLevel: "level", propMultiLine: "multi-line",
		propMultiSelectable: "multi-selectable", propOrientation: "orientation", propPlaceholder: "placeholder",
		propReadOnly: "read-only", propRoleDescription: "role-description", propSort: "sort",
		propValueMax: "value-max", propValueMin: "value-min", propValueNow: "value-now", propValueText: "value-text",
	})
	check("gtk_accessible_relation_get_type", map[int32]string{
		relColCount: "col-count", relColIndex: "col-index", relColSpan: "col-span", relControls: "controls",
		relErrorMessage: "error-message", relPosInSet: "pos-in-set", relRowCount: "row-count",
		relRowIndex: "row-index", relRowSpan: "row-span", relSetSize: "set-size",
	})
	check("gtk_accessible_platform_state_get_type", map[int32]string{
		platformFocusable: "focusable", platformFocused: "focused", platformActive: "active",
	})
	check("gtk_accessible_autocomplete_get_type", map[int32]string{
		int32(platform.AutoCompleteNone): "none", int32(platform.AutoCompleteInline): "inline",
		int32(platform.AutoCompleteList): "list", int32(platform.AutoCompleteBoth): "both",
	})
	check("gtk_accessible_announcement_priority_get_type", map[int32]string{announceMedium: "medium", announceHigh: "high"})
	check("gtk_accessible_text_content_change_get_type", map[int32]string{textInsert: "insert", textRemove: "remove"})
}

// TestGTKRoles checks that every role has a GtkAccessibleRole, and those
// that depend on the node.
func TestGTKRoles(t *testing.T) {
	if len(gtkRoles) != int(platform.RoleForm)+1 {
		t.Fatalf("%d roles mapped, want %d", len(gtkRoles), platform.RoleForm+1)
	}
	for _, c := range []struct {
		n    platform.AccessNode
		want int32
	}{
		{platform.AccessNode{Role: platform.RoleGroup}, gtkRoleGeneric},
		{platform.AccessNode{Role: platform.RoleGroup, Label: "Messages"}, gtkRoleGroup},
		{platform.AccessNode{Role: platform.RoleList}, gtkRoleList},
		{platform.AccessNode{Role: platform.RoleList, States: platform.AccessSelectable}, gtkRoleListBox},
		{platform.AccessNode{Role: platform.RoleTextField}, gtkRoleTextBox},
		{platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessSearch}, gtkRoleSearchBox},
		{platform.AccessNode{Role: platform.RoleButton}, gtkRoleButton},
		{platform.AccessNode{Role: platform.RoleDeletion}, gtkRoleLabel},
		{platform.AccessNode{Role: platform.AccessRole(250)}, gtkRoleGeneric},
	} {
		if got := gtkRole(&c.n); got != c.want {
			t.Errorf("%v %q: %d, want %d", c.n.Role, c.n.Label, got, c.want)
		}
	}
	for r, want := range map[platform.AccessRole]accessKind{
		platform.RoleText: kindText, platform.RoleTextField: kindText, platform.RoleComboBox: kindText,
		platform.RoleInsertion: kindText, platform.RoleSlider: kindRange, platform.RoleProgress: kindRange,
		platform.RoleButton: kindPlain, platform.RoleGroup: kindPlain,
	} {
		if got := kindOf(&platform.AccessNode{Role: r}); got != want {
			t.Errorf("%v: kind %d, want %d", r, got, want)
		}
	}
}

// attrsOf returns the attributes of a node by key.
func attrsOf(n, parent *platform.AccessNode) map[uint16]accessValue {
	m := map[uint16]accessValue{}
	for _, a := range accessAttrs(n, parent) {
		m[a.key] = a.v
	}
	return m
}

// TestAccessAttrs checks the states, properties and relations given GTK,
// in the order of their keys, which diffAttrs merges by.
func TestAccessAttrs(t *testing.T) {
	all := ^platform.AccessStates(0)
	for r := range platform.AccessRole(platform.RoleForm + 1) {
		for _, states := range []platform.AccessStates{0, all} {
			n := platform.AccessNode{Role: r, States: states, Label: "a", Description: "b", Value: "c", Placeholder: "d",
				KeyShortcuts: "e", RoleDescription: "f", Level: 2, Max: 10, Now: 3, PosInSet: 1, SetSize: 2, RowCount: 3,
				ColCount: 4, RowIndex: 5, ColIndex: 6, RowSpan: 2, ColSpan: 2, Controls: []uint64{1},
				DescribedBy: []uint64{2}, ErrorMessage: []uint64{3}, AutoComplete: platform.AutoCompleteList,
				HasPopup: platform.PopupMenu}
			list := accessAttrs(&n, nil)
			if !slices.IsSortedFunc(list, func(a, b accessAttr) int { return int(a.key) - int(b.key) }) ||
				len(slices.CompactFunc(slices.Clone(list), func(a, b accessAttr) bool { return a.key == b.key })) != len(list) {
				t.Errorf("%v: attributes out of order: %v", r, list)
			}
		}
	}

	check := func(name string, n, parent platform.AccessNode, want map[uint16]accessValue, absent ...uint16) {
		t.Helper()
		got := attrsOf(&n, &parent)
		for k, v := range want {
			if g, ok := got[k]; !ok || !g.equal(v) {
				t.Errorf("%s: %#x is %+v (%v), want %+v", name, k, g, ok, v)
			}
		}
		for _, k := range absent {
			if _, ok := got[k]; ok {
				t.Errorf("%s: has %#x", name, k)
			}
		}
	}
	st, pr, rl := func(w int) uint16 { return attrKey(attrState, w) }, func(w int) uint16 { return attrKey(attrProp, w) },
		func(w int) uint16 { return attrKey(attrRel, w) }
	none := platform.AccessNode{}
	check("a check box mixed", platform.AccessNode{Role: platform.RoleCheckBox, States: platform.AccessMixed}, none,
		map[uint16]accessValue{st(stateChecked): {i: tristateMixed}})
	check("a check box unchecked", platform.AccessNode{Role: platform.RoleCheckBox}, none,
		map[uint16]accessValue{st(stateChecked): {i: 0}})
	check("a button", platform.AccessNode{Role: platform.RoleButton}, none, nil, st(stateChecked), st(stateSelected))
	check("a toggle button on", platform.AccessNode{Role: platform.RoleToggleButton, States: platform.AccessChecked}, none,
		map[uint16]accessValue{st(statePressed): {i: 1}}, st(stateChecked))
	check("a tab chosen", platform.AccessNode{Role: platform.RoleTab, States: platform.AccessChecked}, none,
		map[uint16]accessValue{st(stateSelected): {i: 1}}, st(stateChecked))
	check("a row not chosen", platform.AccessNode{Role: platform.RoleRow, States: platform.AccessSelectable}, none,
		map[uint16]accessValue{st(stateSelected): {i: 0}})
	check("a row nothing chooses", platform.AccessNode{Role: platform.RoleRow}, none, nil, st(stateSelected))
	check("a slider", platform.AccessNode{Role: platform.RoleSlider, Min: 0, Max: 100, Now: 30, Value: "30 percent"}, none,
		map[uint16]accessValue{pr(propOrientation): {i: 0}, pr(propValueMax): {f: 100}, pr(propValueMin): {f: 0},
			pr(propValueNow): {f: 30}, pr(propValueText): {s: "30 percent"}})
	check("a progress of unknown length", platform.AccessNode{Role: platform.RoleProgress, Min: 0, Max: 1, Now: -1}, none,
		map[uint16]accessValue{pr(propValueMax): {f: 1}}, pr(propValueNow), pr(propOrientation))
	check("a vertical toolbar", platform.AccessNode{Role: platform.RoleToolbar, States: platform.AccessVertical}, none,
		map[uint16]accessValue{pr(propOrientation): {i: 1}})
	check("a multiline text field", platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessMultiline | platform.AccessReadOnly}, none,
		map[uint16]accessValue{pr(propMultiLine): {i: 1}, pr(propReadOnly): {i: 1}})
	check("a text field valid", platform.AccessNode{Role: platform.RoleTextField, ErrorMessage: []uint64{4}, DescribedBy: []uint64{5}}, none,
		nil, rl(relErrorMessage), st(stateInvalid), rl(6)) // 6: described-by, never given
	check("a text field invalid", platform.AccessNode{Role: platform.RoleTextField, States: platform.AccessInvalid, ErrorMessage: []uint64{4}}, none,
		map[uint16]accessValue{st(stateInvalid): {i: 1}, rl(relErrorMessage): {refs: []uint64{4}}})
	check("a cell in a row", platform.AccessNode{Role: platform.RoleCell, ColIndex: 3},
		platform.AccessNode{Role: platform.RoleRow, RowIndex: 7},
		map[uint16]accessValue{rl(relColIndex): {i: 3}, rl(relRowIndex): {i: 7}}, rl(relColSpan))
	check("a grid", platform.AccessNode{Role: platform.RoleGrid, RowCount: 10001, ColCount: 3, States: platform.AccessMultiselectable}, none,
		map[uint16]accessValue{rl(relRowCount): {i: 10001}, rl(relColCount): {i: 3}, pr(propMultiSelectable): {i: 1}})
	check("a sorted header", platform.AccessNode{Role: platform.RoleColumnHeader, States: platform.AccessSortDescending}, none,
		map[uint16]accessValue{pr(propSort): {i: 2}})
	check("a menu button", platform.AccessNode{Role: platform.RoleMenuButton}, none,
		map[uint16]accessValue{pr(propHasPopup): {i: 1}})
	check("a disclosure", platform.AccessNode{Role: platform.RoleDisclosure}, none,
		map[uint16]accessValue{st(stateExpanded): {i: 0}})
}

// TestDiffAttrs checks that only what changed goes to GTK, with the
// references to elements made anew.
func TestDiffAttrs(t *testing.T) {
	a := func(key uint16, v accessValue) accessAttr { return accessAttr{key, v} }
	old := []accessAttr{a(1, accessValue{i: 1}), a(2, accessValue{s: "x"}), a(5, accessValue{refs: []uint64{7}}), a(9, accessValue{f: 1})}
	now := []accessAttr{a(1, accessValue{i: 1}), a(3, accessValue{i: 2}), a(5, accessValue{refs: []uint64{7}}), a(9, accessValue{f: 2})}
	set, reset := diffAttrs(old, now, func(uint64) bool { return false })
	if keys := func() (k []uint16) {
		for _, s := range set {
			k = append(k, s.key)
		}
		return k
	}(); !slices.Equal(keys, []uint16{3, 9}) || !slices.Equal(reset, []uint16{2}) {
		t.Errorf("set %v, reset %v", set, reset)
	}
	set, _ = diffAttrs(old, now, func(id uint64) bool { return id == 7 })
	if !slices.ContainsFunc(set, func(s accessAttr) bool { return s.key == 5 }) {
		t.Errorf("the reference to an element made anew not sent again: %v", set)
	}
	if set, reset := diffAttrs(nil, now, nil); len(set) != len(now) || len(reset) != 0 {
		t.Errorf("from nothing: set %v, reset %v", set, reset)
	}
	nan := accessValue{f: math.NaN()}
	if !nan.equal(nan) {
		t.Error("NaN differs from itself")
	}
}

func TestTextChange(t *testing.T) {
	for _, c := range []struct {
		old, now        string
		start, del, ins int
	}{
		{"", "", 0, 0, 0},
		{"Ada", "Ada", 3, 0, 0},
		{"Ada", "Adam", 3, 0, 1},
		{"Grace", "Gace", 1, 1, 0},
		{"18:24:51", "18:24:52", 7, 1, 1},
		{"aaa", "aa", 2, 1, 0},
		{"", "héllo", 0, 0, 5},
		{"héllo", "", 0, 5, 0},
	} {
		start, del, ins := textChange([]rune(c.old), []rune(c.now))
		if start != c.start || del != c.del || ins != c.ins {
			t.Errorf("%q → %q: %d, -%d, +%d; want %d, -%d, +%d", c.old, c.now, start, del, ins, c.start, c.del, c.ins)
		}
	}
}

func TestSegment(t *testing.T) {
	r := []rune("one two  three\nfour")
	for _, c := range []struct {
		offset, granularity, start, end int
	}{
		{0, 0, 0, 1},
		{19, 0, 19, 19},
		{0, 1, 0, 4},
		{5, 1, 4, 9},
		{8, 1, 4, 9},
		{10, 1, 9, 15},
		{2, 3, 0, 15},
		{16, 3, 15, 19},
		{16, 4, 15, 19},
	} {
		if s, e := segment(r, c.offset, c.granularity); s != c.start || e != c.end {
			t.Errorf("segment(%d, %d) = %d, %d, want %d, %d", c.offset, c.granularity, s, e, c.start, c.end)
		}
	}
}

func TestSpanAndRuns(t *testing.T) {
	if a, b := span(2, math.MaxUint32, 5); a != 2 || b != 5 {
		t.Errorf("span to the end: %d, %d", a, b)
	}
	if a, b := span(7, 3, 5); a != 5 || b != 5 {
		t.Errorf("span past the end: %d, %d", a, b)
	}
	runs := []platform.AccessTextRun{{Start: 2, End: 4, Weight: 700}, {Start: 6, End: 8, Italic: true}}
	for _, c := range []struct {
		i, start, end int
		bold          bool
	}{{0, 0, 2, false}, {3, 2, 4, true}, {5, 4, 6, false}, {9, 8, 10, false}} {
		run, s, e := textRunAt(runs, c.i, 10)
		if s != c.start || e != c.end || (run.Weight == 700) != c.bold {
			t.Errorf("run at %d: %+v %d-%d", c.i, run, s, e)
		}
	}
	names, values := textAttributes(platform.AccessTextRun{Weight: 700, Italic: true, Size: 16, Color: [4]uint8{255, 0, 0, 255}})
	got := map[string]string{}
	for i := range names {
		got[names[i]] = values[i]
	}
	for k, v := range map[string]string{"weight": "700", "style": "italic", "size": "12", "fg-color": "65535,0,0", "underline": "none"} {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["bg-color"]; ok {
		t.Error("a background without color")
	}
	if n := utf16Len([]rune("a😀b")); n != 4 {
		t.Errorf("utf16Len: %d", n)
	}
}
