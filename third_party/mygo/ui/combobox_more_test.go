package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

var someFonts = []string{"Arial", "Courier", "Helvetica", "Optima", "Times"}

// onF5 counts F5 pressed in an element.
func onF5(n *int) func(KeyEvent) bool {
	return func(k KeyEvent) bool {
		if k.Key == KeyF5 {
			*n++
			return true
		}
		return false
	}
}

// TestComboboxAndTokenFieldFocus: a Combobox and a TokenField take the
// focus with AutoFocus and Focus, typing going to their inputs, and the
// keys their element handles reach it.
func TestComboboxAndTokenFieldFocus(t *testing.T) {
	t.Run("Combobox", func(t *testing.T) {
		font := NewSignal("Arial")
		f5 := 0
		var field *TextInputElement
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Button("Other")
				field = Combobox(font, someFonts)
				field.Label("Font").Style(style.Width(200)).AutoFocus().OnKey(onF5(&f5))
			})
		}, 400, 400)
		tt.Key(Cmd, KeyA)
		tt.Type("ti")
		if !tt.HasText("Times") || tt.HasText("Courier") {
			t.Fatalf("typing after AutoFocus shows %q", tt.Texts())
		}
		tt.Key(0, KeyF5)
		if f5 != 1 {
			t.Fatalf("F5: %d", f5)
		}
		tt.Key(0, KeyEnter)
		if font.Peek() != "Times" {
			t.Fatalf("Enter chose %q", font.Peek())
		}
		tt.Click("Other")
		handle(func() { field.Focus() })
		tt.Frame()
		tt.Key(Cmd, KeyA)
		tt.Type("cour")
		tt.Key(0, KeyEnter)
		if font.Peek() != "Courier" {
			t.Fatalf("typing after Focus chose %q", font.Peek())
		}
	})
	t.Run("TokenField", func(t *testing.T) {
		tags := NewSignalFunc([]string{}, slices.Equal)
		f5 := 0
		var field *TokenFieldElement
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Button("Other")
				field = TokenField(tags, []string{}).Label("Tags")
				field.AutoFocus().Style(style.Width(360)).OnKey(onF5(&f5))
			})
		}, 500, 400)
		tt.Type("go")
		tt.Key(0, KeyEnter)
		if !slices.Equal(tags.Peek(), []string{"go"}) {
			t.Fatalf("typing after AutoFocus: %q", tags.Peek())
		}
		tt.Key(0, KeyF5)
		if f5 != 1 {
			t.Fatalf("F5: %d", f5)
		}
		tt.Click("Other")
		handle(func() { field.Focus() })
		tt.Frame()
		tt.Type("zig")
		tt.Key(0, KeyEnter)
		if !slices.Equal(tags.Peek(), []string{"go", "zig"}) {
			t.Fatalf("typing after Focus: %q", tags.Peek())
		}
	})
}

// TestComboboxAppChoosesWhileFocused: a choice the app makes while the
// field has the focus shows, unless the user is typing, whose text stays
// until the focus leaves.
func TestComboboxAppChoosesWhileFocused(t *testing.T) {
	font := NewSignal("Arial")
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Combobox(font, someFonts).Label("Font").Style(style.Width(200))
			Button("Away")
		})
	}, 400, 400)
	tt.UseScreenReader()
	value := func() string { n, _ := accessNodeOf(tt, "Font"); return n.Value }
	tt.Click("Font")
	tt.Key(0, KeyEscape)
	font.Set("Times")
	tt.Frame()
	if got := value(); got != "Times" {
		t.Errorf("the app chose Times while the field had the focus; it shows %q", got)
	}
	// Typing then replaces the new choice.
	tt.Key(Cmd, KeyA)
	tt.Type("Cou")
	font.Set("Optima")
	tt.Frame()
	if got := value(); got != "Cou" {
		t.Errorf("the app chose Optima while the user typed Cou; it shows %q", got)
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if got := value(); got != "Optima" {
		t.Errorf("after the focus left, it shows %q, want the choice Optima", got)
	}
}

