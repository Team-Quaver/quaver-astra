package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// tabsFor makes a TabsBase whose tabs a For makes of names.
func tabsFor(tab *Signal[int], names *Signal[[]string]) func() {
	return func() {
		tabs := TabsBase(tab)
		tabs.List.Children(func() {
			For(names, func(s string) string { return s }, func(name string) {
				tabs.Tab().Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
			})
		})
	}
}

// checkedTabs returns the names of the tabs checked.
func checkedTabs(tt *Tester, names []string) []string {
	var on []string
	for _, name := range names {
		if tt.Checked(name) {
			on = append(on, name)
		}
	}
	return on
}

// TestTabsBaseFor: the tabs a For makes are numbered by their place in
// the list, as the items move, come and go.
func TestTabsBaseFor(t *testing.T) {
	tab := NewSignal(1)
	names := namesOf("One", "Two", "Three")
	tt := NewTester(tabsFor(tab, names), 400, 100)
	all := []string{"Zero", "One", "Two", "Three"}
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"Two"}) {
		t.Fatalf("tab 1 of One, Two, Three checks %v", got)
	}
	// A tab made before the others is tab 0.
	names.Set([]string{"Zero", "One", "Two", "Three"})
	tt.Frame()
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"One"}) {
		t.Errorf("tab 1 of Zero, One, Two, Three checks %v", got)
	}
	tt.Click("Zero")
	if tab.Peek() != 0 {
		t.Errorf("a click on the first tab, made last, chooses %d", tab.Peek())
	}
	tt.Click("Three")
	if tab.Peek() != 3 {
		t.Errorf("a click on the last tab chooses %d", tab.Peek())
	}
	// The tabs moved: the choice stays the index, which is another tab's.
	names.Set([]string{"Three", "Zero", "One", "Two"})
	tt.Frame()
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"Two"}) {
		t.Errorf("tab 3 of Three, Zero, One, Two checks %v", got)
	}
	tt.Click("Three")
	if tab.Peek() != 0 {
		t.Errorf("a click on the tab moved first chooses %d", tab.Peek())
	}
	// A tab gone: those after it are one earlier.
	tab.Set(2)
	names.Set([]string{"Three", "One", "Two"})
	tt.Frame()
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"Two"}) {
		t.Errorf("tab 2 of Three, One, Two checks %v", got)
	}
	// The keys go by the tabs' places, round.
	tt.Click("Two")
	tt.Key(0, KeyRight)
	if tab.Peek() != 0 || !tt.Focused("Three") {
		t.Errorf("Right from the last tab chooses %d", tab.Peek())
	}
	tt.Key(0, KeyEnd)
	if tab.Peek() != 2 || !tt.Focused("Two") {
		t.Errorf("End chooses %d", tab.Peek())
	}
}

// A tab a Show makes before the others takes their places, and gives
// them back as it goes.
func TestTabsBaseShow(t *testing.T) {
	tab, pinned := NewSignal(0), NewSignal(false)
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.List.Children(func() {
			Show(pinned, func() {
				// Leaving, it plays an Exit, and has no place meanwhile.
				tabs.Tab().Label("Pinned").Children(func() { Text("Pinned") }).
					Style(style.Padding(4), style.Exit(style.Opacity(0)), Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}))
			})
			for _, name := range []string{"One", "Two"} {
				tabs.Tab().Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
			}
		})
	}, 400, 100)
	all := []string{"Pinned", "One", "Two"}
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"One"}) {
		t.Fatalf("tab 0 of One, Two checks %v", got)
	}
	pinned.Set(true)
	tt.Frame()
	if got := checkedTabs(tt, all); !slices.Equal(got, []string{"Pinned"}) {
		t.Errorf("tab 0 of Pinned, One, Two checks %v", got)
	}
	tt.Click("Two")
	if tab.Peek() != 2 {
		t.Errorf("a click on Two, after Pinned and One, chooses %d", tab.Peek())
	}
	pinned.Set(false)
	tt.Frame()
	if got := checkedTabs(tt, all); len(got) != 0 {
		t.Errorf("tab 2 of One, Two checks %v", got)
	}
	tt.Click("Two")
	if tab.Peek() != 1 || !tt.Checked("Two") {
		t.Errorf("a click on Two, after One, chooses %d", tab.Peek())
	}
}

