package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// testMenuIcon is a menu icon of a PNG image, as mygo.NewMenuIcon makes.
type testMenuIcon struct{ p *platform.MenuIcon }

func (ic *testMenuIcon) PlatformMenuIcon() *platform.MenuIcon {
	if ic == nil {
		return nil
	}
	return ic.p
}

// squareIcon returns an icon of a 32-pixel square of c.
func squareIcon(t *testing.T, c color.NRGBA, template bool) *testMenuIcon {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return &testMenuIcon{&platform.MenuIcon{PNG: b.Bytes(), Template: template}}
}

// TestMenuItemIcon: an item's icon goes to the system's menu, and a menu
// drawn in the window draws it, a template one in the item's IconColor
// or its text's color, highlighted.
func TestMenuItemIcon(t *testing.T) {
	flag := squareIcon(t, color.NRGBA{R: 255, A: 255}, false)
	trash := squareIcon(t, color.NRGBA{A: 255}, true)
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Label("Area").ContextMenu(func(m *Menu) {
			m.Item("Flag").Icon(flag)
			m.Item("Plain")
			m.Item("Nil").Icon((*testMenuIcon)(nil))
			m.Item("Trash").Icon(trash).IconColor(style.RGB(0, 0, 255))
		})
	}, 400, 400)
	tt.RightClick("Area")
	items := tt.SystemMenu().Items
	if items[0].Icon != flag.p || items[1].Icon != nil || items[2].Icon != nil || items[3].Icon != trash.p {
		t.Errorf("the icons shown are %p, %p, %p and %p", items[0].Icon, items[1].Icon, items[2].Icon, items[3].Icon)
	}
	tt.CloseMenu()

	tt.SetSystemMenus(false)
	tt.RightClickAt(Point{20, 20})
	tt.Advance(time.Second) // past the menu's fade
	icon := func(label string) Point {
		r := box(t, tt, label)
		// The icon is after the row's padding of 8, 16 wide.
		return Point{r.X + 8 + 8, r.Y + r.H/2}
	}
	if c := pixel(tt, icon("Flag")); c.R < 200 || c.G > 60 || c.B > 60 {
		t.Errorf("the flag is %v, want red", c)
	}
	if c := pixel(tt, icon("Trash")); c.B < 200 || c.R > 60 || c.G > 60 {
		t.Errorf("the trash can is %v, want its IconColor, blue", c)
	}
	// Plain is lined up with the items with an icon: the label after it.
	if p, f := box(t, tt, "Plain"), box(t, tt, "Flag"); tt.find("Plain") == 0 || p.X != f.X {
		t.Errorf("Plain's row at %v, Flag's at %v", p, f)
	}
	// Highlighted, the template takes the highlight's text color.
	tt.Hover("Trash")
	want := tt.e.theme.Resolve(style.Palette.AccentText)
	if c := pixel(tt, icon("Trash")); absDiff(c.R, want.R) > 40 || absDiff(c.G, want.G) > 40 || absDiff(c.B, want.B) > 40 {
		t.Errorf("the highlighted trash can is %v, want %v", c, want)
	}
}

// TestMenuItemContent: an item's content shows in place of its label,
// following its highlight, while assistive technology reads its label.
func TestMenuItemContent(t *testing.T) {
	var lit []bool
	chose := 0
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Label("Area").PopoverMenu(func(m *Menu) {
			m.Item("Download").Trailing("40%").Content(func(x MenuItemContent) {
				Text(func() string {
					lit = append(lit, x.Highlighted.Get())
					if x.Highlighted.Get() {
						return "Downloading…"
					}
					return "Download file"
				})
			}).OnClick(func() { chose++ })
			m.Item("Other")
		})
	}, 400, 400)
	tt.RightClickAt(Point{20, 20})
	if !tt.HasText("Download file") || tt.HasText("Download") && slices.Contains(shownTexts(tt), "Download") {
		t.Fatalf("the content does not show in place of the label: %q", shownTexts(tt))
	}
	if n, ok := accessNodeOf(tt, "Download"); !ok || n.Role != platform.RoleMenuItem {
		t.Errorf("assistive technology does not read the item's label: %+v", n)
	}
	tt.Hover("Downloading…")
	tt.Hover("Download file")
	if !tt.HasText("Downloading…") {
		t.Errorf("highlighted, the content shows %q (%v)", shownTexts(tt), lit)
	}
	tt.Click("Downloading…")
	if chose != 1 {
		t.Errorf("a press on the content chose it %d times", chose)
	}
}