// TestComboboxBaseNoMatches: nothing matching shows the Empty row, read
// out once; the keys then choose nothing, the focus staying in the
// input, which reads as expanded; a popup with no Empty hides with no
// options, the input not expanded.
func TestComboboxBaseNoMatches(t *testing.T) {
	text := NewSignal("")
	empty := NewSignal(true)
	var chosen []string
	tt := NewTester(func() {
		cb := ComboboxBase(text)
		cb.Input.Label("Font").Style(style.Width(200))
		cb.Popup(func(panel Element) {
			panel.Label("popup")
			For(func() []string { return matching(someFonts, cb.Filter()) }, func(s string) string { return s }, func(f string) {
				cb.Item(f).Label(f).OnClick(func() { chosen = append(chosen, f) }).Children(func() { Text(f) })
			})
			Show(empty, func() { cb.Empty(func() { Text("No matches found") }) })
		})
	}, 400, 400)
	tt.UseScreenReader()
	tt.Click("Font")
	tt.Announcements()
	tt.Type("zz")
	if !tt.HasText("No matches found") {
		t.Fatalf("no matches shows %q", tt.Texts())
	}
	if got := tt.Announcements(); !slices.Equal(got, []string{"No matches found"}) {
		t.Errorf("assistive technology was told %q", got)
	}
	tt.Type("z")
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("typing on with no matches tells %q again", got)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyUp)
	tt.Key(0, KeyEnter)
	if len(chosen) != 0 || text.Peek() != "zzz" {
		t.Errorf("the keys chose %q, text %q", chosen, text.Peek())
	}
	cb, _ := accessNodeOf(tt, "Font")
	if cb.Role != platform.RoleComboBox || cb.States&platform.AccessExpanded == 0 || tt.accessTree().Focus != cb.ID {
		t.Errorf("the combobox %+v, the focus on %d", cb, tt.accessTree().Focus)
	}
	if n, ok := accessNodeOf(tt, "popup"); !ok || n.Role != platform.RoleList {
		t.Errorf("the popup reads as %+v", n)
	}
	// Matching again, the options come back.
	tt.Key(Cmd, KeyA)
	tt.Type("ti")
	if tt.HasText("No matches found") || !tt.HasText("Times") {
		t.Fatalf("ti shows %q", tt.Texts())
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(chosen, []string{"Times"}) {
		t.Errorf("Enter chose %q, not Times", chosen)
	}
	// A popup holding nothing but options hides without them.
	empty.Set(false)
	tt.Key(Cmd, KeyA)
	tt.Type("zz")
	tt.Announcements()
	tt.Frame()
	if _, ok := tt.Find("popup"); ok {
		t.Error("a popup with nothing to show shows")
	}
	if cb, _ := accessNodeOf(tt, "Font"); cb.States&platform.AccessExpanded != 0 {
		t.Errorf("the combobox of a hidden popup: %+v", cb)
	}
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("a hidden popup tells %q", got)
	}
}

// TestComboboxChosenRebuildsDependentUI: choosing an option, by the
// pointer or the keys, shows in what depends on it at once, once.
func TestComboboxChosenRebuildsDependentUI(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		t.Run(fmt.Sprint("keyboard ", keyboard), func(t *testing.T) {
			text, picked := NewSignal(""), NewSignal("none")
			choices := 0
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(func() {
					Text(func() string { return "Picked: " + picked.Get() })
					cb := ComboboxBase(text)
					cb.Input.Label("Combo").Style(style.Width(180))
					cb.Popup(func(panel Element) {
						for _, v := range []string{"Alpha", "Beta"} {
							cb.Item(v).Label(v).OnClick(func() { picked.Set(v); choices++ }).Children(func() { Text(v) })
						}
					})
				})
			}, 300, 300)
			tt.Click("Combo")
			if keyboard {
				tt.Key(0, KeyDown)
				tt.Key(0, KeyDown)
				tt.Key(0, KeyEnter)
			} else if err := tt.Click("Beta"); err != nil {
				t.Fatal(err)
			}
			if picked.Peek() != "Beta" || choices != 1 || !tt.HasText("Picked: Beta") {
				t.Fatalf("picked %q, choices %d, texts %q", picked.Peek(), choices, tt.Texts())
			}
			tt.Frame()
			if choices != 1 {
				t.Fatal("another frame repeated the choice")
			}
		})
	}
}

