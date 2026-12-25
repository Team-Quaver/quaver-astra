package command

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

func TestRanking(t *testing.T) {
	items := []Item{
		{ID: "all", Title: "Open All Files"},
		{ID: "file", Title: "Open File"},
		{ID: "folder", Title: "Open Folder"},
		{ID: "settings", Title: "Preferences", Keywords: "settings configuration"},
		{ID: "unicode", Title: "Σ Settings 中文"},
	}
	for _, tc := range []struct {
		q    string
		want []string
	}{
		{"", []string{"all", "file", "folder", "settings", "unicode"}},
		{"Open File", []string{"file", "all"}},
		{"of", []string{"file", "folder", "all", "settings"}},
		{"configuration", []string{"settings"}},
		{"ς 中文", []string{"unicode"}},
		{"no matches", nil},
	} {
		var s results
		s.refresh(items, tc.q, true)
		var got []string
		for _, m := range s.matches {
			got = append(got, items[m.index].ID)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: %v want %v", tc.q, got, tc.want)
		}
	}
}

// paletteTest shows a button opening a palette of items.
func paletteTest(items *ui.Signal[[]Item]) (*State, *ui.Tester, *[]string) {
	s := NewState()
	s.Label, s.Placeholder = "Commands", "Search commands"
	var picked []string
	tt := ui.NewTester(func() {
		ui.Button("Open palette").OnClick(func() { s.Open.Set(true) })
		Palette(s, items, func(id string) { picked = append(picked, id) })
	}, 800, 600)
	return s, tt, &picked
}

func itemsOf(items ...Item) *ui.Signal[[]Item] { return ui.NewSignalFunc(items, nil) }

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// chosen returns the title of the row chosen, as assistive technology
// reads it.
func chosen(tt *ui.Tester) string {
	for _, n := range uihook.AccessTree(tt).Nodes {
		if n.Role == ui.RoleListItem && n.States&platform.AccessSelected != 0 {
			return n.Label
		}
	}
	return ""
}

