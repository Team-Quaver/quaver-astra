package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestSearchField(t *testing.T) {
	query := NewSignal("")
	dialog := NewSignal(true)
	submitted := 0
	tt := NewTester(func() {
		Dialog(dialog, func(Element) {
			SearchField(query).OnSubmit(func() { submitted++ }).Label("Search mail").Style(style.Width(240))
		})
	}, 500, 400)
	tt.Click("Search mail")
	tt.Type("invoice")
	tt.Key(0, KeyEnter)
	if query.Peek() != "invoice" || submitted != 1 {
		t.Fatalf("typed %q, %d submitted", query.Peek(), submitted)
	}
	before := tt.Stats()
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	if query.Peek() != "" || !tt.Focused("Search mail") {
		t.Fatalf("Clear left %q", query.Peek())
	}
	// Clearing takes the clear button out and lays out the field and what
	// holds it: nothing is made.
	if d := diff(tt.Stats(), before); d.Made != 0 || d.Measured > 3 || d.Shaped > 1 {
		t.Errorf("clearing: %+v", d)
	}
	if tt.HasText("Clear") {
		t.Error("the clear button shows in an empty field")
	}
	tt.Type("x")
	tt.Key(0, KeyEscape)
	if query.Peek() != "" || !dialog.Peek() {
		t.Fatalf("Escape with text: %q, dialog open %v", query.Peek(), dialog.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if query.Peek() != "x" {
		t.Errorf("undo after Escape: %q", query.Peek())
	}
	tt.Key(0, KeyEscape)
	n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Search mail")
	if n.States&platform.AccessSearch == 0 || n.Placeholder != "Search" {
		t.Errorf("the search field reads %+v", n)
	}
	tt.Key(0, KeyEscape)
	if dialog.Peek() {
		t.Error("Escape in an empty search field did not reach the dialog")
	}
}

// TestSearchFieldLook checks that a search field is as high as a text
// input, its text past the magnifying glass.
func TestSearchFieldLook(t *testing.T) {
	q, name := NewSignal("abc"), NewSignal("")
	var search, plain *TextInputElement
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			search = SearchField(q).Placeholder("Find")
			search.Label("Find")
			plain = TextInput(name)
			plain.Label("Name")
		})
	}, 400, 200)
	if s, p := search.Bounds(), plain.Bounds(); s.H != p.H {
		t.Errorf("a search field is %v high, a text input %v", s.H, p.H)
	}
	clear := box(t, tt, "Clear")
	if r := search.Bounds(); clear.X+clear.W > r.X+r.W || clear.X < r.X+r.W-30 || clear.Y < r.Y || clear.Y+clear.H > r.Y+r.H {
		t.Errorf("the clear button %+v in %+v", clear, r)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Find"); n.Placeholder != "Find" {
		t.Errorf("the placeholder %q", n.Placeholder)
	}
}