// A tab on its way out, playing its Exit, has no place among the tabs:
// those after it are one earlier at once.
func TestTabsBaseExitingTab(t *testing.T) {
	tab := NewSignal(1)
	names := namesOf("One", "Two", "Three")
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.List.Children(func() {
			For(names, func(s string) string { return s }, func(name string) {
				tabs.Tab().Label(name).Children(func() { Text(name) }).
					Style(style.Padding(4), style.Exit(style.Opacity(0)), Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}))
			})
		})
	}, 400, 100)
	names.Set([]string{"Two", "Three"})
	tt.Frame()
	// leaving counts the elements playing their Exit.
	leaving := func() (n int) {
		var walk func(nodeID)
		walk = func(id nodeID) {
			if tt.e.n(id).flags&flagExiting != 0 {
				n++
				return
			}
			for c := tt.e.n(id).first; c != 0; c = tt.e.n(c).next {
				walk(c)
			}
		}
		walk(tt.e.root)
		return n
	}
	if leaving() != 1 {
		t.Fatalf("%d elements leaving, want One, playing its Exit", leaving())
	}
	if got := checkedTabs(tt, []string{"One", "Two", "Three"}); !slices.Equal(got, []string{"Three"}) {
		t.Errorf("tab 1 of Two, Three, as One leaves, checks %v", got)
	}
	tt.Click("Two")
	if tab.Peek() != 0 {
		t.Errorf("a click on Two, as One leaves, chooses %d", tab.Peek())
	}
	tt.Key(0, KeyLeft)
	if tab.Peek() != 1 || !tt.Focused("Three") {
		t.Errorf("Left from Two, as One leaves, chooses %d", tab.Peek())
	}
	tt.Advance(time.Second)
	if leaving() != 0 {
		t.Errorf("One is still there after its Exit")
	}
	if got := checkedTabs(tt, []string{"Two", "Three"}); !slices.Equal(got, []string{"Three"}) {
		t.Errorf("tab 1 of Two, Three checks %v", got)
	}
}

// docTabs makes tabs of names that move and close, as those of documents
// do, down a column or along a row, counting the choices of another tab
// by the user in changes.
func docTabs(tab *Signal[int], names *Signal[[]string], column bool, changes *int) {
	tabs := TabsBase(tab)
	tabs.Reorder(func(from, to int) { names.Set(MoveItems(names.Peek(), []int{from}, to)) })
	tabs.OnClose(func(i int) { names.Set(slices.Delete(slices.Clone(names.Peek()), i, i+1)) })
	dir := style.Horizontal
	if column {
		dir = style.Vertical
	}
	tabs.List.OnChange(func() { *changes++ }).Style(style.Direction(dir), style.Align(style.Start), style.Gap(8)).Children(func() {
		For(names, func(s string) string { return s }, func(name string) {
			tabs.Tab().Label(name).Style(style.Padding(4, 8), style.Gap(4)).Children(func() {
				Text(name)
				tabs.CloseButton().Label("Close " + name).Children(func() { Text("×") })
			})
		})
	})
}

func namesOf(names ...string) *Signal[[]string] { return NewSignalFunc(names, slices.Equal[[]string]) }

