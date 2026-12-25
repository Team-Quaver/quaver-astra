//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestTrayPixmapByteOrder checks that IconPixmap's pixels are ARGB32 in
// network byte order, not premultiplied: alpha, red, green, blue.
func TestTrayPixmapByteOrder(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{0x11, 0x22, 0x33, 0x44})
	src.SetNRGBA(1, 0, color.NRGBA{0xaa, 0xbb, 0xcc, 0xff})
	px, err := trayPixmaps(encodePNG(t, src), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(px) != 1 || px[0].w != 2 || px[0].h != 1 {
		t.Fatalf("pixmaps %+v, want one of 2×1", px)
	}
	if want := []byte{0x44, 0x11, 0x22, 0x33, 0xff, 0xaa, 0xbb, 0xcc}; !bytes.Equal(px[0].argb, want) {
		t.Errorf("pixels % x, want % x", px[0].argb, want)
	}

	white, err := trayPixmaps(encodePNG(t, src), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x44, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}; !bytes.Equal(white[0].argb, want) {
		t.Errorf("white pixels % x, want % x", white[0].argb, want)
	}
}

// TestTrayPixmapSizes checks that an icon gives the panel its image and
// the smaller sizes panels draw at, keeping its aspect, and no image
// larger than trayPixmapMax.
func TestTrayPixmapSizes(t *testing.T) {
	sizes := func(w, h int) [][2]int32 {
		px, err := trayPixmaps(encodePNG(t, image.NewNRGBA(image.Rect(0, 0, w, h))), false)
		if err != nil {
			t.Fatal(err)
		}
		var out [][2]int32
		for _, p := range px {
			if len(p.argb) != int(4*p.w*p.h) {
				t.Errorf("a %d×%d pixmap has %d bytes", p.w, p.h, len(p.argb))
			}
			out = append(out, [2]int32{p.w, p.h})
		}
		return out
	}
	if got, want := sizes(32, 32), [][2]int32{{16, 16}, {22, 22}, {24, 24}, {32, 32}}; !slices.Equal(got, want) {
		t.Errorf("32×32: %v, want %v", got, want)
	}
	if got, want := sizes(44, 22), [][2]int32{{16, 8}, {22, 11}, {24, 12}, {32, 16}, {44, 22}}; !slices.Equal(got, want) {
		t.Errorf("44×22: %v, want %v", got, want)
	}
	got := sizes(512, 512)
	if last := got[len(got)-1]; last != [2]int32{trayPixmapMax, trayPixmapMax} {
		t.Errorf("512×512: largest %v, want %d", last, trayPixmapMax)
	}
	if _, err := trayPixmaps([]byte("not a png"), false); err == nil {
		t.Error("an image that is no PNG gave pixmaps")
	}
}

type trayTestHandler struct {
	clicks, rightClicks, opens int
	changed, willOpen          func()
}

func (h *trayTestHandler) Clicked()              { h.clicks++ }
func (h *trayTestHandler) RightClicked()         { h.rightClicks++ }
func (h *trayTestHandler) MenuWillOpen() {
	h.opens++
	if h.willOpen != nil {
		h.willOpen()
	}
}
func (h *trayTestHandler) FileDragOver(bool)     {}
func (h *trayTestHandler) FilesDropped([]string) {}
func (h *trayTestHandler) VisibleChanged(bool)   {}
func (h *trayTestHandler) AppearanceChanged() {
	if h.changed != nil {
		h.changed()
	}
}