// TestMenuItemOnHighlight: an item hears it take the highlight and lose
// it, as the pointer and the keys move, the menu closes or the item is
// chosen.
func TestMenuItemOnHighlight(t *testing.T) {
	var told []string
	var chose []string
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Label("Area").PopoverMenu(func(m *Menu) {
			for _, th := range []string{"Light", "Dark"} {
				m.Item(th).OnHighlight(func(on bool) {
					if on {
						told = append(told, "+"+th)
					} else {
						told = append(told, "-"+th)
					}
				}).OnClick(func() { chose = append(chose, th) })
			}
		})
	}, 400, 400)
	tt.RightClickAt(Point{20, 20})
	tt.Hover("Light")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEscape)
	if want := []string{"+Light", "-Light", "+Dark", "-Dark"}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	told = nil
	tt.RightClickAt(Point{20, 20})
	tt.Hover("Dark")
	tt.Click("Dark")
	if want := []string{"+Dark", "-Dark"}; !slices.Equal(told, want) || !slices.Equal(chose, []string{"Dark"}) {
		t.Errorf("told %q, chose %q", told, chose)
	}
}

// TestMenuItemID: the row of an item with an ID is keyed by it, and a
// menu shown anew, as a combobox's options, keeps the highlight on the
// item of its ID.
func TestMenuItemID(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Label("Area")
	}, 400, 400)
	m := &Menu{}
	m.Item("Sync 3 files").ID("sync")
	m.Item("Quit").ID("quit")
	dm := &drawnMenu{c: tt.e.ctx, m: m}
	dm.l = layer{flags: layerOutside | layerEscape, at: Rect{20, 20, 0, 0}}
	handle(func() { dm.show(false) })
	tt.Frame()
	row := tt.find("Sync 3 files")
	if x := tt.e.ext[row]; x == nil || x.key != "sync" {
		t.Fatalf("the row is not keyed by the item's ID")
	}
	tt.Hover("Quit")
	// The keys move it, the pointer resting elsewhere.
	tt.MoveTo(Point{390, 390})
	m = &Menu{}
	m.Item("Sync 4 files").ID("sync")
	m.Item("Log out")
	m.Item("Quit").ID("quit")
	handle(func() { dm.setMenu(m, -1) })
	tt.Frame()
	if hi := dm.hi.Peek(); hi != 2 {
		t.Errorf("the highlight is on item %d, want Quit's, 2", hi)
	}
}

// editClient is a text taking the menus' commands, with something
// selected or not.
type editClient struct {
	selected bool
	did      []string
}

func (c *editClient) InsertText(string, bool, int, int)   {}
func (c *editClient) Compose(string, int, bool, int, int) {}
func (c *editClient) EndComposition()                     {}
func (c *editClient) TextInputState() TextInputState      { return TextInputState{} }
func (c *editClient) Command(name string, run bool) bool {
	on := c.selected || name == "paste" || name == "selectAll" || name == "undo"
	if run && on {
		c.did = append(c.did, name)
	}
	return on
}