// Dragging a tab over another's far half puts it after that tab, and over
// its near half before it, along the list: across a row, right to left,
// and down a column. The tab dragged is chosen, and the choice follows
// it; OnChange tells of another tab chosen.
func TestTabsBaseReorder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		column bool
		rtl    bool
	}{{"row", false, false}, {"right to left", false, true}, {"column", true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			names := namesOf("One", "Two", "Three", "Four")
			tab, changes := NewSignal(0), 0
			tt := NewTester(func() { docTabs(tab, names, tc.column, &changes) }, 600, 400)
			if tc.rtl {
				tt.SetDirection(RightToLeft)
			}
			tt.Frame()
			// far returns a point past the middle of tab s, along the
			// list, and near one short of it.
			far := func(s string) Point {
				r := tcRect(tt, s)
				switch {
				case tc.column:
					return Point{r.X + 4, r.Y + r.H*3/4}
				case tc.rtl:
					return Point{r.X + r.W/4, r.Y + r.H/2}
				}
				return Point{r.X + r.W*3/4, r.Y + r.H/2}
			}
			near := func(s string) Point {
				r := tcRect(tt, s)
				switch {
				case tc.column:
					return Point{r.X + 4, r.Y + r.H/4}
				case tc.rtl:
					return Point{r.X + r.W*3/4, r.Y + r.H/2}
				}
				return Point{r.X + r.W/4, r.Y + r.H/2}
			}
			dragTab := func(from string, to Point) {
				tcDrag(tt, tcRect(tt, from).Center(), to)
				tt.Frame()
			}
			check := func(what string, want []string, wantTab, wantChanges int) {
				t.Helper()
				if !slices.Equal(names.Peek(), want) || tab.Peek() != wantTab || changes != wantChanges {
					t.Fatalf("%s: %v, tab %d, %d changes; want %v, tab %d, %d", what, names.Peek(), tab.Peek(), changes, want, wantTab, wantChanges)
				}
				if got := checkedTabs(tt, want); !slices.Equal(got, []string{want[wantTab]}) {
					t.Fatalf("%s: the tabs checked are %v, want %s", what, got, want[wantTab])
				}
			}

			// While One is dragged past Three's middle, a line shows
			// beside Three's far end, half the gap past it.
			three := tcRect(tt, "Three")
			lx, ly := three.X+three.W+4, three.Y+three.H/2
			switch {
			case tc.column:
				lx, ly = three.X+three.W/2, three.Y+three.H+4
			case tc.rtl:
				lx = three.X - 4
			}
			accent := tt.e.theme.Resolve(style.Palette.Accent)
			isAccent := func() bool {
				c := tt.Image().RGBAAt(int(lx), int(ly))
				near := func(a, b uint8) bool { return a+12 >= b && b+12 >= a }
				return near(c.R, accent.R) && near(c.G, accent.G) && near(c.B, accent.B)
			}
			if isAccent() {
				t.Fatalf("a line beside Three before any drag")
			}
			from, to := tcRect(tt, "One").Center(), far("Three")
			tt.Press(from, 0)
			for k := 1; k <= 4; k++ {
				f := float32(k) / 4
				tt.MoveTo(Point{from.X + (to.X-from.X)*f, from.Y + (to.Y-from.Y)*f})
			}
			tt.Frame()
			if !isAccent() {
				t.Errorf("no line beside Three while One is dragged past its middle: %v at %v, %v", tt.Image().RGBAAt(int(lx), int(ly)), lx, ly)
			}
			tt.Key(0, KeyEscape)
			tt.Release(to)
			tt.Frame()
			if isAccent() {
				t.Errorf("the line stays after a drag given up with Escape")
			}
			check("a drag given up with Escape", []string{"One", "Two", "Three", "Four"}, 0, 0)

			// One, chosen, after Three.
			dragTab("One", far("Three"))
			check("One past Three's middle", []string{"Two", "Three", "One", "Four"}, 2, 0)
			// Four before Two, and chosen.
			dragTab("Four", near("Two"))
			check("Four short of Two's middle", []string{"Four", "Two", "Three", "One"}, 0, 1)
			// Three past the end, after One.
			dragTab("Three", far("One"))
			check("Three past One, the last", []string{"Four", "Two", "One", "Three"}, 3, 2)
			// Two back where it was, short of One's middle: it stays, and
			// is chosen.
			dragTab("Two", near("One"))
			check("Two dropped where it was", []string{"Four", "Two", "One", "Three"}, 1, 3)
			// Four past Two, the tab chosen, which takes its index: the
			// choice is another tab's all the same.
			dragTab("Four", far("Two"))
			check("Four past the chosen Two", []string{"Two", "Four", "One", "Three"}, 1, 4)
		})
	}
}

