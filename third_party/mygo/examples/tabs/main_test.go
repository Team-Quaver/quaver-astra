package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A fruit liked on its page shows its heart in the list, and the settings'
// pages go back with their button.
func TestTabs(t *testing.T) {
	a := newApp()
	a.themed = func(bool) {}
	home := ui.NewTester(a.homeView, 390, 700)
	detail := ui.NewTester(a.detailView(2, func() {}, func() {}), 390, 700)
	if err := detail.Click("Like"); err != nil {
		t.Fatal(err)
	}
	home.Frame()
	if !detail.HasText("Unlike") || !home.HasText("♥") {
		t.Errorf("liked: detail %q, home %q", detail.Texts(), home.Texts())
	}
	settings := ui.NewTester(a.settingsView, 390, 700)
	if settings.HasText("‹ Back") {
		t.Error("the first page has a back button")
	}
	if err := settings.Click("About"); err != nil {
		t.Fatal(err)
	}
	settings.Advance(time.Second) // the page slides in
	if err := settings.Click("Licenses"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/about/licenses" {
		t.Fatalf("at %q", a.router.Path())
	}
	if err := settings.Click("‹ Back"); err != nil {
		t.Fatal(err)
	}
	if a.router.Path() != "/about" {
		t.Errorf("Back went to %q", a.router.Path())
	}
	for _, tt := range []*ui.Tester{home, detail, settings} {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	}
}
