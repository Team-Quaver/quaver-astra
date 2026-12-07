package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestTesterAccessRows checks a list's rows: where they are in the list,
// and the one chosen.
func TestTesterAccessRows(t *testing.T) {
	fruit := []string{"Apples", "Pears", "Plums"}
	sel := NewSignal("")
	tt := NewTester(func() {
		List(fruit, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s).Style(style.Padding(6, 12))
		}).Select(sel).Label("Fruit").Style(style.Grow(1))
	}, 300, 300)
	if err := tt.Click("Pears"); err != nil {
		t.Fatal(err)
	}
	if list := accessOf(t, tt, RoleList, "Fruit"); list.SetSize != 3 || !list.Selectable {
		t.Errorf("Fruit: %+v", list)
	}
	pears := accessOf(t, tt, RoleListItem, "Pears")
	if pears.PosInSet != 2 || pears.SetSize != 3 || !pears.Selected || pears.Checked {
		t.Errorf("Pears: %+v", pears)
	}
	if plums := accessOf(t, tt, RoleListItem, "Plums"); plums.Selected {
		t.Errorf("Plums: %+v", plums)
	}
}

// TestTesterAccessStates checks the states built on the others: a role
// description, a popup, what an element controls, a column's sort and a
// grid's cell chosen without painting it.
func TestTesterAccessStates(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Role(RoleGroup).Label("Highlights").RoleDescription("carousel")
			Button("Fruit").HasPopup(PopupListBox)
			toggle := Button("Details").Expanded(open)
			Show(open.Get, func() {
				toggle.Controls(Column().Role(RoleRegion).Label("More details").Children(func() {
					Text("Hidden")
				}))
			})
			Column().Role(RoleTable).Label("November").Children(func() {
				Row().Role(RoleRow).Children(func() {
					Text("Day").Role(RoleColumnHeader).Sort(SortDescending)
					Text("Note").Role(RoleColumnHeader).Sort(SortOther)
				})
				Row().Role(RoleRow).Children(func() {
					Text("1").Role(RoleCell).AccessSelected(false)
					Text("2").Role(RoleCell).AccessSelected(true)
				})
			})
		})
	}, 400, 400)

	if h := accessOf(t, tt, RoleGroup, "Highlights"); h.RoleDescription != "carousel" {
		t.Errorf("Highlights: %+v", h)
	}
	if f := accessOf(t, tt, RoleButton, "Fruit"); f.HasPopup != PopupListBox || f.RoleDescription != "" {
		t.Errorf("Fruit: %+v", f)
	}
	if d := accessOf(t, tt, RoleButton, "Details"); !slices.Equal(d.Controls, []string{"More details"}) {
		t.Errorf("Details controls %q", d.Controls)
	}
	if day := accessOf(t, tt, RoleColumnHeader, "Day"); day.Sort != SortDescending {
		t.Errorf("Day: %+v", day)
	}
	if note := accessOf(t, tt, RoleColumnHeader, "Note"); note.Sort != SortOther {
		t.Errorf("Note: %+v", note)
	}
	if two := accessOf(t, tt, RoleCell, "2"); !two.Selected || !two.Selectable || two.Checked {
		t.Errorf("cell 2: %+v", two)
	}
	if one := accessOf(t, tt, RoleCell, "1"); one.Selected || !one.Selectable {
		t.Errorf("cell 1: %+v", one)
	}
	if nov := accessOf(t, tt, RoleTable, "November"); !nov.Selectable {
		t.Errorf("November: %+v", nov)
	}

	open.Set(false)
	tt.Frame()
	if d := accessOf(t, tt, RoleButton, "Details"); len(d.Controls) != 0 {
		t.Errorf("Details, closed, controls %q", d.Controls)
	}
}

// TestTesterAccessRelations checks, through the Tester, what a field is
// described by, its error read while invalid, an orientation given, a
// search field of the app's own, and content deleted and inserted.
func TestTesterAccessRelations(t *testing.T) {
	card, query := NewSignal(""), NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			hint := Text("16 digits")
			msg := Text("Required")
			TextInput(card).Label("Card").DescribedBy(hint).Invalid(func() bool { return card.Get() == "" }).ErrorMessage(msg)
			TextInput(query).Search().Label("Search mail")
			Column().Role(RoleToolbar).Label("Tools").Orientation(Vertical)
			Row().Children(func() {
				Text("$40").Style(style.Strikethrough(true)).Role(RoleDeletion)
				Text("$30").Role(RoleInsertion)
			})
		})
	}, 400, 400)
	f := accessOf(t, tt, RoleTextField, "Card")
	if !f.Invalid || f.Description != "Required\n16 digits" || !slices.Equal(f.DescribedBy, []string{"16 digits"}) || !slices.Equal(f.ErrorMessage, []string{"Required"}) {
		t.Errorf("Card: %+v", f)
	}
	if s := accessOf(t, tt, RoleTextField, "Search mail"); !s.Search {
		t.Errorf("Search mail: %+v", s)
	}
	if b := accessOf(t, tt, RoleToolbar, "Tools"); !b.Vertical || b.Horizontal {
		t.Errorf("Tools: %+v", b)
	}
	accessOf(t, tt, RoleDeletion, "$40")
	accessOf(t, tt, RoleInsertion, "$30")
}

