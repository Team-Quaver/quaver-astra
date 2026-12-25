package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// laStrings shows the items of a signal of strings as rows of 20 DIPs,
// "Row s", keyed by themselves.
func laStrings(items *Signal[[]string]) *ListElement[string, string] {
	return List(items, func(s string) string { return s }, func(s string, r ListRow) {
		Text("Row " + s)
	}).RowHeight(20)
}

// laChosen returns the keys of set, sorted.
func laChosen[K comparable](set *Set[K], less func(a, b K) int) []K {
	k := slices.Clone(set.PeekKeys())
	slices.SortFunc(k, less)
	return k
}

func laCmp(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// The choice stays with its item as rows come above it, and the app
// choosing another row is not rows moving.
func TestListKeysKeepTheChoice(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d"}, nil)
	sel := NewSignal("c")
	var l *ListElement[string, string]
	tt := NewTester(func() { l = laStrings(items).Select(sel) }, 300, 400)
	items.Set([]string{"z", "y", "a", "b", "c", "d"})
	tt.Frame()
	if cur, ok := l.ch.cursor(); sel.Peek() != "c" || !ok || cur != 4 {
		t.Errorf("two rows added above: chose %q at %d (%v)", sel.Peek(), cur, ok)
	}
	if tt.e.n(nodeOfRow(l, 4)).state&stateChecked == 0 {
		t.Error("two rows added above: row 4, of c, not shown chosen")
	}
	sel.Set("z")
	tt.Frame()
	if cur, ok := l.ch.cursor(); sel.Peek() != "z" || cur != 0 || !ok {
		t.Errorf("chose row 0: %q at %d", sel.Peek(), cur)
	}
}

// The app choosing an item of rows it changed, at the index the choice
// had, is not rows moving: the choice is its item's.
func TestListKeysAppChoiceAtTheSameIndex(t *testing.T) {
	items := NewSignalFunc([]string{"notes", "plan"}, nil)
	sel := NewSignal("notes")
	set := NewSet("notes")
	var l *ListElement[string, string]
	tt := NewTester(func() { l = laStrings(items).Select(sel).SelectMany(set) }, 300, 400)
	// A paste brings "icon", which sorts first: the app chooses it, at
	// the row "notes" had.
	items.Set([]string{"icon", "notes", "plan"})
	set.Replace("icon")
	sel.Set("icon")
	tt.Frame()
	if cur, _ := l.ch.cursor(); cur != 0 || !slices.Equal(laChosen(set, laCmp), []string{"icon"}) {
		t.Errorf("chose the pasted row 0: cursor %d, chosen %v", cur, set.PeekKeys())
	}
	// "notes", chosen, renamed in its place: the app chooses it by its
	// new name.
	set.Replace("notes")
	sel.Set("notes")
	tt.Frame()
	items.Set([]string{"icon", "minutes", "plan"})
	set.Replace("minutes")
	sel.Set("minutes")
	tt.Frame()
	if cur, ok := l.ch.cursor(); cur != 1 || !ok {
		t.Errorf("the renamed row, chosen by the app, lost the cursor: %d (%v)", cur, ok)
	}
	// Rows coming above a choice the app keeps move the cursor with it.
	items.Set([]string{"a", "b", "icon", "minutes", "plan"})
	tt.Frame()
	if cur, _ := l.ch.cursor(); cur != 3 {
		t.Errorf("two rows added above: cursor %d", cur)
	}
	tt.Focus("Row plan")
	tt.Key(0, KeyUp)
	if sel.Peek() != "icon" {
		t.Errorf("Up from minutes chose %q", sel.Peek())
	}
}

// The app choosing a new item at the row the choice had, as a new file
// sorted above the one chosen, then chosen, as a file list does once it
// is created: the choice follows the new item from then on.
func TestListChooseAtTheSameIndex(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c"}, nil)
	sel := NewSignal("b")
	var l *ListElement[string, string]
	tt := NewTester(func() { l = laStrings(items).Select(sel) }, 300, 400)
	items.Set([]string{"a", "new", "b", "c"})
	sel.Set("new")
	tt.Frame()
	if cur, _ := l.ch.cursor(); cur != 1 {
		t.Fatalf("chose the new row 1: cursor %d", cur)
	}
	items.Set([]string{"x", "a", "new", "b", "c"})
	tt.Frame()
	if cur, _ := l.ch.cursor(); cur != 2 || sel.Peek() != "new" {
		t.Errorf("a row added above: cursor %d, chose %q", cur, sel.Peek())
	}
	sel.Set("")
	tt.Frame()
	if _, ok := l.ch.cursor(); ok {
		t.Error("chose none: a cursor")
	}
	for i := range 5 {
		if tt.e.n(nodeOfRow(l, i)).state&stateChecked != 0 {
			t.Errorf("chose none: row %d shown chosen", i)
		}
	}
}

// Without a choice of its own, the cursor is the list's, which the user
// moves: it follows its item as rows come above it, though the item is
// not chosen, and is gone with it.
func TestListCursorFollowsItsItemNotChosen(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d", "e"}, nil)
	set := NewSet[string]()
	var l *ListElement[string, string]
	tt := NewTester(func() { l = laStrings(items).SelectMany(set) }, 300, 400)
	tt.Click("Row c")
	clickWith(tt, "Row c", Cmd)
	if cur, ok := l.ch.cursor(); set.PeekLen() != 0 || !ok || cur != 2 {
		t.Fatalf("Cmd-click on chosen Row c: cursor %d (%v), chosen %v", cur, ok, set.PeekKeys())
	}
	items.Set([]string{"x", "y", "a", "b", "c", "d", "e"})
	tt.Frame()
	if cur, _ := l.ch.cursor(); cur != 4 {
		t.Errorf("two rows added above: cursor %d, want 4 (c)", cur)
	}
	tt.Key(0, KeyDown)
	if got := set.PeekKeys(); !slices.Equal(got, []string{"d"}) {
		t.Errorf("Down from c chose %v", got)
	}
	// The app deletes the rows chosen at the end, and the choice: the
	// cursor goes with them, and Down starts from the first row again.
	tt.Click("Row e")
	items.Set([]string{"x", "y", "a"})
	set.Clear()
	tt.Frame()
	if cur, ok := l.ch.cursor(); ok {
		t.Errorf("its row deleted: cursor %d", cur)
	}
	tt.Key(0, KeyDown)
	if got := set.PeekKeys(); !slices.Equal(got, []string{"x"}) {
		t.Errorf("Down after the rows were deleted chose %v, want [x]", got)
	}
}

// Down at the last row, scrolled away from it, shows it again; a chosen
// item that goes away leaves no row chosen, and Down starts from the top.
func TestListChoiceAtTheEnds(t *testing.T) {
	items := NewSignalFunc(ints(500), nil)
	sel := NewSignal(499)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).RowHeight(30).Select(sel).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	tt.e.setFocus(l.id, true)
	l.ScrollTo(100, style.Start)
	tt.Frame()
	tt.Key(0, KeyDown)
	if r, ok := rowBox(l, 499); sel.Peek() != 499 || !ok || r.Y+r.H != 400 {
		t.Errorf("Down at the last row: chose %d, at %v (%v)", sel.Peek(), r, ok)
	}
	items.Set(ints(400))
	tt.Frame()
	if _, ok := l.ch.cursor(); ok {
		t.Error("the chosen item went away: a cursor")
	}
	first, last := l.Visible()
	for i := first; i < last; i++ {
		if tt.e.n(nodeOfRow(l, i)).state&stateChecked != 0 {
			t.Errorf("the chosen item went away: row %d shown chosen", i)
		}
	}
	tt.Key(0, KeyDown)
	if sel.Peek() != 0 {
		t.Errorf("Down with nothing chosen chose %d", sel.Peek())
	}
}