func TestInteraction(t *testing.T) {
	items := itemsOf(Item{ID: "open", Title: "Open File"}, Item{ID: "save", Title: "Save", Disabled: true}, Item{ID: "settings", Title: "Settings", Keywords: "preferences"})
	s, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	if !s.Open.Peek() || !tt.TextInputState().Active {
		t.Fatal("input did not take focus")
	}
	if got := chosen(tt); got != "Open File" {
		t.Fatalf("the first command is not chosen: %q", got)
	}
	tt.Key(0, ui.KeyDown)
	if got := chosen(tt); got != "Settings" {
		t.Fatalf("disabled result was not skipped: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.Open.Peek() || !slices.Equal(*picked, []string{"settings"}) {
		t.Fatalf("choose: open=%v picked=%v", s.Open.Peek(), *picked)
	}
	tt.Frame()
	if len(*picked) != 1 {
		t.Fatal("action repeated")
	}
	if !tt.Focused("Open palette") {
		t.Fatal("focus not restored")
	}
	click(t, tt, "Open palette")
	tt.Type("prefs")
	if got := chosen(tt); got != "Settings" {
		t.Fatalf("keyword filter chose %q: %v", got, tt.Texts())
	}
	click(t, tt, "Settings")
	if !slices.Equal(*picked, []string{"settings", "settings"}) || s.Open.Peek() {
		t.Fatalf("pointer: %v %v", *picked, s.Open.Peek())
	}
	click(t, tt, "Open palette")
	if s.Query.Peek() != "" {
		t.Fatal("query survived reopening")
	}
	tt.Type("zzzz")
	if !tt.HasText("No results") {
		t.Fatalf("empty message: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if !s.Open.Peek() || len(*picked) != 2 {
		t.Fatal("empty list chose a command")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s.Open.Peek() {
		t.Fatal("escape did not dismiss")
	}
	click(t, tt, "Open palette")
	tt.ClickAt(ui.Point{X: 2, Y: 2})
	tt.Frame()
	if s.Open.Peek() {
		t.Fatal("outside click did not dismiss")
	}
}

func TestShortcut(t *testing.T) {
	items := itemsOf(
		Item{ID: "open", Title: "Open File", Shortcut: Shortcut{Mods: ui.Cmd, Key: ui.KeyO}},
		Item{ID: "plain", Title: "Plain Command"},
	)
	_, tt, _ := paletteTest(items)
	click(t, tt, "Open palette")
	want := ui.ShortcutText(ui.Cmd, ui.KeyO)
	if want == "" || !tt.HasText(want) {
		t.Fatalf("shortcut %q not drawn: %v", want, tt.Texts())
	}
	if got := chosen(tt); got != "Open File" {
		t.Fatalf("shortcut changed the ranking: %q", got)
	}
}

func TestQueryBeforeOpening(t *testing.T) {
	items := itemsOf(Item{ID: "run", Title: "Run Task"}, Item{ID: "open", Title: "Open File"})
	s, tt, _ := paletteTest(items)
	s.Query.Set("run")
	s.Open.Set(true)
	tt.Frame()
	if s.Query.Peek() != "run" || !tt.HasText("Run Task") || tt.HasText("Open File") {
		t.Fatalf("query before opening: %q %v", s.Query.Peek(), tt.Texts())
	}
}

func TestFuzzyWordStarts(t *testing.T) {
	items := []Item{{ID: "toggle", Title: "Toggle Sidebar"}, {ID: "show", Title: "Show Sidebar"}}
	var s results
	s.refresh(items, "side", true)
	if len(s.matches) != 2 {
		t.Fatalf("matches: %+v", s.matches)
	}
	// Both read the whole word "Sidebar"; the earlier word wins.
	if got := items[s.matches[0].index].ID; got != "show" {
		t.Fatalf("ranking: %v", s.matches)
	}
}

func TestDynamicItems(t *testing.T) {
	a, b, c := Item{ID: "a", Title: "Alpha"}, Item{ID: "b", Title: "Beta"}, Item{ID: "c", Title: "Gamma"}
	items := itemsOf(a, b, c)
	_, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	tt.Key(0, ui.KeyDown)
	items.Set([]Item{c, b, a})
	tt.Frame()
	if got := chosen(tt); got != "Beta" {
		t.Fatalf("choice did not follow ID: %q", got)
	}
	b.Disabled = true
	items.Set([]Item{c, b, a})
	tt.Frame()
	if got := chosen(tt); got != "Gamma" {
		t.Fatalf("disabled choice did not move: %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(*picked, []string{"c"}) {
		t.Fatal(*picked)
	}
}

func TestLargeList(t *testing.T) {
	list := make([]Item, 10000)
	for i := range list {
		list[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Command %05d", i)}
	}
	_, tt, picked := paletteTest(itemsOf(list...))
	click(t, tt, "Open palette")
	if n := len(tt.Texts()); n > 100 {
		t.Fatalf("made the entire list: %d texts", n)
	}
	for range 20 {
		tt.Key(0, ui.KeyPageDown)
	}
	tt.Frame()
	name := chosen(tt)
	if name != "Command 00160" {
		t.Fatalf("20 pages down chose %q", name)
	}
	if r, ok := tt.Find(name); !ok || r.H <= 0 {
		t.Fatalf("active row was not scrolled into view: %s %+v", name, r)
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(*picked, []string{"160"}) {
		t.Fatal(*picked)
	}
}

func TestDisabledAndLocale(t *testing.T) {
	items := itemsOf(Item{ID: "a", Title: "Unavailable", Disabled: true})
	s, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	tt.Click("Unavailable")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !s.Open.Peek() || len(*picked) != 0 {
		t.Fatal("disabled command ran")
	}
	s.Open.Set(false)
	tt.Frame()
	tt.SetLocale("zh-Hans")
	t.Cleanup(func() { tt.SetLocale("") })
	click(t, tt, "Open palette")
	tt.Type("nope")
	if tt.HasText("No results") || len(tt.Texts()) == 0 {
		t.Fatalf("empty message not localized: %v", tt.Texts())
	}
}

func TestUnchangedSearchAllocs(t *testing.T) {
	var s results
	items := []Item{{ID: "a", Title: "Open File"}}
	s.refresh(items, "of", true)
	if n := testing.AllocsPerRun(100, func() { s.refresh(items, "of", false) }); n != 0 {
		t.Fatal("unchanged filtering allocations", n)
	}
}

func TestInvalidIDs(t *testing.T) {
	for _, items := range [][]Item{{{Title: "No ID"}}, {{ID: "a"}, {ID: "a"}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("invalid IDs accepted")
				}
			}()
			new(results).refresh(items, "", true)
		}()
	}
}

func TestComposition(t *testing.T) {
	items := itemsOf(Item{ID: "a", Title: "中文设置", Detail: "Editor settings"}, Item{ID: "b", Title: "Open File"})
	s, tt, picked := paletteTest(items)
	click(t, tt, "Open palette")
	tt.Compose("中文", 2)
	tt.Frame()
	if s.Query.Peek() != "" || len(*picked) != 0 || !tt.HasText("Open File") {
		t.Fatal("preedit ran or filtered commands")
	}
	tt.Compose("", 0)
	tt.Type("中文")
	tt.Frame()
	if tt.HasText("Open File") || !tt.HasText("Editor settings") {
		t.Fatalf("typed: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(*picked, []string{"a"}) {
		t.Fatal(*picked)
	}
}

// TestTypingBudget types into a palette of a thousand commands: each key
// filters them, and only the rows in view are made.
func TestTypingBudget(t *testing.T) {
	list := make([]Item, 1000)
	for i := range list {
		list[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Command %04d", i), Detail: "A command"}
	}
	_, tt, _ := paletteTest(itemsOf(list...))
	click(t, tt, "Open palette")
	before := tt.Stats()
	tt.Type("9")
	tt.Frame()
	d := tt.Stats()
	if made := d.Made - before.Made; made > 60 {
		t.Errorf("a key made %d nodes", made)
	}
}

func TestViewportAndWheel(t *testing.T) {
	list := make([]Item, 1000)
	for i := range list {
		list[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Command %04d", i), Detail: "A command"}
	}
	_, tt, picked := paletteTest(itemsOf(list...))
	click(t, tt, "Open palette")
	tt.Resize(320, 420)
	tt.SetScale(2)
	r, ok := tt.Find("Command 0000")
	if !ok {
		t.Fatal("no first command")
	}
	tt.Scroll(ui.Point{X: r.X + 10, Y: r.Y + 10}, 0, 4800)
	tt.Frame()
	if _, ok := tt.Find("Command 0000"); ok {
		t.Fatal("wheel did not scroll")
	}
	var name string
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "Command ") {
			if r, ok := tt.Find(s); ok && r.Y > 60 {
				name = s
				break
			}
		}
	}
	click(t, tt, name)
	if want := strings.TrimLeft(strings.TrimPrefix(name, "Command "), "0"); !slices.Equal(*picked, []string{want}) {
		t.Fatal(*picked, name)
	}
}

func FuzzFuzzySubsequence(f *testing.F) {
	for _, s := range [][2]string{{"Open File", "of"}, {"Σ ς σ", "Σσ"}, {"中文设置", "中设"}, {"Kelvin K", "k"}, {"", ""}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, text, query string) {
		if len(text) > 512 || len(query) > 512 {
			return
		}
		qs := []rune(query)
		j := 0
		for _, r := range text {
			if j < len(qs) && strings.EqualFold(string(r), string(qs[j])) {
				j++
			}
		}
		_, got := fuzzy(text, qs)
		if want := j == len(qs); got != want {
			t.Fatalf("%q %q: %v want %v", text, query, got, want)
		}
	})
}

func BenchmarkSearch10000(b *testing.B) {
	items := make([]Item, 10000)
	for i := range items {
		items[i] = Item{ID: fmt.Sprint(i), Title: fmt.Sprintf("Open File %05d", i), Keywords: "read browse file"}
	}
	var s results
	s.refresh(items, "", true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.refresh(items, []string{"of", "op fi"}[i%2], false)
	}
}

// TestActiveDescendant checks that assistive technology reads the item
// chosen as the field keeps the focus, and the field as a combo box,
// expanded, completing what is typed, and controlling the list.
func TestActiveDescendant(t *testing.T) {
	items := itemsOf(Item{ID: "open", Title: "Open File"}, Item{ID: "settings", Title: "Settings"})
	_, tt, _ := paletteTest(items)
	click(t, tt, "Open palette")
	focusLabel := func() string {
		tree := uihook.AccessTree(tt)
		for _, n := range tree.Nodes {
			if n.ID == tree.Focus {
				return n.Label
			}
		}
		return ""
	}
	if got := focusLabel(); got != "Open File" {
		t.Fatalf("assistive technology's focus is on %q", got)
	}
	tt.Key(0, ui.KeyDown)
	if got := focusLabel(); got != "Settings" {
		t.Fatalf("after Down, assistive technology's focus is on %q", got)
	}
	var field, list platform.AccessNode
	for _, n := range uihook.AccessTree(tt).Nodes {
		switch {
		case n.Role == ui.RoleComboBox:
			field = n
		case n.Role == ui.RoleList && n.Label == "Commands":
			list = n
		}
	}
	if field.States&platform.AccessExpanded == 0 || field.AutoComplete != platform.AutoCompleteList || !slices.Contains(field.Controls, list.ID) {
		t.Errorf("the field reads as states %v, autocomplete %v, controls %v (list %d)", field.States, field.AutoComplete, field.Controls, list.ID)
	}
	tt.Type("zzzz")
	if got := focusLabel(); got != "Commands" {
		t.Errorf("with nothing matching, assistive technology's focus is on %q, not the field", got)
	}
}

// Tab keeps the focus in the field, as before 1.0: the list it controls
// is no stop of Tab.
func TestTabKeepsTheField(t *testing.T) {
	_, tt, _ := paletteTest(itemsOf(Item{ID: "open", Title: "Open File"}, Item{ID: "settings", Title: "Settings"}))
	click(t, tt, "Open palette")
	for i := range 3 {
		tt.Key(0, ui.KeyTab)
		if !tt.TextInputState().Active {
			t.Fatalf("Tab %d left the field", i+1)
		}
	}
}

// TestPressesKeepTheField: as before 1.0, the palette chooses its rows
// without taking the focus from its field: a press on a row or on the
// list's empty room leaves the field typing, and neither the list nor its
// rows are focusable to assistive technology.
func TestPressesKeepTheField(t *testing.T) {
	s, tt, picked := paletteTest(itemsOf(Item{ID: "open", Title: "Open File"}, Item{ID: "settings", Title: "Settings"}))
	click(t, tt, "Open palette")
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleList || a.Role == ui.RoleListItem) && a.Focusable {
			t.Errorf("%v %q is focusable", a.Role, a.Name)
		}
	}
	r, _ := tt.Find("Settings")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + 150})
	if !tt.TextInputState().Active {
		t.Fatal("a press on the list's empty room took the focus from the field")
	}
	tt.Type("set")
	if q := s.Query.Peek(); q != "set" {
		t.Errorf("typed after the press: query %q", q)
	}
	r, _ = tt.Find("Settings")
	tt.Press(ui.Point{X: r.X + 2, Y: r.Y + 2}, 0)
	if !tt.TextInputState().Active {
		t.Error("a press on a row took the focus from the field")
	}
	tt.Release(ui.Point{X: r.X + 2, Y: r.Y + 2})
	tt.Frame()
	if len(*picked) != 1 || (*picked)[0] != "settings" {
		t.Errorf("picked %v", *picked)
	}
}

