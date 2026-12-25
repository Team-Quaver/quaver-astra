package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestControlBases: the bases of the controls behave and read as their
// widgets, without a look.
func TestControlBases(t *testing.T) {
	clicks := 0
	agree, on := NewSignal(false), NewSignal(false)
	all := NewSignal(CheckMixed)
	vol := NewSignal(0.5)
	name := NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			ButtonBase().Label("Close").OnClick(func() { clicks++ }).Children(func() { Text("×") })
			CheckboxBase(agree).Children(func() { Text("Agree") })
			CheckboxStateBase(all).Label("All").Style(style.Width(20), style.Height(20))
			SwitchBase(on).Label("Wi-Fi").Style(style.Width(20), style.Height(20))
			SliderBase(vol, 0, 10).Label("Volume").Style(style.Width(100), style.Height(20))
			TextInputBase(name).Label("Name").Style(style.Width(100), style.Height(20))
		})
	}, 400, 400)
	read := func(label string) platform.AccessNode {
		t.Helper()
		n, ok := accessNodeOf(tt, label)
		if !ok {
			t.Fatalf("no %q in %+v", label, tt.accessTree().Nodes)
		}
		return n
	}
	if n := read("Close"); n.Role != platform.RoleButton || n.States&platform.AccessFocusable == 0 {
		t.Errorf("Close reads %+v", n)
	}
	tt.Focus("Close")
	tt.Key(0, KeySpace)
	tt.Click("Close")
	if clicks != 2 {
		t.Errorf("the button clicked %d times", clicks)
	}
	tt.Click("Agree")
	if n := read("Agree"); !agree.Peek() || n.Role != platform.RoleCheckBox || n.States&platform.AccessChecked == 0 {
		t.Errorf("agree %v, reads %+v", agree.Peek(), n)
	}
	if n := read("All"); n.States&platform.AccessMixed == 0 || n.States&platform.AccessChecked != 0 {
		t.Errorf("mixed reads %+v", n)
	}
	tt.Click("All")
	if n := read("All"); all.Peek() != CheckOn || n.States&platform.AccessMixed != 0 || n.States&platform.AccessChecked == 0 {
		t.Errorf("all %v, reads %+v", all.Peek(), n)
	}
	tt.Click("All")
	if all.Peek() != CheckOff {
		t.Errorf("all %v after a second click", all.Peek())
	}
	tt.Click("Wi-Fi")
	if n := read("Wi-Fi"); !on.Peek() || n.Role != platform.RoleSwitch {
		t.Errorf("on %v, reads %+v", on.Peek(), n)
	}
	tt.Focus("Volume")
	tt.Key(0, KeyEnd)
	if vol.Peek() != 10 {
		t.Errorf("End set %v", vol.Peek())
	}
	tt.Key(0, KeyPageDown)
	if n := read("Volume"); vol.Peek() != 9 || n.Role != platform.RoleSlider || n.Now != 9 || n.Max != 10 {
		t.Errorf("Page Down set %v, reads %+v", vol.Peek(), n)
	}
	tt.Focus("Name")
	tt.Type("Ada")
	if n := read("Name"); name.Peek() != "Ada" || n.Role != platform.RoleTextField {
		t.Errorf("typed %q, reads %+v", name.Peek(), n)
	}
}