// TestComboboxClickSelectsChoice: a click on the field shows every
// option and selects its text, typing filtering them; the chevron does
// the same; a second click while they show places the caret.
func TestComboboxClickSelectsChoice(t *testing.T) {
	font := NewSignal("Arial")
	changes := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Combobox(font, someFonts).Label("Font").Style(style.Width(200))
		})
		Watch(font.Get, func(_, prev string) {
			if prev != "" { // not the first run, on Arial
				changes++
			}
		})
	}, 400, 400)
	tt.Click("Font")
	if !tt.HasText("Helvetica") {
		t.Fatalf("a click shows %q", tt.Texts())
	}
	tt.Type("ti")
	if !tt.HasText("Times") || !tt.HasText("Helvetica") || !tt.HasText("Optima") || tt.HasText("Courier") {
		t.Fatalf("typing after a click filters %q", tt.Texts())
	}
	tt.Key(0, KeyEnter)
	if font.Peek() != "Times" || changes != 1 {
		t.Fatalf("Enter chose %q (%d changes)", font.Peek(), changes)
	}
	// The chevron, at the field's end, opens them the same way.
	r := box(t, tt, "Font")
	tt.ClickAt(Point{r.X + r.W - 12, r.Y + r.H/2})
	if !tt.HasText("Courier") {
		t.Fatalf("the chevron shows %q", tt.Texts())
	}
	tt.Type("co")
	if tt.HasText("Optima") || !tt.HasText("Courier") {
		t.Fatalf("typing after the chevron filters %q", tt.Texts())
	}
	tt.Key(0, KeyEnter)
	if font.Peek() != "Courier" || changes != 2 {
		t.Fatalf("Enter chose %q (%d changes)", font.Peek(), changes)
	}
	// A click while they show places the caret: typing appends.
	tt.Key(0, KeyTab)
	tt.Click("Font")
	tt.Advance(time.Second)
	tt.ClickAt(Point{r.X + r.W/2 + 20, r.Y + r.H/2})
	tt.Type("x")
	tt.UseScreenReader()
	if n, _ := accessNodeOf(tt, "Font"); n.Value == "x" {
		t.Errorf("a second click left the choice selected: %q", n.Value)
	}
}

// A read-only combobox keeps its choice: neither a click nor the keys show
// its options, and one that was open as it became read-only chooses none.
// What the app selects still shows in it.
func TestComboboxReadOnly(t *testing.T) {
	font := NewSignal("Paris")
	readOnly := NewSignal(true)
	tt := NewTester(func() {
		Combobox(font, []string{"Berlin", "Bern", "Paris"}).ReadOnly(readOnly).Label("City").Style(style.Width(200))
	}, 400, 400)
	ed := editOf(t, tt, "City")
	holds := func(want, what string) {
		t.Helper()
		if got := ed.doc.String(); font.Peek() != want || got != want {
			t.Errorf("%s: the choice is %q and the field shows %q, want %q", what, font.Peek(), got, want)
		}
	}
	tt.Click("City")
	if tt.HasText("Berlin") {
		t.Error("a click shows the options")
		tt.Click("Berlin")
	}
	holds("Paris", "a click")
	tt.Key(0, KeyEscape)
	for _, k := range []Key{KeyDown, KeyUp} {
		tt.Key(0, k)
		if tt.HasText("Berlin") {
			t.Errorf("%v shows the options", k)
		}
		tt.Key(0, KeyEscape)
	}
	font.Set("Bern")
	tt.Frame()
	holds("Bern", "the app's choice")

	readOnly.Set(false)
	tt.Click("City")
	if !tt.HasText("Berlin") {
		t.Fatal("editable again, a click shows no options")
	}
	readOnly.Set(true)
	tt.Frame()
	tt.Click("Berlin")
	holds("Bern", "an option clicked once read-only")
	readOnly.Set(false)
	tt.Click("City")
	tt.Click("Berlin")
	holds("Berlin", "editable again")
}