// ExtendTo chooses from the row Shift extends from, as Shift-click does,
// for an app's own keys.
func TestExtendToFromPivot(t *testing.T) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(10), self, textRow).RowHeight(20).SelectMany(set)
	}, 300, 400)
	tt.Click("Row 2")
	l.ExtendTo(6)
	tt.Frame()
	if got := chosenKeys(set); !slices.Equal(got, []int{2, 3, 4, 5, 6}) {
		t.Fatalf("ExtendTo(6) from row 2: chose %v", got)
	}
	tt.Key(Shift, KeyUp)
	if got := chosenKeys(set); !slices.Equal(got, []int{2, 3, 4, 5}) {
		t.Fatalf("then Shift+Up: chose %v", got)
	}
}

// Shift extends from the row clicked last, though the app's bindings run
// on every change of the choice.
func TestPivotKeptAcrossRebuilds(t *testing.T) {
	set := NewSet[int]()
	sel := NewSignal(-1)
	runs := 0
	tt := NewTester(func() {
		List(ints(6), self, textRow).RowHeight(20).Select(sel).SelectMany(set)
		Text(func() string { runs++; return fmt.Sprint(sel.Get(), set.Len()) })
	}, 300, 300)
	tt.Click("Row 1")
	tt.Key(0, KeyDown)
	tt.Click("Row 0")
	tt.Key(Shift, KeyDown)
	if got := chosenKeys(set); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("click Row 1, Down, click Row 0, Shift+Down: chose %v (ran %d times)", got, runs)
	}
}