// Only a list's own tabs drop on it: a tab of another list does not,
// which its OnDragMissed hears, and a value of the app's dropped on the
// list is the app's OnDrop's.
func TestTabsBaseReorderTakesOnlyItsTabs(t *testing.T) {
	a, b := namesOf("A1", "A2"), namesOf("B1", "B2")
	ta, tb := NewSignal(0), NewSignal(0)
	var dropped, missed []string
	tt := NewTester(func() {
		Column().Style(style.Gap(40), style.Padding(20), style.Align(style.Start)).Children(func() {
			first := TabsBase(ta)
			first.Reorder(func(from, to int) { a.Set(MoveItems(a.Peek(), []int{from}, to)) })
			first.List.Style(style.Gap(8)).Children(func() {
				For(a, func(s string) string { return s }, func(name string) {
					first.Tab().Label(name).Style(style.Padding(4, 8)).Children(func() { Text(name) }).
						OnDragMissed(func(Point) { missed = append(missed, name) })
				})
			})
			tabs := TabsBase(tb)
			tabs.Reorder(func(from, to int) { b.Set(MoveItems(b.Peek(), []int{from}, to)) })
			tabs.List.OnDrop(func(s string, _ Point) { dropped = append(dropped, s) }).Style(style.Gap(8)).Children(func() {
				For(b, func(s string) string { return s }, func(name string) {
					tabs.Tab().Label(name).Style(style.Padding(4, 8)).Children(func() { Text(name) })
				})
			})
			tcBox("Note", 80, 30).Drag("note")
		})
	}, 600, 400)
	b2 := tcRect(tt, "B2")
	tcDrag(tt, tcRect(tt, "A1").Center(), Point{b2.X + b2.W*3/4, b2.Y + b2.H/2})
	tt.Frame()
	if !slices.Equal(a.Peek(), []string{"A1", "A2"}) || !slices.Equal(b.Peek(), []string{"B1", "B2"}) || ta.Peek() != 0 || tb.Peek() != 0 {
		t.Fatalf("A1 dropped on the other list: %v %v, tabs %d %d", a.Peek(), b.Peek(), ta.Peek(), tb.Peek())
	}
	if !slices.Equal(missed, []string{"A1"}) {
		t.Errorf("A1 dropped on the other list, which does not take it, missed %v", missed)
	}
	note := tcRect(tt, "Note")
	tcDrag(tt, Point{note.X + 10, note.Y + 10}, b2.Center())
	tt.Frame()
	if !slices.Equal(dropped, []string{"note"}) || !slices.Equal(b.Peek(), []string{"B1", "B2"}) {
		t.Fatalf("a note dropped on the list: the app's OnDrop took %v, tabs %v", dropped, b.Peek())
	}
}