// TestOverlayBases: PopoverBase, DialogBase, TooltipBase and AttachTo
// show their panels without a look, with their behavior.
func TestOverlayBases(t *testing.T) {
	pop, dlg := NewSignal(false), NewSignal(false)
	badge := NewSignal(true)
	var anchor, help Element
	tt := NewTester(func() {
		Column().Style(style.Padding(40), style.Gap(20), style.Align(style.Start)).Children(func() {
			anchor = Button("More")
			PopoverBase(anchor, pop, func(panel Element) {
				Text("Shared")
			}, Placement{Side: SideRight, Offset: 8})
			DialogBase(dlg, func(backdrop, panel Element) {
				panel.Style(style.Padding(10))
				Button("OK").OnClick(func() { dlg.Set(false) })
			})
			help = Button("Help")
			TooltipBase(help, "Opens the guide", func(tip Element) {
				Text("Guide ↗")
			})
			Show(badge, func() {
				AttachTo(help, Placement{Side: SideRight, Offset: 4}, func(panel Element) { Text("New") })
			})
		})
	}, 600, 400)
	// AttachTo puts its panel beside its target.
	if h, n := box(t, tt, "Help"), box(t, tt, "New"); n.X < h.X+h.W || n.Y > h.Y+h.H {
		t.Errorf("the attached panel at %v is not right of Help at %v", n, h)
	}
	badge.Set(false)
	tt.Frame()
	if tt.HasText("New") {
		t.Error("the attached panel stays after its Show")
	}
	pop.Set(true)
	tt.Frame()
	if m, s := box(t, tt, "More"), box(t, tt, "Shared"); s.X < m.X+m.W || !tt.HasText("Shared") {
		t.Errorf("the popover at %v is not right of More at %v", s, m)
	}
	tt.Key(0, KeyEscape)
	if pop.Peek() {
		t.Error("Escape left the popover open")
	}
	dlg.Set(true)
	tt.Frame()
	wantFocus(t, tt, "OK")
	if n, ok := accessNodeOf(tt, "More"); ok {
		t.Errorf("assistive technology sees %+v behind the dialog", n)
	}
	tt.Click("OK")
	if dlg.Peek() || tt.HasText("OK") {
		t.Error("the dialog stays")
	}
	// The tip shows its own content, and describes its anchor.
	tt.Hover("Help")
	tt.Advance(tooltipDelay)
	if !tt.HasText("Guide ↗") {
		t.Errorf("the tip did not show: %q", tt.Texts())
	}
	if n, _ := accessNodeOf(tt, "Help"); n.Description != "Opens the guide" {
		t.Errorf("Help is described as %q", n.Description)
	}
}

// TestMenuBase: a menu button opens its menu as the pointer goes down on
// it, the keys and the pointer move the focus among its items, and
// choosing one closes the menu and does what it does.
func TestMenuBase(t *testing.T) {
	open := NewSignal(false)
	wrap := NewSignal(false)
	size := NewSignal("M")
	var did []string
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			m := MenuBase(open)
			m.Trigger.Label("Actions").Children(func() { Text("⋯") })
			m.Popup(func(panel Element) {
				panel.Style(style.Padding(4))
				for _, a := range []string{"Copy", "Cut"} {
					m.Item().Label(a).OnClick(func() { did = append(did, a) }).Children(func() { Text(a) })
				}
				m.Item().Label("Delete").Disabled(true).Children(func() { Text("Delete") })
				m.Separator()
				m.CheckItem(wrap).Label("Wrap").Children(func() { Text("Wrap") })
				for _, s := range []string{"S", "M"} {
					m.RadioItem(size, s).Label("Size " + s).Children(func() { Text("Size " + s) })
				}
			})
		})
	}, 400, 400)
	tt.Click("Actions")
	if !open.Peek() || !tt.HasText("Copy") {
		t.Fatal("the menu did not open")
	}
	if n, _ := accessNodeOf(tt, "Actions"); n.Role != platform.RoleMenuButton || n.States&platform.AccessExpanded == 0 {
		t.Errorf("the trigger reads %+v", n)
	}
	tt.Hover("Cut")
	wantFocus(t, tt, "Cut")
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Wrap") // past Delete, disabled
	tt.Key(0, KeyEnter)
	if !wrap.Peek() || open.Peek() {
		t.Errorf("wrap %v, open %v", wrap.Peek(), open.Peek())
	}
	wantFocus(t, tt, "Actions")
	// The keys open it on its first item.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Copy")
	tt.Key(0, KeyS) // the first letters of a label
	wantFocus(t, tt, "Size S")
	tt.Key(0, KeySpace)
	if size.Peek() != "S" || open.Peek() {
		t.Errorf("size %q, open %v", size.Peek(), open.Peek())
	}
	// Pressed, dragged and released on an item.
	b := box(t, tt, "Actions")
	tt.PressButton(b.Center(), 0, 1)
	c := box(t, tt, "Cut")
	tt.MoveTo(c.Center())
	tt.ReleaseButton(c.Center(), 0)
	if !slices.Equal(did, []string{"Cut"}) || open.Peek() {
		t.Errorf("did %q, open %v", did, open.Peek())
	}
	// Escape closes it.
	tt.Click("Actions")
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the menu open")
	}
}