// A list in the pane of a Split tells its choice and its activation as
// anywhere else.
func TestListInsideConstructorReportsChanged(t *testing.T) {
	sel := NewSignal(-1)
	size := NewSignal[float32](150)
	changed, submitted := 0, 0
	tt := NewTester(func() {
		Split(size, func() {
			List(ints(5), self, textRow).Select(sel).OnActivate(func(int) { submitted++ })
		}, func() {})
		Watch(sel.Get, func(int, int) { changed++ })
	}, 400, 300)
	changed = 0 // as it was made
	if err := tt.Click("Row 2"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if sel.Peek() != 3 || changed != 2 || submitted != 1 {
		t.Errorf("chose %d, changed %d times, submitted %d times; want 3, 2, 1", sel.Peek(), changed, submitted)
	}
}

// Issue #1439: a chat list draws its rows' hover and press from the row,
// whose content takes no input for it: the row, named by RowLabel, takes
// the click and chooses.
func TestListRowPointerState(t *testing.T) {
	names := []string{"Alice", "Bob", "Carol"}
	sel := NewSignal(-1)
	type seen struct {
		hovered, pressed bool
		x, y             float32
	}
	var rows [3]seen
	tt := NewTester(func() {
		List(ints(3), self, func(i int, r ListRow) {
			r.Element().
				OnHover(func(in bool) { rows[i].hovered = in }).
				OnPress(func(down bool) { rows[i].pressed = down }).
				OnPointer(func(ev PointerEvent) { rows[i].x, rows[i].y = ev.X, ev.Y })
			Box().Style(style.Height(40), style.Grow(1)).Children(func() { Text(names[i]) })
		}).Select(sel).RowLabel(func(i int) string { return "Chat with " + names[i] }).Style(laFlat).RowStyle(laFlat)
	}, 300, 200)
	bob, ok := tt.Find("Chat with Bob")
	if !ok {
		t.Fatal("no row is labeled Chat with Bob")
	}
	only := func(what string, i int, get func(seen) bool) {
		t.Helper()
		for j, r := range rows {
			if get(r) != (j == i) {
				t.Errorf("%s: row %d reports %v", what, j, get(r))
			}
		}
	}
	at := Point{bob.X + 30, bob.Y + 10}
	tt.MoveTo(at)
	only("hover over Bob", 1, func(r seen) bool { return r.hovered })
	only("hover over Bob", -1, func(r seen) bool { return r.pressed })
	tt.Press(at, 0)
	only("press on Bob", 1, func(r seen) bool { return r.pressed })
	if r := rows[1]; r.x != 30 || r.y != 10 {
		t.Errorf("press on Bob: pressed at (%v, %v) in the row, want (30, 10)", r.x, r.y)
	}
	tt.Release(at)
	only("released", -1, func(r seen) bool { return r.pressed })
	if sel.Peek() != 1 {
		t.Fatalf("click on Bob: chose %d", sel.Peek())
	}
	if err := tt.Click("Chat with Carol"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != 2 {
		t.Errorf("click on Carol: chose %d", sel.Peek())
	}
	only("after the click on Carol", 2, func(r seen) bool { return r.hovered })
	tt.MoveTo(at)
	only("hover back over Bob", 1, func(r seen) bool { return r.hovered })
}

// A list choosing no rows tells its rows' press to what asks for it.
func TestListRowPressedWithoutChoosing(t *testing.T) {
	pressed := -1
	tt := NewTester(func() {
		List(ints(3), self, func(i int, r ListRow) {
			r.Element().OnPress(func(down bool) {
				if down {
					pressed = i
				} else if pressed == i {
					pressed = -1
				}
			})
			Textf("Row %d", i)
		}).RowHeight(40)
	}, 300, 200)
	r, ok := tt.Find("Row 2")
	if !ok {
		t.Fatal("no Row 2")
	}
	tt.Press(r.Center(), 0)
	if pressed != 2 {
		t.Errorf("press on Row 2: row %d reports the press", pressed)
	}
	tt.Release(r.Center())
	if pressed != -1 {
		t.Errorf("released: row %d reports the press", pressed)
	}
}

// TestListSelectKeyNoRowHas: a Select holding a key no row has, the
// documented none chosen, is looked for once per change of the items or
// of the key, not on every frame that sends assistive technology a tree
// or every key the list sees (#3048).
func TestListSelectKeyNoRowHas(t *testing.T) {
	const n = 10_000
	items := NewSignalFunc(make([]int, n), nil)
	for i := range items.Peek() {
		items.Peek()[i] = i + 1
	}
	calls := 0
	sel := NewSignal(0) // no row has the key 0: none chosen
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, func(i int) int { calls++; return i }, func(i int, r ListRow) {
			Text("row")
		}).RowHeight(20).Select(sel).Label("rows").Style(style.Grow(1))
	}, 400, 300)
	tt.Key(0, KeyTab) // the list takes the focus
	tt.UseScreenReader()
	tt.Frame()
	scroll := func() int {
		calls = 0
		tt.Scroll(Point{X: 200, Y: 150}, 0, 20)
		return calls
	}
	key := func() int {
		calls = 0
		tt.Key(0, KeyF5) // a key the list does not take
		return calls
	}
	scroll()
	if c := scroll(); c > 100 {
		t.Errorf("a frame with none chosen called key %d times", c)
	}
	if c := key(); c > 100 {
		t.Errorf("a key with none chosen called key %d times", c)
	}
	// Another key no row has is looked for once.
	sel.Set(-1)
	tt.Frame()
	scroll()
	if c := scroll(); c > 100 {
		t.Errorf("a frame with another key no row has called key %d times", c)
	}
	// Items that come to have the key choose it.
	list := slices.Clone(items.Peek())
	list[n/2] = -1
	items.Set(list)
	tt.Frame()
	if i, ok := l.ch.cursor(); !ok || i != n/2 {
		t.Errorf("the items that came to have the key: cursor %d, %v", i, ok)
	}
}

