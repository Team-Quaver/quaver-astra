package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// OnChange runs as the user changes what a widget edits, and not as the
// app sets the signal itself, as pre-1.0's Element.OnChange.
func TestOnChangeUserEditsOnly(t *testing.T) {
	checked := NewSignal(false)
	text := NewSignal("")
	level := NewSignal(0.0)
	var checks, edits, moves int
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Padding(8)).Children(func() {
			Checkbox(checked, "Agree").OnChange(func() { checks++ })
			TextInput(text).Label("Name").OnChange(func() { edits++ })
			Slider(level, 0, 1).Label("Level").Style(style.Width(200)).OnChange(func() { moves++ })
		})
	}, 300, 200)
	if err := tt.Click("Agree"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("a")
	tt.Type("b")
	if err := tt.Focus("Level"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	if !checked.Peek() || text.Peek() != "ab" || level.Peek() == 0 {
		t.Fatalf("the user's edits: checked %v, text %q, level %v", checked.Peek(), text.Peek(), level.Peek())
	}
	if checks != 1 || edits != 2 || moves != 1 {
		t.Fatalf("OnChange after the user's edits: check box %d, text %d, slider %d; want 1, 2, 1", checks, edits, moves)
	}
	// The app's own writes run none.
	handle(func() {
		checked.Set(false)
		text.Set("app")
		level.Set(0.5)
	})
	tt.Frame()
	if checks != 1 || edits != 2 || moves != 1 {
		t.Fatalf("OnChange after the app's writes: check box %d, text %d, slider %d; want 1, 2, 1", checks, edits, moves)
	}
	// A key that changes nothing, at the end, runs none either.
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyEnd)
	if moves != 2 {
		t.Fatalf("End twice: slider OnChange ran %d times, want 2", moves)
	}
}

// A choice in a Select, a Combobox, tabs and a segmented control runs
// their OnChange; typing a Combobox's filter does not, nor choosing what
// is chosen already.
func TestOnChangeChoices(t *testing.T) {
	plan := NewSignal("Free")
	font := NewSignal("Arial")
	tab := NewSignal(0)
	view := NewSignal(0)
	var plans, fonts, tabs, views int
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(16), style.Align(style.Start)).Children(func() {
			Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan").OnChange(func() { plans++ })
			Combobox(font, []string{"Arial", "Helvetica", "Times"}).Label("Font").OnChange(func() { fonts++ })
			Tabs(tab, "General", "Advanced").OnChange(func() { tabs++ })
			Segmented(view, "List", "Grid").Label("View").OnChange(func() { views++ })
		})
	}, 400, 400)
	tt.Click("Plan")
	tt.Click("Free") // the choice already
	tt.Click("Plan")
	tt.Click("Team")
	if plan.Peek() != "Team" || plans != 1 {
		t.Fatalf("Select: plan %q, OnChange %d; want Team, 1", plan.Peek(), plans)
	}
	if err := tt.Focus("Font"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Cmd, KeyA)
	tt.Type("Hel")
	if fonts != 0 {
		t.Fatalf("typing in a Combobox ran its OnChange %d times", fonts)
	}
	tt.Key(0, KeyEnter)
	if font.Peek() != "Helvetica" || fonts != 1 {
		t.Fatalf("Combobox: font %q, OnChange %d; want Helvetica, 1", font.Peek(), fonts)
	}
	tt.Click("Advanced")
	tt.Click("Advanced")
	tt.Click("Grid")
	if tab.Peek() != 1 || tabs != 1 || view.Peek() != 1 || views != 1 {
		t.Fatalf("tabs %d (OnChange %d), segmented %d (OnChange %d); want 1 each", tab.Peek(), tabs, view.Peek(), views)
	}
	// The app's writes run none.
	handle(func() {
		plan.Set("Pro")
		font.Set("Times")
		tab.Set(0)
		view.Set(0)
	})
	tt.Frame()
	if plans != 1 || fonts != 1 || tabs != 1 || views != 1 {
		t.Fatalf("the app's writes ran OnChange: %d %d %d %d", plans, fonts, tabs, views)
	}
}

