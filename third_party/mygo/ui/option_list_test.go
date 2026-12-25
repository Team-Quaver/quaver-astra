package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func makeOptions(n int) []string {
	opts := make([]string, n)
	for i := range opts {
		opts[i] = fmt.Sprintf("Option %04d", i)
	}
	return opts
}

// TestSelectVirtualizesLongOptions verifies the #4355 / #3075 scenario:
// opening and reopening a 1,000-option (and 10,000-option) Select only
// mounts, shapes, and exposes in accessibility the rows in view + overscan,
// keeping cost O(visible) rather than O(N).
func TestSelectVirtualizesLongOptions(t *testing.T) {
	measure := func(n int) (openMade, reopenMade, shaped, accessOptions int) {
		opts := makeOptions(n)
		chosen := NewSignal(opts[0])
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				Select(chosen, opts).Label("Pick")
			})
		}, 480, 320)
		tt.UseScreenReader()

		before := tt.Stats()
		if err := tt.Click("Pick"); err != nil {
			t.Fatal(err)
		}
		afterOpen := tt.Stats()
		openMade = afterOpen.Made - before.Made
		shaped = afterOpen.Shaped - before.Shaped

		wantFocus(t, tt, opts[0])
		tree := tt.accessTree()
		for _, node := range tree.Nodes {
			if node.Role == platform.RoleListItem {
				accessOptions++
				if node.SetSize != n {
					t.Errorf("n=%d: option %q has SetSize=%d, want %d", n, node.Label, node.SetSize, n)
				}
			}
		}

		// Close and reopen: reopen must also be O(visible).
		tt.Key(0, KeyEscape)
		beforeReopen := tt.Stats()
		if err := tt.Click("Pick"); err != nil {
			t.Fatal(err)
		}
		afterReopen := tt.Stats()
		reopenMade = afterReopen.Made - beforeReopen.Made
		wantFocus(t, tt, opts[0])
		return
	}

	open1k, reopen1k, shaped1k, access1k := measure(1000)
	open10k, reopen10k, shaped10k, access10k := measure(10000)

	// Opening 1,000 or 10,000 options should mount only ~12-20 rows (< 100 nodes total).
	if open1k > 100 || reopen1k > 100 || shaped1k > 60 || access1k > 30 {
		t.Errorf("1,000 options not virtualized: openMade=%d reopenMade=%d shaped=%d accessOptions=%d",
			open1k, reopen1k, shaped1k, access1k)
	}
	if open10k != open1k || reopen10k != reopen1k || access10k != access1k {
		t.Errorf("cost scaled with option count: 1k=(%d,%d,%d,%d) 10k=(%d,%d,%d,%d)",
			open1k, reopen1k, shaped1k, access1k, open10k, reopen10k, shaped10k, access10k)
	}
}

// TestSelectVirtualNavigation checks opening on a middle or end choice,
// arrow/Home/End/PageUp/PageDown/type-ahead navigation, selection, and
// accessibility PosInSet/SetSize on a 1,000-option Select.
func TestSelectVirtualNavigation(t *testing.T) {
	opts := makeOptions(1000)
	chosen := NewSignal(opts[500])
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			Select(chosen, opts).Label("Pick")
		})
	}, 480, 320)
	tt.UseScreenReader()

	// Opening with option 500 chosen scrolls straight to it and focuses it.
	if err := tt.Click("Pick"); err != nil {
		t.Fatal(err)
	}
	wantFocus(t, tt, "Option 0500")
	if n, ok := accessNodeOf(tt, "Option 0500"); !ok || n.PosInSet != 501 || n.SetSize != 1000 || n.States&platform.AccessSelected == 0 {
		t.Errorf("Option 0500 access node = %+v (ok=%v)", n, ok)
	}
	if r, ok := tt.Find("Option 0500"); !ok || r.Y < 0 || r.Y+r.H > 320 {
		t.Errorf("Option 0500 out of view: %+v (ok=%v)", r, ok)
	}

	// End jumps to the last option and brings it into view.
	tt.Key(0, KeyEnd)
	wantFocus(t, tt, "Option 0999")
	if n, ok := accessNodeOf(tt, "Option 0999"); !ok || n.PosInSet != 1000 || n.SetSize != 1000 {
		t.Errorf("Option 0999 access node = %+v (ok=%v)", n, ok)
	}
	if r, ok := tt.Find("Option 0999"); !ok || r.Y < 0 || r.Y+r.H > 320 {
		t.Errorf("Option 0999 out of view after End: %+v (ok=%v)", r, ok)
	}

	// PageUp moves up by a page (not all the way to 0).
	tt.Key(0, KeyPageUp)
	if tt.Focused("Option 0999") || tt.Focused("Option 0000") {
		t.Errorf("PageUp from 999 did not move by a page")
	}

	// Home jumps back to the first option.
	tt.Key(0, KeyHome)
	wantFocus(t, tt, "Option 0000")

	// PageDown moves down by a page.
	tt.Key(0, KeyPageDown)
	if tt.Focused("Option 0000") || tt.Focused("Option 0999") {
		t.Errorf("PageDown from 0 did not move by a page")
	}

	// Up/Down step one at a time.
	tt.Key(0, KeyHome)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Option 0001")
	tt.Key(0, KeyUp)
	wantFocus(t, tt, "Option 0000")

	// Enter chooses and closes.
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyEnter)
	if chosen.Peek() != "Option 0999" {
		t.Errorf("after End+Enter: chosen=%q, want Option 0999", chosen.Peek())
	}
	wantFocus(t, tt, "Pick")

	// Opening with Up on trigger opens on the chosen option (999), and
	// Escape closes without changing it.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Option 0999")
	tt.Key(0, KeyEscape)
	wantFocus(t, tt, "Pick")
}

