package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// comboFixture makes a ComboboxBase over fonts, whose options match what
// was typed, with a row read out when none does.
func comboFixture(text *Signal[string], chosen *[]string) (*Tester, **ComboboxParts) {
	fonts := []string{"Arial", "Courier", "Helvetica", "Times", "Comic Sans"}
	var cb *ComboboxParts
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			cb = ComboboxBase(text)
			cb.Input.Label("Font").Style(style.Width(160))
			cb.Popup(func(panel Element) {
				panel.Style(style.Padding(4)).Label("Fonts")
				matches := func() []string { return matching(fonts, cb.Filter()) }
				For(matches, func(s string) string { return s }, func(f string) {
					cb.Item(f).Label(f).Style(style.Padding(4), style.Checked(style.Background(style.Palette.Accent))).
						OnClick(func() { *chosen = append(*chosen, f) }).
						Children(func() { Text(f) })
				})
				cb.Empty(func() { Text("No fonts match") })
			})
			Button("Elsewhere")
		})
	}, 400, 400)
	return tt, &cb
}

// TestComboboxBase checks the base's behavior: what is typed shows the
// options, the input keeps the focus, the arrows highlight an option,
// which is Checked and assistive technology's focus, and Enter or a click
// chooses it, setting the text and running its OnClick.
func TestComboboxBase(t *testing.T) {
	text := NewSignal("")
	var chosen []string
	tt, cbp := comboFixture(text, &chosen)
	cb := *cbp
	tt.UseScreenReader()
	tt.Focus("Font")
	if tt.HasText("Arial") {
		t.Fatal("the options show before anything was typed")
	}
	tt.Type("co")
	if !tt.HasText("Courier") || !tt.HasText("Comic Sans") || tt.HasText("Arial") {
		t.Fatalf("typing co shows %q", tt.Texts())
	}
	if !cb.Filtering() {
		t.Error("typing is not Filtering")
	}
	wantFocus(t, tt, "Font")
	in, _ := accessNodeOf(tt, "Font")
	if in.Role != platform.RoleComboBox || in.States&platform.AccessExpanded == 0 {
		t.Errorf("the input reads as role %v, states %v", in.Role, in.States)
	}
	list, _ := accessNodeOf(tt, "Fonts")
	if !slices.Contains(in.Controls, list.ID) {
		t.Errorf("the input controls %v, not the options %d", in.Controls, list.ID)
	}
	// Typing highlights the first, for Enter to choose, which assistive
	// technology reads (as in 0.11).
	if v, ok := cb.Highlighted(); !ok || v != "Courier" || !tt.Checked("Courier") {
		t.Fatalf("typing highlighted %q", v)
	}
	courier, _ := accessNodeOf(tt, "Courier")
	if f := tt.Access().Focus; f != courier.ID {
		t.Errorf("assistive technology's focus is on %d, not the option highlighted %d", f, courier.ID)
	}
	if courier.States&platform.AccessSelected == 0 {
		t.Error("the option highlighted is not read as selected")
	}
	wantFocus(t, tt, "Font")
	// Down moves the highlight, running the bindings of the two options
	// alone.
	before := tt.Stats()
	tt.Key(0, KeyDown)
	tt.Frame()
	if d := tt.Stats().Bindings - before.Bindings; d > 4 {
		t.Errorf("moving the highlight ran %d bindings", d)
	}
	if v, _ := cb.Highlighted(); v != "Comic Sans" {
		t.Fatalf("Down highlighted %q", v)
	}
	tt.Key(0, KeyEnter)
	if text.Peek() != "Comic Sans" || !slices.Equal(chosen, []string{"Comic Sans"}) || tt.HasText("Courier") {
		t.Fatalf("Enter chose %q, ran %q, texts %q", text.Peek(), chosen, tt.Texts())
	}
	wantFocus(t, tt, "Font")
	if in, _ := accessNodeOf(tt, "Font"); in.States&platform.AccessExpanded != 0 {
		t.Error("the input reads as expanded with the options closed")
	}
	// Down shows them all, not filtered.
	tt.Key(0, KeyDown)
	if !tt.HasText("Arial") || cb.Filtering() {
		t.Fatalf("Down shows %q", tt.Texts())
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Arial") {
		t.Fatal("Escape left the options")
	}
	// A click on an option chooses it, and the input keeps the focus.
	tt.Key(Cmd, KeyA)
	tt.Type("t")
	if err := tt.Click("Times"); err != nil {
		t.Fatal(err)
	}
	if text.Peek() != "Times" || chosen[len(chosen)-1] != "Times" {
		t.Errorf("the click chose %q", text.Peek())
	}
	wantFocus(t, tt, "Font")
	// Nothing matching shows the row saying so, read out.
	tt.Announcements()
	tt.Key(Cmd, KeyA)
	tt.Type("zz")
	tt.Frame()
	if !tt.HasText("No fonts match") {
		t.Fatalf("typing zz shows %q", tt.Texts())
	}
	if got := tt.Announcements(); !slices.Contains(got, "No fonts match") {
		t.Errorf("announced %q", got)
	}
	// Leaving the input closes the options.
	tt.ClickAt(Point{390, 390}) // Elsewhere: the options cover its button
	if tt.HasText("No fonts match") || cb.Open() {
		t.Error("the options stay as the input loses the focus")
	}
}