// Choosing rows of a List or a Table, by the pointer or the keys, runs
// the collection's OnChange, as sorting a Table by a header; the app
// choosing does not.
func TestOnChangeCollections(t *testing.T) {
	items := []int{0, 1, 2, 3}
	chosen := NewSignal(-1)
	many := NewSet[int]()
	order := NewSignal(SortOrder{})
	var lists, tables int
	tt := NewTester(func() {
		Row().Style(style.Gap(8)).Children(func() {
			List(items, self, func(i int, _ ListRow) { Textf("Item %d", i) }).
				Select(chosen).Label("Items").Style(style.Width(150), style.Height(200)).
				OnChange(func() { lists++ })
			Table(items, self, []TableColumn{{ID: "name", Title: "Name", Sortable: true}}, func(i int, _ int) { Textf("Row %d", i) }).
				SelectMany(many).Sort(order).Label("Rows").Style(style.Width(200), style.Height(200)).
				OnChange(func() { tables++ })
		})
	}, 400, 300)
	tt.Click("Item 1")
	tt.Click("Item 1")
	tt.Key(0, KeyDown)
	if chosen.Peek() != 2 || lists != 2 {
		t.Fatalf("List: chosen %d, OnChange %d; want 2, 2", chosen.Peek(), lists)
	}
	tt.Click("Row 0")
	clickWith(tt, "Row 2", Shift)
	if many.PeekLen() != 3 || tables != 2 {
		t.Fatalf("Table: %d rows chosen, OnChange %d; want 3, 2", many.PeekLen(), tables)
	}
	tt.Click("Name")
	if order.Peek().Column != "name" || tables != 3 {
		t.Fatalf("Table sorted by %q, OnChange %d; want name, 3", order.Peek().Column, tables)
	}
	handle(func() {
		chosen.Set(0)
		many.Clear()
	})
	tt.Frame()
	if lists != 2 || tables != 3 {
		t.Fatalf("the app's choice ran OnChange: list %d, table %d", lists, tables)
	}
}

// SetChanged runs the OnChange of a widget of the app's own, and of two
// OnChange both run, the first given first.
func TestSetChanged(t *testing.T) {
	angle := NewSignal(0)
	var ran []string
	tt := NewTester(func() {
		var knob Element
		knob = Box().Label("Knob").Style(style.Width(40), style.Height(40)).Focusable().
			OnKey(func(k KeyEvent) bool {
				if k.Key != KeyRight {
					return false
				}
				angle.Set(angle.Peek() + 15)
				knob.SetChanged()
				return true
			}).
			OnChange(func() { ran = append(ran, "first") }).
			OnChange(func() { ran = append(ran, "second") })
	}, 100, 100)
	if err := tt.Focus("Knob"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	if angle.Peek() != 15 || len(ran) != 2 || ran[0] != "first" || ran[1] != "second" {
		t.Fatalf("angle %d, OnChange ran %q", angle.Peek(), ran)
	}
}

// Each option the user adds to a MultiSelect or takes out runs its
// OnChange; the app setting the values does not.
func TestOnChangeMultiSelect(t *testing.T) {
	tags := newStrings("Bug")
	var changes int
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			MultiSelect(tags, []string{"Bug", "Docs", "Feature"}).Label("Tags").OnChange(func() { changes++ })
		})
	}, 400, 400)
	tt.Click("Tags")
	tt.Click("Feature")
	tt.Click("Bug")
	if got := tags.Peek(); len(got) != 1 || got[0] != "Feature" || changes != 2 {
		t.Fatalf("tags %q, OnChange %d; want [Feature], 2", got, changes)
	}
	tags.Set([]string{"Docs"})
	tt.Frame()
	if changes != 2 {
		t.Fatalf("the app setting the values ran OnChange: %d", changes)
	}
}