// TestSelectNamedVirtual checks localized names and type-ahead over off-screen
// options in a long SelectNamed.
func TestSelectNamedVirtual(t *testing.T) {
	ids := make([]string, 200)
	for i := range ids {
		ids[i] = fmt.Sprintf("id-%03d", i)
	}
	name := func(v string) string {
		if v == "id-150" {
			return "Zebra Target"
		}
		return "Alpha " + v
	}
	chosen := NewSignal("id-000")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			SelectNamed(chosen, ids, name).Label("Animal")
		})
	}, 480, 320)

	if err := tt.Click("Animal"); err != nil {
		t.Fatal(err)
	}
	wantFocus(t, tt, "Alpha id-000")
	// Type-ahead 'z' jumps directly to off-screen "Zebra Target" (index 150).
	tt.Key(0, KeyZ)
	wantFocus(t, tt, "Zebra Target")
	tt.Key(0, KeyEnter)
	if chosen.Peek() != "id-150" {
		t.Errorf("chosen=%q, want id-150", chosen.Peek())
	}
}

// TestMultiSelectVirtual checks a 200-option MultiSelect: virtualization,
// canonical ordering across unmounted options, reopening on first chosen,
// and empty open via pointer.
func TestMultiSelectVirtual(t *testing.T) {
	opts := makeOptions(200)
	chosen := newStrings()
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			MultiSelect(chosen, opts).Label("Tags").Placeholder("None")
		})
	}, 480, 320)

	before := tt.Stats()
	if err := tt.Click("Tags"); err != nil {
		t.Fatal(err)
	}
	if made := tt.Stats().Made - before.Made; made > 100 {
		t.Fatalf("MultiSelect made %d nodes for 200 options", made)
	}
	// Opened by pointer with nothing chosen: no option focused.
	if tt.Focused("Option 0000") {
		t.Errorf("empty MultiSelect clicked focused Option 0000")
	}

	// Pick option 199 via End+Space, then option 0 via Home+Space:
	// order must follow options (0000 before 0199) even though 0199 is unmounted.
	tt.Key(0, KeyEnd)
	wantFocus(t, tt, "Option 0199")
	tt.Key(0, KeySpace)
	tt.Key(0, KeyHome)
	wantFocus(t, tt, "Option 0000")
	tt.Key(0, KeySpace)
	if !slices.Equal(chosen.Peek(), []string{"Option 0000", "Option 0199"}) {
		t.Errorf("chosen=%v, want [Option 0000 Option 0199]", chosen.Peek())
	}

	// Close and reopen: opens on first chosen (Option 0000), and after
	// unchecking it and reopening, opens on Option 0199.
	tt.Key(0, KeySpace) // uncheck 0000 -> only 0199 left
	tt.Key(0, KeyEscape)
	if err := tt.Click("Tags"); err != nil {
		t.Fatal(err)
	}
	wantFocus(t, tt, "Option 0199")
}