// TestMenuBaseWithoutElement: Element.MenuBase on an element that is not
// in a window does nothing, as the element's own methods do.
func TestMenuBaseWithoutElement(t *testing.T) {
	m := Element{}.MenuBase(NewSignal(false))
	m.Popup(func(Element) { t.Fatal("a detached menu made its panel") })
	m.Group(func(Element) { t.Fatal("a detached menu made its group") })
	m.Close()
	if m.Item().Valid() || m.CheckItem(NewSignal(false)).Valid() || m.Separator().Valid() || m.Submenu().Trigger.Valid() {
		t.Error("a detached menu made elements")
	}
}

// TestContextMenuBase: a context menu opens where its target is
// right-clicked, and for the menu key.
func TestContextMenuBase(t *testing.T) {
	open := NewSignal(false)
	var did []string
	tt := NewTester(func() {
		row := Row().Focusable().Label("Report").Style(style.Width(300), style.Height(100))
		m := ContextMenuBase(row, open)
		m.Popup(func(panel Element) {
			m.Item().Label("Rename").OnClick(func() { did = append(did, "Rename") }).Children(func() { Text("Rename") })
		})
	}, 400, 400)
	tt.RightClickAt(Point{50, 40})
	if r := box(t, tt, "Rename"); !open.Peek() || r.X < 50 || r.Y < 40 {
		t.Fatalf("the menu at %v is not at the pointer", r)
	}
	if n, _ := accessNodeOf(tt, "Rename"); n.Role != platform.RoleMenuItem {
		t.Errorf("the item reads %+v", n)
	}
	tt.Click("Rename")
	if !slices.Equal(did, []string{"Rename"}) || open.Peek() {
		t.Errorf("did %q, open %v", did, open.Peek())
	}
	tt.Focus("Report")
	tt.Key(0, KeyContextMenu)
	wantFocus(t, tt, "Rename")
}

// TestSelectBase: a select's options are a list box of options, the one
// chosen selected, which open on the choice; moving the focus among them
// lays out and shapes nothing.
func TestSelectBase(t *testing.T) {
	size := NewSignal(2)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBase(size)
			sel.Trigger.Label("Size").Children(func() { Text("Size") })
			sel.Popup(func(panel Element) {
				panel.Label("Sizes")
				for i, v := range []string{"Small", "Medium", "Large"} {
					sel.Item(i+1).Label(v).Style(style.Padding(4), style.Focused(style.Background(style.Palette.Accent))).
						Children(func() { Text(v) })
				}
			})
		})
	}, 400, 400)
	tt.Click("Size")
	wantFocus(t, tt, "Medium")
	if n, _ := accessNodeOf(tt, "Sizes"); n.Role != platform.RoleList {
		t.Errorf("the options' panel reads %+v", n)
	}
	for _, v := range []string{"Small", "Medium"} {
		n, _ := accessNodeOf(tt, v)
		selected := v == "Medium"
		if n.Role != platform.RoleListItem || n.States&platform.AccessSelectable == 0 || (n.States&platform.AccessSelected != 0) != selected {
			t.Errorf("%s reads %+v", v, n)
		}
	}
	before := tt.Stats()
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Large")
	if m, l := func() (a, b platform.AccessNode) {
		a, _ = accessNodeOf(tt, "Medium")
		b, _ = accessNodeOf(tt, "Large")
		return
	}(); m.States&platform.AccessSelected != 0 || l.States&platform.AccessSelected == 0 {
		t.Errorf("with the focus on Large, Medium reads %v and Large %v", m.States, l.States)
	}
	if d := tt.Stats(); d.Shaped != before.Shaped || d.Measured != before.Measured || d.Made != before.Made {
		t.Errorf("moving the focus shaped %d, measured %d, made %d", d.Shaped-before.Shaped, d.Measured-before.Measured, d.Made-before.Made)
	}
	tt.Key(0, KeyEnter)
	if size.Peek() != 3 || tt.HasText("Small") {
		t.Errorf("size %d, texts %q", size.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "Size")
}