// TestTesterAccessTabPanel checks that the content of a tab is a tab
// panel, which its tab points to as the panel it controls.
func TestTesterAccessTabPanel(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			tab := Box().Role(RoleTab).Label("Settings").OnClick(func() {}).Children(func() { Text("Settings") })
			tab.Controls(Column().Role(RoleTabPanel).Label("Settings panel").Children(func() {
				Text("Volume")
			}))
		})
	}, 400, 400)
	if p := accessOf(t, tt, RoleTabPanel, "Settings panel"); p.Role != RoleTabPanel {
		t.Errorf("Settings panel: %+v", p)
	}
	if tab := accessOf(t, tt, RoleTab, "Settings"); !slices.Equal(tab.Controls, []string{"Settings panel"}) {
		t.Errorf("Settings tab controls %q", tab.Controls)
	}
}

// TestTesterAccessLandmarks checks that the main content, the top bar,
// the footer, the sidebar and a form of a window are landmarks.
func TestTesterAccessLandmarks(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Role(RoleBanner).Label("Mail").Children(func() { Text("Mail") })
			Column().Role(RoleComplementary).Label("Folders").Children(func() { Text("Inbox") })
			Column().Role(RoleMain).Label("Messages").Children(func() { Text("Hello") })
			Row().Role(RoleContentInfo).Label("Status").Children(func() { Text("3 unread") })
			Column().Role(RoleForm).Label("Sign in").Children(func() { Text("Password") })
		})
	}, 400, 400)
	for r, name := range map[AccessRole]string{RoleBanner: "Mail", RoleComplementary: "Folders", RoleMain: "Messages", RoleContentInfo: "Status", RoleForm: "Sign in"} {
		if a := accessOf(t, tt, r, name); a.Role != r {
			t.Errorf("%s: %+v", name, a)
		}
	}
}

// TestTesterAccessBoundsClipped checks that AccessInfo.Bounds is what
// shows of Find's box, clipped, also under content zoom, and that what a
// scroll container holds out of view is offscreen.
func TestTesterAccessBoundsClipped(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(60), style.Height(25), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
				Box().Role(RoleButton).Label("Clipped").OnClick(func() {}).Style(style.Width(120), style.Height(40), style.NoShrink(true))
			})
			ScrollView().Style(style.Width(200), style.Height(80), style.NoShrink(true)).Children(func() {
				Box().Style(style.Width(200), style.Height(200), style.NoShrink(true))
				Box().Role(RoleButton).Label("Below").OnClick(func() {}).Style(style.Width(100), style.Height(30), style.NoShrink(true))
			})
		})
	}, 300, 200)

	clipped := accessOf(t, tt, RoleButton, "Clipped")
	if findClip, _ := tt.Find("Clipped"); clipped.Bounds != (Rect{X: 0, Y: 0, W: 60, H: 25}) || clipped.Bounds != findClip.Intersect(Rect{0, 0, 60, 25}) {
		t.Errorf("Clipped Bounds = %v, Find = %v", clipped.Bounds, findClip)
	}

	below := accessOf(t, tt, RoleButton, "Below")
	if findBelow, _ := tt.Find("Below"); !below.Offscreen || below.Bounds.W != 0 || below.Bounds.H != 0 || below.Bounds.X != findBelow.X || below.Bounds.Y != findBelow.Y {
		t.Errorf("Below Bounds = %v, Offscreen = %v, Find = %v", below.Bounds, below.Offscreen, findBelow)
	}
	if n := accessNode(t, tt.Access(), RoleButton, "Below"); n.States&platform.AccessOffscreen == 0 {
		t.Error("assistive technology reads Below as in view")
	}

	tt.SetZoom(2)
	zoomed := accessOf(t, tt, RoleButton, "Clipped")
	if zoomed.Bounds != (Rect{X: 0, Y: 0, W: 120, H: 50}) {
		t.Errorf("zoomed Bounds = %v", zoomed.Bounds)
	}
}