// A tab's close button closes it, without choosing it, and Delete closes
// the tab with the focus, whose focus goes to the tab chosen next: the
// one after it, or the one before it for the last. The choice follows the
// tab chosen as tabs before it close.
func TestTabsBaseClose(t *testing.T) {
	names := namesOf("One", "Two", "Three", "Four", "Five")
	tab, changes := NewSignal(1), 0
	tt := NewTester(func() { docTabs(tab, names, false, &changes) }, 600, 200)
	check := func(what string, want []string, wantTab, wantChanges int, focused string) {
		t.Helper()
		tt.Frame()
		if !slices.Equal(names.Peek(), want) || tab.Peek() != wantTab || changes != wantChanges {
			t.Fatalf("%s: %v, tab %d, %d changes; want %v, tab %d, %d", what, names.Peek(), tab.Peek(), changes, want, wantTab, wantChanges)
		}
		if got := checkedTabs(tt, want); !slices.Equal(got, []string{want[wantTab]}) {
			t.Fatalf("%s: the tabs checked are %v, want %s", what, got, want[wantTab])
		}
		if focused != "" && !tt.Focused(focused) {
			t.Fatalf("%s: %s does not have the focus", what, focused)
		}
	}
	tt.Click("Close Four")
	check("closing Four, after the chosen Two", []string{"One", "Two", "Three", "Five"}, 1, 0, "")
	tt.Click("Close One")
	check("closing One, before the chosen Two", []string{"Two", "Three", "Five"}, 0, 0, "")
	tt.Click("Two")
	tt.Key(0, KeyDelete)
	check("Delete on the chosen Two", []string{"Three", "Five"}, 0, 1, "Three")
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyBackspace)
	check("Backspace on the last tab, Five", []string{"Three"}, 0, 3, "Three")

	// A click on the close button of the tab with the focus gives the
	// focus to the tab chosen next; on another's, it leaves it there.
	names, tab, changes = namesOf("A", "B", "C", "D"), NewSignal(0), 0
	tt = NewTester(func() { docTabs(tab, names, false, &changes) }, 600, 200)
	tt.Click("B")
	tt.Click("Close D")
	check("closing D while B has the focus", []string{"A", "B", "C"}, 1, 1, "B")
	tt.Click("Close B")
	check("closing B, which has the focus", []string{"A", "C"}, 1, 2, "C")
	// A click on a close button leaves the focus outside the tabs there.
	names, tab, changes = namesOf("A", "B", "C"), NewSignal(0), 0
	tt = NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Save")
			docTabs(tab, names, false, &changes)
		})
	}, 600, 200)
	tt.Click("Save")
	tt.Click("Close B")
	check("closing B while a button has the focus", []string{"A", "C"}, 0, 0, "Save")
	tt.Click("Close C")
	// The last tab closed leaves none.
	tt.Click("Close A")
	tt.Frame()
	if len(names.Peek()) != 0 || tab.Peek() != 0 {
		t.Fatalf("closing every tab: %v, tab %d", names.Peek(), tab.Peek())
	}
	names.Set([]string{"New"})
	tt.Frame()
	if !tt.Checked("New") {
		t.Errorf("a tab made once all closed is not the one chosen")
	}

	// Without OnClose, the keys close nothing.
	open := namesOf("A", "B")
	tt = NewTester(tabsFor(NewSignal(0), open), 300, 100)
	tt.Click("A")
	tt.Key(0, KeyDelete)
	tt.Frame()
	if len(open.Peek()) != 2 || !tt.Focused("A") {
		t.Errorf("Delete without OnClose: %v", open.Peek())
	}
}

// Assistive technology reads a tab by its name alone: its close button,
// hidden from it, is neither in the name nor a node of its own, and no
// stop of Tab.
func TestTabsBaseCloseButtonHidden(t *testing.T) {
	names := namesOf("One", "Two")
	tab, changes := NewSignal(0), 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Before")
			tabs := TabsBase(tab)
			tabs.OnClose(func(i int) { names.Set(slices.Delete(slices.Clone(names.Peek()), i, i+1)) })
			tabs.List.Children(func() {
				For(names, func(s string) string { return s }, func(name string) {
					// Named by what is inside it, as a tab without a Label.
					tabs.Tab().Style(style.Padding(4, 8), style.Gap(4)).Children(func() {
						Text(name)
						tabs.CloseButton().Children(func() { Text("×") })
					})
				})
			})
			Button("After")
		})
	}, 400, 200)
	_ = changes
	tt.UseScreenReader()
	if _, ok := tt.AccessByRole(RoleTab, "One"); !ok {
		t.Errorf("no tab named One: %v", tt.AccessAll())
	}
	for _, n := range tt.AccessAll() {
		if strings.Contains(n.Name, "×") {
			t.Errorf("assistive technology sees %q", n.Name)
		}
	}
	tt.Click("Before")
	tt.Key(0, KeyTab)
	if !tt.Focused("One") {
		t.Errorf("Tab from Before went elsewhere than the tab chosen")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Errorf("Tab from the tabs went elsewhere than After, past the close buttons")
	}
}