// TestSelectHighlightRunsTwoOptions: moving the highlight of a select's
// options, by key or pointer, runs the bindings of the two options it
// moves between, however many there are (#3075).
func TestSelectHighlightRunsTwoOptions(t *testing.T) {
	moves := func(n int) (key, hover int) {
		options := make([]string, n)
		for i := range options {
			options[i] = fmt.Sprintf("Option %03d", i)
		}
		chosen := NewSignal(options[0])
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				Select(chosen, options).Label("Pick")
			})
		}, 400, 400)
		tt.Click("Pick")
		wantFocus(t, tt, "Option 000")
		before := tt.Stats()
		tt.Key(0, KeyDown)
		wantFocus(t, tt, "Option 001")
		key = tt.Stats().Bindings - before.Bindings
		if o, _ := accessNodeOf(tt, "Option 001"); o.States&platform.AccessSelected == 0 {
			t.Errorf("the option highlighted reads %v", o.States)
		}
		if o, _ := accessNodeOf(tt, "Option 000"); o.States&platform.AccessSelected != 0 {
			t.Errorf("the option chosen, not highlighted, reads %v", o.States)
		}
		before = tt.Stats()
		if err := tt.Hover("Option 002"); err != nil {
			t.Fatal(err)
		}
		wantFocus(t, tt, "Option 002")
		hover = tt.Stats().Bindings - before.Bindings
		return key, hover
	}
	k3, h3 := moves(3)
	k300, h300 := moves(300)
	if k300 != k3 || h300 != h3 || k3 > 6 || h3 > 6 {
		t.Errorf("moving the highlight ran %d bindings by key and %d by pointer among 3 options, %d and %d among 300", k3, h3, k300, h300)
	}
}

// TestChoiceAndDisclosureBases: tabs, segments, collapsibles, accordions
// and trees without a look.
func TestChoiceAndDisclosureBases(t *testing.T) {
	tab, seg := NewSignal(0), NewSignal(1)
	more, first, second := NewSignal(false), NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			tabs := TabsBase(tab)
			tabs.List.Label("Views").Children(func() {
				for _, n := range []string{"Code", "Issues", "Wiki"} {
					tabs.Tab().Label(n).Children(func() { Text(n) })
				}
			})
			sg := SegmentedBase(seg)
			sg.Group.Label("Mode").Children(func() {
				for _, n := range []string{"List", "Grid"} {
					sg.Segment().Label(n).Children(func() { Text(n) })
				}
			})
			co := CollapsibleBase(more)
			co.Trigger.Label("More").Children(func() { Text("More") })
			co.Panel(func(panel Element) { Text("Hidden detail") })
			acc := AccordionBase()
			acc.Root.Children(func() {
				for i, open := range []*Signal[bool]{first, second} {
					name := []string{"First", "Second"}[i]
					it := acc.Item(open)
					it.Trigger.Label(name).Children(func() { Text(name) })
					it.Panel(func(Element) { Text(name + " body") })
				}
			})
			TreeBase([]string{"src", "docs"}, func(s string) string { return s }, func(s string) []string {
				if s == "src" {
					return []string{"main.go"}
				}
				return nil
			}, func(s string, r TreeRow) {
				Text(s)
			}).Style(style.Height(100))
		})
	}, 400, 600)
	tt.Click("Issues")
	tt.Key(0, KeyRight)
	if n, _ := accessNodeOf(tt, "Wiki"); tab.Peek() != 2 || n.Role != platform.RoleTab || n.States&platform.AccessChecked == 0 {
		t.Errorf("tab %d, Wiki reads %+v", tab.Peek(), n)
	}
	wantFocus(t, tt, "Wiki")
	if n, _ := accessNodeOf(tt, "Mode"); n.Role != platform.RoleRadioGroup {
		t.Errorf("the segments read %+v", n)
	}
	tt.Click("List")
	if seg.Peek() != 0 {
		t.Errorf("segment %d", seg.Peek())
	}
	tt.Click("More")
	if n, _ := accessNodeOf(tt, "More"); !tt.HasText("Hidden detail") || n.Role != platform.RoleDisclosure || n.States&platform.AccessExpanded == 0 {
		t.Errorf("open %v, More reads %+v", tt.HasText("Hidden detail"), n)
	}
	tt.Focus("First")
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Second")
	tt.Key(0, KeySpace)
	if !second.Peek() || !tt.HasText("Second body") {
		t.Error("Space did not open the second section")
	}
	var items []platform.AccessNode
	for _, n := range tt.accessTree().Nodes {
		if n.Role == platform.RoleTreeItem {
			items = append(items, n)
		}
	}
	if len(items) != 2 || items[0].States&platform.AccessExpandable == 0 || items[0].Level != 1 || items[0].SetSize != 2 {
		t.Errorf("the tree's items read %+v", items)
	}
}