// TestSelectBaseItems checks headless SelectParts.Items with a custom
// comparable type, RowHeight, ItemLabel, ItemDisabled, press-drag-release,
// duplicate values, dynamic options, and empty options.
func TestSelectBaseItems(t *testing.T) {
	type entry struct {
		id   int
		name string
	}
	all := make([]entry, 500)
	for i := range all {
		all[i] = entry{id: i, name: fmt.Sprintf("Item %03d", i)}
	}
	all[250].name = "Mango 250"
	opts := NewSignalFunc(all, nil)
	// Chosen is disabled (id=1), so opening should fall back to first enabled (id=0).
	chosen := NewSignal(all[1])
	isDisabled := func(e entry) bool { return e.id == 1 || e.id == 2 || e.id == 499 }

	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBase(chosen)
			sel.Trigger.Label("Entry").Style(style.Width(160), style.Height(28)).Children(func() {
				Text(func() string { return chosen.Get().name })
			})
			sel.Popup(func(panel Element) {
				panel.Label("Entries").Style(style.Padding(4), style.MaxHeight(200))
				sel.Items(opts, func(e entry, item Element) {
					item.Style(style.Height(28), style.Padding(0, 8), style.Focused(style.Background(style.Palette.Accent))).
						Children(func() { Text(e.name) })
				}).RowHeight(28).Overscan(2).
					ItemLabel(func(e entry) string { return e.name }).
					ItemDisabled(isDisabled)
			})
		})
	}, 480, 360)

	before := tt.Stats()
	if err := tt.Click("Entry"); err != nil {
		t.Fatal(err)
	}
	if made := tt.Stats().Made - before.Made; made > 60 {
		t.Fatalf("SelectBase.Items made %d nodes for 500 items", made)
	}
	// Chosen (1) is disabled -> focus falls back to first enabled (0).
	wantFocus(t, tt, "Item 000")

	// Down from 0 skips disabled 1 and 2, landing on 3.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Item 003")

	// End skips disabled 499, landing on 498.
	tt.Key(0, KeyEnd)
	wantFocus(t, tt, "Item 498")

	// Type-ahead 'm' jumps to off-screen "Mango 250".
	tt.Key(0, KeyM)
	wantFocus(t, tt, "Mango 250")
	tt.Key(0, KeyEnter)
	if chosen.Peek().id != 250 {
		t.Errorf("chosen=%+v, want id 250", chosen.Peek())
	}

	// Press-drag-release from trigger onto a visible option chooses it.
	chosen.Set(all[0])
	tt.Frame()
	trig, _ := tt.Find("Entry")
	tt.Press(trig.Center(), 0)
	opt3 := box(t, tt, "Item 003")
	tt.MoveTo(opt3.Center())
	tt.Release(opt3.Center())
	if chosen.Peek().id != 3 {
		t.Errorf("press-drag-release chose %+v, want id 3", chosen.Peek())
	}

	// Empty options list opens and handles keys without panicking.
	opts.Set(nil)
	if err := tt.Click("Entry"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyUp)
	tt.Key(0, KeyHome)
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyPageDown)
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEscape)
}

// TestSelectBaseItemsDuplicatesAndRTL checks duplicate option values and RTL layout.
func TestSelectBaseItemsDuplicatesAndRTL(t *testing.T) {
	chosen := NewSignal("X")
	dups := []string{"X", "Y", "X"}
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBase(chosen)
			sel.Trigger.Label("Dup").Style(style.Width(120), style.Height(28)).Children(func() { Text(chosen) })
			sel.Popup(func(panel Element) {
				panel.Style(style.Padding(4), style.MaxHeight(200))
				sel.Items(dups, func(v string, item Element) {
					item.Style(style.Height(24)).Children(func() { Text(v) })
				}).RowHeight(24)
			})
		})
	}, 400, 300)
	tt.SetDirection(RightToLeft)
	if err := tt.Click("Dup"); err != nil {
		t.Fatal(err)
	}
	if n := countTexts(tt.Texts(), "X"); n < 2 {
		t.Errorf("duplicate options did not all mount: %q", tt.Texts())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if chosen.Peek() != "Y" {
		t.Errorf("chosen=%q, want Y", chosen.Peek())
	}
}