// A read-only autocomplete shows no suggestions, not even for a value the
// app sets while it has the focus.
func TestAutocompleteReadOnly(t *testing.T) {
	city := NewSignal("")
	tt := NewTester(func() {
		Autocomplete(city, []string{"Berlin", "Bern"}, AutocompleteOptions{OpenOnClick: true}).ReadOnly(true).Label("City").Style(style.Width(200))
	}, 400, 400)
	tt.Click("City")
	if tt.HasText("Berlin") {
		t.Error("a click shows the suggestions")
		tt.Key(0, KeyEscape)
	}
	city.Set("Ber")
	tt.Frame()
	if !tt.Focused("City") || tt.HasText("Berlin") {
		t.Errorf("the app's value: focused %v, showing %q", tt.Focused("City"), tt.Texts())
	}
}

// TestComboboxScrollsPastHighlight: options scrolled by the wheel scroll
// back to the one the keys move the highlight to. (The wheel moves the
// highlight with the option under the pointer, which the old test held
// still.)
func TestComboboxScrollsPastHighlight(t *testing.T) {
	var many []string
	for i := range 60 {
		many = append(many, fmt.Sprintf("Option %02d", i))
	}
	choice := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Combobox(choice, many).Label("Pick").Style(style.Width(200))
		})
	}, 400, 600)
	tt.Click("Pick")
	first := box(t, tt, "Option 00")
	p := first.Center()
	tt.MoveTo(p)
	for range 30 {
		tt.Scroll(p, 0, 120)
	}
	if r, ok := tt.Find("Option 59"); !ok || r.Y > first.Y+400 {
		t.Fatalf("scrolled to the end, the last option is at %v; the first showed at %v", r, first)
	}
	// The keys move the highlight from the option under the pointer
	// (which the wheel moved it to) back up, which comes into view.
	tt.UseScreenReader()
	tt.MoveTo(Point{390, 590})
	for range 45 {
		tt.Key(0, KeyUp)
	}
	var hi platform.AccessNode
	for _, n := range tt.accessTree().Nodes {
		if n.ID == tt.accessTree().Focus {
			hi = n
		}
	}
	panel := tt.e.n(tt.e.layers[len(tt.e.layers)-1].root)
	if hi.Role != platform.RoleListItem || hi.Label >= "Option 15" {
		t.Fatalf("Up 45 times highlights %+v", hi)
	}
	if r := box(t, tt, hi.Label); r.Y < panel.y-1 || r.Y+r.H > panel.y+panel.h+1 {
		t.Errorf("Up highlights %s out of view, at %v; the options show from %v to %v", hi.Label, r, panel.y, panel.y+panel.h)
	}
}

// TestFieldPlaceholder: the search fields and comboboxes read their
// placeholder to assistive technology, SearchField's "Search" by
// default.
func TestFieldPlaceholder(t *testing.T) {
	for _, tc := range []struct {
		name string
		role platform.AccessRole
		view func(placeholder string)
		def  string
	}{
		{"SearchField", platform.RoleTextField, func(p string) {
			f := SearchField(NewSignal(""))
			f.Label("Field")
			if p != "" {
				f.Placeholder(p)
			}
		}, "Search"},
		{"TokenField", platform.RoleComboBox, func(p string) {
			f := TokenField(NewSignalFunc([]string{}, slices.Equal), []string{"go"}).Label("Field")
			if p != "" {
				f.Placeholder(p)
			}
		}, ""},
		{"Combobox", platform.RoleComboBox, func(p string) {
			f := Combobox(NewSignal(""), someFonts)
			f.Label("Field")
			if p != "" {
				f.Placeholder(p)
			}
		}, ""},
		{"Autocomplete", platform.RoleComboBox, func(p string) {
			f := Autocomplete(NewSignal(""), []string{"Paris"})
			f.Label("Field")
			if p != "" {
				f.Placeholder(p)
			}
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, given := range []string{"", "Find a thing"} {
				want := given
				if want == "" {
					want = tc.def
				}
				tt := NewTester(func() { tc.view(given) }, 400, 300)
				tt.UseScreenReader()
				if n, _ := accessNodeOf(tt, "Field"); n.Role != tc.role || n.Placeholder != want {
					t.Errorf("the input reads as %v with the placeholder %q, want %v, %q", n.Role, n.Placeholder, tc.role, want)
				}
			}
		})
	}
}