func TestAutocomplete(t *testing.T) {
	city := NewSignal("")
	submitted := 0
	cities := []string{"Paris", "Parma", "Lyon", "Comparis"}
	tt := NewTester(func() {
		Autocomplete(city, cities).OnSubmit(func() { submitted++ }).Label("City").Style(style.Width(200))
	}, 400, 400)
	tt.Click("City")
	if tt.HasText("Paris") {
		t.Fatal("suggestions before anything was typed")
	}
	tt.Type("par")
	if !tt.HasText("Paris") || !tt.HasText("Parma") || !tt.HasText("Comparis") || tt.HasText("Lyon") {
		t.Fatalf("par suggests %q", tt.Texts())
	}
	if texts := tt.Texts(); slices.Index(texts, "Comparis") < slices.Index(texts, "Parma") {
		t.Errorf("those starting with par are not first: %q", texts)
	}
	n := accessNode(t, tt.accessTree(), platform.RoleComboBox, "City")
	if n.AutoComplete != platform.AutoCompleteList || n.States&platform.AccessExpanded == 0 {
		t.Errorf("with suggestions, the field reads %+v", n)
	}
	// Enter on no suggestion is the input's submit, with what was typed.
	tt.Key(0, KeyEnter)
	if city.Peek() != "par" || submitted != 1 {
		t.Fatalf("Enter: %q, %d submitted", city.Peek(), submitted)
	}
	tt.Type("i")
	before := tt.Stats()
	tt.Key(0, KeyDown)
	if d := diff(tt.Stats(), before); d.Made != 0 || d.Measured != 0 || d.Shaped != 0 {
		t.Errorf("Down: %+v", d)
	}
	tt.Key(0, KeyEnter)
	if city.Peek() != "Paris" || tt.HasText("Comparis") || submitted != 1 {
		t.Errorf("Down, Enter took %q, %d submitted", city.Peek(), submitted)
	}
	// The caret is at the end of what was taken.
	tt.Type("!")
	if city.Peek() != "Paris!" {
		t.Errorf("typed after taking one: %q", city.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Type("ly")
	if err := tt.Click("Lyon"); err != nil {
		t.Fatal(err)
	}
	if city.Peek() != "Lyon" || !tt.Focused("City") {
		t.Errorf("a click took %q", city.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Type("c")
	tt.Key(0, KeyEscape)
	if tt.HasText("Comparis") || !tt.Focused("City") {
		t.Errorf("Escape left the suggestions, or the field")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// TestAutocompleteFollowsSuggestions checks that suggestions an app
// passes as a signal show as they change.
func TestAutocompleteFollowsSuggestions(t *testing.T) {
	word := NewSignal("")
	found := strings_(nil)
	tt := NewTester(func() { Autocomplete(word, found).Label("Word") }, 400, 400)
	tt.Click("Word")
	tt.Type("go")
	if tt.HasText("gopher") {
		t.Fatal("a suggestion before the app found any")
	}
	found.Set([]string{"gopher", "golang", "rust"})
	tt.Frame()
	if !tt.HasText("gopher") || !tt.HasText("golang") || tt.HasText("rust") {
		t.Fatalf("found shows %q", tt.Texts())
	}
}

// TestAutocompleteOpenOnClick checks an autocomplete that lists all its
// suggestions for a click, Down and an empty field, and still keeps what
// was typed (#3542).
func TestAutocompleteOpenOnClick(t *testing.T) {
	city := NewSignal("")
	other := NewSignal("")
	submitted := 0
	cities := strings_(nil)
	tt := NewTester(func() {
		Column().Children(func() {
			Autocomplete(city, cities, AutocompleteOptions{OpenOnClick: true}).OnSubmit(func() { submitted++ }).Label("City").Style(style.Width(200))
			TextInput(other).Label("Other")
		})
	}, 400, 400)
	field := func() platform.AccessNode { return accessNode(t, tt.accessTree(), platform.RoleComboBox, "City") }
	// Without suggestions it is a field alone, which shows them as they
	// come while it is open.
	tt.Click("City")
	if n := field(); n.States&platform.AccessExpanded != 0 {
		t.Errorf("without suggestions, the field reads %+v", n)
	}
	cities.Set([]string{"Paris", "Parma", "Lyon", "Comparis"})
	tt.Frame()
	for _, c := range cities.Peek() {
		if !tt.HasText(c) {
			t.Fatalf("a click shows %q", tt.Texts())
		}
	}
	if n := field(); n.States&platform.AccessExpanded == 0 {
		t.Errorf("listing all, the field reads %+v", n)
	}
	// None is highlighted: Enter is the submit.
	tt.Key(0, KeyEnter)
	if submitted != 1 || city.Peek() != "" {
		t.Errorf("Enter on none: %q, %d submitted", city.Peek(), submitted)
	}
	// Typing filters, and taking it out lists all again.
	tt.Type("par")
	if !tt.HasText("Paris") || !tt.HasText("Comparis") || tt.HasText("Lyon") {
		t.Fatalf("par suggests %q", tt.Texts())
	}
	for range 3 {
		tt.Key(0, KeyBackspace)
	}
	if !tt.HasText("Lyon") || !tt.HasText("Paris") {
		t.Fatalf("emptied, the field suggests %q", tt.Texts())
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Lyon") || !tt.Focused("City") {
		t.Fatal("Escape left the suggestions, or the field")
	}
	// Down lists all from the first.
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if city.Peek() != "Parma" {
		t.Errorf("Down, Down, Enter took %q", city.Peek())
	}
	// What was typed stays as the field loses the focus.
	tt.Key(Cmd, KeyA)
	tt.Type("Nice")
	tt.Click("Other")
	if city.Peek() != "Nice" || tt.HasText("Lyon") {
		t.Errorf("left, the field holds %q and shows %q", city.Peek(), tt.Texts())
	}
	// A click on a field holding text lists all, for another.
	tt.Click("City")
	if err := tt.Click("Lyon"); err != nil {
		t.Fatal(err)
	}
	if city.Peek() != "Lyon" || !tt.Focused("City") {
		t.Errorf("a click took %q", city.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestTokenField(t *testing.T) {
	tags := strings_([]string{"go"})
	langs := []string{"typescript", "python", "rust"}
	tt := NewTester(func() {
		TokenField(tags, langs).Label("Tags").Style(style.Width(360))
	}, 500, 400)
	tt.Click("Tags")
	tt.Type("zig,")
	tt.Type("lua")
	tt.Key(0, KeyEnter)
	if !slices.Equal(tags.Peek(), []string{"go", "zig", "lua"}) {
		t.Fatalf("typed tokens: %q", tags.Peek())
	}
	tt.Key(0, KeyBackspace)
	if !slices.Equal(tags.Peek(), []string{"go", "zig"}) {
		t.Fatalf("Backspace: %q", tags.Peek())
	}
	tt.Type("ty")
	if !tt.HasText("typescript") || tt.HasText("python") {
		t.Fatalf("ty suggests %q", tt.Texts())
	}
	tt.Key(0, KeyDown)
	before := tt.Stats()
	tt.Key(0, KeyEnter)
	if !slices.Equal(tags.Peek(), []string{"go", "zig", "typescript"}) || tt.HasText("python") {
		t.Fatalf("a suggestion: %q", tags.Peek())
	}
	// A token adds its chip alone.
	if d := diff(tt.Stats(), before); d.Shaped > 2 {
		t.Errorf("adding a token: %+v", d)
	}
	if err := tt.Click("Remove go"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tags.Peek(), []string{"zig", "typescript"}) {
		t.Errorf("Remove go left %q", tags.Peek())
	}
	if !tt.Focused("Tags") {
		t.Error("the input lost the focus")
	}
	// Suggestions leave out the tokens.
	tt.Type("t")
	if n := countOf(tt.Texts(), "typescript"); n != 1 {
		t.Errorf("a token is suggested: %q", tt.Texts())
	}
	tt.Key(0, KeyEscape)
	acc := tt.accessTree()
	if n := accessNode(t, acc, platform.RoleComboBox, "Tags"); n.AutoComplete != platform.AutoCompleteList {
		t.Errorf("the input reads %+v", n)
	}
	accessNode(t, acc, platform.RoleButton, "Remove zig")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// TestTokenFieldWithoutSuggestions: a field suggesting nothing is a text
// field to assistive technology, and a press beside its chips gives its
// input the focus.
func TestTokenFieldWithoutSuggestions(t *testing.T) {
	labels := strings_([]string{"bug"})
	var f *TokenFieldElement
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			f = TokenField(labels, []string(nil)).Label("Labels").Placeholder("Add a label")
			f.Style(style.Width(300))
		})
	}, 400, 200)
	n := accessNode(t, tt.accessTree(), platform.RoleTextField, "Labels")
	if n.AutoComplete != platform.AutoCompleteNone || n.Placeholder != "Add a label" {
		t.Errorf("the input reads %+v", n)
	}
	r := f.Bounds()
	tt.ClickAt(Point{r.X + r.W - 4, r.Y + r.H/2})
	if !tt.Focused("Labels") {
		t.Fatal("a press in the field left its input without the focus")
	}
	if tt.e.n(f.id).state&stateFocused == 0 {
		t.Error("the field does not show the focus of its input")
	}
	f.Focus()
	tt.Type("ui")
	tt.Key(0, KeyEnter)
	if !slices.Equal(labels.Peek(), []string{"bug", "ui"}) {
		t.Errorf("tokens %q", labels.Peek())
	}
	// Enter in the empty input adds nothing.
	tt.Key(0, KeyEnter)
	if len(labels.Peek()) != 2 {
		t.Errorf("Enter on nothing: %q", labels.Peek())
	}
}

// TestTokenFieldsBoxIsNoGroup: a token field's box, which a press beside
// its chips focuses the input through, is no node of its own to
// assistive technology, which would read it as a group with no name; the
// field's tip describes its input.
func TestTokenFieldsBoxIsNoGroup(t *testing.T) {
	for _, suggestions := range [][]string{nil, {"go"}} {
		var f *TokenFieldElement
		tt := NewTester(func() {
			f = TokenField(strings_([]string{"bug", "ui"}), suggestions).Label("Labels").Tooltip("One label, then Enter")
			f.Style(style.Width(300))
		}, 400, 200)
		role := platform.RoleComboBox
		if suggestions == nil {
			role = platform.RoleTextField
		}
		if in := accessNode(t, tt.accessTree(), role, "Labels"); in.Description != "One label, then Enter" {
			t.Errorf("suggestions %q: the input describes itself %q; want the field's tip", suggestions, in.Description)
		}
		for _, n := range tt.accessTree().Nodes {
			if n.ID == uint64(f.id) || n.Role == platform.RoleGroup && n.Label == "" {
				t.Errorf("suggestions %q: the field's box reads %+v", suggestions, n)
			}
		}
		accessNode(t, tt.accessTree(), platform.RoleButton, "Remove ui")
		r := f.Bounds()
		tt.ClickAt(Point{r.X + r.W - 4, r.Y + r.H/2})
		if !tt.Focused("Labels") {
			t.Errorf("suggestions %q: a press beside the chips left the input without the focus", suggestions)
		}
	}
}

// book is an address book an app looks recipients up in.
var book = []string{"Ada Lovelace <ada@example.com>", "Adele Goldberg <adele@example.com>", "Grace Hopper <grace@example.com>"}

// lookUp returns the recipients of book containing q, as the app's
// backend would.
func lookUp(q string) []string {
	var found []string
	for _, r := range book {
		if q != "" && strings.Contains(strings.ToLower(r), strings.ToLower(q)) {
			found = append(found, r)
		}
	}
	return found
}

// countOf returns how many of texts are s.
func countOf(texts []string, s string) int {
	n := 0
	for _, t := range texts {
		if t == s {
			n++
		}
	}
	return n
}

// TestTokenFieldQuery binds the text being typed in a token field, as a
// mail's recipients looked up in an address book: the query follows
// typing, Backspace and an input method's commit, suggestions the app
// finds for it show and are chosen, and adding a token clears it.
func TestTokenFieldQuery(t *testing.T) {
	to := strings_(nil)
	found := strings_(nil)
	query := NewSignal("")
	var seen []string
	tt := NewTester(func() {
		TokenField(to, found).Label("To").Query(query).Style(style.Width(360))
		Watch(query.Get, func(q, _ string) { seen = append(seen, q) })
	}, 500, 400)
	text := func() string {
		t.Helper()
		return accessNode(t, tt.accessTree(), platform.RoleComboBox, "To").Value
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleComboBox, "To"); n.AutoComplete != platform.AutoCompleteList {
		t.Errorf("with Query and no suggestions yet, it reads %+v", n)
	}
	tt.Click("To")
	seen = nil
	for _, r := range "adx" {
		tt.Type(string(r))
	}
	if query.Peek() != "adx" || !slices.Equal(seen, []string{"a", "ad", "adx"}) {
		t.Fatalf("typing: query %q, saw %q", query.Peek(), seen)
	}
	tt.Key(0, KeyBackspace)
	if query.Peek() != "ad" {
		t.Fatalf("Backspace: query %q", query.Peek())
	}
	// What an input method composes is not typed yet; its commit is.
	seen = nil
	tt.Compose("e", 1)
	if query.Peek() != "ad" || len(seen) != 0 {
		t.Fatalf("composing: query %q, saw %q", query.Peek(), seen)
	}
	tt.Type("é")
	if query.Peek() != "adé" || !slices.Equal(seen, []string{"adé"}) {
		t.Fatalf("the commit: query %q, saw %q", query.Peek(), seen)
	}
	tt.Key(0, KeyBackspace)

	// The app looks up what it read and passes what it found back, later,
	// as an answer of its backend comes.
	found.Set(lookUp(query.Peek()))
	tt.Frame()
	if !tt.HasText("Ada Lovelace <ada@example.com>") || !tt.HasText("Adele Goldberg <adele@example.com>") || tt.HasText("Grace Hopper <grace@example.com>") {
		t.Fatalf("the suggestions for ad show %q", tt.Texts())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if !slices.Equal(to.Peek(), []string{"Adele Goldberg <adele@example.com>"}) {
		t.Fatalf("Enter on a suggestion added %q", to.Peek())
	}
	if query.Peek() != "" || text() != "" {
		t.Fatalf("adding a suggestion: query %q, input %q", query.Peek(), text())
	}
	// A click on a suggestion, Enter and a comma clear it too.
	tt.Type("gr")
	found.Set(lookUp(query.Peek()))
	tt.Frame()
	if err := tt.Click("Grace Hopper <grace@example.com>"); err != nil {
		t.Fatal(err)
	}
	if len(to.Peek()) != 2 || query.Peek() != "" || text() != "" {
		t.Fatalf("a click: tokens %q, query %q, input %q", to.Peek(), query.Peek(), text())
	}
	tt.Type("bob")
	tt.Key(0, KeyEnter)
	if len(to.Peek()) != 3 || query.Peek() != "" {
		t.Fatalf("Enter: tokens %q, query %q", to.Peek(), query.Peek())
	}
	tt.Type("carl,da")
	if len(to.Peek()) != 4 || to.Peek()[3] != "carl" || query.Peek() != "da" || text() != "da" {
		t.Fatalf("a comma: tokens %q, query %q, input %q", to.Peek(), query.Peek(), text())
	}
	tt.Key(0, KeyBackspace)
	tt.Key(0, KeyBackspace)
	// Backspace in the empty input takes out the last token.
	tt.Key(0, KeyBackspace)
	if len(to.Peek()) != 3 || query.Peek() != "" {
		t.Fatalf("Backspace while empty: tokens %q, query %q", to.Peek(), query.Peek())
	}
}

// TestTokenFieldQuerySetByApp writes the query from the app: the input
// shows it, and takes it as typed text.
func TestTokenFieldQuerySetByApp(t *testing.T) {
	to := strings_(nil)
	query := NewSignal("gr")
	tt := NewTester(func() {
		TokenField(to, book).Label("To").Query(query)
	}, 500, 400)
	text := func() string {
		t.Helper()
		return accessNode(t, tt.accessTree(), platform.RoleComboBox, "To").Value
	}
	if text() != "gr" {
		t.Fatalf("the query the app started with: input %q", text())
	}
	tt.Click("To")
	tt.Key(0, KeyEnd)
	tt.Type("a")
	if query.Peek() != "gra" {
		t.Fatalf("typing after it: query %q", query.Peek())
	}
	query.Set("Lin")
	tt.Frame()
	if text() != "Lin" {
		t.Fatalf("set by the app: input %q", text())
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(to.Peek(), []string{"Lin"}) || query.Peek() != "" || text() != "" {
		t.Fatalf("Enter: tokens %q, query %q, input %q", to.Peek(), query.Peek(), text())
	}
	tt.Type("x")
	query.Set("")
	tt.Frame()
	if text() != "" || len(to.Peek()) != 1 {
		t.Fatalf("cleared by the app: input %q, tokens %q", text(), to.Peek())
	}
}

// TestTokenFieldQuerySuggestionsAsGiven passes suggestions the app matched
// itself, as a lookup folding accents does, none of them containing the
// text: with Query, the field shows them as given, in their order, leaving
// out only those already tokens.
func TestTokenFieldQuerySuggestionsAsGiven(t *testing.T) {
	emile, nolde, ada := "Émile Zola <ezola@example.com>", "Emil Nolde <nolde@example.com>", "Ada Lovelace <ada@example.com>"
	to := strings_([]string{ada})
	query := NewSignal("")
	found := strings_(nil)
	tt := NewTester(func() {
		TokenField(to, found).Label("To").Query(query)
	}, 500, 400)
	tt.Click("To")
	tt.Type("emile")
	found.Set([]string{nolde, ada, emile})
	tt.Frame()
	texts := tt.Texts()
	if n, e := slices.Index(texts, nolde), slices.Index(texts, emile); n < 0 || e < n {
		t.Fatalf("the suggestions show as %q, want %q then %q", texts, nolde, emile)
	}
	if n := countOf(texts, ada); n != 1 {
		t.Fatalf("%s, a token, shows %d times: %q", ada, n, texts)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if !slices.Equal(to.Peek(), []string{ada, emile}) || query.Peek() != "" {
		t.Fatalf("Enter on the second: tokens %q, query %q", to.Peek(), query.Peek())
	}
}

// TestTokenFieldWithoutQuery checks that a field without Query shows the
// suggestions containing the text, those starting with it first.
func TestTokenFieldWithoutQuery(t *testing.T) {
	emile := "Émile Zola <ezola@example.com>"
	tags := strings_([]string{})
	tt := NewTester(func() {
		TokenField(tags, []string{emile, "rust", "zig"}).Label("Tags")
	}, 500, 400)
	tt.Click("Tags")
	tt.Type("emile")
	if tt.HasText(emile) {
		t.Fatalf("emile suggests %q", tt.Texts())
	}
	tt.Key(Cmd, KeyA)
	tt.Type("z")
	texts := tt.Texts()
	if z, e := slices.Index(texts, "zig"), slices.Index(texts, emile); z < 0 || e < z || slices.Contains(texts, "rust") {
		t.Fatalf("z suggests %q, want zig, then %s", texts, emile)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if !slices.Equal(tags.Peek(), []string{"zig"}) {
		t.Fatalf("Enter: tags %q", tags.Peek())
	}
}

// strings_ returns a signal holding a list of strings.
func strings_(v []string) *Signal[[]string] { return NewSignalFunc(v, slices.Equal[[]string]) }

// TestTokenFieldWraps: chips fill the field's lines and wrap onto more, the
// input taking the room left on the last; adding a chip lays out the
// field and that chip, not the others.
func TestTokenFieldWraps(t *testing.T) {
	tags := strings_([]string{"alpha", "beta"})
	tt := NewTester(func() {
		Column().Label("around").Style(style.Align(style.Start)).Children(func() {
			TokenField(tags, []string(nil)).Label("Tags").Style(style.Width(200))
		})
	}, 400, 300)
	one := box(t, tt, "around")
	tags.Set([]string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta"})
	tt.Frame()
	more := box(t, tt, "around")
	if more.H <= one.H+10 {
		t.Fatalf("six chips in 200 DIPs: the field is %v, from %v with two", more, one)
	}
	zeta, _ := tt.Find("Remove zeta")
	alpha, _ := tt.Find("Remove alpha")
	if zeta.Y <= alpha.Y {
		t.Errorf("the last chip is on the first line: %v, %v", zeta, alpha)
	}
	input, _ := tt.Find("Tags")
	if input.Y+input.H > more.Y+more.H+0.5 {
		t.Errorf("the input %v is outside its field %v", input, more)
	}
	before := tt.Stats()
	tags.Set(append(slices.Clone(tags.Peek()), "eta"))
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Shaped > 1 || d.Made > 6 {
		t.Errorf("adding a chip: %+v", d)
	}
	tt.Untracked()
}