// A disabled tab stays where it is: it drags nothing, as it takes no
// clicks, and its close button closes nothing. One disabled as it is
// dragged moves where it drops, and is not chosen: the tab chosen stays
// chosen, at its place after the move.
func TestTabsBaseReorderDisabled(t *testing.T) {
	names := namesOf("One", "Two", "Three", "Four")
	tab, changes, disabled := NewSignal(2), 0, NewSignal("Two")
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.Reorder(func(from, to int) { names.Set(MoveItems(names.Peek(), []int{from}, to)) })
		tabs.OnClose(func(i int) { names.Set(slices.Delete(slices.Clone(names.Peek()), i, i+1)) })
		tabs.List.OnChange(func() { changes++ }).Style(style.Gap(8)).Children(func() {
			For(names, func(s string) string { return s }, func(name string) {
				tabs.Tab().Label(name).Style(style.Padding(4, 8)).Disabled(func() bool { return disabled.Get() == name }).Children(func() {
					Text(name)
					tabs.CloseButton().Label("Close " + name).Children(func() { Text("×") })
				})
			})
		})
	}, 600, 200)
	check := func(what string, want []string, wantTab int) {
		t.Helper()
		if !slices.Equal(names.Peek(), want) || tab.Peek() != wantTab || changes != 0 {
			t.Fatalf("%s: tabs %v, tab %d, %d changes; want %v, tab %d, none", what, names.Peek(), tab.Peek(), changes, want, wantTab)
		}
		if got := checkedTabs(tt, want); !slices.Equal(got, []string{want[wantTab]}) {
			t.Fatalf("%s: the tabs checked are %v, want %s", what, got, want[wantTab])
		}
	}
	two, three := tcRect(tt, "Two"), tcRect(tt, "Three")
	tcDrag(tt, Point{two.X + 4, two.Y + 4}, Point{three.X + three.W - 2, three.Y + 4})
	tt.Frame()
	check("disabled Two dragged past Three", []string{"One", "Two", "Three", "Four"}, 2)
	x := tcRect(tt, "Close Two")
	tt.ClickAt(x.Center())
	tt.Frame()
	check("the close button of the disabled Two", []string{"One", "Two", "Three", "Four"}, 2)

	// dragDisabling drags name to p, disabling it on the way.
	dragDisabling := func(name string, p Point) {
		disabled.Set("")
		tt.Frame()
		r := tcRect(tt, name)
		tt.Press(Point{r.X + 4, r.Y + 4}, 0)
		tt.MoveTo(Point{r.X + 20, r.Y + 4})
		disabled.Set(name)
		tt.Frame()
		tt.MoveTo(p)
		tt.Release(p)
		tt.Frame()
	}
	dragDisabling("Two", Point{three.X + three.W - 2, three.Y + 4})
	check("Two, disabled as it was dragged, dropped past Three", []string{"One", "Three", "Two", "Four"}, 1)
	three = tcRect(tt, "Three")
	dragDisabling("Four", Point{three.X + 2, three.Y + 4})
	check("Four, disabled as it was dragged, dropped before Three", []string{"One", "Four", "Three", "Two"}, 2)
}

// A tab let go past the window's edge tells it with OnDragMissed on its
// Tab, as to open it in a window of its own, and stays where it was; its
// OnDragging hears the drag start and end.
func TestTabsBaseDragMissed(t *testing.T) {
	names := namesOf("One", "Two")
	tab := NewSignal(0)
	var missed []string
	var dragging []bool
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.Reorder(func(from, to int) { names.Set(MoveItems(names.Peek(), []int{from}, to)) })
		tabs.List.Style(style.Gap(8)).Children(func() {
			For(names, func(s string) string { return s }, func(name string) {
				tabs.Tab().Label(name).Style(style.Padding(4, 8)).Children(func() { Text(name) }).
					OnDragMissed(func(Point) { missed = append(missed, name) }).
					OnDragging(func(on bool) { dragging = append(dragging, on) })
			})
		})
	}, 400, 200)
	two := tcRect(tt, "Two")
	tcDrag(tt, Point{two.X + 4, two.Y + 4}, Point{450, 300})
	tt.Frame()
	if !slices.Equal(missed, []string{"Two"}) || !slices.Equal(names.Peek(), []string{"One", "Two"}) || tab.Peek() != 0 {
		t.Fatalf("Two let go past the edge: missed %v, tabs %v, tab %d", missed, names.Peek(), tab.Peek())
	}
	if !slices.Equal(dragging, []bool{true, false}) {
		t.Errorf("OnDragging of the tab dragged heard %v", dragging)
	}
}