// TestMenuEditItems: EditItems adds the editing items of the text the
// menu opened on, as its platform's text fields have them, enabled as
// their commands would act, and choosing one does its command.
func TestMenuEditItems(t *testing.T) {
	ed := &editClient{}
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(200), style.Height(100)).Label("Editor").TextClient(ed).ContextMenu(func(m *Menu) {
				m.EditItems()
				m.Separator()
				m.Item("Insert Date")
			})
			Box().Style(style.Width(200), style.Height(100)).Label("Plain").ContextMenu(func(m *Menu) {
				m.EditItems()
				m.Item("Only")
			})
		})
	}, 400, 400)
	tt.RightClick("Editor")
	menu := tt.SystemMenu()
	if menu == nil {
		t.Fatal("no menu")
	}
	var labels []string
	enabled := map[string]bool{}
	for _, it := range menu.Items {
		if it.Type == platform.MenuItemSeparator {
			labels = append(labels, "-")
			continue
		}
		labels = append(labels, it.Label)
		enabled[it.Label] = it.Enabled
	}
	if !slices.Contains(labels, "Copy") || !slices.Contains(labels, "Select All") || labels[len(labels)-1] != "Insert Date" {
		t.Fatalf("the menu is %q", labels)
	}
	if enabled["Copy"] || enabled["Cut"] || !enabled["Paste"] {
		t.Errorf("with nothing selected, enabled %v", enabled)
	}
	tt.ChooseMenuItem("Select All")
	if !slices.Equal(ed.did, []string{"selectAll"}) {
		t.Errorf("did %q", ed.did)
	}
	tt.RightClick("Plain")
	if got := tt.Menu(); !slices.Equal(got, []string{"Only"}) {
		t.Errorf("a menu on no text: %q", got)
	}
}

// TestMenuPressDragRelease: pressing a menu button opens its menu, and
// releasing the button on an item chooses it, as does a context menu's
// secondary button; a click leaves the menu open.
func TestMenuPressDragRelease(t *testing.T) {
	var chose []string
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(20), style.Align(style.Start)).Children(func() {
			PopoverMenuButton("File", func(m *Menu) {
				m.Item("New").OnClick(func() { chose = append(chose, "New") })
				m.Item("Open").OnClick(func() { chose = append(chose, "Open") })
			})
			Box().Style(style.Width(200), style.Height(60)).Label("Area").PopoverMenu(func(m *Menu) {
				m.Item("Copy").OnClick(func() { chose = append(chose, "Copy") })
			})
		})
	}, 400, 400)
	b := box(t, tt, "File")
	tt.PressButton(b.Center(), 0, 1)
	if !tt.HasText("Open") {
		t.Fatal("pressing the menu button opened no menu")
	}
	o := box(t, tt, "Open")
	tt.MoveTo(o.Center())
	tt.ReleaseButton(o.Center(), 0)
	if !slices.Equal(chose, []string{"Open"}) || tt.HasText("New") {
		t.Fatalf("released on Open: chose %q, menu shows %v", chose, tt.HasText("New"))
	}
	// A click opens it, and leaves it open; another closes it.
	tt.ClickAt(b.Center())
	if !tt.HasText("New") {
		t.Fatal("a click left no menu open")
	}
	tt.ClickAt(b.Center())
	if tt.HasText("New") {
		t.Fatal("a click on the button left its menu open")
	}
	// The secondary button pressed, dragged and released on an item.
	a := box(t, tt, "Area")
	tt.PressButton(Point{a.X + 10, a.Y + 10}, 1, 1)
	c := box(t, tt, "Copy")
	tt.MoveTo(c.Center())
	tt.ReleaseButton(c.Center(), 1)
	if !slices.Equal(chose, []string{"Open", "Copy"}) || tt.HasText("Copy") {
		t.Errorf("released on Copy: chose %q", chose)
	}
	// Released where it pressed, the menu stays.
	tt.RightClickAt(Point{a.X + 10, a.Y + 10})
	if !tt.HasText("Copy") {
		t.Error("a right-click left no menu open")
	}
}