// TestComboboxHighlightFollowsTyping checks that typing highlights the
// first match again, the arrows having moved the highlight, and that a
// Combobox highlights its choice as a click shows them all.
func TestComboboxHighlightFollowsTyping(t *testing.T) {
	text := NewSignal("")
	var chosen []string
	tt, cbp := comboFixture(text, &chosen)
	cb := *cbp
	tt.Focus("Font")
	tt.Type("c")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if v, _ := cb.Highlighted(); v != "Helvetica" {
		t.Fatalf("highlighted %q", v)
	}
	// Typing on highlights the first match again, Helvetica no longer
	// matching.
	tt.Type("o")
	tt.Type("u")
	if v, _ := cb.Highlighted(); v != "Courier" {
		t.Errorf("%q is highlighted with cou typed", v)
	}

	font := NewSignal("Times")
	fonts := []string{"Arial", "Courier", "Helvetica", "Times"}
	tt = NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			Combobox(font, fonts).Label("Font")
		})
	}, 400, 400)
	tt.UseScreenReader()
	tt.Click("Font")
	times, _ := accessNodeOf(tt, "Times")
	if !tt.HasText("Arial") || tt.Access().Focus != times.ID {
		t.Fatalf("a click shows %q, assistive technology on %d, not the choice", tt.Texts(), tt.Access().Focus)
	}
	// The click selected the text: typing replaces it.
	tt.Type("he")
	if v := tt.e.ext[tt.find("Font")].widget.(*textEdit).value.Peek(); v != "he" {
		t.Errorf("typing after the click left %q", v)
	}
	hel, _ := accessNodeOf(tt, "Helvetica")
	if tt.Access().Focus != hel.ID {
		t.Errorf("typing does not highlight the first match")
	}
	tt.Key(0, KeyEnter)
	if font.Peek() != "Helvetica" {
		t.Errorf("Enter chose %q", font.Peek())
	}
}

// TestAutocompleteActiveDescendant checks that Autocomplete's input
// tells assistive technology the suggestion the arrows are on.
func TestAutocompleteActiveDescendant(t *testing.T) {
	city := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			Autocomplete(city, []string{"Paris", "Prague", "Porto"}).Label("City")
		})
	}, 400, 400)
	tt.UseScreenReader()
	tt.Focus("City")
	tt.Type("p")
	tt.Key(0, KeyDown)
	in, _ := accessNodeOf(tt, "City")
	if in.States&platform.AccessExpanded == 0 || in.AutoComplete != platform.AutoCompleteList {
		t.Errorf("the input reads as states %v, autocomplete %v", in.States, in.AutoComplete)
	}
	paris, _ := accessNodeOf(tt, "Paris")
	if tt.Access().Focus != paris.ID {
		t.Errorf("assistive technology is on %d, not Paris", tt.Access().Focus)
	}
	tt.Key(0, KeyEnter)
	if city.Peek() != "Paris" || tt.HasText("Prague") {
		t.Errorf("chose %q, texts %q", city.Peek(), tt.Texts())
	}
}
