package main

import (
	"testing"

	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"
)

// The window lists the permissions with their status, and its buttons ask
// for those not granted.
func TestPermissions(t *testing.T) {
	var asked, guided []permissionflow.Permission
	m := &model{
		rows: []*row{
			newRow(permissionflow.Accessibility, permissionflow.Granted),
			newRow(permissionflow.Microphone, permissionflow.NotDetermined),
		},
		request: func(p permissionflow.Permission) { asked = append(asked, p) },
		guide:   func(p permissionflow.Permission) { guided = append(guided, p) },
	}
	tt := ui.NewTester(m.view, 520, 640)
	// Its title depends on the system: macOS 27 has another name for it.
	access := permissionflow.Accessibility.Title()
	for _, s := range []string{access, "granted", "Microphone", "not determined"} {
		if _, ok := tt.Find(s); !ok {
			t.Errorf("%q isn't shown", s)
		}
	}
	// Granted, Accessibility's buttons are disabled.
	if err := tt.Click("Request " + access); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Request Microphone"); err != nil {
		t.Fatal(err)
	}
	// Busy, the microphone's buttons are disabled until the request ends.
	if err := tt.Click("Guide to Microphone"); err != nil {
		t.Fatal(err)
	}
	m.rows[1].state.Update(func(s rowState) rowState { s.busy = false; return s })
	tt.Frame()
	if err := tt.Click("Guide to Microphone"); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != permissionflow.Microphone || len(guided) != 1 || guided[0] != permissionflow.Microphone {
		t.Errorf("asked %v, guided %v: want the microphone once each, and Accessibility never", asked, guided)
	}
	// A granted permission shows so, in the colors of success.
	m.rows[1].state.Update(func(s rowState) rowState { s.status = permissionflow.Granted; return s })
	tt.Frame()
	if _, ok := tt.Find("not determined"); ok {
		t.Error("granted, the microphone still shows not determined")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once: %v", u)
	}

	empty := ui.NewTester((&model{}).view, 520, 640)
	if _, ok := empty.Find("This system keeps none of these permissions for apps."); !ok {
		t.Error("an empty list says nothing")
	}
}
