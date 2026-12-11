package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// ToolbarOverflow's rows show in the overflow menu, after the controls
// that did not fit and set apart from them, and run their OnClick; the
// overflow button shows even where every control fits.
func TestToolbarOverflowRows(t *testing.T) {
	width := NewSignal[float32](400)
	reset := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Toolbar(func() {
				Button("Cut")
				Button("Copy")
				ToolbarOverflow(func(m *Menu) {
					m.Item("Reset layout").OnClick(func() { reset++ })
				})
			}).Style(style.Dynamic(func() style.Attr { return style.Width(width.Get()) }))
		})
	}, 500, 300)
	shows := func(s string) bool { _, ok := tt.Find(s); return ok }
	if !shows("Cut") || !shows("Copy") || !shows("More") {
		t.Fatalf("wide, the toolbar shows %q", tt.Texts())
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); !slices.Equal(menu, []string{"Reset layout"}) {
		t.Errorf("wide, the overflow menu is %q", menu)
	}
	if err := tt.ChooseMenuItem("Reset layout"); err != nil || reset != 1 {
		t.Errorf("choosing the row: %v, ran %d times", err, reset)
	}
	width.Set(110)
	tt.Frame()
	if shows("Copy") || !shows("More") {
		t.Fatalf("narrow, the toolbar shows %q", tt.Texts())
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if menu := tt.Menu(); len(menu) < 3 || !slices.Equal(menu[len(menu)-3:], []string{"Copy", "-", "Reset layout"}) {
		t.Errorf("narrow, the overflow menu is %q", menu)
	}
}

// A toolbar without ToolbarOverflow keeps no overflow button where its
// controls fit.
func TestToolbarNoOverflowRows(t *testing.T) {
	tt := NewTester(func() {
		Toolbar(func() { Button("Cut") })
	}, 400, 100)
	if _, ok := tt.Find("More"); ok {
		t.Error("an overflow button shows with nothing in it")
	}
}
