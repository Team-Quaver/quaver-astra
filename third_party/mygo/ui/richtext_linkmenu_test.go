package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestLinkMenu: a link of a RichText opens its own context menu; the
// text beside it, a link without one, and a link whose menu is empty open
// the menu around the text.
func TestLinkMenu(t *testing.T) {
	var asked []string
	var text Element
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).ContextMenu(func(m *Menu) {
			m.Item("Around")
		}).Children(func() {
			text = RichText(func() {
				Text("see ")
				Link("here", "https://a.example").ContextMenu(func(m *Menu) {
					asked = append(asked, "here")
					m.Item("Copy Link")
				})
				Text(" and ")
				Link("there", "https://b.example").ContextMenu(func(m *Menu) { asked = append(asked, "there") })
				Text(" or ")
				Link("plain", "https://c.example")
			})
		})
	}, 400, 100)
	runAt := func(s string) Point {
		// The middle of the run s, from the layout of the text.
		e := tt.e
		tn := e.textNode(text.node())
		lay, l, top := tn.layout()
		start := 0
		for k, sp := range tn.spans {
			if sp.Text == s {
				r := lay.Selection(start, tn.ends[k])[0]
				box := e.absRect(text.node())
				return Point{box.X + l + r.X + r.W/2, box.Y + top + r.Y + r.H/2}
			}
			start = tn.ends[k]
		}
		t.Fatalf("no run %q", s)
		return Point{}
	}
	tt.RightClickAt(runAt("here"))
	if got := tt.Menu(); !slices.Equal(got, []string{"Copy Link"}) {
		t.Errorf("the first link's menu is %q", got)
	}
	tt.CloseMenu()
	tt.RightClickAt(runAt("there"))
	if got := tt.Menu(); !slices.Equal(got, []string{"Around"}) {
		t.Errorf("a link with an empty menu opens %q, want the menu around it", got)
	}
	tt.CloseMenu()
	tt.CloseMenu()
	tt.RightClickAt(runAt(" and "))
	if got := tt.Menu(); !slices.Equal(got, []string{"Around"}) {
		t.Errorf("the text beside the links opens %q", got)
	}
	tt.CloseMenu()
	tt.RightClickAt(runAt("plain"))
	if got := tt.Menu(); !slices.Equal(got, []string{"Around"}) {
		t.Errorf("a link without a menu opens %q", got)
	}
	if len(asked) == 0 || asked[0] != "here" {
		t.Errorf("the menus built: %q", asked)
	}
}

// TestScrollIntoViewWaitsForLayout: an element made and scrolled into
// view before a frame laid it out scrolls once it is.
func TestScrollIntoViewWaitsForLayout(t *testing.T) {
	scroll := NewScrollState()
	more := NewSignal(false)
	var far Element
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for range 20 {
				Box().Style(style.Height(40))
			}
			Show(more, func() {
				far = Text("far")
				far.ScrollIntoView(ScrollIntoViewOptions{})
			})
		})
	}, 200, 100)
	more.Set(true)
	tt.Frame()
	if r, ok := tt.Find("far"); !ok || r.Y < 0 || r.Y+r.H > 100 {
		t.Errorf("far at %v (%v), scrolled to %v: not shown", r, ok, scroll.Y())
	}
}

// TestLinkMenuEditItems: EditItems in the menu of a link of a RichText
// adds the text's Copy and Select All, as in the text's own menu.
func TestLinkMenuEditItems(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).Selectable().Children(func() {
			RichText(func() {
				Text("see ")
				Link("here", "https://a.example").ContextMenu(func(m *Menu) {
					m.Item("Copy Link")
					m.Separator()
					m.EditItems()
				})
			})
		})
	}, 400, 100)
	if err := tt.RightClick("here"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"Copy Link", "-", "Copy", "-", "Select All"}; !slices.Equal(got, want) {
		t.Errorf("the link's menu is %q, want %q", got, want)
	}
}

// A link's ContextMenu in selectable text keeps the selection the right
// click on the link lands in: its EditItems' Copy copies it.
func TestLinkContextMenuCopiesSelection(t *testing.T) {
	const s = "Read the guide first."
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Selectable().ContextMenu(func(m *Menu) { m.Item("Quote") }).Children(func() {
			RichText(func() {
				Text("Read the ")
				Link("guide", "").ContextMenu(func(m *Menu) {
					m.Item("Copy Link")
					m.Separator()
					m.EditItems()
				})
				Text(" first.")
			})
		})
	}, 300, 100)
	selectBetween(t, tt, s, 0, s, 4)
	if err := tt.RightClick("guide"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Copy Link", "-", "Copy", "-", "Select All"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("menu %q, want %q", tt.Menu(), want)
	}
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "Read" {
		t.Errorf("Copy copied %q", got)
	}
}

// TestLinkMenuDrawn: a link's menu drawn in the window (PopoverMenus)
// stays open after the frames that follow, and a click chooses from it,
// also for a link in a RichText inside another; it closes when the link
// goes (#3156).
func TestLinkMenuDrawn(t *testing.T) {
	for _, nested := range []bool{false, true} {
		var chosen []string
		link := NewSignal(true)
		tt := NewTester(drawingMenus(func() {
			Column().Style(style.Padding(10)).Children(func() {
				RichText(func() {
					Text("see ")
					Show(link, func() {
						l := func() {
							Link("here", "https://a.example").ContextMenu(func(m *Menu) {
								m.Item("Copy Link").OnClick(func() { chosen = append(chosen, "Copy Link") })
							})
						}
						if nested {
							RichText(l)
						} else {
							l()
						}
					})
				})
			})
		}), 400, 200)
		if err := tt.RightClick("here"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if tt.SystemMenu() != nil || !tt.HasText("Copy Link") {
			t.Fatalf("nested %v: the menu is not drawn: %q", nested, tt.Texts())
		}
		tt.Click("Copy Link")
		if !slices.Equal(chosen, []string{"Copy Link"}) || tt.HasText("Copy Link") {
			t.Fatalf("nested %v: chose %q; menu still drawn %v", nested, chosen, tt.HasText("Copy Link"))
		}
		if err := tt.RightClick("here"); err != nil {
			t.Fatal(err)
		}
		link.Set(false)
		tt.Frame()
		tt.Frame()
		if tt.HasText("Copy Link") {
			t.Errorf("nested %v: the menu of a link gone still shows: %q", nested, tt.Texts())
		}
	}
}