// TestSearchFieldFocusAndShortcuts: a SearchField takes the focus with
// AutoFocus and Focus, its keys reach what it handles, and Enter submits.
func TestSearchFieldFocusAndShortcuts(t *testing.T) {
	query := NewSignal("")
	var ups, downs, submits int
	var q *TextInputElement
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Other")
			q = SearchField(query)
			q.Label("Search").Style(style.Width(240)).AutoFocus().OnKey(func(k KeyEvent) bool {
				switch k.Key {
				case KeyUp:
					ups++
				case KeyDown:
					downs++
				default:
					return false
				}
				return true
			})
			q.OnSubmit(func() { submits++ })
		})
	}, 400, 300)
	wantFocus(t, tt, "Search")
	tt.Type("inv")
	if query.Peek() != "inv" {
		t.Fatalf("typing after AutoFocus: %q", query.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyUp)
	if downs != 2 || ups != 1 {
		t.Fatalf("Down %d, Up %d", downs, ups)
	}
	tt.Key(0, KeyEnter)
	if submits != 1 {
		t.Fatalf("Enter: %d submitted", submits)
	}
	tt.Click("Other")
	if tt.Focused("Search") {
		t.Fatal("the field kept the focus after a click on Other")
	}
	handle(func() { q.Focus() })
	tt.Frame()
	wantFocus(t, tt, "Search")
	tt.Type("oice")
	if query.Peek() != "invoice" {
		t.Fatalf("typing after Focus: %q", query.Peek())
	}
	tt.Key(0, KeyDown)
	if downs != 3 {
		t.Fatalf("Down after Focus: %d", downs)
	}
}

// TestSelectBaseScrollsToHighlight: End in a select's scrolling options
// scrolls the last into view.
func TestSelectBaseScrollsToHighlight(t *testing.T) {
	var many []string
	for i := range 40 {
		many = append(many, fmt.Sprintf("Size %02d", i))
	}
	choice := NewSignal(many[0])
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sel := SelectBase(choice)
			sel.Trigger.Label("Size").Children(func() { Text(choice) })
			sel.Popup(func(panel Element) {
				ScrollView().Style(style.MaxHeight(120)).Children(func() {
					for _, s := range many {
						sel.Item(s).Label(s).Style(style.Height(20), style.NoShrink(true)).Children(func() { Text(s) })
					}
				})
			})
		})
	}, 400, 600)
	tt.Click("Size")
	top, ok := tt.Find("Size 01")
	if !ok {
		t.Fatalf("a click shows %q", tt.Texts())
	}
	tt.Key(0, KeyEnd)
	if r, _ := tt.Find("Size 39"); r.Y < top.Y-20 || r.Y+r.H > top.Y-20+120 {
		t.Errorf("End highlights Size 39 out of view, at %v; Size 01 showed at %v", r, top)
	}
}