// TestTrayTemplateAppearance checks the image a tray gives the panel: a
// template turns white before the callback, then returns to the original
// black; an image in color is unchanged in either scheme.
func TestTrayTemplateAppearance(t *testing.T) {
	for _, template := range []bool{true, false} {
		src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		ink := color.NRGBA{40, 90, 140, 102}
		if template {
			ink = color.NRGBA{A: 102}
		}
		src.SetNRGBA(0, 0, ink)
		data := encodePNG(t, src)
		tr := &tray{}
		var observed [][]byte
		tr.h = &trayTestHandler{changed: func() { observed = append(observed, tr.pixmaps[0].argb) }}
		if err := tr.SetImage(data, template); err != nil {
			t.Fatal(err)
		}
		tr.appearanceChanged(true)
		tr.appearanceChanged(true) // no duplicate callback
		tr.appearanceChanged(false)
		original := []byte{ink.A, ink.R, ink.G, ink.B}
		dark := original
		if template {
			dark = []byte{ink.A, 255, 255, 255}
		}
		if len(observed) != 2 || !bytes.Equal(observed[0], dark) || !bytes.Equal(observed[1], original) {
			t.Errorf("template=%v: callbacks saw % x, want [% x % x]", template, observed, dark, original)
		}
		if !bytes.Equal(tr.image, data) {
			t.Errorf("template=%v: original image was not kept", template)
		}
	}
}

// TestTrayDeduplicatesImage checks that setting the image the icon shows
// decodes nothing again, while a new image or a template's re-tint does.
func TestTrayDeduplicatesImage(t *testing.T) {
	tr := &tray{}
	data := encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	if err := tr.SetImage(data, true); err != nil {
		t.Fatal(err)
	}
	first := &tr.pixmaps[0]
	if err := tr.SetImage(bytes.Clone(data), true); err != nil {
		t.Fatal(err)
	}
	if &tr.pixmaps[0] != first {
		t.Error("the same image was decoded again")
	}
	tr.appearanceChanged(true)
	if &tr.pixmaps[0] == first {
		t.Error("a template was not re-tinted for a dark desktop")
	}
}

// TestTrayDeduplicatesSetters checks that setting the title or the
// tooltip the icon has already tells the panel nothing, while a change
// tells it, as each signal costs every panel a call back for the item's
// properties.
func TestTrayDeduplicatesSetters(t *testing.T) {
	oldEmit, oldString, oldTuple := gDBusConnectionEmitSignal, gVariantNewString, gVariantNewTuple
	t.Cleanup(func() { gDBusConnectionEmitSignal, gVariantNewString, gVariantNewTuple = oldEmit, oldString, oldTuple })
	var signals []string
	gDBusConnectionEmitSignal = func(_ ptr, _, _, _, signal *byte, _ ptr, _ *ptr) bool {
		signals = append(signals, goStr(ptr(unsafe.Pointer(signal))))
		return true
	}
	gVariantNewString = func(*byte) ptr { return 1 }
	gVariantNewTuple = func(unsafe.Pointer, uintptr) ptr { return 1 }
	tr := &tray{conn: 1}
	tr.SetTitle("1.2 MB/s")
	tr.SetTitle("1.2 MB/s")
	tr.SetToolTip("Connected")
	tr.SetToolTip("Connected")
	if want := []string{"XAyatanaNewLabel", "NewTitle", "NewToolTip"}; !slices.Equal(signals, want) {
		t.Fatalf("signals %q, want %q", signals, want)
	}
	signals = nil
	tr.SetTitle("")
	tr.SetToolTip("Away")
	if want := []string{"XAyatanaNewLabel", "NewTitle", "NewToolTip"}; !slices.Equal(signals, want) {
		t.Errorf("changes told %q, want %q", signals, want)
	}
}

// trayTestMenu is a menu of every kind of item.
func trayTestMenu(t *testing.T) *platform.Menu {
	item := func(id int, label string) *platform.MenuItem {
		return &platform.MenuItem{ID: id, Label: label, Enabled: true, Visible: true}
	}
	open := item(1, "Open_File")
	open.Accelerator = "Ctrl+Shift+O"
	sep := &platform.MenuItem{ID: 2, Type: platform.MenuItemSeparator, Enabled: true, Visible: true}
	check := item(3, "Check")
	check.Type, check.Checked = platform.MenuItemCheckbox, true
	radio := item(4, "Radio")
	radio.Type = platform.MenuItemRadio
	off := item(5, "Off")
	off.Enabled = false
	hidden := item(6, "Hidden")
	hidden.Visible = false
	more := item(7, "More")
	more.Submenu = &platform.Menu{Items: []*platform.MenuItem{item(8, "Inner")}}
	icon := item(9, "Icon")
	icon.Icon = &platform.MenuIcon{PNG: encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 64, 32)))}
	return &platform.Menu{Items: []*platform.MenuItem{open, sep, check, radio, off, hidden, more, icon}}
}