// TestComboboxVirtualizesLongOptions verifies built-in Combobox and
// Autocomplete virtualize 1,000+ options, including filtering from few matches
// back to 1,000 matches across virtualOptionThreshold.
func TestComboboxVirtualizesLongOptions(t *testing.T) {
	opts := makeOptions(1000)

	t.Run("Combobox", func(t *testing.T) {
		chosen := NewSignal(opts[600])
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				Combobox(chosen, opts).Label("Pick").Style(style.Width(200))
			})
		}, 480, 400)
		tt.UseScreenReader()

		before := tt.Stats()
		if err := tt.Click("Pick"); err != nil {
			t.Fatal(err)
		}
		if made := tt.Stats().Made - before.Made; made > 100 {
			t.Fatalf("Combobox made %d nodes for 1,000 options", made)
		}
		// Current choice (0600) is highlighted and ActiveDescendant points to it.
		tree := tt.accessTree()
		var focused platform.AccessNode
		listItems := 0
		for _, n := range tree.Nodes {
			if n.Role == platform.RoleListItem {
				listItems++
			}
			if n.ID == tree.Focus {
				focused = n
			}
		}
		if listItems > 30 {
			t.Errorf("accessibility tree has %d list items, want <= 30", listItems)
		}
		if focused.Label != "Option 0600" || focused.PosInSet != 601 || focused.SetSize != 1000 {
			t.Errorf("active descendant = %+v, want Option 0600 (601/1000)", focused)
		}

		// Typing narrows options; "Option 099" matches Option 0990..Option 0999.
		tt.Type("Option 099")
		if !tt.HasText("Option 0999") {
			t.Fatalf("filtering for Option 099 did not show Option 0999: %q", tt.Texts())
		}
		tt.Key(0, KeyDown)
		tt.Key(0, KeyEnter)
		if chosen.Peek() != "Option 0991" {
			t.Errorf("chosen=%q, want Option 0991", chosen.Peek())
		}
	})

	t.Run("AutocompleteCrossesThreshold", func(t *testing.T) {
		val := NewSignal("")
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				Autocomplete(val, opts, AutocompleteOptions{OpenOnClick: true}).Label("Search").Style(style.Width(200))
			})
		}, 480, 400)

		// Start by typing a narrow query (10 matches <= 50, non-virtual).
		tt.Focus("Search")
		tt.Type("Option 099")
		if !tt.HasText("Option 0990") {
			t.Fatalf("narrow query texts: %q", tt.Texts())
		}
		// Clear query so matches jump from 10 to 1,000 (> threshold -> switches to virtual).
		before := tt.Stats()
		tt.Key(Cmd, KeyA)
		tt.Key(0, KeyBackspace)
		if made := tt.Stats().Made - before.Made; made > 100 {
			t.Fatalf("widening Autocomplete from 10 to 1,000 matches made %d nodes", made)
		}
		// Up from none highlights the last option (Option 0999).
		tt.Key(0, KeyUp)
		tt.Key(0, KeyEnter)
		if val.Peek() != "Option 0999" {
			t.Errorf("after Up+Enter on 1,000 options: val=%q, want Option 0999", val.Peek())
		}
	})
}

