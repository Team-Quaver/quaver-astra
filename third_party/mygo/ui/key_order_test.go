package ui

import (
	"bytes"
	"log"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Key chained before or after children, tooltips and menus names the
// element and leaves them working: clicks, tooltips and the choices of
// menus, with nothing logged.
func TestKeyAfterChildrenAndModifiersWorks(t *testing.T) {
	var buf bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&buf)
	clicks, tipClicks, menuPicked, popPicked, btnMenuPicked := 0, 0, 0, 0, 0
	box := style.Of(style.Width(80), style.Height(32))
	tt := NewTester(func() {
		Column().Style(style.Padding(40, 80), style.Gap(16)).Key("col").Children(func() {
			Row().Style(style.Gap(8)).Children(func() {
				Text("inside")
			}).Key("row")
			Button("Save").Key("save").OnClick(func() { clicks++ })
			Box().Label("box-tip").Style(box).Tooltip("Box tip").Key("box")
			Button("SaveTip").Tooltip("Save tip").Key("save-tip").OnClick(func() { tipClicks++ })
			Box().Label("ctx-keyed").Style(box).Key("ctx-keyed").ContextMenu(func(m *Menu) {
				m.Item("Run").OnClick(func() { menuPicked++ })
			})
			Box().Label("pop-keyed").Style(box).Key("pop-keyed").PopoverMenu(func(m *Menu) {
				m.Item("PopRun").OnClick(func() { popPicked++ })
			})
			Button("MenuBtn").Key("menu-keyed").Menu(func(m *Menu) {
				m.Item("BtnRun").OnClick(func() { btnMenuPicked++ })
			})
		})
	}, 800, 600)
	if err := tt.Click("Save"); err != nil || clicks != 1 {
		t.Fatalf("Save: %v, %d clicks", err, clicks)
	}
	if err := tt.Click("SaveTip"); err != nil || tipClicks != 1 {
		t.Fatalf("SaveTip: %v, %d clicks", err, tipClicks)
	}
	for _, tip := range []struct{ el, text string }{{"box-tip", "Box tip"}, {"SaveTip", "Save tip"}} {
		r, ok := tt.Find(tip.el)
		if !ok {
			t.Fatalf("%s not found", tip.el)
		}
		tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
		tt.Advance(time.Second)
		if !tt.HasText(tip.text) {
			t.Errorf("the tooltip of %s chained before Key did not show; texts %q", tip.el, tt.Texts())
		}
	}
	r, _ := tt.Find("ctx-keyed")
	tt.RightClickAt(Point{r.X + r.W/2, r.Y + r.H/2})
	if got := tt.Menu(); len(got) != 1 || got[0] != "Run" {
		t.Fatalf("menu = %q, want [Run]", got)
	}
	if err := tt.ChooseMenuItem("Run"); err != nil || menuPicked != 1 {
		t.Fatalf("Run: %v, picked %d", err, menuPicked)
	}
	r, _ = tt.Find("pop-keyed")
	tt.RightClickAt(Point{r.X + r.W/2, r.Y + r.H/2})
	if err := tt.Click("PopRun"); err != nil || popPicked != 1 {
		t.Fatalf("PopRun: %v, picked %d", err, popPicked)
	}
	if err := tt.Click("MenuBtn"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("BtnRun"); err != nil || btnMenuPicked != 1 {
		t.Fatalf("BtnRun: %v, picked %d", err, btnMenuPicked)
	}
	if buf.Len() != 0 {
		t.Errorf("logged %q", buf.String())
	}
}