// TestToastViewportBase: the window's toasts show as the app makes them,
// with their action, and close.
func TestToastViewportBase(t *testing.T) {
	var c *Context
	undone := 0
	tt := NewTester(func() {
		c = Current()
		ToastViewportBase(func(v Element) {
			v.Style(style.Position(style.Absolute), style.Top(10), style.Right(10))
		}, func(t ToastParts) {
			Text("» " + t.Title)
			t.ActionButton().Children(func() { Text(t.Action) })
			t.CloseButton().Label("Dismiss").Children(func() { Text("×") })
		})
	}, 400, 300)
	handle(func() { c.ToastAction("Deleted", "Undo", func() { undone++ }) })
	tt.Frame()
	if !tt.HasText("» Deleted") {
		t.Fatalf("the toast shows %q", tt.Texts())
	}
	if r := box(t, tt, "» Deleted"); r.Y > 50 {
		t.Errorf("the toast at %v is not at the top", r)
	}
	if n, _ := accessNodeOf(tt, "Deleted"); n.Role != platform.RoleStatus {
		t.Errorf("the toast reads %+v", n)
	}
	tt.Click("Undo")
	if undone != 1 || tt.HasText("» Deleted") {
		t.Errorf("undone %d, texts %q", undone, tt.Texts())
	}
	handle(func() { c.Toast("Saved") })
	tt.Frame()
	tt.Click("Dismiss")
	if tt.HasText("» Saved") {
		t.Error("the close button left the toast")
	}
}

// TestMenuBaseSubmenu: an item of a MenuBase opens a submenu beside it,
// for the keys on its first item and for the pointer leaving the keys to
// the menu; Left closes it; the pointer heading for it across the menu's
// other items keeps it open; choosing one of its items closes every menu.
func TestMenuBaseSubmenu(t *testing.T) {
	open := NewSignal(false)
	var did []string
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			m := MenuBase(open)
			m.Trigger.Label("File").Children(func() { Text("File") })
			m.Popup(func(panel Element) {
				panel.Style(style.Padding(4), style.Width(120))
				m.Item().Label("New").OnClick(func() { did = append(did, "New") }).Children(func() { Text("New") })
				share := m.Submenu()
				share.Trigger.Label("Share").Style(style.Height(24)).Children(func() { Text("Share ›") })
				share.Popup(func(panel Element) {
					panel.Style(style.Padding(4), style.Width(100))
					for _, a := range []string{"Mail", "Messages"} {
						share.Item().Label(a).OnClick(func() { did = append(did, a) }).Children(func() { Text(a) })
					}
				})
				m.Item().Label("Close").Style(style.Height(24)).Children(func() { Text("Close") })
			})
		})
	}, 500, 400)
	tt.Focus("File")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Share")
	if tt.HasText("Mail") {
		t.Fatal("the submenu shows before it was opened")
	}
	if n, _ := accessNodeOf(tt, "Share"); n.Role != platform.RoleMenuItem || n.States&platform.AccessExpanded != 0 {
		t.Errorf("the submenu's item reads %+v", n)
	}
	tt.Key(0, KeyRight)
	wantFocus(t, tt, "Mail")
	if n, _ := accessNodeOf(tt, "Share"); n.States&platform.AccessExpanded == 0 {
		t.Error("the submenu's item does not read as expanded")
	}
	share, mail := box(t, tt, "Share"), box(t, tt, "Mail")
	if mail.X < share.X+share.W {
		t.Errorf("the submenu at %v is not beside its item at %v", mail, share)
	}
	tt.Key(0, KeyLeft)
	wantFocus(t, tt, "Share")
	if tt.HasText("Mail") || !open.Peek() {
		t.Fatal("Left did not close the submenu alone")
	}
	// Escape closes the submenu alone too.
	tt.Key(0, KeyEnter)
	wantFocus(t, tt, "Mail")
	tt.Key(0, KeyEscape)
	if tt.HasText("Mail") || !open.Peek() {
		t.Fatal("Escape did not close the submenu alone")
	}
	wantFocus(t, tt, "Share")
	// The pointer opens it, leaving the focus on its item.
	tt.Hover("New")
	tt.Hover("Share")
	if !tt.HasText("Mail") {
		t.Fatal("the pointer on the item did not open the submenu")
	}
	wantFocus(t, tt, "Share")
	// Heading for the submenu across Close keeps it open, until the
	// pointer rests there.
	share = box(t, tt, "Share")
	cl := box(t, tt, "Close")
	tt.MoveTo(Point{share.X + share.W - 4, share.Y + share.H/2})
	tt.MoveTo(Point{cl.X + cl.W - 2, cl.Y + 2})
	if !tt.HasText("Mail") {
		t.Fatal("crossing Close toward the submenu closed it")
	}
	tt.Advance(menuAimGrace + time.Millisecond)
	if tt.HasText("Mail") {
		t.Fatal("resting on Close left the submenu open")
	}
	wantFocus(t, tt, "Close")
	// Choosing an item of the submenu closes every menu.
	tt.Hover("Share")
	tt.Click("Messages")
	if !slices.Equal(did, []string{"Messages"}) || open.Peek() || tt.HasText("Mail") {
		t.Errorf("did %q, open %v, texts %q", did, open.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "File")
}