// TestDBusMenuProperties checks the properties a panel reads of each kind
// of item, defaults left out.
func TestDBusMenuProperties(t *testing.T) {
	var m dbusMenu
	m.set(trayTestMenu(t))
	props := func(id int) map[string]any { return m.nodes[m.ids[id]].props }
	for _, tc := range []struct {
		id   int
		want map[string]any
	}{
		{1, map[string]any{"label": "Open__File", "shortcut": [][]string{{"Control", "Shift", "o"}}}},
		{2, map[string]any{"type": "separator"}},
		{3, map[string]any{"label": "Check", "toggle-type": "checkmark", "toggle-state": int32(1)}},
		{4, map[string]any{"label": "Radio", "toggle-type": "radio", "toggle-state": int32(0)}},
		{5, map[string]any{"label": "Off", "enabled": false}},
		{6, map[string]any{"label": "Hidden", "visible": false}},
		{7, map[string]any{"label": "More", "children-display": "submenu"}},
		{8, map[string]any{"label": "Inner"}},
	} {
		if got := props(tc.id); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("item %d: %v, want %v", tc.id, got, tc.want)
		}
	}
	icon, ok := props(9)["icon-data"].([]byte)
	if !ok {
		t.Fatal("the item of an icon has no icon-data")
	}
	img, err := png.Decode(bytes.NewReader(icon))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 2*platform.MenuIconSize || b.Dy() != platform.MenuIconSize {
		t.Errorf("the icon is %v, want it fit to %d pixels", b, 2*platform.MenuIconSize)
	}
	if root := m.nodes[0]; len(root.children) != 8 || len(m.nodes[m.ids[7]].children) != 1 {
		t.Errorf("the root has %d items, More %d; want 8 and 1", len(root.children), len(m.nodes[m.ids[7]].children))
	}
}

// TestDBusMenuStableIDs checks that an item keeps its number across
// layouts while it is in the menu, that the revision grows, and that the
// numbers of items gone are forgotten.
func TestDBusMenuStableIDs(t *testing.T) {
	var m dbusMenu
	spec := trayTestMenu(t)
	m.set(spec)
	rev, ids := m.revision, m.ids
	open, check := ids[1], ids[3]
	spec.Items = append([]*platform.MenuItem{{ID: 50, Label: "New", Enabled: true, Visible: true}}, spec.Items[2:]...)
	m.set(spec)
	if m.revision <= rev {
		t.Errorf("revision %d after %d", m.revision, rev)
	}
	if m.ids[3] != check {
		t.Errorf("the check item went from %d to %d", check, m.ids[3])
	}
	if _, ok := m.ids[1]; ok {
		t.Error("an item gone keeps its number")
	}
	if m.ids[50] == open || m.ids[50] == 0 {
		t.Errorf("the new item got number %d (the item gone had %d)", m.ids[50], open)
	}
	// The same item twice: two numbers.
	twice := &platform.MenuItem{ID: 60, Label: "Twice", Enabled: true, Visible: true}
	m.set(&platform.Menu{Items: []*platform.MenuItem{twice, twice}})
	if root := m.nodes[0]; len(root.children) != 2 || root.children[0] == root.children[1] {
		t.Errorf("an item shown twice has numbers %v", root.children)
	}
}