// TestTesterAccessBoundsClippedChildren checks that the nodes an element
// adds (AccessChildren) and the links of a RichText are clipped to what
// holds them and to scroll containers, also under zoom.
func TestTesterAccessBoundsClippedChildren(t *testing.T) {
	virtual := func(label string, dy, w, h float64) func(*platform.AccessNode, func(platform.AccessNode)) {
		return func(parent *platform.AccessNode, add func(platform.AccessNode)) {
			add(platform.AccessNode{
				ID: parent.ID ^ 1, Role: platform.RoleText, Label: label,
				Bounds: platform.RectF{X: parent.Bounds.X, Y: parent.Bounds.Y + dy, W: w, H: h},
			})
		}
	}
	t.Run("AccessChildrenClipAndBorder", func(t *testing.T) {
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Box().Style(style.Width(60), style.Height(25), style.NoShrink(true), style.Overflow(style.Clip), style.BorderWidth(2)).
					Role(RoleGroup).Label("Host").
					AccessChildren(virtual("VirtualClipped", 0, 120, 40))
			})
		}, 300, 200)
		got := accessOf(t, tt, RoleText, "VirtualClipped")
		if got.Bounds != (Rect{X: 2, Y: 2, W: 56, H: 21}) {
			t.Errorf("VirtualClipped Bounds = %v, want {2 2 56 21}", got.Bounds)
		}
		tt.SetZoom(2)
		zoomed := accessOf(t, tt, RoleText, "VirtualClipped")
		if zoomed.Bounds != (Rect{X: 4, Y: 4, W: 112, H: 42}) {
			t.Errorf("zoomed VirtualClipped Bounds = %v, want {4 4 112 42}", zoomed.Bounds)
		}
	})

	t.Run("AccessChildrenScroll", func(t *testing.T) {
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				ScrollView().Style(style.Width(200), style.Height(80), style.NoShrink(true)).Children(func() {
					Box().Style(style.Width(200), style.Height(240), style.NoShrink(true)).
						Role(RoleGroup).Label("ScrolledHost").
						AccessChildren(func(parent *platform.AccessNode, add func(platform.AccessNode)) {
							virtual("VirtualPart", 60, 100, 40)(parent, add)
							add(platform.AccessNode{
								ID: parent.ID ^ 2, Role: platform.RoleText, Label: "VirtualOffscreen",
								Bounds: platform.RectF{X: parent.Bounds.X, Y: parent.Bounds.Y + 180, W: 100, H: 30},
							})
						})
				})
			})
		}, 300, 200)
		part := accessOf(t, tt, RoleText, "VirtualPart")
		if part.Bounds != (Rect{X: 0, Y: 60, W: 100, H: 20}) {
			t.Errorf("VirtualPart Bounds = %v, want {0 60 100 20}", part.Bounds)
		}
		off := accessOf(t, tt, RoleText, "VirtualOffscreen")
		if off.Bounds.W != 0 || off.Bounds.H != 0 {
			t.Errorf("VirtualOffscreen Bounds = %v, want 0 size", off.Bounds)
		}
		tt.Scroll(Point{X: 100, Y: 40}, 0, 160)
		shown := accessOf(t, tt, RoleText, "VirtualOffscreen")
		if shown.Bounds != (Rect{X: 0, Y: 20, W: 100, H: 30}) {
			t.Errorf("scrolled VirtualOffscreen Bounds = %v, want {0 20 100 30}", shown.Bounds)
		}
	})

	t.Run("InlineLink", func(t *testing.T) {
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Box().Style(style.Width(40), style.Height(25), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
					RichText(func() {
						Link("InlineClippedLink", "https://example.com")
					}).Style(style.NoWrap(true))
				})
				ScrollView().Style(style.Width(200), style.Height(80), style.NoShrink(true)).Children(func() {
					Box().Style(style.Width(200), style.Height(200), style.NoShrink(true))
					RichText(func() {
						Link("InlineBelowLink", "https://example.com")
					})
				})
			})
		}, 300, 200)
		clipped := accessOf(t, tt, RoleLink, "InlineClippedLink")
		if clipped.Bounds.W != 40 || clipped.Bounds.H <= 0 || clipped.Bounds.H > 25 {
			t.Errorf("InlineClippedLink Bounds = %v, want W=40 and 0<H<=25", clipped.Bounds)
		}
		below := accessOf(t, tt, RoleLink, "InlineBelowLink")
		if !below.Offscreen || below.Bounds.W != 0 || below.Bounds.H != 0 {
			t.Errorf("InlineBelowLink Bounds = %v, Offscreen = %v", below.Bounds, below.Offscreen)
		}
	})
}