// TestMenuBaseSubmenuRightToLeft: a MenuBase's submenu opens on the side
// lines start from, to the left of its item in right-to-left text.
func TestMenuBaseSubmenuRightToLeft(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		open := NewSignal(false)
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Width(500), style.Align(style.Center)).Children(func() {
				m := MenuBase(open)
				m.Trigger.Label("File").Children(func() { Text("File") })
				m.Popup(func(panel Element) {
					panel.Style(style.Padding(4), style.Width(120))
					share := m.Submenu()
					share.Trigger.Label("Share").Style(style.Height(24)).Children(func() { Text("Share") })
					share.Popup(func(panel Element) {
						panel.Style(style.Padding(4), style.Width(100))
						share.Item().Label("Mail").Children(func() { Text("Mail") })
					})
				})
			})
		}, 500, 400)
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		tt.Focus("File")
		tt.Key(0, KeyDown)
		tt.Key(0, KeyDown)
		wantFocus(t, tt, "Share")
		if rtl {
			tt.Key(0, KeyLeft)
		} else {
			tt.Key(0, KeyRight)
		}
		wantFocus(t, tt, "Mail")
		share, mail := box(t, tt, "Share"), box(t, tt, "Mail")
		if left := mail.X+mail.W <= share.X; left != rtl {
			t.Errorf("rtl %v: the submenu's item at %v, its parent item at %v", rtl, mail, share)
		}
	}
}

// TestSelectBaseOpen: the caller's signal opens and closes the options,
// and the select sets it as they open and close.
func TestSelectBaseOpen(t *testing.T) {
	size, open := NewSignal(2), NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBaseOpen(size, open)
			sel.Trigger.Label("Size").Children(func() { Text("Size") })
			sel.Popup(func(panel Element) {
				for i, v := range []string{"Small", "Medium", "Large"} {
					sel.Item(i + 1).Label(v).Children(func() { Text(v) })
				}
			})
		})
	}, 400, 400)
	shows := func() bool { _, ok := tt.Find("Large"); return ok }
	open.Set(true)
	tt.Frame()
	if !shows() {
		t.Fatal("open set: no options")
	}
	open.Set(false)
	tt.Frame()
	if shows() {
		t.Fatal("open cleared: the options show")
	}
	tt.Click("Size")
	if !open.Peek() || !shows() {
		t.Fatalf("a click on the trigger: open %v", open.Peek())
	}
	tt.Click("Large")
	if open.Peek() || size.Peek() != 3 {
		t.Errorf("chosen: open %v, size %d", open.Peek(), size.Peek())
	}
}