// With Toggles a click checks a row in or out of the choice with no key
// held, and Shift still extends; with ToggleAt only a click where it says
// (a check box at the row's start) does, and one past it chooses the row
// alone.
func TestListToggles(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d"}, nil)
	set := NewSet[string]()
	toggles := NewSignal(true)
	tt := NewTester(func() {
		Show(toggles, func() {
			List(items, func(s string) string { return s }, func(s string, r ListRow) {
				Text("Row " + s)
			}).RowHeight(24).SelectMany(set).Toggles()
		}, func() {
			List(items, func(s string) string { return s }, func(s string, r ListRow) {
				Text("Row " + s)
			}).RowHeight(24).SelectMany(set).ToggleAt(func(s string, at Point) bool { return at.X < 20 })
		})
	}, 300, 300)
	tt.Click("Row a")
	tt.Click("Row c")
	tt.Click("Row b")
	tt.Click("Row a")
	if got := set.PeekKeys(); !slices.Equal(sortedKeys(got), []string{"b", "c"}) {
		t.Fatalf("toggled a, c, b, a: chose %v", got)
	}
	tt.HoldModifiers(Shift)
	tt.Click("Row d")
	tt.HoldModifiers(0)
	// From a, clicked last, as after a Cmd-click.
	if got := set.PeekKeys(); !slices.Equal(sortedKeys(got), []string{"a", "b", "c", "d"}) {
		t.Fatalf("Shift-click on d: chose %v", got)
	}
	tt.Click("Row a")
	toggles.Set(false)
	tt.Frame()
	r, _ := tt.Find("Row a")
	tt.ClickAt(Point{r.X + 5, r.Y + r.H/2})
	if got := set.PeekKeys(); !slices.Equal(sortedKeys(got), []string{"a", "b", "c", "d"}) {
		t.Fatalf("on the box of a: chose %v", got)
	}
	tt.ClickAt(Point{150, r.Y + r.H/2})
	if got := set.PeekKeys(); !slices.Equal(got, []string{"a"}) {
		t.Errorf("past the box of a: chose %v", got)
	}
}

func sortedKeys(k []string) []string {
	k = slices.Clone(k)
	slices.Sort(k)
	return k
}

// A row that is a Group shows its cells' GroupPressed looks while it is
// pressed, and not once the pointer lets go; the press still chooses the
// row.
func TestListRowGroupPressed(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b"}, nil)
	sel := NewSignal("")
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			r.Element().Group()
			Box().Label("mark " + s).Style(style.Of(style.Width(10), style.Height(10), style.GroupPressed(style.Opacity(0.5))))
			Text("Row " + s)
		}).RowHeight(24).Select(sel)
	}, 300, 300)
	pressed := func() bool {
		o, _ := tt.e.paintStyle(tt.find("mark b")).Opacity.Value()
		return o == 0.5
	}
	r, _ := tt.Find("Row b")
	tt.Press(r.Center(), 0)
	if !pressed() {
		t.Fatal("not pressed as its row was")
	}
	tt.Release(r.Center())
	if pressed() {
		t.Error("still pressed after the release")
	}
	if sel.Peek() != "b" {
		t.Errorf("the press chose %q", sel.Peek())
	}
}