// TestSelectBaseOpenCallerFlag: SelectBaseOpen's signal opens the options
// on the choice, the trigger reading as expanded; a choice and Escape
// clear it, the trigger sets it, and the caller closes them.
func TestSelectBaseOpenCallerFlag(t *testing.T) {
	size, open := NewSignal("M"), NewSignal(false)
	sizes := []string{"S", "M", "L", "XL"}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sel := SelectBaseOpen(size, open)
			sel.Trigger.Label("size").Style(style.Padding(4)).Children(func() { Text(func() string { return "Size: " + size.Get() }) })
			sel.Popup(func(panel Element) {
				for _, s := range sizes {
					sel.Item(s).Style(style.Padding(4)).Label("item " + s).Children(func() { Text(s) })
				}
			})
		})
	}, 300, 300)
	tt.UseScreenReader()
	expanded := func() bool {
		n, _ := accessNodeOf(tt, "size")
		return n.Role == platform.RolePopUpButton && n.States&platform.AccessExpanded != 0
	}
	open.Set(true)
	tt.Frame()
	if !tt.HasText("XL") || !tt.Focused("item M") || !expanded() {
		t.Fatalf("the caller's flag opens the popup %v, on M %v, expanded %v", tt.HasText("XL"), tt.Focused("item M"), expanded())
	}
	tt.Click("item L")
	if size.Peek() != "L" || open.Peek() || tt.HasText("XL") || expanded() {
		t.Errorf("a click chose %q, the flag %v, the popup open %v", size.Peek(), open.Peek(), tt.HasText("XL"))
	}
	tt.Click("size")
	if !open.Peek() || !tt.Focused("item L") {
		t.Errorf("a click on the trigger: the flag %v, on L %v", open.Peek(), tt.Focused("item L"))
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEscape)
	if open.Peek() || tt.HasText("XL") || size.Peek() != "L" {
		t.Errorf("Escape: the flag %v, the popup open %v, choosing %q", open.Peek(), tt.HasText("XL"), size.Peek())
	}
	open.Set(true)
	tt.Frame()
	if !tt.Focused("item L") {
		t.Error("opened again, the popup is not on the choice")
	}
	open.Set(false)
	tt.Frame()
	if tt.HasText("XL") || expanded() {
		t.Error("the caller's flag does not close the popup")
	}
}

// TestSelectBaseOpenShrinks: options leaving with an Exit shrink back
// into the trigger, taking no clicks on the way. (Before 1.0 the app
// kept them open while it animated them; an Exit does it now.)
func TestSelectBaseOpenShrinks(t *testing.T) {
	size := NewSignal("M")
	sizes := []string{"S", "M", "L", "XL"}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sel := SelectBase(size)
			sel.Trigger.Label("size").Style(style.Height(24), style.Padding(4)).Children(func() { Text(func() string { return "Size: " + size.Get() }) })
			sel.Popup(func(panel Element) {
				panel.Label("list").Style(
					Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
					style.Exit(style.Pose(style.Transform{ScaleY: 0.25, OriginY: style.Frac(0)})),
				)
				for _, s := range sizes {
					sel.Item(s).Style(style.Height(24), style.NoShrink(true)).Label("item " + s).Children(func() { Text(s) })
				}
			})
		})
	}, 300, 300)
	tt.Click("size")
	tt.Advance(time.Second)
	if h := box(t, tt, "list").H; h != 4*24 {
		t.Fatalf("open: the list is %v high", h)
	}
	tt.Click("item L")
	if size.Peek() != "L" {
		t.Fatalf("chose %q", size.Peek())
	}
	tt.Advance(100 * time.Millisecond)
	if len(tt.e.layers) == 0 || !tt.e.layers[0].ghost {
		t.Fatal("the list went at once")
	}
	if s := tt.e.paintStyle(tt.e.layers[0].root).Pose.ScaleY; s <= 0.25 || s >= 1 {
		t.Errorf("halfway: the list leaving is scaled by %v", s)
	}
	// Shrinking, it takes no clicks.
	tt.ClickAt(Point{20, 24 + 4 + 12})
	if size.Peek() != "L" {
		t.Errorf("a click on the shrinking list chose %q", size.Peek())
	}
	tt.Advance(time.Second)
	if len(tt.e.layers) != 0 {
		t.Errorf("shrunk: %d layers stay", len(tt.e.layers))
	}
}

