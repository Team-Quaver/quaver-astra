package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var testApps = []string{"Calendar", "Visual Studio Code", "Activity Monitor", "Code Editor", "Xcode", "Calculator"}

func installed() []mygo.InstalledApp {
	var apps []mygo.InstalledApp
	for _, name := range testApps {
		apps = append(apps, mygo.InstalledApp{Name: name, Path: "/" + name})
	}
	return apps
}

func TestFilter(t *testing.T) {
	apps := installed()
	for query, want := range map[string][]string{
		"":     testApps,
		"cal":  {"Calendar", "Calculator"},
		"code": {"Code Editor", "Visual Studio Code", "Xcode"},
		"vsc":  {"Visual Studio Code"},
		"ACT":  {"Activity Monitor", "Calculator"}, // its letters in order, last
		"zzz":  nil,
	} {
		var got []string
		for _, a := range filter(apps, query) {
			got = append(got, a.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", query, got, want)
		}
	}
}

// Typing filters the apps, the arrows choose among them from the search
// field, and Enter opens the one chosen and hides the panel; Escape
// clears the query, then hides.
func TestPanel(t *testing.T) {
	l := newLauncher()
	var launched []string
	hidden := 0
	l.launch = func(a mygo.InstalledApp) error { launched = append(launched, a.Name); return nil }
	l.hide = func() { hidden++ }
	l.iconOf = func(mygo.InstalledApp) *ui.Bitmap { return nil }
	tt := ui.NewTester(l.view, width, height)
	if !tt.HasText("No apps found") {
		t.Fatalf("texts %q", tt.Texts())
	}
	l.apps.Set(installed())
	tt.Frame()
	if !tt.HasText("Calendar") || tt.HasText("No apps found") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Focus("Search apps"); err != nil {
		t.Fatal(err)
	}
	tt.Type("code")
	tt.Key(0, ui.KeyDown)
	if l.chosen.Peek() != "/Visual Studio Code" {
		t.Errorf("Down chose %q", l.chosen.Peek())
	}
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(launched, []string{"Visual Studio Code"}) || hidden != 1 {
		t.Errorf("Enter launched %v, hid %d", launched, hidden)
	}
	tt.Key(0, ui.KeyEscape)
	if l.query.Peek() != "" || hidden != 1 {
		t.Errorf("Escape left %q, hid %d", l.query.Peek(), hidden)
	}
	tt.Key(0, ui.KeyEscape)
	if hidden != 2 {
		t.Errorf("Escape with no query hid %d times", hidden)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