// TestDBusMenuUpdate checks the properties an update changes and those it
// removes, and that a change of kind takes a new layout.
func TestDBusMenuUpdate(t *testing.T) {
	var m dbusMenu
	m.set(trayTestMenu(t))
	off := m.ids[5]
	changed, removed, layout := m.update(&platform.MenuItem{ID: 5, Label: "On", Enabled: true, Visible: true})
	if layout || !slices.Equal(changed, []int32{off}) || !slices.Equal(removed[off], []string{"enabled"}) {
		t.Errorf("enabling: changed %v, removed %v, layout %v", changed, removed, layout)
	}
	if got := m.nodes[off].props["label"]; got != "On" {
		t.Errorf("the label is %v, want On", got)
	}
	if !m.spec.Items[4].Enabled {
		t.Error("the snapshot kept the old state")
	}
	if changed, _, _ := m.update(&platform.MenuItem{ID: 5, Label: "On", Enabled: true, Visible: true}); len(changed) != 0 {
		t.Errorf("an update changing nothing changed %v", changed)
	}
	rev := m.revision
	if _, _, layout := m.update(&platform.MenuItem{ID: 5, Type: platform.MenuItemSeparator, Enabled: true, Visible: true}); !layout || m.revision == rev {
		t.Errorf("a new kind: layout %v, revision %d after %d", layout, m.revision, rev)
	}
}

// useTrays gives a test trays of its own.
func useTrays(t *testing.T) {
	old := trays
	trays.byID, trays.count = map[int]*tray{}, 0
	t.Cleanup(func() { trays = old })
}

// TestTrayName checks the IDs icons are made with: an icon of an ID is
// named after the program and the ID, whatever the process, another icon
// of that ID takes a number (#1835), and an icon of no ID is named after
// the program and its number among the app's icons, whatever the
// process, so that it too stays across launches.
func TestTrayName(t *testing.T) {
	useTrays(t)
	if got := trayName("main", "notes", 1); got != "notes-main" {
		t.Errorf("an icon of ID main is %q, want notes-main", got)
	}
	trays.byID[1] = &tray{id: 1, name: "notes-main"}
	if got := trayName("main", "notes", 2); got != "notes-main-2" {
		t.Errorf("a second icon of ID main is %q, want notes-main-2", got)
	}
	trays.byID[2] = &tray{id: 2, name: "notes-main-2"}
	if got := trayName("main", "notes", 3); got != "notes-main-3" {
		t.Errorf("a third icon of ID main is %q, want notes-main-3", got)
	}
	if got := trayName("main", "", 3); got != "mygo-main" {
		t.Errorf("an icon of ID main with no program name is %q, want mygo-main", got)
	}
	if got := trayName("", "notes", 4); got != "notes-4" {
		t.Errorf("an icon of no ID is %q, want notes-4", got)
	}
	if got := trayName("", "", 4); got != "mygo-4" {
		t.Errorf("an icon of no ID with no program name is %q, want mygo-4", got)
	}
	trays.byID[3] = &tray{id: 3, name: "notes-5"} // an icon of ID 5
	if got := trayName("", "notes", 5); got != "notes-5-2" {
		t.Errorf("an icon of no ID whose name an icon of an ID has is %q, want notes-5-2", got)
	}
}

// Two apps in containers of their own can share a PID on one session bus:
// the icons' names hold their connections' unique names, valid elements of
// a bus name, after the PID and the icon's number panels look for.
func TestTrayBusName(t *testing.T) {
	for _, tc := range []struct {
		unique, want string
	}{
		{":1.42", "org.kde.StatusNotifierItem-2-1-1_42"},
		{":1.1337", "org.kde.StatusNotifierItem-2-1-1_1337"},
		{"", "org.kde.StatusNotifierItem-2-1"},
	} {
		if got := trayBusName(2, 1, tc.unique); got != tc.want {
			t.Errorf("trayBusName(%q) = %q, want %q", tc.unique, got, tc.want)
		}
	}
	if trayBusName(2, 1, ":1.42") == trayBusName(2, 1, ":1.43") {
		t.Error("two connections of the same PID and icon have the same name")
	}
}