// Undoing and redoing in TextInput and TextArea runs OnChange (as their
// docs promise, matching TextAreaBuffer), after the restored caret is in
// place; Combobox's filter text and no-op undos do not run OnChange.
func TestOnChangeTextUndoRedo(t *testing.T) {
	t.Run("TextInput undo and redo run OnChange with restored caret", func(t *testing.T) {
		val := NewSignal("")
		var in *TextInputElement
		var seen []string
		var carets []int
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("Name").AutoFocus().OnChange(func() {
				seen = append(seen, val.Peek())
				carets = append(carets, in.ed.caret)
			})
		}, 300, 100)
		defer tt.Close()

		tt.Type("hi")
		if val.Peek() != "hi" || len(seen) != 1 || seen[0] != "hi" {
			t.Fatalf("after type: val=%q seen=%q", val.Peek(), seen)
		}
		// Undo via keyboard.
		tt.Key(Cmd, KeyZ)
		if val.Peek() != "" || len(seen) != 2 || seen[1] != "" {
			t.Fatalf("after Cmd+Z: val=%q seen=%q, want OnChange with empty string", val.Peek(), seen)
		}
		if carets[1] != 0 {
			t.Fatalf("caret observed inside OnChange on undo = %d, want 0", carets[1])
		}
		// Redo via keyboard.
		tt.Key(Cmd|Shift, KeyZ)
		if val.Peek() != "hi" || len(seen) != 3 || seen[2] != "hi" {
			t.Fatalf("after Cmd+Shift+Z: val=%q seen=%q, want OnChange with %q", val.Peek(), seen, "hi")
		}
		if carets[2] != 2 {
			t.Fatalf("caret observed inside OnChange on redo = %d, want 2", carets[2])
		}
		// Undo and redo via Edit menu commands.
		in.ed.Command("undo", true)
		if val.Peek() != "" || len(seen) != 4 || seen[3] != "" {
			t.Fatalf("after Command(undo): val=%q seen=%q", val.Peek(), seen)
		}
		in.ed.Command("redo", true)
		if val.Peek() != "hi" || len(seen) != 5 || seen[4] != "hi" {
			t.Fatalf("after Command(redo): val=%q seen=%q", val.Peek(), seen)
		}
	})

	t.Run("TextArea signal and TextAreaBuffer both run OnChange on undo and redo", func(t *testing.T) {
		sig := NewSignal("")
		buf := NewTextBuffer("")
		var sigChanges, bufChanges []string
		tt := NewTester(func() {
			Column().Children(func() {
				TextArea(sig).Label("Sig").OnChange(func() { sigChanges = append(sigChanges, sig.Peek()) })
				TextAreaBuffer(buf).Label("Buf").OnChange(func() { bufChanges = append(bufChanges, buf.String()) })
			})
		}, 300, 240)
		defer tt.Close()

		if err := tt.Focus("Sig"); err != nil {
			t.Fatal(err)
		}
		tt.Type("hello")
		tt.Key(Cmd, KeyZ)
		tt.Key(Cmd|Shift, KeyZ)
		if len(sigChanges) != 3 || sigChanges[0] != "hello" || sigChanges[1] != "" || sigChanges[2] != "hello" {
			t.Fatalf("TextArea(sig) OnChange = %q, want [hello \"\" hello]", sigChanges)
		}

		if err := tt.Focus("Buf"); err != nil {
			t.Fatal(err)
		}
		tt.Type("hello")
		tt.Key(Cmd, KeyZ)
		tt.Key(Cmd|Shift, KeyZ)
		if len(bufChanges) != 3 || bufChanges[0] != "hello" || bufChanges[1] != "" || bufChanges[2] != "hello" {
			t.Fatalf("TextAreaBuffer OnChange = %q, want [hello \"\" hello]", bufChanges)
		}
	})

	t.Run("Combobox filter undo does not fire OnChange", func(t *testing.T) {
		font := NewSignal("Arial")
		changes := 0
		tt := NewTester(func() {
			Combobox(font, []string{"Arial", "Helvetica"}).Label("Font").OnChange(func() { changes++ })
		}, 300, 200)
		defer tt.Close()

		if err := tt.Focus("Font"); err != nil {
			t.Fatal(err)
		}
		tt.Key(Cmd, KeyA)
		tt.Type("Hel")
		tt.Key(Cmd, KeyZ)
		tt.Key(Cmd|Shift, KeyZ)
		if changes != 0 {
			t.Fatalf("Combobox filter undo/redo ran OnChange %d times, want 0", changes)
		}
	})

	t.Run("no-op undo when app already restored same text does not fire OnChange", func(t *testing.T) {
		val := NewSignal("")
		changes := 0
		tt := NewTester(func() {
			TextInput(val).Label("Name").AutoFocus().OnChange(func() { changes++ })
		}, 300, 100)
		defer tt.Close()

		tt.Type("a")
		if changes != 1 {
			t.Fatalf("after type: changes=%d, want 1", changes)
		}
		handle(func() { val.Set("") })
		tt.Frame()
		tt.Key(Cmd, KeyZ)
		if val.Peek() != "" || changes != 1 {
			t.Fatalf("after no-op undo: val=%q changes=%d, want \"\", 1", val.Peek(), changes)
		}
	})

	t.Run("selection set inside OnChange on undo is preserved", func(t *testing.T) {
		val := NewSignal("seed")
		var in *TextInputElement
		tt := NewTester(func() {
			in = TextInput(val)
			in.Label("Name").AutoFocus().OnChange(func() {
				if val.Peek() == "seed" {
					in.ed.Command("selectAll", true)
				}
			})
		}, 300, 100)
		defer tt.Close()

		in.ed.caret, in.ed.anchor = 4, 4
		tt.Type("!")
		tt.Key(Cmd, KeyZ)
		if val.Peek() != "seed" {
			t.Fatalf("val = %q, want seed", val.Peek())
		}
		if in.ed.anchor != 0 || in.ed.caret != 4 {
			t.Fatalf("selection set in OnChange was overwritten: anchor=%d caret=%d, want 0..4", in.ed.anchor, in.ed.caret)
		}
	})
}