// TestTextBufferBases edit their buffers without a text input's look.
func TestTextBufferBases(t *testing.T) {
	one, many := NewTextBuffer("a"), NewTextBuffer("b")
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			TextInputBufferBase(one).Label("one")
			TextAreaBufferBase(many).Label("many")
		})
	}, 400, 400)
	for label, buf := range map[string]*TextBuffer{"one": one, "many": many} {
		tt.Focus(label)
		tt.Type("x")
		if got := buf.String(); len(got) != 2 {
			t.Errorf("%s: buffer %q", label, got)
		}
		if st := tt.e.style(tt.find(label)); st.BorderWidth != 0 || st.MinHeight != 0 {
			t.Errorf("%s has a look: border %v, min height %v", label, st.BorderWidth, st.MinHeight)
		}
	}
}

// Right on a submenu's item while the submenu shows focuses its first
// item as the items are now, made since it opened included.
func TestSubmenuKeysAfterItemsChanged(t *testing.T) {
	open := NewSignal(false)
	items := NewSignalFunc([]string{"Mail"}, slices.Equal)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			m := MenuBase(open)
			m.Trigger.Label("File").Children(func() { Text("File") })
			m.Popup(func(panel Element) {
				panel.Style(style.Padding(4), style.Width(120))
				share := m.Submenu()
				share.Trigger.Label("Share").Style(style.Height(24)).Children(func() { Text("Share ›") })
				share.Popup(func(panel Element) {
					panel.Style(style.Padding(4), style.Width(100))
					For(items, func(a string) string { return a }, func(a string) {
						share.Item().Label(a).Children(func() { Text(a) })
					})
				})
			})
		})
	}, 500, 400)
	tt.Focus("File")
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Share")
	if err := tt.Hover("Share"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mail") {
		t.Fatal("hovering the item did not open the submenu")
	}
	items.Set([]string{"Air", "Mail"})
	tt.Frame()
	tt.Key(0, KeyRight)
	wantFocus(t, tt, "Air")
}

// An option made in a For goes from the select's options as its row
// does.
func TestSelectItemGoesWithRow(t *testing.T) {
	sel := NewSignal("a")
	open := NewSignal(true)
	opts := NewSignalFunc([]string{"a", "b", "c"}, slices.Equal)
	var s *SelectParts[string]
	tt := NewTester(func() {
		s = SelectBaseOpen(sel, open)
		s.Trigger.Label("Pick").Children(func() { Text("Pick") })
		s.Popup(func(panel Element) {
			For(opts, func(v string) string { return v }, func(v string) {
				s.Item(v).Label(v).Children(func() { Text(v) })
			})
		})
	}, 300, 300)
	if len(s.items) != 3 {
		t.Fatalf("%d options, want 3", len(s.items))
	}
	opts.Set([]string{"a"})
	tt.Frame()
	if len(s.items) != 1 {
		t.Errorf("%d options after two rows went, want 1", len(s.items))
	}
}

// TestTooltipBaseEmpty: a TooltipBase whose function makes nothing in the
// tip, having nothing of its own to show for now, shows the theme's tip
// of its text, or none when its text is empty.
func TestTooltipBaseEmpty(t *testing.T) {
	card := NewSignal(false)
	tt := NewTester(func() {
		Row().Style(style.Padding(60, 20), style.Align(style.Start)).Children(func() {
			TooltipBase(Button("Card"), "Plain words", func(tip Element) {
				if card.Peek() {
					Text("A card")
				}
			})
			TooltipBase(Button("Bare"), "", func(tip Element) {})
		})
	}, 400, 300)
	tt.Hover("Card")
	tt.Advance(time.Second)
	if !tt.HasText("Plain words") || tt.HasText("A card") {
		t.Errorf("a tip made of nothing shows %q", tt.Texts())
	}
	tt.Hover("Bare")
	tt.Advance(time.Second)
	tt.UseScreenReader()
	for _, n := range tt.accessTree().Nodes {
		if n.Role == platform.RoleTooltip {
			t.Errorf("a tip without text or content shows: %+v", n)
		}
	}
	card.Set(true)
	tt.Hover("Card")
	tt.Advance(time.Second)
	if !tt.HasText("A card") || tt.HasText("Plain words") {
		t.Errorf("a tip of its own shows %q", tt.Texts())
	}
}