// TestSelectBaseSetOpen: an app opening a select's options from the
// trigger's keys has them on the choice; Enter chooses, Down opens them
// again on it, and Tab moves on, closing them and choosing nothing.
// SelectParts.Highlight and SetOpen went (docs/ui/migration.md): the app
// opens them with SelectBaseOpen's signal.
func TestSelectBaseSetOpen(t *testing.T) {
	size, open := NewSignal("M"), NewSignal(false)
	sizes := []string{"S", "M", "L", "XL"}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			sel := SelectBaseOpen(size, open)
			sel.Trigger.Label("size").Style(style.Padding(4)).Children(func() { Text(func() string { return "Size: " + size.Get() }) }).
				OnKey(func(k KeyEvent) bool {
					if k.Key == KeyL && !open.Peek() {
						open.Set(true)
						return true
					}
					return false
				})
			sel.Popup(func(panel Element) {
				for _, s := range sizes {
					sel.Item(s).Style(style.Padding(4)).Label("item " + s).Children(func() { Text(s) })
				}
			})
			Button("after")
		})
	}, 300, 300)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyL)
	if !tt.HasText("XL") || !tt.Focused("item M") || size.Peek() != "M" {
		t.Fatalf("L opens the popup %v, on M %v, choosing %q", tt.HasText("XL"), tt.Focused("item M"), size.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if size.Peek() != "L" || tt.HasText("XL") {
		t.Errorf("Enter chose %q, the popup open %v", size.Peek(), tt.HasText("XL"))
	}
	tt.Key(0, KeyDown)
	if !tt.HasText("XL") || !tt.Focused("item L") {
		t.Fatalf("Down opens the popup %v, on L %v", tt.HasText("XL"), tt.Focused("item L"))
	}
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "item XL")
	tt.Key(0, KeyTab)
	if tt.HasText("XL") || size.Peek() != "L" {
		t.Errorf("Tab leaves the popup open %v, choosing %q", tt.HasText("XL"), size.Peek())
	}
	if tt.Focused("size") {
		t.Error("Tab left the focus on the trigger")
	}
}

// TestComboboxWithoutOptionsEscape checks that Escape goes on to a dialog
// around a combobox whose options are open with none to show, closing the
// dialog, and stays with options that show (#3084).
func TestComboboxWithoutOptionsEscape(t *testing.T) {
	fonts := []string{"alpha", "beta"}
	for _, tc := range []struct {
		name string
		make func(text *Signal[string])
	}{
		{"autocomplete", func(text *Signal[string]) {
			Autocomplete(text, fonts).Label("Name")
		}},
		{"base without empty row", func(text *Signal[string]) {
			cb := ComboboxBase(text)
			cb.Input.Label("Name")
			cb.Popup(func(panel Element) {
				For(func() []string { return matching(fonts, cb.Filter()) }, func(s string) string { return s }, func(f string) {
					cb.Item(f).Label(f).Children(func() { Text(f) })
				})
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open, text := NewSignal(true), NewSignal("")
			tt := NewTester(func() {
				Dialog(open, func(panel Element) { tc.make(text) })
			}, 500, 300)
			tt.Frame()
			tt.Focus("Name")
			tt.Type("a")
			tt.Frame()
			if !tt.HasText("alpha") {
				t.Fatalf("typing a shows %q", tt.Texts())
			}
			tt.Key(0, KeyEscape)
			tt.Frame()
			if !open.Get() || tt.HasText("alpha") {
				t.Fatalf("Escape over options shown: dialog open %v, texts %q", open.Get(), tt.Texts())
			}
			tt.Type("zzz") // matches nothing: no options show
			tt.Frame()
			tt.Key(0, KeyEscape)
			tt.Frame()
			if open.Get() {
				t.Error("the dialog is still open after Escape")
			}
		})
	}
}

// TestComboboxBaseHighlightsFirstAsTyped: as in 0.11, typing in a
// ComboboxBase highlights its first option, for Enter to choose, also
// when the options are made without For and the popup first shows for
// the typing (#3047).
func TestComboboxBaseHighlightsFirstAsTyped(t *testing.T) {
	text := NewSignal("")
	var cb *ComboboxParts
	tt := NewTester(func() {
		cb = ComboboxBase(text)
		cb.Input.Label("Fruit")
		cb.Popup(func(panel Element) {
			for _, f := range []string{"apple", "apricot"} {
				cb.Item(f).Label(f).Children(func() { Text(f) })
			}
		})
	}, 400, 300)
	if err := tt.Focus("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Type("ap")
	if v, ok := cb.Highlighted(); !ok || v != "apple" || !tt.Checked("apple") {
		t.Fatalf("typing highlighted %q, %v", v, ok)
	}
	tt.Key(0, KeyEnter)
	if text.Peek() != "apple" || cb.Open() {
		t.Errorf("Enter left the text %q, the options open %v", text.Peek(), cb.Open())
	}
}