// TestComboboxBaseItems checks headless ComboboxParts.Items in both Popup
// and Inline modes: Empty, Suggest, ItemDisabled, Highlighted, 0 -> N -> 0
// transitions, and O(visible) mounting.
func TestComboboxBaseItems(t *testing.T) {
	opts := makeOptions(800)

	t.Run("Popup", func(t *testing.T) {
		query := NewSignal("")
		var cb *ComboboxParts
		var clicked []string
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				cb = ComboboxBase(query)
				cb.Input.Label("Filter").Style(style.Width(200))
				cb.Popup(func(panel Element) {
					panel.Label("Options").Style(style.Padding(4), style.MaxHeight(220))
					matches := func() []string {
						f := cb.Filter()
						if f == "" {
							return opts
						}
						return matching(opts, f)
					}
					cb.Items(matches, func(v string, item Element) {
						item.Style(style.Height(24), style.Padding(0, 8), style.Checked(style.Background(style.Palette.Accent))).
							OnClick(func() { clicked = append(clicked, v) }).
							Children(func() { Text(v) })
					}).RowHeight(24).ItemDisabled(func(v string) bool {
						return v == "Option 0000" || v == "Option 0799"
					})
					cb.Empty(func() { Text("Nothing matches") })
				})
			})
		}, 480, 400)
		tt.UseScreenReader()

		before := tt.Stats()
		tt.Focus("Filter")
		tt.Key(0, KeyDown)
		if made := tt.Stats().Made - before.Made; made > 80 {
			t.Fatalf("ComboboxBase.Items made %d nodes for 800 options", made)
		}
		// Option 0000 is disabled, so Down highlights Option 0001.
		if v, ok := cb.Highlighted(); !ok || v != "Option 0001" {
			t.Fatalf("Highlighted=%q (%v), want Option 0001", v, ok)
		}
		// No matches -> Empty shows.
		tt.Type("zzzz")
		if !tt.HasText("Nothing matches") {
			t.Fatalf("Empty did not show: %q", tt.Texts())
		}
		if _, ok := cb.Highlighted(); ok {
			t.Errorf("Highlighted still true with 0 matches")
		}
		// Clearing query restores 800 options and highlights first enabled (Option 0001).
		tt.Key(Cmd, KeyA)
		tt.Key(0, KeyBackspace)
		if tt.HasText("Nothing matches") {
			t.Errorf("Empty stayed after matches returned")
		}
		if v, ok := cb.Highlighted(); !ok || v != "Option 0001" {
			t.Fatalf("after clearing filter: Highlighted=%q (%v)", v, ok)
		}
		// Enter chooses Option 0001 and runs OnClick.
		tt.Key(0, KeyEnter)
		if query.Peek() != "Option 0001" || !slices.Equal(clicked, []string{"Option 0001"}) {
			t.Errorf("after Enter: query=%q clicked=%v", query.Peek(), clicked)
		}
	})

	t.Run("Inline", func(t *testing.T) {
		query := NewSignal("")
		var cb *ComboboxParts
		var chosen string
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
				cb = ComboboxBase(query)
				cb.Input.Label("Search").Style(style.Width(220))
				cb.Inline(func(panel Element) {
					panel.Label("Results").Style(style.Width(220), style.Height(180))
					matches := func() []string {
						f := cb.Filter()
						if f == "" {
							return opts
						}
						return matching(opts, f)
					}
					cb.Items(matches, func(v string, item Element) {
						item.Style(style.Height(24), style.Padding(0, 8)).
							OnClick(func() { chosen = v }).
							Children(func() { Text(v) })
					}).RowHeight(24)
					cb.Empty(func() { Text("No results") })
				})
			})
		}, 480, 400)

		if made := tt.Stats().Made; made > 100 {
			t.Fatalf("ComboboxBase.Inline with Items made %d nodes for 800 options", made)
		}
		if v, ok := cb.Highlighted(); !ok || v != "Option 0000" {
			t.Fatalf("Inline initial Highlighted=%q (%v)", v, ok)
		}
		tt.Focus("Search")
		tt.Type("042")
		if v, ok := cb.Highlighted(); !ok || !strings.Contains(v, "042") {
			t.Fatalf("Inline filtered Highlighted=%q (%v)", v, ok)
		}
		tt.Key(0, KeyEnter)
		if !strings.Contains(chosen, "042") || !cb.Open() {
			t.Errorf("Inline Enter: chosen=%q open=%v", chosen, cb.Open())
		}
	})

	t.Run("Suggest", func(t *testing.T) {
		query := NewSignal("")
		var cb *ComboboxParts
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				cb = ComboboxBase(query)
				cb.Input.Label("Query").Style(style.Width(220))
				cb.Popup(func(panel Element) {
					panel.Style(style.MaxHeight(200))
					matches := func() []string {
						switch cb.Filter() {
						case "", "st":
							return []string{"status:"}
						case "status:":
							return []string{"status:open", "status:closed"}
						}
						return nil
					}
					cb.Items(matches, func(v string, item Element) {
						if strings.HasSuffix(v, ":") {
							item.OnClick(cb.Suggest)
						}
						item.Style(style.Height(24)).Children(func() { Text(v) })
					}).RowHeight(24)
				})
			})
		}, 400, 300)

		tt.Focus("Query")
		tt.Type("st")
		tt.Key(0, KeyEnter)
		if query.Peek() != "status:" || !cb.Open() {
			t.Fatalf("Suggest after Enter: query=%q open=%v", query.Peek(), cb.Open())
		}
		if v, ok := cb.Highlighted(); !ok || v != "status:open" {
			t.Fatalf("after Suggest: Highlighted=%q (%v)", v, ok)
		}
		tt.Key(0, KeyDown)
		tt.Key(0, KeyEnter)
		if query.Peek() != "status:closed" || cb.Open() {
			t.Errorf("final choice: query=%q open=%v", query.Peek(), cb.Open())
		}
	})
}