// Backspace in a text typed in a tab, as its name renamed in place,
// deletes a character, and closes no tab: the text takes it.
func TestTabsBaseCloseLeavesKeysToTextInTab(t *testing.T) {
	names := namesOf("Notes", "Plan")
	tab := NewSignal(0)
	text := NewSignal("Ideas")
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.OnClose(func(i int) { names.Set(slices.Delete(slices.Clone(names.Peek()), i, i+1)) })
		tabs.List.Style(style.Gap(8)).Children(func() {
			For(names, func(s string) string { return s }, func(name string) {
				tabs.Tab().Label(name).Style(style.Padding(4, 8)).Children(func() {
					if name == "Notes" {
						TextInput(text).Label("Name").Style(style.Width(80))
					} else {
						Text(name)
					}
				})
			})
		})
	}, 400, 200)
	if err := tt.Click("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyBackspace)
	tt.Frame()
	if text.Peek() != "Idea" || len(names.Peek()) != 2 {
		t.Fatalf("Backspace in a text in a tab: text %q, tabs %v", text.Peek(), names.Peek())
	}
	tt.Click("Plan")
	tt.Key(0, KeyBackspace)
	tt.Frame()
	if !slices.Equal(names.Peek(), []string{"Notes"}) {
		t.Errorf("Backspace on a tab: %v, want [Notes]", names.Peek())
	}
}

// A list that scrolls its tabs scrolls as a tab dragged nears its edge,
// and the tab drops where it shows then: past the last, at the end.
func TestTabsBaseReorderScrolls(t *testing.T) {
	var all []string
	for i := range 12 {
		all = append(all, fmt.Sprintf("Tab %d", i))
	}
	names, tab := namesOf(all...), NewSignal(0)
	var list Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Stretch)).Children(func() {
			tabs := TabsBase(tab)
			tabs.Reorder(func(from, to int) { names.Set(MoveItems(names.Peek(), []int{from}, to)) })
			// A thin bar, which leaves the tabs their presses.
			list = tabs.List.Style(style.Overflow(style.ScrollX), style.Gap(4)).ScrollbarStyle(ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3})
			list.Children(func() {
				For(names, func(s string) string { return s }, func(name string) {
					tabs.Tab().Label(name).Style(style.Padding(4, 8)).Children(func() { Text(name) })
				})
			})
		})
	}, 300, 200)
	first := tcRect(tt, "Tab 0")
	edge := Point{295, first.Y + 5}
	tt.Press(Point{first.X + 5, first.Y + 5}, 0)
	tt.MoveTo(Point{first.X + 15, first.Y + 5})
	tt.MoveTo(edge)
	// Held there until the list is at its end.
	for at := float32(-1); tt.e.x(list.id).scroll.scrollX != at; {
		at = tt.e.x(list.id).scroll.scrollX
		tt.Advance(100 * time.Millisecond)
	}
	if tt.e.x(list.id).scroll.scrollX == 0 {
		t.Fatalf("the list did not scroll as a tab was held at its edge")
	}
	tt.Release(edge)
	tt.Frame()
	if got := names.Peek(); got[0] != "Tab 1" || got[11] != "Tab 0" || tab.Peek() != 11 {
		t.Errorf("Tab 0 dropped at the end of the list scrolled there: %v, tab %d", got, tab.Peek())
	}
}

// TestTabsBaseCentersItems: the row a TabsBase (and a SegmentedBase)
// makes centers its tabs across, as a Row does, when it is taller than
// they are: a fixed-height tab in a stretched list sits in the middle,
// not at the top.
func TestTabsBaseCentersItems(t *testing.T) {
	for _, part := range []string{"tabs", "segmented"} {
		sel := NewSignal(0)
		var item Element
		tt := NewTester(func() {
			ScrollView().Style(style.Direction(style.Horizontal), style.Width(200), style.Height(32), style.Overflow(style.ScrollX)).Children(func() {
				if part == "tabs" {
					tabs := TabsBase(sel)
					tabs.List.Children(func() {
						item = tabs.Tab().Label("one").Style(style.Width(50), style.Height(22))
						item.Children(func() { Text("one") })
					})
				} else {
					sg := SegmentedBase(sel)
					sg.Group.Children(func() {
						item = sg.Segment().Label("one").Style(style.Width(50), style.Height(22))
						item.Children(func() { Text("one") })
					})
				}
			})
		}, 200, 40)
		tt.Frame()
		if b := item.Bounds(); b.Y != 5 {
			t.Errorf("the 22-high %s of a 32-high row is at y %v, not 5", part, b.Y)
		}
	}
}
