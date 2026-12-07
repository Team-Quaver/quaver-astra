package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The widgets' tab shows, its rows open a sheet and a wheel, and the
// lists' tab shows its rows as it is chosen.
func TestMobile(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 400, 800)
	if !tt.HasText("Sheet") || !tt.HasText("Medium") {
		t.Fatalf("shows %q", tt.Texts())
	}
	if err := tt.Click("Sheet, Two detents; drag it"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !a.sheet.Peek() || !tt.HasText("A sheet") {
		t.Fatalf("the sheet: open %v, shows %q", a.sheet.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if a.sheet.Peek() {
		t.Error("Escape left the sheet open")
	}
	if err := tt.Click("Lists"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Row 30") && !tt.HasText("Row 1") {
		t.Errorf("the lists: %q", tt.Texts())
	}
}