// The rows are as tall as the theme's text needs, following a theme set
// while the palette is open, and the palette reads the theme tracked.
func TestRowsFollowTheTheme(t *testing.T) {
	s := NewState()
	items := itemsOf(Item{ID: "open", Title: "Open File"}, Item{ID: "save", Title: "Save"})
	var c *ui.Context
	tt := ui.NewTester(func() {
		c = ui.Current()
		Palette(s, items, func(string) {})
	}, 800, 600)
	s.Open.Set(true)
	tt.Frame()
	row := func() float32 {
		t.Helper()
		r, ok := tt.Find("Open File")
		r2, ok2 := tt.Find("Save")
		if !ok || !ok2 {
			t.Fatalf("rows not shown: %v", tt.Texts())
		}
		return r2.Y - r.Y
	}
	// The default text is 13 on macOS and 14 elsewhere.
	if got, want := row(), max(48, c.Theme().FontSize*1.5+28); got != want {
		t.Errorf("rows %v apart with the default theme's text of %v, want %v", got, c.Theme().FontSize, want)
	}
	th := *c.Theme()
	th.FontSize = 30
	c.SetTheme(&th)
	tt.Frame()
	if got, want := row(), float32(30*1.5+28); got != want {
		t.Errorf("rows %v apart with text of 30, want %v", got, want)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