// TestMenuAimsAtSubmenu: the pointer moving across the items of a menu
// toward the submenu open from it keeps the submenu, and the highlight
// where it is, until it rests on an item (#1916).
func TestMenuAimsAtSubmenu(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(600), style.Height(400)).Label("Area").PopoverMenu(func(m *Menu) {
			m.Item("Open")
			m.Submenu("Move to", func(m *Menu) {
				for _, f := range []string{"Desktop", "Documents", "Downloads", "Music", "Pictures"} {
					m.Item(f)
				}
			})
			m.Item("Copy")
			m.Item("Rename")
		})
	}, 600, 400)
	highlighted := func() []string {
		var out []string
		for _, n := range tt.Access().Nodes {
			if n.Role == platform.RoleMenuItem && tt.e.ext[nodeID(n.ID)] != nil && tt.e.style(nodeID(n.ID)).Background.IsSet() {
				out = append(out, n.Label)
			}
		}
		return out
	}
	openMoveTo := func() Point {
		t.Helper()
		for range 3 {
			tt.Key(0, KeyEscape)
		}
		tt.RightClickAt(Point{40, 40})
		mv := box(t, tt, "Move to")
		p := Point{mv.X + mv.W/2, mv.Y + mv.H/2}
		tt.MoveTo(p)
		if !tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Move to"}) {
			t.Fatalf("the submenu did not open on Move to: highlighted %q", highlighted())
		}
		return p
	}
	px := openMoveTo()
	mv, cp := box(t, tt, "Move to"), box(t, tt, "Copy")
	cx, cy := mv.X+mv.W-10, cp.Y+cp.H/2

	// Down and across onto Copy, toward the submenu: Copy takes no highlight.
	tt.MoveTo(Point{cx, cy})
	if !tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Move to"}) {
		t.Fatalf("crossing Copy toward the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	// Resting there, Copy takes it once the grace ends, and the submenu closes.
	// (Each frame moves the Tester's clock on by 16 ms.)
	tt.Advance(menuAimGrace - 40*time.Millisecond)
	if !tt.HasText("Desktop") {
		t.Fatal("the submenu closed before the grace ended")
	}
	tt.Advance(40 * time.Millisecond)
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Copy"}) {
		t.Fatalf("resting on Copy past the grace: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}

	// Moving on toward it, the grace starts over, and the pointer reaches it.
	px = openMoveTo()
	tt.MoveTo(Point{px.X + (cx-px.X)/2, cy - 2})
	tt.Advance(menuAimGrace / 2)
	tt.MoveTo(Point{cx, cy})
	tt.Advance(menuAimGrace * 3 / 4)
	if !tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Move to"}) {
		t.Fatalf("moving on toward the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
	tt.Hover("Documents")
	tt.Advance(time.Second)
	if !tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Move to", "Documents"}) {
		t.Fatalf("reaching the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}

	// Moving away from the submenu, the item under the pointer takes the
	// highlight at once.
	openMoveTo()
	tt.MoveTo(Point{mv.X + 10, cy})
	if tt.HasText("Desktop") || !slices.Equal(highlighted(), []string{"Copy"}) {
		t.Fatalf("moving away from the submenu: submenu shows %v, highlighted %q", tt.HasText("Desktop"), highlighted())
	}
}

// TestSubmenuRightToLeft: right to left, a submenu opens on the left of
// its menu, with room on both sides, as it opens on the right left to
// right.
func TestSubmenuRightToLeft(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		tt := NewTester(func() {
			Box().Style(style.Width(600), style.Height(400)).Label("Area").PopoverMenu(func(m *Menu) {
				m.Item("Open")
				m.Submenu("Move to", func(m *Menu) { m.Item("Desktop") })
			})
		}, 600, 400)
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		// The menu in the middle, with room for the submenu either side.
		x := float32(220)
		if rtl {
			x = 380
		}
		tt.RightClickAt(Point{x, 40})
		mv := box(t, tt, "Move to")
		tt.MoveTo(Point{mv.X + mv.W/2, mv.Y + mv.H/2})
		if !tt.HasText("Desktop") {
			t.Fatalf("rtl %v: the submenu did not open", rtl)
		}
		tt.Advance(time.Second)
		d := box(t, tt, "Desktop")
		if left := d.X+d.W <= mv.X; left != rtl {
			t.Errorf("rtl %v: the submenu's item at %v, its parent item at %v", rtl, d, mv)
		}
	}
}
